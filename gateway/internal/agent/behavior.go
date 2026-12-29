package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/botctl"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/eventlog"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/llm"
)

// behaviorModes maps what the model may ask for to fixed playerbots commands
// (docs/playerbots-commands.md). The model never supplies command text.
// On Aion these are the inbox's own words (see internal/botctl/aion.go):
// "auto <name>" toggles autonomy (follow/roam), "stop <name>" breaks off
// the fight (stay). The WoW console/SOAP commands below are kept for other
// servers (the file runner ignores them when it does not know them).
var behaviorModes = map[string][]string{
	"follow": {"nc +follow,-new rpg,-grind", "follow"},
	"stay":   {"stay"},
	"roam":   {"nc +new rpg,+grind,-follow"},
}

const behaviorCooldown = 5 * time.Second

var botActTool = llm.Tool{
	Name: "bot_act",
	Description: "Change what this bot is doing AND optionally answer in character. Use it only when a player clearly asks: " +
		"follow = come along / follow me; stay = wait here / stop; roam = go quest or grind on your own. " +
		"Otherwise use bot_say or no_action.",
	Parameters: json.RawMessage(`{
		"type": "object",
		"properties": {
			"mode": {"type": "string", "enum": ["follow", "stay", "roam"]},
			"text": {"type": "string", "description": "optional short in-character reply"}
		},
		"required": ["mode"]
	}`),
}

const behaviorRule = "\n\n# Changing behavior\nIf a player asks you to follow them, wait/stay, or go off to quest/grind on your own, call bot_act with that mode (plus a short in-character reply). Never change behavior unless asked."

// aionBehaviorRule replaces behaviorRule when the runner is the Aion inbox
// file runner: its follow and stay are both "stop" (a grouped bot follows
// its leader by itself) and roam toggles autonomy, so the model is told
// exactly that instead of promising a follow command the server lacks.
const aionBehaviorRule = "\n\n# Changing behavior\nThe only switches this server has are: \"roam\" (toggles a bot's own initiative on: it gathers and fights by itself; off means it holds its ground) and \"stay\" (break off the fight now). A bot that is in your group already follows you -- there is no command to make it do so, so do not promise it. Call bot_act only when a player clearly asks for roam or to stop fighting, with a short in-character reply. Never change behavior unless asked."

// behaviorRuleFor picks the rule text matching the configured runner.
func (a *Agent) behaviorRuleFor() string {
	if _, isFile := a.Behavior.(botctl.FileRunner); isFile {
		return aionBehaviorRule
	}
	return behaviorRule
}

// behaviorCommands picks the command words for a mode in the dialect the
// configured runner speaks: the Aion inbox file runner takes the inbox's own
// words ("auto <name>", "stop <name>"), the WoW console/SOAP runners take
// playerbots console commands.
func (a *Agent) behaviorCommands(mode string) ([]string, bool) {
	if _, ok := behaviorModes[mode]; !ok {
		return nil, false
	}
	if _, isFile := a.Behavior.(botctl.FileRunner); isFile {
		switch mode {
		case "follow", "stay":
			return []string{"stop"}, true
		case "roam":
			return []string{"auto"}, true
		}
	}
	return behaviorModes[mode], true
}

// runBehavior executes a bot_act call. It returns the reply text to say next
// ("" = nothing to say). Failures are logged to the event stream, never fatal.
func (a *Agent) runBehavior(ctx context.Context, botGuid uint32, channel, botName string, tc llm.ToolCall) string {
	var args struct {
		Mode string `json:"mode"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(tc.Arguments, &args); err != nil {
		a.logEvent(eventlog.Entry{Kind: eventlog.KindError, Channel: channel, BotGuid: botGuid, Error: "bad bot_act arguments: " + err.Error()})
		return ""
	}
	cmds, ok := a.behaviorCommands(args.Mode)
	if !ok || a.Behavior == nil || botName == "" {
		a.logEvent(eventlog.Entry{Kind: eventlog.KindError, Channel: channel, BotGuid: botGuid, Error: fmt.Sprintf("bot_act mode %q not runnable (name %q)", args.Mode, botName)})
		return args.Text
	}
	a.mu.Lock()
	last := a.lastAct[botGuid]
	if time.Since(last) < behaviorCooldown {
		a.mu.Unlock()
		a.logEvent(eventlog.Entry{Kind: eventlog.KindError, Channel: channel, BotGuid: botGuid, Error: "bot_act ignored: changed behavior less than 5s ago"})
		return args.Text
	}
	a.lastAct[botGuid] = time.Now()
	a.mu.Unlock()

	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, c := range cmds {
		if err := a.Behavior.Exec(cctx, botName, c); err != nil {
			log.Printf("agent: bot %d bot_act %s: %v", botGuid, args.Mode, err)
			a.logEvent(eventlog.Entry{Kind: eventlog.KindError, Channel: channel, BotGuid: botGuid, Error: "bot_act " + args.Mode + ": " + err.Error()})
			return args.Text
		}
	}
	a.logEvent(eventlog.Entry{Kind: eventlog.KindBotAct, Channel: channel, BotGuid: botGuid, Text: args.Mode})
	return args.Text
}
