package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func oldLeftover(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-200 * time.Hour)
	for _, p := range []string{filepath.Join(dir, "sub"), dir} {
		if err := os.Chtimes(p, then, then); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestCleanupListsThenApplies is R2 of pose-reclaims-its-own-leftovers: without
// --apply nothing is removed; with it, the collectable entries go, a recent
// one without owner stays, and so does a directory the engine did not name.
func TestCleanupListsThenApplies(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	old := oldLeftover(t, tmp, "pose-index-11")
	recent := filepath.Join(tmp, "pose-task-run-22")
	if err := os.Mkdir(recent, 0o700); err != nil {
		t.Fatal(err)
	}
	foreign := oldLeftover(t, tmp, "not-pose-33")

	run := func(args ...string) cleanupReport {
		t.Helper()
		var report cleanupReport
		inDir(t, root, func() {
			var out, errB bytes.Buffer
			if code := cmdCleanup(append(args, "--json"), &out, &errB); code != 0 {
				t.Fatalf("pose cleanup %v: exit %d: %s", args, code, errB.String())
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("gc json: %v: %s", err, out.String())
			}
		})
		return report
	}
	listed := run()
	if count, _ := listed.Scan.Collectable(); count != 1 || len(listed.Scan.Entries) != 2 {
		t.Fatalf("scan = %+v, want the old entry collectable and the recent one kept", listed.Scan.Entries)
	}
	if _, err := os.Lstat(old); err != nil {
		t.Fatalf("pose cleanup without --apply removed %s", old)
	}
	applied := run("--apply")
	if applied.Removed != 1 {
		t.Fatalf("removed = %d, want 1: %+v", applied.Removed, applied)
	}
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatalf("the collectable entry is still there: %v", err)
	}
	for _, kept := range []string{recent, foreign} {
		if _, err := os.Lstat(kept); err != nil {
			t.Fatalf("%s was removed: %v", kept, err)
		}
	}
}

// TestDoctorWarnsAboutLeftovers is R4: past the threshold, pose doctor
// warns and names pose cleanup --apply.
func TestDoctorWarnsAboutLeftovers(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	if level, _, _ := doctorLeftovers(root, localeEN); level != "ok" {
		t.Fatalf("an empty TMPDIR is %q, want ok", level)
	}
	for i := 0; i < doctorLeftoverWarnCount; i++ {
		oldLeftover(t, tmp, "pose-index-"+strings.Repeat("1", i+1))
	}
	level, message, hint := doctorLeftovers(root, localeEN)
	if level != "warn" || !strings.Contains(hint, "pose cleanup --apply") || !strings.Contains(message, "20 collectable") {
		t.Fatalf("doctor = %q %q %q, want a warning naming pose cleanup --apply", level, message, hint)
	}
}
