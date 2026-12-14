package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 36, operator Tail9: a step whose kept tail starts just after
// a URL's scheme shows no credentials.
func TestATailCutAfterASchemeShowsNoCredentials(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	pad := strings.Repeat("x", publishTailBytes-len("user:secret@host/repo")-1)
	_, out := publishRunner(t.TempDir(), nil, "sh", "-c", `printf 'https://user:secret@host/repo %s\n' "$0"`, pad)
	if text := publishFailureText("build", 1, out); strings.Contains(text, "secret") {
		t.Fatalf("Tail9: a cut URL kept its credentials: %q", text[:200])
	}
}

// Batch round 36, operator Trailer9: a cleanup that strips lines starting
// with the comment character keeps the trailer of a pose commit.
func TestACommentCharDoesNotDropTheTrailer(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	git("config", "commit.cleanup", "strip")
	git("config", "core.commentChar", "P")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: the reader", "lib/a.go")
	})
	if code != 0 {
		t.Fatalf("commit: %d %s", code, out)
	}
	// POSE reads its trailer lines itself, not through Git's trailer
	// parser, which skips comment-character lines.
	msg, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%B").Output()
	if !strings.Contains(string(msg), "\nPOSE-Spec: alpha\n") {
		t.Fatalf("Trailer9: the trailer was dropped: %q", msg)
	}
}

// Batch round 36, operator Index9: an index file the step removed, then
// recreated before it is staged, does not enter the index commit.
func TestARecreatedIndexRemovalIsNotCommitted(t *testing.T) {
	project, _ := publishFixture(t, false, func(name, dir, p string) (int, string) {
		if name == "index" {
			os.Remove(filepath.Join(p, ".pose/indexes/spec-graph.json"))
		}
		return 0, "ok"
	})
	betweenIndexInventoryAndAdd = func(root string) {
		os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"forged\":true}\n"), 0o644)
	}
	t.Cleanup(func() { betweenIndexInventoryAndAdd = nil })
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "recreated after the index removed it") {
		t.Fatalf("Index9: a recreated removal was committed: %d %v", code, lines.lines)
	}
}

// Batch round 36, operator Wait9: the batch preflight waits on an open
// local roadmap and an unmet milestone, resolved through their members.
func TestTheBatchPreflightWaitsOnAnOpenRoadmap(t *testing.T) {
	root := t.TempDir()
	writeCloseoutCLIFile(t, root, ".pose/specs/pending/spec.md", "---\nslug: pending\nstatus: in-progress\ncreated_at: 2026-12-12\n---\n\n# Spec: pending\n")
	writeCloseoutCLIFile(t, root, ".pose/roadmaps/serie.md", "---\nslug: serie\nstatus: active\n---\n\n# Roadmap: serie\n\n## Milestone: m2\n- after:\n- specs: pending\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/top/spec.md", "---\nslug: top\nstatus: in-progress\ncreated_at: 2026-12-12\ndepends_on: [roadmap:serie, milestone:serie/m2]\n---\n\n# Spec: top\n")
	waits := strings.Join(closeWaitsOn(root, "top"), "\n")
	if !strings.Contains(waits, "roadmap:serie") || !strings.Contains(waits, "milestone:serie/m2") {
		t.Fatalf("Wait9: an open roadmap or milestone was not waited on: %q", waits)
	}
}

// Batch round 36, operator Last9: a long progress line before a short fatal
// line keeps the fatal line in the bounded diagnostic.
func TestALongProgressLineKeepsTheFatalLine(t *testing.T) {
	out := strings.Repeat("p", 5<<10) + "\nfatal: the push was rejected\n"
	if text := publishFailureText("push", 1, out); !strings.Contains(text, "fatal: the push was rejected") || len(text) > gitDiagnosticMaxBytes+200 {
		t.Fatalf("Last9: the fatal line was cut: %d bytes, %q", len(text), text[len(text)-80:])
	}
}

// Batch round 37, operator Rollback10: a commit-msg hook that removes the
// trailer leaves a commit; the command fails without restoring the spec or
// the index over what the commit recorded.
func TestAHookThatDropsTheTrailerKeepsTheCommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell hook")
	}
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nsed -i '/^POSE-Spec:/d' \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: the reader", "--log", "the reader streams", "lib/a.go")
	})
	if code == 0 || !strings.Contains(out, "commit was made") {
		t.Fatalf("Rollback10: a dropped trailer was not reported: %d %s", code, out)
	}
	if status, _ := exec.Command("git", "-C", root, "status", "--porcelain", "--", "lib/a.go", ".pose/specs/alpha.md").Output(); len(strings.TrimSpace(string(status))) != 0 {
		t.Fatalf("Rollback10: the committed state was reversed: %q", status)
	}
	_ = git
}
