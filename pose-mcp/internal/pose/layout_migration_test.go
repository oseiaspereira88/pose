package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func layoutFixture(t *testing.T) string {
	t.Helper()
	root := relocationRepo(t)
	for rel, body := range map[string]string{
		".pose/project.json":                   `{"project_id":"p"}`,
		".pose/schema-version":                 "1\n",
		".pose/specs/2026-12-02-a.md":          "---\nslug: a\n---\n",
		".pose/policy/review.json":             "{}",
		".pose/indexes/validation-matrix.json": "{}",
		".pose/indexes/spec-graph.json":        "{}",
		".pose/indexes/generations/g1/x.json":  "{}",
		".pose/review-runs/rrn-1.transcript":   "sealed",
		".pose/review-attestations/rva-1.json": "{}",
		".pose/relocations/" + relocationEntryName(RelocationEntry{From: "x", To: ".pose/specs/2026-12-02-a.md", Digest: RelocationDirectoryDigest}): `{"schema_version":1,"from":"x","to":".pose/specs/2026-12-02-a.md","digest":"directory","operation":"m","at":"2026-12-01T00:00:00Z","kind":"directory"}`,
	} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// Spec pose-instance-layout-migrator R1: the preview lists each move and
// refuses an apply of another plan or while the readers are not ready.
func TestLayoutMigrationPreviewAndRefusals(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := store.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	moves := map[string]string{}
	for _, m := range plan.Moves {
		moves[m.From] = m.To
	}
	for from, to := range map[string]string{
		".pose/specs":                          ".pose/project/specs",
		".pose/indexes/validation-matrix.json": ".pose/governance/validation-matrix.json",
		".pose/indexes/spec-graph.json":        ".pose/index/spec-graph.json",
		".pose/indexes/generations":            ".pose/index/generations",
		".pose/review-runs":                    ".pose/evidence/review-runs",
	} {
		if moves[from] != to {
			t.Fatalf("%s moves to %q, want %s", from, moves[from], to)
		}
	}
	if plan.Moves[0].From != ".pose/relocations" {
		t.Fatalf("the journal does not move first: %v", plan.Moves[0])
	}
	if strings.Join(plan.Stays, ",") != "project.json,schema-version" {
		t.Fatalf("stays %v", plan.Stays)
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); !errors.Is(err, ErrLayoutReadersNotReady) {
		t.Fatalf("applied while readers are not ready: %v", err)
	}
	layoutV2ReadersReady = true
	defer func() { layoutV2ReadersReady = false }()
	if _, err := store.ApplyLayoutMigration("sha256:other"); err == nil {
		t.Fatal("applied another plan")
	}
	os.WriteFile(filepath.Join(root, ".pose", "unknown-thing"), []byte("x"), 0o644)
	unknown, _ := store.PlanLayoutMigration()
	if len(unknown.Unknown) != 1 {
		t.Fatalf("unknown %v", unknown.Unknown)
	}
	if _, err := store.ApplyLayoutMigration(unknown.Digest); err == nil {
		t.Fatal("applied a plan with an unknown entry")
	}
}

// R2: an apply interrupted after some moves resumes, publishes layout 2 only
// at the end, and a sealed path resolves through the journal.
func TestLayoutMigrationResumesAndResolvesSealedPaths(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	layoutV2ReadersReady = true
	defer func() { layoutV2ReadersReady = false }()
	plan, err := store.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	// Interrupt: move the first two by hand as a crashed apply would have.
	progress := layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{plan.Moves[0].From}}
	os.MkdirAll(filepath.Join(root, ".pose", "project"), 0o755)
	if err := os.Rename(filepath.Join(root, filepath.FromSlash(plan.Moves[0].From)), filepath.Join(root, filepath.FromSlash(plan.Moves[0].To))); err != nil {
		t.Fatal(err)
	}
	second := plan.Moves[1]
	os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(second.To))), 0o755)
	if err := os.Rename(filepath.Join(root, filepath.FromSlash(second.From)), filepath.Join(root, filepath.FromSlash(second.To))); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, layoutProgressPath(root), progress)
	if InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("the version moved before the end")
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if InstanceLayoutVersion(root) != LayoutVersion2 {
		t.Fatalf("layout %d after the migration", InstanceLayoutVersion(root))
	}
	if _, err := os.Stat(layoutProgressPath(root)); !os.IsNotExist(err) {
		t.Fatal("the progress record was left behind")
	}
	if got, err := store.ResolveRelocatedPath(".pose/review-runs/rrn-1.transcript"); err != nil || got != ".pose/evidence/review-runs/rrn-1.transcript" {
		t.Fatalf("a sealed path resolves to %q %v", got, err)
	}
	if _, err := os.Stat(InstancePath(root, "specs/2026-12-02-a.md")); err != nil {
		t.Fatalf("the resolver does not find a moved spec: %v", err)
	}
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Spec pose-instance-layout-migrator, batch review F1, F4, F6, F10: a source
// edited after the preview stops the apply; a checkpoint whose plan is not
// the one it names is refused; malformed project metadata stops the plan
// before anything moves; an interrupted migration is reported as pending.
func TestLayoutMigrationRefusesWhatThePreviewDidNotApprove(t *testing.T) {
	ready := layoutV2ReadersReady
	layoutV2ReadersReady = true
	defer func() { layoutV2ReadersReady = ready }()

	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := store.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "review-runs", "rrn-1.transcript"), []byte("edited after the preview"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); err == nil {
		t.Fatal("an edit after the preview was applied")
	}

	root = layoutFixture(t)
	store = Store{Root: root}
	plan, _ = store.PlanLayoutMigration()
	forged := layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{}}
	forged.Plan.Moves = append([]LayoutMove(nil), plan.Moves...)
	forged.Plan.Moves[0].To = ".pose/somewhere-else"
	writeJSONFile(t, layoutProgressPath(root), forged)
	if pending, err := PendingLayoutMigration(root); err != nil || pending != plan.Digest {
		t.Fatalf("an interrupted migration is not reported as pending: %q %v", pending, err)
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "cannot be resumed") {
		t.Fatalf("a forged checkpoint was resumed: %v", err)
	}

	root = layoutFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := (Store{Root: root}).PlanLayoutMigration(); err == nil {
		t.Fatal("malformed project metadata was planned over")
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "specs")); err != nil {
		t.Fatal("a refused plan moved something")
	}
}

// Batch review round 3 of pose-instance-layout-migrator: a preview made
// without transfers/ applies although the write guard creates it (F1); a
// transfers/ with real entries moves them and never the guard's lock, and a
// resume after that works (F2); the project's ignore rules follow the moves
// (F4).
func TestLayoutMigrationKeepsTheGuardLockAndItsIgnoreRules(t *testing.T) {
	layoutV2ReadersReady = true
	defer func() { layoutV2ReadersReady = false }()

	root := layoutFixture(t)
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/indexes/generations/\n.pose/transfers/.authority-transfer.lock\n"), 0o644)
	store := Store{Root: root}
	plan, err := store.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "transfers")); err == nil {
		t.Fatal("the fixture already holds transfers/")
	}
	if _, err := store.ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("an unchanged preview did not apply: %v", err)
	}
	ignore, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	for _, want := range []string{".pose/index/generations/", ".pose/execution/transfers/.authority-transfer.lock"} {
		if !strings.Contains(string(ignore), want) {
			t.Fatalf("the ignore rules did not follow the moves (want %s):\n%s", want, ignore)
		}
	}

	root = layoutFixture(t)
	os.MkdirAll(filepath.Join(root, ".pose", "transfers"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "transfers", "tr-1.json"), []byte("{}"), 0o644)
	store = Store{Root: root}
	plan, err = store.PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	for _, move := range plan.Moves {
		if strings.HasSuffix(move.From, ".authority-transfer.lock") || move.From == ".pose/transfers" {
			t.Fatalf("the plan moves the guard's lock or its directory: %+v", move)
		}
	}
	// Interrupt right after the transfer entry moved.
	at := -1
	for i, move := range plan.Moves {
		if move.From == ".pose/transfers/tr-1.json" {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("the transfer entry is not moved: %+v", plan.Moves)
	}
	done := []string{}
	for _, move := range plan.Moves[:at+1] {
		os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(move.To))), 0o755)
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(move.From)), filepath.Join(root, filepath.FromSlash(move.To))); err != nil {
			t.Fatal(err)
		}
		done = append(done, move.From)
	}
	writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: done})
	if _, err := store.ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("resume after the transfers move: %v", err)
	}
}
