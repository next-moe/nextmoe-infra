package fanin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"api/internal/canon/commit"
	"api/internal/canon/contract"
	"api/internal/canon/registry"
	"api/internal/canon/store"
	"api/internal/canon/verify"
)

type refusal struct{ code, detail string }

func (r *refusal) Error() string { return r.code + ": " + r.detail }

func refuse(code, format string, args ...any) *refusal {
	return &refusal{code: code, detail: fmt.Sprintf(format, args...)}
}

// checked is one candidate after fanin re-derived everything about it.
type checked struct {
	value commit.Value
	snaps []contract.Snapshot
	recs  []contract.Record
}

type run struct {
	program registry.Program
	st      *store.Queries
	pool    Pool
	snaps   map[string]contract.Snapshot
	recs    map[string]contract.Record
	// archived is every cited record under the id canon archives it by.
	archived map[string]contract.Record
	// row is the changeset being checked; its own entities are named by their
	// properties, not by canon.
	row *contract.Changeset
	// part is the part whose work_id is being checked.
	part partNamed
	// untold is each name, by its title's ref, that ties the row to a work
	// canon does not know by that name.
	untold map[string]newTitle
	// broken is a pool failure met while checking; a refusal built on it would
	// be a verdict on evidence nobody read.
	broken error
}

func (r *run) unreachable(err error) {
	if !errors.Is(err, ErrNotFound) {
		r.broken = err
	}
}

func (r *run) snapshot(ctx context.Context, hash string) (contract.Snapshot, *refusal) {
	if s, ok := r.snaps[hash]; ok {
		return s, nil
	}
	s, err := r.pool.Snapshot(ctx, hash)
	if err != nil {
		r.unreachable(err)
		return s, refuse("SNAPSHOT_MISSING", "snapshot %s: %v", hash, err)
	}
	sum := sha256.Sum256([]byte(strings.Join(s.Lines, "\n")))
	if hex.EncodeToString(sum[:]) != hash || s.Hash != hash {
		return s, refuse("SNAPSHOT_MISSING", "snapshot %s does not hash to its name", hash)
	}
	r.snaps[hash] = s
	return s, nil
}

func (r *run) record(ctx context.Context, id string) (contract.Record, *refusal) {
	if rec, ok := r.recs[id]; ok {
		return rec, nil
	}
	rec, err := r.pool.Record(ctx, id)
	if err != nil {
		r.unreachable(err)
		return rec, refuse("SNAPSHOT_MISSING", "record %s: %v", id, err)
	}
	r.recs[id] = rec
	return rec, nil
}

// check verifies a candidate from scratch: every cited item must resolve, at
// least one must entail the value, and the tier is the best entailing source's.
func (r *run) check(ctx context.Context, p registry.Property, c contract.Candidate) (checked, *refusal) {
	out := checked{}
	val, verr := verify.Value(p, c.Value)
	if verr != nil {
		return out, refuse(verr.Code, "%s", verr.Detail)
	}
	if p.Shape == registry.ShapeImage {
		return r.image(ctx, c, val.(string))
	}
	if p.Shape == registry.ShapeRef && !p.Named {
		out.value = commit.Value{Raw: c.Value}
		return out, nil
	}
	var names []string
	if p.Named {
		var err error
		if names, err = r.names(ctx, p.Ref, val); err != nil {
			return out, refuse("SNAPSHOT_MISSING", "%v", err)
		}
	}
	if len(c.Evidence) == 0 {
		return out, refuse("EXCERPT_NOT_ON_PAGE", "no evidence cited")
	}
	out, rf := r.supported(ctx, p, c, val, names)
	if work, ok := val.(int64); ok && rf != nil && rf.code == "VALUE_NOT_ENTAILED" && p.Named && p.Ref == "work" {
		for _, t := range r.newTitles(work) {
			if tied, no := r.supported(ctx, p, c, val, append(slices.Clone(names), t.text)); no == nil {
				r.untold[t.ref] = t
				return tied, nil
			}
		}
	}
	return out, rf
}

// supported looks for the cited items that entail val, a reference being
// entailed by one of names.
func (r *run) supported(ctx context.Context, p registry.Property, c contract.Candidate, val any, names []string) (checked, *refusal) {
	out := checked{}
	var best registry.Tier
	for _, e := range c.Evidence {
		ex, src, snap, rec, rf := r.resolve(ctx, e)
		if rf != nil {
			return out, rf
		}
		entailed := false
		switch {
		case p.Named && p.Ref == "work":
			entailed = titled(names, r.part, ex)
		case p.Named:
			entailed = verify.Names(names, ex, rec != nil)
		case rec != nil:
			entailed = verify.Matches(p, val, ex.Lines[0])
		default:
			entailed = verify.Entails(p, val, ex)
		}
		if !entailed {
			continue
		}
		if best == "" || registry.Rank(src.Tier) < registry.Rank(best) {
			best, out.value.Source = src.Tier, src.Key
		}
		if snap != nil {
			out.snaps = append(out.snaps, *snap)
		}
		if rec != nil {
			out.recs = append(out.recs, *rec)
		}
		ref := commit.EvidenceRef{Snapshot: e.SnapshotID, LineFrom: e.LineFrom, LineTo: e.LineTo, Path: e.Path}
		if rec != nil {
			ref.Record = archiveID(*rec)
			r.archived[ref.Record] = *rec
		}
		out.value.Evidence = append(out.value.Evidence, ref)
	}
	if best == "" {
		return out, refuse("VALUE_NOT_ENTAILED", "no cited excerpt supports %s", string(c.Value))
	}
	out.value.Raw, out.value.Tier = c.Value, best
	return out, nil
}

// ownImprint holds the cited pages against the imprint their own title names.
func (r *run) ownImprint(ctx context.Context, c contract.Candidate, ck checked) *refusal {
	var org int64
	if err := json.Unmarshal(c.Value, &org); err != nil {
		return refuse("VALUE_NOT_ENTAILED", "label %s: %v", string(c.Value), err)
	}
	names, err := r.names(ctx, "org", org)
	if err != nil {
		return refuse("SNAPSHOT_MISSING", "%v", err)
	}
	for _, s := range ck.snaps {
		if own, ok := verify.PageImprint(s.Lines); ok && !verify.Names(names, verify.Excerpt{Lines: []string{own}}, true) {
			return refuse("VALUE_NOT_ENTAILED", "the page's title names the imprint %s", own)
		}
	}
	return nil
}

// image checks a cover: the pool holds bytes that hash to the value and are an
// image, and a cited page line carries the address they were fetched from.
func (r *run) image(ctx context.Context, c contract.Candidate, hash string) (checked, *refusal) {
	out := checked{}
	a, err := r.pool.Asset(ctx, hash)
	if err != nil {
		r.unreachable(err)
		return out, refuse("SNAPSHOT_MISSING", "image %s: %v", hash, err)
	}
	sum := sha256.Sum256(a.Data)
	switch {
	case len(a.Data) > maxAsset:
		return out, refuse("VALUE_NOT_ENTAILED", "image %s is over %d bytes", hash, maxAsset)
	case hex.EncodeToString(sum[:]) != hash:
		return out, refuse("SNAPSHOT_MISSING", "image %s does not hash to its name", hash)
	case !strings.HasPrefix(a.ContentType, "image/"):
		return out, refuse("VALUE_NOT_ENTAILED", "%s is %q, not an image", hash, a.ContentType)
	}
	var best registry.Tier
	for _, e := range c.Evidence {
		if e.SnapshotID == "" {
			continue
		}
		ex, src, snap, _, rf := r.resolve(ctx, e)
		if rf != nil {
			return out, rf
		}
		if !verify.Carries(ex.Lines, ex.URL, a.SourceURL, a.FinalURL) {
			continue
		}
		if best == "" || registry.Rank(src.Tier) < registry.Rank(best) {
			best, out.value.Source = src.Tier, src.Key
		}
		out.snaps = append(out.snaps, *snap)
		out.value.Evidence = append(out.value.Evidence, commit.EvidenceRef{Snapshot: e.SnapshotID, LineFrom: e.LineFrom, LineTo: e.LineTo})
	}
	if best == "" {
		return out, refuse("VALUE_NOT_ENTAILED", "no cited page line carries the address of image %s", hash)
	}
	out.value.Raw, out.value.Tier = c.Value, best
	return out, nil
}

func (r *run) resolve(ctx context.Context, e contract.Evidence) (verify.Excerpt, registry.Source, *contract.Snapshot, *contract.Record, *refusal) {
	switch {
	case e.SnapshotID != "":
		s, rf := r.snapshot(ctx, e.SnapshotID)
		if rf != nil {
			return verify.Excerpt{}, registry.Source{}, nil, nil, rf
		}
		if e.LineFrom < 1 || e.LineTo < e.LineFrom || e.LineTo > len(s.Lines) {
			return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("EXCERPT_NOT_ON_PAGE", "lines %d-%d of %d", e.LineFrom, e.LineTo, len(s.Lines))
		}
		u, err := url.Parse(s.FinalURL)
		if err != nil {
			return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("HOST_EXCLUDED", "final_url %q", s.FinalURL)
		}
		src, ok := registry.SourceForHost(strings.ToLower(u.Hostname()))
		if !ok || src.Excluded {
			return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("HOST_EXCLUDED", "%s is not a registered source", u.Hostname())
		}
		return verify.Excerpt{Lines: s.Lines[e.LineFrom-1 : e.LineTo], URL: s.FinalURL}, src, &s, nil, nil
	case e.RecordID != "":
		rec, rf := r.record(ctx, e.RecordID)
		if rf != nil {
			return verify.Excerpt{}, registry.Source{}, nil, nil, rf
		}
		src, ok := registry.SourceForRecord(rec.Source)
		if !ok || src.Excluded {
			return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("HOST_EXCLUDED", "record source %s is not registered", rec.Source)
		}
		v, ok := lookup(rec.Fields, e.Path)
		if !ok {
			return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("EXCERPT_NOT_ON_PAGE", "record %s has no %s", rec.ID, e.Path)
		}
		return verify.Excerpt{Lines: []string{v}}, src, nil, &rec, nil
	}
	return verify.Excerpt{}, registry.Source{}, nil, nil, refuse("EXCERPT_NOT_ON_PAGE", "evidence names neither a snapshot nor a record")
}

// lookup reads a dotted path ("creators.1.name") out of a record's fields.
func lookup(fields json.RawMessage, path string) (string, bool) {
	var cur any
	if json.Unmarshal(fields, &cur) != nil {
		return "", false
	}
	for _, part := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[part]
		case []any:
			var i int
			if _, err := fmt.Sscan(part, &i); err != nil || i < 0 || i >= len(node) {
				return "", false
			}
			cur = node[i]
		default:
			return "", false
		}
	}
	switch v := cur.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	default:
		b, _ := json.Marshal(v)
		return string(b), true
	}
}

// archiveID names a record by its content. The pool refreshes a record in
// place under one id; archived by that id, the first version stayed and a
// value read off a later one pointed at words that were not there.
func archiveID(rec contract.Record) string {
	var v any
	_ = json.Unmarshal(rec.Fields, &v)
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return rec.ID + "@" + hex.EncodeToString(sum[:8])
}

func archive(ctx context.Context, st *store.Queries, c checked) error {
	for _, s := range c.snaps {
		u, _ := url.Parse(s.FinalURL)
		at, _ := time.Parse(time.RFC3339, s.FetchedAt)
		lines, err := json.Marshal(s.Lines)
		if err != nil {
			return err
		}
		if err := st.ArchiveSnapshot(ctx, store.ArchiveSnapshotParams{ID: s.Hash, RequestedURL: s.RequestedURL, FinalURL: s.FinalURL,
			Host: u.Hostname(), FetchedAt: at, Lines: lines, ArchivedAt: time.Now()}); err != nil {
			return err
		}
	}
	for _, rec := range c.recs {
		at, _ := time.Parse(time.RFC3339, rec.FetchedAt)
		var loose map[string]any
		_ = json.Unmarshal(rec.Fields, &loose)
		fields, err := json.Marshal(loose)
		if err != nil {
			return err
		}
		if err := st.ArchiveRecord(ctx, store.ArchiveRecordParams{ID: archiveID(rec), Source: rec.Source, Key: rec.Key, Hash: rec.Hash,
			FetchedAt: at, Fields: fields, ArchivedAt: time.Now()}); err != nil {
			return err
		}
	}
	return nil
}
