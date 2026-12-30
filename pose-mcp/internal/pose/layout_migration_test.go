package pose

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	plan, err := LayoutFor(store).PlanLayoutMigration()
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
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = false
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); !errors.Is(err, ErrLayoutReadersNotReady) {
		t.Fatalf("applied while readers are not ready: %v", err)
	}
	layoutV2ReadersReady = true
	if _, err := LayoutFor(store).ApplyLayoutMigration("sha256:other"); err == nil {
		t.Fatal("applied another plan")
	}
	os.WriteFile(filepath.Join(root, ".pose", "unknown-thing"), []byte("x"), 0o644)
	unknown, _ := LayoutFor(store).PlanLayoutMigration()
	if len(unknown.Unknown) != 1 {
		t.Fatalf("unknown %v", unknown.Unknown)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(unknown.Digest); err == nil {
		t.Fatal("applied a plan with an unknown entry")
	}
}

// R2: an apply interrupted after some moves resumes, publishes layout 2 only
// at the end, and a sealed path resolves through the journal.
func TestLayoutMigrationResumesAndResolvesSealedPaths(t *testing.T) {
	root := layoutFixture(t)
	store := Store{Root: root}
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	// Interrupt: move the first two by hand as a crashed apply would have.
	progress := layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{plan.Moves[0].From}}
	os.MkdirAll(filepath.Join(root, ".pose", "project"), 0o755)
	if err := os.Rename(filepath.Join(root, filepath.FromSlash(plan.Moves[0].From)), filepath.Join(root, filepath.FromSlash(plan.Moves[0].To))); err != nil {
		t.Fatal(err)
	}
	// A move is credited only once the journal records it.
	first := plan.Moves[0]
	journal := filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations")))
	record := recordFileRelocationIn
	if first.Dir {
		record = recordDirectoryRelocationIn
	}
	if err := record(journal, root, first.From, first.To, "layout-migration"); err != nil {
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
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if InstanceLayoutVersion(root) != LayoutVersion2 {
		t.Fatalf("layout %d after the migration", InstanceLayoutVersion(root))
	}
	if _, err := os.Stat(layoutProgressPath(root)); !os.IsNotExist(err) {
		t.Fatal("the progress record was left behind")
	}
	if got, err := Evidence(store).ResolveRelocatedPath(".pose/review-runs/rrn-1.transcript"); err != nil || got != ".pose/evidence/review-runs/rrn-1.transcript" {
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
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "review-runs", "rrn-1.transcript"), []byte("edited after the preview"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err == nil {
		t.Fatal("an edit after the preview was applied")
	}

	root = layoutFixture(t)
	store = Store{Root: root}
	plan, _ = LayoutFor(store).PlanLayoutMigration()
	forged := layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{}}
	forged.Plan.Moves = append([]LayoutMove(nil), plan.Moves...)
	forged.Plan.Moves[0].To = ".pose/somewhere-else"
	writeJSONFile(t, layoutProgressPath(root), forged)
	// A forged checkpoint is not pending: the preview never says it would
	// resume what the apply refuses (batch round 28, N11PendingUpdatePreview).
	if pending, err := PendingLayoutMigration(root); err == nil {
		t.Fatalf("a forged checkpoint is reported as pending: %q", pending)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "cannot be resumed") {
		t.Fatalf("a forged checkpoint was resumed: %v", err)
	}

	root = layoutFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte("null"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(Store{Root: root}).PlanLayoutMigration(); err == nil {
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
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true

	root := layoutFixture(t)
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/indexes/generations/\n.pose/transfers/.authority-transfer.lock\n"), 0o644)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "transfers")); err == nil {
		t.Fatal("the fixture already holds transfers/")
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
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
	plan, err = LayoutFor(store).PlanLayoutMigration()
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
		record := recordFileRelocationIn
		if move.Dir {
			record = recordDirectoryRelocationIn
		}
		if err := record(filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations"))), root, move.From, move.To, "layout-migration"); err != nil {
			t.Fatal(err)
		}
		done = append(done, move.From)
	}
	writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: done})
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("resume after the transfers move: %v", err)
	}
}

// Batch round 14 of pose-instance-layout-migrator: before layout 2 is
// published every completed move is verified again (F3), a legacy entry that
// appeared after the plan stops the publication (F15), untouched project
// members keep their bytes (F13), the checkpoint directory is never a link
// (F4) and a preview store cannot apply (F14).
func TestLayoutMigrationVerifiesBeforePublishing(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	interrupted := func(t *testing.T) (string, LayoutPlan) {
		root := layoutFixture(t)
		plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
		if err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{}})
		return root, plan
	}
	t.Run("a completed move replaced after it was made", func(t *testing.T) {
		root, plan := interrupted(t)
		var file LayoutMove
		for _, move := range plan.Moves {
			if !move.Dir {
				file = move
			}
		}
		journal := filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations")))
		done := []string{}
		for _, move := range plan.Moves {
			os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(move.To))), 0o755)
			if err := os.Rename(filepath.Join(root, filepath.FromSlash(move.From)), filepath.Join(root, filepath.FromSlash(move.To))); err != nil {
				t.Fatal(err)
			}
			record := recordFileRelocationIn
			if move.Dir {
				record = recordDirectoryRelocationIn
			}
			if err := record(journal, root, move.From, move.To, "layout-migration"); err != nil {
				t.Fatal(err)
			}
			done = append(done, move.From)
		}
		writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: done})
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file.To)), []byte("replaced content"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "no longer holds") {
			t.Fatalf("F3: a replaced destination was published: %v", err)
		}
		if InstanceLayoutVersion(root) != LayoutVersion1 {
			t.Fatal("F3: layout 2 was published")
		}
	})
	t.Run("a legacy entry that appeared after the plan", func(t *testing.T) {
		root, plan := interrupted(t)
		os.MkdirAll(filepath.Join(root, ".pose", "starts"), 0o755)
		os.WriteFile(filepath.Join(root, ".pose", "starts", "late.json"), []byte("{}"), 0o644)
		if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), ".pose/starts appeared after the plan") {
			t.Fatalf("F15: a late legacy entry was left behind: %v", err)
		}
		if InstanceLayoutVersion(root) != LayoutVersion1 {
			t.Fatal("F15: layout 2 was published")
		}
	})
	t.Run("project members keep their bytes", func(t *testing.T) {
		root := layoutFixture(t)
		os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"project_id":"p","counter":9007199254740993}`), 0o644)
		plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(root, ".pose", "project.json"))
		if !strings.Contains(string(raw), "9007199254740993") || !strings.Contains(string(raw), `"layout_version": 2`) {
			t.Fatalf("F13: project.json is %s", raw)
		}
	})
	t.Run("a linked checkpoint directory", func(t *testing.T) {
		root := layoutFixture(t)
		plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
		if err != nil {
			t.Fatal(err)
		}
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(root, ".pose", "migrations")); err != nil {
			t.Fatal(err)
		}
		if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "is not a directory of the instance") {
			t.Fatalf("F4: a linked checkpoint directory was used: %v", err)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Fatalf("F4: the checkpoint was written outside: %v", entries)
		}
	})
	t.Run("a preview store", func(t *testing.T) {
		root := layoutFixture(t)
		plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
		if err != nil {
			t.Fatal(err)
		}
		preview := Store{Root: root, FS: NewPreviewFiles(time.Now())}
		if _, err := LayoutFor(preview).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "preview store") {
			t.Fatalf("F14: a preview store applied: %v", err)
		}
	})
}

// Batch round 14 of pose-instance-cache-family: a resume finishes although
// the cache, and a completed move's destination in it, was deleted (N8); and
// the writer locks live outside the cache, so deleting it never unlinks a
// held lock (N3).
func TestTheCacheCanGoAtAnyTime(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	os.MkdirAll(filepath.Join(root, ".pose", "bin"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "bin", "pose"), []byte("binary"), 0o755)
	plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	journal := filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations")))
	done := []string{}
	for _, move := range plan.Moves {
		os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(move.To))), 0o755)
		if err := os.Rename(filepath.Join(root, filepath.FromSlash(move.From)), filepath.Join(root, filepath.FromSlash(move.To))); err != nil {
			t.Fatal(err)
		}
		record := recordFileRelocationIn
		if move.Dir {
			record = recordDirectoryRelocationIn
		}
		if err := record(journal, root, move.From, move.To, "layout-migration"); err != nil {
			t.Fatal(err)
		}
		done = append(done, move.From)
	}
	writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: done})
	if err := os.RemoveAll(filepath.Join(root, ".pose", "cache")); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("N8: a deleted cache stopped the resume: %v", err)
	}
	dir, err := instanceLockDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if rel, _ := filepath.Rel(filepath.Join(root, ".pose"), dir); !strings.HasPrefix(rel, "..") {
		t.Fatalf("N3: the writer locks live in the instance: %s", dir)
	}
}

// Batch round 16 of pose-instance-layout-migrator, N1 and N2: the final
// verification binds content that kept its size and time, keeps the
// journal's earlier records, and refuses a record that sends a moved source
// elsewhere.
func TestLayoutMigrationVerifiesContentAndTheJournal(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	moved := func(t *testing.T) (string, LayoutPlan, string) {
		root := layoutFixture(t)
		plan, err := LayoutFor(Store{Root: root}).PlanLayoutMigration()
		if err != nil {
			t.Fatal(err)
		}
		journal := filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations")))
		done := []string{}
		for _, move := range plan.Moves {
			os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(move.To))), 0o755)
			if err := os.Rename(filepath.Join(root, filepath.FromSlash(move.From)), filepath.Join(root, filepath.FromSlash(move.To))); err != nil {
				t.Fatal(err)
			}
			record := recordFileRelocationIn
			if move.Dir {
				record = recordDirectoryRelocationIn
			}
			if err := record(journal, root, move.From, move.To, "layout-migration"); err != nil {
				t.Fatal(err)
			}
			done = append(done, move.From)
		}
		writeJSONFile(t, layoutProgressPath(root), layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: done})
		return root, plan, journal
	}
	refused := func(t *testing.T, root string, plan LayoutPlan, want string) {
		t.Helper()
		if _, err := LayoutFor(Store{Root: root}).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("published or refused for another reason: %v", err)
		}
		if InstanceLayoutVersion(root) != LayoutVersion1 {
			t.Fatal("layout 2 was published")
		}
	}
	t.Run("N1: a content change that kept its size and time", func(t *testing.T) {
		root, plan, _ := moved(t)
		path := filepath.Join(root, filepath.FromSlash(".pose/"+mapLayoutV2("indexes/generations")+"/g1/x.json"))
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(path, []byte("[]"), 0o644)
		os.Chtimes(path, info.ModTime(), info.ModTime())
		refused(t, root, plan, "no longer holds")
	})
	t.Run("N2: an earlier journal record changed", func(t *testing.T) {
		root, plan, journal := moved(t)
		name := relocationEntryName(RelocationEntry{From: "x", To: ".pose/specs/2026-12-02-a.md", Digest: RelocationDirectoryDigest})
		os.WriteFile(filepath.Join(journal, name), []byte(`{"schema_version":1,"from":"x","to":".pose/specs/2026-12-02-a.md","digest":"directory","operation":"m","at":"2026-12-02T00:00:00Z","kind":"directory"}`), 0o644)
		refused(t, root, plan, "no longer holds")
	})
	t.Run("N2: a record that sends a moved source elsewhere", func(t *testing.T) {
		root, plan, journal := moved(t)
		move := plan.Moves[0]
		commit, err := relocationCommit(root)
		if err != nil {
			t.Fatal(err)
		}
		entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: move.From, To: ".pose/elsewhere", Digest: RelocationDirectoryDigest, Operation: "m", At: "2026-12-01T00:00:00Z", Kind: "directory", Commit: commit}
		raw, _ := json.Marshal(entry)
		if err := os.WriteFile(filepath.Join(journal, relocationEntryName(entry)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, root, plan, "conflicts")
	})
	// Batch round 20, MigrationJournalAllRecords: a second record of the
	// same pair that disagrees with the move is not hidden by the first.
	t.Run("a second record of a move's pair with another kind", func(t *testing.T) {
		root, plan, journal := moved(t)
		var move LayoutMove
		for _, m := range plan.Moves {
			if m.Dir {
				move = m
			}
		}
		if move.From == "" {
			t.Fatal("the fixture plans no directory move")
		}
		commit, err := relocationCommit(root)
		if err != nil {
			t.Fatal(err)
		}
		entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: move.From, To: move.To, Digest: "sha256:" + strings.Repeat("0", 64), Operation: "layout-migration", At: "2026-12-01T00:00:00Z", Commit: commit}
		raw, _ := json.Marshal(entry)
		if err := os.WriteFile(filepath.Join(journal, relocationEntryName(entry)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, root, plan, "wrong kind")
	})
	t.Run("a record that sends another source to a move's destination", func(t *testing.T) {
		root, plan, journal := moved(t)
		move := plan.Moves[0]
		commit, err := relocationCommit(root)
		if err != nil {
			t.Fatal(err)
		}
		entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: ".pose/other", To: move.To, Digest: RelocationDirectoryDigest, Operation: "m", At: "2026-12-01T00:00:00Z", Kind: "directory", Commit: commit}
		raw, _ := json.Marshal(entry)
		if err := os.WriteFile(filepath.Join(journal, relocationEntryName(entry)), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		refused(t, root, plan, "the destination of the migration's move")
	})
}

// Batch round 16 of pose-instance-layout-migrator, N3: the checkpoint is read
// confined and bounded: a link to a file elsewhere is not followed, and an
// oversized one is refused.
func TestTheLayoutCheckpointIsReadConfined(t *testing.T) {
	root := layoutFixture(t)
	outside := filepath.Join(t.TempDir(), "elsewhere.json")
	os.WriteFile(outside, []byte(`{"schema_version":1,"plan_digest":"sha256:x"}`), 0o644)
	os.MkdirAll(filepath.Join(root, ".pose", "migrations"), 0o755)
	if err := os.Symlink(outside, layoutProgressPath(root)); err != nil {
		t.Fatal(err)
	}
	if digest, err := PendingLayoutMigration(root); err == nil {
		t.Fatalf("N3: a linked checkpoint was followed: %q", digest)
	}
	os.Remove(layoutProgressPath(root))
	if err := os.WriteFile(layoutProgressPath(root), make([]byte, layoutProgressMaxBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PendingLayoutMigration(root); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("N3: an oversized checkpoint was read: %v", err)
	}
}

// Batch round 16 of pose-instance-layout-migrator, N8, N15, N17: a rule's
// layout-2 spelling sits right after it, before a later override; computing
// the rewrite again adds nothing; a glob that may match a moved path and a
// declaration past the reader's bound are refused before any move.
func TestTheIgnoreRewriteKeepsOrderAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	moves := []LayoutMove{{From: ".pose/indexes/generations", To: ".pose/index/generations"}}
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/transfers/.authority-transfer.lock\n!.pose/transfers/.authority-transfer.lock\n"), 0o644)
	content, changed, err := planIgnoreRewrite(root, moves)
	if err != nil || len(changed) != 2 {
		t.Fatalf("the rewrite: %v %v", changed, err)
	}
	lines := strings.Split(string(content), "\n")
	if lines[1] != ".pose/execution/transfers/.authority-transfer.lock" || lines[3] != "!.pose/execution/transfers/.authority-transfer.lock" {
		t.Fatalf("N8: the added spelling does not precede the override:\n%s", content)
	}
	os.WriteFile(filepath.Join(root, ".gitignore"), content, 0o644)
	if again, changed, err := planIgnoreRewrite(root, moves); err != nil || len(changed) > 0 {
		t.Fatalf("N17: a second rewrite added again: %v\n%s", changed, again)
	}
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/.pose/index*/gen*/\n"), 0o644)
	if _, _, err := planIgnoreRewrite(root, moves); err == nil {
		t.Fatal("N8: an anchored glob matching a moved path was rewritten blindly")
	}
	// A name pattern at any depth that no move renames out of or into its
	// match is kept; one a move's rename changes is refused.
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/**/.*.[0-9]*.tmp\n**/*.lock\n"), 0o644)
	if _, _, err := planIgnoreRewrite(root, moves); err != nil {
		t.Fatalf("N8: a name pattern no move affects was refused: %v", err)
	}
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/**/indexes\n"), 0o644)
	if _, _, err := planIgnoreRewrite(root, []LayoutMove{{From: ".pose/indexes", To: ".pose/index"}}); err == nil {
		t.Fatal("N8: a name pattern a move renames out of was rewritten blindly")
	}
	// A pattern only inside the moved path is rewritten with its prefix.
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/indexes/generations/.*.lock\n"), 0o644)
	if content, _, err := planIgnoreRewrite(root, moves); err != nil || !strings.Contains(string(content), ".pose/index/generations/.*.lock") {
		t.Fatalf("N8: a pattern inside a moved path was not rewritten: %v %s", err, content)
	}
	big := map[string]json.RawMessage{"pad": json.RawMessage(`"` + strings.Repeat("x", 1<<20) + `"`)}
	if _, err := layoutDeclarationCandidate(big); err == nil {
		t.Fatal("N15: a declaration past the reader's bound was accepted")
	}
	if raw, err := layoutDeclarationCandidate(map[string]json.RawMessage{}); err != nil || parseLayoutVersion(raw) != LayoutVersion2 {
		t.Fatalf("a plain declaration was refused: %v", err)
	}
}

// Batch round 16 of pose-instance-layout-migrator, N11: when the first input
// changes before anything moved, the advice to preview again works: the new
// preview's digest applies.
func TestAnUntouchedPlanCanBePreviewedAgain(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil || len(plan.Moves) == 0 {
		t.Fatalf("plan: %v", err)
	}
	// The checkpoint is written, then the first input changes.
	first := filepath.Join(root, filepath.FromSlash(plan.Moves[0].From))
	progress := layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{}}
	raw, _ := json.Marshal(progress)
	os.MkdirAll(filepath.Dir(layoutProgressPath(root)), 0o755)
	os.WriteFile(layoutProgressPath(root), raw, 0o644)
	// A change the next preview still accepts: a record's time.
	changed := false
	filepath.WalkDir(first, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !changed {
			body, _ := os.ReadFile(p)
			if next := strings.Replace(string(body), "2026-12-01T00:00:00Z", "2026-12-01T00:00:01Z", 1); next != string(body) {
				changed = os.WriteFile(p, []byte(next), 0o644) == nil
			} else if !strings.Contains(p, "relocations") {
				changed = os.WriteFile(p, append(body, ' '), 0o644) == nil
			}
		}
		return nil
	})
	if !changed {
		t.Fatalf("the fixture's first input %s was not changed", plan.Moves[0].From)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "preview again") {
		t.Fatalf("a changed input was not refused: %v", err)
	}
	again, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(again.Digest); err != nil {
		t.Fatalf("N11: the new preview did not apply: %v", err)
	}
}

// Batch round 16 of pose-instance-layout-migrator, N13: a journal staging
// file left by an interrupted write is residue, not an input that blocks
// the resume.
func TestJournalStagingResidueDoesNotBlockTheMigration(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	residue := filepath.Join(root, ".pose", "relocations", ".relocation.123.tmp")
	if err := os.WriteFile(residue, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatalf("N13: the staging residue blocked the migration: %v", err)
	}
	moved := filepath.Join(root, ".pose", filepath.FromSlash(mapLayoutV2("relocations")), ".relocation.123.tmp")
	for _, p := range []string{residue, moved} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("N13: the staging residue was kept at %s", p)
		}
	}
}

// Batch round 16 of pose-instance-layout-migrator, N12: an unknown entry
// that appears after the plan is not left behind silently.
func TestAnUnknownLateEntryStopsThePublication(t *testing.T) {
	root := layoutFixture(t)
	if got, err := unreconciledLayoutEntries(root); err != nil || len(got) != 0 {
		t.Fatalf("the fixture has unreconciled entries: %v %v", got, err)
	}
	os.WriteFile(filepath.Join(root, ".pose", "stray.json"), []byte("{}"), 0o644)
	if got, err := unreconciledLayoutEntries(root); err != nil || len(got) != 1 || got[0] != ".pose/stray.json" {
		t.Fatalf("N12: the late unknown entry was not reported: %v %v", got, err)
	}
	// A resume from a checkpoint made before the entry appeared refuses to
	// publish without it.
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	os.Remove(filepath.Join(root, ".pose", "stray.json"))
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(layoutProgress{SchemaVersion: 1, PlanDigest: plan.Digest, Plan: plan, Done: []string{}})
	os.MkdirAll(filepath.Dir(layoutProgressPath(root)), 0o755)
	os.WriteFile(layoutProgressPath(root), raw, 0o644)
	os.WriteFile(filepath.Join(root, ".pose", "stray.json"), []byte("{}"), 0o644)
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err == nil || !strings.Contains(err.Error(), "stray.json") {
		t.Fatalf("N12: layout 2 was published with a late unknown entry: %v", err)
	}
	if InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("N12: layout 2 was declared")
	}
}

// Batch round 16 of pose-instance-layout-migrator, N5: the precondition is
// checked under the writer lease, and a failing one moves nothing.
func TestALayoutPreconditionUnderTheLeaseStopsTheMigration(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	called := false
	_, err = LayoutFor(store).ApplyLayoutMigrationUnder(plan.Digest, func() error {
		called = true
		return errors.New("dirty")
	})
	if !called || err == nil || !strings.Contains(err.Error(), "dirty") {
		t.Fatalf("N5: the precondition did not stop the migration: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "specs")); err != nil || InstanceLayoutVersion(root) != LayoutVersion1 {
		t.Fatal("N5: the migration moved entries after its precondition failed")
	}
}

// Batch round 16 of pose-instance-layout-migrator, N6: when layout 2 is
// published, its writer lock is already held by the migration.
func TestTheLayout2WriterLockIsHeldAcrossPublication(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	busy := false
	layoutBeforePublish = func() {
		f, err := os.OpenFile(filepath.Join(root, ".pose", filepath.FromSlash(mapLayoutV2("transfers")), ".authority-transfer.lock"), os.O_RDWR, 0)
		if err != nil {
			return
		}
		defer f.Close()
		if unlock, err := lockSpecTransferFile(f); err != nil {
			busy = true
		} else {
			unlock()
		}
	}
	defer func() { layoutBeforePublish = nil }()
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	if !busy {
		t.Fatal("N6: the layout-2 writer lock was free when layout 2 was published")
	}
}

// Batch round 16 of pose-instance-layout-migrator, N4: a journal record that
// conflicts with a move of the plan stops the migration before anything
// moves.
func TestAConflictingJournalRecordStopsTheMigrationFirst(t *testing.T) {
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	root := layoutFixture(t)
	store := Store{Root: root}
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	last := plan.Moves[len(plan.Moves)-1]
	if err := recordDirectoryRelocationIn(filepath.Join(root, ".pose", "relocations"), root, last.From, ".pose/elsewhere", "m"); err != nil {
		t.Fatal(err)
	}
	plan, err = LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	// The preview lists the conflict (batch round 23, N6Preview), and the
	// apply refuses before anything moves.
	listed := false
	for _, c := range plan.Conflicts {
		listed = listed || strings.HasPrefix(c, "journal: ")
	}
	if !listed {
		t.Fatalf("N6Preview: the preview did not list the conflicting record: %v", plan.Conflicts)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err == nil {
		t.Fatalf("N4: the conflicting record did not stop the migration")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(plan.Moves[0].From))); err != nil {
		t.Fatalf("N4: the migration moved %s before finding the conflict", plan.Moves[0].From)
	}
}

// Batch round 28, N11PendingUpdatePreview: a checkpoint the apply would
// refuse is not reported as one a preview would resume.
func TestAnInvalidCheckpointIsNotPending(t *testing.T) {
	root := layoutFixture(t)
	os.MkdirAll(filepath.Join(root, ".pose", "migrations"), 0o755)
	if err := os.WriteFile(layoutProgressPath(root), []byte(`{"schema_version":1,"plan_digest":"sha256:x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if digest, err := PendingLayoutMigration(root); err == nil {
		t.Fatalf("N11PendingUpdatePreview: an invalid checkpoint is pending: %q", digest)
	}
}
