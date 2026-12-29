// Temporary probe (untracked): runs the real agent against a real LLM and the
// real web tools, with a fake AC bridge, and prints what the model did.
//
//	WOW_LLM_API_KEY=... go run ./cmd/agentprobe -base https://host/v1 -model qwen4-35b-a3b -insecure
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"time"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/agent"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/eventlog"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/llm"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/mcpserver"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/webfetch"
	"os"
)

type fakeBridge struct{}

func (fakeBridge) Notify(m string, p any) error {
	b, _ := json.Marshal(p)
	fmt.Printf("   >> AC %s %s\n", m, b)
	return nil
}
func (fakeBridge) Call(ctx context.Context, m string, p any) (json.RawMessage, error) {
	switch m {
	case "bot.query.profile":
		return json.RawMessage(`{"name":"Lyra","class":5,"race":1,"gender":1,"level":80,"isHealer":true}`), nil
	case "bot.query.state":
		return json.RawMessage(`{"level":80,"health":900,"maxHealth":900,"gold":120,"equipped":[],"bags":[{"name":"Water","count":20,"quality":1}],"members":[{"name":"Andy","class":1,"level":80,"role":"tank"}]}`), nil
	}
	return nil, fmt.Errorf("unsupported %s", m)
}

func main() {
	base := flag.String("base", "", "OpenAI-compatible base URL")
	model := flag.String("model", "", "model")
	insecure := flag.Bool("insecure", false, "skip TLS verify")
	flag.Parse()

	c := llm.NewOpenAIClient(*base, os.Getenv("WOW_LLM_API_KEY"), *model)
	c.HTTPClient = &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: *insecure}}}

	wf := webfetch.New()
	mcpSrv := mcpserver.NewServer()
	mcpserver.RegisterWebTools(mcpSrv, wf)
	if os.Getenv("SEARCH_ONLY") != "" {
		for _, q := range [][2]string{{"治疗石", ""}, {"治疗石", "db.nfuwow.com"}, {"冰冠堡垒 等级", ""}} {
			out, err := wf.Search(context.Background(), q[0], q[1])
			fmt.Printf("search %q site=%q err=%v\n%s\n", q[0], q[1], err, out)
		}
		out, err := wf.Get(context.Background(), "https://ol.3dmgame.com/gl/75918.html")
		fmt.Printf("fetch err=%v\n%.500s\n", err, out)
		return
	}
	for _, q := range []string{"你好", "治疗石是什么？怎么获得？", "冰冠堡垒的天灾军团副本需要多少级？", "艾泽拉斯国家地理 的 NGA 上 德鲁伊 天赋 推荐"} {
		a := agent.New(c, fakeBridge{}, 0)
		a.EventLog = eventlog.New(200)
		a.Research, a.ResearchTools = mcpSrv, []string{"web_search", "http_get"}
		fmt.Printf("\n=== 玩家私聊: %s\n", q)
		start := time.Now()
		err := a.DecideChat(context.Background(), agent.ChatEvent{BotGuid: 1, From: "Andy", Text: q})
		for _, e := range a.EventLog.Recent(0) {
			switch e.Kind {
			case eventlog.KindWebFetch:
				fmt.Printf("   [tool] %s err=%s\n", e.Text, e.Error)
			case eventlog.KindDecision:
				fmt.Printf("   [model] -> %s (%dms)\n", e.Tool, e.LatencyMs)
			case eventlog.KindBotSay:
				fmt.Printf("   [say] %s\n", e.Text)
			case eventlog.KindNoAction:
				fmt.Println("   [silent]")
			}
		}
		fmt.Printf("   total %.1fs err=%v\n", time.Since(start).Seconds(), err)
	}
	fmt.Println("\n=== 直接测试搜索/抓取")
	for _, q := range [][2]string{{"治疗石 魔兽世界", ""}, {"healthstone", "wowhead.com"}} {
		out, err := wf.Search(context.Background(), q[0], q[1])
		fmt.Printf("search %q site=%q err=%v\n%s\n", q[0], q[1], err, out)
	}
	out, err := wf.Get(context.Background(), "https://www.wowhead.com/wotlk/cn/search?q=治疗石")
	fmt.Printf("fetch wowhead err=%v\n%.400s\n", err, out)
}
