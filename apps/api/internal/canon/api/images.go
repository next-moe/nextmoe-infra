package api

import (
	"context"

	"api/internal/canon/ent/hostedimage"
	enttakedown "api/internal/canon/ent/takedown"
	"api/pkg/imageclient"
)

type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func (a *API) hosted(ctx context.Context, hashes []string) (map[string]*Image, error) {
	out := map[string]*Image{}
	if len(hashes) == 0 || a.imageCDN == "" {
		return out, nil
	}
	hs, err := a.client.HostedImage.Query().Where(hostedimage.SourceHashIn(hashes...)).All(ctx)
	if err != nil {
		return nil, err
	}
	taken, err := a.client.Takedown.Query().Where(enttakedown.Scope("asset"), enttakedown.AssetHashIn(hashes...),
		enttakedown.RestoredAtIsNil()).All(ctx)
	if err != nil {
		return nil, err
	}
	gone := map[string]bool{}
	for _, t := range taken {
		gone[t.AssetHash] = true
	}
	for _, h := range hs {
		if !gone[h.SourceHash] {
			out[h.SourceHash] = &Image{URL: imageclient.MainURL(a.imageCDN, h.ImageHash, "webp"), Width: h.Width, Height: h.Height}
		}
	}
	return out, nil
}
