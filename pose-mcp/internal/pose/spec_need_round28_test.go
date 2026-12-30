package pose

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const round28Routes = "package srv\nfunc routes(mux *Mux) {\n  mux.HandleFunc(\"/v1/widgets\", widgets)\n}\n"

func writeRound28(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Batch round 28, merge-commits-omitted and rename-source-omitted: a merge's
// paths are its change against its first parent, and a rename names both
// endpoints.
func TestChangedPathsReadMergesAndBothRenameEndpoints(t *testing.T) {
	root, git := specNeedRepo(t)
	git("checkout", "-q", "-b", "side")
	writeRound28(t, root, "lib/merged.go", "package lib\n")
	git("add", "-A")
	git("commit", "-q", "-m", "side")
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-ff", "-m", "merge side", "side")
	paths, err := ChangedPaths(root, "HEAD^!")
	if err != nil || !slices.Contains(paths, "lib/merged.go") {
		t.Fatalf("merge-commits-omitted: %v %v", paths, err)
	}
	git("mv", "cli/help.go", "cli/renamed.go")
	git("commit", "-q", "-m", "rename")
	paths, err = ChangedPaths(root, "HEAD^!")
	if err != nil || !slices.Contains(paths, "cli/help.go") || !slices.Contains(paths, "cli/renamed.go") {
		t.Fatalf("rename-source-omitted: %v %v", paths, err)
	}
}

// Batch round 28, provider-version-mismatch and provider-reads-outside-root:
// a provider deleted in the range is still a contract surface, and a path
// whose ancestor links outside the project is not read.
func TestAProviderIsReadFromTheRangeAndInsideTheRoot(t *testing.T) {
	root, git := specNeedRepo(t)
	writeRound28(t, root, "srv/routes.go", round28Routes)
	git("add", "-A")
	git("commit", "-q", "-m", "provider")
	git("rm", "-q", "srv/routes.go")
	git("commit", "-q", "-m", "remove the provider")
	need, err := Needs(Store{Root: root}).SpecNeedForRange("range", "HEAD^!", []string{"srv/routes.go"})
	if err != nil || len(need.Paths) != 1 || !strings.HasPrefix(need.Paths[0].Contract, "provider:") || need.Level != SpecNeedSpec {
		t.Fatalf("provider-version-mismatch: %+v %v", need, err)
	}
	outside := t.TempDir()
	writeRound28(t, outside, "routes.go", round28Routes)
	if err := os.Symlink(outside, filepath.Join(root, "ext")); err != nil {
		t.Fatal(err)
	}
	if got := Changes(Store{Root: root}).ContractSurfaceOf(nil, "ext/routes.go"); got != "" {
		t.Fatalf("provider-reads-outside-root: content outside the project decided %q", got)
	}
	writeRound28(t, root, "inside/routes.go", round28Routes)
	if got := Changes(Store{Root: root}).ContractSurfaceOf(nil, "inside/routes.go"); !strings.HasPrefix(got, "provider:") {
		t.Fatalf("control: a provider inside the project: %q", got)
	}
}

// Batch round 28, malformed-claims-ignored: a spec whose declarations cannot
// be read makes the ownership evidence incomplete.
func TestUnreadableDeclarationsAreReportedIncomplete(t *testing.T) {
	root, git := specNeedRepo(t)
	writeRound28(t, root, ".pose/specs/delta.md", "---\nslug: delta\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: delta\n\n### Artifacts\n- modified: lib/free.go\n- teleported lib/a.go\n")
	git("add", "-A")
	git("commit", "-q", "-m", "delta")
	need, err := Needs(Store{Root: root}).SpecNeedFor("tree", []string{"lib/free.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(need.Incomplete) == 0 || !strings.HasPrefix(need.Incomplete[0], "delta: ") {
		t.Fatalf("malformed-claims-ignored: %+v", need)
	}
}

// Batch round 28, wrong-release-boundary, audit-path-quoting and
// closed-status-from-checkout: the baseline is the nearest release tag, a
// path is read byte for byte, and a spec closed at the commit's parent and
// removed since is still judged.
func TestTheTrailerAuditReadsReleasesPathsAndHistoricalSpecs(t *testing.T) {
	root, git := specNeedRepo(t)
	git("tag", "v1.0.0")
	odd := "api/schemas/ edge\tname.json"
	writeRound28(t, root, odd, "{}\n")
	git("add", "-A")
	git("commit", "-q", "-m", "untrailed contract")
	git("tag", "nightly")
	writeRound28(t, root, "lib/late.go", "package lib\n")
	git("add", "-A")
	git("commit", "-q", "-m", "late change", "-m", "POSE-Spec: gamma")
	git("rm", "-q", ".pose/specs/gamma.md")
	git("commit", "-q", "-m", "remove gamma")
	untrailed, closed, base, err := Changes(Store{Root: root}).SpecTrailerAudit()
	if err != nil {
		t.Fatal(err)
	}
	if base != "v1.0.0" {
		t.Fatalf("wrong-release-boundary: the baseline is %q", base)
	}
	if len(untrailed) != 1 || len(untrailed[0].Paths) != 1 || untrailed[0].Paths[0] != odd {
		t.Fatalf("audit-path-quoting: %+v", untrailed)
	}
	if len(closed) != 1 || closed[0].Spec != "gamma" {
		t.Fatalf("closed-status-from-checkout: %+v", closed)
	}
}
