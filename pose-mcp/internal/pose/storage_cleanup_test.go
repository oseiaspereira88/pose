package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageCleanupConfined(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "specs/example.md", "---\nslug: example\nstatus: draft\n---\n")
	p := storageFixture(t, root, "reports/2020-01-01-a.md", "report")
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	now := time.Now()
	plan := func(sel string) (CleanupPlan, error) { return PlanStorageCleanup(t.Context(), root, sel, now) }
	sel := ".pose/reports/2020-01-01-a.md"
	a, err := plan(sel)
	if err != nil || a.Action != "archive" || a.Recovered != 0 {
		t.Fatal(a, err)
	}
	if err := os.WriteFile(p, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, err := plan(sel); err != nil || b.Digest == a.Digest {
		t.Fatal("stale plan", b, err)
	}
	for _, bad := range []string{"../outside.md", ".pose/review-private/x.md", ".pose/knowledge/../reports/x.md"} {
		if _, err := plan(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(filepath.Dir(p), "archive")); err != nil {
		t.Fatal(err)
	}
	if b, err := plan(sel); err == nil && b.Action == "archive" {
		t.Fatal("linked archive")
	}
}

// Batch round 32, N6: the journal's chains are resolved once per journal
// content, not once per purge candidate.
func TestThePurgeResolvesTheJournalOncePerContent(t *testing.T) {
	root := storageProject(t, "proj.one", map[string]string{"knowledge/archive/note.md": "note"})
	if _, err := Evidence(Store{Root: root}).RecordRelocation(".pose/knowledge/note.md", ".pose/knowledge/archive/note.md", "knowledge-archive"); err != nil {
		t.Fatal(err)
	}
	if held, _ := JournalHolds(root, ".pose/knowledge/archive/a.md"); held || len(journalResolved.resolved) == 0 {
		t.Fatal(held, journalResolved.resolved)
	}
	journalResolved.resolved[".pose/knowledge/archive/c.md"] = true
	if held, _ := JournalHolds(root, ".pose/knowledge/archive/c.md"); !held {
		t.Fatal("N6: the journal was resolved again for an unchanged content")
	}
}

// A gap reaches the scopes that depend on it and no other. One with no scope
// reaches them all.
func TestStorageCleanupGapReachesItsScopes(t *testing.T) {
	g := newStorageReferences("proj.one")
	for _, id := range []string{"spec:a", "spec:b", "spec:other"} {
		g.scopes[id] = &storageClock{}
	}
	g.link("spec:a", "spec:b")
	g.loss("spec:a", "missing-identity")
	if g.covers("spec:a") || g.covers("spec:b") || !g.covers("spec:other") || !g.covers("") {
		t.Fatal(g.pins)
	}
	g.loss("", "remote-unavailable")
	if g.covers("spec:other") || g.covers("") {
		t.Fatal(g.pins)
	}
}
