package botctl

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// FileRunner runs a bot's behaviour command on an Aion server by appending a
// line to the bot inbox file (bot-commands.txt, relative to the game
// server's working folder), which BotInbox reads every few seconds and
// runs as the words after "//bot".
//
// The Aion playerbot fork has no "playerbots exec <name> <cmd>" form; its
// inbox takes the commands in BotInbox.run. What the model may ask for maps
// to those:
//
//	follow -> "stop <name>" only (break off the fight). A grouped bot
//	          follows its group's leader by itself
//	          (BotGroupManager.leaderToFollow); the inbox has no command to
//	          make a bot join a player or walk to them (goto takes
//	          coordinates, which the gateway does not have in an event).
//	stay   -> "stop <name>" (break off the fight and hold)
//	roam   -> "auto <name>": toggle autonomy (on = the bot decides for
//	          itself: gathers, fights, travels its camp; off = holds)
//
// So follow and stay are the same line, and roam is a toggle. The agent's
// 5 s per-bot behaviour cooldown and the model only calling it when asked
// keep two toggles from cancelling each other. The behaviour description the
// model sees (internal/agent/behavior.go) is patched for Aion runners to
// say exactly this, so the model does not promise what the server cannot do.
// Anything not in Commands is refused: the model never supplies raw text,
// and the bot name is validated here so no other command can be injected
// through a newline in the name.
type FileRunner struct {
	// Path of the inbox file, e.g. /opt/aion/game-server/bot-commands.txt.
	// Empty means "bot-commands.txt" in the working directory.
	Path string
}

// Commands maps a behaviour mode to the inbox command lines the runner
// appends for it. A line "[name]" is replaced with the bot's name.
var aionCommands = map[string][][]string{
	"follow": {{"stop", "[name]"}},
	"stay":   {{"stop", "[name]"}},
	"roam":   {{"auto", "[name]"}},
}

func (f FileRunner) Exec(ctx context.Context, botName, command string) error {
	if strings.ContainsAny(botName, "\r\n") || strings.TrimSpace(botName) == "" {
		return fmt.Errorf("refusing bot name %q", botName)
	}
	lines, ok := aionCommands[strings.ToLower(strings.TrimSpace(command))]
	if !ok {
		return fmt.Errorf("unsupported behaviour %q for Aion bots", command)
	}
	path := f.Path
	if path == "" {
		path = "bot-commands.txt"
	}
	text := strings.Builder{}
	for _, words := range lines {
		for i, w := range words {
			if w == "[name]" {
				words[i] = botName
			}
		}
		text.WriteString(strings.Join(words, " "))
		text.WriteString("\n")
	}
	return writeExec(ctx, path, text.String())
}

// writeExec appends text to path, creating the file if absent. The write is
// one call under the process's file lock so two behaviours for the same bot
// cannot interleave their lines.
func writeExec(ctx context.Context, path, text string) error {
	done := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			done <- err
			return
		}
		defer f.Close()
		_, err = f.WriteString(text)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("writing %s: %w", filepath.Base(path), err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
