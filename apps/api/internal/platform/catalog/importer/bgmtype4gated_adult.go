package importer

import (
	"fmt"
	"regexp"

	"api/internal/platform/catalog/srcbangumi"
	"api/internal/platform/catalog/steamfacts"

	"gorm.io/gorm"
)

const steamWantedRecommendations = 100

// dlcTitle finds add-ons Bangumi lists as games of their own. The 2026-12-29
// survey would have minted two, one named "性処理用勇者-DLC02-".
var dlcTitle = regexp.MustCompile(`(?i)(^|[^a-z])DLC([^a-z]|$)`)

// SteamBook answers what Steam's store says about an app.
type SteamBook interface {
	Look(app string) (steamfacts.Facts, bool)
}

// adultFlagOnly reports a subject only its adult flag admits: no other signal,
// no visual-novel tag, no Japanese or Chinese title.
//
// In November 2026 someone entered Steam's adult catalogue on Bangumi in bulk.
// Of the 1,635 such works minted by 2026-11-22, 24 had a resource on LetMoe five
// weeks later; the seven of those looked up on Steam all supported Chinese, and
// six had over 100 recommendations, against 38 of the 644 still waiting. Twelve
// of the 28 of those with no work yet were flagged for violence or crude jokes.
func adultFlagOnly(r poolRow, p, t, x, a bool) bool {
	return a && !p && !t && !x && !r.MetaVN && !hasCJK(r.Name) && !hasCJK(r.NameCN)
}

func steamWants(f steamfacts.Facts) bool {
	return f.Found && f.Sexual && (f.Chinese || f.Recommendations >= steamWantedRecommendations)
}

// admitOnSteam keeps the adult-only candidates Steam vouches for and counts the
// rest as held. They stay in the pool, so a later run asks again.
func (im *Importer) admitOnSteam(cands []candidate, st *BgmGatedStats) ([]candidate, error) {
	apps, err := steamAppsOf(im.catalog, cands)
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, c := range cands {
		wanted := false
		for _, app := range apps[c.row.ID] {
			if im.steam == nil {
				break
			}
			if f, ok := im.steam.Look(app); ok && steamWants(f) {
				wanted = true
				c.signals += "+S"
				if f.English {
					c.lang = "en"
				}
				break
			}
		}
		if wanted {
			st.AdultOnSteam++
			out = append(out, c)
			continue
		}
		st.HeldAdultOnly++
		st.Held = append(st.Held, bgmSampleOf(c.row, c.signals))
	}
	return out, nil
}

// steamAppsOf reads the Steam app ids each subject's infobox states.
func steamAppsOf(db *gorm.DB, cands []candidate) (map[int64][]string, error) {
	ids := make([]int64, len(cands))
	for i, c := range cands {
		ids[i] = c.row.ID
	}
	var boxes []struct {
		ID      int64  `gorm:"column:id"`
		Infobox []byte `gorm:"column:infobox_parsed"`
	}
	if err := db.Raw(`SELECT id, infobox_parsed FROM src_bangumi.subject WHERE id IN ? AND infobox_parsed IS NOT NULL`, ids).
		Scan(&boxes).Error; err != nil {
		return nil, fmt.Errorf("load infoboxes: %w", err)
	}
	out := make(map[int64][]string, len(boxes))
	for _, b := range boxes {
		out[b.ID] = srcbangumi.SteamAppIDs(b.Infobox)
	}
	return out, nil
}
