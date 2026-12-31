package artifactclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	apierrors "api/pkg/errors"
)

type Config struct {
	BaseURL      string
	ClientID     string
	ClientSecret string
	HTTPClient   *http.Client
}

type Client struct {
	cfg  Config
	http *http.Client
}

var (
	ErrNotFound      = errors.New("artifactclient: artifact not found")
	ErrIncomplete    = errors.New("artifactclient: the bytes have not arrived")
	ErrSizeMismatch  = errors.New("artifactclient: uploaded size differs from the declared size")
	ErrQuotaExceeded = errors.New("artifactclient: the client's daily quota is used up")
	ErrMultipart     = errors.New("artifactclient: the service answered a multipart upload")
)

type Error struct {
	Status  int
	Code    int
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("artifact service error: status=%d code=%d: %s", e.Status, e.Code, e.Message)
}

// New answers nil when the client has no credentials, so a caller can treat
// "not configured" as one state.
func New(cfg Config) *Client {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{cfg: cfg, http: hc}
}

type UploadRequest struct {
	Name        string `json:"name"`
	FileSize    int64  `json:"file_size"`
	MimeType    string `json:"mime_type,omitempty"`
	Checksum    string `json:"checksum,omitempty"`
	UploaderSub string `json:"uploader_sub,omitempty"`
}

type Upload struct {
	UUID      string
	URL       string
	ExpiresAt time.Time
}

// StartUpload starts a private upload small enough for one PUT.
func (c *Client) StartUpload(ctx context.Context, req UploadRequest) (*Upload, error) {
	var data struct {
		UUID      string    `json:"uuid"`
		Multipart bool      `json:"multipart"`
		UploadURL string    `json:"upload_url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := c.do(ctx, http.MethodPost, "", req, &data); err != nil {
		return nil, err
	}
	if data.Multipart || data.UploadURL == "" {
		return nil, ErrMultipart
	}
	return &Upload{UUID: data.UUID, URL: data.UploadURL, ExpiresAt: data.ExpiresAt}, nil
}

func (c *Client) CompleteUpload(ctx context.Context, uuid string) error {
	return c.do(ctx, http.MethodPost, "/"+url.PathEscape(uuid)+"/complete", struct{}{}, nil)
}

type Download struct {
	URL       string
	ExpiresAt time.Time
}

func (c *Client) DownloadURL(ctx context.Context, uuid string, ttl time.Duration) (*Download, error) {
	var data struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	path := "/" + url.PathEscape(uuid) + "/download?ttl_seconds=" + strconv.Itoa(int(ttl.Seconds()))
	if err := c.do(ctx, http.MethodGet, path, nil, &data); err != nil {
		return nil, err
	}
	return &Download{URL: data.URL, ExpiresAt: data.ExpiresAt}, nil
}

// Delete answers nil for an artifact that is already gone.
func (c *Client) Delete(ctx context.Context, uuid string) error {
	err := c.do(ctx, http.MethodDelete, "/"+url.PathEscape(uuid), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+"/api/v1/artifacts"+path, &body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("artifactclient: %w", err)
	}
	defer resp.Body.Close()
	var env struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&env)
	if resp.StatusCode >= 300 || env.Code != 0 {
		return classify(&Error{Status: resp.StatusCode, Code: env.Code, Message: env.Message})
	}
	if decodeErr != nil {
		return fmt.Errorf("artifactclient: decode %s %s: %w", method, path, decodeErr)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("artifactclient: decode %s %s: %w", method, path, err)
	}
	return nil
}

func classify(e *Error) error {
	switch {
	case e.Status == http.StatusNotFound && e.Code == apierrors.ErrArtifactNotFound:
		return fmt.Errorf("%w: %w", ErrNotFound, e)
	case e.Code == apierrors.ErrArtifactSizeMismatch:
		return fmt.Errorf("%w: %w", ErrSizeMismatch, e)
	case e.Code == apierrors.ErrArtifactQuotaExceeded:
		return fmt.Errorf("%w: %w", ErrQuotaExceeded, e)
	case e.Status == http.StatusConflict:
		return fmt.Errorf("%w: %w", ErrIncomplete, e)
	}
	return e
}
