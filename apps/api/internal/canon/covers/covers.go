// Package covers copies the cover bytes canon cites (release.cover_image) from
// the pool to the image service and keeps the hosted copies referenced.
package covers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"time"

	"api/internal/canon/contract"
	"api/internal/canon/store"
	"api/pkg/imageclient"
)

const (
	preset      = "catalog_cover"
	uploaderSub = "system:canon-covers"
	pingBatch   = 1000
)

type Pool interface {
	Asset(ctx context.Context, hash string) (contract.Asset, error)
}

type Images interface {
	UploadWithSub(ctx context.Context, r io.Reader, filename, presetName, uploaderSub string) (*imageclient.UploadResult, error)
	ReferencePing(ctx context.Context, hashes []string) (*imageclient.ReferencePingResult, error)
}

type Result struct {
	Hosted int
	Failed int
	Pinged int
}

// Run hosts every cited cover that has no hosted copy and is not taken down,
// then pings every hosted copy a release still cites, so the image service
// keeps it; a copy nothing cites any more is left to the service's expiry.
func Run(ctx context.Context, db store.DBTX, pool Pool, images Images) (Result, error) {
	var res Result
	st := store.New(db)
	pending, err := st.CoversToHost(ctx)
	if err != nil {
		return res, err
	}
	for _, h := range pending {
		up, err := host(ctx, pool, images, h)
		if errors.Is(err, imageclient.ErrQuotaExceeded) || errors.Is(err, context.Canceled) {
			return res, err
		}
		if err != nil {
			res.Failed++
			slog.Warn("covers: not hosted", "hash", h, "error", err)
			continue
		}
		if err := st.InsertHostedImage(ctx, store.InsertHostedImageParams{SourceHash: h, ImageHash: up.Hash,
			Width: up.Width, Height: up.Height, CreatedAt: time.Now()}); err != nil {
			return res, err
		}
		res.Hosted++
	}
	served, err := st.ServedCovers(ctx)
	if err != nil {
		return res, err
	}
	for i := 0; i < len(served); i += pingBatch {
		b := served[i:min(i+pingBatch, len(served))]
		if _, err := images.ReferencePing(ctx, b); err != nil {
			return res, err
		}
		res.Pinged += len(b)
	}
	return res, nil
}

var extensions = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/avif": ".avif"}

func host(ctx context.Context, pool Pool, images Images, h string) (*imageclient.UploadResult, error) {
	a, err := pool.Asset(ctx, h)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(a.Data)
	if hex.EncodeToString(sum[:]) != h {
		return nil, fmt.Errorf("pool bytes do not hash to %s", h)
	}
	ct, _, _ := mime.ParseMediaType(a.ContentType)
	ext, ok := extensions[ct]
	if !ok {
		return nil, fmt.Errorf("not a cover image type: %q", a.ContentType)
	}
	return images.UploadWithSub(ctx, bytes.NewReader(a.Data), h+ext, preset, uploaderSub)
}
