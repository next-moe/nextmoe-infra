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

	"api/internal/canon/contract"
	"api/internal/canon/ent"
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

const notTakenDown = `NOT EXISTS (SELECT 1 FROM canon.takedown t
	WHERE t.scope = 'asset' AND t.asset_hash = %s AND t.restored_at IS NULL)`

// Run hosts every cited cover that has no hosted copy and is not taken down,
// then pings every hosted copy a release still cites, so the image service
// keeps it; a copy nothing cites any more is left to the service's expiry.
func Run(ctx context.Context, client *ent.Client, pool Pool, images Images) (Result, error) {
	var res Result
	pending, err := column(ctx, client, `SELECT DISTINCT r.cover_image FROM canon.release r
		WHERE r.cover_image IS NOT NULL AND r.cover_image <> ''
		AND NOT EXISTS (SELECT 1 FROM canon.hosted_image h WHERE h.source_hash = r.cover_image)
		AND `+fmt.Sprintf(notTakenDown, "r.cover_image")+` ORDER BY 1`)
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
		if err := client.HostedImage.Create().SetSourceHash(h).SetImageHash(up.Hash).
			SetWidth(up.Width).SetHeight(up.Height).Exec(ctx); err != nil {
			return res, err
		}
		res.Hosted++
	}
	served, err := column(ctx, client, `SELECT DISTINCT h.image_hash FROM canon.hosted_image h
		WHERE EXISTS (SELECT 1 FROM canon.release r WHERE r.cover_image = h.source_hash)
		AND `+fmt.Sprintf(notTakenDown, "h.source_hash")+` ORDER BY 1`)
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

func column(ctx context.Context, client *ent.Client, q string) ([]string, error) {
	rows, err := client.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
