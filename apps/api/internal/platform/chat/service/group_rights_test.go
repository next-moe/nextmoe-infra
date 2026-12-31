package service

import (
	"context"
	"testing"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

func staff(uid int64) Actor {
	a := grouper(uid)
	a.MayModerate = true
	return a
}

func (r *rig) patch(t *testing.T, a Actor, conv, uid int64, p MemberPatch) *dto.Member {
	t.Helper()
	m, err := r.svc.UpdateMember(context.Background(), a, conv, uid, p)
	if err != nil {
		t.Fatalf("patch member %d by %d: %v", uid, a.UserID, err)
	}
	return m
}

func roleOf(t *testing.T, conv, uid int64) string { t.Helper(); return member(t, conv, uid).Role }

func TestASiteAdministratorStandsAboveTheOwner(t *testing.T) {
	r := newRig(t, 1, 2, 3, 9)
	ctx := context.Background()
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2, 3)
	msg := r.send(t, 1, conv, "from the owner")

	_, err := r.svc.Conversation(ctx, grouper(9), conv)
	wantErr(t, err, ErrNotFound)
	res, err := r.svc.Conversation(ctx, staff(9), conv)
	if err != nil || res.Conversation.Me.Member || !res.Conversation.Me.Staff {
		t.Fatalf("a site administrator's view from outside: %+v %v", res, err)
	}
	page, err := r.svc.Messages(ctx, staff(9), conv, MessageQuery{})
	if err != nil || page.Messages[len(page.Messages)-1].Text != "from the owner" {
		t.Fatalf("reading a public group from outside: %+v %v", page, err)
	}
	_, err = r.svc.Send(ctx, staff(9), conv, SendInput{Text: "hi"})
	wantErr(t, err, ErrNotFound)

	if _, err := r.svc.DeleteMessages(ctx, staff(9), conv, []int64{msg.Seq}, true); err != nil {
		t.Fatalf("delete the owner's message: %v", err)
	}
	r.patch(t, staff(9), conv, 2, MemberPatch{Restricted: ptr(true)})
	if _, err := r.svc.UpdateGroup(ctx, staff(9), conv, GroupInput{Title: ptr("renamed")}); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Ban(ctx, staff(9), conv, BanInput{UserID: 1}); err != nil {
		t.Fatalf("ban the owner: %v", err)
	}
	if roleOf(t, conv, 2) != model.RoleOwner || roleOf(t, conv, 1) != model.RoleMember {
		t.Fatal("the group must go to the longest-serving member when its owner is banned")
	}
	if err := r.svc.TransferGroup(ctx, staff(9), conv, 3); err != nil {
		t.Fatal(err)
	}
	if roleOf(t, conv, 3) != model.RoleOwner || roleOf(t, conv, 2) != model.RoleAdmin {
		t.Fatal("handing the group over moves it from its owner, not from the caller")
	}
	log, err := r.svc.AdminLog(ctx, grouper(3), conv, 0, 0)
	if err != nil || len(log.Items) < 5 {
		t.Fatalf("what a site administrator did is in the log: %+v %v", log, err)
	}
	for _, i := range log.Items {
		if i.ActorID == "9" && string(i.Data) == "{}" {
			t.Errorf("%s is not marked as done by the site", i.Action)
		}
	}
	if err := r.svc.DissolveGroup(ctx, staff(9), conv); err != nil {
		t.Fatal(err)
	}
	r.svc.WaitBackground()
}

func TestAPrivateGroupStaysUnreadByTheSite(t *testing.T) {
	r := newRig(t, 1, 2, 9)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2)
	msg := r.send(t, 1, conv, "secret")
	if err := r.svc.SetPinned(ctx, grouper(1), conv, msg.Seq, true); err != nil {
		t.Fatal(err)
	}

	res, err := r.svc.Conversation(ctx, staff(9), conv)
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Conversation; c.LastMessage != nil || len(c.PinnedMessages) != 0 {
		t.Fatalf("a private group's messages leaked: %+v", c)
	}
	_, err = r.svc.Messages(ctx, staff(9), conv, MessageQuery{})
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.GroupUpdates(ctx, staff(9), conv, 0, 0)
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.DeleteMessages(ctx, staff(9), conv, []int64{msg.Seq}, true)
	wantErr(t, err, ErrNotPermitted)
	wantErr(t, r.svc.SetPinned(ctx, staff(9), conv, msg.Seq, false), ErrNotPermitted)

	if err := r.svc.RemoveMember(ctx, staff(9), conv, 2); err != nil {
		t.Fatalf("acting on its members: %v", err)
	}
	err = r.svc.RemoveMember(ctx, staff(9), conv, 1)
	wantErr(t, err, ErrNotPermitted)
	if err := r.svc.SuspendGroup(ctx, ptr(staff(9)), conv, true); err != nil {
		t.Fatal(err)
	}
	page, err := r.svc.Directory(ctx, staff(9), "", "", 0, true)
	if err != nil || len(page.Items) != 1 || !page.Items[0].Suspended {
		t.Fatalf("every group: %+v %v", page, err)
	}
	_, err = r.svc.Directory(ctx, grouper(1), "", "", 0, true)
	wantErr(t, err, ErrNotPermitted)

	direct := r.direct(t, 1, 2)
	_, err = r.svc.Messages(ctx, staff(9), direct, MessageQuery{})
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.Conversation(ctx, staff(9), direct)
	wantErr(t, err, ErrNotFound)
}

func TestAnAdministratorHasOnlyTheRightsGiven(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4, 5)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3, 4, 5)
	theirs := r.send(t, 4, conv, "x")
	admin := ptr(model.RoleAdmin)

	m := r.patch(t, grouper(1), conv, 2, MemberPatch{Role: admin, AdminRights: &dto.AdminRights{Pin: true, AddAdmins: true}})
	if m.AdminRights == nil || !m.AdminRights.Pin || m.AdminRights.BanMembers {
		t.Fatalf("rights: %+v", m.AdminRights)
	}
	_, err := r.svc.DeleteMessages(ctx, grouper(2), conv, []int64{theirs.Seq}, true)
	wantErr(t, err, ErrNotPermitted)
	wantErr(t, r.svc.RemoveMember(ctx, grouper(2), conv, 4), ErrNotPermitted)
	_, err = r.svc.UpdateGroup(ctx, grouper(2), conv, GroupInput{SlowModeSeconds: ptr(int32(5))})
	wantErr(t, err, ErrNotPermitted)
	_, err = r.svc.UpdateMember(ctx, grouper(2), conv, 4, MemberPatch{Tag: ptr("字幕")})
	wantErr(t, err, ErrNotPermitted)
	if err := r.svc.SetPinned(ctx, grouper(2), conv, theirs.Seq, true); err != nil {
		t.Fatal(err)
	}

	_, err = r.svc.UpdateMember(ctx, grouper(2), conv, 3, MemberPatch{Role: admin, AdminRights: &dto.AdminRights{BanMembers: true}})
	wantErr(t, err, ErrNotPermitted)
	if m := r.patch(t, grouper(2), conv, 3, MemberPatch{Role: admin}); !m.AdminRights.Pin || m.AdminRights.BanMembers {
		t.Fatalf("an administrator gave away more than they hold: %+v", m.AdminRights)
	}
	_, err = r.svc.UpdateMember(ctx, grouper(2), conv, 3, MemberPatch{Role: ptr(model.RoleMember)})
	wantErr(t, err, ErrNotPermitted)

	m = r.patch(t, grouper(1), conv, 3, MemberPatch{AdminRights: &dto.AdminRights{BanMembers: true}})
	if m.AdminRights.Pin || !m.AdminRights.BanMembers {
		t.Fatalf("changed rights: %+v", m.AdminRights)
	}
	if err := r.svc.RemoveMember(ctx, grouper(3), conv, 5); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.UpdateMember(ctx, grouper(1), conv, 4, MemberPatch{AdminRights: &dto.AdminRights{Pin: true}})
	wantInvalid(t, err)
	r.patch(t, grouper(1), conv, 3, MemberPatch{Role: ptr(model.RoleMember)})
	if m := member(t, conv, 3); m.AdminRights != 0 {
		t.Fatalf("a former administrator keeps rights %b", m.AdminRights)
	}
}

func TestMemberTags(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3)

	r.patch(t, grouper(2), conv, 2, MemberPatch{Tag: ptr("  翻译   担当 ")})
	if got := r.send(t, 2, conv, "hi"); got.SenderTag == nil || *got.SenderTag != "翻译 担当" || got.SenderRole == nil || *got.SenderRole != model.RoleMember {
		t.Fatalf("a message shows its sender's tag: %+v", got)
	}
	for _, bad := range []string{"群主", "超级管理员", "Admin", "站长", "官方", "12345678901234567"} {
		_, err := r.svc.UpdateMember(ctx, grouper(2), conv, 2, MemberPatch{Tag: &bad})
		wantInvalid(t, err)
	}
	_, err := r.svc.UpdateMember(ctx, grouper(2), conv, 3, MemberPatch{Tag: ptr("x")})
	wantErr(t, err, ErrNotPermitted)
	r.patch(t, grouper(1), conv, 3, MemberPatch{Tag: ptr("校对")})

	if _, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{CanEditTag: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.UpdateMember(ctx, grouper(2), conv, 2, MemberPatch{Tag: ptr("别的")})
	wantErr(t, err, ErrNotPermitted)
	r.patch(t, grouper(1), conv, 2, MemberPatch{Tag: ptr("")})
	if m := member(t, conv, 2); m.Tag != nil {
		t.Fatalf("an empty tag removes it, got %q", *m.Tag)
	}
	if err := r.svc.LeaveGroup(ctx, grouper(3), conv); err != nil {
		t.Fatal(err)
	}
	r.join(t, conv, 3)
	if m := member(t, conv, 3); m.Tag != nil {
		t.Fatal("a tag outlived the membership")
	}
}

func TestATickTurnsDoubleOnceSomeoneElseHasRead(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3)
	peer := func(uid int64) int64 {
		t.Helper()
		res, err := r.svc.Conversation(ctx, grouper(uid), conv)
		if err != nil {
			t.Fatal(err)
		}
		return res.Conversation.PeerReadSeq
	}
	mine := r.send(t, 1, conv, "read me")
	if got := peer(1); got >= mine.Seq {
		t.Fatalf("nobody has read it, yet others are at %d of %d", got, mine.Seq)
	}
	if got := peer(2); got != mine.Seq {
		t.Fatalf("the sender has read their own message: %d of %d", got, mine.Seq)
	}
	r.pub.takeSteps()
	read := func(uid, seq int64) (told int) {
		t.Helper()
		if _, err := r.svc.Read(ctx, grouper(uid), conv, seq); err != nil {
			t.Fatal(err)
		}
		for _, s := range r.pub.takeSteps() {
			if m, ok := s.data.(map[string]any); ok && m["type"] == "group_peer_read" {
				told++
				if m["user_id"] != dto.ID(uid) || m["max_seq"] != seq {
					t.Errorf("push: %v", m)
				}
			}
		}
		return told
	}
	if read(2, mine.Seq) != 1 || peer(1) != mine.Seq {
		t.Fatal("the first reader turns the tick double, live and on reload")
	}
	if read(3, mine.Seq) != 0 {
		t.Fatal("a second reader changes nothing for anybody")
	}
	next := r.send(t, 3, conv, "answer")
	if peer(3) >= next.Seq || peer(1) != next.Seq {
		t.Fatalf("after 3 sent %d: others of 3 at %d, of 1 at %d", next.Seq, peer(3), peer(1))
	}
	if read(1, next.Seq) != 1 || peer(3) != next.Seq {
		t.Fatal("the reader who caught up with the furthest one counts for them")
	}
}

func TestAChipNamesUpToThreeReactors(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4)
	ctx := context.Background()
	conv := r.group(t, GroupInput{}, 2, 3, 4)
	id, _ := dto.ParseID(r.send(t, 1, conv, "x").ID)
	for uid := int64(4); uid >= 1; uid-- {
		r.advance(1e9)
		got, err := r.svc.React(ctx, grouper(uid), id, ptr("like"))
		if err != nil {
			t.Fatal(err)
		}
		want := int(5 - uid)
		if want > 3 {
			want = 0
		}
		if len(got[0].Reactors) != want || want > 0 && got[0].Reactors[0] != "4" {
			t.Fatalf("after %d reacted: %+v", uid, got)
		}
	}
}
