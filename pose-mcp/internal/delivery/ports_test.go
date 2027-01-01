package delivery_test

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

var (
	writeArtifactTestFile = delivery.WriteTestFile
	artifactGit           = delivery.TestGit
	artifactGitFixture    = delivery.TestGitFixture
	batchedFixture        = delivery.TestBatchedFixture
	groupGit              = delivery.TestGroupGit
	localPatchAttributes  = delivery.LocalPatchAttributes

	patchDigestReuseDisabled   delivery.ReuseBypass
	localPatchDigestCacheOptIn delivery.ReuseBypass
)

// repository is root as the commands compose it: the local digest cache only
// under its opt-in, and no reuse while the bypass is held.
func repository(files posemodel.Files, root string) delivery.Repository {
	repo := posemodel.DeliveryRepository(files, root)
	repo.Host.NoReuse = patchDigestReuseDisabled.Load
	if files != nil && posemodel.IsNativeFiles(files) && localPatchDigestCacheOptIn.Load() {
		repo.Host.Digests = posemodel.DeliveryDigestStore(root)
	}
	return repo
}

func cachedRepository(root string) delivery.Repository {
	repo := posemodel.DeliveryRepository(nil, root)
	repo.Host.Digests = posemodel.DeliveryDigestStore(root)
	return repo
}

func resolveGitChangeSet(root, spec, base, head string) (delivery.ChangeSet, error) {
	return repository(nil, root).ResolveChangeSet(spec, base, head)
}

func artifactRemovals(root string, claims []delivery.ArtifactClaim, sets []delivery.ChangeSet, tracked []string, gaps map[string]string, overrides ...delivery.ChangeSet) []delivery.ArtifactRemoval {
	return repository(nil, root).Removals(claims, sets, tracked, gaps, overrides...)
}

func collectIn(files posemodel.Files, root string) (delivery.Collection, error) {
	collector := delivery.Collector{Repository: repository(files, root)}
	return collector.Collect()
}

func buildCurrentDeliveryGraph(root string) (posemodel.DeliveryIntegrityGraph, error) {
	files := posemodel.NativeFiles()
	collected, err := collectIn(files, root)
	if err != nil {
		return posemodel.DeliveryIntegrityGraph{}, err
	}
	return posemodel.DeclaredDeliveryGraph(files, root, collected, repository(files, root)), nil
}

// laterRemovalFixture is a repository whose history is: alpha creates
// internal/x.go and internal/y.go; beta removes x.go and declares it; gamma
// declares x.go modified but recreates it after beta's removal, and an
// unattributed commit deletes it again; eps declares y.go removed but only
// edits it, and an unattributed commit deletes it.
func laterRemovalFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	spec := func(slug, artifacts string) {
		writeArtifactTestFile(t, root, ".pose/specs/"+slug+"/spec.md", "---\nslug: "+slug+"\nstatus: done\ncreated_at: 2026-10-30\n---\n\n# Spec: "+slug+"\n\n## 3. Technical Plan\n\n### Artifacts\n"+artifacts+"\n## 4. Tasks\nwork\n")
	}
	commit := func(msg, trailer string) {
		artifactGit(t, root, "add", "-A", "--", ".")
		args := []string{"commit", "-q", "-m", msg}
		if trailer != "" {
			args = append(args, "-m", "POSE-Spec: "+trailer)
		}
		artifactGit(t, root, args...)
	}
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error","existence":"error"}}`)
	writeArtifactTestFile(t, root, "README.md", "fixture\n")
	commit("baseline", "")
	spec("alpha", "- created: internal/x.go\n- created: internal/y.go\n")
	writeArtifactTestFile(t, root, "internal/x.go", "package internal\n")
	writeArtifactTestFile(t, root, "internal/y.go", "package internal\n")
	commit("alpha", "alpha")
	spec("beta", "- removed: internal/x.go\n")
	artifactGit(t, root, "rm", "-q", "--", "internal/x.go")
	commit("beta", "beta")
	spec("gamma", "- modified: internal/x.go\n")
	writeArtifactTestFile(t, root, "internal/x.go", "package internal\n// back\n")
	commit("gamma", "gamma")
	artifactGit(t, root, "rm", "-q", "--", "internal/x.go")
	commit("an unattributed deletion", "")
	spec("eps", "- removed: internal/y.go\n")
	writeArtifactTestFile(t, root, "internal/y.go", "package internal\n// eps edits, never deletes\n")
	commit("eps declares, and edits the file instead of deleting it", "eps")
	artifactGit(t, root, "rm", "-q", "--", "internal/y.go")
	commit("another unattributed deletion", "")
	return root
}

func existenceFindings(graph posemodel.DeliveryIntegrityGraph) map[string]string {
	out := map[string]string{}
	for _, f := range graph.Findings {
		if f.Code == "existence" {
			out[f.Spec+" "+f.Path] = f.Message
		}
	}
	return out
}

func setHistoryBaseline(t *testing.T, root, baseline, approval string) {
	t.Helper()
	policy := map[string]any{"schema_version": 1, "enabled": true, "adopted_at": "2026-08-03", "governed_roots": []string{"internal"}, "severities": map[string]string{"action-mismatch": "error", "undeclared": "error", "orphan": "warning"}}
	if baseline != "" {
		policy["history_baseline"] = baseline
	}
	if approval != "" {
		policy["history_baseline_approval"] = approval
	}
	raw, _ := json.Marshal(policy)
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", string(raw))
}

func rawHistoryGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func gitStream(r delivery.Repository, batch bool) func(int, io.Writer, ...string) error {
	return func(limit int, sink io.Writer, args ...string) error {
		if batch {
			return delivery.StreamGitBatch(r, limit, sink, args...)
		}
		return delivery.StreamGit(r, limit, sink, args...)
	}
}

func gitBatch(r delivery.Repository) func(int, ...string) ([]byte, error) {
	return func(limit int, args ...string) ([]byte, error) { return delivery.BatchOutput(r, limit, args...) }
}

func trailerCommitsOf(t *testing.T, root, spec string) []string {
	t.Helper()
	commits, _, err := repository(nil, root).TrailerCommits()
	if err != nil {
		t.Fatal(err)
	}
	return commits[spec]
}
