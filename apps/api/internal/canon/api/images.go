package api

import (
	"context"
	"slices"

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
	hs, err := a.st.HostedImages(ctx, hashes)
	if err != nil {
		return nil, err
	}
	taken, err := a.st.TakenDownAssets(ctx, hashes)
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		if !slices.Contains(taken, h.SourceHash) {
			out[h.SourceHash] = &Image{URL: imageclient.MainURL(a.imageCDN, h.ImageHash, "webp"), Width: h.Width, Height: h.Height}
		}
	}
	return out, nil
}
