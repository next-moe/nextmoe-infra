package service

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	rosterTTL     = 5 * time.Minute
	maxRosters    = 100
	maxRosterHits = 20
	rosterBatch   = 5000

	// A member whose account has no name to match, so the lookup is not repeated.
	namelessMember = "\x00"
)

type rosterEntry struct {
	id   int64
	name string
}

type roster struct {
	used    time.Time
	mu      sync.Mutex
	loaded  time.Time
	entries []rosterEntry
}

// rosters keeps the member names of the groups people are searching in. A
// rename shows up when the group's roster is next loaded.
type rosters struct {
	mu sync.Mutex
	m  map[int64]*roster
}

func newRosters() *rosters { return &rosters{m: map[int64]*roster{}} }

func (r *rosters) of(id int64, now time.Time) *roster {
	r.mu.Lock()
	defer r.mu.Unlock()
	if one, ok := r.m[id]; ok {
		one.used = now
		return one
	}
	if len(r.m) >= maxRosters {
		oldest := int64(0)
		for k, v := range r.m {
			if oldest == 0 || v.used.Before(r.m[oldest].used) {
				oldest = k
			}
		}
		delete(r.m, oldest)
	}
	one := &roster{used: now}
	r.m[id] = one
	return one
}

func (r *rosters) changed(g *groupTx) {
	if len(g.subscribe) == 0 && len(g.unsubscribe) == 0 {
		return
	}
	r.mu.Lock()
	one, ok := r.m[g.conv.ID]
	r.mu.Unlock()
	if !ok {
		return
	}
	one.mu.Lock()
	defer one.mu.Unlock()
	one.entries = slices.DeleteFunc(one.entries, func(e rosterEntry) bool { return slices.Contains(g.unsubscribe, e.id) })
	for _, id := range g.subscribe {
		one.entries = append(one.entries, rosterEntry{id: id})
	}
}

func (r *rosters) search(ctx context.Context, s *Service, conversationID int64, query string, limit int) ([]int64, error) {
	one := r.of(conversationID, s.now())
	one.mu.Lock()
	defer one.mu.Unlock()
	if s.now().Sub(one.loaded) > rosterTTL {
		ids, err := activeMemberIDs(s.db.WithContext(ctx), conversationID)
		if err != nil {
			return nil, err
		}
		one.entries = make([]rosterEntry, len(ids))
		for i, id := range ids {
			one.entries[i] = rosterEntry{id: id}
		}
		one.loaded = s.now()
	}
	if err := one.fillNames(ctx, s.users); err != nil {
		one.loaded = time.Time{}
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	var first, rest []int64
	for _, e := range one.entries {
		switch at := strings.Index(e.name, query); {
		case e.name == namelessMember || at < 0:
		case at == 0:
			first = append(first, e.id)
		default:
			rest = append(rest, e.id)
		}
		if len(first) >= limit {
			break
		}
	}
	hits := append(first, rest...)
	return hits[:min(len(hits), limit)], nil
}

func (o *roster) fillNames(ctx context.Context, users Users) error {
	if users == nil {
		return nil
	}
	at := map[int64]int{}
	var missing []int64
	for i, e := range o.entries {
		if e.name == "" {
			at[e.id] = i
			missing = append(missing, e.id)
		}
	}
	for part := range slices.Chunk(missing, rosterBatch) {
		profiles, err := users.Profiles(ctx, part)
		if err != nil {
			return err
		}
		for _, id := range part {
			o.entries[at[id]].name = namelessMember
			if p, ok := profiles[id]; ok && !p.Deleted && p.Name != "" {
				o.entries[at[id]].name = strings.ToLower(p.Name)
			}
		}
	}
	return nil
}
