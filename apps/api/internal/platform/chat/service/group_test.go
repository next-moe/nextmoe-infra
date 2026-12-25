package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

func grouper(uid int64) Actor {
	a := actor(uid)
	a.Groups, a.MayCreateGroups = true, true
	return a
}

// group makes uid 1 the owner; everyone else follows them and so joins at once.
func (r *rig) group(t *testing.T, in GroupInput, others ...int64) int64 {
	t.Helper()
	for _, id := range others {
		r.follow(id, 1)
	}
	if in.Title == nil {
		in.Title = ptr("汉化组")
	}
	res, _, err := r.svc.CreateGroup(context.Background(), grouper(1), in, others)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	id, _ := dto.ParseID(res.Conversation.ID)
	r.pub.take()
	r.pub.takeSteps()
	return id
}

func (r *rig) join(t *testing.T, conv, uid int64) {
	t.Helper()
	r.follow(uid, 1)
	out, err := r.svc.AddMembers(context.Background(), grouper(1), conv, []int64{uid})
	if err != nil || out[0].Status != InviteAdded {
		t.Fatalf("join %d: %v %v", uid, out, err)
	}
}

// crowd seats n more members straight in the table, ids from 1000.
func crowd(t *testing.T, conv int64, n int) {
	t.Helper()
	if err := testDB.Exec(`INSERT INTO chat_member (conversation_id, user_id, role, joined_at, visible_from_seq, accepted_at, last_read_seq,
		unread_count, marked_unread, cleared_through_seq, notification_level, updated_at)
		SELECT ?, 1000 + g, 'member', now(), 1, now(), 0, 0, false, 0, 'all', now() FROM generate_series(1, ?) g`, conv, n).Error; err != nil {
		t.Fatal(err)
	}
	if err := testDB.Exec(`UPDATE chat_conversation SET member_count = member_count + ? WHERE id = ?`, n, conv).Error; err != nil {
		t.Fatal(err)
	}
}

func convRow(t *testing.T, id int64) model.ChatConversation {
	t.Helper()
	var c model.ChatConversation
	if err := testDB.Take(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

func (r *rig) pushes(t *testing.T) []dto.GroupUpdate {
	t.Helper()
	var out []dto.GroupUpdate
	for _, s := range r.pub.takeSteps() {
		if p, ok := s.data.(GroupPush); ok {
			out = append(out, p.Updates...)
		}
	}
	return out
}

func stateOf(t *testing.T, r *rig, uid int64) *dto.State {
	t.Helper()
	st, err := r.svc.State(context.Background(), grouper(uid))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestOnlyAPermittedUserCreatesAGroup(t *testing.T) {
	r := newRig(t, 1, 2)
	_, _, err := r.svc.CreateGroup(context.Background(), actor(1), GroupInput{Title: ptr("x")}, nil)
	wantErr(t, err, ErrNotPermitted)
}

func TestCreateGroupSortsInviteesByTheirOwnSettings(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4, 5)
	ctx := context.Background()
	r.follow(2, 1)
	r.block(4, 1)
	if _, err := r.svc.UpdateSettings(ctx, actor(5), SettingsPatch{AllowGroupInvites: ptr(model.AllowAll)}); err != nil {
		t.Fatal(err)
	}
	res, invited, err := r.svc.CreateGroup(ctx, grouper(1), GroupInput{Title: ptr("  汉化   组 ")}, []int64{2, 3, 4, 5, 6, 1})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]string{}
	for _, i := range invited {
		got[i.UserID] = i.Status
	}
	want := map[int64]string{2: InviteAdded, 3: InviteInvited, 4: InviteRefused, 5: InviteAdded, 6: InviteRefused}
	for id, st := range want {
		if got[id] != st {
			t.Errorf("user %d: want %s, got %s", id, st, got[id])
		}
	}
	c := res.Conversation
	if *c.Title != "汉化 组" || c.MemberCount != 3 || c.Me.Role != model.RoleOwner || c.Group == nil || c.Group.Visibility != model.VisibilityPrivate {
		t.Fatalf("created: %+v group %+v", c.Conversation, c.Group)
	}
	if len(c.Members) != 1 {
		t.Fatalf("a group's detail lists only those who run it, got %d", len(c.Members))
	}

	id, _ := dto.ParseID(c.ID)
	if _, err := r.svc.Messages(ctx, grouper(3), id, MessageQuery{}); !errors.Is(err, ErrNotPermitted) {
		t.Fatalf("someone only invited read the messages: %v", err)
	}
	st := stateOf(t, r, 3)
	if st.RequestCount != 1 || len(st.Groups) != 0 {
		t.Fatalf("an invitation waits in requests: %+v", st)
	}
	page, err := r.svc.ListConversations(ctx, grouper(3), FolderRequests, "", 0)
	if err != nil || len(page.Conversations) != 1 || page.Conversations[0].LastMessage != nil {
		t.Fatalf("requests of the invited: %+v %v", page, err)
	}
	if err := r.svc.Accept(ctx, grouper(3), id); err != nil {
		t.Fatal(err)
	}
	if n := convRow(t, id).MemberCount; n != 4 {
		t.Fatalf("member_count after accepting: %d", n)
	}
}

func TestDecliningAGroupInviteLeavesNoMember(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{})
	if _, err := r.svc.AddMembers(ctx, grouper(1), id, []int64{2}); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.ClearHistory(ctx, grouper(2), id, true); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(t, r, 2); st.RequestCount != 0 {
		t.Fatalf("still asked: %+v", st)
	}
	if n := convRow(t, id).MemberCount; n != 1 {
		t.Fatalf("someone who never joined was counted out: %d", n)
	}
	wantInvalid(t, r.svc.ClearHistory(ctx, grouper(1), id, true))
}

// What a send writes must not depend on how many people are in the group.
func TestAGroupMessageWritesTheSameRowsAtAnySize(t *testing.T) {
	writes := func(n int) int64 {
		r := newRig(t, 1, 2)
		id := r.group(t, GroupInput{}, 2)
		crowd(t, id, n)
		count := func() (v int64) {
			testDB.Raw(`SELECT sum(n_tup_ins + n_tup_upd + n_tup_del) FROM pg_stat_xact_user_tables WHERE relname LIKE 'chat_%'`).Scan(&v)
			return
		}
		tx := testDB.Begin()
		defer tx.Rollback()
		saved := testDB
		testDB, r.svc.db = tx, tx
		defer func() { testDB = saved }()
		before := count()
		r.send(t, 2, id, "晚上好")
		return count() - before
	}
	small, large := writes(3), writes(3000)
	if small != large || small < 4 || small > 5 {
		t.Fatalf("5 members: %d rows, 3002 members: %d rows", small, large)
	}
}

func TestGroupSendAndUnread(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	base := *convRow(t, id).LastUpdateSeq
	m := r.send(t, 2, id, "第一条")
	r.send(t, 2, id, "第二条")

	ups := r.pushes(t)
	if len(ups) != 2 || ups[0].UpdateSeq != base+1 || ups[1].UpdateSeq != base+2 || ups[0].Message == nil || ups[0].Message.Text != "第一条" {
		t.Fatalf("pushes: %+v", ups)
	}
	if n := len(updatesOf(t, 3)); n != 1 {
		t.Fatalf("a message must not reach personal streams, got %d updates (joining is 1)", n)
	}
	st := stateOf(t, r, 3)
	if st.UnreadConversationCount != 1 || st.UnreadMessageCount != 2 || st.Groups[0].Me.UnreadCount != 2 {
		t.Fatalf("unread of 3: %+v", st)
	}
	if st := stateOf(t, r, 2); st.UnreadMessageCount != 0 {
		t.Fatalf("one's own messages are read: %+v", st)
	}
	res, err := r.svc.Read(ctx, actor(3), id, m.Seq)
	if err != nil || res.UnreadCount != 1 {
		t.Fatalf("read to the first: %+v %v", res, err)
	}
	if n := len(updatesOf(t, 3)); n != 1 {
		t.Fatal("a group read position carries no update number: it may be lost in a crash")
	}
	if ds := r.pub.take(); len(ds) != 1 || ds[0].UserID != 3 || !ds[0].Groups || ds[0].Data.(map[string]any)["type"] != "group_read" {
		t.Fatalf("the reader's other devices: %+v", ds)
	}
	if res, _ := r.svc.Read(ctx, actor(3), id, 1); res.LastReadSeq != m.Seq {
		t.Fatalf("a read position went back to %d", res.LastReadSeq)
	}
	if res, _ := r.svc.Read(ctx, actor(3), id, 9999); res.LastReadSeq != m.Seq+1 {
		t.Fatalf("read past the end: %d", res.LastReadSeq)
	}
}

func TestUnreadLeavesOutWhatNobodyWouldSee(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	gone := r.send(t, 2, id, "撤回")
	r.send(t, 2, id, "留下")
	r.join(t, id, 4)
	if _, err := r.svc.DeleteMessages(ctx, actor(2), id, []int64{gone.Seq}, true); err != nil {
		t.Fatal(err)
	}
	if n := stateOf(t, r, 3).Groups[0].Me.UnreadCount; n != 1 {
		t.Fatalf("a deleted message and a joining notice are not unread, got %d", n)
	}
	for i := range exactUnreadUpTo + 20 {
		if err := testDB.Exec(`INSERT INTO chat_message (conversation_id, seq, sender_id, kind, text, origin_site, silent, created_at)
			VALUES (?, ?, 2, 'message', 'x', 's', false, now())`, id, convRow(t, id).LastSeq+int64(i)+1).Error; err != nil {
			t.Fatal(err)
		}
	}
	testDB.Exec(`UPDATE chat_conversation SET last_seq = last_seq + ? WHERE id = ?`, exactUnreadUpTo+20, id)
	if n := stateOf(t, r, 3).Groups[0].Me.UnreadCount; n < exactUnreadUpTo {
		t.Fatalf("far behind: %d", n)
	}
}

func mention(uid int64, offset int) content.Entity {
	return content.Entity{Type: content.TypeMention, Offset: offset, Length: 1, UserID: &uid}
}

func TestMentionsReachOnlyThoseNamed(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4, 5)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3, 4)
	r.block(4, 2)
	first := r.send(t, 3, id, "问一下")
	res, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "ab 看这里", Entities: []content.Entity{mention(1, 0), mention(4, 1)}, ReplyToSeq: &first.Seq})
	if err != nil {
		t.Fatal(err)
	}
	for uid, want := range map[int64]int32{1: 1, 3: 1, 4: 0, 2: 0} {
		if got := stateOf(t, r, uid).Groups[0].Me.UnreadMentionCount; got != want {
			t.Errorf("user %d: %d mentions, want %d", uid, got, want)
		}
	}
	ups := updatesOf(t, 1)
	last := ups[len(ups)-1]
	if last.Kind != model.UpdateMention || decodeData(t, last)["seq"].(float64) != float64(res.Message.Seq) {
		t.Fatalf("the named person's own stream: %+v", last)
	}
	if seqs, _ := r.svc.Mentions(ctx, actor(3), id); !slices.Equal(seqs, []int64{res.Message.Seq}) {
		t.Fatalf("an answer counts as a mention: %v", seqs)
	}

	if rr, err := r.svc.ReadMentions(ctx, actor(1), id, []int64{res.Message.Seq}); err != nil || rr.UnreadMentionCount != 0 || rr.UnreadCount == 0 {
		t.Fatalf("reading one mention leaves the rest unread: %+v %v", rr, err)
	}
	if _, err := r.svc.DeleteMessages(ctx, actor(2), id, []int64{res.Message.Seq}, true); err != nil {
		t.Fatal(err)
	}
	if got := stateOf(t, r, 3).Groups[0].Me.UnreadMentionCount; got != 0 {
		t.Fatalf("a mention outlived its message: %d", got)
	}
	_, err = r.svc.Send(ctx, actor(2), id, SendInput{Text: "a", Entities: []content.Entity{mention(5, 0)}})
	wantInvalid(t, err)
}

func TestMentionsOnlyLevelKeepsTheBadgeQuiet(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	if st, err := r.svc.UpdateDialog(ctx, actor(2), id, DialogPatch{NotificationLevel: ptr(model.NotifyMentions)}); err != nil || st.NotificationLevel != model.NotifyMentions {
		t.Fatalf("%+v %v", st, err)
	}
	r.send(t, 1, id, "闲聊")
	if st := stateOf(t, r, 2); st.UnreadConversationCount != 0 || st.Groups[0].Me.UnreadCount != 1 {
		t.Fatalf("chatter lit the badge: %+v", st)
	}
	if _, err := r.svc.Send(ctx, actor(1), id, SendInput{Text: "a", Entities: []content.Entity{mention(2, 0)}}); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(t, r, 2); st.UnreadConversationCount != 1 {
		t.Fatalf("a mention did not light it: %+v", st)
	}
	direct := r.direct(t, 1, 2)
	_, err := r.svc.UpdateDialog(ctx, actor(2), direct, DialogPatch{NotificationLevel: ptr(model.NotifyAll)})
	wantInvalid(t, err)
}

func TestClientsThatPredateGroupsSeeNone(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	if _, err := r.svc.Send(ctx, actor(1), id, SendInput{Text: "a", Entities: []content.Entity{mention(2, 0)}}); err != nil {
		t.Fatal(err)
	}
	legacy := actor(2)
	st, err := r.svc.State(ctx, legacy)
	if err != nil || st.UnreadConversationCount != 0 || st.Groups != nil {
		t.Fatalf("state: %+v %v", st, err)
	}
	raw, _ := json.Marshal(st)
	if strings.Contains(string(raw), "groups") {
		t.Fatalf("state: %s", raw)
	}
	for _, f := range []string{FolderInbox, FolderArchive, FolderRequests} {
		if p, err := r.svc.ListConversations(ctx, legacy, f, "", 0); err != nil || len(p.Conversations) != 0 {
			t.Fatalf("%s: %+v %v", f, p, err)
		}
	}
	_, err = r.svc.Conversation(ctx, legacy, id)
	wantErr(t, err, ErrNotFound)
	up, err := r.svc.Updates(ctx, legacy, 0, 0)
	if err != nil || len(up.Conversations) != 0 {
		t.Fatalf("updates: %+v %v", up, err)
	}
	if up.Updates[len(up.Updates)-1].UpdateSeq != up.LastUpdateSeq || len(up.Updates) != int(up.LastUpdateSeq) {
		t.Fatal("their own stream must stay without gaps")
	}
}

func TestSlowModeAndRestriction(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{SlowModeSeconds: ptr(int32(30))}, 2)
	r.send(t, 2, id, "一")
	r.advance(10 * time.Second)
	_, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "二"})
	var slow *SlowModeError
	if !errors.As(err, &slow) || slow.RetryAfter != 20*time.Second {
		t.Fatalf("want 20s to go, got %v", err)
	}
	if at := stateOf(t, r, 2).Groups[0].Me.NextSendAt; at == nil || !at.Equal(r.clock.Add(20*time.Second)) {
		t.Fatalf("next_send_at %v", at)
	}
	r.send(t, 1, id, "管理员")
	r.send(t, 1, id, "不受限")
	r.advance(20 * time.Second)
	r.send(t, 2, id, "二")

	r.advance(time.Minute)
	until := r.clock.Add(time.Hour)
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 2, MemberPatch{Restricted: ptr(true), RestrictedUntil: &until}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Send(ctx, actor(2), id, SendInput{Text: "三"})
	wantErr(t, err, ErrRestricted)
	if _, err := r.svc.Messages(ctx, actor(2), id, MessageQuery{}); err != nil {
		t.Fatalf("a restricted member still reads: %v", err)
	}
	r.advance(2 * time.Hour)
	r.send(t, 2, id, "三")
	_, err = r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{SlowModeSeconds: ptr(int32(7))})
	wantInvalid(t, err)
}

func TestMemberPermissions(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{NewMemberLimits: ptr(false)}, 2, 3)
	link := SendInput{Text: "https://example.com/x"}
	if _, err := r.svc.Send(ctx, actor(2), id, link); err != nil {
		t.Fatal(err)
	}
	m := r.send(t, 1, id, "公告")
	msgID, _ := dto.ParseID(m.ID)
	if _, err := r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{CanSendLinks: ptr(false), CanReact: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	_, err := r.svc.Send(ctx, actor(2), id, link)
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.React(ctx, actor(2), msgID, ptr("like"))
	wantErr(t, err, ErrNotPermitted)
	wantErr(t, r.svc.SetPinned(ctx, actor(2), id, m.Seq, true), ErrNotPermitted)
	_, err = r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Title: ptr("改名")})
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.AddMembers(ctx, actor(2), id, []int64{3})
	wantErr(t, err, ErrNotPermitted)

	if _, err := r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{CanSend: ptr(false), CanEditInfo: ptr(true), CanPin: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Send(ctx, actor(2), id, SendInput{Text: "hi"})
	wantErr(t, err, ErrNotPermitted)
	if _, err := r.svc.Send(ctx, actor(1), id, link); err != nil {
		t.Fatalf("the owner is not bound by them: %v", err)
	}
	if _, err := r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Title: ptr("改名")}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Title: ptr("又改"), CanSend: ptr(true)})
	wantErr(t, err, ErrNotPermitted)
	if err := r.svc.SetPinned(ctx, actor(2), id, m.Seq, true); err != nil {
		t.Fatal(err)
	}
}

func TestNewMembersCannotPostLinksAtOnce(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	_, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "https://spam.example"})
	wantErr(t, err, ErrNotPermitted)
	r.send(t, 2, id, "大家好")
	r.advance(newMemberPeriod)
	if _, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "https://ok.example"}); err != nil {
		t.Fatal(err)
	}
}

func TestDeletingInAGroup(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	m := r.send(t, 2, id, "广告")
	_, err := r.svc.DeleteMessages(ctx, actor(3), id, []int64{m.Seq}, true)
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.DeleteMessages(ctx, actor(3), id, []int64{m.Seq}, false)
	wantInvalid(t, err)
	keep := r.send(t, 3, id, "留着")
	bad := r.send(t, 2, id, "广告二")
	r.pushes(t)
	if _, err := r.svc.DeleteMessages(ctx, actor(1), id, []int64{m.Seq, bad.Seq}, true); err != nil {
		t.Fatal(err)
	}
	ups := r.pushes(t)
	if len(ups) != 1 || ups[0].LastMessage == nil || ups[0].LastMessage.Seq != keep.Seq {
		t.Fatalf("a client must not have to ask what the newest message is now: %+v", ups)
	}
	log, err := r.svc.AdminLog(ctx, actor(1), id, 0, 0)
	if err != nil || log.Items[0].Action != model.AdminMessagesDeleted || *log.Items[0].TargetUserID != "2" {
		t.Fatalf("admin log: %+v %v", log, err)
	}
	_, err = r.svc.AdminLog(ctx, actor(3), id, 0, 0)
	wantErr(t, err, ErrNotPermitted)
}

func TestReactionPushIsTheSameForEverybody(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	m := r.send(t, 1, id, "好消息")
	msgID, _ := dto.ParseID(m.ID)
	r.pushes(t)
	got, err := r.svc.React(ctx, actor(2), msgID, ptr("like"))
	if err != nil || len(got) != 1 || !got[0].Reacted {
		t.Fatalf("the one who reacted: %+v %v", got, err)
	}
	ups := r.pushes(t)
	var data map[string]any
	_ = json.Unmarshal(ups[0].Data, &data)
	if len(ups) != 1 || ups[0].Reactions[0].Count != 1 || ups[0].Reactions[0].Reacted || data["user_id"] != "2" || data["reaction"] != "like" {
		t.Fatalf("push: %+v data %v", ups, data)
	}
	page, err := r.svc.GroupUpdates(ctx, actor(2), id, ups[0].UpdateSeq-1, 0)
	if err != nil || !page.Updates[0].Reactions[0].Reacted {
		t.Fatalf("one's own read of the stream knows: %+v %v", page, err)
	}
	if _, err := r.svc.React(ctx, actor(2), msgID, ptr("like")); err != nil {
		t.Fatal(err)
	}
	if ups := r.pushes(t); len(ups) != 0 {
		t.Fatalf("nothing changed: %+v", ups)
	}
}

func TestResendingAGroupMessageReturnsTheFirst(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	key := "11111111-2222-4333-8444-555555555555"
	one, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "hi", ClientMessageID: &key})
	if err != nil {
		t.Fatal(err)
	}
	if ups := r.pushes(t); ups[0].Message.ClientMessageID == nil || *ups[0].Message.ClientMessageID != key {
		t.Fatal("the sender's pending copy is matched by this")
	}
	two, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "hi", ClientMessageID: &key})
	if err != nil || two.Message.ID != one.Message.ID || len(r.pushes(t)) != 0 {
		t.Fatalf("%+v %v", two, err)
	}
	page, _ := r.svc.Messages(ctx, actor(1), id, MessageQuery{})
	if last := page.Messages[len(page.Messages)-1]; last.ClientMessageID != nil {
		t.Fatal("someone else's key in the message list")
	}
}
