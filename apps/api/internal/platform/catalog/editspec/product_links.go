package editspec

import (
	"context"
	"fmt"

	catmodel "api/internal/platform/catalog/model"
	"api/internal/platform/editing"

	"gorm.io/gorm"
)

// ProductHeldError refuses a DLsite product link another work already has. The
// weekly import binds a linked product to the one work that names it, so a
// second work naming it would leave both without the product.
type ProductHeldError struct {
	ExternalID string
	WorkID     int64
	WorkName   string
}

func (e *ProductHeldError) Error() string {
	return fmt.Sprintf("DLsite %s already belongs to work %d (%s)", e.ExternalID, e.WorkID, e.WorkName)
}

func (e *ProductHeldError) Unwrap() error {
	return &editing.ValidationError{Key: FieldWorkLinks, Reason: e.Error()}
}

// RefuseHeldProducts checks the DLsite products that value would add to workID;
// 0 is a work not created yet. Links the work already has are not questioned:
// three pairs of works shared a product before this check existed, and their
// other links must stay editable.
func RefuseHeldProducts(ctx context.Context, db *gorm.DB, workID int64, value any) error {
	urls, err := parseLinks(value)
	if err != nil {
		return nil
	}
	var products []string
	for _, u := range urls {
		if cl, ok := classifyWorkLink(u); ok && cl.SourceKey == "dlsite" {
			products = append(products, cl.ExternalID)
		}
	}
	if len(products) == 0 {
		return nil
	}
	var holder ProductHeldError
	if err := db.WithContext(ctx).Raw(`
		WITH held AS (
			SELECT r.external_id, rel.work_id
			FROM catalog_external_ref r
			JOIN catalog_release rel ON rel.id = r.entity_id AND rel.deleted_at IS NULL
			WHERE r.entity_type = @release AND r.source_id = @dlsite AND r.link_kind = @exact
			  AND r.external_id IN @products
			UNION ALL
			SELECT r.external_id, r.entity_id
			FROM catalog_external_ref r
			JOIN catalog_work w ON w.id = r.entity_id
			WHERE r.entity_type = @work AND r.source_id = @dlsite AND r.external_id IN @products
			  AND (r.link_kind = @exact OR r.matched_by = @curated)
			  AND (w.claim_state IS NULL OR w.claim_state IN @claims)
		)
		SELECT h.external_id, w.id AS work_id, w.display_name AS work_name
		FROM held h
		JOIN catalog_work w ON w.id = h.work_id AND w.deleted_at IS NULL AND w.status IN @statuses
		WHERE w.id <> @self
		  AND NOT EXISTS (SELECT 1 FROM catalog_external_ref own
			WHERE own.entity_type = @work AND own.entity_id = @self AND own.source_id = @dlsite
			  AND own.external_id = h.external_id AND own.matched_by = @curated)
		ORDER BY h.external_id, w.id
		LIMIT 1`,
		map[string]any{
			"release": catmodel.EntityTypeRelease, "work": catmodel.EntityTypeWork,
			"dlsite": catmodel.SourceDLsite, "exact": catmodel.LinkKindExact,
			"curated": curatedMatchedBy, "products": products, "self": workID,
			"claims":   []int16{catmodel.ClaimStateLive, catmodel.ClaimStatePending},
			"statuses": []int16{catmodel.WorkStatusLive, catmodel.WorkStatusStub},
		}).Scan(&holder).Error; err != nil {
		return err
	}
	if holder.WorkID == 0 {
		return nil
	}
	return &holder
}
