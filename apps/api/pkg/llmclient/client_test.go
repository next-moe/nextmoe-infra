package llmclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func gateway(t *testing.T, handle func(w http.ResponseWriter, body map[string]json.RawMessage)) (*Client, *[]map[string]json.RawMessage) {
	t.Helper()
	var seen []map[string]json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer nmk_test" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"a valid NextMoe gateway access key is required","type":"invalid_request_error","code":"invalid_api_key"}}`))
			return
		}
		body := map[string]json.RawMessage{"path": json.RawMessage(fmt.Sprintf("%q", r.URL.Path))}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seen = append(seen, body)
		handle(w, body)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/v1/", "nmk_test"), &seen
}

func sse(w http.ResponseWriter, frames ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, f := range frames {
		_, _ = fmt.Fprintf(w, "data: %s\n\n", f)
	}
}

func TestChatStreamsDeltasAndAssemblesToolCalls(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		sse(w,
			`{"choices":[{"delta":{"role":"assistant","content":""}}]}`,
			`{"choices":[{"delta":{"reasoning_content":"想一想"}}]}`,
			`{"choices":[{"delta":{"content":"好的"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c1","type":"function","function":{"name":"search","arguments":"{\"q\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"猫\"}"}}]}}]}`,
			`{"model":"served-x","choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3}}`,
			"[DONE]")
	})
	var events []Event
	res, err := c.Chat(context.Background(), Call{
		Scene: "agent.assistant", AffinityKey: "42", MaxTokens: 64, ToolChoice: ToolChoiceAuto,
		Tools: []Tool{{Name: "search", Description: "d", Parameters: json.RawMessage(`{"type":"object"}`)}},
		Messages: []Message{
			{Role: RoleSystem, Content: "sys"},
			{Role: RoleUser, Raw: json.RawMessage(`[{"type":"text","text":"hi"}]`)},
			{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c0", Name: "search", Arguments: "{}"}}},
			{Role: RoleTool, ToolCallID: "c0", Content: "[]"},
		},
	}, func(ev Event) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != (Event{EventReasoning, "想一想"}) || events[1] != (Event{EventText, "好的"}) {
		t.Fatalf("events = %+v", events)
	}
	want := ToolCall{ID: "c1", Name: "search", Arguments: `{"q":"猫"}`}
	if res.Text != "好的" || res.Reasoning != "想一想" || len(res.ToolCalls) != 1 || res.ToolCalls[0] != want ||
		res.FinishReason != "tool_calls" || res.Model != "served-x" || res.Usage != (Usage{12, 3}) {
		t.Fatalf("result = %+v", res)
	}

	body := (*seen)[0]
	for k, v := range map[string]string{
		"path": `"/v1/chat/completions"`, "model": `"agent.assistant"`, "user": `"42"`, "stream": `true`,
		"stream_options": `{"include_usage":true}`, "max_tokens": `64`, "tool_choice": `"auto"`,
		"tools": `[{"type":"function","function":{"name":"search","description":"d","parameters":{"type":"object"}}}]`,
		"messages": `[{"role":"system","content":"sys"},{"role":"user","content":[{"type":"text","text":"hi"}]},` +
			`{"role":"assistant","content":"","tool_calls":[{"id":"c0","type":"function","function":{"name":"search","arguments":"{}"}}]},` +
			`{"role":"tool","content":"[]","tool_call_id":"c0"}]`,
	} {
		if string(body[k]) != v {
			t.Errorf("request %s = %s, want %s", k, body[k], v)
		}
	}
}

func TestChatWithoutEventsAsksForTheWholeAnswer(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		_, _ = w.Write([]byte(`{"model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"标题","reasoning_content":"r",
			"tool_calls":[{"id":"a","type":"function","function":{"name":"x","arguments":"{}"}},{"id":"b","type":"function","function":{"name":"y","arguments":"{}"}}]},
			"finish_reason":"stop"}],"usage":{"prompt_tokens":4,"completion_tokens":2}}`))
	})
	res, err := c.Chat(context.Background(), Call{Scene: "agent.title", Messages: []Message{{Role: RoleUser, Content: "x"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "标题" || res.Reasoning != "r" || len(res.ToolCalls) != 2 || res.ToolCalls[1].ID != "b" || res.Usage != (Usage{4, 2}) {
		t.Fatalf("result = %+v", res)
	}
	if _, streamed := (*seen)[0]["stream"]; streamed {
		t.Fatalf("a call without events must not stream: %s", (*seen)[0]["stream"])
	}
}

func TestChatErrorsCarryTheGatewayKind(t *testing.T) {
	ctx := context.Background()
	call := Call{Scene: "agent.assistant", Messages: []Message{{Role: RoleUser, Content: "x"}}}
	c, _ := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"every route is at its limit","type":"invalid_request_error","code":"rate_limit"}}`))
	})
	_, err := c.Chat(ctx, call, func(Event) {})
	if KindOf(err) != "rate_limit" || !strings.Contains(err.Error(), "429") {
		t.Fatalf("an error before the stream = %v", err)
	}

	c, _ = gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		sse(w, `{"choices":[{"delta":{"content":"半句"}}]}`,
			`{"error":{"message":"finish_reason content_filter","type":"api_error","code":"content_filtered"}}`, "[DONE]")
	})
	res, err := c.Chat(ctx, call, func(Event) {})
	if KindOf(err) != ErrKindContentFiltered || res.Text != "半句" {
		t.Fatalf("an error inside the stream = %v, text %q", err, res.Text)
	}

	c, _ = gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		sse(w, `{"choices":[{"delta":{"content":"断"}}]}`)
	})
	if _, err := c.Chat(ctx, call, func(Event) {}); KindOf(err) != ErrKindNetwork {
		t.Fatalf("a stream cut before [DONE] = %v", err)
	}

	c, _ = gateway(t, nil)
	c.key = "nmk_wrong"
	if _, err := c.Chat(ctx, call, nil); KindOf(err) != "invalid_api_key" {
		t.Fatalf("a wrong key = %v", err)
	}
}

func TestReadyFollowsTheSceneList(t *testing.T) {
	c, _ := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"chat-a","object":"model","kind":"chat"},
			{"id":"agent.web_search","kind":"search","scene":true,"ready":true,"model":"grok-search"},
			{"id":"agent.vision","kind":"chat","scene":true,"ready":false,"model":"vl-a"}]}`))
	})
	if err := c.refreshScenes(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !c.Ready("agent.web_search") || c.Ready("agent.vision") || c.Ready("chat-a") || c.Ready("agent.memory") {
		t.Fatalf("scenes = %v", c.scenes)
	}
	if c.Model("agent.web_search") != "grok-search" || c.Model("agent.vision") != "vl-a" || c.Model("chat-a") != "" {
		t.Fatalf("scenes = %v", c.scenes)
	}
}

func TestStartKeepsRetryingUntilTheGatewayAnswers(t *testing.T) {
	var up atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !up.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"ai.moderation.llm","scene":true,"ready":true}]}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL+"/v1", "nmk_test")
	c.Start(t.Context())
	if c.Ready("ai.moderation.llm") {
		t.Fatal("ready before the gateway answered")
	}
	up.Store(true)
	deadline := time.Now().Add(3 * sceneRetry)
	for !c.Ready("ai.moderation.llm") {
		if time.Now().After(deadline) {
			t.Fatal("the scene list was not read again soon after the gateway came up")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestJSONModeAndTemperatureReachTheWire(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		_, _ = w.Write([]byte(`{"model":"glm","choices":[{"message":{"content":"{}"},"finish_reason":"stop"}]}`))
	})
	zero := 0.0
	if _, err := c.Chat(context.Background(), Call{Scene: "ai.moderation.llm", JSON: true, Temperature: &zero,
		Messages: []Message{{Role: RoleUser, Content: "x"}}}, nil); err != nil {
		t.Fatal(err)
	}
	body := (*seen)[0]
	if string(body["response_format"]) != `{"type":"json_object"}` || string(body["temperature"]) != "0" {
		t.Fatalf("body = %s / %s", body["response_format"], body["temperature"])
	}
	if _, err := c.Chat(context.Background(), Call{Scene: "s", Messages: []Message{{Role: RoleUser, Content: "x"}}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := (*seen)[1]["temperature"]; ok {
		t.Fatal("an unset temperature must stay off the wire")
	}
	if _, ok := (*seen)[1]["response_format"]; ok {
		t.Fatal("JSON mode must stay off the wire unless asked for")
	}
}

func TestModerateReadsResults(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, body map[string]json.RawMessage) {
		if string(body["input"]) == `"empty"` {
			_, _ = w.Write([]byte(`{"results":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"model":"omni-moderation-2024-09-26","results":[{"flagged":true,"categories":{"sexual":true},"category_scores":{"sexual":0.91}}]}`))
	})
	got, err := c.Moderate(context.Background(), "ai.moderation.omni", "text")
	if err != nil || got.Model != "omni-moderation-2024-09-26" || !got.Results[0].Flagged || got.Results[0].CategoryScores["sexual"] != 0.91 {
		t.Fatalf("got %+v err %v", got, err)
	}
	if b := (*seen)[0]; string(b["path"]) != `"/v1/moderations"` || string(b["model"]) != `"ai.moderation.omni"` || string(b["input"]) != `"text"` {
		t.Fatalf("request = %v", b)
	}
	if _, err := c.Moderate(context.Background(), "ai.moderation.omni", "empty"); KindOf(err) != ErrKindMalformed {
		t.Fatalf("no results = %v", err)
	}
}

func TestWebSearchKeepsTextAndDedupesCitations(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		_, _ = w.Write([]byte(`{"output":[
			{"type":"reasoning"},
			{"type":"web_search_call","action":{"type":"search","query":"galgame 2026"}},
			{"type":"message","content":[{"type":"output_text","text":"今天是 2026年10月28日。[[1]](https://a.example/x)",
				"annotations":[
					{"type":"url_citation","url":"https://a.example/x","title":"1"},
					{"type":"url_citation","url":"https://www.b.example/y","title":"B 站新闻"},
					{"type":"url_citation","url":"https://a.example/x","title":"1"}
				]}]}
		],"usage":{"input_tokens":120,"output_tokens":30}}`))
	})
	got, err := c.WebSearch(context.Background(), "agent.web_search", "今天几号", "最多检索两次")
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "今天是 2026年10月28日。[[1]](https://a.example/x)" {
		t.Fatalf("text = %q", got.Text)
	}
	want := []Citation{{URL: "https://a.example/x", Title: "a.example"}, {URL: "https://www.b.example/y", Title: "B 站新闻"}}
	if len(got.Citations) != len(want) || got.Citations[0] != want[0] || got.Citations[1] != want[1] {
		t.Fatalf("citations = %+v", got.Citations)
	}
	body := (*seen)[0]
	if string(body["path"]) != `"/v1/responses"` || string(body["model"]) != `"agent.web_search"` || string(body["input"]) != `"今天几号"` ||
		string(body["instructions"]) != `"最多检索两次"` || string(body["tools"]) != `[{"type":"web_search"}]` {
		t.Fatalf("request = %v", body)
	}
}

func TestEmbedOrdersVectorsByIndex(t *testing.T) {
	c, seen := gateway(t, func(w http.ResponseWriter, _ map[string]json.RawMessage) {
		_, _ = w.Write([]byte(`{"data":[{"index":1,"embedding":[3,4]},{"index":0,"embedding":[1,2]}]}`))
	})
	vecs, err := c.Embed(context.Background(), "agent.embed", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][0] != 3 {
		t.Fatalf("vectors = %v", vecs)
	}
	if string((*seen)[0]["input"]) != `["a","b"]` || string((*seen)[0]["model"]) != `"agent.embed"` {
		t.Fatalf("request = %v", (*seen)[0])
	}
	if _, err := c.Embed(context.Background(), "agent.embed", []string{"a"}); KindOf(err) != ErrKindMalformed {
		t.Fatalf("a count mismatch = %v", err)
	}
}
