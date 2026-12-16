package main

import (
	"context"
	"errors"
	"log/slog"

	"api/internal/canon/covers"
	"api/internal/canon/ent"
	"api/internal/canon/fanin"
	"api/pkg/config"
	"api/pkg/imageclient"
)

func runCovers(ctx context.Context, client *ent.Client) error {
	base, token := config.Env("KUN_CANON_POOL_URL", ""), config.Env("KUN_CANON_POOL_TOKEN", "")
	id, secret := config.Env("KUN_CATALOG_IMAGE_CLIENT_ID", ""), config.Env("KUN_CATALOG_IMAGE_CLIENT_SECRET", "")
	if base == "" || token == "" || id == "" || secret == "" {
		return errors.New("covers needs KUN_CANON_POOL_URL, KUN_CANON_POOL_TOKEN, KUN_CATALOG_IMAGE_CLIENT_ID and KUN_CATALOG_IMAGE_CLIENT_SECRET")
	}
	images := imageclient.New(imageclient.Config{
		BaseURL:      config.Env("KUN_CATALOG_IMAGE_CLIENT_BASE_URL", config.Env("KUN_IMAGE_CLIENT_BASE_URL", "http://127.0.0.1:9278")),
		ClientID:     id,
		ClientSecret: secret,
	})
	res, err := covers.Run(ctx, client, fanin.NewHTTPPool(base, token), images)
	slog.Info("covers", "hosted", res.Hosted, "failed", res.Failed, "pinged", res.Pinged)
	return err
}
