package service

import (
	"context"
	"testing"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

const (
	uuidA = "11111111-1111-4111-8111-111111111111"
	uuidB = "22222222-2222-4222-8222-222222222222"
)

func texts(ms []dto.Message) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Text
	}
	return out
}

func TestForwardingKeepsWhoWroteIt(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	public := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2)
	private := r.group(t, GroupInput{}, 2)
	first, second := r.send(t, 2, public, "one"), r.send(t, 1, public, "two")
	dm := r.direct(t, 1, 3)

	in := ForwardInput{From: public, Seqs: []int64{second.Seq, first.Seq}, ClientMessageIDs: []string{uuidA, uuidB}}
	res, err := r.svc.Forward(ctx, grouper(1), dm, in)
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(res.Messages); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("forwarded in the order they were said: %v", got)
	}
	o := res.Messages[0].ForwardFrom
	if o == nil || o.UserID != "2" || o.ConversationID == nil || *o.Seq != first.Seq {
		t.Fatalf("origin: %+v", o)
	}
	again, err := r.svc.Forward(ctx, grouper(1), dm, in)
	if err != nil || again.Messages[0].ID != res.Messages[0].ID {
		t.Fatalf("a resend must return the first attempt: %+v %v", again, err)
	}
	if m := member(t, dm, 3); m.UnreadCount != 2 {
		t.Fatalf("the peer has %d unread, want 2", m.UnreadCount)
	}

	on, err := r.svc.Forward(ctx, grouper(1), private, ForwardInput{From: dm, Seqs: []int64{res.Messages[0].Seq}})
	if err != nil {
		t.Fatal(err)
	}
	if o := on.Messages[0].ForwardFrom; o.UserID != "2" {
		t.Fatalf("a forward of a forward names its author: %+v", o)
	}
	said := r.send(t, 2, private, "in private")
	out, err := r.svc.Forward(ctx, grouper(2), public, ForwardInput{From: private, Seqs: []int64{said.Seq}})
	if err != nil || out.Messages[0].ForwardFrom.ConversationID != nil {
		t.Fatalf("a private group must not be named: %+v %v", out, err)
	}
}

func TestForwardingNeedsBothSides(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	secret := r.group(t, GroupInput{}, 2)
	mine := r.group(t, GroupInput{}, 3)
	msg := r.send(t, 1, secret, "secret")

	_, err := r.svc.Forward(ctx, grouper(3), mine, ForwardInput{From: secret, Seqs: []int64{msg.Seq}})
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.Forward(ctx, grouper(2), mine, ForwardInput{From: secret, Seqs: []int64{msg.Seq}})
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.Forward(ctx, grouper(1), mine, ForwardInput{From: secret, Seqs: []int64{msg.Seq, 999}})
	wantInvalid(t, err)
	_, err = r.svc.Forward(ctx, grouper(1), mine, ForwardInput{From: secret, Seqs: []int64{1}})
	wantInvalid(t, err)

	if _, err := r.svc.UpdateGroup(ctx, grouper(1), mine, GroupInput{CanSendLinks: ptr(false), SlowModeSeconds: ptr(int32(60))}); err != nil {
		t.Fatal(err)
	}
	own := r.group(t, GroupInput{NewMemberLimits: ptr(false)}, 3)
	a, b := r.send(t, 3, own, "a"), r.send(t, 3, own, "https://example.com")
	_, err = r.svc.Forward(ctx, grouper(3), mine, ForwardInput{From: own, Seqs: []int64{a.Seq, b.Seq}})
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.Forward(ctx, grouper(3), mine, ForwardInput{From: own, Seqs: []int64{b.Seq}})
	wantErr(t, err, ErrNotPermitted)
	if _, err := r.svc.Forward(ctx, grouper(3), mine, ForwardInput{From: own, Seqs: []int64{a.Seq}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Forward(ctx, grouper(3), mine, ForwardInput{From: own, Seqs: []int64{a.Seq}}); err == nil {
		t.Fatal("a forward slipped past slow mode")
	}
}

func TestSearchingAConversation(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{HistoryVisible: ptr(false), NewMemberLimits: ptr(false)}, 2)
	early := r.send(t, 1, conv, "Hello 汉化组")
	r.join(t, conv, 3)
	link, err := r.svc.Send(ctx, grouper(2), conv, SendInput{Text: "hello https://example.com 50%", Entities: []content.Entity{}})
	if err != nil {
		t.Fatal(err)
	}
	answer, err := r.svc.Send(ctx, grouper(1), conv, SendInput{Text: "yes", ReplyToSeq: &early.Seq})
	if err != nil {
		t.Fatal(err)
	}
	find := func(uid int64, in SearchInput) []string {
		t.Helper()
		p, err := r.svc.SearchMessages(ctx, grouper(uid), conv, in)
		if err != nil {
			t.Fatal(err)
		}
		return texts(p.Messages)
	}
	for name, c := range map[string]struct {
		uid  int64
		in   SearchInput
		want int
	}{
		"any case":              {1, SearchInput{Query: "HELLO"}, 2},
		"chinese":               {1, SearchInput{Query: "汉化"}, 1},
		"before joining":        {3, SearchInput{Query: "hello"}, 1},
		"a percent is a letter": {1, SearchInput{Query: "0%"}, 1},
		"by sender":             {1, SearchInput{SenderID: ptr(int64(2))}, 1},
		"links":                 {1, SearchInput{Media: MediaLink}, 1},
		"photos":                {1, SearchInput{Media: MediaPhoto}, 0},
		"answers":               {1, SearchInput{ReplyToSeq: &early.Seq}, 1},
	} {
		if got := find(c.uid, c.in); len(got) != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	page, err := r.svc.SearchMessages(ctx, grouper(1), conv, SearchInput{Query: "hello", Limit: 1})
	if err != nil || page.NextBefore != link.Message.Seq {
		t.Fatalf("first page: %+v %v", page, err)
	}
	_, err = r.svc.SearchMessages(ctx, grouper(1), conv, SearchInput{})
	wantInvalid(t, err)
	_, err = r.svc.SearchMessages(ctx, grouper(9), conv, SearchInput{Query: "hello"})
	wantErr(t, err, ErrNotFound)

	list, err := r.svc.Messages(ctx, grouper(1), conv, MessageQuery{AroundSeq: &early.Seq})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range list.Messages {
		if want := map[bool]int{true: 1}[m.Seq == early.Seq]; m.ReplyCount != want {
			t.Errorf("message %d has %d answers, want %d", m.Seq, m.ReplyCount, want)
		}
	}
	if _, err := r.svc.DeleteMessages(ctx, grouper(1), conv, []int64{answer.Message.Seq}, true); err != nil {
		t.Fatal(err)
	}
	if got := find(1, SearchInput{ReplyToSeq: &early.Seq}); len(got) != 0 {
		t.Fatalf("a deleted answer is found: %v", got)
	}
}

func TestWhoReacted(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3)
	id, _ := dto.ParseID(r.send(t, 1, conv, "x").ID)
	for uid, key := range map[int64]string{1: "like", 2: "🤣", 3: "🤣"} {
		if _, err := r.svc.React(ctx, grouper(uid), id, &key); err != nil {
			t.Fatal(err)
		}
	}
	p, err := r.svc.Reactors(ctx, grouper(2), id, "🤣", "", 1)
	if err != nil || len(p.Items) != 1 || p.NextCursor == "" {
		t.Fatalf("page: %+v %v", p, err)
	}
	rest, err := r.svc.Reactors(ctx, grouper(2), id, "🤣", p.NextCursor, 1)
	if err != nil || len(rest.Items) != 1 || rest.NextCursor != "" || rest.Items[0].UserID == p.Items[0].UserID {
		t.Fatalf("next page: %+v %v", rest, err)
	}
	_, err = r.svc.Reactors(ctx, grouper(9), id, "", "", 0)
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.React(ctx, grouper(1), id, ptr("nonsense"))
	wantInvalid(t, err)
}
