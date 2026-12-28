package service

import (
	"context"
	"regexp"
	"strings"

	"api/internal/platform/catalog/model"
)

var dlsiteNumber = regexp.MustCompile(`^(?:RJ|VJ|BJ)[0-9]{5,10}$`)

func normalizeDLsiteID(q string) string {
	id := strings.ToUpper(strings.TrimSpace(q))
	if !dlsiteNumber.MatchString(id) {
		return ""
	}
	return id
}

// A store numbers a release, not a work: looking only at works, the new-work
// check found 63 of the catalog's 216,220 DLsite numbers and let the rest be
// created again.
func (s *PublicService) LookupWorkByRef(ctx context.Context, source, externalID string) (int64, error) {
	src := canonicalSourceKey(strings.ToLower(strings.TrimSpace(source)))
	ext := strings.TrimSpace(externalID)
	switch src {
	case "vndb":
		ext = strings.ToLower(ext)
	case "dlsite":
		ext = strings.ToUpper(ext)
	}
	if src == "" || ext == "" {
		return 0, nil
	}
	id, err := s.lookupEntityID(ctx, src, ext, model.EntityTypeWork)
	if err != nil || id != 0 {
		return id, err
	}
	err = s.db.WithContext(ctx).Raw(`SELECT w.id
		FROM catalog_external_ref r
		JOIN catalog_source s ON s.id = r.source_id
		JOIN catalog_release rel ON rel.id = r.entity_id AND rel.deleted_at IS NULL
		JOIN catalog_work w ON w.id = rel.work_id AND w.deleted_at IS NULL
		WHERE s.key = ? AND r.external_id = ? AND r.link_kind = ? AND r.entity_type = ?
		ORDER BY w.id LIMIT 1`,
		src, ext, model.LinkKindExact, model.EntityTypeRelease).Scan(&id).Error
	return id, err
}

func (s *PublicService) WorkDisplayName(ctx context.Context, id int64) (string, error) {
	var name string
	err := s.db.WithContext(ctx).Raw(`SELECT display_name FROM catalog_work WHERE id = ?`, id).Scan(&name).Error
	return name, err
}
