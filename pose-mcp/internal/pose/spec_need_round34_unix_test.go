//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 34, spec-need Read7: an untracked file that exists and cannot
// be read leaves its provider evidence unknown, said as incomplete, never
// taken for no provider.
func TestAnUnreadableUntrackedProviderIsSaid(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	root, _ := specNeedRepo(t)
	path := filepath.Join(root, "lib", "routes.go")
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("package lib\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o644) })
	need, err := Needs(Store{Root: root}).SpecNeedFor("tree", []string{"lib/routes.go"})
	if err != nil {
		t.Fatal(err)
	}
	for _, why := range need.Incomplete {
		if strings.Contains(why, "lib/routes.go") && strings.Contains(why, "provider evidence is unknown") {
			return
		}
	}
	t.Fatalf("Read7: an unreadable provider was taken for none: %+v", need.Incomplete)
}

// Batch round 34, spec-need Tag7: only a stable vX.Y.Z tag is a release.
func TestOnlyAStableSemanticTagIsARelease(t *testing.T) {
	for name, want := range map[string]bool{"v1.0.0": true, "v12.3.4": true, "v2.0": false, "v1": false, "v1.0.0-rc.1": false, "v01.0.0": false, "1.0.0": false} {
		if got := releaseTagName(name); got != want {
			t.Fatalf("Tag7: releaseTagName(%q) = %v", name, got)
		}
	}
}
