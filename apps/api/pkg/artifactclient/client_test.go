package artifactclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func serve(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New(Config{BaseURL: srv.URL + "/", ClientID: "id", ClientSecret: "secret"})
}

func answer(w http.ResponseWriter, status, code int, data any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "message": "m", "data": data})
}

func TestNewWithoutCredentialsIsNil(t *testing.T) {
	if New(Config{BaseURL: "http://x", ClientID: "id"}) != nil {
		t.Fatal("a client without a secret must be nil")
	}
}

func TestStartUploadIsPrivateAndSingle(t *testing.T) {
	expires := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if id, secret, _ := r.BasicAuth(); id != "id" || secret != "secret" {
			t.Errorf("basic auth = %q %q", id, secret)
		}
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/artifacts" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, public := body["public"]; public {
			t.Error("a save must never ask for a public artifact")
		}
		answer(w, 200, 0, map[string]any{"uuid": "u", "upload_url": "http://put", "expires_at": expires})
	})
	up, err := c.StartUpload(context.Background(), UploadRequest{Name: "a.zip", FileSize: 3})
	if err != nil || *up != (Upload{UUID: "u", URL: "http://put", ExpiresAt: expires}) {
		t.Fatalf("%+v %v", up, err)
	}

	multi := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		answer(w, 200, 0, map[string]any{"uuid": "u", "multipart": true, "expires_at": expires})
	})
	if _, err := multi.StartUpload(context.Background(), UploadRequest{Name: "a.zip", FileSize: 3}); !errors.Is(err, ErrMultipart) {
		t.Fatalf("multipart answer: %v", err)
	}
}

func TestDownloadAsksForAShortURL(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("ttl_seconds"); got != "300" {
			t.Errorf("ttl_seconds = %q", got)
		}
		answer(w, 200, 0, map[string]any{"url": "http://get", "expires_at": time.Now()})
	})
	dl, err := c.DownloadURL(context.Background(), "u", 5*time.Minute)
	if err != nil || dl.URL != "http://get" {
		t.Fatalf("%+v %v", dl, err)
	}
}

func TestErrorsAreTold(t *testing.T) {
	for _, tc := range []struct {
		status, code int
		want         error
	}{
		{409, 50011, ErrIncomplete},
		{400, 50015, ErrSizeMismatch},
		{404, 50001, ErrNotFound},
		{429, 50012, ErrQuotaExceeded},
	} {
		c := serve(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, tc.status, tc.code, nil) })
		if err := c.CompleteUpload(context.Background(), "u"); !errors.Is(err, tc.want) {
			t.Errorf("%d/%d = %v, want %v", tc.status, tc.code, err, tc.want)
		}
	}
	gone := serve(t, func(w http.ResponseWriter, _ *http.Request) { answer(w, 404, 50001, nil) })
	if err := gone.Delete(context.Background(), "u"); err != nil {
		t.Errorf("deleting what is gone = %v", err)
	}
	// A proxy's own 404 says nothing about the artifact.
	proxy := serve(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no route", 404) })
	if err := proxy.Delete(context.Background(), "u"); err == nil {
		t.Error("a 404 without the service's code must not count as deleted")
	}
}
