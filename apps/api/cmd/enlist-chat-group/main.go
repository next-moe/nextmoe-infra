// Command enlist-chat-group seats a list of people in a group, muted, so that it
// is in their conversation list from the start. The list is one user id a line
// on stdin. People already connected see the group when they next load the
// page: this process pushes nothing.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"api/internal/infrastructure/database"
	"api/internal/platform/chat/service"
	"api/internal/platform/chat/source"
	"api/pkg/config"
	"api/pkg/logger"
)

func main() {
	group := flag.Int64("group", 0, "the group's conversation id")
	apply := flag.Bool("apply", false, "actually write; default is a dry run that only reports")
	flag.Parse()
	if err := run(*group, *apply); err != nil {
		slog.Error("enlist-chat-group", "error", err)
		os.Exit(1)
	}
}

func run(group int64, apply bool) error {
	if group <= 0 {
		return errors.New("-group is required")
	}
	ids, err := readIDs(bufio.NewScanner(os.Stdin))
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger.Init(cfg.Server.Env)
	chatDB, err := database.NewPostgresDB(cfg.ChatDatabase)
	if err != nil {
		return err
	}
	defer func() { _ = chatDB.Close() }()
	mainDB, err := database.NewPostgresDB(cfg.Database)
	if err != nil {
		return err
	}
	defer func() { _ = mainDB.Close() }()
	svc := service.New(chatDB.DB(), service.Options{Users: source.NewUsers(mainDB.DB())})
	rep, err := svc.Enlist(context.Background(), group, ids, apply)
	if rep != nil {
		slog.Info("enlist-chat-group", "group", group, "applied", apply, "asked", rep.Asked, "enlisted", rep.Enlisted, "already", rep.Already,
			"left_before", rep.Left, "banned", rep.Banned, "take_no_invites", rep.Unwilling, "no_account", rep.Gone)
	}
	return err
}

func readIDs(in *bufio.Scanner) ([]int64, error) {
	var ids []int64
	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		id, err := strconv.ParseInt(line, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("not a user id: %q", line)
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 && in.Err() == nil {
		return nil, errors.New("no user ids on stdin")
	}
	return ids, in.Err()
}
