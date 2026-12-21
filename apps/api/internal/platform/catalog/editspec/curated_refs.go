package editspec

import (
	"context"
	"time"

	catmodel "api/internal/platform/catalog/model"
	"api/internal/platform/editing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type curatedRefKey struct {
	sourceID   int16
	externalID string
}

// writeCuratedRefs leaves every curated row the new value still names as it
// is. Deleting and re-inserting the whole lane turned a reviewer-confirmed
// identity link back into a probable one on the next edit of any link.
func writeCuratedRefs(ctx context.Context, tx *gorm.DB, entityType int16, entityID int64, want []catmodel.CatalogExternalRef) error {
	var have []catmodel.CatalogExternalRef
	if err := tx.WithContext(ctx).
		Where("entity_type = ? AND entity_id = ? AND matched_by = ?", entityType, entityID, curatedMatchedBy).
		Find(&have).Error; err != nil {
		return err
	}
	wanted := make(map[curatedRefKey]bool, len(want))
	for _, r := range want {
		wanted[curatedRefKey{r.SourceID, r.ExternalID}] = true
	}
	held := make(map[curatedRefKey]bool, len(have))
	for _, r := range have {
		key := curatedRefKey{r.SourceID, r.ExternalID}
		if wanted[key] {
			held[key] = true
			continue
		}
		if err := tx.WithContext(ctx).
			Where("entity_type = ? AND entity_id = ? AND source_id = ? AND external_id = ?",
				entityType, entityID, r.SourceID, r.ExternalID).
			Delete(&catmodel.CatalogExternalRef{}).Error; err != nil {
			return err
		}
	}
	reviewer, reviewed := editing.DecidingReviewer(ctx)
	add := make([]catmodel.CatalogExternalRef, 0, len(want))
	for _, r := range want {
		if held[curatedRefKey{r.SourceID, r.ExternalID}] {
			continue
		}
		if reviewed && r.LinkKind == catmodel.LinkKindProbable {
			ok, err := confirmable(ctx, tx, r)
			if err != nil {
				return err
			}
			if ok {
				now := time.Now()
				r.LinkKind = catmodel.LinkKindExact
				r.VerifiedBy = &reviewer
				r.VerifiedAt = &now
			}
		}
		add = append(add, r)
	}
	if len(add) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&add).Error
}

func confirmable(ctx context.Context, tx *gorm.DB, r catmodel.CatalogExternalRef) (bool, error) {
	var taken bool
	err := tx.WithContext(ctx).Raw(`SELECT EXISTS (
		SELECT 1 FROM catalog_external_ref
		WHERE link_kind = ? AND entity_type = ? AND source_id = ? AND external_id = ?)`,
		catmodel.LinkKindExact, r.EntityType, r.SourceID, r.ExternalID).Scan(&taken).Error
	return !taken, err
}

func claimsNewIdentity(ctx context.Context, db *gorm.DB, entityType int16, entityID int64, links []classifiedLink) (bool, error) {
	var claims []classifiedLink
	for _, cl := range links {
		if cl.LinkKind == catmodel.LinkKindProbable {
			claims = append(claims, cl)
		}
	}
	if len(claims) == 0 {
		return false, nil
	}
	var held []struct {
		SourceKey  string `gorm:"column:key"`
		ExternalID string `gorm:"column:external_id"`
	}
	if err := db.WithContext(ctx).Raw(`
		SELECT s.key, r.external_id
		FROM catalog_external_ref r JOIN catalog_source s ON s.id = r.source_id
		WHERE r.entity_type = ? AND r.entity_id = ? AND r.matched_by = ?`,
		entityType, entityID, curatedMatchedBy).Scan(&held).Error; err != nil {
		return false, err
	}
	have := make(map[string]bool, len(held))
	for _, h := range held {
		have[h.SourceKey+":"+h.ExternalID] = true
	}
	for _, cl := range claims {
		if !have[cl.SourceKey+":"+cl.ExternalID] {
			return true, nil
		}
	}
	return false, nil
}
