package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	stderrors "errors"
	"fmt"
	"time"

	"api/internal/platform/catalog/model"
	"api/pkg/artifactclient"

	"gorm.io/gorm"
)

var (
	ErrSaveActorRequired    = stderrors.New("catalog: cloud saves require a user and an app")
	ErrSaveWorkUnavailable  = stderrors.New("catalog: work not available for cloud saves")
	ErrSaveNotFound         = stderrors.New("catalog: no such save")
	ErrSaveTooLarge         = stderrors.New("catalog: the save is over the size limit of one version")
	ErrSaveStorageFull      = stderrors.New("catalog: the user's save storage is full")
	ErrSaveTooManyUnsettled = stderrors.New("catalog: too many unsettled versions on this work")
	ErrSaveIsHead           = stderrors.New("catalog: the head cannot be deleted while other versions exist")
	ErrSaveUploadIncomplete = stderrors.New("catalog: the save's bytes have not arrived")
	ErrSaveUploadMismatch   = stderrors.New("catalog: the uploaded bytes differ from the declared size")
	ErrSaveStoreUnavailable = stderrors.New("catalog: save storage is unavailable")
)

const (
	SaveDownloadTTL = 5 * time.Minute
	saveLockClass   = 0x7361_7665
)

type SaveStore interface {
	StartUpload(ctx context.Context, req artifactclient.UploadRequest) (*artifactclient.Upload, error)
	CompleteUpload(ctx context.Context, uuid string) error
	DownloadURL(ctx context.Context, uuid string, ttl time.Duration) (*artifactclient.Download, error)
	Delete(ctx context.Context, uuid string) error
}

// UserSaveService keeps the versions; store keeps the bytes. Without a store
// the versions stay readable and deletable, and nothing can move bytes.
type UserSaveService struct {
	db      *gorm.DB
	resolve *ResolveService
	store   SaveStore
}

func NewUserSaveService(db *gorm.DB, resolve *ResolveService, store SaveStore) *UserSaveService {
	return &UserSaveService{db: db, resolve: resolve, store: store}
}

// SaveLine is one player's saves of one work. Head is nil while versions exist
// only when nothing decides between them, and then every tip is unsettled.
type SaveLine struct {
	WorkID       int64
	Head         *model.CatalogUserSave
	Unsettled    []model.CatalogUserSave
	VersionCount int
	SizeBytes    int64
	UpdatedAt    time.Time
}

// Validator changes whenever any member of the line changes, so a choice made
// on an older view of it can be refused.
func (l SaveLine) Validator() string {
	h := sha256.New()
	fmt.Fprintf(h, "%d|%d|%d|", l.WorkID, l.VersionCount, l.SizeBytes)
	if l.Head != nil {
		fmt.Fprintf(h, "h%d|", l.Head.ID)
	}
	for _, v := range l.Unsettled {
		fmt.Fprintf(h, "u%d|", v.ID)
	}
	return `"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`
}

func lineOf(rows []model.CatalogUserSave) SaveLine {
	var l SaveLine
	for i, r := range rows {
		l.WorkID = r.WorkID
		l.VersionCount++
		l.SizeBytes += r.SizeBytes
		if r.CompletedAt != nil && r.CompletedAt.After(l.UpdatedAt) {
			l.UpdatedAt = *r.CompletedAt
		}
		switch {
		case r.IsHead:
			l.Head = &rows[i]
		case r.Unsettled:
			l.Unsettled = append(l.Unsettled, r)
		}
	}
	return l
}

func lockSavesTx(tx *gorm.DB, uid int64) error {
	return tx.Exec(`SELECT pg_advisory_xact_lock(?, hashint8(?))`, saveLockClass, uid).Error
}

func readySaves(db *gorm.DB, uid int64) *gorm.DB {
	return db.Model(&model.CatalogUserSave{}).Where("actor_uid = ? AND status = ?", uid, model.SaveStatusReady)
}

// currentWork follows a merge, so an app that still holds the id of a merged
// work reaches the same saves.
func (s *UserSaveService) currentWork(ctx context.Context, workID int64) (int64, error) {
	id, _, err := s.resolve.Resolve(ctx, model.EntityTypeWork, workID)
	return id, err
}

// Lines pages by work id; workIDs, when given, asks for exactly those works.
func (s *UserSaveService) Lines(ctx context.Context, uid int64, workIDs []int64, afterWorkID int64, limit int) ([]SaveLine, error) {
	if uid <= 0 {
		return nil, ErrSaveActorRequired
	}
	db := s.db.WithContext(ctx)
	if workIDs == nil {
		if err := readySaves(db, uid).Where("work_id > ?", afterWorkID).
			Distinct("work_id").Order("work_id").Limit(limit).Pluck("work_id", &workIDs).Error; err != nil {
			return nil, err
		}
	}
	if len(workIDs) == 0 {
		return nil, nil
	}
	var rows []model.CatalogUserSave
	if err := readySaves(db, uid).Where("work_id IN ?", workIDs).Order("work_id, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	var out []SaveLine
	for start := 0; start < len(rows); {
		end := start
		for end < len(rows) && rows[end].WorkID == rows[start].WorkID {
			end++
		}
		out = append(out, lineOf(rows[start:end]))
		start = end
	}
	return out, nil
}

func (s *UserSaveService) CountLines(ctx context.Context, uid int64) (int64, error) {
	var n int64
	err := readySaves(s.db.WithContext(ctx), uid).Distinct("work_id").Count(&n).Error
	return n, err
}

func (s *UserSaveService) Line(ctx context.Context, uid, workID int64) (*SaveLine, error) {
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return nil, err
	}
	lines, err := s.Lines(ctx, uid, []int64{workID}, 0, 1)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, ErrSaveNotFound
	}
	return &lines[0], nil
}

// Versions lists completed versions newest first; beforeID is the last id of
// the previous page.
func (s *UserSaveService) Versions(ctx context.Context, uid, workID, beforeID int64, limit int) ([]model.CatalogUserSave, int64, error) {
	if uid <= 0 {
		return nil, 0, ErrSaveActorRequired
	}
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := readySaves(s.db.WithContext(ctx), uid).Where("work_id = ?", workID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	q := readySaves(s.db.WithContext(ctx), uid).Where("work_id = ?", workID)
	if beforeID > 0 {
		q = q.Where("id < ?", beforeID)
	}
	var rows []model.CatalogUserSave
	err = q.Order("id DESC").Limit(limit).Find(&rows).Error
	return rows, total, err
}

func (s *UserSaveService) version(ctx context.Context, uid, workID, id int64) (*model.CatalogUserSave, error) {
	if uid <= 0 {
		return nil, ErrSaveActorRequired
	}
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return nil, err
	}
	var row model.CatalogUserSave
	err = s.db.WithContext(ctx).Where("id = ? AND actor_uid = ? AND work_id = ?", id, uid, workID).Take(&row).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrSaveNotFound
	}
	return &row, err
}

func (s *UserSaveService) Download(ctx context.Context, uid, workID, id int64) (*model.CatalogUserSave, *artifactclient.Download, error) {
	row, err := s.version(ctx, uid, workID, id)
	if err != nil {
		return nil, nil, err
	}
	if row.Status != model.SaveStatusReady {
		return nil, nil, ErrSaveNotFound
	}
	if s.store == nil {
		return nil, nil, ErrSaveStoreUnavailable
	}
	dl, err := s.store.DownloadURL(ctx, row.ArtifactUUID, SaveDownloadTTL)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: download %s: %w", ErrSaveStoreUnavailable, row.ArtifactUUID, err)
	}
	return row, dl, nil
}
