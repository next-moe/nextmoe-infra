package fanin

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"api/internal/canon/commit"
	"api/internal/canon/contract"
	"api/internal/canon/identity"
	"api/internal/canon/registry"
	"api/internal/canon/store"
	"api/internal/canon/verify"
)

// item is a pool row after fanin re-derived everything in it.
type item struct {
	cs        commit.Changeset
	checks    []checked
	questions []Question
}

// Question is one identity a program may not settle (R7.5, 06 §4): a new
// entity something else may already be, or a name cited as a known person's
// without the proof the rule asks for.
type Question struct {
	Ref        string               `json:"ref"`
	Entity     string               `json:"entity"`
	Name       string               `json:"name"`
	Why        string               `json:"why"`
	Cites      int64                `json:"cites,omitempty"`
	Candidates []identity.Candidate `json:"candidates"`
}

func (f *Fanin) prepare(ctx context.Context, r *run, row contract.OutboxRow) (*item, *refusal, error) {
	it := &item{cs: commit.Changeset{Actor: commit.Actor{Kind: commit.ActorAgent, Key: "program:" + row.Program}}}
	switch row.Kind {
	case "candidate":
		c := row.Candidate
		if c == nil || c.Target.ID == 0 {
			return nil, refuse("PROPERTY_UNKNOWN", "a candidate needs an existing target id"), nil
		}
		r.row = nil
		v, ck, rf := f.property(ctx, r, c.Target.Entity, c.Property, *c)
		if rf != nil {
			return nil, rf, nil
		}
		it.checks = append(it.checks, ck)
		it.cs.Changes = []commit.Change{{Entity: c.Target.Entity, ID: c.Target.ID, Values: map[string]commit.Value{c.Property: v}}}
		return it, nil, nil
	case "changeset":
		if row.Changeset == nil || len(row.Changeset.Entities) == 0 {
			return nil, refuse("PROPERTY_UNKNOWN", "an empty changeset"), nil
		}
	default:
		return nil, refuse("PROPERTY_UNKNOWN", "unknown row kind %q", row.Kind), nil
	}
	r.row, r.untold = row.Changeset, map[string]newTitle{}
	for _, ne := range row.Changeset.Entities {
		ch := commit.Change{Ref: ne.Ref, Entity: ne.Entity, Values: map[string]commit.Value{}}
		for key, c := range ne.Properties {
			if ne.Entity == "work_part" && key == "ordinal" {
				continue
			}
			r.part = partNamed{}
			if ne.Entity == "release_content" && key == "work_id" {
				var err error
				if r.part, err = r.partOf(ctx, ne.Properties["part_id"]); err != nil {
					return nil, nil, err
				}
			}
			v, ck, rf := f.property(ctx, r, ne.Entity, key, c)
			if rf != nil {
				rf.detail = ne.Ref + "." + key + ": " + rf.detail
				return nil, rf, nil
			}
			it.checks = append(it.checks, ck)
			ch.Values[key] = v
		}
		if c, ok := ne.Properties["ordinal"]; ok && ne.Entity == "work_part" {
			v, ck, rf, err := f.ordinal(ctx, r, ch, c)
			if err != nil {
				return nil, nil, err
			}
			if rf != nil {
				rf.detail = ne.Ref + ".ordinal: " + rf.detail
				return nil, rf, nil
			}
			it.checks = append(it.checks, ck)
			ch.Values["ordinal"] = v
		}
		if ne.Entity == "credit" {
			if rf := together(ch); rf != nil {
				rf.detail = ne.Ref + ": " + rf.detail
				return nil, rf, nil
			}
			if rf := f.leads(ctx, r, ch); rf != nil {
				rf.detail = ne.Ref + ": " + rf.detail
				return nil, rf, nil
			}
		}
		if ne.Entity == "book_release" {
			if rf := r.basisFits(ch); rf != nil {
				rf.detail = ne.Ref + ".price_basis: " + rf.detail
				return nil, rf, nil
			}
		}
		if ne.Entity == "person_alias" {
			ch.Authority = r.authority(ch.Values["name"])
		}
		it.cs.Changes = append(it.cs.Changes, ch)
	}
	return it, nil, f.identify(ctx, r, it)
}

// property checks one value; a program-scoped one is the program's own.
func (f *Fanin) property(ctx context.Context, r *run, entity, key string, c contract.Candidate) (commit.Value, checked, *refusal) {
	props, ok := f.index[entity]
	if !ok {
		return commit.Value{}, checked{}, refuse("PROPERTY_UNKNOWN", "unknown entity %s", entity)
	}
	p, ok := props[key]
	if !ok {
		return commit.Value{}, checked{}, refuse("PROPERTY_UNKNOWN", "%s.%s", entity, key)
	}
	if !p.Agent {
		return commit.Value{}, checked{}, refuse("PROPERTY_OUT_OF_SCOPE", "%s.%s", entity, key)
	}
	if p.ScopedByProgram {
		var v string
		if json.Unmarshal(c.Value, &v) != nil || v != r.program.Medium {
			return commit.Value{}, checked{}, refuse("PROPERTY_OUT_OF_SCOPE", "%s.%s must be the program's %q", entity, key, r.program.Medium)
		}
		return commit.Value{Raw: c.Value, Tier: registry.TierOfficial}, checked{}, nil
	}
	ck, rf := r.check(ctx, p, c)
	if rf == nil && entity == "book_release" && key == "label_id" {
		rf = r.ownImprint(ctx, c, ck)
	}
	return ck.value, ck, rf
}

// ordinal checks a part's ordinal on its own evidence, else on its label's.
// 「スパイ教室16」 prints 16 with no 巻 beside it, so the ordinal check never
// passed there and ingest left 458 of 2,834 pilot parts without one.
func (f *Fanin) ordinal(ctx context.Context, r *run, ch commit.Change, c contract.Candidate) (commit.Value, checked, *refusal, error) {
	v, ck, rf := f.property(ctx, r, "work_part", "ordinal", c)
	if rf == nil || rf.code != "VALUE_NOT_ENTAILED" && len(c.Evidence) > 0 {
		return v, ck, rf, nil
	}
	label, ok := ch.Values["label"]
	var n float64
	if !ok || json.Unmarshal(c.Value, &n) != nil {
		return v, ck, rf, nil
	}
	word, err := f.volumeWord(ctx, r, ch)
	if err != nil {
		return v, ck, rf, err
	}
	if !verify.OrdinalFitsLabel(n, str(label), str(ch.Values["subtitle"]), word) {
		return v, ck, rf, nil
	}
	return commit.Value{Raw: c.Value, Tier: label.Tier, Source: label.Source, Evidence: label.Evidence}, checked{}, nil, nil
}

// volumeWord reads the labels of every part the work has, in this changeset
// and already in canon.
func (f *Fanin) volumeWord(ctx context.Context, r *run, ch commit.Change) (string, error) {
	work := ch.Values["work_id"].Raw
	var labels []string
	for _, ne := range r.row.Entities {
		if ne.Entity == "work_part" && string(bytes.TrimSpace(ne.Properties["work_id"].Value)) == string(bytes.TrimSpace(work)) {
			labels = append(labels, unquoted(ne.Properties["label"]))
		}
	}
	var id int64
	if json.Unmarshal(work, &id) == nil && id != 0 {
		existing, err := r.st.PartLabels(ctx, id)
		if err != nil {
			return "", err
		}
		labels = append(labels, existing...)
	}
	return verify.SeriesVolumeWord(labels), nil
}

// together wants a credited name and its role on one line, the next one, or
// one creator cell (plan 05 §6): apart, every name on a page pairs with every role.
func together(ch commit.Change) *refusal {
	name, role := ch.Values["alias_id"], ch.Values["role"]
	if _, ok := ch.Values["alias_id"]; !ok {
		name = ch.Values["org_id"]
	}
	for _, a := range name.Evidence {
		for _, b := range role.Evidence {
			if a.Record != "" && a.Record == b.Record && parentPath(a.Path) == parentPath(b.Path) {
				return nil
			}
			if a.Snapshot != "" && a.Snapshot == b.Snapshot && a.LineFrom <= b.LineTo+1 && b.LineFrom <= a.LineTo+1 {
				return nil
			}
		}
	}
	return refuse("VALUE_NOT_ENTAILED", "the name and the role are not cited side by side")
}

// leads wants an author whose role no cited line prints to be the name the
// line opens with, not the illustrator it goes on to.
func (f *Fanin) leads(ctx context.Context, r *run, ch commit.Change) *refusal {
	who, ok := ch.Values["alias_id"]
	if str(ch.Values["role"]) != "author" || !ok {
		return nil
	}
	lead := ""
	for _, e := range ch.Values["role"].Evidence {
		if e.Snapshot == "" {
			return nil
		}
		s := r.snaps[e.Snapshot]
		if lead = verify.LeadingAuthor(verify.Excerpt{Lines: s.Lines[e.LineFrom-1 : e.LineTo], URL: s.FinalURL}); lead == "" {
			return nil
		}
		val, verr := verify.Value(f.index["credit"]["alias_id"], who.Raw)
		if verr != nil {
			return refuse(verr.Code, "%s", verr.Detail)
		}
		names, err := r.names(ctx, "person_alias", val)
		if err != nil {
			return refuse("SNAPSHOT_MISSING", "%v", err)
		}
		if verify.Names(names, verify.Excerpt{Lines: []string{lead}}, true) {
			return nil
		}
	}
	if lead == "" {
		return nil
	}
	return refuse("VALUE_NOT_ENTAILED", "the cited line's author is %s", lead)
}

// basisFits wants the lines cited for a price's basis to give it to this amount.
func (r *run) basisFits(ch commit.Change) *refusal {
	basis, ok := ch.Values["price_basis"]
	amount, priced := ch.Values["price_amount"]
	if !ok || !priced {
		return nil
	}
	n := strings.Trim(string(amount.Raw), `"`)
	for _, e := range basis.Evidence {
		if e.Snapshot == "" || verify.BasisFits(n, str(basis), r.snaps[e.Snapshot].Lines[e.LineFrom-1:e.LineTo]) {
			return nil
		}
	}
	return refuse("VALUE_NOT_ENTAILED", "the cited lines do not give %s as %s", n, str(basis))
}

func parentPath(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[:i]
	}
	return ""
}

// authority is the registry authority printed beside a name in the record
// fanin itself resolved, prefixed by its source.
func (r *run) authority(name commit.Value) string {
	for _, e := range name.Evidence {
		if e.Record == "" || !strings.HasSuffix(e.Path, ".name") {
			continue
		}
		rec, ok := r.archived[e.Record]
		if !ok {
			continue
		}
		if a, ok := lookup(rec.Fields, parentPath(e.Path)+".authority"); ok && a != "" {
			return rec.Source + ":" + a
		}
	}
	return ""
}

// identify resolves what a rule may decide (one authority is one person) and
// lists the rest as questions.
func (f *Fanin) identify(ctx context.Context, r *run, it *item) error {
	cs, err := CiteByAuthority(ctx, f.DB, it.cs)
	if err != nil {
		return err
	}
	it.cs = cs
	if err := f.joinKnownWorks(ctx, r, it); err != nil {
		return err
	}
	for _, ch := range it.cs.Changes {
		var q *Question
		var err error
		switch ch.Entity {
		case "work_title":
			q, err = f.asksAbout(ctx, r, it, ch, "work", "work_id", "text")
		case "person_alias":
			q, err = f.asksAbout(ctx, r, it, ch, "person_alias", "", "name")
		case "org_name":
			q, err = f.asksAbout(ctx, r, it, ch, "org", "org_id", "text")
		case "credit":
			q, err = f.asksAboutCited(ctx, r, it, ch)
		}
		if err != nil {
			return err
		}
		if q != nil {
			it.questions = append(it.questions, *q)
		}
		if t, ok := r.untold[ch.Ref]; ok {
			label, err := r.st.WorkTitleTexts(ctx, t.work)
			if err != nil {
				return err
			}
			it.questions = append(it.questions, Question{Ref: ch.Ref, Entity: "work", Name: t.text, Cites: t.work, Why: whyUntold,
				Candidates: []identity.Candidate{{Origin: identity.OriginCanon, ID: t.work, Label: strings.Join(label, " / ")}}})
		}
	}
	return nil
}

// KADOKAWA Taiwan prints no Japanese title, so a work's first edition there
// is tied to it by the very name it brings. That is the program's word alone:
// refused, no work canon has would ever get one; taken, a wrong work would
// look proven.
const whyUntold = "ties a volume to a work not known by this name"

// joinKnownWorks settles what the ladder may before anything is asked.
func (f *Fanin) joinKnownWorks(ctx context.Context, r *run, it *item) error {
	for i := 0; i < len(it.cs.Changes); i++ {
		ch := it.cs.Changes[i]
		if ch.Entity != "work_title" {
			continue
		}
		q, err := f.asksAbout(ctx, r, it, ch, "work", "work_id", "text")
		if err != nil || q == nil {
			return err
		}
		work, err := SameWork(ctx, f.DB, it.cs, *q)
		if err != nil {
			return err
		}
		if work == 0 {
			continue
		}
		if it.cs, err = JoinWork(ctx, f.DB, it.cs, q.Ref, work); err != nil {
			return err
		}
		i = -1
	}
	return nil
}

func (f *Fanin) asksAbout(ctx context.Context, r *run, it *item, ch commit.Change, entity, parent, property string) (*Question, error) {
	name := str(ch.Values[property])
	ref := ch.Ref
	self := int64(0)
	if parent != "" {
		to := str(ch.Values[parent])
		if to == "" {
			self = num(ch.Values[parent])
		}
		ref = strings.TrimPrefix(to, "ref:")
	}
	found, err := identity.Find(ctx, f.DB, entity, r.program.Medium, name, self)
	if err != nil {
		return nil, err
	}
	if entity == "person_alias" {
		if found, err = identity.NotOf(ctx, f.DB, found, num(ch.Values["person_id"])); err != nil {
			return nil, err
		}
	}
	// A new organization is a person's call even when nothing resembles it (06 §5).
	if len(found) == 0 && entity != "org" {
		return nil, nil
	}
	if self != 0 && len(found) == 0 {
		return nil, nil
	}
	return &Question{Ref: ref, Entity: entity, Name: name, Why: "a new " + entity + " of this name", Candidates: found}, nil
}

// asksAboutCited wants R7.5's proof for a credit naming a known alias by id:
// the same registry authority, or the same person already credited on the work.
func (f *Fanin) asksAboutCited(ctx context.Context, r *run, it *item, ch commit.Change) (*Question, error) {
	alias := num(ch.Values["alias_id"])
	if alias == 0 {
		return nil, nil
	}
	a, err := r.st.PersonAliasByID(ctx, alias)
	if err != nil {
		return nil, nil //nolint:nilerr // a missing alias is refused by the commit, with where it went
	}
	if auth := r.authority(ch.Values["alias_id"]); auth != "" {
		known, err := identity.ByAuthority(ctx, f.DB, auth)
		if err != nil {
			return nil, err
		}
		if known == alias {
			return nil, nil
		}
		if known != 0 {
			if k, err := r.st.PersonAliasByID(ctx, known); err == nil && k.PersonID == a.PersonID {
				return nil, nil
			}
		}
	}
	if work := num(ch.Values["work_id"]); work != 0 {
		credited, err := r.st.PersonIsCredited(ctx, work, a.PersonID)
		if err != nil {
			return nil, err
		}
		if credited {
			return nil, nil
		}
	}
	return &Question{Ref: ch.Ref, Entity: "credit", Name: a.Name, Cites: alias, Why: "cites a known person by name only",
		Candidates: []identity.Candidate{{Origin: identity.OriginCanon, ID: alias, Label: a.Name}}}, nil
}

// CiteByAuthority makes a new name under a known authority that person's: the
// same alias when it is the same name, else a further alias of theirs. The
// review runs it again, as a todo accepted before it may have made the name.
func CiteByAuthority(ctx context.Context, db store.DBTX, cs commit.Changeset) (commit.Changeset, error) {
	for i := 0; i < len(cs.Changes); i++ {
		ch := cs.Changes[i]
		if ch.Entity != "person_alias" || ch.Authority == "" || ch.ID != 0 {
			continue
		}
		known, err := identity.ByAuthority(ctx, db, ch.Authority)
		if err != nil {
			return cs, err
		}
		if known == 0 {
			continue
		}
		a, err := store.New(db).PersonAliasByID(ctx, known)
		if err != nil {
			return cs, err
		}
		if identity.NameKey(a.Name) == identity.NameKey(str(ch.Values["name"])) {
			if cs, err = CiteAlias(ctx, db, cs, ch.Ref, a.ID); err != nil {
				return cs, err
			}
			i = -1
		} else if p := str(ch.Values["person_id"]); p != "" {
			if cs, err = citePerson(ctx, db, cs, strings.TrimPrefix(p, "ref:"), a.PersonID); err != nil {
				return cs, err
			}
			i = -1
		}
	}
	return cs, nil
}

// QuestionOf is the question a refused create asks, before its candidates.
func QuestionOf(ch commit.Change) Question {
	q := Question{Ref: ch.Ref, Entity: ch.Entity, Name: str(ch.Values["name"]), Why: "a new " + ch.Entity + " of this name"}
	for parent, entity := range map[string]string{"work_title": "work", "org_name": "org"} {
		if ch.Entity == parent {
			q.Ref, q.Entity, q.Name = strings.TrimPrefix(str(ch.Values[entity+"_id"]), "ref:"), entity, str(ch.Values["text"])
			q.Why = "a new " + entity + " of this name"
		}
	}
	return q
}

func str(v commit.Value) string {
	var s string
	_ = json.Unmarshal(v.Raw, &s)
	return s
}
