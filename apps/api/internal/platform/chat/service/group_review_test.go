package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
	"api/pkg/trustclient"

	"gorm.io/gorm"
)

func TestLeavingDoesNotLiftARestriction(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic), SlowModeSeconds: ptr(int32(3600))}, 2)
	again := func() {
		t.Helper()
		if err := r.svc.LeaveGroup(ctx, actor(2), id); err != nil {
			t.Fatal(err)
		}
		if _, err := r.svc.JoinPublicGroup(ctx, actor(2), id); err != nil {
			t.Fatal(err)
		}
	}
	r.send(t, 2, id, "一")
	again()
	var slow *SlowModeError
	if _, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "二"}); !errors.As(err, &slow) {
		t.Fatalf("slow mode after coming back: %v", err)
	}
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 2, MemberPatch{Restricted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	again()
	_, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "三"})
	wantErr(t, err, ErrRestricted)
}

func TestClearingWhileAMessageArrivesClearsItToo(t *testing.T) {
	r := newRig(t, 1, 2)
	conv := r.direct(t, 1, 2)
	r.send(t, 1, conv, "旧")
	arriving := testDB.Begin()
	if err := arriving.Exec(`SELECT 1 FROM chat_member WHERE conversation_id = ? AND user_id = 2 FOR UPDATE`, conv).Error; err != nil {
		t.Fatal(err)
	}
	cleared := make(chan error, 1)
	go func() { cleared <- r.svc.ClearHistory(context.Background(), actor(2), conv, true) }()
	time.Sleep(150 * time.Millisecond)
	for _, sql := range []string{
		`INSERT INTO chat_message (conversation_id, seq, sender_id, kind, text, origin_site, silent, created_at) VALUES (?, 2, 1, 'message', '新', 's', false, now())`,
		`UPDATE chat_conversation SET last_seq = 2 WHERE id = ?`,
		`UPDATE chat_member SET unread_count = unread_count + 1, last_message_at = now() WHERE conversation_id = ?`,
	} {
		if err := arriving.Exec(sql, conv).Error; err != nil {
			t.Fatal(err)
		}
	}
	arriving.Commit()
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	if m := member(t, conv, 2); m.ClearedThroughSeq != 2 {
		t.Fatalf("message 2 is neither cleared (through %d) nor shown (last_message_at %v, %d unread)", m.ClearedThroughSeq, m.LastMessageAt, m.UnreadCount)
	}
}

func TestADissolvedGroupKeepsNoMessages(t *testing.T) {
	r := newRig(t, 1, 2)
	id := r.group(t, GroupInput{}, 2)
	r.send(t, 2, id, "解散后不应留下")
	if err := r.svc.DissolveGroup(context.Background(), actor(1), id); err != nil {
		t.Fatal(err)
	}
	r.svc.bg.Wait()
	var left int64
	testDB.Raw(`SELECT (SELECT count(*) FROM chat_message WHERE conversation_id = ?) + (SELECT count(*) FROM chat_conversation WHERE id = ?)`, id, id).Scan(&left)
	if left != 0 {
		t.Fatal("a later purge of the sender's account cannot reach these messages")
	}
	if groupLeft(t, 2) != ReasonDissolved {
		t.Fatal("the member was not told")
	}
}

// PostgreSQL refuses a statement with more than 65,535 parameters, and the
// account purge stops for everybody at the first account that fails.
func TestErasingSomeoneWithVeryManyMessages(t *testing.T) {
	r := newRig(t, 1, 2)
	const n = 70000
	id := r.group(t, GroupInput{}, 2)
	base := convRow(t, id).LastSeq
	if err := testDB.Exec(`INSERT INTO chat_message (conversation_id, seq, sender_id, kind, text, origin_site, silent, created_at)
		SELECT ?, ? + g, 2, 'message', 'x', 's', false, now() FROM generate_series(1, ?) g`, id, base, n).Error; err != nil {
		t.Fatal(err)
	}
	testDB.Exec(`UPDATE chat_conversation SET last_seq = last_seq + ? WHERE id = ?`, n, id)
	r.pub.takeSteps()
	if err := r.svc.PurgeAccount(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, s := range r.pub.takeSteps() {
		if p, ok := s.data.(GroupPush); ok {
			if len(p.Updates) > maxUpdatesInPush {
				t.Fatalf("%d updates in one push", len(p.Updates))
			}
			seen += len(p.Updates)
		}
	}
	if seen < n/maxSeqsPerCall {
		t.Fatalf("%d updates pushed", seen)
	}
}

func TestAskingAgainDoesNotUseUpALink(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{})
	link, err := r.svc.CreateInviteLink(ctx, actor(1), id, LinkInput{RequiresApproval: true, UsageLimit: ptr(int32(2))})
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, st, err := r.svc.JoinByInvite(ctx, actor(2), link.Code); err != nil || st != JoinRequested {
			t.Fatalf("%q %v", st, err)
		}
	}
	if _, _, err := r.svc.JoinByInvite(ctx, actor(3), link.Code); err != nil {
		t.Fatalf("one person pressing join used it up: %v", err)
	}
}

func TestABannedPersonIsNotInvitedEither(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{})
	if err := r.svc.Ban(ctx, actor(1), id, BanInput{UserID: 2}); err != nil {
		t.Fatal(err)
	}
	out, err := r.svc.AddMembers(ctx, actor(1), id, []int64{2})
	if err != nil || out[0].Status != InviteRefused {
		t.Fatalf("%+v %v", out, err)
	}
	if st := stateOf(t, r, 2); st.RequestCount != 0 {
		t.Fatal("an invitation that can only fail")
	}
}

func TestInvitingByCreatingGroupsIsLimitedToo(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	for i := range inviteCallsPerDay + 1 {
		res, _, err := r.svc.CreateGroup(ctx, grouper(1), GroupInput{Title: ptr("g")}, []int64{2})
		var limited *RateLimitError
		if i == inviteCallsPerDay {
			if !errors.As(err, &limited) {
				t.Fatalf("creation %d: %v", i+1, err)
			}
			break
		}
		if err != nil {
			t.Fatalf("creation %d: %v", i+1, err)
		}
		id, _ := dto.ParseID(res.Conversation.ID)
		if err := r.svc.DissolveGroup(ctx, actor(1), id); err != nil {
			t.Fatal(err)
		}
	}
	r.svc.bg.Wait()
}

func TestARetryUnderSlowModeGetsTheFirstMessage(t *testing.T) {
	r := newRig(t, 1, 2)
	id := r.group(t, GroupInput{SlowModeSeconds: ptr(int32(30))}, 2)
	hold := testDB.Begin()
	hold.Exec(`SELECT 1 FROM chat_conversation WHERE id = ? FOR UPDATE`, id)
	key := "11111111-2222-4333-8444-555555555555"
	type answer struct {
		id  string
		err error
	}
	got := make(chan answer, 2)
	for range 2 {
		go func() {
			res, err := r.svc.Send(context.Background(), actor(2), id, SendInput{Text: "hi", ClientMessageID: &key})
			if err != nil {
				got <- answer{err: err}
				return
			}
			got <- answer{id: res.Message.ID}
		}()
	}
	time.Sleep(150 * time.Millisecond)
	hold.Commit()
	a, b := <-got, <-got
	if a.err != nil || b.err != nil || a.id != b.id {
		t.Fatalf("one message, delivered, answered twice: %+v %+v", a, b)
	}
}

func TestLinksEndWithTheRoleThatMadeThem(t *testing.T) {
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
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 2, MemberPatch{Role: ptr(model.RoleMember)}); err != nil {
		t.Fatal(err)
	}
	_, _, err = r.svc.JoinByInvite(ctx, actor(3), link.Code)
	wantErr(t, err, ErrNotFound)
}

func TestRenamingIsNoWayAroundARestriction(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{CanEditInfo: ptr(true)}, 2)
	var limited *RateLimitError
	for i := range memberEditsPerWindow + 1 {
		_, err := r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Title: ptr("名字" + dto.ID(int64(i)))})
		if i < memberEditsPerWindow && err != nil || i == memberEditsPerWindow && !errors.As(err, &limited) {
			t.Fatalf("change %d: %v", i+1, err)
		}
	}
	r.advance(groupEditWindow)
	if _, err := r.svc.UpdateMember(ctx, actor(1), id, 2, MemberPatch{Restricted: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	_, err := r.svc.UpdateGroup(ctx, actor(2), id, GroupInput{Title: ptr("广告")})
	wantErr(t, err, ErrRestricted)
}

func TestHandingOverKeepsTheLimits(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	crowd(t, id, maxGroupAdmins)
	testDB.Exec(`UPDATE chat_member SET role = 'admin' WHERE conversation_id = ? AND user_id >= 1000`, id)
	wantErr(t, r.svc.TransferGroup(ctx, actor(1), id, 2), ErrNotPermitted)
	if err := r.svc.TransferGroup(ctx, actor(1), id, 1001); err != nil {
		t.Fatalf("to an administrator the number stays the same: %v", err)
	}

	mine := r.group(t, GroupInput{}, 2)
	for range maxOwnedGroups {
		if _, _, err := r.svc.CreateGroup(ctx, grouper(2), GroupInput{Title: ptr("g")}, nil); err != nil {
			t.Fatal(err)
		}
	}
	wantErr(t, r.svc.TransferGroup(ctx, actor(1), mine, 2), ErrNotPermitted)
}

func TestAGroupCanBeReportedAgainOnceDecided(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{Title: ptr("正常"), Visibility: ptr(model.VisibilityPublic)})
	if _, err := r.svc.ReportGroup(ctx, actor(2), id, "spam", nil); err != nil {
		t.Fatal(err)
	}
	fwd := &recordingForwarder{}
	if _, err := r.svc.ForwardGroupReports(ctx, fwd); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ApplyDisposition(ctx, trustclient.Callback{SubjectKind: GroupSubjectKind, SubjectID: dto.ID(id), Action: trustclient.ActionNone, DispositionID: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{Title: ptr("变了")}); err != nil {
		t.Fatal(err)
	}
	if res, err := r.svc.ReportGroup(ctx, actor(2), id, "illegal", nil); err != nil || !res.Created {
		t.Fatalf("%+v %v", res, err)
	}
	if n, err := r.svc.ForwardGroupReports(ctx, fwd); err != nil || n != 1 || !slices.ContainsFunc(fwd.got[1:], func(f trustclient.ForwardRequest) bool { return strings.Contains(*f.ContextNote, "变了") }) {
		t.Fatalf("moderators see the group as it is now: %d %v", n, err)
	}
}

// The message is committed, its push not yet written out, and someone joins.
func TestAPushIsCutForWhoeverJoinedMeanwhile(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{HistoryVisible: ptr(false), Visibility: ptr(model.VisibilityPublic)}, 2)
	var g *groupTx
	if err := testDB.Transaction(func(tx *gorm.DB) error {
		var err error
		if g, err = openGroup(tx, id, 1, *r.clock); err != nil {
			return err
		}
		if err := g.post(&model.ChatMessage{SenderID: 1, Kind: model.MessageKindMessage, Text: "入群前", OriginSite: "s"}); err != nil {
			return err
		}
		_, err = g.flush()
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.JoinPublicGroup(ctx, actor(3), id); err != nil {
		t.Fatal(err)
	}
	r.pub.takeSteps()
	r.svc.announce(ctx, g, nil)
	ups := r.pushes(t)
	if len(ups) != 1 || !ups[0].Omitted || ups[0].Message != nil {
		t.Fatalf("user 3 is subscribed by now and gets: %+v", ups)
	}
}

func TestTheServiceMessageSaysHowSomeoneCame(t *testing.T) {
	r := newRig(t, 1, 2, 3, 4, 5, 6)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	came := func() (action string, actor int64) {
		t.Helper()
		var m model.ChatMessage
		if err := testDB.Where("conversation_id = ? AND kind = 'service'", id).Order("seq DESC").Take(&m).Error; err != nil {
			t.Fatal(err)
		}
		return decodeJSON[storedAction](m.ServiceAction).Type, m.SenderID
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(uid int64, want string, by int64) {
		t.Helper()
		if got, actor := came(); got != want || actor != by {
			t.Errorf("user %d: %s by %d, want %s by %d", uid, got, actor, want, by)
		}
	}

	_, err := r.svc.JoinPublicGroup(ctx, actor(2), id)
	must(err)
	check(2, "member_joined", 2)

	_, err = r.svc.AddMembers(ctx, actor(1), id, []int64{3})
	must(err)
	must(r.svc.Accept(ctx, actor(3), id))
	check(3, "member_joined", 3)

	link, err := r.svc.CreateInviteLink(ctx, actor(1), id, LinkInput{RequiresApproval: true})
	must(err)
	_, _, err = r.svc.JoinByInvite(ctx, actor(4), link.Code)
	must(err)
	must(r.svc.DecideJoinRequest(ctx, actor(1), id, 4, true))
	check(4, "joined_by_link", 4)

	_, err = r.svc.UpdateGroup(ctx, actor(1), id, GroupInput{JoinRequiresApproval: ptr(true)})
	must(err)
	_, err = r.svc.JoinPublicGroup(ctx, actor(5), id)
	must(err)
	must(r.svc.DecideJoinRequest(ctx, actor(1), id, 5, true))
	check(5, "member_joined", 5)

	r.join(t, id, 6)
	check(6, "members_added", 1)
}

// Writes to one group follow each other. While the disk was slow in a load
// test, those waiting held every database connection, and reading or writing
// anything else in chat waited with them.
func TestABusyGroupDoesNotHoldUpTheRest(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	id := r.group(t, GroupInput{}, 2)
	other := r.direct(t, 1, 3)
	hold := testDB.Begin()
	hold.Exec(`SELECT 1 FROM chat_conversation WHERE id = ? FOR UPDATE`, id)
	done := make(chan error, groupMessagesPerSecond)
	for range groupMessagesPerSecond {
		go func() {
			_, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "排队"})
			done <- err
		}()
	}
	time.Sleep(200 * time.Millisecond)
	quick, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_, err := r.svc.Send(quick, actor(1), other, SendInput{Text: "私聊"})
	hold.Commit()
	if err != nil {
		t.Errorf("a direct message while a group is busy: %v", err)
	}
	for range groupMessagesPerSecond {
		if err := <-done; err != nil {
			t.Errorf("one that waited its turn: %v", err)
		}
	}
}

func TestWaitingForABusyGroupEnds(t *testing.T) {
	r := newRig(t, 1, 2)
	r.svc.groupWait = 100 * time.Millisecond
	id := r.group(t, GroupInput{}, 2)
	hold := testDB.Begin()
	defer hold.Rollback()
	hold.Exec(`SELECT 1 FROM chat_conversation WHERE id = ? FOR UPDATE`, id)
	for range writersPerGroup {
		go func() { _, _ = r.svc.Send(context.Background(), actor(1), id, SendInput{Text: "占着"}) }()
	}
	time.Sleep(100 * time.Millisecond)
	_, err := r.svc.Send(context.Background(), actor(2), id, SendInput{Text: "等不到"})
	var limited *RateLimitError
	if !errors.As(err, &limited) {
		t.Fatalf("want to be told to come back, got %v", err)
	}
}

func TestACrowdJoiningDoesNotTurnMessagesAway(t *testing.T) {
	r := newRig(t, 1, 2)
	ctx := context.Background()
	id := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2)
	const crowd = 30
	for i := range crowd {
		uid := int64(100 + i)
		r.users.m[uid] = Profile{ID: uid, Name: "n", CreatedAt: old}
	}
	hold := testDB.Begin()
	hold.Exec(`SELECT 1 FROM chat_conversation WHERE id = ? FOR UPDATE`, id)
	order := make(chan string, crowd+1)
	for i := range crowd {
		go func() {
			if _, err := r.svc.JoinPublicGroup(ctx, actor(int64(100+i)), id); err != nil {
				t.Errorf("join: %v", err)
			}
			order <- "join"
		}()
	}
	time.Sleep(150 * time.Millisecond)
	go func() {
		if _, err := r.svc.Send(ctx, actor(2), id, SendInput{Text: "插队"}); err != nil {
			t.Errorf("send: %v", err)
		}
		order <- "send"
	}()
	time.Sleep(50 * time.Millisecond)
	hold.Commit()
	place := 0
	for i := range crowd + 1 {
		if <-order == "send" {
			place = i + 1
		}
	}
	if place > 5 {
		t.Fatalf("the message came %d. after a crowd of joiners", place)
	}
}
