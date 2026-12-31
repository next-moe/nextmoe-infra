package service

import (
	"context"
	"slices"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const enlistBatch = 200

type EnlistReport struct {
	Asked, Enlisted, Already, Left, Banned, Unwilling, Gone int
}

// Enlist seats people in a group they did not ask to join, muted. It is the
// site's own doing, not a member's, so the settings that send a member's
// invitation to the requests do not apply; whoever takes no invitations at
// all, was banned, or has left the group before is still left out.
func (s *Service) Enlist(ctx context.Context, conversationID int64, userIDs []int64, apply bool) (*EnlistReport, error) {
	ids := slices.Clone(userIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	rep := &EnlistReport{Asked: len(ids)}
	for part := range slices.Chunk(ids, enlistBatch) {
		var step EnlistReport
		g, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
			step = EnlistReport{}
			if err := g.writable(); err != nil {
				return err
			}
			take, err := g.enlistable(ctx, s, part, &step)
			if err != nil || !apply {
				step.Enlisted = len(take)
				return err
			}
			for _, id := range take {
				if g.conv.MemberCount >= maxGroupMembers {
					return ErrGroupFull
				}
				if err := g.seat(id, model.RoleMember, true); err != nil {
					return err
				}
				g.conv.MemberCount++
				g.changed = true
				g.subscribe = append(g.subscribe, id)
				g.notify(id, model.UpdateGroupJoined, map[string]any{"accepted": true, "by_user_id": dto.ID(g.conv.CreatorID)})
				step.Enlisted++
			}
			if len(take) == 0 {
				return nil
			}
			if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id IN ?", g.conv.ID, take).
				Updates(map[string]any{"muted_until": MutedForever, "notification_level": model.NotifyMentions}).Error; err != nil {
				return err
			}
			if err := g.tx.Where("conversation_id = ? AND user_id IN ?", g.conv.ID, take).Delete(&model.ChatJoinRequest{}).Error; err != nil {
				return err
			}
			data := map[string]any{"member_count": g.conv.MemberCount}
			if groupFeatures(g.conv.MemberCount) != groupFeatures(g.conv.MemberCount-int32(len(take))) {
				data["group"] = g.nextView()
			}
			g.emit(model.UpdateConversation, data)
			return nil
		})
		if err != nil {
			return rep, err
		}
		s.rosters.changed(g)
		rep.Enlisted += step.Enlisted
		rep.Already += step.Already
		rep.Left += step.Left
		rep.Banned += step.Banned
		rep.Unwilling += step.Unwilling
		rep.Gone += step.Gone
	}
	return rep, nil
}

func (g *groupTx) enlistable(ctx context.Context, s *Service, ids []int64, rep *EnlistReport) ([]int64, error) {
	var rows []model.ChatMember
	if err := g.tx.Where("conversation_id = ? AND user_id IN ?", g.conv.ID, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	was := map[int64]model.ChatMember{}
	for _, m := range rows {
		was[m.UserID] = m
	}
	banned, err := g.bannedAmong(ids)
	if err != nil {
		return nil, err
	}
	unwilling, err := unwillingAmong(g.tx, ids)
	if err != nil {
		return nil, err
	}
	profiles := map[int64]Profile{}
	if s.users != nil {
		if profiles, err = s.users.Profiles(ctx, ids); err != nil {
			return nil, err
		}
	}
	var take []int64
	for _, id := range ids {
		m, known := was[id]
		p, exists := profiles[id]
		switch {
		case s.users != nil && (!exists || p.Deleted):
			rep.Gone++
		case known && m.LeftAt == nil && m.AcceptedAt != nil:
			rep.Already++
		case known && m.LeftAt != nil:
			rep.Left++
		case slices.Contains(banned, id):
			rep.Banned++
		case slices.Contains(unwilling, id):
			rep.Unwilling++
		default:
			take = append(take, id)
		}
	}
	return take, nil
}

func unwillingAmong(tx *gorm.DB, ids []int64) ([]int64, error) {
	var out []int64
	err := tx.Model(&model.ChatUser{}).Where("user_id IN ? AND allow_group_invites = ?", ids, model.AllowNone).Pluck("user_id", &out).Error
	return out, err
}
