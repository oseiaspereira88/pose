package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Spec pose-residuals-after-2026-11-28 R1: index reads below the repository
// top (origin pose-validate-index-reads-residuals).

func residualsRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	top := t.TempDir()
	for name, body := range files {
		path := filepath.Join(top, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	residualsGit(t, top, "init", "-q")
	residualsGit(t, top, "add", "-A")
	residualsGit(t, top, "commit", "-q", "-m", "i")
	return top
}

func residualsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatal(args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

// An untracked file outside a root below the top selects the root, as a
// tracked change there does (origin review round 3, N4).
func TestAnUntrackedFileOutsideALowerRootIsListed(t *testing.T) {
	t.Parallel()
	top := residualsRepo(t, map[string]string{"a/b/x.txt": "x\n", "a/c/y.txt": "y\n"})
	if err := os.WriteFile(filepath.Join(top, "a/c/new.txt"), []byte("n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sel, err := validationCheckout(filepath.Join(top, "a/b")).ChangedScopeWith("HEAD", "", nil, valcap.ModuleMetadata{})
	if err != nil || !slices.Contains(sel.Changed, "../c/new.txt") {
		t.Fatalf("an untracked file outside the root: %v %v", sel.Changed, err)
	}
}

// A changed spec whose file name has a space or a non-ASCII letter is a
// ready-transition candidate (origin review round 4, N4).
func TestASpecNamedWithASpaceOrAnAccentIsAReadyCandidate(t *testing.T) {
	t.Parallel()
	top := residualsRepo(t, map[string]string{".pose/specs/a b.md": "x\n", ".pose/specs/ação.md": "x\n"})
	for _, name := range []string{"a b.md", "ação.md"} {
		if err := os.WriteFile(filepath.Join(top, ".pose/specs", name), []byte("changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := (&nativeChecker{root: top}).readyTransitionCandidates()
	if !slices.Equal(got, []string{".pose/specs/a b.md", ".pose/specs/ação.md"}) {
		t.Fatalf("ready-transition candidates: %q", got)
	}
}

// The root-prefix lookup fails the selection instead of misnaming every
// change (origin review round 4, N2).
func TestAFailedRootPrefixLookupFailsTheSelection(t *testing.T) {
	outside := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(outside))
	if _, err := validationCheckout(outside).RootPrefix(); err == nil || !strings.Contains(err.Error(), "show-prefix") {
		t.Fatalf("the root-prefix lookup outside a repository: %v", err)
	}
}

// Carry names its exclusions and its reads from the root (origin review
// round 2, N2).
func TestCarryReadsBelowTheTopFromTheRoot(t *testing.T) {
	t.Parallel()
	top := residualsRepo(t, map[string]string{"sub/f.txt": "f\n", "sub/.pose/state/s.json": "{}\n"})
	base := residualsGit(t, top, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(top, "sub/.pose/state/s.json"), []byte("{\"x\":1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	residualsGit(t, top, "commit", "-qam", "state")
	head := residualsGit(t, top, "rev-parse", "HEAD")
	root := filepath.Join(top, "sub")
	if got := validationCheckout(root).CarryExclusions(base, head, ".pose/results/r.json"); !slices.Contains(got, ".pose/state/s.json") {
		t.Fatalf("the exclusions below the top: %q", got)
	}
	if differs, err := validationCheckout(root).DiffersFrom(head, "f.txt"); err != nil || differs {
		t.Fatalf("a root-relative read at the head: differs=%v %v", differs, err)
	}
}
