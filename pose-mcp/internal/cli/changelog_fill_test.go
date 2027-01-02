package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	pose "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/release"
)

// TestChangelogFillWritesWhatTheCheckWarnsAbout covers spec
// pose-check-warnings-are-real R2: the specs `pose check` warns about are
// the ones changelog-fill lists, --apply writes each fragment, with the
// category from the task type and the spec's title, and the warning goes.
func TestChangelogFillWritesWhatTheCheckWarnsAbout(t *testing.T) {
	t.Parallel()
	root := checkVerdictFixture(t)
	today := time.Now().UTC().Format(time.DateOnly)
	writeCloseoutCLIFile(t, root, ".pose/specs/fixed.md", "---\nslug: fixed\nstatus: done\ntask_type: bugfix\ncreated_at: 2026-09-01\ncompleted_at: "+today+"\n---\n# Spec: The fix names its cause\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/quiet.md", "---\nslug: quiet\nstatus: done\nchangelog: none\ncreated_at: 2026-09-01\ncompleted_at: "+today+"\n---\n# Spec: Internal\n")
	if text, _ := runCheckVerdict(t, root, "--strict"); !strings.Contains(text, "changelog fragment: fixed") || strings.Contains(text, "changelog fragment: quiet") {
		t.Fatalf("R2: the fixture's warnings:\n%s", text)
	}
	var out, errOut bytes.Buffer
	if code := cmdChangelogFill(root, nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), "changelog_fill.owing=2") || !strings.Contains(out.String(), "changelog_fill.would_write=fixed") {
		t.Fatalf("R2: the listing: %d %s %s", code, &out, &errOut)
	}
	if _, err := os.Stat(instPath(root, "changelogs/unreleased/fixed.md")); err == nil {
		t.Fatal("R2: a listing wrote a fragment")
	}
	out.Reset()
	if code := cmdChangelogFill(root, []string{"--apply"}, &out, &errOut); code != 0 {
		t.Fatalf("R2: apply: %s %s", &out, &errOut)
	}
	raw, err := os.ReadFile(instPath(root, "changelogs/unreleased/fixed.md"))
	if err != nil || string(raw) != "---\nspec: fixed\ncategory: fixed\nbreaking: false\n---\nThe fix names its cause\n" {
		t.Fatalf("R2: the fragment: %v %q", err, raw)
	}
	if text, _ := runCheckVerdict(t, root, "--strict"); strings.Contains(text, "without a changelog fragment") || strings.Contains(text, "changelog: fragment") {
		t.Fatalf("R2: the check still warns, or refuses a written fragment:\n%s", text)
	}
	out.Reset()
	if code := cmdChangelogFill(root, nil, &out, &errOut); code != 0 || !strings.Contains(out.String(), "changelog_fill.owing=0") {
		t.Fatalf("R2: a second listing: %s", &out)
	}
}

// TestAClosedSpecGetsItsFragmentOnce covers R1: the close writes the
// fragment a spec owes, keeps one the spec already has, and writes none for
// a spec that owes none.
func TestAClosedSpecGetsItsFragmentOnce(t *testing.T) {
	t.Parallel()
	root := checkVerdictFixture(t)
	today := time.Now().UTC().Format(time.DateOnly)
	writeCloseoutCLIFile(t, root, ".pose/specs/new.md", "---\nslug: new\nstatus: done\ntask_type: feature\ncreated_at: 2026-09-01\ncompleted_at: "+today+"\n---\n# Spec: A new verb\n")
	rel, err := changelogFragments(pose.NativeFiles(), root).WriteClosed("new")
	if err != nil || rel != instPath(root, "changelogs/unreleased/new.md") {
		t.Fatalf("R1: %q %v", rel, err)
	}
	if raw, _ := os.ReadFile(rel); !strings.Contains(string(raw), "category: added\n") || !strings.HasSuffix(string(raw), "A new verb\n") {
		t.Fatalf("R1: the fragment: %q", raw)
	}
	if rel, err := changelogFragments(pose.NativeFiles(), root).WriteClosed("new"); err != nil || rel != "" {
		t.Fatalf("R1: a covered spec got a second fragment: %q %v", rel, err)
	}
	writeCloseoutCLIFile(t, root, ".pose/specs/old.md", "---\nslug: old\nstatus: done\ncreated_at: 2026-09-01\ncompleted_at: 2001-01-01\n---\n# Spec: Before the policy\n")
	if rel, err := changelogFragments(pose.NativeFiles(), root).WriteClosed("old"); err != nil || rel != "" {
		t.Fatalf("R1: a spec completed before the adoption got a fragment: %q %v", rel, err)
	}
}

func TestTheChangelogCategoryFollowsTheTaskType(t *testing.T) {
	t.Parallel()
	valid := map[string]bool{"added": true, "changed": true, "fixed": true, "security": true}
	for in, want := range map[string]string{"feature": "added", "bugfix": "fixed", "fix": "fixed", "refactor": "changed", "": "changed", "security": "security"} {
		if got := release.ChangelogCategoryOf(in, valid); got != want {
			t.Errorf("R1: %q -> %q, want %q", in, got, want)
		}
	}
	if got := release.ChangelogCategoryOf("feature", map[string]bool{"changed": true}); got != "changed" {
		t.Errorf("R1: a category the policy lacks: %q", got)
	}
}

// TestChangelogFillNeverOverwritesAFile covers R2: a file at the fragment's
// path that names another spec is kept, and the fill says so.
func TestChangelogFillNeverOverwritesAFile(t *testing.T) {
	t.Parallel()
	root := checkVerdictFixture(t)
	writeCloseoutCLIFile(t, root, ".pose/changelogs/unreleased/warned.md", "---\nspec: other\ncategory: fixed\nbreaking: false\n---\nSomeone else's entry\n")
	var out, errOut bytes.Buffer
	if code := cmdChangelogFill(root, []string{"--apply"}, &out, &errOut); code == 0 || !strings.Contains(errOut.String()+out.String(), "does not name spec warned") {
		t.Fatalf("R2: %d %s %s", code, &out, &errOut)
	}
	if raw, _ := os.ReadFile(instPath(root, "changelogs/unreleased/warned.md")); !strings.Contains(string(raw), "Someone else's entry") {
		t.Fatalf("R2: the file was overwritten: %q", raw)
	}
}
