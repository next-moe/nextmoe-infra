package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"api/internal/infrastructure/database"
	"api/internal/platform/catalog/editspec"
	"api/internal/platform/catalog/service"
	"api/pkg/logger"
)

type change struct {
	id int64
	to string
}

func main() {
	dsn := flag.String("dsn", "", "catalog DSN (required)")
	list := flag.String("list", "", "file of work id <tab> language, further columns ignored, # starts a comment (required)")
	from := flag.String("from", "ja", "change only works still filed under this language")
	note := flag.String("note", "", "note recorded on every revision (required)")
	actor := flag.Int64("actor", 0, "user id recorded on every revision (required)")
	run := flag.Bool("run", false, "write (default: dry run, counts only)")
	flag.Parse()

	logger.Init("development")
	if *dsn == "" || *list == "" || strings.TrimSpace(*note) == "" || *actor <= 0 {
		slog.Error("--dsn, --list, --note and --actor are required")
		os.Exit(2)
	}
	f, err := os.Open(*list)
	if err != nil {
		slog.Error("open list", "error", err)
		os.Exit(1)
	}
	changes, err := readChanges(f)
	_ = f.Close()
	if err != nil {
		slog.Error("read list", "error", err)
		os.Exit(1)
	}
	db, err := database.OpenJob(*dsn)
	if err != nil {
		slog.Error("catalog db connect", "error", err)
		os.Exit(1)
	}
	n := map[service.OLangOutcome]int{}
	for _, c := range changes {
		got, err := service.SetWorkOLang(context.Background(), db, c.id, *from, c.to, *actor, *note, *run)
		if err != nil {
			slog.Error("set original language", "work", c.id, "error", err)
			os.Exit(1)
		}
		n[got]++
	}
	slog.Info("catalog set olang", "dry", !*run, "listed", len(changes), "set", n[service.OLangSet],
		"other_language", n[service.OLangOther], "curated", n[service.OLangCurated], "gone", n[service.OLangGone])
}

func readChanges(r io.Reader) ([]change, error) {
	var out []change
	seen := map[int64]bool{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		id, err := strconv.ParseInt(cols[0], 10, 64)
		if err != nil || id <= 0 || len(cols) < 2 || !editspec.KnownOLang(cols[1]) {
			return nil, fmt.Errorf("line %d: want a work id and a language: %q", n, line)
		}
		if seen[id] {
			return nil, fmt.Errorf("line %d: work %d is listed twice", n, id)
		}
		seen[id] = true
		out = append(out, change{id, cols[1]})
	}
	return out, sc.Err()
}
