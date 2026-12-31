// Package steamfacts answers what Steam's store says about a game, from a file
// of earlier answers first.
package steamfacts

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	defaultBase = "https://store.steampowered.com"
	// maxAge is how long an answer stands. Half of the 644 games asked about on
	// 2026-12-29 were unreleased or new, so every answer is asked for again.
	maxAge = 28 * 24 * time.Hour
	// Steam allows about 200 store requests per address in five minutes.
	defaultGap = 1600 * time.Millisecond

	adultOnlySexual = 3
	frequentSexual  = 4
)

type Facts struct {
	App             string `json:"app"`
	Found           bool   `json:"found"`
	Chinese         bool   `json:"chinese"`
	English         bool   `json:"english"`
	Recommendations int    `json:"recommendations"`
	// Sexual is Steam's own label, frequent or adult-only sexual content. Its
	// mature flag also covers violence and crude jokes.
	Sexual  bool      `json:"sexual"`
	AskedAt time.Time `json:"asked_at"`
}

// Book holds the answers. It asks Steam for the missing and the old ones, at
// most max times, and appends each new answer to its file.
type Book struct {
	path  string
	max   int
	base  string
	gap   time.Duration
	http  *http.Client
	now   func() time.Time
	facts map[string]Facts
	asked int
	down  bool
}

func Open(path string, max int) (*Book, error) {
	b := &Book{
		path: path, max: max, base: defaultBase, gap: defaultGap,
		http: &http.Client{Timeout: 15 * time.Second}, now: time.Now, facts: map[string]Facts{},
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for n := 1; sc.Scan(); n++ {
		var f Facts
		if err := json.Unmarshal(sc.Bytes(), &f); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, n, err)
		}
		b.facts[f.App] = f
	}
	return b, sc.Err()
}

func (b *Book) Asked() int { return b.asked }

// Look returns the answer for one app; ok is false when there is none. An old
// answer stands when Steam cannot be asked.
func (b *Book) Look(app string) (Facts, bool) {
	have, ok := b.facts[app]
	if (ok && b.now().Sub(have.AskedAt) < maxAge) || b.down || b.asked >= b.max {
		return have, ok
	}
	if b.asked > 0 {
		time.Sleep(b.gap)
	}
	b.asked++
	f, err := b.ask(app)
	if err == nil {
		err = b.save(f)
	}
	if err != nil {
		slog.Warn("steamfacts: Steam is not asked again in this run", "app", app, "error", err)
		b.down = true
		return have, ok
	}
	b.facts[app] = f
	return f, true
}

// ask names the US store: without a country Steam goes by the address, and it
// hides adult games from Germany, where production runs.
func (b *Book) ask(app string) (Facts, error) {
	q := url.Values{"appids": {app}, "filters": {"basic,recommendations,content_descriptors"}, "l": {"english"}, "cc": {"us"}}
	resp, err := b.http.Get(b.base + "/api/appdetails?" + q.Encode())
	if err != nil {
		return Facts{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return Facts{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Facts{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	var answer map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Languages       string `json:"supported_languages"`
			Recommendations struct {
				Total int `json:"total"`
			} `json:"recommendations"`
			Descriptors struct {
				IDs []int `json:"ids"`
			} `json:"content_descriptors"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return Facts{}, fmt.Errorf("decode: %w", err)
	}
	a, ok := answer[app]
	if !ok {
		return Facts{}, fmt.Errorf("no answer for app %s", app)
	}
	return Facts{
		App: app, Found: a.Success, AskedAt: b.now().UTC().Truncate(time.Second),
		Chinese:         strings.Contains(a.Data.Languages, "Chinese"),
		English:         strings.Contains(a.Data.Languages, "English"),
		Recommendations: a.Data.Recommendations.Total,
		Sexual:          slices.Contains(a.Data.Descriptors.IDs, adultOnlySexual) || slices.Contains(a.Data.Descriptors.IDs, frequentSexual),
	}, nil
}

func (b *Book) save(f Facts) error {
	line, err := json.Marshal(f)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(b.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = out.Write(append(line, '\n'))
	return errors.Join(err, out.Close())
}
