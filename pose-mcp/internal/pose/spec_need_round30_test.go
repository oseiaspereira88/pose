package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 30, M6 and M7: a spec's frontmatter is read as the catalogue
// reads it, and a directory that only ends with the slug, or a STATUS.md
// beside a spec.md, does not name the spec.
func TestTheTrailerAuditReadsSpecsAsTheCatalogue(t *testing.T) {
	if !specTextIsDone([]byte("---\nslug: alpha\nstatus: done # complete\n---\n")) {
		t.Fatal("M7: a commented status was not read as done")
	}
	if !specTextSlug([]byte("---\nslug: alpha # the slug\nstatus: done\n---\n"), "alpha") {
		t.Fatal("M7: a commented slug was not read as its value")
	}
	root := t.TempDir()
	git := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
	}
	if _, err := git("init", "-q"); err != nil {
		t.Fatal(err)
	}
	write := func(rel, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644)
	}
	write(".pose/specs/other-alpha/STATUS.md", "done\n")
	write(".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: in-progress\n---\n")
	write(".pose/specs/beta/STATUS.md", "done\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	write("x", "x")
	git("add", "-A")
	git("commit", "-q", "-m", "child")
	head, _ := git("rev-parse", "HEAD")
	commit := string(head[:len(head)-1])
	s := Store{Root: root}
	if done, err := specDoneAtParent(s.Root, git, commit, "alpha", ""); err != nil || done {
		t.Fatalf("M6: other-alpha's status convicted alpha: %v %v", done, err)
	}
	if done, err := specDoneAtParent(s.Root, git, commit, "beta", ""); err != nil || done {
		t.Fatalf("M6: a STATUS.md beside spec.md was read over it: %v %v", done, err)
	}
}

// Batch round 30, M9: a claim and a changed path in the two spellings of
// the instance layout are one file.
func TestAClaimMatchesItsPathInEitherLayout(t *testing.T) {
	root, git := specNeedRepo(t)
	body := "---\nslug: delta\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: delta\n\n### Artifacts\n- modified: .pose/specs/notes/a.md\n"
	os.WriteFile(filepath.Join(root, ".pose/specs/delta.md"), []byte(body), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "delta")
	need, err := Needs(Store{Root: root}).SpecNeedFor("test", []string{".pose/project/specs/notes/a.md"})
	if err != nil || need.Level != SpecNeedReuse || need.Spec != "delta" {
		t.Fatalf("M9: a layout-2 path missed its layout-1 claim: %v %+v", err, need)
	}
}

// Batch round 30, M12: a spec file the catalogue cannot read makes the
// ownership evidence incomplete, not an unqualified none.
func TestAnUnreadableSpecMakesTheMeasureIncomplete(t *testing.T) {
	root, _ := specNeedRepo(t)
	path := filepath.Join(root, ".pose/specs/omega.md")
	os.WriteFile(path, []byte("---\nslug: omega\nstatus: in-progress\n---\n\n### Artifacts\n- modified: lib/free.go\n"), 0o644)
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0o644)
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("the file stays readable (running as root)")
	}
	need, err := Needs(Store{Root: root}).SpecNeedFor("test", []string{"lib/free.go"})
	if err != nil || len(need.Incomplete) == 0 {
		t.Fatalf("M12: an unreadable owner gave an unqualified %s: %v %+v", need.Level, err, need)
	}
}

// Batch round 30, M4: a nearer tag the glob takes that is no release name
// is not the baseline; the nearest validated release is.
func TestTheAuditBaselineIsTheNearestRelease(t *testing.T) {
	root, git := specNeedRepo(t)
	git("tag", "v1.0.0")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // help\n"), 0o644)
	git("commit", "-qam", "help without a trailer")
	git("tag", "v2preview")
	untrailed, _, base, err := Changes(Store{Root: root}).SpecTrailerAudit()
	if err != nil || base != "v1.0.0" || len(untrailed) != 1 {
		t.Fatalf("M4: base %q, untrailed %+v, %v", base, untrailed, err)
	}
}
