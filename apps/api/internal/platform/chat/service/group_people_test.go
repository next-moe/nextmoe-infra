package service

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
	"api/pkg/trustclient"
)

func groupLeft(t *testing.T, uid int64) string {
	t.Helper()
	ups := updatesOf(t, uid)
	for i := len(ups) - 1; i >= 0; i-- {
		if ups[i].Kind == model.UpdateGroupLeft {
			return decodeData(t, ups[i])["reason"].(string)
		}
	}
	return ""
}

func subscriptions(steps []groupStep) (in, out []int64) {
	for _, s := range steps {
		switch s.op {
		case "subscribe":
			in = append(in, s.users...)
		case "unsubscribe":
			out = append(out, s.users...)
		}
	}
	return
}

// Everything a late member can reach must leave out what was said before them.
func TestWhatWasSaidBeforeJoiningStaysHidden(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	const secret = "入群前的秘密"
	id := r.group(t, GroupInput{HistoryVisible: ptr(false)}, 2)
	old := r.send(t, 1, id, secret)
	oldID, _ := dto.ParseID(old.ID)
	r.join(t, id, 3)
	from := member(t, id, 3).VisibleFromSeq
	if from <= old.Seq {
		t.Fatalf("visible_from_seq %d, the old message is %d", from, old.Seq)
	}
	r.pushes(t)

	reply, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "同意", ReplyToSeq: &old.Seq, ReplyQuote: &QuoteInput{Text: "秘密", Offset: 4}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Edit(ctx, actor(1), oldID, secret+"改", nil); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.SetPinned(ctx, actor(1), id, old.Seq, true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.React(ctx, actor(2), oldID, ptr("like")); err != nil {
		t.Fatal(err)
	}
	pushed := r.pushes(t)
	check := func(where string, v any) {
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "秘密") {
			t.Errorf("%s gives away the old message: %s", where, raw)
		}
	}
	check("the shared push", pushed)
	if !pushed[1].Omitted || pushed[1].Message != nil || pushed[0].Message.ReplyTo == nil || !pushed[0].Message.ReplyTo.Omitted || pushed[0].Message.ReplyTo.Seq != old.Seq {
		t.Errorf("a client is told what was left out: %+v / %+v", pushed[0].Message.ReplyTo, pushed[1])
	}

	late := grouper(3)
	page, err := r.svc.GroupUpdates(ctx, late, id, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	check("the update stream", page)
	msgs, _ := r.svc.Messages(ctx, late, id, MessageQuery{})
	check("the message list", msgs)
	if n := len(msgs.Messages); n == 0 || !slices.ContainsFunc(msgs.Messages, func(m dto.Message) bool { return m.ID == reply.Message.ID && m.ReplyTo.Omitted }) {
		t.Errorf("the reply itself is theirs to read: %+v", msgs.Messages)
	}
	detail, _ := r.svc.Conversation(ctx, late, id)
	check("the pinned messages", detail)
	list, _ := r.svc.ListConversations(ctx, late, FolderInbox, "", 0)
	check("the conversation list", list)

	// Turning the setting back on is for those who join afterwards.
	if _, err := r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{HistoryVisible: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	r.pushes(t)
	if _, err := r.svc.Edit(ctx, actor(1), oldID, secret+"再改", nil); err != nil {
		t.Fatal(err)
	}
	check("a push after the setting changed", r.pushes(t))

	early, _ := r.svc.GroupUpdates(ctx, grouper(2), id, 0, 100)
	if raw, _ := json.Marshal(early); !strings.Contains(string(raw), "秘密") {
		t.Error("control: an early member reads it all")
	}
}

func TestAGroupWithOpenHistoryPushesEverythingWhole(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	old := r.send(t, 1, id, "早些时候")
	oldID, _ := dto.ParseID(old.ID)
	r.join(t, id, 3)
	r.pushes(t)
	if _, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "同意", ReplyToSeq: &old.Seq}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Edit(ctx, actor(1), oldID, "改过", nil); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.SetPinned(ctx, actor(1), id, old.Seq, true); err != nil {
		t.Fatal(err)
	}
	for _, u := range r.pushes(t) {
		if u.Omitted || u.Message == nil || u.Message.ReplyTo != nil && u.Message.ReplyTo.Omitted {
			t.Errorf("%s would make every client ask again: %+v", u.Kind, u)
		}
	}
}

func TestLeavingRemovingAndBanning(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2, 3, 4)
	r.send(t, 4, id, "广告")
	r.pushes(t)

	if err := r.svc.LeaveGroup(ctx, actor(2), id); err != nil {
		t.Fatal(err)
	}
	if groupLeft(t, 2) != ReasonLeft {
		t.Fatalf("own devices: %q", groupLeft(t, 2))
	}
	if err := r.svc.RemoveMember(ctx, actor(1), id, 3); err != nil {
		t.Fatal(err)
	}
	if groupLeft(t, 3) != ReasonRemoved {
		t.Fatalf("removed: %q", groupLeft(t, 3))
	}
	if err := r.svc.Ban(ctx, actor(1), id, BanInput{UserID: 4, DeleteHours: 24}); err != nil {
		t.Fatal(err)
	}
	if groupLeft(t, 4) != ReasonBanned {
		t.Fatalf("banned: %q", groupLeft(t, 4))
	}
	if _, out := subscriptions(r.pub.takeSteps()); !slices.Equal(out, []int64{2, 3, 4}) {
		t.Fatalf("all three must stop getting pushes, got %v", out)
	}
	if c := convRow(t, id); c.MemberCount != 1 {
		t.Fatalf("member_count %d", c.MemberCount)
	}
	var left int64
	testDB.Raw(`SELECT count(*) FROM chat_message WHERE sender_id = 4 AND kind = 'message' AND deleted_at IS NULL`).Scan(&left)
	if left != 0 {
		t.Fatal("delete_hours left the banned person's messages")
	}
	for _, uid := range []int64{2, 3, 4} {
		_, err := r.svc.Messages(ctx, actor(uid), id, MessageQuery{})
		wantErr(t, err, ErrNotFound)
		_, err = r.svc.GroupUpdates(ctx, actor(uid), id, 0, 0)
		wantErr(t, err, ErrNotFound)
	}

	if st, err := r.svc.JoinPublicGroup(ctx, actor(3), id); err != nil || st != JoinedNow {
		t.Fatalf("removed is not banned: %q %v", st, err)
	}
	_, err := r.svc.JoinPublicGroup(ctx, actor(4), id)
	wantErr(t, err, ErrBanned)
	if out, err := r.svc.AddMembers(ctx, actor(1), id, []int64{4}); err != nil || out[0].Status != InviteRefused {
		t.Fatalf("a ban holds against an invitation too: %+v %v", out, err)
	}
	if err := r.svc.Unban(ctx, actor(1), id, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.JoinPublicGroup(ctx, actor(4), id); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Ban(ctx, actor(1), id, BanInput{UserID: 4, ExpiresAt: ptr(r.clock.Add(time.Hour))}); err != nil {
		t.Fatal(err)
	}
	r.advance(2 * time.Hour)
	if _, err := r.svc.JoinPublicGroup(ctx, actor(4), id); err != nil {
		t.Fatalf("the ban ran out: %v", err)
	}
	wantErr(t, r.svc.LeaveGroup(ctx, actor(1), id), ErrNotPermitted)
}

func TestWhoStandsAboveWhom(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3, 4)
	for _, uid := range []int64{2, 3} {
		if _, err := r.svc.UpdateMember(ctx, actor(1), id, uid, MemberPatch{Role: ptr(model.RoleAdmin)}); err != nil {
			t.Fatal(err)
		}
	}
	wantErr(t, r.svc.RemoveMember(ctx, actor(2), id, 3), ErrNotPermitted)
	wantErr(t, r.svc.RemoveMember(ctx, actor(2), id, 1), ErrNotPermitted)
	wantErr(t, r.svc.Ban(ctx, actor(2), id, BanInput{UserID: 1}), ErrNotPermitted)
	wantErr(t, r.svc.RemoveMember(ctx, actor(4), id, 3), ErrNotPermitted)
	_, err := r.svc.UpdateMember(ctx, actor(2), id, 4, MemberPatch{Role: ptr(model.RoleAdmin)})
	wantErr(t, err, ErrNotPermitted)
	wantErr(t, r.svc.TransferGroup(ctx, actor(2), id, 2), ErrNotPermitted)
	wantErr(t, r.svc.DissolveGroup(ctx, actor(2), id), ErrNotPermitted)
	_, err = r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	wantErr(t, err, ErrNotPermitted)

	if err := r.svc.TransferGroup(ctx, actor(1), id, 2); err != nil {
		t.Fatal(err)
	}
	if a, b := member(t, id, 1).Role, member(t, id, 2).Role; a != model.RoleAdmin || b != model.RoleOwner {
		t.Fatalf("after handing over: %s %s", a, b)
	}
	if err := r.svc.LeaveGroup(ctx, actor(1), id); err != nil {
		t.Fatal(err)
	}
	if m := member(t, id, 1); m.Role != model.RoleMember {
		t.Fatal("someone who left and comes back must not be an administrator still")
	}
}

func TestOneMembersComingsAndGoingsAreNotAnnouncedInALargeGroup(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	r.join(t, id, 3)
	var kinds []string
	for _, u := range r.pushes(t) {
		kinds = append(kinds, u.Kind)
	}
	if !slices.Equal(kinds, []string{model.UpdateNewMessage, model.UpdateMember}) {
		t.Fatalf("small group: %v", kinds)
	}
	if err := r.svc.LeaveGroup(ctx, actor(3), id); err != nil {
		t.Fatal(err)
	}
	crowd(t, id, noticeGroupSize)
	last := convRow(t, id).LastSeq
	r.pushes(t)
	for range 3 {
		r.join(t, id, 3)
		if err := r.svc.LeaveGroup(ctx, actor(3), id); err != nil {
			t.Fatal(err)
		}
	}
	ups := r.pushes(t)
	if len(ups) != 1 || ups[0].Kind != model.UpdateConversation {
		t.Fatalf("six moves within ten seconds tell the new count once: %+v", ups)
	}
	if convRow(t, id).LastSeq != last {
		t.Fatal("no service message either")
	}
	r.join(t, id, 3)
	if m := member(t, id, 3); *m.NotificationLevel != model.NotifyMentions {
		t.Fatal("joining a large group starts with mentions only")
	}
}

func TestTheGroupFillsUp(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	testDB.Exec(`UPDATE chat_conversation SET member_count = ? WHERE id = ?`, maxGroupMembers-1, id)
	if _, err := r.svc.JoinPublicGroup(ctx, actor(2), id); err != nil {
		t.Fatal(err)
	}
	_, err := r.svc.JoinPublicGroup(ctx, actor(3), id)
	wantErr(t, err, ErrGroupFull)
}

func TestInviteLinks(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 4)
	_, err := r.svc.CreateInviteLink(ctx, actor(4), id, LinkInput{})
	wantErr(t, err, ErrNotPermitted)
	link, err := r.svc.CreateInviteLink(ctx, actor(1), id, LinkInput{UsageLimit: ptr(int32(1))})
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.svc.Invite(ctx, actor(2), link.Code)
	if err != nil || p.Title != "汉化组" || p.Standing != "none" {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if _, st, err := r.svc.JoinByInvite(ctx, actor(4), link.Code); err != nil || st != JoinedNow {
		t.Fatalf("already in: %q %v", st, err)
	}
	if _, st, err := r.svc.JoinByInvite(ctx, actor(2), link.Code); err != nil || st != JoinedNow {
		t.Fatalf("join: %q %v", st, err)
	}
	_, _, err = r.svc.JoinByInvite(ctx, actor(3), link.Code)
	wantErr(t, err, ErrNotFound)

	ask, err := r.svc.CreateInviteLink(ctx, actor(1), id, LinkInput{RequiresApproval: true, ExpiresAt: ptr(r.clock.Add(time.Hour))})
	if err != nil {
		t.Fatal(err)
	}
	r.pub.take()
	if _, st, err := r.svc.JoinByInvite(ctx, actor(3), ask.Code); err != nil || st != JoinRequested {
		t.Fatalf("ask: %q %v", st, err)
	}
	if ds := r.pub.take(); len(ds) != 1 || ds[0].UserID != 1 {
		t.Fatalf("the owner hears of the request: %+v", ds)
	}
	if n := stateOf(t, r, 1).Groups[0].JoinRequestCount; n != 1 {
		t.Fatalf("join_request_count %d", n)
	}
	if n := stateOf(t, r, 2).Groups[0].JoinRequestCount; n != 0 {
		t.Fatal("a plain member is not told")
	}
	if err := r.svc.DecideJoinRequest(ctx, actor(1), id, 3, true); err != nil {
		t.Fatal(err)
	}
	if m := member(t, id, 3); m.AcceptedAt == nil {
		t.Fatal("approved but not in")
	}
	wantErr(t, r.svc.DecideJoinRequest(ctx, actor(1), id, 3, true), ErrNotFound)

	linkID, _ := dto.ParseID(ask.ID)
	if err := r.svc.RevokeInviteLink(ctx, actor(1), id, linkID); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Invite(ctx, actor(2), ask.Code)
	wantErr(t, err, ErrNotFound)
}

func TestAnAdministratorsLinksGoWithThem(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 2, MemberPatch{Role: ptr(model.RoleAdmin)}); err != nil {
		t.Fatal(err)
	}
	link, err := r.svc.CreateInviteLink(ctx, actor(2), id, LinkInput{})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.RemoveMember(ctx, actor(1), id, 2); err != nil {
		t.Fatal(err)
	}
	_, _, err = r.svc.JoinByInvite(ctx, actor(3), link.Code)
	wantErr(t, err, ErrNotFound)
}

func TestPublicDirectory(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	small := r.group(t, GroupInput{Title: ptr("100%汉化"), Visibility: ptr(model.VisibilityPublic)})
	big := r.group(t, GroupInput{Title: ptr("聊天"), About: ptr("galgame 汉化"), Visibility: ptr(model.VisibilityPublic), JoinRequiresApproval: ptr(true)}, 2)
	private := r.group(t, GroupInput{Title: ptr("私下汉化")})
	ids := func(q, cursor string, limit int) (out []string, next string) {
		p, err := r.svc.Directory(ctx, actor(2), q, cursor, limit, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range p.Items {
			out = append(out, g.ConversationID)
		}
		return out, p.NextCursor
	}
	if got, _ := ids("", "", 0); !slices.Equal(got, []string{dto.ID(big), dto.ID(small)}) {
		t.Fatalf("largest first, private ones never: %v", got)
	}
	if got, _ := ids("汉化", "", 0); len(got) != 2 {
		t.Fatalf("by title or description: %v", got)
	}
	if got, _ := ids("0%", "", 0); !slices.Equal(got, []string{dto.ID(small)}) {
		t.Fatalf("%% is an ordinary character: %v", got)
	}
	got, next := ids("", "", 1)
	if more, _ := ids("", next, 1); !slices.Equal(append(got, more...), []string{dto.ID(big), dto.ID(small)}) {
		t.Fatalf("paging: %v then %v", got, more)
	}
	_, err := r.svc.PublicGroup(ctx, actor(2), dto.ID(private))
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.JoinPublicGroup(ctx, actor(2), private)
	wantErr(t, err, ErrNotFound)

	if err := r.svc.SuspendGroup(ctx, nil, small, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := ids("", "", 0); slices.Contains(got, dto.ID(small)) {
		t.Fatal("a suspended group is still offered")
	}
}

func TestASuspendedGroupCanOnlyBeReadAndLeft(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	r.pushes(t)
	if err := r.svc.SuspendGroup(ctx, nil, id, true); err != nil {
		t.Fatal(err)
	}
	if ups := r.pushes(t); len(ups) != 1 || !strings.Contains(string(ups[0].Data), `"suspended":true`) {
		t.Fatalf("members are told: %+v", ups)
	}
	_, err := r.svc.Send(ctx, actor(1), id, SendInput{Text: "x"})
	wantErr(t, err, ErrGroupSuspended)
	_, err = r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{Title: ptr("换个名字")})
	wantErr(t, err, ErrGroupSuspended)
	if _, err := r.svc.Messages(ctx, actor(2), id, MessageQuery{}); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.LeaveGroup(ctx, actor(2), id); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.SuspendGroup(ctx, nil, id, false); err != nil {
		t.Fatal(err)
	}
	r.send(t, 1, id, "恢复")
}

func TestDissolvingTellsEveryone(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	if _, err := r.svc.AddMembers(ctx, actor(1), id, []int64{3}); err != nil {
		t.Fatal(err)
	}
	crowd(t, id, dissolveBatch+50)
	if err := r.svc.DissolveGroup(ctx, actor(1), id); err != nil {
		t.Fatal(err)
	}
	r.svc.bg.Wait()
	for _, uid := range []int64{1, 2, 3, 1001, 1000 + dissolveBatch + 50} {
		if groupLeft(t, uid) != ReasonDissolved {
			t.Errorf("user %d was not told", uid)
		}
	}
	if st := stateOf(t, r, 2); len(st.Groups) != 0 || st.UnreadConversationCount != 0 {
		t.Fatalf("%+v", st)
	}
	_, err := r.svc.Conversation(ctx, grouper(2), id)
	wantErr(t, err, ErrNotFound)
}

func TestDissolvingIsFinishedAfterARestart(t *testing.T) {
	r := newRig(t, 1, 2)
	id := r.group(t, GroupInput{}, 2)
	testDB.Exec(`UPDATE chat_conversation SET deleted_at = now() WHERE id = ?`, id)
	if err := r.svc.FinishDissolved(context.Background()); err != nil {
		t.Fatal(err)
	}
	if groupLeft(t, 2) != ReasonDissolved {
		t.Fatal("the member was never told")
	}
}

func TestErasingAnAccountFromAGroup(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 3, MemberPatch{Role: ptr(model.RoleAdmin)}); err != nil {
		t.Fatal(err)
	}
	m := r.send(t, 1, id, "我的话")
	if _, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "引用", ReplyToSeq: &m.Seq, ReplyQuote: &QuoteInput{Text: "的话", Offset: 1}}); err != nil {
		t.Fatal(err)
	}
	r.pushes(t)
	if err := r.svc.PurgeAccount(ctx, 1); err != nil {
		t.Fatal(err)
	}
	var kept int64
	testDB.Raw(`SELECT count(*) FROM chat_message WHERE sender_id = 1 AND text <> '' OR reply_quote::text LIKE '%的话%'`).Scan(&kept)
	if kept != 0 {
		t.Fatal("the erased account's words are still there")
	}
	if member(t, id, 3).Role != model.RoleOwner {
		t.Fatal("the administrator takes the group over")
	}
	var kinds []string
	for _, u := range r.pushes(t) {
		kinds = append(kinds, u.Kind)
	}
	if !slices.Contains(kinds, model.UpdateDeleteMessages) || !slices.Contains(kinds, model.UpdateMember) {
		t.Fatalf("the others are told: %v", kinds)
	}
	for _, uid := range []int64{2, 3} {
		if err := r.svc.PurgeAccount(ctx, uid); err != nil {
			t.Fatal(err)
		}
	}
	var left int64
	testDB.Raw(`SELECT count(*) FROM chat_conversation WHERE id = ?`, id).Scan(&left)
	if left != 0 {
		t.Fatal("a group nobody is in stays behind")
	}
}

func TestMemberListAndSearch(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4, 5)
	ctx := context.Background()
	for id, name := range map[int64]string{1: "Kun", 2: "小鲲", 3: "Kana", 4: "akun", 5: "别人"} {
		p := r.users.m[id]
		p.Name = name
		r.users.m[id] = p
	}
	id := r.group(t, GroupInput{}, 2, 3, 4)
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 4, MemberPatch{Role: ptr(model.RoleAdmin)}); err != nil {
		t.Fatal(err)
	}
	var got []string
	cursor := ""
	for {
		p, err := r.svc.Members(ctx, actor(2), id, "", cursor, 1)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, p.Members[0].UserID)
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if len(got) != 4 || got[0] != "1" || got[1] != "4" {
		t.Fatalf("owner, administrators, then the rest: %v", got)
	}
	find := func(q string) (out []string) {
		p, err := r.svc.SearchMembers(ctx, actor(2), id, q, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Members {
			out = append(out, m.UserID)
		}
		return
	}
	if got := find("KU"); !slices.Equal(got, []string{"1", "4"}) {
		t.Fatalf("names starting with it first: %v", got)
	}
	if got := find("别"); len(got) != 0 {
		t.Fatalf("not a member: %v", got)
	}
	r.join(t, id, 5)
	if got := find("别"); !slices.Equal(got, []string{"5"}) {
		t.Fatalf("just joined: %v", got)
	}
	if err := r.svc.RemoveMember(ctx, actor(1), id, 5); err != nil {
		t.Fatal(err)
	}
	if got := find("别"); len(got) != 0 {
		t.Fatalf("just removed: %v", got)
	}
	_, err := r.svc.SearchMembers(ctx, actor(5), id, "k", 0)
	wantErr(t, err, ErrNotFound)
}

func TestReadByAndTypingStopAboveAHundred(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	m := r.send(t, 1, id, "看到请回复")
	msgID, _ := dto.ParseID(m.ID)
	if _, err := r.svc.Read(ctx, actor(2), id, m.Seq); err != nil {
		t.Fatal(err)
	}
	res, err := r.svc.ReadBy(ctx, actor(1), msgID)
	if err != nil || len(res.Readers) != 1 || res.Readers[0].UserID != "2" {
		t.Fatalf("read by: %+v %v", res, err)
	}
	r.pub.takeSteps()
	if err := r.svc.Typing(ctx, actor(1), id); err != nil {
		t.Fatal(err)
	}
	if steps := r.pub.takeSteps(); len(steps) != 1 || steps[0].conv != id {
		t.Fatalf("one push for the group: %+v", steps)
	}
	crowd(t, id, receiptGroupSize)
	r.advance(time.Minute)
	if err := r.svc.Typing(ctx, actor(1), id); err != nil {
		t.Fatal(err)
	}
	if steps := r.pub.takeSteps(); len(steps) != 0 {
		t.Fatalf("typing in a large group: %+v", steps)
	}
	_, err = r.svc.ReadBy(ctx, actor(1), msgID)
	wantErr(t, err, ErrNotPermitted)
	if f := stateDetail(t, r, 1, id).Group.Features; f.ReadBy || f.Typing {
		t.Fatalf("features: %+v", f)
	}
}

func stateDetail(t *testing.T, r *rig, uid, id int64) dto.ConversationDetail {
	t.Helper()
	res, err := r.svc.Conversation(context.Background(), grouper(uid), id)
	if err != nil {
		t.Fatal(err)
	}
	return res.Conversation
}

func TestGroupsAndDirectsShareOneList(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	var want []string
	for i := range 6 {
		r.advance(time.Minute)
		var id int64
		if i%2 == 0 {
			id = r.group(t, GroupInput{Title: ptr("群")})
		} else {
			peer := int64(100 + i)
			r.users.m[peer] = Profile{ID: peer, Name: "p", CreatedAt: old}
			id = r.direct(t, 1, peer)
		}
		r.send(t, 1, id, "x")
		want = append([]string{dto.ID(id)}, want...)
	}
	var got []string
	cursor := ""
	for {
		p, err := r.svc.ListConversations(ctx, grouper(1), FolderInbox, cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range p.Conversations {
			got = append(got, c.ID)
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("newest activity first, each once\n want %v\n got  %v", want, got)
	}
	last, _ := dto.ParseID(want[5])
	if _, err := r.svc.UpdateDialog(ctx, actor(1), last, DialogPatch{Pinned: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.svc.ListConversations(ctx, grouper(1), FolderInbox, "", 2); p.Conversations[0].ID != want[5] || p.Conversations[1].ID != want[0] {
		t.Fatalf("the pinned group on top: %s", p.Conversations[0].ID)
	}
}

func TestAnArchivedGroupComesBackWithANewMessageUnlessMuted(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	in := func(folder string) bool {
		p, err := r.svc.ListConversations(ctx, grouper(2), folder, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(p.Conversations) == 1
	}
	r.advance(time.Minute)
	if _, err := r.svc.UpdateDialog(ctx, actor(2), id, DialogPatch{Archived: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if !in(FolderArchive) || in(FolderInbox) {
		t.Fatal("not archived")
	}
	r.advance(time.Minute)
	r.send(t, 1, id, "在吗")
	if in(FolderArchive) || !in(FolderInbox) {
		t.Fatal("a new message brings it back")
	}
	r.advance(time.Minute)
	if st, err := r.svc.UpdateDialog(ctx, actor(2), id, DialogPatch{Archived: ptr(true)}); err != nil || !st.Archived || !in(FolderArchive) {
		t.Fatalf("archiving it a second time did nothing: %+v %v", st, err)
	}
	r.advance(time.Minute)
	if _, err := r.svc.UpdateDialog(ctx, actor(2), id, DialogPatch{Archived: ptr(true), Muted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if !in(FolderArchive) {
		t.Fatal("archived again")
	}
	r.advance(time.Minute)
	r.send(t, 1, id, "在吗")
	if !in(FolderArchive) {
		t.Fatal("a muted one stays archived")
	}
}

type recordingForwarder struct{ got []trustclient.ForwardRequest }

func (f *recordingForwarder) Forward(_ context.Context, r trustclient.ForwardRequest) (int64, bool, error) {
	f.got = append(f.got, r)
	return 77, true, nil
}

func TestReportingAGroup(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{Title: ptr("可疑的群"), Visibility: ptr(model.VisibilityPublic)}, 2)
	if res, err := r.svc.ReportGroup(ctx, actor(3), id, "spam", nil); err != nil || !res.Created {
		t.Fatalf("anyone who can see it in the directory: %+v %v", res, err)
	}
	if res, err := r.svc.ReportGroup(ctx, actor(3), id, "spam", nil); err != nil || res.Created {
		t.Fatalf("twice: %+v %v", res, err)
	}
	fwd := &recordingForwarder{}
	if n, err := r.svc.ForwardGroupReports(ctx, fwd); err != nil || n != 1 || fwd.got[0].SubjectKind != GroupSubjectKind || !strings.Contains(*fwd.got[0].ContextNote, "可疑的群") {
		t.Fatalf("forward: %+v %v", fwd.got, err)
	}
	cb := trustclient.Callback{SubjectKind: GroupSubjectKind, SubjectID: dto.ID(id), Action: trustclient.ActionRemove, DispositionID: 5}
	if res, err := r.svc.ApplyDisposition(ctx, cb); err != nil || res != DispositionApplied {
		t.Fatalf("%v %v", res, err)
	}
	_, err := r.svc.Send(ctx, actor(1), id, SendInput{Text: "x"})
	wantErr(t, err, ErrGroupSuspended)

	hidden := r.group(t, GroupInput{Title: ptr("私密")})
	_, err = r.svc.ReportGroup(ctx, actor(3), hidden, "spam", nil)
	wantErr(t, err, ErrNotFound)
}

func TestTrustRemovesAGroupMessage(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2, 3)
	m := r.send(t, 2, id, "违规")
	msgID, _ := dto.ParseID(m.ID)
	if _, err := r.svc.Report(ctx, actor(3), msgID, "illegal", nil); err != nil {
		t.Fatal(err)
	}
	before := len(updatesOf(t, 3))
	r.pushes(t)
	if _, err := r.svc.ApplyDisposition(ctx, trustclient.Callback{SubjectKind: SubjectKind, SubjectID: m.ID, Action: trustclient.ActionRemove, DispositionID: 5}); err != nil {
		t.Fatal(err)
	}
	if ups := r.pushes(t); len(ups) != 1 || ups[0].Kind != model.UpdateDeleteMessages {
		t.Fatalf("one push for the group: %+v", ups)
	}
	if len(updatesOf(t, 3)) != before {
		t.Fatal("a removal must not be written once per member")
	}
	var rep model.ChatReport
	testDB.Where("message_id = ?", msgID).Take(&rep)
	if rep.Resolution == nil || *rep.Resolution != model.ResolutionRemoved {
		t.Fatalf("report: %+v", rep)
	}
}

func TestOwnedGroupLimitHoldsAgainstTwoAtOnce(t *testing.T) {
	r := newRig(t, 1)
	for range maxOwnedGroups - 1 {
		r.group(t, GroupInput{})
	}
	errs := make(chan error, 4)
	for range 4 {
		go func() {
			_, _, err := r.svc.CreateGroup(context.Background(), grouper(1), GroupInput{Title: ptr("又一个")}, nil)
			errs <- err
		}()
	}
	ok := 0
	for range 4 {
		if <-errs == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("%d of 4 creations got the last place", ok)
	}
}

func TestSendersAndJoinersAtOnceKeepTheStreamWhole(t *testing.T) {
	r := newRig(t, 1)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	start := *convRow(t, id).LastUpdateSeq
	errs := make(chan error, groupMessagesPerSecond)
	for i := range groupMessagesPerSecond {
		uid := int64(10 + i)
		r.users.m[uid] = Profile{ID: uid, Name: "n", CreatedAt: old}
		go func() {
			_, err := r.svc.JoinPublicGroup(ctx, actor(uid), id)
			if err == nil {
				_, err = r.svc.Send(ctx, actor(uid), id, SendInput{Text: "hi"})
			}
			errs <- err
		}()
	}
	for range groupMessagesPerSecond {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	c := convRow(t, id)
	var n, seqs, members int64
	testDB.Raw(`SELECT count(*) FROM chat_conversation_update WHERE conversation_id = ? AND update_seq > ?`, id, start).Scan(&n)
	testDB.Raw(`SELECT count(*) FROM chat_message WHERE conversation_id = ?`, id).Scan(&seqs)
	testDB.Raw(`SELECT count(*) FROM chat_member WHERE conversation_id = ? AND left_at IS NULL`, id).Scan(&members)
	if n != *c.LastUpdateSeq-start || seqs != c.LastSeq || members != int64(c.MemberCount) || members != groupMessagesPerSecond+1 {
		t.Fatalf("updates %d of %d, messages %d of %d, members %d of %d", n, *c.LastUpdateSeq-start, seqs, c.LastSeq, members, c.MemberCount)
	}
}

func TestAGroupPassesToItsLongestServingAdministrator(t *testing.T) {
	r := newRig(t, 1, 2)
	id := r.group(t, GroupInput{})
	crowd(t, id, 60)
	testDB.Exec(`UPDATE chat_member SET joined_at = now() - interval '9 days' WHERE conversation_id = ? AND user_id = 1010`, id)
	testDB.Exec(`UPDATE chat_member SET role = 'admin', joined_at = now() - interval '5 days' WHERE conversation_id = ? AND user_id = 1040`, id)
	testDB.Exec(`UPDATE chat_member SET role = 'admin', joined_at = now() - interval '7 days' WHERE conversation_id = ? AND user_id = 1050`, id)
	if err := r.svc.PurgeAccount(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	var owners []int64
	testDB.Raw(`SELECT user_id FROM chat_member WHERE conversation_id = ? AND role = 'owner' AND left_at IS NULL`, id).Scan(&owners)
	if !slices.Equal(owners, []int64{1050}) {
		t.Fatalf("owner now %v", owners)
	}
}
