package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-instance-cache-family R3, R4 (batch review F3, F5): deleting the
// instance cache changes no index output and no check verdict, and the
// extensions lock is read where the instance's layout keeps it.
func TestDeletingTheCacheChangesNoIndexOrCheck(t *testing.T) {
	root, _ := installFreshInstance(t)
	// Until batch round 14 a settings lock kept the cache non-empty here;
	// the writer locks now live outside the cache (N3), and no run of this
	// fixture writes to the cache, so this journey proves only that deleting
	// the cache changes no output. A warm hit is proved by the patch digest
	// cache's own tests; a journey that proves one is a follow-up (N4).
	// Every published index file except the generation bookkeeping, and the
	// structured check result without its timings (batch review round 3,
	// cache-journey-false-pass).
	published := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		dir := posemodel.InstancePath(root, "indexes")
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(dir, p)
			if d.IsDir() && rel == "generations" {
				return filepath.SkipDir
			}
			if d.IsDir() || rel == "generation.json" {
				return nil
			}
			raw, _ := os.ReadFile(p)
			out[filepath.ToSlash(rel)] = string(raw)
			return nil
		})
		return out
	}
	// The check's worker count follows the memory available at each run
	// (spec pose-check-workers-fit-memory); fixed here, the three runs
	// compare only what the cache could change.
	t.Setenv("POSE_CHECK_WORKERS", "4")
	run := func() (map[string]string, string) {
		t.Helper()
		var out, errOut bytes.Buffer
		var code int
		inDir(t, root, func() { code = Main([]string{"index"}, &out, &errOut) })
		if code != 0 {
			t.Fatalf("index: %d %s%s", code, out.String(), errOut.String())
		}
		_, check := runPose(t, root, "check", "--strict", "--json")
		var doc map[string]any
		if err := json.Unmarshal([]byte(check), &doc); err != nil {
			t.Fatalf("check --json: %v %s", err, check)
		}
		delete(doc, "timings")
		delete(doc, "duration_ms")
		normalized, _ := json.Marshal(doc)
		return published(), string(normalized)
	}
	before, beforeCheck := run()
	// The second run reads what the first left in the cache.
	cached, cachedCheck := run()
	if err := os.RemoveAll(posemodel.InstancePath(root, "cache")); err != nil {
		t.Fatal(err)
	}
	after, afterCheck := run()
	if !reflect.DeepEqual(before, cached) || !reflect.DeepEqual(before, after) || beforeCheck != cachedCheck || beforeCheck != afterCheck {
		t.Fatalf("the cache changed the published index or the check:\n%s\n%s\n%s", beforeCheck, cachedCheck, afterCheck)
	}
	if got, want := extensionLockPath(root), posemodel.InstancePath(root, "indexes/extensions.lock.json"); got != want {
		t.Fatalf("the extensions lock is read at %s, the layout keeps it at %s", got, want)
	}
}
