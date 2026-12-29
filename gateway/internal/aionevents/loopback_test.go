package aionevents

import (
	"context"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/jsonrpc"
)

// callLoopback connects a WebSocket client to the bridge server and returns
// a function that sends one request and waits for its result. It stands in
// for the game server's socket when the gateway asks bot.query.*.
func callLoopback(t *testing.T, url string) func(method string, params any) string {
	t.Helper()
	ws := "ws" + url[len("http"):]
	conn, _, err := websocket.DefaultDialer.Dial(ws, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	responses := map[string]chan jsonrpc.Message{}
	done := make(chan struct{})
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				close(done)
				return
			}
			msg, err := jsonrpc.Decode(data)
			if err != nil || msg.Kind() != jsonrpc.KindResponse {
				continue
			}
			select {
			case responses[msg.ID.String()] <- msg:
			default:
			}
		}
	}()

	return func(method string, params any) string {
		id := "t-" + method + "-" + time.Now().Format("150405.000000")
		ch := make(chan jsonrpc.Message, 1)
		responses[id] = ch
		req, err := jsonrpc.NewRequest(id, method, params)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		data, _ := jsonrpc.Encode(req)
		if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
			t.Fatalf("write: %v", err)
		}
		select {
		case msg := <-ch:
			if msg.Error != nil {
				t.Fatalf("%s: %v", method, msg.Error)
			}
			return string(msg.Result)
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: no reply", method)
			return ""
		}
	}
}

var _ = context.Background
