package service

import (
	"testing"
	"time"

	"api/internal/platform/settings/keys"
)

func TestDownloadTTLOnlyShortens(t *testing.T) {
	ceiling := time.Duration(keys.ArtifactPresignDownloadTTLSeconds.Get()) * time.Second
	for _, tc := range []struct{ asked, want time.Duration }{
		{0, ceiling},
		{5 * time.Minute, 5 * time.Minute},
		{ceiling + time.Hour, ceiling},
	} {
		if got := downloadTTL(tc.asked); got != tc.want {
			t.Errorf("downloadTTL(%v) = %v, want %v", tc.asked, got, tc.want)
		}
	}
}
