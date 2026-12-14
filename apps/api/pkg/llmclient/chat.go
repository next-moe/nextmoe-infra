package llmclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Message struct {
	Role       Role
	Content    string
	Raw        json.RawMessage
	ToolCalls  []ToolCall
	ToolCallID string
}

type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

const ToolChoiceAuto = "auto"

type Call struct {
	Scene       string
	AffinityKey string
	Messages    []Message
	Tools       []Tool
	ToolChoice  string
	MaxTokens   int
	JSON        bool
	Temperature *float64
}

type EventKind int

const (
	EventText EventKind = iota
	EventReasoning
)

type Event struct {
	Kind EventKind
	Text string
}

type Usage struct {
	InputTokens  int
	OutputTokens int
}

type Result struct {
	Text         string
	Reasoning    string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        Usage
	Model        string
}

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function wireFunction `json:"function"`
}

type wireTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
	} `json:"function"`
}

type wireMessage struct {
	Role       Role            `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCalls  []wireToolCall  `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
}

type wireUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

func (u wireUsage) usage() Usage {
	return Usage{InputTokens: u.PromptTokens, OutputTokens: u.CompletionTokens}
}

type chatRequest struct {
	Model          string            `json:"model"`
	Messages       []wireMessage     `json:"messages"`
	Tools          []wireTool        `json:"tools,omitempty"`
	ToolChoice     string            `json:"tool_choice,omitempty"`
	MaxTokens      int               `json:"max_tokens,omitempty"`
	Temperature    *float64          `json:"temperature,omitempty"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
	User           string            `json:"user,omitempty"`
	Stream         bool              `json:"stream,omitempty"`
	StreamOptions  map[string]bool   `json:"stream_options,omitempty"`
}

func (call Call) request(stream bool) chatRequest {
	req := chatRequest{Model: call.Scene, ToolChoice: call.ToolChoice, MaxTokens: call.MaxTokens, Temperature: call.Temperature,
		User: call.AffinityKey, Stream: stream}
	if call.JSON {
		req.ResponseFormat = map[string]string{"type": "json_object"}
	}
	if stream {
		req.StreamOptions = map[string]bool{"include_usage": true}
	}
	for _, m := range call.Messages {
		w := wireMessage{Role: m.Role, Content: m.Raw, ToolCallID: m.ToolCallID}
		if len(w.Content) == 0 {
			w.Content, _ = json.Marshal(m.Content)
		}
		for _, tc := range m.ToolCalls {
			w.ToolCalls = append(w.ToolCalls, wireToolCall{ID: tc.ID, Type: "function", Function: wireFunction{Name: tc.Name, Arguments: tc.Arguments}})
		}
		req.Messages = append(req.Messages, w)
	}
	for _, t := range call.Tools {
		w := wireTool{Type: "function"}
		w.Function.Name, w.Function.Description, w.Function.Parameters = t.Name, t.Description, t.Parameters
		req.Tools = append(req.Tools, w)
	}
	return req
}

func (c *Client) Chat(ctx context.Context, call Call, onEvent func(Event)) (Result, error) {
	if onEvent == nil {
		return c.chatOnce(ctx, call)
	}
	resp, err := c.post(ctx, "/chat/completions", call.request(true))
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	return readStream(ctx, resp.Body, onEvent)
}

func (c *Client) chatOnce(ctx context.Context, call Call) (Result, error) {
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content          string         `json:"content"`
				ReasoningContent string         `json:"reasoning_content"`
				ToolCalls        []wireToolCall `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage wireUsage `json:"usage"`
	}
	if err := c.postJSON(ctx, "/chat/completions", call.request(false), &out); err != nil {
		return Result{}, err
	}
	res := Result{Model: out.Model, Usage: out.Usage.usage()}
	if len(out.Choices) == 0 {
		return res, &Error{Kind: ErrKindMalformed, Msg: "a completion without choices"}
	}
	ch := out.Choices[0]
	res.Text, res.Reasoning, res.FinishReason = ch.Message.Content, ch.Message.ReasoningContent, ch.FinishReason
	acc := toolAccumulator{}
	acc.add(ch.Message.ToolCalls)
	res.ToolCalls = acc.calls
	return res, nil
}

type toolAccumulator struct {
	calls []ToolCall
	at    map[int]int
}

func (a *toolAccumulator) add(deltas []wireToolCall) {
	if a.at == nil {
		a.at = map[int]int{}
	}
	for _, d := range deltas {
		pos, ok := -1, false
		if d.Index != nil {
			pos, ok = a.at[*d.Index]
		}
		if !ok {
			pos = len(a.calls)
			a.calls = append(a.calls, ToolCall{})
			if d.Index != nil {
				a.at[*d.Index] = pos
			}
		}
		cur := &a.calls[pos]
		if d.ID != "" {
			cur.ID = d.ID
		}
		cur.Name += d.Function.Name
		cur.Arguments += d.Function.Arguments
	}
}

type chatChunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Delta struct {
			Content          string         `json:"content"`
			ReasoningContent string         `json:"reasoning_content"`
			ToolCalls        []wireToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *wireUsage `json:"usage"`
	Error *wireError `json:"error"`
}

func readStream(ctx context.Context, body io.Reader, onEvent func(Event)) (Result, error) {
	var res Result
	var text, reasoning strings.Builder
	tools := toolAccumulator{}
	finish := func() Result {
		res.Text, res.Reasoning, res.ToolCalls = text.String(), reasoning.String(), tools.calls
		return res
	}
	rd := bufio.NewReaderSize(body, 64<<10)
	for {
		line, err := rd.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			if err == io.EOF {
				return finish(), &Error{Kind: ErrKindNetwork, Msg: "stream ended without [DONE]"}
			}
			return finish(), transportError(ctx, err)
		}
		data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if len(data) == 0 {
			continue
		}
		if string(data) == "[DONE]" {
			return finish(), nil
		}
		var ch chatChunk
		if err := json.Unmarshal(data, &ch); err != nil {
			return finish(), &Error{Kind: ErrKindMalformed, Msg: "bad stream frame: " + err.Error()}
		}
		if ch.Error != nil {
			kind := ErrKindUpstream
			if ch.Error.Code != "" {
				kind = ErrorKind(ch.Error.Code)
			}
			return finish(), &Error{Kind: kind, Msg: ch.Error.Message}
		}
		if ch.Model != "" {
			res.Model = ch.Model
		}
		if ch.Usage != nil {
			res.Usage = ch.Usage.usage()
		}
		for _, choice := range ch.Choices {
			d := choice.Delta
			if d.ReasoningContent != "" {
				reasoning.WriteString(d.ReasoningContent)
				onEvent(Event{Kind: EventReasoning, Text: d.ReasoningContent})
			}
			if d.Content != "" {
				text.WriteString(d.Content)
				onEvent(Event{Kind: EventText, Text: d.Content})
			}
			tools.add(d.ToolCalls)
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				res.FinishReason = *choice.FinishReason
			}
		}
	}
}
