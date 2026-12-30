package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"api/internal/canon/identity"
	"api/internal/canon/store"

	"github.com/danielgtaylor/huma/v2"
)

type PersonOutput struct{ Body Person }

type PersonListInput struct {
	AliasIDs string `query:"alias_ids" doc:"Alias ids, which include every legacy credit-name id (D19); at most 100."`
	IDs      string `query:"ids"`
	Q        string `query:"q" maxLength:"200" doc:"Words of any of the person's names, matched as GET /v3/catalog/search matches titles; best match first."`
	Limit    int    `query:"limit" minimum:"1" maximum:"50" default:"20" doc:"Only for q=."`
}

type PersonList struct {
	Items []Person `json:"items"`
}

type PersonListOutput struct{ Body PersonList }

type OrgOutput struct{ Body Org }

type OrgListInput struct {
	Kind   string `query:"kind" enum:"company,brand,label,magazine,platform,circle,translation_group," doc:"Only organizations of this kind."`
	IDs    string `query:"ids" doc:"Comma-separated ids, at most 100; does not paginate."`
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"100"`
}

type OrgList struct {
	Items      []Org  `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

type OrgListOutput struct{ Body OrgList }

func (a *API) people(h huma.API) {
	huma.Register(h, huma.Operation{OperationID: "getPerson", Method: http.MethodGet, Path: "/v3/catalog/persons/{id}",
		Summary: "Get one person with every alias and credit", Tags: []string{"persons"}, Errors: []int{http.StatusNotFound, http.StatusGone}},
		func(ctx context.Context, in *IDInput) (*PersonOutput, error) {
			p, err := a.st.PersonByID(ctx, in.ID)
			if err := a.gone(ctx, "person", in.ID, err); err != nil {
				return nil, err
			}
			out, err := a.shapePersons(ctx, []store.Person{p})
			if err != nil {
				return nil, err
			}
			return &PersonOutput{Body: out[0]}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listPersons", Method: http.MethodGet, Path: "/v3/catalog/persons",
		Summary: "Resolve persons by alias ids or ids, or search them by name", Tags: []string{"persons"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *PersonListInput) (*PersonListOutput, error) {
			var ps []store.Person
			switch {
			case in.AliasIDs != "":
				ids, err := parseIDs(in.AliasIDs)
				if err != nil {
					return nil, err
				}
				if ps, err = a.st.PersonsByAliasIDs(ctx, ids, maxBatch); err != nil {
					return nil, err
				}
			case in.IDs != "":
				ids, err := parseIDs(in.IDs)
				if err != nil {
					return nil, err
				}
				if ps, err = a.st.PersonsByIDs(ctx, ids, maxBatch); err != nil {
					return nil, err
				}
			case strings.TrimSpace(in.Q) != "":
				return a.searchPersons(ctx, in.Q, in.Limit)
			default:
				return nil, huma.Error400BadRequest("give alias_ids=, ids= or q=")
			}
			gone, err := a.goneSet(ctx, "person", idsOf(ps, func(p store.Person) int64 { return p.ID }))
			if err != nil {
				return nil, err
			}
			items, err := a.shapePersons(ctx, slices.DeleteFunc(ps, func(p store.Person) bool { return gone[p.ID] }))
			if err != nil {
				return nil, err
			}
			return &PersonListOutput{Body: PersonList{Items: items}}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "getOrg", Method: http.MethodGet, Path: "/v3/catalog/orgs/{id}",
		Summary: "Get one organization", Tags: []string{"orgs"}, Errors: []int{http.StatusNotFound, http.StatusGone}},
		func(ctx context.Context, in *IDInput) (*OrgOutput, error) {
			o, err := a.st.OrgByID(ctx, in.ID)
			if err := a.gone(ctx, "org", in.ID, err); err != nil {
				return nil, err
			}
			out, err := a.shapeOrgs(ctx, []store.Org{o})
			if err != nil {
				return nil, err
			}
			return &OrgOutput{Body: out[0]}, nil
		})
	huma.Register(h, huma.Operation{OperationID: "listOrgs", Method: http.MethodGet, Path: "/v3/catalog/orgs",
		Summary: "List organizations", Tags: []string{"orgs"}, Errors: []int{http.StatusBadRequest}},
		func(ctx context.Context, in *OrgListInput) (*OrgListOutput, error) {
			ids, err := parseIDs(in.IDs)
			if err != nil {
				return nil, err
			}
			var rows []store.Org
			if ids != nil {
				rows, err = a.st.OrgsByIDs(ctx, ids, in.Kind)
			} else {
				after, cerr := decodeCursor(in.Cursor)
				if cerr != nil {
					return nil, cerr
				}
				rows, err = a.st.OrgsPage(ctx, after, in.Kind, int64(in.Limit)+1)
			}
			if err != nil {
				return nil, err
			}
			out := OrgList{}
			if ids == nil && len(rows) > in.Limit {
				rows = rows[:in.Limit]
				out.NextCursor = encodeCursor(rows[len(rows)-1].ID)
			}
			gone, err := a.goneSet(ctx, "org", idsOf(rows, func(o store.Org) int64 { return o.ID }))
			if err != nil {
				return nil, err
			}
			if out.Items, err = a.shapeOrgs(ctx, slices.DeleteFunc(rows, func(o store.Org) bool { return gone[o.ID] })); err != nil {
				return nil, err
			}
			return &OrgListOutput{Body: out}, nil
		})
}

func (a *API) shapeOrgs(ctx context.Context, rows []store.Org) ([]Org, error) {
	names, err := a.st.NamesOfOrgs(ctx, idsOf(rows, func(o store.Org) int64 { return o.ID }))
	if err != nil {
		return nil, err
	}
	namesOf := groupBy(names, func(n store.OrgName) int64 { return n.OrgID })
	out := make([]Org, 0, len(rows))
	for _, o := range rows {
		v := Org{ID: id(o.ID), Kind: o.Kind, ParentID: idp(o.ParentID), Names: []OrgName{}}
		for _, n := range namesOf[o.ID] {
			v.Names = append(v.Names, OrgName{Text: n.Text, Lang: n.Lang})
		}
		out = append(out, v)
	}
	return out, nil
}

func (a *API) searchPersons(ctx context.Context, q string, limit int) (*PersonListOutput, error) {
	aliases, err := identity.Search(ctx, a.db, "person_alias", "", q, 2*limit)
	if err != nil {
		return nil, err
	}
	owned, err := a.st.PersonsOfAliases(ctx, aliases)
	if err != nil {
		return nil, err
	}
	owner := map[int64]int64{}
	for _, al := range owned {
		owner[al.ID] = al.PersonID
	}
	var ids []int64
	for _, al := range aliases {
		if p := owner[al]; p != 0 && !slices.Contains(ids, p) {
			ids = append(ids, p)
		}
	}
	ps, err := a.st.PersonsByIDs(ctx, ids, int64(len(ids)))
	if err != nil {
		return nil, err
	}
	gone, err := a.goneSet(ctx, "person", ids)
	if err != nil {
		return nil, err
	}
	items, err := a.shapePersons(ctx, inOrder(ps, ids, gone, limit, func(p store.Person) int64 { return p.ID }))
	if err != nil {
		return nil, err
	}
	return &PersonListOutput{Body: PersonList{Items: items}}, nil
}

func (a *API) shapePersons(ctx context.Context, ps []store.Person) ([]Person, error) {
	aliases, err := a.st.AliasesOfPersons(ctx, idsOf(ps, func(p store.Person) int64 { return p.ID }))
	if err != nil {
		return nil, err
	}
	credits, err := a.st.CreditsOfAliases(ctx, idsOf(aliases, func(al store.PersonAlias) int64 { return al.ID }))
	if err != nil {
		return nil, err
	}
	aliasesOf := groupBy(aliases, func(al store.PersonAlias) int64 { return al.PersonID })
	creditsOf := groupBy(credits, func(c store.CreditsOfAliasesRow) int64 { return *c.AliasID })
	out := make([]Person, 0, len(ps))
	for _, p := range ps {
		v := Person{ID: id(p.ID), PrimaryAliasID: idp(p.PrimaryAliasID), Aliases: []Alias{}, Credits: []Credit{}}
		for _, al := range aliasesOf[p.ID] {
			v.Aliases = append(v.Aliases, Alias{ID: id(al.ID), Name: al.Name, Latin: store.Text(al.Latin), Lang: store.Text(al.Lang)})
			for _, c := range creditsOf[al.ID] {
				v.Credits = append(v.Credits, Credit{ID: id(c.ID), Role: c.Role, WorkID: idp(c.WorkID), PartID: idp(c.PartID), ReleaseID: idp(c.ReleaseID), PartWork: idp(c.PartWorkID),
					Alias: &AliasRef{ID: id(al.ID), Name: al.Name, Latin: store.Text(al.Latin), PersonID: id(al.PersonID)}})
			}
		}
		out = append(out, v)
	}
	return out, nil
}
