package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 30, N12, N13 and N14: pose commit keeps a CRLF spec's endings,
// declares a claim inside ### Artifacts when a level-four heading follows
// it, and refuses a section that declares none.
func TestPoseCommitDeclaresClaimsTheReaderReads(t *testing.T) {
	commit := func(t *testing.T, edit func(string) string) (string, int, string) {
		t.Helper()
		root, git := suggestChangesRepo(t)
		withCommitIdentity(t, root)
		specPath := filepath.Join(root, ".pose/specs/alpha.md")
		raw, _ := os.ReadFile(specPath)
		os.WriteFile(specPath, []byte(edit(string(raw))), 0o644)
		git("add", ".pose/specs/alpha.md")
		git("commit", "-q", "-m", "shape", "-m", "POSE-Spec: alpha")
		os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
		var code int
		var said string
		inDir(t, root, func() { code, said = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: new", "lib/new.go") })
		after, _ := os.ReadFile(specPath)
		return string(after), code, said
	}
	t.Run("crlf", func(t *testing.T) {
		after, code, said := commit(t, func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") })
		if code != 0 || !strings.Contains(after, "- created: lib/new.go\r\n") || strings.Contains(strings.ReplaceAll(after, "\r\n", ""), "\n") {
			t.Fatalf("N12: a CRLF spec: %d %s %q", code, said, after)
		}
	})
	t.Run("level-four heading", func(t *testing.T) {
		after, code, said := commit(t, func(s string) string {
			return strings.Replace(s, "\n### Artifacts\n", "\n### Artifacts\n#### Notes\nprose\n", 1)
		})
		if code != 0 {
			t.Fatalf("N13: %d %s", code, said)
		}
		section := after[strings.Index(after, "### Artifacts"):]
		if i := strings.Index(section, "#### Notes"); i < 0 || !strings.Contains(section[:i], "- created: lib/new.go") {
			t.Fatalf("N13: the claim landed outside the section: %q", section)
		}
	})
	t.Run("none declaration", func(t *testing.T) {
		_, code, said := commit(t, func(s string) string {
			i := strings.Index(s, "\n### Artifacts\n") + len("\n### Artifacts\n")
			j := strings.Index(s[i:], "\n#")
			return s[:i] + "- none: analysis only\n" + s[i+j:]
		})
		if code == 0 || !strings.Contains(said, "would not read back") {
			t.Fatalf("N14: a file claim was added beside a none declaration: %d %s", code, said)
		}
	})
}
