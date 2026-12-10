package upstream

import (
	"context"
	"strings"
	"testing"

	"api/pkg/llmclient"
)

type fakeGateway struct {
	ready     bool
	chatFn    func(llmclient.Call) (llmclient.Result, error)
	mod       llmclient.Moderation
	modErr    error
	lastCall  llmclient.Call
	lastScene string
	lastInput string
}

func (f *fakeGateway) Ready(string) bool { return f.ready }

func (f *fakeGateway) Model(string) string {
	if !f.ready {
		return ""
	}
	return "glm-5.2"
}

func (f *fakeGateway) Chat(_ context.Context, call llmclient.Call, _ func(llmclient.Event)) (llmclient.Result, error) {
	f.lastCall = call
	return f.chatFn(call)
}

func (f *fakeGateway) Moderate(_ context.Context, scene, input string) (llmclient.Moderation, error) {
	f.lastScene, f.lastInput = scene, input
	return f.mod, f.modErr
}

func TestChatJSONGoesThroughTheSceneAsJSONAtTemperatureZero(t *testing.T) {
	gw := &fakeGateway{ready: true, chatFn: func(llmclient.Call) (llmclient.Result, error) {
		return llmclient.Result{Text: " {\"label\":\"safe\"} ", Model: "@cf/zai-org/glm-5.2", Usage: llmclient.Usage{InputTokens: 9, OutputTokens: 4}}, nil
	}}
	c := NewClient(gw, SceneLLM)
	if !c.Configured() || c.Model() != "glm-5.2" {
		t.Fatal("a ready scene is configured and reports its primary model")
	}
	res, err := c.ChatJSON(context.Background(), "sys", "user", 64)
	if err != nil || res.Content != `{"label":"safe"}` || res.Channel != "@cf/zai-org/glm-5.2" || res.PromptTokens != 9 || res.CompletionTokens != 4 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if call := gw.lastCall; call.Scene != SceneLLM || !call.JSON || call.MaxTokens != 64 || call.Temperature == nil || *call.Temperature != 0 {
		t.Fatalf("call = %+v", call)
	}
}

func TestChatJSONRateLimitIsTyped(t *testing.T) {
	gw := &fakeGateway{ready: true, chatFn: func(llmclient.Call) (llmclient.Result, error) {
		return llmclient.Result{}, &llmclient.Error{Kind: "rate_limit", Status: 429, Msg: `{"errors":[{"code":3021}]}`}
	}}
	_, err := NewClient(gw, SceneLLM).ChatJSON(context.Background(), "s", "u", 8)
	if !IsRateLimited(err) || !strings.HasPrefix(err.Error(), "upstream http 429: ") {
		t.Fatalf("a 429 must stay typed and keep its log text: %v", err)
	}
}

func TestChatJSONOtherStatusIsNotRateLimited(t *testing.T) {
	gw := &fakeGateway{ready: true, chatFn: func(llmclient.Call) (llmclient.Result, error) {
		return llmclient.Result{}, &llmclient.Error{Kind: "auth", Status: 401, Msg: "unauthorized"}
	}}
	_, err := NewClient(gw, SceneLLM).ChatJSON(context.Background(), "s", "u", 8)
	// Cloudflare has been seen answering 401 when merely overloaded. Retrying
	// that would mask a genuine credential failure, so it must not be retried.
	if err == nil || IsRateLimited(err) {
		t.Fatalf("401 must not count as rate limited: %v", err)
	}
}

func TestOmniReadsTheFirstResult(t *testing.T) {
	gw := &fakeGateway{ready: true, mod: llmclient.Moderation{Model: "omni-moderation-2024-09-26", Results: []llmclient.ModerationResult{
		{Flagged: true, Categories: map[string]bool{"sexual": true}, CategoryScores: map[string]float64{"sexual": 0.91}},
	}}}
	c := NewOmniClient(gw, SceneOmni)
	res, err := c.Moderate(context.Background(), "text")
	if err != nil || !res.Flagged || !res.Categories["sexual"] || res.CategoryScores["sexual"] != 0.91 || res.Channel != "omni-moderation-2024-09-26" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if gw.lastInput != "text" || gw.lastScene != SceneOmni {
		t.Fatalf("scene=%q input=%q", gw.lastScene, gw.lastInput)
	}
	if (&OmniClient{gw: &fakeGateway{}, scene: "x"}).Configured() {
		t.Fatal("a scene without routes is not configured")
	}
}
