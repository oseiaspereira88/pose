//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, Round7-consumer-coverage: the verdict cache neither reads
// nor publishes through a cache directory swapped between its check and its
// use (spec pose-instance-io-is-bound-to-the-checked-object R4).
func TestTheVerdictCacheRefusesASwappedDirectory(t *testing.T) {
	isolateCloseoutVerdictKey(t)
	root := t.TempDir()
	item := pose.ReadClosureItem{Kind: "file", Path: "/x", Digest: "d1"}
	cache := loadCloseoutVerdictCache(root, "ctx")
	cache.record("spec:a", pose.ReadClosure{Items: []pose.ReadClosureItem{item}}, time.Now())
	if msg := cache.save(root); msg != "" {
		t.Fatalf("control: %s", msg)
	}
	cacheDir := filepath.Dir(closeoutVerdictCachePath(root))
	parent, comp := filepath.Dir(cacheDir), filepath.Base(cacheDir)
	swap := func(target string) {
		done := false
		t.Cleanup(pose.InterleaveInstanceDirCheck(func(c string) {
			if c != comp || done {
				return
			}
			done = true
			os.Rename(cacheDir, cacheDir+".moved")
			os.Symlink(target, cacheDir)
		}))
	}
	// A copy with the same authenticated record, so the swap names another
	// object: a link to the checked directory itself is that directory.
	copyDir := filepath.Join(parent, "copy")
	os.MkdirAll(copyDir, 0o755)
	raw, err := os.ReadFile(closeoutVerdictCachePath(root))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(copyDir, filepath.Base(closeoutVerdictCachePath(root))), raw, 0o600)
	swap("copy")
	if loaded := loadCloseoutVerdictCache(root, "ctx"); len(loaded.Scopes) != 0 {
		t.Fatal("R4: a record was reused through a cache directory swapped after its check")
	}
	// Restore the directory, then swap it during the publication.
	os.Remove(cacheDir)
	os.Rename(cacheDir+".moved", cacheDir)
	elsewhere := filepath.Join(parent, "elsewhere")
	os.MkdirAll(elsewhere, 0o755)
	swap("elsewhere")
	msg := cache.save(root)
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("R4: the publication followed the swapped directory: %v", entries)
	}
	if !strings.HasPrefix(msg, "no record kept") {
		t.Fatalf("R4: a publication through a swapped directory reported success: %q", msg)
	}
}
