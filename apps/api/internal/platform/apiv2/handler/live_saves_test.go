package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"api/internal/platform/apiv2/problem"
	"api/pkg/artifactclient"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type liveSaveStore struct{}

func (liveSaveStore) StartUpload(context.Context, artifactclient.UploadRequest) (*artifactclient.Upload, error) {
	id := uuid.NewString()
	return &artifactclient.Upload{UUID: id, URL: "https://bytes.test/put/" + id, ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (liveSaveStore) CompleteUpload(context.Context, string) error { return nil }
func (liveSaveStore) DownloadURL(_ context.Context, id string, ttl time.Duration) (*artifactclient.Download, error) {
	return &artifactclient.Download{URL: "https://bytes.test/get/" + id, ExpiresAt: time.Now().Add(ttl)}, nil
}
func (liveSaveStore) Delete(context.Context, string) error { return nil }

type liveSaveVersion struct {
	Object, ID, State, Fingerprint, Blake3 string
	WorkID                                 string  `json:"work_id"`
	ParentID                               *string `json:"parent_id"`
	DeviceName                             string  `json:"device_name"`
	FileCount                              int     `json:"file_count"`
	SizeBytes                              int64   `json:"size_bytes"`
	PlayedSeconds                          int64   `json:"played_seconds"`
	CreatedAt                              string  `json:"created_at"`
	CompletedAt                            string  `json:"completed_at"`
	Pack                                   struct {
		ResourceID string  `json:"resource_id"`
		BuildID    *string `json:"build_id"`
		PatchID    *string `json:"patch_id"`
	}
}
type liveSave struct {
	Object       string
	WorkID       string `json:"work_id"`
	Head         *liveSaveVersion
	Unsettled    []liveSaveVersion
	VersionCount int `json:"version_count"`
}

func TestLiveSaveLifecycle(t *testing.T) {
	env := liveCatalog(t)
	base := "/v2/me/saves/" + idstr(env.fx.Work)
	t.Cleanup(func() {
		require.NoError(t, env.db.Exec(`DELETE FROM catalog_user_save WHERE actor_uid IN (?, ?)`, liveUID, livePlainUID).Error)
		require.NoError(t, env.db.Exec(`TRUNCATE catalog_user_save_garbage`).Error)
	})
	call := func(method, path, token, body string, want int, out any) {
		t.Helper()
		status, _, raw := liveDo(t, env, method, path, token, body)
		require.Equalf(t, want, status, "%s %s: %s", method, path, raw)
		if out != nil {
			require.NoError(t, json.Unmarshal(raw, out))
		}
	}
	refused := func(method, path, body string, want int, code string) {
		t.Helper()
		var p problem.Problem
		call(method, path, liveUserToken, body, want, &p)
		require.Equal(t, code, p.Code)
	}
	upload := func(parent, extra string) string {
		if parent != "" {
			parent = `"parent_id":"` + parent + `",`
		}
		return `{` + parent + `"size_bytes":2048,"blake3":"` + strings.Repeat("b", 64) + `","fingerprint":"files-1","file_count":3,` +
			`"device_name":"书房的电脑","pack":{"resource_id":"9799","build_id":"c5"` + extra + `},"played_seconds":5400}`
	}
	put := func(parent string) liveSaveVersion {
		t.Helper()
		var up struct {
			Object    string
			ID        string `json:"version_id"`
			UploadURL string `json:"upload_url"`
			ExpiresAt string `json:"expires_at"`
		}
		call(http.MethodPost, base+"/versions", liveUserToken, upload(parent, ""), 201, &up)
		require.Equal(t, "save_upload", up.Object)
		require.Contains(t, up.UploadURL, "https://bytes.test/put/")
		require.NotEmpty(t, up.ExpiresAt)
		var v liveSaveVersion
		call(http.MethodPost, base+"/versions/"+up.ID+"/complete", liveUserToken, "", 200, &v)
		require.Equal(t, up.ID, v.ID)
		return v
	}

	call(http.MethodGet, base, "", "", 401, nil)
	refused(http.MethodGet, base, "", 404, problem.CodeNotFound)

	v1 := put("")
	require.Equal(t, "head", v1.State)
	require.Nil(t, v1.ParentID)
	v2 := put(v1.ID)
	branch := put(v1.ID)
	require.Equal(t, "unsettled", branch.State)

	etag := liveETag(t, env, base, liveUserToken)
	var line liveSave
	call(http.MethodGet, base, liveUserToken, "", 200, &line)
	require.Equal(t, 3, line.VersionCount)
	require.Equal(t, v2.ID, line.Head.ID)
	require.Len(t, line.Unsettled, 1)
	for _, v := range []liveSaveVersion{*line.Head, line.Unsettled[0]} {
		require.Equal(t, "save_version", v.Object)
		require.Equal(t, v1.ID, *v.ParentID)
		require.Equal(t, "files-1", v.Fingerprint)
		require.Equal(t, "书房的电脑", v.DeviceName)
		require.Equal(t, "9799", v.Pack.ResourceID)
		require.Equal(t, "c5", *v.Pack.BuildID)
		require.Nil(t, v.Pack.PatchID)
		require.Equal(t, []int64{3, 2048, 5400}, []int64{int64(v.FileCount), v.SizeBytes, v.PlayedSeconds})
		require.Len(t, v.Blake3, 64)
		require.NotEmpty(t, v.CreatedAt)
		require.NotEmpty(t, v.CompletedAt)
	}

	choose := `{"version_id":"` + branch.ID + `"}`
	refused(http.MethodPut, base+"/head", choose, 428, problem.CodePreconditionRequired)
	put(v2.ID)
	status, _, raw := liveDoHeader(t, env, http.MethodPut, base+"/head", liveUserToken, choose, map[string]string{"If-Match": etag})
	require.Equal(t, 412, status, "the head moved after the player's screen was drawn: %s", raw)
	etag = liveETag(t, env, base, liveUserToken)
	status, _, raw = liveDoHeader(t, env, http.MethodPut, base+"/head", liveUserToken, choose, map[string]string{"If-Match": etag})
	require.Equal(t, 200, status, string(raw))
	require.NotEqual(t, etag, liveETag(t, env, base, liveUserToken))
	require.NoError(t, json.Unmarshal(raw, &line))
	require.Equal(t, branch.ID, line.Head.ID)
	require.Empty(t, line.Unsettled)

	var dl struct {
		Object, URL string
		ExpiresAt   time.Time `json:"expires_at"`
	}
	call(http.MethodGet, base+"/versions/"+v1.ID+"/download", liveUserToken, "", 200, &dl)
	require.Contains(t, dl.URL, "https://bytes.test/get/")
	require.WithinDuration(t, time.Now().Add(5*time.Minute), dl.ExpiresAt, time.Minute)
	call(http.MethodGet, base+"/versions/"+v1.ID+"/download", livePlainToken, "", 404, nil)

	var page struct {
		Items      []liveSaveVersion
		NextCursor *string `json:"next_cursor"`
		Total      *int64
	}
	call(http.MethodGet, base+"/versions?limit=3&include_total=true", liveUserToken, "", 200, &page)
	require.Len(t, page.Items, 3)
	require.EqualValues(t, 4, *page.Total)
	call(http.MethodGet, base+"/versions?limit=3&cursor="+*page.NextCursor, liveUserToken, "", 200, &page)
	require.Len(t, page.Items, 1)
	require.Equal(t, v1.ID, page.Items[0].ID)

	var lines struct {
		Items   []liveSave
		Missing []string
	}
	call(http.MethodGet, "/v2/me/saves?work_ids="+idstr(env.fx.Work)+",999999999", liveUserToken, "", 200, &lines)
	require.Len(t, lines.Items, 1)
	require.Equal(t, []string{"999999999"}, lines.Missing)
	call(http.MethodGet, "/v2/me/saves", liveUserToken, "", 200, &lines)
	require.Len(t, lines.Items, 1)

	big := strings.Replace(upload("", ""), "2048", "33554433", 1)
	refused(http.MethodPost, base+"/versions", big, 422, problem.CodeSaveTooLarge)
	refused(http.MethodPost, base+"/versions", strings.Replace(upload("", ""), "bbbb", "BBBB", 1), 422, problem.CodeValidationFailed)
	refused(http.MethodPost, "/v2/me/saves/999999999/versions", upload("", ""), 404, problem.CodeNotFound)
	refused(http.MethodDelete, base+"/versions/"+branch.ID, "", 409, problem.CodeSaveIsHead)
	call(http.MethodDelete, base+"/versions/"+v1.ID, liveUserToken, "", 204, nil)
	call(http.MethodDelete, base, liveUserToken, "", 204, nil)
	call(http.MethodDelete, base, liveUserToken, "", 204, nil)
	call(http.MethodGet, base, liveUserToken, "", 404, nil)
}

func TestSavesAreForFirstPartyApps(t *testing.T) {
	env := liveCatalog(t)
	unbound := contextWithUser(t.Context(), liveUID, "timer-app")
	thirdParty := context.WithValue(context.WithValue(unbound, ctxSite, "kungal"), ctxThirdParty, true)
	for name, ctx := range map[string]context.Context{"no site": unbound, "third party": thirdParty} {
		_, _, err := env.cat.GetSave(ctx, env.fx.Work)
		requireProblemStatus(t, err, 403, name)
		_, err = env.cat.CompleteSave(ctx, env.fx.Work, 1)
		requireProblemStatus(t, err, 403, name)
		_, err = env.cat.DownloadSave(ctx, env.fx.Work, 1)
		requireProblemStatus(t, err, 403, name)
		requireProblemStatus(t, env.cat.DeleteSave(ctx, env.fx.Work), 403, name)
	}
}
