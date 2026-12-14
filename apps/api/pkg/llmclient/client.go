package llmclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	sceneRefresh = 30 * time.Second
	sceneRetry   = 2 * time.Second
)

type sceneState struct {
	model string
	ready bool
}

type Client struct {
	base string
	key  string
	http *http.Client

	mu     sync.RWMutex
	scenes map[string]sceneState
}

func New(baseURL, key string) *Client {
	return &Client{base: strings.TrimRight(baseURL, "/"), key: key, http: &http.Client{}}
}

func (c *Client) Start(ctx context.Context) {
	loaded := c.refreshScenes(ctx) == nil
	if !loaded {
		slog.Warn("llm gateway: scene list not read yet, retrying")
	}
	go func() {
		for {
			wait := sceneRefresh
			if !loaded {
				wait = sceneRetry
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			err := c.refreshScenes(ctx)
			switch {
			case err == nil:
				if !loaded {
					slog.Info("llm gateway: scene list read")
				}
				loaded = true
			case loaded:
				slog.Warn("llm gateway: scene list, keeping the previous one", "err", err)
			}
		}
	}()
}

func (c *Client) Ready(scene string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.scenes[scene].ready
}

// Model is the scene's primary model, empty until the scene list is read.
func (c *Client) Model(scene string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.scenes[scene].model
}

func (c *Client) refreshScenes(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/models", nil)
	if err != nil {
		return err
	}
	resp, err := c.send(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var list struct {
		Data []struct {
			ID    string `json:"id"`
			Scene bool   `json:"scene"`
			Ready bool   `json:"ready"`
			Model string `json:"model"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return readError(ctx, err)
	}
	scenes := map[string]sceneState{}
	for _, m := range list.Data {
		if m.Scene {
			scenes[m.ID] = sceneState{model: m.Model, ready: m.Ready}
		}
	}
	c.mu.Lock()
	c.scenes = scenes
	c.mu.Unlock()
	return nil
}

func (c *Client) post(ctx context.Context, path string, body any) (*http.Response, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Kind: ErrKindBadRequest, Msg: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return nil, &Error{Kind: ErrKindBadRequest, Msg: err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	return c.send(req)
}

func (c *Client) postJSON(ctx context.Context, path string, body, out any) error {
	resp, err := c.post(ctx, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return readError(ctx, err)
	}
	return nil
}

func (c *Client) send(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, transportError(req.Context(), err)
	}
	if resp.StatusCode/100 != 2 {
		defer resp.Body.Close()
		return nil, statusError(resp)
	}
	return resp, nil
}

type ErrorKind string

const (
	ErrKindBadRequest      ErrorKind = "bad_request"
	ErrKindContentFiltered ErrorKind = "content_filtered"
	ErrKindTimeout         ErrorKind = "timeout"
	ErrKindCanceled        ErrorKind = "canceled"
	ErrKindNetwork         ErrorKind = "network"
	ErrKindUpstream        ErrorKind = "upstream"
	ErrKindMalformed       ErrorKind = "malformed"
	ErrKindModelNotFound   ErrorKind = "model_not_found"
	ErrKindNoRoute         ErrorKind = "no_route"
)

type Error struct {
	Kind   ErrorKind
	Status int
	Msg    string
}

func (e *Error) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("llm gateway http %d: %s", e.Status, e.Msg)
	}
	return fmt.Sprintf("llm gateway %s: %s", e.Kind, e.Msg)
}

func KindOf(err error) ErrorKind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

type wireError struct {
	Message string `json:"message"`
	Code    string `json:"code"`
}

func statusError(resp *http.Response) *Error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	e := &Error{Kind: ErrKindUpstream, Status: resp.StatusCode, Msg: strings.TrimSpace(string(raw))}
	var body struct {
		Error wireError `json:"error"`
	}
	if json.Unmarshal(raw, &body) == nil && body.Error.Message != "" {
		e.Msg = body.Error.Message
		if body.Error.Code != "" {
			e.Kind = ErrorKind(body.Error.Code)
		}
	}
	return e
}

func transportError(ctx context.Context, err error) *Error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return &Error{Kind: ErrKindCanceled, Msg: err.Error()}
	case errors.Is(err, context.DeadlineExceeded):
		return &Error{Kind: ErrKindTimeout, Msg: err.Error()}
	}
	return &Error{Kind: ErrKindNetwork, Msg: err.Error()}
}

func readError(ctx context.Context, err error) *Error {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if errors.As(err, &syn) || errors.As(err, &typ) {
		return &Error{Kind: ErrKindMalformed, Msg: err.Error()}
	}
	return transportError(ctx, err)
}
