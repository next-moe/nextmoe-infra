package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"api/internal/platform/catalog/model"
	"api/pkg/artifactclient"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeSaveStore struct {
	mu       sync.Mutex
	complete error
	delete   error
	live     map[string]bool
}

func (f *fakeSaveStore) StartUpload(context.Context, artifactclient.UploadRequest) (*artifactclient.Upload, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := uuid.NewString()
	f.live[id] = true
	return &artifactclient.Upload{UUID: id, URL: "http://put/" + id, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (f *fakeSaveStore) CompleteUpload(context.Context, string) error { return f.complete }

func (f *fakeSaveStore) DownloadURL(_ context.Context, id string, ttl time.Duration) (*artifactclient.Download, error) {
	return &artifactclient.Download{URL: "http://get/" + id, ExpiresAt: time.Now().Add(ttl)}, nil
}

func (f *fakeSaveStore) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.delete == nil {
		delete(f.live, id)
	}
	return f.delete
}

func newSaveSvc(t *testing.T) (*UserSaveService, *fakeSaveStore) {
	t.Helper()
	clean := func() {
		require.NoError(t, testDB.Exec("TRUNCATE catalog_user_save, catalog_user_save_garbage RESTART IDENTITY").Error)
	}
	clean()
	t.Cleanup(clean)
	store := &fakeSaveStore{live: map[string]bool{}}
	return NewUserSaveService(testDB, testResolve, store), store
}

func saveUpload(uid, work int64, parent *int64) SaveUpload {
	return SaveUpload{
		ActorUID: uid, WorkID: work, ClientID: "app", ParentID: parent, SizeBytes: 1000, Blake3: strings.Repeat("a", 64),
		Fingerprint: "f", FileCount: 2, DeviceName: "PC", PackResourceID: "9799", PlayedSeconds: 60,
	}
}

func putSave(t *testing.T, svc *UserSaveService, uid, work int64, parent *int64) model.CatalogUserSave {
	t.Helper()
	started, err := svc.Start(t.Context(), saveUpload(uid, work, parent))
	require.NoError(t, err)
	row, err := svc.Complete(t.Context(), uid, work, started.ID)
	require.NoError(t, err)
	return *row
}

// saveStates reads a line as "id:state" newest first, which is what the tests
// below assert on.
func saveStates(t *testing.T, uid, work int64) []string {
	t.Helper()
	var rows []model.CatalogUserSave
	require.NoError(t, readySaves(testDB, uid).Where("work_id = ?", work).Order("id DESC").Find(&rows).Error)
	out := []string{}
	for _, r := range rows {
		state := "past"
		if r.IsHead {
			state = "head"
		} else if r.Unsettled {
			state = "unsettled"
		}
		out = append(out, fmt.Sprintf("%d:%s", r.ID, state))
	}
	return out
}

func anyCheck(SaveLine) error { return nil }

func TestSaveLineAdvancesBranchesAndSettles(t *testing.T) {
	svc, _ := newSaveSvc(t)
	w := createWork(t, "saves").ID
	const uid = int64(71)

	started, err := svc.Start(t.Context(), saveUpload(uid, w, nil))
	require.NoError(t, err)
	_, err = svc.Line(t.Context(), uid, w)
	require.ErrorIs(t, err, ErrSaveNotFound, "an upload counts for nothing before it completes")
	v1, err := svc.Complete(t.Context(), uid, w, started.ID)
	require.NoError(t, err)
	require.True(t, v1.IsHead)

	v2 := putSave(t, svc, uid, w, &v1.ID)
	require.Equal(t, []string{"2:head", "1:past"}, saveStates(t, uid, w))

	v3 := putSave(t, svc, uid, w, &v1.ID)
	require.True(t, v3.Unsettled, "its parent is no longer the head: two devices played")
	putSave(t, svc, uid, w, nil)
	require.Equal(t, []string{"4:unsettled", "3:unsettled", "2:head", "1:past"}, saveStates(t, uid, w))
	v5 := putSave(t, svc, uid, w, &v3.ID)
	require.Equal(t, []string{"5:unsettled", "4:unsettled", "3:past", "2:head", "1:past"}, saveStates(t, uid, w),
		"a branch counts once, by its newest version")

	again, err := svc.Complete(t.Context(), uid, w, v5.ID)
	require.NoError(t, err)
	require.True(t, again.Unsettled, "repeating complete answers the version as it stands")

	line, err := svc.ChooseHead(t.Context(), uid, w, v2.ID, anyCheck)
	require.NoError(t, err)
	require.Equal(t, v2.ID, line.Head.ID)
	require.Equal(t, []string{"5:past", "4:past", "3:past", "2:head", "1:past"}, saveStates(t, uid, w), "keeping the head settles the rest")

	_, err = svc.ChooseHead(t.Context(), uid, w, v5.ID, func(l SaveLine) error {
		require.Equal(t, line.Validator(), l.Validator())
		return ErrSaveIsHead
	})
	require.ErrorIs(t, err, ErrSaveIsHead)
	require.Contains(t, saveStates(t, uid, w), "2:head", "a refused check changes nothing")

	_, err = svc.ChooseHead(t.Context(), uid, w, v5.ID, anyCheck)
	require.NoError(t, err)
	require.Contains(t, saveStates(t, uid, w), "5:head")

	_, err = svc.Line(t.Context(), uid+1, w)
	require.ErrorIs(t, err, ErrSaveNotFound, "another user's saves are not there")
	_, _, err = svc.Download(t.Context(), uid+1, w, v5.ID)
	require.ErrorIs(t, err, ErrSaveNotFound)
	_, err = svc.ChooseHead(t.Context(), uid+1, w, v5.ID, anyCheck)
	require.ErrorIs(t, err, ErrSaveNotFound)
	require.NoError(t, svc.DeleteVersion(t.Context(), uid+1, w, v1.ID))
	require.Len(t, saveStates(t, uid, w), 5, "nor can another user delete them")
}

func TestSaveValidatorMovesWithEveryMember(t *testing.T) {
	head := model.CatalogUserSave{ID: 2}
	base := SaveLine{WorkID: 1, Head: &head, VersionCount: 2, SizeBytes: 10}
	seen := map[string]bool{base.Validator(): true}
	for _, l := range []SaveLine{
		{WorkID: 1, VersionCount: 2, SizeBytes: 10},
		{WorkID: 1, Head: &head, VersionCount: 3, SizeBytes: 10},
		{WorkID: 1, Head: &head, VersionCount: 2, SizeBytes: 11},
		{WorkID: 1, Head: &head, VersionCount: 2, SizeBytes: 10, Unsettled: []model.CatalogUserSave{{ID: 1}}},
		{WorkID: 1, VersionCount: 2, SizeBytes: 10, Unsettled: []model.CatalogUserSave{{ID: 2}}},
	} {
		require.False(t, seen[l.Validator()], "%+v", l)
		seen[l.Validator()] = true
	}
}

func TestSavePruningKeepsTheHeadAndUnsettled(t *testing.T) {
	svc, store := newSaveSvc(t)
	w := createWork(t, "pruned saves").ID
	const uid = int64(72)
	root := putSave(t, svc, uid, w, nil)
	head := putSave(t, svc, uid, w, &root.ID)
	branch := putSave(t, svc, uid, w, &root.ID)
	for range 12 {
		head = putSave(t, svc, uid, w, &head.ID)
	}
	states := saveStates(t, uid, w)
	require.Len(t, states, model.SaveVersionsPerWork+1, "the newest 10 and the older branch")
	require.Contains(t, states, fmt.Sprintf("%d:unsettled", branch.ID))

	_, err := svc.ChooseHead(t.Context(), uid, w, branch.ID, anyCheck)
	require.NoError(t, err)
	for range 3 {
		putSave(t, svc, uid, w, nil)
	}
	require.Contains(t, saveStates(t, uid, w), fmt.Sprintf("%d:head", branch.ID), "an old head outlives newer versions")

	n, err := svc.Sweep(t.Context())
	require.NoError(t, err)
	require.Positive(t, n)
	require.Len(t, store.live, len(saveStates(t, uid, w)), "exactly the kept versions still have bytes")
}

func TestSaveLimits(t *testing.T) {
	svc, store := newSaveSvc(t)
	w := createWork(t, "limited saves").ID
	const uid = int64(73)

	over := saveUpload(uid, w, nil)
	over.SizeBytes = model.SaveBytesMax + 1
	_, err := svc.Start(t.Context(), over)
	require.ErrorIs(t, err, ErrSaveTooLarge)
	_, err = svc.Start(t.Context(), saveUpload(uid, 999999999, nil))
	require.ErrorIs(t, err, ErrSaveWorkUnavailable)
	require.Empty(t, store.live, "a refused upload never reaches storage")

	first := putSave(t, svc, uid, w, nil)
	full := model.SaveBytesPerUserMax - 1500
	require.NoError(t, testDB.Exec("UPDATE catalog_user_save SET size_bytes = ? WHERE id = ?", full, first.ID).Error)
	pending, err := svc.Start(t.Context(), saveUpload(uid, w, &first.ID))
	require.NoError(t, err)
	_, err = svc.Start(t.Context(), saveUpload(uid, w, &first.ID))
	require.ErrorIs(t, err, ErrSaveStorageFull, "an upload in progress counts")
	require.NoError(t, testDB.Exec("UPDATE catalog_user_save SET upload_expires_at = now() - interval '1 minute' WHERE id = ?", pending.ID).Error)
	_, err = svc.Start(t.Context(), saveUpload(uid, w, &first.ID))
	require.NoError(t, err, "an expired one does not")
	_, err = svc.Start(t.Context(), saveUpload(uid+1, w, nil))
	require.NoError(t, err, "nor does another user's")

	const branchy = int64(74)
	root := putSave(t, svc, branchy, w, nil)
	var last model.CatalogUserSave
	for range model.SaveVersionsPerWork - 1 {
		last = putSave(t, svc, branchy, w, nil)
	}
	_, err = svc.Start(t.Context(), saveUpload(branchy, w, nil))
	require.ErrorIs(t, err, ErrSaveTooManyUnsettled)
	for _, parent := range []int64{root.ID, last.ID} {
		_, err = svc.Start(t.Context(), saveUpload(branchy, w, &parent))
		require.NoError(t, err, "playing on from a kept version adds none")
	}
}

func TestSaveUploadsThatFail(t *testing.T) {
	svc, store := newSaveSvc(t)
	w := createWork(t, "failed uploads").ID
	const uid = int64(75)
	start := func() int64 {
		s, err := svc.Start(t.Context(), saveUpload(uid, w, nil))
		require.NoError(t, err)
		return s.ID
	}
	rows := func() (n int64) {
		require.NoError(t, testDB.Model(&model.CatalogUserSave{}).Where("actor_uid = ?", uid).Count(&n).Error)
		return n
	}
	id := start()
	store.complete = artifactclient.ErrIncomplete
	_, err := svc.Complete(t.Context(), uid, w, id)
	require.ErrorIs(t, err, ErrSaveUploadIncomplete)
	store.complete = fmt.Errorf("connection refused")
	_, err = svc.Complete(t.Context(), uid, w, id)
	require.ErrorIs(t, err, ErrSaveStoreUnavailable)
	require.EqualValues(t, 1, rows(), "both can be tried again")

	store.complete = artifactclient.ErrSizeMismatch
	_, err = svc.Complete(t.Context(), uid, w, id)
	require.ErrorIs(t, err, ErrSaveUploadMismatch)
	require.Zero(t, rows())
	store.complete = nil
	_, err = svc.Complete(t.Context(), uid, w, id)
	require.ErrorIs(t, err, ErrSaveNotFound)

	abandoned := start()
	require.NoError(t, testDB.Exec("UPDATE catalog_user_save SET upload_expires_at = now() - interval '25 hours' WHERE id = ?", abandoned).Error)
	fresh := start()
	store.delete = fmt.Errorf("storage is down")
	_, err = svc.Sweep(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 1, rows(), "only the abandoned upload goes")
	var queued int64
	require.NoError(t, testDB.Model(&model.CatalogUserSaveGarbage{}).Count(&queued).Error)
	require.EqualValues(t, 2, queued, "what storage did not delete stays queued")
	store.delete = nil
	n, err := svc.Sweep(t.Context())
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.Len(t, store.live, 1)
	require.NoError(t, svc.DeleteVersion(t.Context(), uid, w, fresh), "deleting cancels an upload")
	require.Zero(t, rows())

	without := NewUserSaveService(testDB, testResolve, nil)
	_, err = without.Start(t.Context(), saveUpload(uid, w, nil))
	require.ErrorIs(t, err, ErrSaveStoreUnavailable)
}

func TestSaveDeletes(t *testing.T) {
	svc, _ := newSaveSvc(t)
	w := createWork(t, "deleted saves").ID
	const uid = int64(76)
	v1 := putSave(t, svc, uid, w, nil)
	v2 := putSave(t, svc, uid, w, &v1.ID)
	require.ErrorIs(t, svc.DeleteVersion(t.Context(), uid, w, v2.ID), ErrSaveIsHead)
	require.NoError(t, svc.DeleteVersion(t.Context(), uid, w, v1.ID))
	require.NoError(t, svc.DeleteVersion(t.Context(), uid, w, v1.ID), "gone already")
	require.NoError(t, svc.DeleteVersion(t.Context(), uid, w, v2.ID), "the only version may go, head or not")
	require.Empty(t, saveStates(t, uid, w))

	v3 := putSave(t, svc, uid, w, &v2.ID)
	require.True(t, v3.IsHead, "with nothing left the next upload is the head whatever its parent")
	putSave(t, svc, uid, w, nil)
	pending, err := svc.Start(t.Context(), saveUpload(uid, w, nil))
	require.NoError(t, err)
	require.NoError(t, svc.DeleteLine(t.Context(), uid, w))
	require.Empty(t, saveStates(t, uid, w))
	_, err = svc.Complete(t.Context(), uid, w, pending.ID)
	require.ErrorIs(t, err, ErrSaveNotFound, "an upload in progress is deleted with the rest")
}

func TestSaveUploadsAtOnceLeaveOneHead(t *testing.T) {
	svc, _ := newSaveSvc(t)
	w := createWork(t, "racing saves").ID
	const uid, devices = int64(77), 6
	root := putSave(t, svc, uid, w, nil)
	ids := make([]int64, devices)
	for i := range ids {
		s, err := svc.Start(t.Context(), saveUpload(uid, w, &root.ID))
		require.NoError(t, err)
		ids[i] = s.ID
	}
	errs := make([]error, devices)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() { _, errs[i] = svc.Complete(context.Background(), uid, w, id) })
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}
	heads, unsettled := 0, 0
	for _, s := range saveStates(t, uid, w) {
		if strings.HasSuffix(s, ":head") {
			heads++
		}
		if strings.HasSuffix(s, ":unsettled") {
			unsettled++
		}
	}
	require.Equal(t, []int{1, devices - 1}, []int{heads, unsettled})
}

func TestSaveLinesPageAndBatch(t *testing.T) {
	svc, _ := newSaveSvc(t)
	const uid = int64(78)
	var works []int64
	for i := range 3 {
		w := createWork(t, fmt.Sprintf("line %d", i)).ID
		putSave(t, svc, uid, w, nil)
		works = append(works, w)
	}
	slices.Sort(works)
	page, err := svc.Lines(t.Context(), uid, nil, 0, 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	rest, err := svc.Lines(t.Context(), uid, nil, page[1].WorkID, 2)
	require.NoError(t, err)
	require.Len(t, rest, 1)
	require.Equal(t, works, []int64{page[0].WorkID, page[1].WorkID, rest[0].WorkID})
	batch, err := svc.Lines(t.Context(), uid, []int64{works[2], 424242}, 0, 0)
	require.NoError(t, err)
	require.Len(t, batch, 1)
	none, err := svc.Lines(t.Context(), uid, []int64{}, 0, 0)
	require.NoError(t, err)
	require.Empty(t, none, "an empty batch is not every work")
	n, err := svc.CountLines(t.Context(), uid)
	require.NoError(t, err)
	require.EqualValues(t, 3, n)
}

func TestMergeKeepsBothSaveLinesAndUndoSplitsThem(t *testing.T) {
	cleanTables(t)
	svc, _ := newSaveSvc(t)
	e := seedEditionPair(t)
	const both, onlySrc, chose = int64(81), int64(82), int64(83)
	srcV1 := putSave(t, svc, both, e.src, nil)
	srcHead := putSave(t, svc, both, e.src, &srcV1.ID)
	dstHead := putSave(t, svc, both, e.dst, nil)
	lone := putSave(t, svc, onlySrc, e.src, nil)
	choseSrc := putSave(t, svc, chose, e.src, nil)
	choseDst := putSave(t, svc, chose, e.dst, nil)
	pending, err := svc.Start(t.Context(), saveUpload(onlySrc, e.src, &lone.ID))
	require.NoError(t, err)

	p, err := testMerge.RequestMerge(t.Context(), model.EntityTypeWork, e.src, e.dst, 42, "edition duplicate", MergeChoices{})
	require.NoError(t, err)
	approveAndForceExecutable(t, p.ID)
	require.NoError(t, testMerge.ExecuteMerge(t.Context(), p.ID, nil))

	st := func(v model.CatalogUserSave, s string) string { return fmt.Sprintf("%d:%s", v.ID, s) }
	require.Equal(t, []string{st(dstHead, "head"), st(srcHead, "unsettled"), st(srcV1, "past")}, saveStates(t, both, e.dst))
	require.Equal(t, []string{st(lone, "head")}, saveStates(t, onlySrc, e.dst), "a line that meets no other moves as it was")

	line, err := svc.Line(t.Context(), both, e.src)
	require.NoError(t, err)
	require.Equal(t, e.dst, line.WorkID, "the merged id reaches the surviving work's saves")
	done, err := svc.Complete(t.Context(), onlySrc, e.src, pending.ID)
	require.NoError(t, err)
	require.True(t, done.IsHead, "an upload started before the merge completes after it")
	require.Equal(t, e.dst, done.WorkID)
	_, err = svc.ChooseHead(t.Context(), chose, e.dst, choseSrc.ID, anyCheck)
	require.NoError(t, err)

	_, err = testMerge.UndoMerge(t.Context(), p.ID, 9, "different editions after all")
	require.NoError(t, err)
	require.Equal(t, []string{st(srcHead, "head"), st(srcV1, "past")}, saveStates(t, both, e.src))
	require.Equal(t, []string{st(dstHead, "head")}, saveStates(t, both, e.dst))
	require.Equal(t, []string{st(choseSrc, "head")}, saveStates(t, chose, e.src))
	require.Equal(t, []string{st(choseDst, "unsettled")}, saveStates(t, chose, e.dst),
		"the head chosen after the merge went back, so the player decides again")
	headless, err := svc.Line(t.Context(), chose, e.dst)
	require.NoError(t, err)
	require.Nil(t, headless.Head)
	next := putSave(t, svc, chose, e.dst, &choseSrc.ID)
	require.True(t, next.Unsettled, "an upload does not decide for the player")
	// A line whose only head-less tip is played on stays the player's to settle.
	onward := putSave(t, svc, chose, e.dst, &choseDst.ID)
	require.True(t, onward.Unsettled)
}

func TestPurgeErasesSavesAndTheirBytes(t *testing.T) {
	svc, store := newSaveSvc(t)
	w := createWork(t, "purged saves").ID
	const gone, bystander = int64(84), int64(85)
	v1 := putSave(t, svc, gone, w, nil)
	putSave(t, svc, gone, w, &v1.ID)
	_, err := svc.Start(t.Context(), saveUpload(gone, w, nil))
	require.NoError(t, err)
	kept := putSave(t, svc, bystander, w, nil)

	got, err := PurgeAccount(t.Context(), testDB, gone)
	require.NoError(t, err)
	require.EqualValues(t, 3, got.Saves)
	_, err = svc.Sweep(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]bool{kept.ArtifactUUID: true}, store.live)
	var queued int64
	require.NoError(t, testDB.Model(&model.CatalogUserSaveGarbage{}).Count(&queued).Error)
	require.Zero(t, queued)
}
