package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 28, ISB12TraceGap: the populated production collector forwards
// the bypass. With a commit's patch made unreadable, pose index reuses the
// published digest without reading it, and pose index --no-reuse reads it
// and cannot.
func TestThePopulatedCollectorForwardsTheBypass(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "new-spec", "alpha"); code != 0 {
		t.Fatalf("new-spec: %d %s", code, out)
	}
	matches, _ := filepath.Glob(filepath.Join(posemodel.InstancePath(root, "specs"), "*alpha*"))
	if len(matches) != 1 {
		t.Fatalf("spec not found: %v", matches)
	}
	specPath := matches[0]
	if info, _ := os.Stat(specPath); info != nil && info.IsDir() {
		specPath = filepath.Join(specPath, "spec.md")
	}
	raw, _ := os.ReadFile(specPath)
	if err := os.WriteFile(specPath, []byte(strings.Replace(string(raw), "### Artifacts\n", "### Artifacts\n- created: src/alpha.txt\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "src"), 0o755)
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("one\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("two\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "untagged edit")
	blob, err := gitOutputBounded(root, 4096, "rev-parse", "HEAD~2:src/alpha.txt")
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(blob))
	if err := os.Remove(filepath.Join(root, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Skipf("the blob is not loose: %v", err)
	}
	if guard, safe := patchReuseState(nil, root); !safe {
		t.Skipf("reuse is not safe here: %s", guard)
	}
	alpha := func() string {
		var b strings.Builder
		for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
			if set.Spec == "alpha" {
				b.WriteString(set.ID + " " + set.DiffDigest + " " + set.DiffRendering + "\n")
			}
		}
		return b.String()
	}
	before := alpha()
	if before == "" {
		t.Skip("the index published no trailer set for alpha")
	}
	if code, out := runPose(t, root, "index"); code != 0 || alpha() != before {
		t.Fatalf("ISB12TraceGap: pose index read a patch it could reuse: %d %q %.1500s", code, alpha(), out)
	}
	// A forced rebuild must read the broken patch and fail atomically.
	// The last published generation must remain readable and unchanged.
	generation := func() string {
		t.Helper()
		data, err := os.ReadFile(posemodel.InstancePath(root, "indexes/generation.json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	previous := generation()
	code, out := runPose(t, root, "index", "--no-reuse")
	if generation() != previous {
		t.Fatal("ISB12TraceGap: failed rebuild changed the generation descriptor")
	}
	if code == 0 || !strings.Contains(out, "patch stream failed") || !strings.Contains(out, "spec alpha") || alpha() != before {
		t.Fatalf("ISB12TraceGap: expected a patch failure with the previous publication intact: %d %.1500s", code, out)
	}
}
