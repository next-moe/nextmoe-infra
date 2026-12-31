package api

import (
	"strconv"
	"time"

	"api/internal/canon/store"
)

type Title struct {
	Text      string `json:"text"`
	Lang      string `json:"lang"`
	Kind      string `json:"kind" vocab:"title_kind"`
	IsMachine bool   `json:"is_machine" doc:"A machine translation of ours, not a title anyone published."`
}

type Synopsis struct {
	Text      string `json:"text"`
	Lang      string `json:"lang"`
	IsMachine bool   `json:"is_machine" doc:"A machine translation of ours, not the publisher's words."`
}

type Part struct {
	ID         string   `json:"id"`
	ParentID   *string  `json:"parent_id"`
	Kind       string   `json:"kind" vocab:"part_kind"`
	Ordinal    *float64 `json:"ordinal"`
	Label      string   `json:"label"`
	Subtitle   string   `json:"subtitle" doc:"The part's own subtitle as printed; empty when it has none."`
	Released   *string  `json:"released" doc:"YYYY, YYYY-MM, YYYY-MM-DD or unknown; precision as stated."`
	ReleaseIDs []string `json:"release_ids"`
	Credits    []Credit `json:"credits" doc:"Who is credited on this part alone, e.g. the author of one volume of a shared series."`
}

type AliasRef struct {
	ID       string `json:"id" doc:"The person alias id; legacy credit-name ids are alias ids (D19)."`
	Name     string `json:"name"`
	Latin    string `json:"latin"`
	PersonID string `json:"person_id"`
}

type Credit struct {
	ID        string    `json:"id"`
	Role      string    `json:"role" vocab:"book_role"`
	WorkID    *string   `json:"work_id"`
	PartID    *string   `json:"part_id"`
	ReleaseID *string   `json:"release_id"`
	PartWork  *string   `json:"part_work_id" doc:"The work part_id belongs to; null unless part_id is set."`
	Alias     *AliasRef `json:"alias"`
	OrgID     *string   `json:"org_id" doc:"Set, and alias null, when an organization is credited instead of a person."`
	Org       *OrgRef   `json:"org"`
}

type OrgRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type BookWork struct {
	Category string `json:"category" vocab:"book_category"`
}

type Work struct {
	ID            string     `json:"id"`
	Medium        string     `json:"medium" vocab:"medium"`
	Status        string     `json:"status" vocab:"work_status"`
	ContentRating string     `json:"content_rating" vocab:"content_rating" doc:"unrated when the publisher printed no age mark; not a judgement of all ages."`
	DisplaySafety string     `json:"display_safety" vocab:"display_safety" doc:"Whether the titles may show on a safe-for-work page; unjudged is not safe."`
	Olang         string     `json:"olang"`
	Titles        []Title    `json:"titles"`
	Synopses      []Synopsis `json:"synopses" doc:"One per language, the original language first; empty when there is none or it is taken down."`
	Cover         *Image     `json:"cover" doc:"The hosted cover of the first part that has one, from a release in the original language when there is one."`
	Book          *BookWork  `json:"book"`
	Parts         []Part     `json:"parts"`
	Credits       []Credit   `json:"credits" doc:"Who is credited on the whole work; a part's own authors are on the part, an edition's translators on the release."`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type BookRelease struct {
	ISBN13      *string `json:"isbn13"`
	JAN         *string `json:"jan"`
	LabelNumber string  `json:"label_number"`
	Pages       *int    `json:"pages"`
	PublisherID *string `json:"publisher_id"`
	LabelID     *string `json:"label_id"`
}

type Content struct {
	WorkID  string  `json:"work_id"`
	PartID  *string `json:"part_id"`
	Portion string  `json:"portion" vocab:"portion"`
}

type Release struct {
	ID            string       `json:"id"`
	Lang          string       `json:"lang"`
	EditionKind   string       `json:"edition_kind" vocab:"edition_kind"`
	Format        string       `json:"format" vocab:"format"`
	Released      *string      `json:"released"`
	ReleaseStatus string       `json:"release_status" vocab:"release_status"`
	Title         string       `json:"title" doc:"The whole title a translated edition prints, its own volume number included, which need not be the part's; empty for an edition in the original language."`
	OfficialURL   string       `json:"official_url"`
	Cover         *Image       `json:"cover" doc:"The cover as the image service hosts it; null until it is hosted, and while it is taken down."`
	Book          *BookRelease `json:"book"`
	Contents      []Content    `json:"contents"`
	Credits       []Credit     `json:"credits" doc:"Who is credited on this edition alone, e.g. its translator."`
	UpdatedAt     time.Time    `json:"updated_at"`
}

type Alias struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Latin string `json:"latin"`
	Lang  string `json:"lang"`
}

type Person struct {
	ID             string   `json:"id"`
	PrimaryAliasID *string  `json:"primary_alias_id"`
	Aliases        []Alias  `json:"aliases"`
	Credits        []Credit `json:"credits"`
}

type OrgName struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
}

type Org struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind" vocab:"org_kind"`
	ParentID *string   `json:"parent_id"`
	Names    []OrgName `json:"names"`
}

func id(n int64) string { return strconv.FormatInt(n, 10) }

func idp(n *int64) *string {
	if n == nil {
		return nil
	}
	s := id(*n)
	return &s
}

func shapeCredit(c store.CreditsOnRow) Credit {
	out := Credit{ID: id(c.ID), Role: c.Role, WorkID: idp(c.WorkID), PartID: idp(c.PartID), ReleaseID: idp(c.ReleaseID), PartWork: idp(c.PartWorkID), OrgID: idp(c.OrgID)}
	if c.AliasID != nil {
		out.Alias = &AliasRef{ID: id(*c.AliasID), Name: store.Text(c.AliasName), Latin: store.Text(c.AliasLatin), PersonID: store.Text(idp(c.AliasPersonID))}
	}
	if c.OrgID != nil {
		out.Org = &OrgRef{ID: id(*c.OrgID), Name: c.OrgName}
	}
	return out
}

func shapeCredits(rows []store.CreditsOnRow) []Credit {
	out := make([]Credit, 0, len(rows))
	for _, c := range rows {
		out = append(out, shapeCredit(c))
	}
	return out
}

func creditsBy(rows []store.CreditsOnRow, on func(store.CreditsOnRow) *int64) map[int64][]store.CreditsOnRow {
	out := map[int64][]store.CreditsOnRow{}
	for _, c := range rows {
		if n := on(c); n != nil {
			out[*n] = append(out[*n], c)
		}
	}
	return out
}

func groupBy[T any](rows []T, key func(T) int64) map[int64][]T {
	out := map[int64][]T{}
	for _, r := range rows {
		out[key(r)] = append(out[key(r)], r)
	}
	return out
}

func idsOf[T any](rows []T, idOf func(T) int64) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = idOf(r)
	}
	return out
}
