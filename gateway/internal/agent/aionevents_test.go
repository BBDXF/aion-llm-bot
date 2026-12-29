package agent

import (
	"context"
	"testing"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/llm"
)

type capturingLLM struct {
	toolName string
	toolArgs string
	sys      string
	user     string
}

func (c *capturingLLM) ChooseTool(_ context.Context, systemPrompt, userMessage string, _ []llm.Tool) (llm.ToolCall, error) {
	c.sys, c.user = systemPrompt, userMessage
	return llm.ToolCall{Name: c.toolName, Arguments: []byte(c.toolArgs)}, nil
}

func TestReplyToChatByNameWithoutBridge(t *testing.T) {
	fl := &capturingLLM{toolName: "bot_say", toolArgs: `{"text":"来了"}`}
	a := New(fl, nil, 0)
	a.RequireCJK = true

	got, err := a.ReplyToChat(context.Background(), "Lorn", "Tester", "你在哪呢", "whisper")
	if err != nil || got != "来了" {
		t.Fatalf("ReplyToChat = %q, %v", got, err)
	}
	if !containsAll(fl.sys, "Aion") || !containsAll(fl.user, "你在哪呢", "Tester") {
		t.Fatalf("prompt missing line/speaker: %s / %s", fl.sys, fl.user)
	}
	if out, err := a.ReplyToChat(context.Background(), "Lorn", "Tester", "stats", "whisper"); err != nil || out != "" {
		t.Fatalf("a non-Chinese command line must be filtered: %q, %v", out, err)
	}
	// A line that names the bot is addressed to it even when its first
	// character is the bot's Latin name.
	if out, err := a.ReplyToChat(context.Background(), "Lorn", "Tester", "Lorn come here", "say"); err != nil || out != "来了" {
		t.Fatalf("a line naming the bot must reach the model: %q, %v", out, err)
	}
}

func TestReplyToAmbientRespectsProbabilityGate(t *testing.T) {
	fl := &capturingLLM{toolName: "bot_say", toolArgs: `{"text":"等级升了"}`}
	a := New(fl, nil, 0)
	a.SetAmbientReplyProbability(0)
	if got, _ := a.ReplyToAmbient(context.Background(), "Lorn", "region", "pool line"); got != "" {
		t.Fatalf("ambient with probability 0 must stay silent, got %q", got)
	}
	a.SetAmbientReplyProbability(1)
	if got, err := a.ReplyToAmbient(context.Background(), "Lorn", "trade", "pool line"); err != nil || got != "等级升了" {
		t.Fatalf("ReplyToAmbient = %q, %v", got, err)
	}
}
