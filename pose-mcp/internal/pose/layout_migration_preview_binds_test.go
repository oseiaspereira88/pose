package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 26, N9PublicationInputs: a change to what the apply publishes
// besides the moves changes the plan's digest.
func TestThePlanBindsItsPublicationInputs(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	before, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil || before.Publication == "" {
		t.Fatalf("%+v %v", before, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.pose/review-runs/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if after.Digest == before.Digest {
		t.Fatal("N9PublicationInputs: a changed ignore file kept the plan digest")
	}
}

// Batch round 26, N9CheckpointPreview: a checkpoint the apply would refuse
// is a conflict in the preview.
func TestThePreviewReportsACheckpointApplyRefuses(t *testing.T) {
	root := layoutFixture(t)
	dir := filepath.Join(root, ".pose", "migrations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "layout-2.json"), []byte(`{"schema_version":1,"plan_digest":"sha256:x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range plan.Conflicts {
		if strings.HasPrefix(c, "checkpoint:") {
			return
		}
	}
	t.Fatalf("N9CheckpointPreview: the preview has no checkpoint conflict: %v", plan.Conflicts)
}

// Batch round 26, N9ExistingOperation: a journal record of a planned move by
// another operation is a conflict in the preview, as the final verification
// would refuse it.
func TestThePreviewRefusesARecordOfAnotherOperation(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	var dir *LayoutMove
	for i := range plan.Moves {
		if plan.Moves[i].Dir && plan.Moves[i].From != ".pose/relocations" {
			dir = &plan.Moves[i]
			break
		}
	}
	if dir == nil {
		t.Fatal("fixture: no directory move")
	}
	entry := RelocationEntry{From: dir.From, To: dir.To, Digest: RelocationDirectoryDigest}
	body := `{"schema_version":1,"from":"` + dir.From + `","to":"` + dir.To + `","digest":"directory","operation":"manual","at":"2026-12-01T00:00:00Z","kind":"directory"}`
	if err := os.WriteFile(filepath.Join(root, ".pose", "relocations", relocationEntryName(entry)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range again.Conflicts {
		if strings.Contains(c, dir.From) {
			return
		}
	}
	t.Fatalf("N9ExistingOperation: a record of another operation passed the preview: %v", again.Conflicts)
}

// Batch round 27, N10-PublicationResume: once the ignore rewrite ran, the
// publication digest an interrupted apply resumes with is the one approved.
func TestTheIgnoreRewriteKeepsThePublicationDigest(t *testing.T) {
	root := layoutFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.pose/review-runs/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil || plan.Publication == "" {
		t.Fatalf("%+v %v", plan, err)
	}
	changed, err := rewriteIgnoredLayoutPaths(root, plan.Moves)
	if err != nil || len(changed) == 0 {
		t.Fatalf("fixture: the rewrite changed nothing: %v %v", changed, err)
	}
	again, err := layoutPublicationDigest(root, plan.Moves)
	if err != nil {
		t.Fatal(err)
	}
	if again != plan.Publication {
		t.Fatalf("N10-PublicationResume: the digest after the rewrite is %s, approved %s", again, plan.Publication)
	}
}

// Batch round 27, N10-PublicationBinding: two ignore files that need no
// rewrite are still two inputs, with two digests.
func TestAnIgnoreFileWithoutRewriteIsStillBound(t *testing.T) {
	root := layoutFixture(t)
	digest := func(body string) string {
		if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		c, err := layoutPublicationCandidate(root, nil)
		if err != nil || c.IgnoreRewrite {
			t.Fatalf("fixture: %+v %v", c, err)
		}
		return c.Digest
	}
	if digest("/build/\n") == digest("/dist/\n") {
		t.Fatal("N10-PublicationBinding: two ignore files share a publication digest")
	}
}

// Batch round 28, N11FreshPublication: an ignore file edited to the final
// rules between the preview and the first apply is not taken for the
// migration's own rewrite: the fresh apply refuses the changed input.
func TestAFreshApplyRefusesAnIgnoreFileEditedToTheFinalRules(t *testing.T) {
	root := layoutFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.pose/review-runs/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil || plan.Publication == "" || len(plan.Conflicts) > 0 {
		t.Fatalf("%+v %v", plan, err)
	}
	// Someone writes the final rules by hand before the first apply.
	if changed, err := rewriteIgnoredLayoutPaths(root, plan.Moves); err != nil || len(changed) == 0 {
		t.Fatalf("fixture: the rewrite changed nothing: %v %v", changed, err)
	}
	if _, err := LayoutFor(store).applyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "changed since the preview") {
		t.Fatalf("N11FreshPublication: a hand-made final ignore file passed as the migration's rewrite: %v", err)
	}
}
