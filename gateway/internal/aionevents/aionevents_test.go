package aionevents

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/agent"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/bridge"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/llm"
)

type fakeLLM struct {
	toolName string
	toolArgs string
}

func (f *fakeLLM) ChooseTool(_ context.Context, _, _ string, _ []llm.Tool) (llm.ToolCall, error) {
	return llm.ToolCall{Name: f.toolName, Arguments: json.RawMessage(f.toolArgs)}, nil
}

func newHandler(t *testing.T, fl llm.Client) *Handler {
	t.Helper()
	ag := agent.New(fl, nil, 0)
	ag.RequireCJK = true
	ag.SetAmbientReplyProbability(1)
	h := New()
	h.Agent = ag
	return h
}

func post(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/aion/events", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWhisperEventAnswersToThePlayer(t *testing.T) {
	h := newHandler(t, &fakeLLM{toolName: "bot_say", toolArgs: `{"text":"我在因派图斯。"}`})
	body := `{"method":"bot.event.player_chat","name":"Lorn","level":42,"class":"TEMPLAR","race":"ELYOS","gender":"MALE","role":"tank","hp":900,"maxHp":1000,"worldId":210010000,"gear":"Sword, Shield","party":"","channel":"whisper","from":"Tester","text":"你在哪啊"}`
	rec := post(t, h, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Bot     string `json:"bot"`
		Channel string `json:"channel"`
		To      string `json:"to"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if got.Bot != "Lorn" || got.Channel != "whisper" || got.To != "Tester" || got.Text == "" {
		t.Fatalf("unexpected answer: %+v", got)
	}
}

func TestOrdinaryTalkGoesUnansweredUnlessTheBotIsNamed(t *testing.T) {
	h := newHandler(t, &fakeLLM{toolName: "bot_say", toolArgs: `{"text":"在"}`})
	rec := post(t, h, `{"method":"bot.event.player_chat","name":"Lorn","from":"Tester","channel":"say","text":"今天天气不错"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = post(t, h, `{"method":"bot.event.player_chat","name":"Lorn","from":"Tester","channel":"say","text":"Lorn 过来一下"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("a line naming the bot should be answered, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestAmbientEventImprovesThePoolLine(t *testing.T) {
	h := newHandler(t, &fakeLLM{toolName: "no_action"})
	rec := post(t, h, `{"method":"bot.event.ambient","name":"Lorn","situation":"trade","pool":"Piece of the sun on my shelf."}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("no_action must be 204 (the server keeps its pool line), got %d: %s", rec.Code, rec.Body.String())
	}
	h2 := newHandler(t, &fakeLLM{toolName: "bot_say", toolArgs: `{"text":"起雾之盾,便宜出"}`})
	rec = post(t, h2, `{"method":"bot.event.ambient","name":"Lorn","situation":"trade","pool":"Piece of the sun on my shelf."}`)
	raw, _ := io.ReadAll(rec.Body)
	var got struct {
		Channel string `json:"channel"`
		Text    string `json:"text"`
	}
	_ = json.Unmarshal(raw, &got)
	if rec.Code != http.StatusOK || got.Channel != "trade" || got.Text == "" {
		t.Fatalf("unexpected answer: %d %s", rec.Code, raw)
	}
}

func TestProfileFromEventIsServedOverTheBridge(t *testing.T) {
	h := newHandler(t, &fakeLLM{toolName: "no_action"})
	_ = post(t, h, `{"method":"bot.event.ambient","name":"Lorn","class":"TEMPLAR","race":"ELYOS","gender":"MALE","level":42,"role":"tank","hp":900,"maxHp":1000}`)
	b := bridge.NewServer()
	h.Register(b)
	if b.ActiveConn() != nil {
		t.Fatal("no connection yet")
	}
	// The request handlers are registered; call them through a loopback
	// WebSocket like the agent would.
	srv := httptest.NewServer(b)
	defer srv.Close()
	call := callLoopback(t, srv.URL)
	prof := call("bot.query.profile", map[string]any{"name": "lorn"})
	if !strings.Contains(prof, `"name":"Lorn"`) || !strings.Contains(prof, `"class":2`) {
		t.Fatalf("profile = %s", prof)
	}
	state := call("bot.query.state", map[string]any{"name": "Lorn"})
	if !strings.Contains(state, `"maxHealth":1000`) {
		t.Fatalf("state = %s", state)
	}
}
