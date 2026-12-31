package service

import (
	"context"
	stderrors "errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"api/internal/platform/catalog/model"
	"api/pkg/artifactclient"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SaveUpload struct {
	ActorUID       int64
	WorkID         int64
	ClientID       string
	ParentID       *int64
	SizeBytes      int64
	Blake3         string
	Fingerprint    string
	FileCount      int
	DeviceName     string
	PackResourceID string
	PackBuildID    *string
	PackPatchID    *string
	PlayedSeconds  int64
}

type StartedSave struct {
	ID        int64
	WorkID    int64
	UploadURL string
	ExpiresAt time.Time
}

func (s *UserSaveService) Start(ctx context.Context, in SaveUpload) (*StartedSave, error) {
	if in.ActorUID <= 0 || in.ClientID == "" {
		return nil, ErrSaveActorRequired
	}
	if in.SizeBytes > model.SaveBytesMax {
		return nil, ErrSaveTooLarge
	}
	if s.store == nil {
		return nil, ErrSaveStoreUnavailable
	}
	workID, err := s.currentWork(ctx, in.WorkID)
	if err != nil {
		return nil, err
	}
	in.WorkID = workID
	if err := admitSaveTx(s.db.WithContext(ctx), in); err != nil {
		return nil, err
	}

	up, err := s.store.StartUpload(ctx, artifactclient.UploadRequest{
		Name: "save-" + strconv.FormatInt(in.WorkID, 10) + ".zip", MimeType: "application/zip",
		FileSize: in.SizeBytes, Checksum: in.Blake3, UploaderSub: strconv.FormatInt(in.ActorUID, 10),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: start upload: %w", ErrSaveStoreUnavailable, err)
	}
	row := model.CatalogUserSave{
		ActorUID: in.ActorUID, WorkID: in.WorkID, ParentID: in.ParentID, Status: model.SaveStatusUploading,
		ArtifactUUID: up.UUID, ClientID: in.ClientID, SizeBytes: in.SizeBytes, Blake3: in.Blake3,
		Fingerprint: in.Fingerprint, FileCount: in.FileCount, DeviceName: in.DeviceName,
		PackResourceID: in.PackResourceID, PackBuildID: in.PackBuildID, PackPatchID: in.PackPatchID,
		PlayedSeconds: in.PlayedSeconds, UploadExpiresAt: up.ExpiresAt,
	}
	// Checked again under the lock: two devices may pass the first check at once.
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSavesTx(tx, in.ActorUID); err != nil {
			return err
		}
		if err := admitSaveTx(tx, in); err != nil {
			return err
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		discard := s.db.WithContext(context.WithoutCancel(ctx)).
			Create(&model.CatalogUserSaveGarbage{ArtifactUUID: up.UUID, QueuedAt: time.Now()}).Error
		return nil, stderrors.Join(err, discard)
	}
	return &StartedSave{ID: row.ID, WorkID: row.WorkID, UploadURL: up.URL, ExpiresAt: up.ExpiresAt}, nil
}

func admitSaveTx(tx *gorm.DB, in SaveUpload) error {
	if err := assertReportableWork(tx, in.WorkID); err != nil {
		if stderrors.Is(err, ErrPlaytimeWorkUnavailable) {
			return ErrSaveWorkUnavailable
		}
		return err
	}
	var used int64
	if err := tx.Model(&model.CatalogUserSave{}).
		Where("actor_uid = ? AND (status = ? OR upload_expires_at > now())", in.ActorUID, model.SaveStatusReady).
		Select("COALESCE(sum(size_bytes), 0)").Scan(&used).Error; err != nil {
		return err
	}
	if used+in.SizeBytes > model.SaveBytesPerUserMax {
		return ErrSaveStorageFull
	}
	var kept []int64
	if err := readySaves(tx, in.ActorUID).Where("work_id = ? AND (is_head OR unsettled)", in.WorkID).
		Pluck("id", &kept).Error; err != nil {
		return err
	}
	// Playing on from a kept version replaces it, so only a new branch adds one.
	if len(kept) >= model.SaveVersionsPerWork && (in.ParentID == nil || !slices.Contains(kept, *in.ParentID)) {
		return ErrSaveTooManyUnsettled
	}
	return nil
}

// Complete makes an uploaded version count. It becomes the head when it was
// played on from the head, or when the work has no completed version; any other
// version stays beside the head as unsettled. Repeating it answers the version
// as it stands now.
func (s *UserSaveService) Complete(ctx context.Context, uid, workID, id int64) (*model.CatalogUserSave, error) {
	row, err := s.version(ctx, uid, workID, id)
	if err != nil || row.Status == model.SaveStatusReady {
		return row, err
	}
	if s.store == nil {
		return nil, ErrSaveStoreUnavailable
	}
	switch err := s.store.CompleteUpload(ctx, row.ArtifactUUID); {
	case err == nil:
	case stderrors.Is(err, artifactclient.ErrIncomplete):
		return nil, ErrSaveUploadIncomplete
	case stderrors.Is(err, artifactclient.ErrSizeMismatch):
		return nil, stderrors.Join(ErrSaveUploadMismatch, s.dropUpload(ctx, row.ID))
	case stderrors.Is(err, artifactclient.ErrNotFound):
		return nil, stderrors.Join(ErrSaveNotFound, s.dropUpload(ctx, row.ID))
	default:
		return nil, fmt.Errorf("%w: complete %s: %w", ErrSaveStoreUnavailable, row.ArtifactUUID, err)
	}

	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSavesTx(tx, uid); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND actor_uid = ?", id, uid).Take(row).Error; err != nil {
			if stderrors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSaveNotFound
			}
			return err
		}
		if row.Status == model.SaveStatusReady {
			return nil
		}
		line, err := lockedLineTx(tx, uid, row.WorkID)
		if err != nil {
			return err
		}
		now := time.Now()
		row.Status, row.CompletedAt = model.SaveStatusReady, &now
		row.IsHead = len(line) == 0
		for _, v := range line {
			if row.ParentID == nil || v.ID != *row.ParentID || !(v.IsHead || v.Unsettled) {
				continue
			}
			row.IsHead = v.IsHead
			if err := tx.Model(&model.CatalogUserSave{}).Where("id = ?", v.ID).
				Updates(map[string]any{"is_head": false, "unsettled": false}).Error; err != nil {
				return err
			}
		}
		row.Unsettled = !row.IsHead
		if err := tx.Save(row).Error; err != nil {
			return err
		}
		return pruneSavesTx(tx, uid, row.WorkID)
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}

func (s *UserSaveService) dropUpload(ctx context.Context, id int64) error {
	return s.db.WithContext(context.WithoutCancel(ctx)).
		Where("id = ? AND status = ?", id, model.SaveStatusUploading).Delete(&model.CatalogUserSave{}).Error
}

func lockedLineTx(tx *gorm.DB, uid, workID int64) ([]model.CatalogUserSave, error) {
	var rows []model.CatalogUserSave
	err := readySaves(tx, uid).Where("work_id = ?", workID).
		Clauses(clause.Locking{Strength: "UPDATE"}).Order("id DESC").Find(&rows).Error
	return rows, err
}

func pruneSavesTx(tx *gorm.DB, uid, workID int64) error {
	return tx.Exec(`DELETE FROM catalog_user_save WHERE NOT is_head AND NOT unsettled AND id IN (
			SELECT id FROM catalog_user_save WHERE actor_uid = ? AND work_id = ? AND status = ?
			ORDER BY id DESC OFFSET ?)`,
		uid, workID, model.SaveStatusReady, model.SaveVersionsPerWork).Error
}

// ChooseHead settles the work: the chosen version is the head and nothing stays
// unsettled. check sees the line as it stands under the lock.
func (s *UserSaveService) ChooseHead(ctx context.Context, uid, workID, id int64, check func(SaveLine) error) (*SaveLine, error) {
	if uid <= 0 {
		return nil, ErrSaveActorRequired
	}
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return nil, err
	}
	var out SaveLine
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSavesTx(tx, uid); err != nil {
			return err
		}
		rows, err := lockedLineTx(tx, uid, workID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(rows, func(r model.CatalogUserSave) bool { return r.ID == id }) {
			return ErrSaveNotFound
		}
		if err := check(lineOf(rows)); err != nil {
			return err
		}
		if err := readySaves(tx, uid).Where("work_id = ? AND id <> ? AND (is_head OR unsettled)", workID, id).
			Updates(map[string]any{"is_head": false, "unsettled": false}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.CatalogUserSave{}).Where("id = ?", id).
			Updates(map[string]any{"is_head": true, "unsettled": false}).Error; err != nil {
			return err
		}
		if err := pruneSavesTx(tx, uid, workID); err != nil {
			return err
		}
		if rows, err = lockedLineTx(tx, uid, workID); err != nil {
			return err
		}
		out = lineOf(rows)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteVersion also cancels an unfinished upload. It succeeds when the version
// is already gone.
func (s *UserSaveService) DeleteVersion(ctx context.Context, uid, workID, id int64) error {
	if uid <= 0 {
		return ErrSaveActorRequired
	}
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSavesTx(tx, uid); err != nil {
			return err
		}
		rows, err := lockedLineTx(tx, uid, workID)
		if err != nil {
			return err
		}
		if len(rows) > 1 && slices.ContainsFunc(rows, func(r model.CatalogUserSave) bool { return r.ID == id && r.IsHead }) {
			return ErrSaveIsHead
		}
		return tx.Where("id = ? AND actor_uid = ? AND work_id = ?", id, uid, workID).Delete(&model.CatalogUserSave{}).Error
	})
}

func (s *UserSaveService) DeleteLine(ctx context.Context, uid, workID int64) error {
	if uid <= 0 {
		return ErrSaveActorRequired
	}
	workID, err := s.currentWork(ctx, workID)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockSavesTx(tx, uid); err != nil {
			return err
		}
		return tx.Where("actor_uid = ? AND work_id = ?", uid, workID).Delete(&model.CatalogUserSave{}).Error
	})
}
