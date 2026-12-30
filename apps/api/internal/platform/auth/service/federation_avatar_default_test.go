package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api/pkg/imageclient"
)

func filledImage(size int, c color.Color) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return img
}

func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
}

func nameTile(bg color.Color) *image.RGBA {
	img := filledImage(96, bg)
	fillRect(img, 34, 30, 40, 66, color.White)
	fillRect(img, 56, 30, 62, 66, color.White)
	fillRect(img, 40, 45, 56, 51, color.White)
	return img
}

func identicon(cells [5]string, ink color.Color) *image.RGBA {
	img := filledImage(420, color.RGBA{240, 240, 240, 255})
	for y, row := range cells {
		for x, c := range row {
			if c == '#' {
				fillRect(img, 35+70*x, 35+70*y, 105+70*x, 105+70*y, ink)
			}
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestIsGeneratedAvatar(t *testing.T) {
	teal := color.RGBA{0, 137, 123, 255}
	ink := color.RGBA{120, 70, 210, 255}
	symmetric := [5]string{"#.#.#", ".###.", "#...#", "##.##", ".#.#."}

	drawing := nameTile(teal)
	fillRect(drawing, 34, 30, 62, 66, color.RGBA{230, 40, 40, 255})
	framed := nameTile(teal)
	fillRect(framed, 0, 0, 96, 12, color.White)
	smiley := filledImage(96, color.White)
	fillRect(smiley, 20, 44, 28, 52, color.Black)
	fillRect(smiley, 68, 44, 76, 52, color.Black)
	wide := image.NewRGBA(image.Rect(0, 0, 192, 96))
	draw.Draw(wide, wide.Bounds(), image.NewUniform(teal), image.Point{}, draw.Src)
	fillRect(wide, 80, 30, 90, 66, color.White)

	cases := []struct {
		name string
		body []byte
		want bool
	}{
		{"google name tile", pngBytes(t, nameTile(teal)), true},
		{"google name tile as jpeg", jpegBytes(t, nameTile(teal)), true},
		{"github identicon", pngBytes(t, identicon(symmetric, ink)), true},
		{"white shape on a colour google does not use", pngBytes(t, nameTile(color.RGBA{20, 20, 20, 255})), false},
		{"a blank palette colour", pngBytes(t, filledImage(96, teal)), false},
		{"a second colour on a palette colour", pngBytes(t, drawing), false},
		{"ink in the margin", pngBytes(t, framed), false},
		{"lopsided blocks", pngBytes(t, identicon([5]string{"##...", ".###.", "#...#", "##.##", ".#.#."}, ink)), false},
		{"blank paper", pngBytes(t, filledImage(420, color.RGBA{240, 240, 240, 255})), false},
		{"a face drawn on white", pngBytes(t, smiley), false},
		{"not square", pngBytes(t, wide), false},
		{"not an image", []byte("<svg/>"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isGeneratedAvatar(tc.body); got != tc.want {
				t.Fatalf("isGeneratedAvatar = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAdoptUpstreamAvatar(t *testing.T) {
	photo := filledImage(96, color.RGBA{200, 180, 160, 255})
	fillRect(photo, 10, 10, 80, 50, color.RGBA{40, 90, 30, 255})
	ownHash := strings.Repeat("ab", 32)
	sharedHash := strings.Repeat("cd", 32)

	cases := []struct {
		name    string
		picture image.Image
		hash    string
		holders int
		uploads int
		adopted bool
	}{
		{"own picture", photo, ownHash, 0, 1, true},
		{"own picture a few others also use", photo, sharedHash, sharedAvatarUsers - 1, 1, true},
		{"google name tile", nameTile(color.RGBA{0, 137, 123, 255}), ownHash, 0, 0, false},
		{"known provider default", photo, providerDefaultHashes[0], 0, 1, false},
		{"picture many accounts hold", photo, sharedHash, sharedAvatarUsers, 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newFedHarness(t)
			ctx := context.Background()

			upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(pngBytes(t, tc.picture))
			}))
			defer upstream.Close()
			defer swapAvatarHTTP(t, upstream.Client())()

			uploads := 0
			store := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				uploads++
				_, _ = io.Copy(io.Discard, r.Body)
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"hash": tc.hash}})
			}))
			defer store.Close()
			h.svc.WithImageClient(imageclient.New(imageclient.Config{BaseURL: store.URL}))

			for range tc.holders {
				other := h.createUser(t, uniq("holder"), uniq("holder")+"@example.com", false)
				if err := h.users.UpdateProfile(ctx, other.UUID, map[string]any{"avatar_image_hash": tc.hash}); err != nil {
					t.Fatal(err)
				}
			}
			user := h.createUser(t, uniq("fresh"), uniq("fresh")+"@example.com", false)

			h.svc.adoptUpstreamAvatar(ctx, user, "google", upstream.URL)

			saved, err := h.users.FindByID(ctx, user.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := saved.AvatarImageHash != nil && *saved.AvatarImageHash == tc.hash; got != tc.adopted {
				t.Fatalf("adopted = %v, want %v", got, tc.adopted)
			}
			if !tc.adopted && saved.AvatarImageHash != nil {
				t.Fatalf("avatar_image_hash = %q, want none", *saved.AvatarImageHash)
			}
			if uploads != tc.uploads {
				t.Fatalf("uploads = %d, want %d", uploads, tc.uploads)
			}
		})
	}
}
