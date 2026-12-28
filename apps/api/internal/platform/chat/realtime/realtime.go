package realtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"api/internal/platform/chat/service"

	"github.com/golang-jwt/jwt/v5"
)

const (
	Namespace      = "user"
	GroupNamespace = "group"

	// Centrifugo's client.channel_limit must stay above the 200 groups a person
	// can be in: at its default of 128 a token with more never connects.
	maxBatch = 500
)

func Channel(uid int64) string { return Namespace + ":" + strconv.FormatInt(uid, 10) }

// ReaderChannel carries what concerns one person and a group. It is named only
// in the token of a client that handles groups.
func ReaderChannel(uid int64) string { return Channel(uid) + ":groups" }

func GroupChannel(conversationID int64) string {
	return GroupNamespace + ":" + strconv.FormatInt(conversationID, 10)
}

// groupUser is who Centrifugo takes a connection that handles groups to be.
// Centrifugo subscribes every connection of a user at once, so under one name
// a tab still running the 1.2.0 client got group pushes, and threw on them.
func groupUser(uid int64) string { return "groups:" + strconv.FormatInt(uid, 10) }

type TokenIssuer struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenIssuer(secret string, ttl time.Duration) *TokenIssuer {
	if secret == "" {
		return nil
	}
	return &TokenIssuer{secret: []byte(secret), ttl: ttl}
}

// The channels claim subscribes the connection on the server side: a client
// never names a channel, so it cannot name someone else's.
//
// exp only bounds how long the token can open a connection; the connection
// itself lives until expire_at. With one 15-minute limit for both, someone
// removed from a group got back onto its channel by reconnecting.
//
// groups is nil for a client that does not handle them.
func (t *TokenIssuer) Issue(uid int64, groups []int64, now time.Time) (string, time.Time, error) {
	exp := now.Add(t.ttl)
	channels := []string{Channel(uid)}
	user := strconv.FormatInt(uid, 10)
	if groups != nil {
		user = groupUser(uid)
		channels = append(channels, ReaderChannel(uid))
	}
	for _, id := range groups {
		channels = append(channels, GroupChannel(id))
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":       user,
		"iat":       now.Unix(),
		"exp":       now.Add(min(t.ttl, service.RealtimeTokenLifetime)).Unix(),
		"expire_at": exp.Unix(),
		"channels":  channels,
	})
	signed, err := tok.SignedString(t.secret)
	return signed, exp, err
}

type Centrifugo struct {
	apiURL string
	apiKey string
	http   *http.Client
	queue  chan job
}

// job is one step for Centrifugo. Every step goes through one queue, so a
// subscription takes effect between the pushes it was made between.
type job struct {
	deliveries []service.Delivery

	group       int64
	data        any
	subscribe   []int64
	unsubscribe []int64
}

func NewCentrifugo(apiURL, apiKey string) *Centrifugo {
	if apiURL == "" || apiKey == "" {
		return nil
	}
	return &Centrifugo{
		apiURL: strings.TrimRight(apiURL, "/"), apiKey: apiKey,
		http:  &http.Client{Timeout: 5 * time.Second},
		queue: make(chan job, 1024),
	}
}

// A full queue drops the batch; clients recover it from their update stream.
func (c *Centrifugo) Publish(_ context.Context, deliveries []service.Delivery) {
	if len(deliveries) > 0 {
		c.enqueue(job{deliveries: deliveries})
	}
}

func (c *Centrifugo) PublishGroup(_ context.Context, conversationID int64, data any) {
	c.enqueue(job{group: conversationID, data: data})
}

func (c *Centrifugo) Subscribe(_ context.Context, conversationID int64, userIDs []int64) {
	c.enqueue(job{group: conversationID, subscribe: userIDs})
}

func (c *Centrifugo) Unsubscribe(_ context.Context, conversationID int64, userIDs []int64) {
	c.enqueue(job{group: conversationID, unsubscribe: userIDs})
}

func (c *Centrifugo) enqueue(j job) {
	select {
	case c.queue <- j:
	default:
		slog.Warn("chat realtime queue full; dropping a step", "deliveries", len(j.deliveries), "group", j.group)
	}
}

func (c *Centrifugo) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case first := <-c.queue:
			cmds := commands(c.drain(first))
			for start := 0; start < len(cmds); start += maxBatch {
				part := cmds[start:min(start+maxBatch, len(cmds))]
				err := c.send(ctx, part)
				if err != nil {
					// Everyone watching a group notices a lost push at the same moment
					// and asks for the updates again; a repeated one is ignored.
					err = c.send(ctx, part)
				}
				if err != nil {
					slog.Warn("chat realtime publish failed", "commands", len(part), "err", err)
				}
			}
		}
	}
}

func (c *Centrifugo) drain(first job) []job {
	jobs := []job{first}
	for len(jobs) < maxBatch {
		select {
		case j := <-c.queue:
			jobs = append(jobs, j)
		default:
			return jobs
		}
	}
	return jobs
}

type publishCommand struct {
	Channel string `json:"channel"`
	Data    any    `json:"data"`
}

type membershipCommand struct {
	User    string `json:"user"`
	Channel string `json:"channel"`
}

type command struct {
	Publish     *publishCommand    `json:"publish,omitempty"`
	Subscribe   *membershipCommand `json:"subscribe,omitempty"`
	Unsubscribe *membershipCommand `json:"unsubscribe,omitempty"`
}

// commands writes the steps out in order, joining updates of one group that
// piled up while the last request was in flight into a single push.
func commands(jobs []job) []command {
	var out []command
	open := map[int64]int{}
	for _, j := range jobs {
		for _, d := range j.deliveries {
			channel := Channel(d.UserID)
			if d.Groups {
				channel = ReaderChannel(d.UserID)
			}
			out = append(out, command{Publish: &publishCommand{Channel: channel, Data: d.Data}})
		}
		if j.group == 0 {
			continue
		}
		channel := GroupChannel(j.group)
		for _, id := range j.unsubscribe {
			delete(open, j.group)
			out = append(out, command{Unsubscribe: &membershipCommand{User: groupUser(id), Channel: channel}})
		}
		for _, id := range j.subscribe {
			delete(open, j.group)
			out = append(out, command{Subscribe: &membershipCommand{User: groupUser(id), Channel: channel}})
		}
		if j.data == nil {
			continue
		}
		push, isUpdates := j.data.(service.GroupPush)
		if at, ok := open[j.group]; ok && isUpdates {
			if last := out[at].Publish.Data.(service.GroupPush); last.Fits(push) {
				out[at].Publish.Data = last.Join(push)
				continue
			}
		}
		out = append(out, command{Publish: &publishCommand{Channel: channel, Data: j.data}})
		if isUpdates {
			open[j.group] = len(out) - 1
		}
	}
	return out
}

func (c *Centrifugo) send(ctx context.Context, cmds []command) error {
	body, err := json.Marshal(map[string]any{"commands": cmds})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+"/api/batch", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", c.apiKey)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Error   *apiError `json:"error"`
		Replies []struct {
			Error *apiError `json:"error"`
		} `json:"replies"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("decode reply: %w", err)
	}
	if out.Error != nil {
		return out.Error
	}
	failed := 0
	var first *apiError
	for _, r := range out.Replies {
		if r.Error != nil {
			failed++
			if first == nil {
				first = r.Error
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d commands failed, first: %w", failed, len(cmds), first)
	}
	return nil
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return fmt.Sprintf("centrifugo error %d: %s", e.Code, e.Message) }
