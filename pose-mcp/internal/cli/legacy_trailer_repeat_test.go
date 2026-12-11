package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 27, N11DuplicateTrailers: a commit that repeats a spec's
// trailer is in its list twice and is streamed twice, as the per-spec path
// computed the recorded digest.
func TestTheLegacyComparisonKeepsARepeatedTrailer(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "a.txt")
	git("commit", "-q", "-m", "a\n\nPOSE-Spec: x\nPOSE-Spec: x")
	sha := git("rev-parse", "HEAD")
	files := posemodel.NativeFiles()
	repeated, err := legacyTrailerPatchDigest(files, root, []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"x", "x"}}}, "x")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := legacyTrailerPatchDigest(files, root, []posemodel.SpecTrailerLogEntry{{SHA: sha, Specs: []string{"x"}}, {SHA: sha, Specs: []string{"x"}}}, "x")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(repeated, twice) {
		t.Fatal("N11DuplicateTrailers: a repeated trailer was streamed once")
	}
}
