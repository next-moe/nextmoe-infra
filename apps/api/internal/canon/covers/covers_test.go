package covers_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"api/internal/canon/canontest"
	"api/internal/canon/commit"
	"api/internal/canon/contract"
	"api/internal/canon/covers"
	"api/internal/canon/ent/hostedimage"
	"api/internal/canon/registry"
	"api/internal/canon/takedown"
	"api/pkg/imageclient"
)

type images struct {
	uploaded []string
	pinged   []string
}

func (im *images) UploadWithSub(_ context.Context, r io.Reader, filename, _, _ string) (*imageclient.UploadResult, error) {
	io.Copy(io.Discard, r)
	im.uploaded = append(im.uploaded, filename)
	return &imageclient.UploadResult{Hash: "hosted-" + filename[:16], Width: 600, Height: 850}, nil
}

func (im *images) ReferencePing(_ context.Context, hashes []string) (*imageclient.ReferencePingResult, error) {
	im.pinged = append(im.pinged, hashes...)
	return &imageclient.ReferencePingResult{}, nil
}

func cover(t *testing.T, client commitClient, data []byte) (hash string, release int64) {
	t.Helper()
	sum := sha256.Sum256(data)
	hash = hex.EncodeToString(sum[:])
	raw, _ := json.Marshal(hash)
	ev := []commit.EvidenceRef{{Snapshot: "s", LineFrom: 1, LineTo: 1}}
	res, err := client.Apply(context.Background(), commit.Changeset{Actor: commit.Actor{Kind: commit.ActorAgent, Key: "program:ln-pilot"}, Changes: []commit.Change{
		{Ref: "r", Entity: "release", Values: map[string]commit.Value{
			"lang":        {Raw: json.RawMessage(`"ja"`), Tier: registry.TierOfficial, Evidence: ev},
			"format":      {Raw: json.RawMessage(`"paperback"`), Tier: registry.TierOfficial, Evidence: ev},
			"cover_image": {Raw: raw, Tier: registry.TierOfficial, Evidence: ev},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return hash, res.IDs["r"]
}

type commitClient interface {
	Apply(context.Context, commit.Changeset) (commit.Result, error)
}

func TestCoversAreHostedOnceAndKeptReferenced(t *testing.T) {
	client, _ := canontest.Client(t)
	ctx := context.Background()
	cs := commit.New(client)
	pool := canontest.NewPool()

	good := []byte("jpeg " + canontest.ISBN())
	goodHash, _ := cover(t, cs, good)
	pool.Assets[goodHash] = contract.Asset{Hash: goodHash, ContentType: "image/jpeg", Data: good}

	page := []byte("html " + canontest.ISBN())
	pageHash, _ := cover(t, cs, page)
	pool.Assets[pageHash] = contract.Asset{Hash: pageHash, ContentType: "text/html", Data: page}

	gone := []byte("png " + canontest.ISBN())
	goneHash, goneRelease := cover(t, cs, gone)
	pool.Assets[goneHash] = contract.Asset{Hash: goneHash, ContentType: "image/png", Data: gone}
	if _, err := takedown.Take(ctx, client, takedown.Notice{NoticeID: "trust:" + goneHash[:8], Scope: "asset", Entity: "release",
		EntityID: goneRelease, Asset: goneHash, Reason: "rights holder request", By: "user:1"}); err != nil {
		t.Fatal(err)
	}

	im := &images{}
	if _, err := covers.Run(ctx, client, pool, im); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(im.uploaded, goodHash+".jpg") {
		t.Errorf("the cover was not uploaded: %v", im.uploaded)
	}
	for _, f := range im.uploaded {
		if strings.HasPrefix(f, pageHash) || strings.HasPrefix(f, goneHash) {
			t.Errorf("uploaded %s", f)
		}
	}
	h, err := client.HostedImage.Query().Where(hostedimage.SourceHash(goodHash)).Only(ctx)
	if err != nil || h.ImageHash != "hosted-"+goodHash[:16] || h.Width != 600 || h.Height != 850 {
		t.Fatalf("hosted row %+v %v", h, err)
	}
	if !slices.Contains(im.pinged, h.ImageHash) {
		t.Errorf("hosted cover not pinged: %v", im.pinged)
	}

	again := &images{}
	if _, err := covers.Run(ctx, client, pool, again); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(again.uploaded, goodHash+".jpg") || !slices.Contains(again.pinged, h.ImageHash) {
		t.Errorf("second run uploaded %v, pinged %v", again.uploaded, again.pinged)
	}
}
