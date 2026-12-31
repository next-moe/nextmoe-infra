package importer

import (
	"fmt"

	"api/internal/platform/catalog/model"

	"gorm.io/gorm"
)

// loadUserLinkedProducts maps a DLsite product number to the works whose
// editors linked its page. The import used to ignore these links and match by
// title alone, so on 2026-12-31, 37 of the 76 numbers people had entered were
// bound to nothing and three to another work. A claim still in review, declined
// or hidden names nothing yet.
func (im *Importer) loadUserLinkedProducts() (map[string][]int64, error) {
	var rows []struct {
		Workno string `gorm:"column:external_id"`
		WorkID int64  `gorm:"column:entity_id"`
	}
	if err := im.catalog.Raw(`
		SELECT r.external_id, r.entity_id
		FROM catalog_external_ref r
		JOIN catalog_work w ON w.id = r.entity_id AND w.deleted_at IS NULL
			AND w.status IN (?, ?) AND (w.claim_state IS NULL OR w.claim_state = ?)
		JOIN catalog_medium m ON m.id = w.medium_id AND m.key = 'galgame'
		WHERE r.entity_type = ? AND r.source_id = ? AND r.matched_by = 'curated' AND r.dead_at IS NULL
		ORDER BY r.external_id, r.entity_id`,
		model.WorkStatusLive, model.WorkStatusStub, model.ClaimStateLive,
		model.EntityTypeWork, dlsiteSource).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load user-linked dlsite products: %w", err)
	}
	out := make(map[string][]int64, len(rows))
	for _, r := range rows {
		out[r.Workno] = append(out[r.Workno], r.WorkID)
	}
	return out, nil
}

// releaseHiddenProducts drops the exact refs that hidden releases still hold on
// these products. Hiding a release keeps its ref so the import does not bring it
// back, but on 2026-10-26 an editor hid RJ01320375 on the first part of a story,
// created the second part and linked the product there, and the ref on the
// hidden release kept the right work from ever getting it.
func releaseHiddenProducts(tx *gorm.DB, members []dlGameProd) error {
	worknos := make([]string, len(members))
	for i, m := range members {
		worknos[i] = m.workno
	}
	return tx.Exec(`DELETE FROM catalog_external_ref r USING catalog_release rel
		WHERE r.entity_type = ? AND r.source_id = ? AND r.link_kind = ? AND r.external_id IN ?
		  AND rel.id = r.entity_id AND rel.deleted_at IS NOT NULL`,
		model.EntityTypeRelease, dlsiteSource, model.LinkKindExact, worknos).Error
}
