package service

import (
	"context"
	"testing"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

func (r *rig) poll(t *testing.T, from, conv int64, in PollInput) dto.Message {
	t.Helper()
	res, err := r.svc.Send(context.Background(), grouper(from), conv, SendInput{Text: "今晚更新吗", Poll: &in})
	if err != nil {
		t.Fatal(err)
	}
	return res.Message
}

func TestPolls(t *testing.T) {
	r := newRig(t, 1, 2, 3, 9)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3)
	for name, bad := range map[string]PollInput{
		"one option": {Options: []string{"a"}}, "the same twice": {Options: []string{"a", " a "}}, "blank": {Options: []string{"a", " "}},
	} {
		_, err := r.svc.Send(ctx, grouper(1), conv, SendInput{Text: "q", Poll: &bad})
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	m := r.poll(t, 1, conv, PollInput{Options: []string{"会", "不会", "不知道"}})
	id, _ := dto.ParseID(m.ID)
	if m.Poll == nil || len(m.Poll.Options) != 3 || m.Text != "今晚更新吗" {
		t.Fatalf("poll: %+v", m.Poll)
	}
	r.pub.takeSteps()

	vote := func(uid int64, options ...int16) *dto.Poll {
		t.Helper()
		res, err := r.svc.Vote(ctx, grouper(uid), id, options)
		if err != nil {
			t.Fatal(err)
		}
		return res.Message.Poll
	}
	vote(2, 1)
	if p := vote(2, 2); p.TotalVoters != 1 || p.Options[0].Votes != 0 || p.Options[1].Votes != 1 || len(p.Chosen) != 1 || p.Chosen[0] != 2 {
		t.Fatalf("changing an answer: %+v", p)
	}
	if p := vote(3, 2); p.TotalVoters != 2 || p.Options[1].Votes != 2 {
		t.Fatalf("second voter: %+v", p)
	}
	r.svc.WaitBackground()
	pushes := r.pushes(t)
	if len(pushes) != 1 || pushes[0].Kind != model.UpdateEditMessage || pushes[0].Message.Poll.TotalVoters != 2 || len(pushes[0].Message.Poll.Chosen) != 0 {
		t.Fatalf("three votes close together are one update without anybody's own answer: %+v", pushes)
	}
	if pushes[0].Message.EditedAt != nil {
		t.Fatal("a vote makes the message look edited")
	}
	_, err := r.svc.Vote(ctx, grouper(2), id, []int16{1, 2})
	wantInvalid(t, err)
	_, err = r.svc.Vote(ctx, grouper(2), id, []int16{7})
	wantInvalid(t, err)
	_, err = r.svc.Vote(ctx, grouper(9), id, []int16{1})
	wantErr(t, err, ErrNotFound)
	if p := vote(3); p.TotalVoters != 1 {
		t.Fatalf("taking an answer back: %+v", p)
	}
	who, err := r.svc.Voters(ctx, grouper(1), id, 2, "", 0)
	if err != nil || len(who.Items) != 1 || who.Items[0].UserID != "2" {
		t.Fatalf("voters: %+v %v", who, err)
	}
	_, err = r.svc.Edit(ctx, grouper(1), id, "other", nil)
	wantInvalid(t, err)
	_, err = r.svc.Forward(ctx, grouper(1), conv, ForwardInput{From: conv, Seqs: []int64{m.Seq}})
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.ClosePoll(ctx, grouper(2), id)
	wantErr(t, err, ErrNotPermitted)
	if _, err := r.svc.ClosePoll(ctx, grouper(1), id); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Vote(ctx, grouper(3), id, []int16{1})
	wantErr(t, err, ErrNotPermitted)

	secret, _ := dto.ParseID(r.poll(t, 1, conv, PollInput{Options: []string{"a", "b"}, Anonymous: true, Multiple: true, ClosesAt: ptr(r.clock.Add(time.Hour))}).ID)
	if _, err := r.svc.Vote(ctx, grouper(2), secret, []int16{1, 2}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Voters(ctx, grouper(1), secret, 1, "", 0)
	wantErr(t, err, ErrNotPermitted)
	r.advance(2 * time.Hour)
	_, err = r.svc.Vote(ctx, grouper(3), secret, []int16{1})
	wantErr(t, err, ErrNotPermitted)

	r.svc.WaitBackground()
	if err := r.svc.PurgeAccount(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var left int64
	testDB.Model(&model.ChatPoll{}).Count(&left)
	if left != 0 {
		t.Fatalf("%d polls outlived the account that asked", left)
	}
}

func TestAPollInADirectConversation(t *testing.T) {
	r := newRig(t, 1, 2)
	conv := r.direct(t, 1, 2)
	id, _ := dto.ParseID(r.poll(t, 1, conv, PollInput{Options: []string{"a", "b"}}).ID)
	r.pub.take()
	if _, err := r.svc.Vote(context.Background(), actor(2), id, []int16{1}); err != nil {
		t.Fatal(err)
	}
	r.svc.WaitBackground()
	ups := updatesOf(t, 1)
	if got := ups[len(ups)-1].Kind; got != model.UpdateEditMessage || len(r.pub.take()) == 0 {
		t.Fatalf("the one who asked is not told of a vote: %s", got)
	}
}

func scheduled(t *testing.T, r *rig, uid, conv int64) []dto.ScheduledMessage {
	t.Helper()
	list, err := r.svc.Scheduled(context.Background(), actor(uid), conv)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestScheduledMessages(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2)
	due := func() int {
		t.Helper()
		n, err := r.svc.SendDue(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	_, err := r.svc.Schedule(ctx, grouper(2), conv, SendInput{Text: "x"}, r.clock.Add(-time.Second))
	wantInvalid(t, err)
	_, err = r.svc.Schedule(ctx, grouper(3), conv, SendInput{Text: "x"}, r.clock.Add(time.Hour))
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.Schedule(ctx, grouper(2), conv, SendInput{Text: " "}, r.clock.Add(time.Hour))
	wantInvalid(t, err)

	one, err := r.svc.Schedule(ctx, grouper(2), conv, SendInput{Text: "later", Silent: true}, r.clock.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n := due(); n != 0 || len(scheduled(t, r, 2, conv)) != 1 || len(scheduled(t, r, 1, conv)) != 0 {
		t.Fatalf("too early: sent %d", n)
	}
	r.advance(time.Hour)
	if n := due(); n != 1 || len(scheduled(t, r, 2, conv)) != 0 || due() != 0 {
		t.Fatalf("due: sent %d", n)
	}
	page, err := r.svc.Messages(ctx, grouper(1), conv, MessageQuery{Limit: 1})
	if err != nil || page.Messages[0].Text != "later" || !page.Messages[0].Silent || page.Messages[0].SenderID != "2" {
		t.Fatalf("sent: %+v %v", page.Messages, err)
	}

	if _, err := r.svc.Schedule(ctx, grouper(2), conv, SendInput{Text: "never"}, r.clock.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r.patch(t, grouper(1), conv, 2, MemberPatch{Restricted: ptr(true)})
	r.advance(time.Hour)
	if n := due(); n != 0 {
		t.Fatalf("a restricted member's message went out: %d", n)
	}
	list := scheduled(t, r, 2, conv)
	if len(list) != 1 || list[0].FailedReason == nil || *list[0].FailedReason != "restricted" {
		t.Fatalf("the failure is kept for the sender: %+v", list)
	}
	r.patch(t, grouper(1), conv, 2, MemberPatch{Restricted: ptr(false)})
	id, _ := dto.ParseID(list[0].ID)
	_, err = r.svc.SendScheduledNow(ctx, grouper(1), id)
	wantErr(t, err, ErrNotFound)
	if res, err := r.svc.SendScheduledNow(ctx, grouper(2), id); err != nil || res.Message.Text != "never" {
		t.Fatalf("sent by hand: %+v %v", res, err)
	}
	gone, _ := dto.ParseID(one.ID)
	wantErr(t, r.svc.Unschedule(ctx, grouper(2), gone), ErrNotFound)
}

func TestAMessageSentButNotCrossedOffIsNotSentTwice(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2)
	if _, err := r.svc.Schedule(ctx, grouper(1), conv, SendInput{Text: "once"}, r.clock.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var row model.ChatScheduledMessage
	if err := testDB.Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	r.advance(time.Minute)
	if _, err := r.svc.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	if err := testDB.Omit("Conversation").Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.SendDue(ctx); err != nil {
		t.Fatal(err)
	}
	var n int64
	testDB.Model(&model.ChatMessage{}).Where("text = 'once'").Count(&n)
	if n != 1 {
		t.Fatalf("sent %d times", n)
	}
}

func TestMessagesThatDeleteThemselves(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	group := r.group(t, GroupInput{}, 2)
	direct := r.direct(t, 1, 2)
	wantErr(t, r.svc.SetMessageTTL(ctx, grouper(2), group, 86400), ErrNotPermitted)
	wantInvalid(t, r.svc.SetMessageTTL(ctx, grouper(1), group, 5))
	for _, conv := range []int64{group, direct} {
		r.send(t, 1, conv, "stays")
		if err := r.svc.SetMessageTTL(ctx, grouper(1), conv, 86400); err != nil {
			t.Fatal(err)
		}
		if m := r.send(t, 1, conv, "goes"); m.ExpiresAt == nil || !m.ExpiresAt.Equal(r.clock.Add(24*time.Hour)) {
			t.Fatalf("expires at %v", m.ExpiresAt)
		}
		res, err := r.svc.Conversation(ctx, grouper(2), conv)
		if err != nil || res.Conversation.MessageTTLSeconds != 86400 {
			t.Fatalf("the setting is not shown: %+v %v", res, err)
		}
	}
	r.advance(23 * time.Hour)
	if n, err := r.svc.EraseExpired(ctx); n != 0 || err != nil {
		t.Fatalf("too early: %d %v", n, err)
	}
	r.advance(time.Hour)
	if n, err := r.svc.EraseExpired(ctx); n != 2 || err != nil {
		t.Fatalf("erased %d %v", n, err)
	}
	for _, conv := range []int64{group, direct} {
		page, err := r.svc.Messages(ctx, grouper(2), conv, MessageQuery{Limit: 1})
		if err != nil || page.Messages[0].Text != "stays" {
			t.Fatalf("left: %v %v", texts(page.Messages), err)
		}
	}
	if m := member(t, direct, 2); m.UnreadCount != 1 {
		t.Fatalf("an expired message still counts as unread: %d", m.UnreadCount)
	}
}

func TestSavedMessages(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	res, err := r.svc.EnsureDirect(ctx, grouper(1), 1)
	if err != nil || *res.Conversation.PeerID != "1" || res.Conversation.MemberCount != 1 {
		t.Fatalf("open: %+v %v", res, err)
	}
	id, _ := dto.ParseID(res.Conversation.ID)
	again, err := r.svc.EnsureDirect(ctx, grouper(1), 1)
	if err != nil || again.Conversation.ID != res.Conversation.ID {
		t.Fatalf("opened twice: %+v %v", again, err)
	}
	r.send(t, 1, id, "https://example.com 记一下")
	list, err := r.svc.ListConversations(ctx, grouper(1), FolderInbox, "", 0)
	if err != nil || len(list.Conversations) != 1 || list.Conversations[0].Me.UnreadCount != 0 || list.Conversations[0].PeerReadSeq != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
	_, err = r.svc.Conversation(ctx, grouper(2), id)
	wantErr(t, err, ErrNotFound)
	if err := r.svc.PurgeAccount(ctx, 1); err != nil {
		t.Fatal(err)
	}
}
