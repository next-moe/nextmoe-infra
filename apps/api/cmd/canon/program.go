package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"api/internal/canon/commit"
	"api/internal/canon/registry"
	"api/internal/canon/seed"
	"api/internal/canon/store"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func runProgram(ctx context.Context, db *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("program", flag.ExitOnError)
	key := fs.String("key", "", "registered program; empty lists them all")
	mode := fs.String("mode", "", strings.Join(registry.Modes, " | "))
	by := fs.String("by", "", "who sets it")
	note := fs.String("note", "", "why")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *key == "" {
		for _, p := range registry.Programs {
			m, set := registry.ModeReview, "default"
			if s, err := store.New(db).ProgramStateByID(ctx, p.Key); err == nil {
				m, set = s.Mode, s.SetBy+" "+s.UpdatedAt.Format(time.RFC3339)+" "+s.Note
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			fmt.Printf("%s\t%s\t%s\n", p.Key, m, set)
		}
		return nil
	}
	if _, ok := registry.ProgramByKey(*key); !ok {
		return fmt.Errorf("program %q is not registered", *key)
	}
	if !slices.Contains(registry.Modes, *mode) || *by == "" {
		return errors.New("program -key needs -mode and -by")
	}
	return store.New(db).SetProgramState(ctx, store.SetProgramStateParams{ID: *key, Mode: *mode, SetBy: *by, Note: *note, UpdatedAt: time.Now()})
}

func runUndo(ctx context.Context, db *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("undo", flag.ExitOnError)
	batch := fs.String("batch", "", "commit to take back (revision.batch)")
	by := fs.String("by", "", "person who decides it, e.g. user:<id>")
	note := fs.String("note", "", "why")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *batch == "" || *by == "" || *note == "" {
		return errors.New("undo needs -batch, -by and -note")
	}
	return commit.New(db).Undo(ctx, *batch, commit.Actor{Kind: commit.ActorHuman, Key: *by}, *note)
}

func runRollback(ctx context.Context, db *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ExitOnError)
	key := fs.String("program", "", "program whose commits to take back")
	since := fs.String("since", "", "RFC 3339; commits from then on")
	by := fs.String("by", "", "who runs it")
	note := fs.String("note", "", "why")
	if err := fs.Parse(args); err != nil {
		return err
	}
	at, err := time.Parse(time.RFC3339, *since)
	if *key == "" || *by == "" || *note == "" || err != nil {
		return errors.New("rollback needs -program, -since (RFC 3339), -by and -note")
	}
	undone, conflicts, err := commit.New(db).Rollback(ctx, "program:"+*key, at, *by, *note)
	for b, c := range conflicts {
		fmt.Printf("kept %s: %v\n", b, c)
	}
	fmt.Printf("%d commits undone, %d kept\n", len(undone), len(conflicts))
	return err
}

func runOrgSeed(ctx context.Context, db *pgxpool.Pool) error {
	ids, err := seed.Orgs(ctx, db)
	fmt.Printf("%d organizations: %v\n", len(ids), ids)
	return err
}

func runRename(ctx context.Context, db *pgxpool.Pool, args []string) error {
	fs := flag.NewFlagSet("rename", flag.ExitOnError)
	file := fs.String("file", "", "names to change, one <spelling>\\t<new spelling> a line")
	by := fs.String("by", "", "person who decides it, e.g. user:<id>")
	note := fs.String("note", "", "why")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || *by == "" || *note == "" {
		return errors.New("rename needs -file, -by and -note")
	}
	b, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(b)) {
		from, to, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if !ok || from == "" || to == "" {
			return fmt.Errorf("want <spelling><tab><new spelling>, got %q", line)
		}
		n, err := seed.Rename(ctx, db, from, to, *by, *note)
		if err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		fmt.Printf("%s\t%s\t%d\n", from, to, n)
	}
	return nil
}
