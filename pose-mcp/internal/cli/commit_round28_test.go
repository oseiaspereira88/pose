package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, F04, F05, F06, F12, F15: pose commit refuses, before it
// changes anything, a message that attributes on its own, a multiline log,
// a directory or a pattern, a path Git cannot add, and a spec with no
// ### Artifacts section; the spec and the index stay as they were.
func TestPoseCommitRefusesBeforeItChangesAnything(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	os.WriteFile(filepath.Join(root, "lib/[ab].go"), []byte("package lib\n"), 0o644)
	specPath := filepath.Join(root, ".pose/specs/alpha.md")
	before, _ := os.ReadFile(specPath)
	out := func(args ...string) string {
		raw, _ := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return strings.TrimSpace(string(raw))
	}
	head := out("rev-parse", "HEAD")
	for name, args := range map[string][]string{
		"F04 a POSE-Spec line in the message": {"-m", "feat: x\n\nPOSE-Spec: gamma", "lib/a.go"},
		"F15 a multiline log":                 {"-m", "feat: x", "--log", "one\n## Heading", "lib/a.go"},
		"F05 a directory":                     {"-m", "feat: x", "lib"},
		"F06 a path Git cannot add":           {"-m", "feat: x", "lib/a.go", "lib/missing.go"},
	} {
		var code int
		var said string
		inDir(t, root, func() { code, said = runPose(t, root, append([]string{"commit", "--spec", "alpha"}, args...)...) })
		if code == 0 {
			t.Fatalf("%s was committed: %s", name, said)
		}
		if now, _ := os.ReadFile(specPath); string(now) != string(before) {
			t.Fatalf("%s changed the spec before it was refused", name)
		}
		if staged := out("diff", "--cached", "--name-only"); staged != "" {
			t.Fatalf("%s left %q staged", name, staged)
		}
		if out("rev-parse", "HEAD") != head {
			t.Fatalf("%s moved HEAD", name)
		}
	}
	// F05: a name that is a pattern is one literal file, never lib/a.go;
	// since the artifact reader takes no pattern-like name as a claim, the
	// commit is refused before anything changes, not written with a claim
	// no reader parses (batch round 30, N11).
	var code int
	var said string
	headBefore := out("rev-parse", "HEAD")
	inDir(t, root, func() {
		code, said = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: literal", "lib/[ab].go")
	})
	if code == 0 || !strings.Contains(said, "would not read back") || out("rev-parse", "HEAD") != headBefore {
		t.Fatalf("N11: a pattern-like name was committed with an unreadable claim: %d %s", code, said)
	}
	if staged := out("diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("N11: the refusal left %q staged", staged)
	}
	// F12: a spec with no ### Artifacts section is refused before it changes.
	text, _ := os.ReadFile(specPath)
	stripped := strings.Replace(string(text), "\n### Artifacts\n", "\n### Notes\n", 1)
	os.WriteFile(specPath, []byte(stripped), 0o644)
	git("add", ".pose/specs/alpha.md")
	git("commit", "-q", "-m", "no artifacts", "-m", "POSE-Spec: alpha")
	inDir(t, root, func() { code, said = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: x", "lib/a.go") })
	if code == 0 || !strings.Contains(said, "no ### Artifacts section") {
		t.Fatalf("F12: a spec with no Artifacts section was committed: %d %s", code, said)
	}
}
