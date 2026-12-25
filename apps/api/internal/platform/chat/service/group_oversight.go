package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/model"
	"api/pkg/trustclient"

	"gorm.io/gorm"
)

const (
	GroupSubjectKind      = "chat_group"
	adminActionRetention  = 90 * 24 * time.Hour
	groupReportRetryLimit = 50
)

type groupSnapshot struct {
	Title       *string `json:"title"`
	About       *string `json:"about"`
	PhotoHash   *string `json:"photo_image_hash"`
	Visibility  string  `json:"visibility"`
	MemberCount int32   `json:"member_count"`
	OwnerID     int64   `json:"owner_id"`
}

func (s *Service) ReportGroup(ctx context.Context, a Actor, conversationID int64, reason string, note *string) (*ReportResult, error) {
	if !reportReasons[reason] {
		return nil, &InvalidError{Field: "reason", Reason: "must be spam, harassment, sexual, violence, illegal or other"}
	}
	if note != nil {
		n := strings.TrimSpace(*note)
		if content.UTF16Len(n) > 500 {
			return nil, &InvalidError{Field: "note", Reason: "at most 500 characters"}
		}
		note = &n
	}
	db := s.db.WithContext(ctx)
	var convs []model.ChatConversation
	if err := db.Where("id = ? AND kind = ? AND deleted_at IS NULL", conversationID, model.KindGroup).Limit(1).Find(&convs).Error; err != nil {
		return nil, err
	}
	var groups []model.ChatGroup
	if err := db.Where("conversation_id = ?", conversationID).Limit(1).Find(&groups).Error; err != nil {
		return nil, err
	}
	if len(convs) == 0 || len(groups) == 0 {
		return nil, ErrNotFound
	}
	if groups[0].Visibility != model.VisibilityPublic {
		if _, err := s.activeMember(db, conversationID, a.UserID); err != nil {
			return nil, err
		}
	}
	var owners []int64
	if err := db.Model(&model.ChatMember{}).Where("conversation_id = ? AND role = ? AND left_at IS NULL", conversationID, model.RoleOwner).Pluck("user_id", &owners).Error; err != nil {
		return nil, err
	}
	snap := groupSnapshot{Title: convs[0].Title, About: convs[0].About, PhotoHash: convs[0].PhotoImageHash, Visibility: groups[0].Visibility, MemberCount: convs[0].MemberCount}
	if len(owners) > 0 {
		snap.OwnerID = owners[0]
	}
	row := model.ChatGroupReport{ConversationID: conversationID, ReporterID: a.UserID, Reason: reason, Note: note, Snapshot: jsonOf(snap),
		OriginSite: a.Site, Status: model.ReportPending, CreatedAt: s.now()}
	res := db.Clauses(onConflictNothing).Create(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		var existing model.ChatGroupReport
		if err := db.Where("reporter_id = ? AND conversation_id = ?", a.UserID, conversationID).Take(&existing).Error; err != nil {
			return nil, err
		}
		// The group may have become something else since moderators decided.
		reopened := db.Model(&model.ChatGroupReport{}).Where("id = ? AND resolution IS NOT NULL", existing.ID).Updates(map[string]any{
			"reason": row.Reason, "note": row.Note, "snapshot": row.Snapshot, "origin_site": row.OriginSite, "status": model.ReportPending,
			"trust_review_item_id": nil, "forward_attempts": 0, "forward_error": nil, "created_at": row.CreatedAt, "forwarded_at": nil,
			"resolution": nil, "trust_disposition_id": nil, "resolved_at": nil,
		})
		return &ReportResult{ReportID: existing.ID, Created: reopened.RowsAffected > 0}, reopened.Error
	}
	return &ReportResult{ReportID: row.ID, Created: true}, nil
}

func (s *Service) ForwardGroupReports(ctx context.Context, fwd Forwarder) (int, error) {
	if fwd == nil {
		return 0, nil
	}
	db := s.db.WithContext(ctx)
	var pending []model.ChatGroupReport
	if err := db.Where("status = ? AND resolution IS NULL", model.ReportPending).Order("id").Limit(groupReportRetryLimit).Find(&pending).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, r := range pending {
		note := groupReportNote(r)
		ref := fmt.Sprintf("chat_group_report:%d", r.ID)
		itemID, _, err := fwd.Forward(ctx, trustclient.ForwardRequest{
			Site: r.OriginSite, SubjectKind: GroupSubjectKind, SubjectID: itoa(r.ConversationID), ContextNote: &note, ForwarderRef: &ref,
		})
		set := forwardOutcome(err, r.ForwardAttempts, itemID, s.now())
		if err == nil {
			sent++
		}
		if err := db.Model(&model.ChatGroupReport{}).Where("id = ?", r.ID).Updates(set).Error; err != nil {
			return sent, err
		}
	}
	return sent, nil
}

func forwardOutcome(err error, attempts int32, itemID int64, now time.Time) map[string]any {
	if err == nil {
		return map[string]any{"status": model.ReportForwarded, "trust_review_item_id": itemID, "forwarded_at": now, "forward_error": nil}
	}
	status := model.ReportPending
	if isPermanent(err) || attempts+1 >= maxForwardAttempts {
		status = model.ReportFailed
	}
	return map[string]any{"status": status, "forward_attempts": gorm.Expr("forward_attempts + 1"), "forward_error": err.Error()}
}

func groupReportNote(r model.ChatGroupReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "chat group report %d, reason %s, reporter %d\n", r.ID, r.Reason, r.ReporterID)
	if r.Note != nil && *r.Note != "" {
		fmt.Fprintf(&b, "note: %s\n", *r.Note)
	}
	if g := decodeJSON[groupSnapshot](r.Snapshot); g != nil {
		text := func(p *string) string {
			if p == nil {
				return "-"
			}
			return *p
		}
		fmt.Fprintf(&b, "group %d (%s, %d members, owner %d)\ntitle: %s\nabout: %s\nphoto: %s\n",
			r.ConversationID, g.Visibility, g.MemberCount, g.OwnerID, text(g.Title), text(g.About), text(g.PhotoHash))
	}
	return b.String()
}

func (s *Service) disposeOfGroup(ctx context.Context, subjectID, resolution string, dispositionID int64) (DispositionResult, error) {
	id, err := strconv.ParseInt(subjectID, 10, 64)
	if err != nil {
		return DispositionUnsupported, nil
	}
	if resolution == model.ResolutionRemoved {
		if err := s.SuspendGroup(ctx, id, true); err != nil && !errors.Is(err, ErrNotFound) {
			return 0, err
		}
	}
	open := "resolution IS NULL"
	if resolution == model.ResolutionRemoved {
		open = "resolution IS DISTINCT FROM 'removed'"
	}
	return DispositionApplied, s.db.WithContext(ctx).Model(&model.ChatGroupReport{}).Where("conversation_id = ? AND "+open, id).
		Updates(map[string]any{"resolution": resolution, "trust_disposition_id": dispositionID, "resolved_at": s.now()}).Error
}

func (s *Service) removeGroupMessage(ctx context.Context, conversationID, messageID int64) error {
	_, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
		var targets []model.ChatMessage
		if err := g.tx.Where("id = ? AND deleted_at IS NULL", messageID).Find(&targets).Error; err != nil {
			return err
		}
		_, err := g.erase(targets)
		return err
	})
	return err
}

// purgeFromGroup erases a deleted account from one group. The group outlives
// its owner: the longest-serving administrator, else member, takes it over.
func (s *Service) purgeFromGroup(ctx context.Context, conversationID, uid int64) error {
	empty := false
	g, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
		empty = false
		var erased []int64
		if err := g.tx.Raw(`
			UPDATE chat_message SET deleted_at = ?, text = '', entities = NULL, media = NULL,
			       reply_quote = NULL, context = NULL, pinned_at = NULL
			 WHERE conversation_id = ? AND sender_id = ? AND deleted_at IS NULL
			RETURNING seq`, g.now, g.conv.ID, uid).Scan(&erased).Error; err != nil {
			return err
		}
		slices.Sort(erased)
		if err := g.tx.Exec(`DELETE FROM chat_reaction r USING chat_message x
			WHERE r.message_id = x.id AND x.conversation_id = ? AND (r.user_id = ? OR x.deleted_at IS NOT NULL)`, g.conv.ID, uid).Error; err != nil {
			return err
		}
		stripped, err := stripQuotesTx(g.tx, g.conv.ID, erased)
		if err != nil {
			return err
		}
		if err := g.afterErase(erased, stripped); err != nil {
			return err
		}
		m, err := g.anyMember(uid)
		if err != nil {
			return err
		}
		if err := g.vacate(uid); err != nil {
			return err
		}
		if m == nil || m.AcceptedAt == nil {
			return nil
		}
		g.conv.MemberCount--
		g.changed = true
		g.unsubscribe = append(g.unsubscribe, uid)
		if g.conv.MemberCount == 0 {
			empty = true
			return g.tx.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Update("deleted_at", g.now).Error
		}
		if g.conv.MemberCount > noticeGroupSize {
			s.noticeCount(ctx, g)
		} else {
			g.emitMember(uid, "deleted", m.Role)
		}
		if m.Role != model.RoleOwner {
			return nil
		}
		var heirs []int64
		if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND left_at IS NULL AND accepted_at IS NOT NULL", g.conv.ID).
			Order(roleRank+", joined_at, user_id").Limit(1).Pluck("user_id", &heirs).Error; err != nil {
			return err
		}
		return g.setOwner(heirs[0], nil)
	})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	s.rosters.changed(g)
	if empty {
		return s.finishDissolving(ctx, conversationID)
	}
	return nil
}

func purgeGroupTraces(tx *gorm.DB, uid int64) error {
	for _, row := range []any{&model.ChatUnreadMention{}, &model.ChatJoinRequest{}, &model.ChatBan{}} {
		if err := tx.Where("user_id = ?", uid).Delete(row).Error; err != nil {
			return err
		}
	}
	return tx.Model(&model.ChatGroupReport{}).Where("reporter_id = ?", uid).Update("note", nil).Error
}

func (s *Service) PruneGroupRecords(ctx context.Context) (int64, error) {
	var total int64
	for _, job := range []struct {
		table string
		keep  time.Duration
	}{{"chat_conversation_update", updateRetention}, {"chat_admin_action", adminActionRetention}} {
		n, err := s.pruneOlder(ctx, job.table, s.now().Add(-job.keep))
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
