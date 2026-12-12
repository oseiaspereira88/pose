package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, F07: start verifies that an existing path is the lane's
// registered worktree before any Git change, and a dirty lane that lacks
// upstream commits is a failure, not a success.
func TestFixesStartVerifiesTheLane(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	// Batch round 28, F17: a lane name Git rejects as a branch is refused
	// before anything is fetched.
	for _, bad := range []string{"a..b", "lane.lock", "lane."} {
		var refused publishLines
		if code := fixesStart(root, bad, "origin", &refused); code == 0 || !strings.Contains(strings.Join(refused.lines, "\n"), "valid Git branch") {
			t.Fatalf("F17: the lane name %q was accepted: %d %v", bad, code, refused.lines)
		}
	}
	// A plain directory where the lane would be.
	lane := fixesLanePath(root, "stray")
	if err := os.MkdirAll(lane, 0o755); err != nil {
		t.Fatal(err)
	}
	var lines publishLines
	if code := fixesStart(root, "stray", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "not a registered worktree") {
		t.Fatalf("F07: a stray directory was taken for the lane: %d %v", code, lines.lines)
	}
	// A real lane, dirty, while the remote moves on.
	if code := fixesStart(root, "fixes", "origin", &publishLines{}); code != 0 {
		t.Fatal("start")
	}
	real := fixesLanePath(root, "fixes")
	os.WriteFile(filepath.Join(real, "lib/wip.go"), []byte("package lib\n"), 0o644)
	other := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "clone", "-q", "-b", "main", remote, other).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	os.WriteFile(filepath.Join(other, "lib/up.go"), []byte("package lib\n"), 0o644)
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=o", "-c", "user.email=o@o", "commit", "-qm", "upstream"}, {"push", "-q", "origin", "HEAD:main"}} {
		if out, err := exec.Command("git", append([]string{"-C", other}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	var behind publishLines
	if code := fixesStart(root, "fixes", "origin", &behind); code == 0 || !strings.Contains(strings.Join(behind.lines, "\n"), "lacks 1 commit") {
		t.Fatalf("F07: a dirty lane behind the remote was reported up to date: %d %v", code, behind.lines)
	}
}

// Batch round 28, F08: the batch preflight resolves a typed local
// dependency as the close gate does, so an approval waiting for spec:<slug>
// is not closed before it.
func TestTheBatchPreflightReadsATypedLocalDependency(t *testing.T) {
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/specs/dep/spec.md", "---\nslug: dep\nstatus: in-progress\ncreated_at: 2026-12-12\n---\n\n# Spec: dep\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/top/spec.md", "---\nslug: top\nstatus: in-progress\ncreated_at: 2026-12-12\ndepends_on: [spec:dep, other:spec:far]\n---\n\n# Spec: top\n")
	waits := closeWaitsOn(root, "top")
	if len(waits) != 1 || !strings.HasPrefix(waits[0], "dep ") {
		t.Fatalf("F08: the typed local dependency was not read: %v", waits)
	}
}
