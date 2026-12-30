package pose

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnIndexCommitIsAdmittedOnlyAsOne covers spec
// pose-index-commits-carry-pose-index R2: a POSE-Index commit holds the index
// set and nothing else, names the generation its descriptor publishes and
// carries no spec.
func TestAnIndexCommitIsAdmittedOnlyAsOne(t *testing.T) {
	root := t.TempDir()
	descriptor := func(id string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) {
			if p != ".pose/indexes/generation.json" {
				return nil, errors.New("not here")
			}
			return []byte(`{"generation_id":"` + id + `"}`), nil
		}
	}
	good := []string{".pose/indexes/generation.json", ".pose/indexes/spec-graph.json", ".pose/indexes/generations/gen-0123456789abcdef/spec-graph.json"}
	body := IndexCommitMessage("chore(pose): index", "gen-0123456789abcdef")
	if why := IndexCommitInadmissible(root, good, body, descriptor("gen-0123456789abcdef")); why != "" {
		t.Fatalf("R2: an index commit was refused: %s", why)
	}
	for name, c := range map[string]struct {
		paths []string
		body  string
		gen   string
		want  string
	}{
		"code":       {append([]string{"lib/a.go"}, good...), body, "gen-0123456789abcdef", "lib/a.go"},
		"material":   {append([]string{".pose/indexes/validation-matrix.json"}, good...), body, "gen-0123456789abcdef", "validation-matrix.json"},
		"spec too":   {good, body + "POSE-Spec: alpha\n", "gen-0123456789abcdef", "both"},
		"two":        {good, body + "POSE-Index: gen-1111111111111111\n", "gen-0123456789abcdef", "more than one"},
		"other gen":  {good, body, "gen-1111111111111111", "publishes"},
		"descriptor": {[]string{".pose/indexes/spec-graph.json"}, body, "gen-0123456789abcdef", "publishes no generation"},
	} {
		if why := IndexCommitInadmissible(root, c.paths, c.body, descriptor(c.gen)); !strings.Contains(why, c.want) {
			t.Errorf("R2 %s: the reason is %q, want one naming %q", name, why, c.want)
		}
	}
	if why := IndexCommitInadmissible(root, []string{"lib/a.go"}, "fix\n\nPOSE-Spec: alpha\n", nil); why != "" {
		t.Fatalf("a commit with no POSE-Index was judged: %s", why)
	}
	// A layout-2 instance admits its own spelling and layout 1's, which its
	// history before the migration holds.
	v2 := t.TempDir()
	os.MkdirAll(filepath.Join(v2, ".pose"), 0o755)
	os.WriteFile(filepath.Join(v2, ".pose", "project.json"), []byte(`{"layout_version":2}`), 0o644)
	own := InstanceRel(v2, "indexes/spec-graph.json")
	if own == ".pose/indexes/spec-graph.json" || !IsIndexCommitPath(v2, own) || !IsIndexCommitPath(v2, ".pose/indexes/spec-graph.json") {
		t.Fatalf("R2: the layout-2 spellings are not admitted: %q", own)
	}
	if IsIndexCommitPath(v2, InstanceRel(v2, "indexes/validation-matrix.json")) {
		t.Fatal("R2: the material matrix was taken for an index file")
	}
}

// TestTheTrailerAuditJudgesIndexCommits covers spec
// pose-index-commits-carry-pose-index R3: since the last release, an
// admissible POSE-Index commit is no untrailed commit and no later change of
// a closed spec, and an inadmissible one is reported with its reason.
func TestTheTrailerAuditJudgesIndexCommits(t *testing.T) {
	root, git := specNeedRepo(t)
	s := Store{Root: root}
	git("tag", "v1.0.0")
	os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose/indexes/generation.json"), []byte(`{"generation_id":"gen-0123456789abcdef"}`), 0o644)
	os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{}\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "chore(pose): index", "-m", "POSE-Index: gen-0123456789abcdef")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // smuggled\n"), 0o644)
	git("commit", "-qam", "chore(pose): index", "-m", "POSE-Index: gen-0123456789abcdef")
	audit, err := Changes(s).TrailerAudit()
	if err != nil || audit.Base != "v1.0.0" {
		t.Fatal(audit.Base, err)
	}
	if len(audit.Untrailed)+len(audit.Closed) != 0 {
		t.Fatalf("R3: an index commit was read as a spec's or as untrailed: %+v %+v", audit.Untrailed, audit.Closed)
	}
	if len(audit.IndexInadmissible) != 1 || !strings.Contains(audit.IndexInadmissible[0].Reason, "cli/help.go") {
		t.Fatalf("R3: the smuggling index commit was not reported: %+v", audit.IndexInadmissible)
	}
}

// TestAReviewRangeDoesNotCountAnIndexCommit covers spec
// pose-index-commits-carry-pose-index R4: inside a spec's range, an index
// commit is no untrailed commit, while one with no trailer still is, and so
// is a POSE-Index commit that holds more than the index.
func TestAReviewRangeDoesNotCountAnIndexCommit(t *testing.T) {
	root, git := specNeedRepo(t)
	base := git("rev-parse", "HEAD")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // alpha\n"), 0o644)
	git("commit", "-qam", "alpha", "-m", "POSE-Spec: alpha")
	first := git("rev-parse", "HEAD")
	os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose/indexes/generation.json"), []byte(`{"generation_id":"gen-0123456789abcdef"}`), 0o644)
	os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{}\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "chore(pose): index", "-m", "POSE-Index: gen-0123456789abcdef")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // alpha again\n"), 0o644)
	git("commit", "-qam", "alpha again", "-m", "POSE-Spec: alpha")
	last := git("rev-parse", "HEAD")
	set := ChangeSet{Spec: "alpha", ResolvedBase: base, ResolvedHead: last, Commits: []string{first, last}}
	if specs, untrailed := rangeUnattributedOwners(NativeFiles(), root, set); untrailed != 0 || len(specs) != 0 {
		t.Fatalf("R4: the index commit was counted: %v %d", specs, untrailed)
	}
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // smuggled\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"n\":1}\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "chore(pose): index", "-m", "POSE-Index: gen-0123456789abcdef")
	set.ResolvedHead = git("rev-parse", "HEAD")
	if _, untrailed := rangeUnattributedOwners(NativeFiles(), root, set); untrailed != 1 {
		t.Fatalf("R4: a POSE-Index commit holding code was not counted: %d", untrailed)
	}
}
