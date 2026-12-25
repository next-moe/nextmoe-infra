package source

import (
	"context"
	"errors"
	"io"
	"time"

	"api/internal/platform/chat/service"
	"api/pkg/imageclient"

	"gorm.io/gorm"
)

type Users struct{ db *gorm.DB }

func NewUsers(mainDB *gorm.DB) *Users { return &Users{db: mainDB} }

func (u *Users) Profiles(ctx context.Context, ids []int64) (map[int64]service.Profile, error) {
	out := map[int64]service.Profile{}
	if len(ids) == 0 {
		return out, nil
	}
	type row struct {
		ID           int64      `gorm:"column:id"`
		Name         string     `gorm:"column:name"`
		AvatarHash   string     `gorm:"column:avatar_hash"`
		AnonymizedAt *time.Time `gorm:"column:anonymized_at"`
		DeletedAt    *time.Time `gorm:"column:deleted_at"`
		CreatedAt    time.Time  `gorm:"column:created_at"`
	}
	var rows []row
	if err := u.db.WithContext(ctx).Raw(`
		SELECT id, name, COALESCE(avatar_image_hash, '') AS avatar_hash, anonymized_at, deleted_at, created_at FROM users WHERE id IN ?`, ids).
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = service.Profile{
			ID: r.ID, Name: r.Name, AvatarHash: r.AvatarHash, CreatedAt: r.CreatedAt,
			Deleted: r.AnonymizedAt != nil || r.DeletedAt != nil,
		}
	}
	return out, nil
}

type Relationships struct{ db *gorm.DB }

func NewRelationships(communityDB *gorm.DB) *Relationships { return &Relationships{db: communityDB} }

func (r *Relationships) BlockedEitherWay(ctx context.Context, a, b int64) (bool, error) {
	var blocked bool
	err := r.db.WithContext(ctx).Raw(`
		SELECT EXISTS (SELECT 1 FROM community_user_block
		                WHERE (blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?))`,
		a, b, b, a).Scan(&blocked).Error
	return blocked, err
}

func (r *Relationships) Follows(ctx context.Context, follower, followee int64) (bool, error) {
	var follows bool
	err := r.db.WithContext(ctx).Raw(`
		SELECT EXISTS (SELECT 1 FROM community_user_follow WHERE follower_id = ? AND followee_id = ?)`,
		follower, followee).Scan(&follows).Error
	return follows, err
}

func (r *Relationships) BlockersOf(ctx context.Context, uid int64, among []int64) (map[int64]bool, error) {
	return r.among(ctx, `SELECT blocker_id FROM community_user_block WHERE blocked_id = ? AND blocker_id IN ?`, uid, among)
}

func (r *Relationships) FollowersOf(ctx context.Context, uid int64, among []int64) (map[int64]bool, error) {
	return r.among(ctx, `SELECT follower_id FROM community_user_follow WHERE followee_id = ? AND follower_id IN ?`, uid, among)
}

func (r *Relationships) among(ctx context.Context, query string, uid int64, among []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(among) == 0 {
		return out, nil
	}
	var ids []int64
	if err := r.db.WithContext(ctx).Raw(query, uid, among).Scan(&ids).Error; err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (r *Relationships) TrustLevel(ctx context.Context, uid int64) (int16, error) {
	var levels []int16
	if err := r.db.WithContext(ctx).Raw(`SELECT level FROM community_trust WHERE user_id = ?`, uid).
		Scan(&levels).Error; err != nil {
		return 0, err
	}
	if len(levels) == 0 {
		return 0, nil
	}
	return levels[0], nil
}

type Images struct{ cli *imageclient.Client }

func NewImages(cli *imageclient.Client) *Images {
	if cli == nil {
		return nil
	}
	return &Images{cli: cli}
}

func (i *Images) Upload(ctx context.Context, r io.Reader, filename, uploaderSub string) (*service.UploadedImage, error) {
	res, err := i.cli.UploadWithSub(ctx, r, filename, "message", uploaderSub)
	switch {
	case errors.Is(err, imageclient.ErrQuotaExceeded):
		return nil, service.ErrImageQuota
	case err != nil && imageclient.IsPermanent(err):
		return nil, service.ErrImageRejected
	case err != nil:
		return nil, err
	}
	return &service.UploadedImage{Hash: res.Hash, Width: res.Width, Height: res.Height, Thumbhash: res.Thumbhash}, nil
}

func (i *Images) Ping(ctx context.Context, hashes []string) (int64, int, error) {
	res, err := i.cli.ReferencePing(ctx, hashes)
	if err != nil {
		return 0, 0, err
	}
	return res.Updated, len(res.NotFound), nil
}

func (i *Images) Meta(ctx context.Context, hashes []string) (map[string]service.ImageMeta, error) {
	metas, err := i.cli.MetaBatch(ctx, hashes)
	if err != nil {
		return nil, err
	}
	out := make(map[string]service.ImageMeta, len(metas))
	for h, m := range metas {
		out[h] = service.ImageMeta{Width: m.Width, Height: m.Height, Thumbhash: m.Thumbhash}
	}
	return out, nil
}
