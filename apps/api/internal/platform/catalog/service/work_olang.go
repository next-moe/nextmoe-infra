package service

import (
	"context"
	"errors"
	"fmt"

	"api/internal/platform/catalog/model"
	"api/internal/platform/catalog/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OLangOutcome is what SetWorkOLang did with one work.
type OLangOutcome string

const (
	OLangSet     OLangOutcome = "set"
	OLangOther   OLangOutcome = "other_language"
	OLangCurated OLangOutcome = "curated"
	OLangGone    OLangOutcome = "gone"
)

const latinTitleSQL = `title !~ '[ぁ-ヶ一-龠가-힣]'`

// SetWorkOLang corrects the original language of a work an importer filed under
// the wrong one, and the language of its official titles in Latin letters with
// it: the display name is the official title in the original language. A
// language a person set stays.
func SetWorkOLang(ctx context.Context, db *gorm.DB, id int64, from, to string, actor int64, note string, run bool) (OLangOutcome, error) {
	outcome := OLangSet
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var w model.CatalogWork
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("deleted_at IS NULL").First(&w, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			outcome = OLangGone
			return nil
		}
		if err != nil {
			return err
		}
		if w.OLang != from {
			outcome = OLangOther
			return nil
		}
		var curated bool
		if err := tx.Raw(`SELECT jsonb_exists(field_provenance, 'olang') FROM catalog_work WHERE id = ?`, id).Scan(&curated).Error; err != nil {
			return err
		}
		if curated {
			outcome = OLangCurated
			return nil
		}
		if !run {
			return nil
		}
		if err := tx.Exec(`UPDATE catalog_work SET olang = ? WHERE id = ?`, to, id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE catalog_work_title t SET lang = ?
			WHERE t.work_id = ? AND t.lang = ? AND t.kind = ? AND t.`+latinTitleSQL+`
			  AND NOT EXISTS (SELECT 1 FROM catalog_work_title o WHERE o.work_id = t.work_id AND o.lang = ? AND o.title = t.title)`,
			to, id, from, model.WorkTitleKindOfficial, to).Error; err != nil {
			return fmt.Errorf("titles: %w", err)
		}
		if err := repository.TouchWorks(ctx, tx, []int64{id}); err != nil {
			return err
		}
		snapshot, err := takeSnapshot(tx, model.EntityTypeWork, id)
		if err != nil {
			return err
		}
		changed, err := marshalChangedFields(map[string]any{"olang": to})
		if err != nil {
			return err
		}
		return writeRevision(tx, model.EntityTypeWork, id, model.RevisionActionUpdated, snapshot, changed, &actor, note)
	})
	return outcome, err
}
