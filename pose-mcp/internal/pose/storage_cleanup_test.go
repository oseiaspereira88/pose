package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageCleanupConfined(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	p := storageFixture(t, root, "reports/2020-01-01-a.md", "report")
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	now := time.Now()
	plan := func(sel string) (CleanupPlan, error) { return PlanStorageCleanup(t.Context(), root, sel, now) }
	sel := ".pose/reports/2020-01-01-a.md"
	a, err := plan(sel)
	if err != nil || a.Action != "archive" || a.Recovered != 0 {
		t.Fatal(a, err)
	}
	if err := os.WriteFile(p, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := plan(sel); err != nil || b.Digest == a.Digest {
		t.Fatal("stale plan", b, err)
	}
	for _, bad := range []string{"../outside.md", ".pose/review-private/x.md", ".pose/knowledge/../reports/x.md"} {
		if _, err := plan(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(filepath.Dir(p), "archive")); err != nil {
		t.Fatal(err)
	}
	if b, err := plan(sel); err == nil && b.Action == "archive" {
		t.Fatal("linked archive")
	}
}
