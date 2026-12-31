package handler

import (
	"context"
	"errors"
	"log/slog"

	"api/internal/platform/apiv2/collect"
	"api/internal/platform/apiv2/problem"
	"api/internal/platform/apiv2/repr"
	"api/internal/platform/catalog/model"
	catsvc "api/internal/platform/catalog/service"
)

func (c *Catalog) saveUser(ctx context.Context) (int64, error) {
	uid, err := requireFirstPartyUser(ctx)
	if err != nil {
		return 0, err
	}
	if c == nil || c.Saves == nil {
		return 0, problem.New(problem.CodeServiceUnavailable, "", "", "cloud saves are not bound.")
	}
	return uid, nil
}

func saveVersionRepr(v model.CatalogUserSave) repr.SaveVersion {
	state := "past"
	switch {
	case v.IsHead:
		state = "head"
	case v.Unsettled:
		state = "unsettled"
	}
	out := repr.SaveVersion{
		Object: "save_version", ID: repr.ID(v.ID), WorkID: repr.ID(v.WorkID), ParentID: idPtr(v.ParentID), State: state,
		SizeBytes: v.SizeBytes, Blake3: v.Blake3, Fingerprint: v.Fingerprint, FileCount: v.FileCount, DeviceName: v.DeviceName,
		Pack:          repr.SavePack{ResourceID: v.PackResourceID, BuildID: v.PackBuildID, PatchID: v.PackPatchID},
		PlayedSeconds: v.PlayedSeconds, CreatedAt: rfc3339(v.CreatedAt),
	}
	if v.CompletedAt != nil {
		out.CompletedAt = rfc3339(*v.CompletedAt)
	}
	return out
}

func saveRepr(l catsvc.SaveLine) repr.Save {
	out := repr.Save{
		Object: "save", WorkID: repr.ID(l.WorkID), Unsettled: make([]repr.SaveVersion, 0, len(l.Unsettled)),
		VersionCount: l.VersionCount, SizeBytes: l.SizeBytes, UpdatedAt: rfc3339(l.UpdatedAt),
	}
	if l.Head != nil {
		head := saveVersionRepr(*l.Head)
		out.Head = &head
	}
	for _, v := range l.Unsettled {
		out.Unsettled = append(out.Unsettled, saveVersionRepr(v))
	}
	return out
}

func (c *Catalog) ListSaves(ctx context.Context, q collect.Query, workIDs []string) (repr.List[repr.Save], error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.List[repr.Save]{}, err
	}
	if len(workIDs) > 0 {
		ids, perr := parseWorkIDs(workIDs)
		if perr != nil {
			return repr.List[repr.Save]{}, perr
		}
		lines, err := c.Saves.Lines(ctx, uid, ids, 0, 0)
		if err != nil {
			return repr.List[repr.Save]{}, err
		}
		byWork := make(map[int64]catsvc.SaveLine, len(lines))
		for _, l := range lines {
			byWork[l.WorkID] = l
		}
		items := make([]repr.Save, 0, len(lines))
		var missing []string
		for i, id := range ids {
			if l, ok := byWork[id]; ok {
				items = append(items, saveRepr(l))
			} else {
				missing = append(missing, workIDs[i])
			}
		}
		return finishList(items, nil, int64(len(items)), collect.Query{Batch: true, IncludeTotal: q.IncludeTotal}, missing), nil
	}
	after, limit, err := saveKeyset(q)
	if err != nil {
		return repr.List[repr.Save]{}, err
	}
	lines, err := c.Saves.Lines(ctx, uid, nil, after, limit+1)
	if err != nil {
		return repr.List[repr.Save]{}, err
	}
	var next *string
	if len(lines) > limit {
		lines = lines[:limit]
		s := repr.ID(lines[limit-1].WorkID)
		next = &s
	}
	items := make([]repr.Save, 0, len(lines))
	for _, l := range lines {
		items = append(items, saveRepr(l))
	}
	var total int64
	if q.IncludeTotal {
		if total, err = c.Saves.CountLines(ctx, uid); err != nil {
			return repr.List[repr.Save]{}, err
		}
	}
	return finishList(items, next, total, q, nil), nil
}

func saveKeyset(q collect.Query) (int64, int, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = collect.DefaultLimit
	}
	if q.Cursor == "" {
		return 0, limit, nil
	}
	id, ok := repr.ParseID(q.Cursor)
	if !ok {
		return 0, 0, collectInvalidCursor()
	}
	return id, limit, nil
}

func (c *Catalog) GetSave(ctx context.Context, workID int64) (repr.Save, string, error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.Save{}, "", err
	}
	line, err := c.Saves.Line(ctx, uid, workID)
	if err != nil {
		return repr.Save{}, "", saveErr(ctx, err)
	}
	return saveRepr(*line), line.Validator(), nil
}

func (c *Catalog) DeleteSave(ctx context.Context, workID int64) error {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return err
	}
	return saveErr(ctx, c.Saves.DeleteLine(ctx, uid, workID))
}

func (c *Catalog) ListSaveVersions(ctx context.Context, q collect.Query, workID int64) (repr.List[repr.SaveVersion], error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.List[repr.SaveVersion]{}, err
	}
	before, limit, err := saveKeyset(q)
	if err != nil {
		return repr.List[repr.SaveVersion]{}, err
	}
	rows, total, err := c.Saves.Versions(ctx, uid, workID, before, limit+1)
	if err != nil {
		return repr.List[repr.SaveVersion]{}, saveErr(ctx, err)
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		s := repr.ID(rows[limit-1].ID)
		next = &s
	}
	items := make([]repr.SaveVersion, 0, len(rows))
	for _, r := range rows {
		items = append(items, saveVersionRepr(r))
	}
	return finishList(items, next, total, q, nil), nil
}

func (c *Catalog) StartSave(ctx context.Context, up catsvc.SaveUpload) (repr.SaveUpload, error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.SaveUpload{}, err
	}
	up.ActorUID, up.ClientID = uid, clientIDFrom(ctx)
	started, err := c.Saves.Start(ctx, up)
	if err != nil {
		return repr.SaveUpload{}, saveErr(ctx, err)
	}
	return repr.SaveUpload{
		Object: "save_upload", VersionID: repr.ID(started.ID), WorkID: repr.ID(started.WorkID),
		UploadURL: started.UploadURL, ExpiresAt: rfc3339(started.ExpiresAt),
	}, nil
}

func (c *Catalog) CompleteSave(ctx context.Context, workID, versionID int64) (repr.SaveVersion, error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.SaveVersion{}, err
	}
	row, err := c.Saves.Complete(ctx, uid, workID, versionID)
	if err != nil {
		return repr.SaveVersion{}, saveErr(ctx, err)
	}
	return saveVersionRepr(*row), nil
}

func (c *Catalog) ChooseSaveHead(ctx context.Context, workID, versionID int64, ifMatch string) (repr.Save, string, error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.Save{}, "", err
	}
	line, err := c.Saves.ChooseHead(ctx, uid, workID, versionID, func(l catsvc.SaveLine) error {
		return requireIfMatch(ifMatch, l.Validator())
	})
	if err != nil {
		return repr.Save{}, "", saveErr(ctx, err)
	}
	return saveRepr(*line), line.Validator(), nil
}

func (c *Catalog) DownloadSave(ctx context.Context, workID, versionID int64) (repr.SaveDownload, error) {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return repr.SaveDownload{}, err
	}
	row, dl, err := c.Saves.Download(ctx, uid, workID, versionID)
	if err != nil {
		return repr.SaveDownload{}, saveErr(ctx, err)
	}
	return repr.SaveDownload{
		Object: "save_download", URL: dl.URL, ExpiresAt: rfc3339(dl.ExpiresAt), SizeBytes: row.SizeBytes, Blake3: row.Blake3,
	}, nil
}

func (c *Catalog) DeleteSaveVersion(ctx context.Context, workID, versionID int64) error {
	uid, err := c.saveUser(ctx)
	if err != nil {
		return err
	}
	return saveErr(ctx, c.Saves.DeleteVersion(ctx, uid, workID, versionID))
}

func saveErr(ctx context.Context, err error) error {
	for _, m := range []struct {
		err          error
		code, detail string
	}{
		{catsvc.ErrSaveTooLarge, problem.CodeSaveTooLarge, "one version may hold at most 32 MiB."},
		{catsvc.ErrSaveStorageFull, problem.CodeSaveStorageFull, "the account's saves may hold at most 1 GiB together."},
		{catsvc.ErrSaveTooManyUnsettled, problem.CodeSaveTooManyUnsettled, "choose a head for this work first."},
		{catsvc.ErrSaveIsHead, problem.CodeSaveIsHead, "choose another head first, or delete every save of the work."},
		{catsvc.ErrSaveUploadIncomplete, problem.CodeSaveUploadIncomplete, "the bytes have not arrived at upload_url."},
		{catsvc.ErrSaveUploadMismatch, problem.CodeSaveUploadMismatch, "the bytes that arrived are not size_bytes long; the version was discarded."},
		{catsvc.ErrSaveWorkUnavailable, problem.CodeNotFound, "work is not available for cloud saves."},
		{catsvc.ErrSaveNotFound, problem.CodeNotFound, "no such save."},
		{catsvc.ErrSaveActorRequired, problem.CodeUserIdentityRequired, "cloud saves require a user access token."},
	} {
		if errors.Is(err, m.err) {
			return problem.New(m.code, "", "", m.detail)
		}
	}
	if errors.Is(err, catsvc.ErrSaveStoreUnavailable) {
		slog.ErrorContext(ctx, "cloud saves: storage call failed", "err", err)
		return problem.New(problem.CodeServiceUnavailable, "", "", "save storage is unavailable right now.")
	}
	return err
}
