package upstream

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"api/pkg/llmclient"
)

// StatusError carries the upstream HTTP status so a caller can tell transient
// contention from a permanent failure. Cloudflare delivers its per-minute
// inference limit as a real 429 with body code 3021 — not as a 200 carrying an
// error object, and not as the 401 it returns when merely overloaded — so
// matching on the status is enough. The Error text is unchanged from the
// fmt.Errorf it replaced; log lines and their greps still match.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("upstream http %d: %s", e.Code, e.Body)
}

func IsRateLimited(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusTooManyRequests
}

type ChatResult struct {
	Content          string
	Channel          string
	FinishReason     string
	PromptTokens     int
	CompletionTokens int
}

type OmniResult struct {
	Flagged        bool
	Categories     map[string]bool
	CategoryScores map[string]float64
	Channel        string
}

const (
	SceneLLM  = "ai.moderation.llm"
	SceneOmni = "ai.moderation.omni"
)

type gateway interface {
	Ready(scene string) bool
	Model(scene string) string
	Chat(ctx context.Context, call llmclient.Call, onEvent func(llmclient.Event)) (llmclient.Result, error)
	Moderate(ctx context.Context, scene, input string) (llmclient.Moderation, error)
}

type Client struct {
	gw    gateway
	scene string
}

func NewClient(gw gateway, scene string) *Client { return &Client{gw: gw, scene: scene} }

func (c *Client) Configured() bool { return c.gw.Ready(c.scene) }

func (c *Client) Model() string { return c.gw.Model(c.scene) }

func typed(err error) error {
	var le *llmclient.Error
	if errors.As(err, &le) && le.Status > 0 {
		return &StatusError{Code: le.Status, Body: le.Msg}
	}
	return err
}

func (c *Client) ChatJSON(ctx context.Context, system, user string, maxTokens int) (ChatResult, error) {
	zero := 0.0
	res, err := c.gw.Chat(ctx, llmclient.Call{
		Scene: c.scene, JSON: true, MaxTokens: maxTokens, Temperature: &zero,
		Messages: []llmclient.Message{{Role: llmclient.RoleSystem, Content: system}, {Role: llmclient.RoleUser, Content: user}},
	}, nil)
	if err != nil {
		return ChatResult{}, typed(err)
	}
	channel := res.Model
	if channel == "" {
		channel = c.Model()
	}
	return ChatResult{Content: strings.TrimSpace(res.Text), Channel: channel, FinishReason: res.FinishReason,
		PromptTokens: res.Usage.InputTokens, CompletionTokens: res.Usage.OutputTokens}, nil
}

type OmniClient struct {
	gw    gateway
	scene string
}

func NewOmniClient(gw gateway, scene string) *OmniClient { return &OmniClient{gw: gw, scene: scene} }

func (c *OmniClient) Configured() bool { return c.gw.Ready(c.scene) }

func (c *OmniClient) Model() string { return c.gw.Model(c.scene) }

func (c *OmniClient) Moderate(ctx context.Context, input string) (OmniResult, error) {
	res, err := c.gw.Moderate(ctx, c.scene, input)
	if err != nil {
		return OmniResult{}, fmt.Errorf("omni: %w", typed(err))
	}
	channel := res.Model
	if channel == "" {
		channel = c.Model()
	}
	r := res.Results[0]
	return OmniResult{Flagged: r.Flagged, Categories: r.Categories, CategoryScores: r.CategoryScores, Channel: channel}, nil
}
