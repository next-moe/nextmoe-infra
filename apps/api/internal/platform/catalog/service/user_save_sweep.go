package service

import (
	"context"
	"log/slog"
	"time"

	"api/internal/platform/catalog/model"
)

const (
	saveUploadGrace      = 24 * time.Hour
	saveGarbageBatch     = 200
	saveGarbageMaxErrors = 5
)

func (s *UserSaveService) StartSweeper(ctx context.Context, every time.Duration) {
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			if n, err := s.Sweep(ctx); err != nil {
				slog.Error("cloud save sweep failed", "deleted", n, "err", err)
			} else if n > 0 {
				slog.Info("cloud save sweep", "deleted", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Sweep drops uploads nobody finished and deletes the artifacts of every
// version that is gone. An artifact it cannot delete stays queued.
func (s *UserSaveService) Sweep(ctx context.Context) (int, error) {
	db := s.db.WithContext(ctx)
	if err := db.Where("status = ? AND upload_expires_at < ?", model.SaveStatusUploading, time.Now().Add(-saveUploadGrace)).
		Delete(&model.CatalogUserSave{}).Error; err != nil {
		return 0, err
	}
	if s.store == nil {
		return 0, nil
	}
	done, failed, after := 0, 0, "00000000-0000-0000-0000-000000000000"
	for {
		var batch []string
		if err := db.Model(&model.CatalogUserSaveGarbage{}).Where("artifact_uuid > ?", after).
			Order("artifact_uuid").Limit(saveGarbageBatch).Pluck("artifact_uuid", &batch).Error; err != nil {
			return done, err
		}
		if len(batch) == 0 {
			return done, nil
		}
		for _, uuid := range batch {
			after = uuid
			if err := s.store.Delete(ctx, uuid); err != nil {
				failed++
				slog.Warn("cloud save sweep: delete artifact", "uuid", uuid, "err", err)
				if failed >= saveGarbageMaxErrors {
					return done, err
				}
				continue
			}
			if err := db.Where("artifact_uuid = ?", uuid).Delete(&model.CatalogUserSaveGarbage{}).Error; err != nil {
				return done, err
			}
			done++
		}
	}
}
