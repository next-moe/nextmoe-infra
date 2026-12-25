package realtime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/service"

	"github.com/golang-jwt/jwt/v5"
)

func TestSendBatchesOnePublishPerUser(t *testing.T) {
	var got struct {
		Commands []struct {
			Publish struct {
				Channel string          `json:"channel"`
				Data    json.RawMessage `json:"data"`
			} `json:"publish"`
		} `json:"commands"`
	}
	var key, path string
	var rawBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, path = r.Header.Get("X-API-Key"), r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		rawBody = raw
		_ = json.Unmarshal(raw, &got)
		_, _ = w.Write([]byte(`{"replies":[{"publish":{}},{"publish":{}}]}`))
	}))
	defer srv.Close()

	c := NewCentrifugo(srv.URL+"/", "k")
	err := c.send(context.Background(), commands([]job{{deliveries: []service.Delivery{
		{UserID: 1, Data: map[string]any{"type": "typing"}},
		{UserID: 2, Data: map[string]any{"type": "typing"}},
	}}}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawBody), "parallel") {
		t.Fatal("a batch must run in order: parallel lets one user's updates arrive reversed")
	}
	if key != "k" || path != "/api/batch" {
		t.Fatalf("key %q path %q", key, path)
	}
	if len(got.Commands) != 2 || got.Commands[0].Publish.Channel != "user:1" || got.Commands[1].Publish.Channel != "user:2" {
		t.Fatalf("commands: %+v", got.Commands)
	}
}

func TestSendReportsCentrifugoErrors(t *testing.T) {
	for name, body := range map[string]string{
		"top level": `{"error":{"code":101,"message":"unauthorized"}}`,
		"one reply": `{"replies":[{"publish":{}},{"error":{"code":102,"message":"unknown channel"}}]}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
		err := NewCentrifugo(srv.URL, "k").send(context.Background(), commands([]job{{deliveries: []service.Delivery{{UserID: 1}, {UserID: 2}}}}))
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), "centrifugo error") {
			t.Errorf("%s: want the Centrifugo error surfaced, got %v", name, err)
		}
	}
}

func TestPublishNeverBlocks(t *testing.T) {
	c := NewCentrifugo("http://unused", "k")
	for i := 0; i < cap(c.queue)+10; i++ {
		c.Publish(context.Background(), []service.Delivery{{UserID: 1}})
	}
	if len(c.queue) != cap(c.queue) {
		t.Fatalf("queue %d/%d", len(c.queue), cap(c.queue))
	}
	if NewCentrifugo("", "k") != nil || NewCentrifugo("http://x", "") != nil {
		t.Fatal("an unconfigured Centrifugo is nil")
	}
}

func push(id string, seqs ...int64) service.GroupPush {
	p := service.GroupPush{Type: "group_updates", ConversationID: id, Users: []dto.User{{ID: "1"}, {ID: id}}}
	for _, seq := range seqs {
		p.Updates = append(p.Updates, dto.GroupUpdate{UpdateSeq: seq})
	}
	return p
}

func TestPiledUpGroupUpdatesLeaveAsOnePush(t *testing.T) {
	cmds := commands([]job{
		{group: 7, data: push("7", 1)},
		{group: 8, data: push("8", 1)},
		{group: 7, data: push("7", 2, 3)},
		{group: 7, data: map[string]any{"type": "typing"}},
		{group: 7, data: push("7", 4)},
	})
	if len(cmds) != 3 {
		t.Fatalf("want one push per group and the typing one, got %d", len(cmds))
	}
	var seqs []int64
	first := cmds[0].Publish.Data.(service.GroupPush)
	for _, u := range first.Updates {
		seqs = append(seqs, u.UpdateSeq)
	}
	if cmds[0].Publish.Channel != "group:7" || !slices.Equal(seqs, []int64{1, 2, 3, 4}) {
		t.Fatalf("%s carries %v", cmds[0].Publish.Channel, seqs)
	}
	if len(first.Users) != 2 {
		t.Fatalf("each user once, got %v", first.Users)
	}
}

func TestMembershipTakesEffectBetweenPushes(t *testing.T) {
	var got []string
	for _, c := range commands([]job{
		{group: 7, data: push("7", 1)},
		{group: 7, unsubscribe: []int64{5}},
		{group: 7, data: push("7", 2)},
		{group: 7, subscribe: []int64{6}},
		{group: 7, data: push("7", 3)},
	}) {
		switch {
		case c.Publish != nil:
			got = append(got, "publish")
		case c.Unsubscribe != nil:
			got = append(got, "-"+c.Unsubscribe.User)
		case c.Subscribe != nil:
			got = append(got, "+"+c.Subscribe.User)
		}
	}
	if want := []string{"publish", "-groups:5", "publish", "+groups:6", "publish"}; !slices.Equal(got, want) {
		t.Fatalf("want %v, got %v: someone removed must not get what came after", want, got)
	}
}

func TestALostPushIsSentAgain(t *testing.T) {
	calls := make(chan struct{}, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls <- struct{}{}
		if len(calls) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"replies":[{"publish":{}}]}`))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := NewCentrifugo(srv.URL, "k")
	c.PublishGroup(ctx, 7, push("7", 1))
	go c.Run(ctx)
	deadline := time.After(3 * time.Second)
	for len(calls) < 2 {
		select {
		case <-deadline:
			t.Fatalf("%d calls", len(calls))
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func TestTokenOpensAConnectionForAMinuteAndKeepsItLonger(t *testing.T) {
	now := time.Now()
	raw, exp, err := NewTokenIssuer("secret", 15*time.Minute).Issue(3, []int64{7, 9}, now)
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return []byte("secret"), nil }); err != nil {
		t.Fatal(err)
	}
	if got := int64(claims["exp"].(float64)); got != now.Add(service.RealtimeTokenLifetime).Unix() {
		t.Errorf("exp is %d s away: a removed member could reconnect with it that long", got-now.Unix())
	}
	if got := int64(claims["expire_at"].(float64)); got != exp.Unix() || exp.Sub(now) != 15*time.Minute {
		t.Errorf("expire_at %d, answered %v", got, exp)
	}
	if claims["sub"] != "groups:3" {
		t.Errorf("sub %v", claims["sub"])
	}
	if got := claims["channels"].([]any); len(got) != 4 || got[0] != "user:3" || got[1] != "user:3:groups" || got[2] != "group:7" || got[3] != "group:9" {
		t.Errorf("channels %v", got)
	}
}

// Joining a group subscribes by user, so a client that does not handle groups
// must be another user to Centrifugo than one that does.
func TestAClientWithoutGroupsIsAnotherUserToCentrifugo(t *testing.T) {
	sub := func(groups []int64) any {
		raw, _, err := NewTokenIssuer("secret", time.Minute).Issue(3, groups, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		claims := jwt.MapClaims{}
		if _, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return []byte("secret"), nil }); err != nil {
			t.Fatal(err)
		}
		return claims["sub"]
	}
	private := commands([]job{{deliveries: []service.Delivery{{UserID: 3}, {UserID: 3, Groups: true}}}})
	if private[0].Publish.Channel != "user:3" || private[1].Publish.Channel != "user:3:groups" {
		t.Errorf("a client without groups throws on group_read: %+v %+v", private[0].Publish, private[1].Publish)
	}
	joined := commands([]job{{group: 7, subscribe: []int64{3}}})[0].Subscribe.User
	if sub(nil) == joined || sub([]int64{}) != joined {
		t.Fatalf("without groups %v, with (none yet) %v, joining subscribes %v", sub(nil), sub([]int64{}), joined)
	}
}
