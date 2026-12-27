package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 30, Origin14: a trailer set read fresh while a local
// configuration shapes git show (diff.default.binary) is published without a
// rendering, so the run after the configuration is gone reads it again and
// publishes what --no-reuse publishes, instead of reusing the shaped digest.
func TestAFreshDigestReadUnderAnUnsafeRenderingIsNotReused(t *testing.T) {
	root, _ := installFreshInstance(t)
	localPatchAttributes(t, root)
	withCommitIdentity(t, root)
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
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
	os.WriteFile(filepath.Join(root, "src", "alpha.txt"), []byte("one\ntwo\nthree\n"), 0o644)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "alpha", "-m", "POSE-Spec: alpha")
	alpha := func() posemodel.ChangeSet {
		for _, set := range publishedChangeSetsUnconditionalIn(nil, root) {
			if set.Spec == "alpha" && len(set.Commits) > 0 {
				return set
			}
		}
		return posemodel.ChangeSet{}
	}
	groupGit(t, root, "config", "diff.default.binary", "true")
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	shaped := alpha()
	if shaped.ID == "" {
		t.Fatal("fixture: the index published no trailer set for alpha")
	}
	if knownPatchRendering(shaped.DiffRendering) {
		t.Fatalf("Origin14: a digest read under diff.default.binary was published as reusable (%q)", shaped.DiffRendering)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index")
	groupGit(t, root, "config", "--unset", "diff.default.binary")
	if guard, safe := patchReuseState(nil, root); !safe {
		t.Skipf("reuse is not safe here: %s", guard)
	}
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	reused := alpha()
	if code, out := runPose(t, root, "index", "--no-reuse"); code != 0 {
		t.Fatalf("index --no-reuse: %d %s", code, out)
	}
	fresh := alpha()
	if reused.DiffDigest != fresh.DiffDigest || reused.ID != fresh.ID || !knownPatchRendering(fresh.DiffRendering) {
		t.Fatalf("Origin14: the run after the configuration went reused the shaped digest: reuse %s %s, no-reuse %s %s", reused.ID, reused.DiffDigest, fresh.ID, fresh.DiffDigest)
	}
}
