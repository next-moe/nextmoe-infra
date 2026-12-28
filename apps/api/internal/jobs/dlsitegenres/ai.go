package dlsitegenres

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"api/internal/platform/catalog/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// VNDB's 由AI生成的资产 says "some or all", so a whole-work declaration has a tag
// of its own: filed together, half the VNDB rows that DLsite also declares would
// have read as fully AI-made while the store says partly.
const (
	tagAIGenerated  = "AI生成作品"
	tagAIPartlyUsed = "部分AI使用"
)

// DLsite sells phone ports of old games and declares AI use on the ports: on
// 2026-12-22 the text order put such a port (RJ01691326) ahead of the original
// (RJ076182) and 18 works would have been marked for it. Only the first product
// speaks for the work.
const firstProductOrder = "length(r.external_id), substr(r.external_id, 3)"

// AI use is stated in the product's option codes, not its genres: AIG is
// AI生成作品, AIP is AI一部利用.
func declaredAITag(options string) string {
	codes := strings.Split(options, "#")
	switch {
	case slices.Contains(codes, "AIG"):
		return tagAIGenerated
	case slices.Contains(codes, "AIP"):
		return tagAIPartlyUsed
	}
	return ""
}

// Without a map row a work tag reaches no canonical tag, so no filter or block
// sees it (wave 208). The curated row has already followed any tag merge.
func mapAITags(ctx context.Context, db *gorm.DB, reg registry) error {
	var maps []model.CatalogTagSourceMap
	if err := db.WithContext(ctx).
		Where("source_id = ? AND source_name IN ?", reg.curatedSource, []string{tagAIGenerated, tagAIPartlyUsed}).
		Find(&maps).Error; err != nil {
		return fmt.Errorf("load curated AI tag maps: %w", err)
	}
	if len(maps) == 0 {
		return nil
	}
	for i := range maps {
		maps[i].SourceID = reg.dlsiteSource
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&maps).Error; err != nil {
		return fmt.Errorf("map AI tags: %w", err)
	}
	return nil
}

func loadAIRows(ctx context.Context, db *gorm.DB, sourceID int16) (map[int64][]string, error) {
	var rows []model.CatalogWorkTag
	if err := db.WithContext(ctx).Select("work_id", "name").
		Where("source_id = ? AND name IN ?", sourceID, []string{tagAIGenerated, tagAIPartlyUsed}).
		Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load AI tag rows: %w", err)
	}
	out := make(map[int64][]string, len(rows))
	for _, r := range rows {
		out[r.WorkID] = append(out[r.WorkID], r.Name)
	}
	return out, nil
}

func (w *writer) writeAI(ctx context.Context, firsts []candidate, mirror map[string]mirrorRow, existing map[int64][]string, apply bool) error {
	for _, c := range firsts {
		options := mirror[c.Workno].Options
		if c.Bundle || options == "" {
			continue
		}
		name := declaredAITag(options)
		if err := w.retractAI(ctx, c.WorkID, existing[c.WorkID], name, apply); err != nil {
			return err
		}
		switch name {
		case tagAIGenerated:
			w.stats.AIGenerated++
		case tagAIPartlyUsed:
			w.stats.AIPartlyUsed++
		default:
			continue
		}
		w.write(ctx, plannedRow{WorkID: c.WorkID, SourceID: w.source, Name: name}, apply)
	}
	return nil
}

func (w *writer) retractAI(ctx context.Context, workID int64, existing []string, declared string, apply bool) error {
	for _, name := range existing {
		if name == declared {
			continue
		}
		w.stats.AIRetracted++
		if !apply {
			continue
		}
		if err := w.db.WithContext(ctx).
			Where("work_id = ? AND source_id = ? AND name = ?", workID, w.source, name).
			Delete(&model.CatalogWorkTag{}).Error; err != nil {
			return fmt.Errorf("retract %q from work %d: %w", name, workID, err)
		}
		w.touched = append(w.touched, workID)
	}
	return nil
}
