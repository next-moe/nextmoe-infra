package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"api/internal/platform/chat/realtime"
	"api/internal/platform/chat/service"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

// Tokens for uid 1 carry the creator role, for uid 9 an administrator's.
func newGroupApp(t *testing.T) (*fiber.App, *service.Service) {
	t.Helper()
	clean(t)
	people := users{}
	for id := int64(1); id <= 9; id++ {
		people[id] = service.Profile{ID: id, Name: "user" + string(rune('0'+id)), CreatedAt: time.Unix(0, 0)}
	}
	svc := service.New(testDB, service.Options{Users: people, Relationships: everyoneFollows{}})
	// A dissolved group is still being emptied after its request returned, and
	// the next test's TRUNCATE deadlocked with that (SQLSTATE 40P01).
	t.Cleanup(svc.WaitBackground)
	app := fiber.New()
	Setup(app, Options{
		Chat: svc,
		Identify: func(ctx context.Context, raw string) (Identity, error) {
			ident, err := identify(ctx, raw)
			switch ident.UID {
			case 1:
				ident.Roles = []string{"creator"}
			case 9:
				ident.Roles = []string{"admin"}
			}
			return ident, err
		},
		MayCreateGroups: func(roles []string) bool { return slices.Contains(roles, "creator") },
		MayModerate:     func(roles []string) bool { return slices.Contains(roles, "admin") },
		Tokens:          realtime.NewTokenIssuer("secret", 15*time.Minute), RealtimeURL: "wss://realtime.example/connection/websocket",
	})
	return app, svc
}

// Each response is held to the published document by call.
func TestEveryGroupRoute(t *testing.T) {
	app, _ := newGroupApp(t)
	called := map[string]bool{}
	do := func(method, path, token, body string, want int) map[string]any {
		t.Helper()
		status, out, _ := call(t, app, method, path, token, body)
		if status != want {
			t.Fatalf("%s %s: %d, want %d: %v", method, path, status, want, out)
		}
		called[method+" "+strings.SplitN(path, "?", 2)[0]] = true
		return out
	}

	made := do("POST", "/v2/chat/conversations", "write:1",
		`{"title":"汉化组","about":"欢迎","visibility":"public","member_ids":["2","3"],"permissions":{"pin":true},"new_member_limits":false}`, 201)
	id := made["id"].(string)
	conv := "/v2/chat/conversations/" + id
	if made["group"].(map[string]any)["visibility"] != "public" || len(made["invited"].([]any)) != 2 {
		t.Fatalf("created: %v", made)
	}
	do("POST", "/v2/chat/conversations", "write:2", `{"title":"x"}`, 403)
	do("PATCH", conv, "write:1", `{"title":"改名","slow_mode_seconds":0}`, 200)
	do("PATCH", conv, "write:1", `{"slow_mode_seconds":7}`, 422)
	do("PATCH", conv, "write:1", `{"handle":"Han_Hua"}`, 200)
	do("PATCH", conv, "write:1", `{"handle":"1abc"}`, 422)
	if out := do("PATCH", conv, "write:1", `{"handle":"official"}`, 409); out["code"] != "CHAT_HANDLE_TAKEN" {
		t.Fatalf("a kept handle: %v", out)
	}
	if out := do("GET", "/v2/chat/groups/HAN_HUA", "read:4", "", 200); out["conversation_id"] != id || out["handle"] != "han_hua" {
		t.Fatalf("by handle: %v", out)
	}
	do("GET", "/v2/chat/groups/nobody", "read:4", "", 404)
	do("PATCH", conv, "write:2", `{"title":"不行"}`, 403)

	msg := do("POST", conv+"/messages", "write:2", `{"text":"@user1 在吗","entities":[{"type":"mention","offset":0,"length":6,"user_id":"1"}]}`, 201)
	mentions := do("GET", conv+"/mentions", "read:1", "", 200)
	if seqs := mentions["seqs"].([]any); len(seqs) != 1 || seqs[0] != msg["seq"] {
		t.Fatalf("mentions: %v", mentions)
	}
	do("POST", conv+"/mentions/read", "write:1", `{"seqs":[1]}`, 200)
	do("POST", conv+"/read", "write:1", `{"max_seq":99}`, 200)
	readers := do("GET", "/v2/chat/messages/"+msg["id"].(string)+"/read-by", "read:2", "", 200)
	if len(readers["items"].([]any)) != 1 {
		t.Fatalf("readers: %v", readers)
	}
	do("PUT", "/v2/chat/messages/"+msg["id"].(string)+"/reaction", "write:1", `{"reaction":"heart"}`, 200)
	do("PUT", conv+"/pins/"+jsonNumber(msg["seq"]), "write:3", "", 204)
	do("POST", conv+"/messages/delete", "write:1", `{"seqs":[`+jsonNumber(msg["seq"])+`],"for_everyone":true}`, 200)
	do("POST", conv+"/messages/delete", "write:1", `{"seqs":[1],"for_everyone":false}`, 422)

	ups := do("GET", conv+"/updates?after=0&limit=100", "read:3", "", 200)
	if n := len(ups["updates"].([]any)); float64(n) != ups["last_update_seq"] {
		t.Fatalf("%d updates of %v", n, ups["last_update_seq"])
	}
	do("GET", conv+"/members?limit=1", "read:2", "", 200)
	found := do("GET", conv+"/members?q=user2", "read:3", "", 200)
	if len(found["items"].([]any)) != 1 {
		t.Fatalf("search: %v", found)
	}
	do("POST", conv+"/members", "write:1", `{"user_ids":["4"]}`, 200)
	do("PATCH", conv+"/members/2", "write:1", `{"role":"admin"}`, 200)
	do("PATCH", conv+"/members/4", "write:2", `{"restricted":true}`, 200)
	if out := do("POST", conv+"/messages", "write:4", `{"text":"x"}`, 403); out["code"] != "CHAT_RESTRICTED" {
		t.Fatalf("restricted: %v", out)
	}
	do("DELETE", conv+"/members/4", "write:2", "", 204)
	do("POST", conv+"/bans", "write:2", `{"user_id":"4","reason":"广告","delete_hours":24}`, 204)
	do("GET", conv+"/bans", "read:1", "", 200)
	if out := do("POST", "/v2/chat/groups/"+id+"/join", "write:4", "", 403); out["code"] != "CHAT_BANNED" {
		t.Fatalf("banned: %v", out)
	}
	do("DELETE", conv+"/bans/4", "write:1", "", 204)

	if list := do("GET", "/v2/chat/groups?q=改名", "read:5", "", 200); len(list["items"].([]any)) != 1 {
		t.Fatalf("directory: %v", list)
	}
	do("GET", "/v2/chat/groups/"+id, "read:5", "", 200)
	do("POST", "/v2/chat/groups/"+id+"/join", "write:5", "", 200)
	link := do("POST", conv+"/invite-links", "write:1", `{"title":"微博","requires_approval":true,"usage_limit":10}`, 201)
	do("GET", conv+"/invite-links", "read:1", "", 200)
	code := link["code"].(string)
	do("GET", "/v2/chat/invites/"+code, "read:6", "", 200)
	if out := do("POST", "/v2/chat/invites/"+code+"/join", "write:6", "", 200); out["status"] != "requested" {
		t.Fatalf("join by invite: %v", out)
	}
	do("GET", conv+"/join-requests", "read:1", "", 200)
	do("POST", conv+"/join-requests/6", "write:1", `{"approve":true}`, 204)
	do("DELETE", conv+"/invite-links/"+link["id"].(string), "write:1", "", 204)
	do("GET", "/v2/chat/invites/"+code, "read:7", "", 404)
	do("GET", conv+"/admin-log?limit=2", "read:1", "", 200)

	do("PATCH", conv+"/me", "write:2", `{"notification_level":"mentions"}`, 200)
	do("GET", conv+"?groups=true", "read:2", "", 200)
	do("GET", "/v2/chat/conversations?groups=true", "read:2", "", 200)
	do("GET", "/v2/chat/updates?groups=true", "read:2", "", 200)
	st := do("GET", "/v2/chat/state?groups=true", "read:1", "", 200)
	if len(st["groups"].([]any)) != 1 || st["may_create_group"] != true {
		t.Fatalf("state: %v", st)
	}
	if st := do("GET", "/v2/chat/state?groups=true", "read:8", "", 200); st["groups"] == nil {
		t.Fatalf("no groups is an empty list, not a missing one: %v", st)
	}

	do("POST", conv+"/report", "write:3", `{"reason":"spam"}`, 200)
	do("PUT", "/v2/chat/groups/"+id+"/suspension", "write:1", `{"suspended":true}`, 403)
	do("PUT", "/v2/chat/groups/"+id+"/suspension", "write:9", `{"suspended":true}`, 204)
	if out := do("POST", conv+"/messages", "write:1", `{"text":"x"}`, 403); out["code"] != "CHAT_GROUP_SUSPENDED" {
		t.Fatalf("suspended: %v", out)
	}
	do("GET", conv+"/messages", "read:9", "", 200)
	do("GET", conv+"/messages", "read:8", "", 404)
	do("GET", "/v2/chat/groups?all=true", "read:9", "", 200)
	do("GET", "/v2/chat/groups?all=true", "read:8", "", 403)
	do("PUT", "/v2/chat/groups/"+id+"/suspension", "write:9", `{"suspended":false}`, 204)

	do("POST", conv+"/leave", "write:1", "", 403)
	do("PUT", conv+"/owner", "write:1", `{"user_id":"2"}`, 204)
	do("POST", conv+"/leave", "write:1", "", 204)
	do("DELETE", conv, "write:2", "", 204)
	do("GET", conv+"?groups=true", "read:2", "", 404)

	param := regexp.MustCompile(`\\\{[a-z_]+\\\}`)
	for path, item := range Setup(fiber.New(), Options{}).OpenAPI().Paths {
		pattern := regexp.MustCompile("^" + param.ReplaceAllString(regexp.QuoteMeta(path), `[^/]+`) + "$")
		for method, op := range map[string]any{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete} {
			raw, _ := json.Marshal(op)
			if !strings.Contains(string(raw), `"tags":["groups"]`) {
				continue
			}
			if !slices.ContainsFunc(keysOf(called), func(c string) bool {
				m, p, _ := strings.Cut(c, " ")
				return m == method && pattern.MatchString(p)
			}) {
				t.Errorf("%s %s is published and was not called here", method, path)
			}
		}
	}
}

func keysOf(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func jsonNumber(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestAClientWithoutGroupsGetsNone(t *testing.T) {
	app, svc := newGroupApp(t)
	_, made, _ := call(t, app, "POST", "/v2/chat/conversations", "write:1", `{"title":"汉化组","member_ids":["2"]}`)
	id := made["id"].(string)
	_, st, _ := call(t, app, "GET", "/v2/chat/state", "read:2", "")
	if _, there := st["groups"]; there {
		t.Fatalf("state: %v", st)
	}
	if _, list, _ := call(t, app, "GET", "/v2/chat/conversations", "read:2", ""); len(list["items"].([]any)) != 0 {
		t.Fatalf("list: %v", list)
	}
	if status, _, _ := call(t, app, "GET", "/v2/chat/conversations/"+id, "read:2", ""); status != 404 {
		t.Fatalf("detail: %d", status)
	}
	if ids, err := svc.GroupIDs(context.Background(), service.Actor{UserID: 8}); err != nil || ids == nil {
		t.Fatalf("in no group yet is not the same as not handling groups: %v %v", ids, err)
	}
	channels := func(body string) []any {
		_, tok, _ := call(t, app, "POST", "/v2/chat/realtime-token", "write:2", body)
		claims := jwt.MapClaims{}
		if _, err := jwt.ParseWithClaims(tok["token"].(string), claims, func(*jwt.Token) (any, error) { return []byte("secret"), nil }); err != nil {
			t.Fatal(err)
		}
		return claims["channels"].([]any)
	}
	if got := channels(""); len(got) != 1 {
		t.Fatalf("the clients of 1.2.0 throw on a group push, so their token must not name the group: %v", got)
	}
	if got := channels(`{"groups":true}`); len(got) != 3 || got[1] != "user:2:groups" || got[2] != "group:"+id {
		t.Fatalf("channels: %v", got)
	}
}

func TestSlowModeAnswersWhenToTryAgain(t *testing.T) {
	err := fail(context.Background(), "x", &service.SlowModeError{RetryAfter: 1500 * time.Millisecond})
	hp, ok := err.(interface{ GetHeaders() http.Header })
	if !ok || hp.GetHeaders().Get("Retry-After") != "2" {
		t.Fatalf("Retry-After: %#v", err)
	}
}
