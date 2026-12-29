// Local UI preview with seeded data (not committed).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/config"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/eventlog"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/webui"
)

// demoConfig gives the preview a realistic secret situation: an API key in
// the environment and a password inside the DSN, so /api/config/full has
// something to mask.
func demoConfig() config.Config {
	os.Setenv("WOW_LLM_API_KEY", "sk-demo-preview-key")
	cfg := config.Default()
	cfg.Database.DSN = "readonly:demo-pw@tcp(127.0.0.1:3306)/acore_world"
	return cfg
}

type fakeBridge struct{}

func (fakeBridge) Call(ctx context.Context, m string, p any) (json.RawMessage, error) {
	if m == "bot.list_active" {
		return json.RawMessage(`[{"botGuid":289,"name":"Owaim","class":9,"race":1,"gender":0,"level":1},{"botGuid":301,"name":"Lyra","class":5,"race":4,"gender":1,"level":80,"isHealer":true}]`), nil
	}
	return nil, errors.New("not connected")
}

func main() {
	log := eventlog.New(500)
	lines := eventlog.NewLines(500)
	add := func(e eventlog.Entry) { log.Add(e) }
	sys := "You are Owaim, a Human Warlock...\n# What you know\n- level 1\n# How to speak\n- one short sentence"
	sysLyra := "You are Lyra, a Night Elf Priest...\n# What you know\n- level 80\n# How to speak\n- calm, short"
	add(eventlog.Entry{Kind: eventlog.KindPartyIn, Channel: "party", BotGuid: 289, BotName: "Owaim", From: "Hello", Text: "你好"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "party", BotGuid: 289, BotName: "Owaim", Tool: "bot_say", LatencyMs: 1180, SystemPrompt: sys, UserMessage: "Hello: 你好"})
	add(eventlog.Entry{Kind: eventlog.KindBotSay, Channel: "party", BotGuid: 289, BotName: "Owaim", To: "队伍", Text: "你好啊,一起练级吗?"})
	add(eventlog.Entry{Kind: eventlog.KindDelivery, Channel: "party", BotGuid: 289, BotName: "Owaim", Text: "SayToParty ok (as Owaim)"})
	add(eventlog.Entry{Kind: eventlog.KindChatIn, Channel: "whisper", BotGuid: 301, BotName: "Lyra", From: "Hello", Text: "你在干什么"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Tool: "no_action", LatencyMs: 640, SystemPrompt: sysLyra, UserMessage: "Hello: 你在干什么"})
	add(eventlog.Entry{Kind: eventlog.KindNoAction, Channel: "whisper", BotGuid: 301, BotName: "Lyra"})
	add(eventlog.Entry{Kind: eventlog.KindChatIn, Channel: "whisper", BotGuid: 301, BotName: "Lyra", From: "Hello", Text: "治疗石有什么用"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Tool: "web_search", LatencyMs: 900, UserMessage: "Hello: 治疗石有什么用"})
	add(eventlog.Entry{Kind: eventlog.KindWebFetch, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Text: "web_search 治疗石 魔兽世界"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Tool: "bot_say", LatencyMs: 1500, UserMessage: "Hello: 治疗石有什么用\n[research notes ...]"})
	add(eventlog.Entry{Kind: eventlog.KindBotSay, Channel: "whisper", BotGuid: 301, BotName: "Lyra", To: "Hello", Text: "治疗石能回血,战斗外用最划算~"})
	add(eventlog.Entry{Kind: eventlog.KindDelivery, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Text: "Whisper ok (as Lyra)"})
	add(eventlog.Entry{Kind: eventlog.KindFiltered, Channel: "whisper", BotGuid: 301, BotName: "Lyra", From: "Hello", Text: "first character is not Chinese: stats"})
	add(eventlog.Entry{Kind: eventlog.KindCooldownSkip, Channel: "say", BotGuid: 289, BotName: "Owaim", Text: "cooldown"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "say", BotGuid: 289, BotName: "Owaim", Tool: "bot_say", LatencyMs: 930, SystemPrompt: sys, UserMessage: "[ambient] killed a wild wolf"})
	add(eventlog.Entry{Kind: eventlog.KindBotSay, Channel: "say", BotGuid: 289, BotName: "Owaim", To: "周围", Text: "这只狼不太好打啊"})
	add(eventlog.Entry{Kind: eventlog.KindDecision, Channel: "party", BotGuid: 289, BotName: "Owaim", LatencyMs: 740, SystemPrompt: sys, UserMessage: "Hello: 还在吗", Error: "429 Too Many Requests"})
	add(eventlog.Entry{Kind: eventlog.KindError, Channel: "party", BotGuid: 289, BotName: "Owaim", Error: "llm.ChooseTool: 429 too many requests"})
	add(eventlog.Entry{Kind: eventlog.KindDelivery, Channel: "whisper", BotGuid: 301, BotName: "Lyra", Error: "Whisper returned false: player not found online"})
	add(eventlog.Entry{Kind: eventlog.KindSessionReset, BotGuid: 289, BotName: "Owaim"})
	for _, l := range []string{"2026/12/23 gateway listening on :8788", "agent: bot 289 (party) -> AC bot.say: \"你好啊\"", "agent: bot.query.state failed for bot 301: timeout", "WARNING: context nearly full"} {
		lines.Write([]byte(l + "\n"))
	}
	store := config.NewStore(demoConfig(), "")
	s := webui.New(store, log, fakeBridge{}, "admin", "wowllm")
	s.SetLines(lines)
	s.SetPlayers(func(ctx context.Context) (any, error) {
		return []map[string]any{{"account": "PLAYER1", "name": "Hello", "level": 12, "class": 8, "race": 1, "map": 0, "zone": 12}, {"account": "PLAYER2", "name": "Rex", "level": 80, "class": 2, "race": 10, "map": 571, "zone": 4395}}, nil
	})
	s.SetStatus(func() map[string]any {
		return map[string]any{"uptimeSeconds": 3725, "acConnected": true,
			"llm":      map[string]any{"baseUrl": "https://example/v1", "model": "qwen4-35b-a3b", "contextTokens": 262144, "maxConcurrency": 4, "inFlight": 1, "queued": 0, "hasApiKey": true},
			"features": map[string]any{"soap": false, "webSearch": false, "database": true}}
	})
	_ = strings.TrimSpace
	fmt.Println("UI preview: http://localhost:8790  (admin / wowllm)")
	http.ListenAndServe("0.0.0.0:8790", s)
	_ = time.Now
}
