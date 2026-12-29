package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Self-service applications hold a client secret, so a service face that calls
// VerifySecret instead of VerifyServiceSecret opens to every third party.
// auth/service is the token endpoint, where they do belong.
func TestServiceFacesUseTheServiceSecret(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{
		"internal/platform/auth/service/oauth_service.go": true,
		"internal/platform/site/model/oauth_client.go":    true,
	}
	seen := 0
	for _, dir := range []string{"internal", "cmd", "pkg"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !strings.Contains(string(src), ".VerifySecret(") {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			if allowed[filepath.ToSlash(rel)] {
				seen++
				return nil
			}
			t.Errorf("%s calls VerifySecret; a service face must call VerifyServiceSecret", rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen != len(allowed) {
		t.Errorf("found VerifySecret in %d of %d allowed files; update the list", seen, len(allowed))
	}
}
