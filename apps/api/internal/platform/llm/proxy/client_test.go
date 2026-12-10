package proxy_test

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"api/pkg/llmclient"

	"github.com/gofiber/fiber/v3"
)

func TestLLMClientSpeaksThisProxy(t *testing.T) {
	app, secret := setup(t)
	if app == nil {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := llmclient.New("http://"+ln.Addr().String()+"/v1", secret)
	c.Start(ctx)

	if !c.Ready("agent.web_search") || c.Ready("agent.vision") {
		t.Fatalf("ready web_search=%v vision=%v", c.Ready("agent.web_search"), c.Ready("agent.vision"))
	}

	call := llmclient.Call{
		Scene: "chat-a", AffinityKey: "conv-1", ToolChoice: llmclient.ToolChoiceAuto,
		Tools:    []llmclient.Tool{{Name: "search", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Messages: []llmclient.Message{{Role: llmclient.RoleUser, Content: "hi"}},
	}
	want := llmclient.ToolCall{ID: "c1", Name: "search", Arguments: `{"q":1}`}
	var events []llmclient.Event
	res, err := c.Chat(ctx, call, func(ev llmclient.Event) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ToolCalls) != 1 || res.ToolCalls[0] != want || res.FinishReason != "tool_calls" || res.Usage.InputTokens != 7 {
		t.Fatalf("streamed result = %+v", res)
	}
	if len(events) != 1 || events[0] != (llmclient.Event{Kind: llmclient.EventReasoning, Text: "think"}) {
		t.Fatalf("reasoning before a tool call must reach the caller: %+v", events)
	}
	if res, err = c.Chat(ctx, call, nil); err != nil || len(res.ToolCalls) != 1 || res.ToolCalls[0] != want || res.Reasoning != "think" {
		t.Fatalf("whole result = %+v, %v", res, err)
	}

	call.Scene = "nope"
	if _, err := c.Chat(ctx, call, func(llmclient.Event) {}); llmclient.KindOf(err) != "model_not_allowed" {
		t.Fatalf("a scene outside the key = %v", err)
	}

	found, err := c.WebSearch(ctx, "agent.web_search", "q", "")
	if err != nil || found.Text != "found" {
		t.Fatalf("web search = %+v, %v", found, err)
	}
	mod, err := c.Moderate(ctx, "mod-a", "x")
	if err != nil || !mod.Results[0].Flagged {
		t.Fatalf("moderate = %+v, %v", mod, err)
	}
	zero := 0.0
	plain := llmclient.Call{Scene: "chat-a", JSON: true, Temperature: &zero, Messages: []llmclient.Message{{Role: llmclient.RoleUser, Content: "hi"}}}
	if res, err := c.Chat(ctx, plain, nil); err != nil || res.Text != "hello" || res.Model != "served-x" {
		t.Fatalf("a JSON-mode call = %+v, %v", res, err)
	}
	if c.Model("agent.web_search") != "web-a" {
		t.Fatalf("scene model = %q", c.Model("agent.web_search"))
	}
	vecs, err := c.Embed(ctx, "emb-a", []string{"a"})
	if err != nil || len(vecs) != 1 || len(vecs[0]) != 2 {
		t.Fatalf("embed = %v, %v", vecs, err)
	}
}
