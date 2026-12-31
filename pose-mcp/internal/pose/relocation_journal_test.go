package pose

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeRelocated(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Spec pose-instance-relocation-journal R1, R2: a recorded path resolves to
// where the journal moved it, while the content keeps its digest.
func TestRelocatedPathsResolveThroughTheJournal(t *testing.T) {
	root := relocationRepo(t)
	store := ProjectRead{Root: root}
	writeRelocated(t, root, "new/a.transcript", "sealed bytes")
	if _, err := Evidence(store).RecordRelocation("old/a.transcript", "new/a.transcript", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	if got, err := Evidence(store).ResolveRelocatedPath("old/a.transcript"); err != nil || got != "new/a.transcript" {
		t.Fatalf("resolved %q %v", got, err)
	}
	// A second move chains.
	writeRelocated(t, root, "newer/a.transcript", "sealed bytes")
	os.Remove(filepath.Join(root, "new/a.transcript"))
	if _, err := Evidence(store).RecordRelocation("new/a.transcript", "newer/a.transcript", "archive"); err != nil {
		t.Fatal(err)
	}
	if got, err := Evidence(store).ResolveRelocatedPath("old/a.transcript"); err != nil || got != "newer/a.transcript" {
		t.Fatalf("chained %q %v", got, err)
	}
	// Recording the same move again is idempotent.
	if _, err := Evidence(store).RecordRelocation("new/a.transcript", "newer/a.transcript", "archive"); err != nil {
		t.Fatal(err)
	}
	// Changed content at the destination is refused.
	writeRelocated(t, root, "newer/a.transcript", "tampered")
	if _, err := Evidence(store).ResolveRelocatedPath("old/a.transcript"); err == nil {
		t.Fatal("tampered content resolved")
	}
	// An unrecorded missing path stays missing.
	if _, err := Evidence(store).ResolveRelocatedPath("never/was"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unrecorded path: %v", err)
	}
}

// R3: two moves of the same path to different places conflict; moves of
// different paths do not.
func TestRelocationJournalFindsDivergentMoves(t *testing.T) {
	root := relocationRepo(t)
	store := ProjectRead{Root: root}
	writeRelocated(t, root, "x/one", "1")
	writeRelocated(t, root, "y/one", "1")
	writeRelocated(t, root, "x/two", "2")
	if _, err := Evidence(store).RecordRelocation("a/one", "x/one", "m"); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).RecordRelocation("a/two", "x/two", "m"); err != nil {
		t.Fatalf("an independent move conflicted: %v", err)
	}
	if _, err := Evidence(store).RecordRelocation("a/one", "y/one", "m"); !errors.Is(err, ErrRelocationConflict) {
		t.Fatalf("a divergent move was accepted: %v", err)
	}
	// A divergent entry merged from another branch is found on resolve.
	merged := RelocationEntry{SchemaVersion: 1, From: "a/one", To: "y/one", Digest: relocationDigest([]byte("1")), Operation: "m", At: "2026-12-02T00:00:00Z"}
	raw, _ := json.Marshal(merged)
	writeRelocated(t, root, RelocationsDir+"/"+relocationEntryName(merged), string(raw))
	if _, err := Evidence(store).ResolveRelocatedPath("a/one"); !errors.Is(err, ErrRelocationConflict) {
		t.Fatalf("a merged divergence resolved: %v", err)
	}
	// An unrelated source's conflict does not stop another path (batch
	// review, conflict-handling).
	if got, err := Evidence(store).ResolveRelocatedPath("a/two"); err != nil || got != "x/two" {
		t.Fatalf("an unrelated conflict stopped another path: %q %v", got, err)
	}
	// A file moved again with other content does not resolve the first path
	// to the new bytes (batch review, chain-digest).
	writeRelocated(t, root, "z/two", "changed")
	if _, err := Evidence(store).RecordRelocation("x/two", "z/two", "m"); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(root, "x", "two"))
	if _, err := Evidence(store).ResolveRelocatedPath("a/two"); err == nil {
		t.Fatal("a chain whose content changed resolved")
	}
	// An entry whose name is not its move, or whose path is not canonical,
	// makes the journal unreadable (batch review, unsafe-path-validation).
	writeRelocated(t, root, RelocationsDir+"/forged.json", string(raw))
	if _, err := Evidence(store).ReadRelocations(); err == nil {
		t.Fatal("an entry not named by its move was read")
	}
	os.Remove(filepath.Join(root, filepath.FromSlash(RelocationsDir), "forged.json"))
	// Every new entry names the commit it was made on (missing-commit).
	entries, err := Evidence(store).ReadRelocations()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.SchemaVersion == relocationEntrySchema && !relocationCommitPattern.MatchString(e.Commit) {
			t.Fatalf("an entry without its commit: %+v", e)
		}
	}
	// A path outside the project is refused.
	if _, err := Evidence(store).RecordRelocation("../escape", "x/one", "m"); err == nil {
		t.Fatal("an escaping path was recorded")
	}
}

// R4: the journal is an index input.
func TestRelocationsAreAnIndexInput(t *testing.T) {
	root := relocationRepo(t)
	before, ok := IndexInputBindingIn(NativeFiles(), root, "relocations")
	if !ok {
		t.Fatal("no relocations binding")
	}
	writeRelocated(t, root, "x/one", "1")
	if _, err := Evidence((ProjectRead{Root: root})).RecordRelocation("a/one", "x/one", "m"); err != nil {
		t.Fatal(err)
	}
	after, _ := IndexInputBindingIn(NativeFiles(), root, "relocations")
	if before == after {
		t.Fatal("a recorded move did not change the binding")
	}
}

// relocationRepo is a repository with one commit: every move is bound to the
// commit it was made on.
func relocationRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root
}

// Spec pose-instance-relocation-journal R2 (batch review missing-readers):
// a bundle subject path the engine moved is read through the journal, with
// the same digest; a move that cannot be followed is reported, not missing.
func TestBundleSubjectReadsFollowTheJournal(t *testing.T) {
	root := relocationRepo(t)
	store := ProjectRead{Root: root}
	writeRelocated(t, root, "moved/lib.go", "package lib\n")
	if _, err := Evidence(store).RecordRelocation("src/lib.go", "moved/lib.go", "m"); err != nil {
		t.Fatal(err)
	}
	got, err := reviewMaterialFor(Evidence(store)).reviewBundleFileDigest("src/lib.go", ChangeSet{}, DeliveryIntegrityGraph{}, nil)
	if err != nil || got != digestBytes([]byte("package lib\n")) {
		t.Fatalf("a moved subject path: %q %v", got, err)
	}
	writeRelocated(t, root, "moved/lib.go", "package lib // edited\n")
	if _, err := reviewMaterialFor(Evidence(store)).reviewBundleFileDigest("src/lib.go", ChangeSet{}, DeliveryIntegrityGraph{}, nil); err == nil || !strings.Contains(err.Error(), "cannot be followed") {
		t.Fatalf("a move whose content changed was not reported: %v", err)
	}
}

// Batch review round 3 (journal-precedence): in layout 2 a file at the
// layout spelling of a recorded path never bypasses the journal: a move the
// journal records, whose destination no longer holds its digest, is refused
// by the bundle subject reader.
func TestAMappedFileDoesNotBypassTheJournal(t *testing.T) {
	root := relocationRepo(t)
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "project.json"), []byte(`{"schema_version":1,"project_id":"p","layout_version":2}`), 0o644)
	ForgetInstanceLayoutVersion(root)
	store := ProjectRead{Root: root}
	recorded := ".pose/reports/history/a.jsonl"
	mapped := ResolveInstanceRef(root, recorded)
	if mapped == recorded {
		t.Skip("layout 2 does not map this path in this build")
	}
	writeRelocated(t, root, mapped, "sealed bytes")
	if _, err := Evidence(store).RecordRelocation(recorded, mapped, "layout-migration"); err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, mapped, "tampered")
	if _, err := reviewMaterialFor(Evidence(store)).reviewBundleFileDigest(recorded, ChangeSet{}, DeliveryIntegrityGraph{}, nil); err == nil || !strings.Contains(err.Error(), "relocated") {
		t.Fatalf("a mapped file bypassed the journal: %v", err)
	}
}

// Batch review round 3 (journal-directory-confinement, journal-lock-takeover):
// a journal directory that leads out of the project is neither written nor
// read, and the journal lock lives in the instance cache, not beside the
// versioned entries.
func TestTheRelocationJournalStaysInsideTheProject(t *testing.T) {
	root := relocationRepo(t)
	outside := t.TempDir()
	journal := InstancePath(root, "relocations")
	os.MkdirAll(filepath.Dir(journal), 0o755)
	if err := os.Symlink(outside, journal); err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, "new/a.transcript", "sealed bytes")
	if _, err := Evidence((ProjectRead{Root: root})).RecordRelocation("old/a.transcript", "new/a.transcript", "m"); err == nil {
		t.Fatal("a journal outside the project was written")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("entries were written outside the project: %v", entries)
	}
	if _, err := Evidence((ProjectRead{Root: root})).ReadRelocations(); err == nil {
		t.Fatal("a journal outside the project was read")
	}
	os.Remove(journal)
	if _, err := Evidence((ProjectRead{Root: root})).RecordRelocation("old/a.transcript", "new/a.transcript", "m"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(journal)
	for _, e := range entries {
		if strings.Contains(e.Name(), "lock") {
			t.Fatalf("the journal lock was left beside the entries: %s", e.Name())
		}
	}
}

// Batch review round 3 of pose-instance-relocation-journal: the same move
// recorded on two branches merges without a conflict and reads as one move
// (journal-equivalent-branch-conflict); a recorded move whose destination is
// gone is an error, not an absence (journal-missing-destination); a source
// recorded as both a file and a directory move conflicts for its descendants
// (journal-conflicting-directory-kind).
func TestRelocationJournalEdgeCases(t *testing.T) {
	root := relocationRepo(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	writeRelocated(t, root, "new/a.txt", "content")
	git("add", "-A")
	git("commit", "-qm", "destination")
	git("branch", "side")
	store := ProjectRead{Root: root}
	if _, err := Evidence(store).RecordRelocation("old/a.txt", "new/a.txt", "m"); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "record on main")
	git("checkout", "-q", "side")
	git("commit", "-q", "--allow-empty", "-m", "another commit on side")
	if _, err := Evidence(store).RecordRelocation("old/a.txt", "new/a.txt", "m"); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "record on side")
	git("checkout", "-q", "-")
	git("merge", "-q", "--no-edit", "side")
	if got, err := Evidence(store).ResolveRelocatedPath("old/a.txt"); err != nil || got != "new/a.txt" {
		t.Fatalf("after the merge: %q %v", got, err)
	}

	os.Remove(filepath.Join(root, "new", "a.txt"))
	if _, err := Evidence(store).ResolveRelocatedPath("old/a.txt"); !errors.Is(err, ErrRelocationDestinationMissing) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing destination: %v", err)
	}

	// A merge can bring a file record and a directory record of one source,
	// which no single publication allows: write the file record as a merge
	// would leave it.
	if err := recordDirectoryRelocationIn(InstancePath(root, "relocations"), root, "tree-old", "tree-new", "m"); err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, "tree-file", "f")
	digest, err := digestConfined(NativeFiles(), root, "tree-file")
	if err != nil {
		t.Fatal(err)
	}
	commit, _ := relocationCommit(root)
	fileEntry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: "tree-old", To: "tree-file", Digest: digest, Operation: "m", At: "2026-12-04T00:00:00Z", Commit: commit}
	raw, _ := json.MarshalIndent(fileEntry, "", "  ")
	os.WriteFile(filepath.Join(InstancePath(root, "relocations"), relocationEntryName(fileEntry)), raw, 0o644)
	writeRelocated(t, root, "tree-new/y.txt", "y")
	if _, err := Evidence(store).ResolveRelocatedPath("tree-old/y.txt"); !errors.Is(err, ErrRelocationConflict) {
		t.Fatalf("a source moved as a file and a directory resolved a descendant: %v", err)
	}
}

// Batch review round 3, attestation-evidence-relocation: a delivery results
// file the engine moved is read where the journal says it is now.
// Batch round 30, J12Output: a results move to a file that is not a results
// file of the instance is not followed, so validation never writes over it.
func TestAResultsMoveOutsideTheInstanceIsNotFollowed(t *testing.T) {
	root := relocationRepo(t)
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "policy", "delivery.json"), []byte(`{"schema_version":1,"results_path":".pose/results/delivery-validation.json"}`), 0o644)
	writeRelocated(t, root, "docs/unrelated.md", "keep\n")
	if _, err := Evidence((ProjectRead{Root: root})).RecordRelocation(".pose/results/delivery-validation.json", "docs/unrelated.md", "m"); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadDeliveryPolicyIn(NativeFiles(), root)
	if err == nil || policy.ResultsPath == "docs/unrelated.md" {
		t.Fatalf("J12Output: the results path followed a move out of the instance: %q %v", policy.ResultsPath, err)
	}
	// Batch round 31, J13Output: a move to a file of the same name in an
	// unrelated directory of the instance is not followed either.
	other := relocationRepo(t)
	os.MkdirAll(filepath.Join(other, ".pose", "policy"), 0o755)
	os.WriteFile(filepath.Join(other, ".pose", "policy", "delivery.json"), []byte(`{"schema_version":1,"results_path":".pose/results/delivery-validation.json"}`), 0o644)
	writeRelocated(t, other, ".pose/fixtures/delivery-validation.json", `{"results":[]}`)
	if _, err := Evidence((ProjectRead{Root: other})).RecordRelocation(".pose/results/delivery-validation.json", ".pose/fixtures/delivery-validation.json", "m"); err != nil {
		t.Fatal(err)
	}
	if policy, err := LoadDeliveryPolicyIn(NativeFiles(), other); err == nil || policy.ResultsPath == ".pose/fixtures/delivery-validation.json" {
		t.Fatalf("J13Output: the results path followed a move to an unrelated instance file: %q %v", policy.ResultsPath, err)
	}
	// Batch round 32, N1402: nor to one that shares both the file's and its
	// directory's names.
	third := relocationRepo(t)
	os.MkdirAll(filepath.Join(third, ".pose", "policy"), 0o755)
	os.WriteFile(filepath.Join(third, ".pose", "policy", "delivery.json"), []byte(`{"schema_version":1,"results_path":".pose/results/delivery-validation.json"}`), 0o644)
	writeRelocated(t, third, ".pose/fixtures/results/delivery-validation.json", `{"results":[]}`)
	if _, err := Evidence((ProjectRead{Root: third})).RecordRelocation(".pose/results/delivery-validation.json", ".pose/fixtures/results/delivery-validation.json", "m"); err != nil {
		t.Fatal(err)
	}
	if policy, err := LoadDeliveryPolicyIn(NativeFiles(), third); err == nil || policy.ResultsPath == ".pose/fixtures/results/delivery-validation.json" {
		t.Fatalf("N1402: the results path followed a move to a fixture sharing its names: %q %v", policy.ResultsPath, err)
	}
}

func TestTheDeliveryResultsPathFollowsTheJournal(t *testing.T) {
	root := relocationRepo(t)
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "policy", "delivery.json"), []byte(`{"schema_version":1,"results_path":".pose/results/delivery-validation.json"}`), 0o644)
	writeRelocated(t, root, ".pose/archive/results/delivery-validation.json", `{"results":[]}`)
	if _, err := Evidence((ProjectRead{Root: root})).RecordRelocation(".pose/results/delivery-validation.json", ".pose/archive/results/delivery-validation.json", "m"); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadDeliveryPolicyIn(NativeFiles(), root)
	if err != nil || policy.ResultsPath != ".pose/archive/results/delivery-validation.json" {
		t.Fatalf("the results path did not follow the journal: %q %v", policy.ResultsPath, err)
	}
	// A validation rewrites the results where they now are; the policy keeps
	// loading (batch round 14, results-refresh-breaks-policy-load).
	writeRelocated(t, root, ".pose/archive/results/delivery-validation.json", `{"results":[{"name":"refreshed"}]}`)
	policy, err = LoadDeliveryPolicyIn(NativeFiles(), root)
	if err != nil || policy.ResultsPath != ".pose/archive/results/delivery-validation.json" {
		t.Fatalf("a refreshed results file broke the policy: %q %v", policy.ResultsPath, err)
	}
	// A sealed read of the same path still holds the moved bytes to their
	// digest.
	if _, err := Evidence((ProjectRead{Root: root})).ResolveRelocatedPath(".pose/results/delivery-validation.json"); err == nil {
		t.Fatal("a sealed read accepted content the move did not carry")
	}
}

// Batch round 14 of pose-instance-relocation-journal: the journal is confined
// before its directory is created, so a linked ancestor never creates it
// outside the project (journal-directory-created-before-confinement).
func TestTheJournalIsConfinedBeforeItIsCreated(t *testing.T) {
	root := relocationRepo(t)
	outside := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	if err := os.Symlink(outside, filepath.Join(root, ".pose", "linked")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".pose", "linked", "relocations")
	if _, err := publishRelocationEntry(root, dir, RelocationEntry{SchemaVersion: relocationEntrySchema, From: ".pose/a", To: ".pose/b", Digest: RelocationDirectoryDigest, Kind: "directory", Operation: "m", At: "2026-12-08T00:00:00Z", Commit: strings.Repeat("a", 40)}); err == nil || !strings.Contains(err.Error(), "not inside the project") {
		// A valid entry, so the refusal is the confinement's, not the
		// entry's validation (batch round 26, R8ConfinementFixture).
		t.Fatalf("a journal through a linked ancestor was not refused by its confinement: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "relocations")); !os.IsNotExist(err) {
		t.Fatal("the journal directory was created outside the project")
	}
}

// Batch review round 3 of pose-instance-path-resolver,
// historical-fragment-tree-ambiguous: a tagged tree holding a directory in
// both layout spellings is refused, never listed by one of them.
func TestAHistoricalDirectoryFollowsTheTreeDeclaration(t *testing.T) {
	root := relocationRepo(t)
	dir := ".pose/changelogs/unreleased"
	alt := OtherLayoutSpelling(dir)
	if alt == dir {
		t.Skip("the layouts spell this directory alike")
	}
	writeRelocated(t, root, dir+"/a.md", "a")
	writeRelocated(t, root, alt+"/b.md", "b")
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "both"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	head, _ := relocationCommit(root)
	// A layout-1 tree lists its layout-1 directory, whatever the other
	// spelling holds (batch round 16 of pose-instance-path-resolver, P2-N7).
	names, exists, err := gitTreeNames(root, head, alt)
	if err != nil || !exists || len(names) != 1 || !strings.HasSuffix(names[0], "a.md") {
		t.Fatalf("P2-N7: the layout-1 directory was not listed: %v %v %v", names, exists, err)
	}
}

// Batch round 16 of pose-instance-layout-migrator, N14: a path that moved
// only with its directory and later left it is an absence at the
// destination it would have had, so a historical fallback can look it up;
// a path the journal recorded itself keeps the hard error.
func TestAnInheritedDestinationThatLeftIsAnAbsence(t *testing.T) {
	root := relocationRepo(t)
	store := ProjectRead{Root: root}
	writeRelocated(t, root, "new/dir/kept.md", "kept")
	journal := filepath.Join(root, ".pose", "relocations")
	if err := recordDirectoryRelocationIn(journal, root, "old/dir", "new/dir", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	got, err := Evidence(store).ResolveRelocatedPath("old/dir/archived.md")
	var inherited *InheritedDestinationMissing
	if !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &inherited) || got != "new/dir/archived.md" {
		t.Fatalf("N14: an inherited destination that left is not an absence at its destination: %q %v", got, err)
	}
	writeRelocated(t, root, "new/file.md", "body")
	if _, err := Evidence(store).RecordRelocation("old/file.md", "new/file.md", "m"); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(root, "new", "file.md"))
	if _, err := Evidence(store).ResolveRelocatedPath("old/file.md"); !errors.Is(err, ErrRelocationDestinationMissing) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("N14: a recorded file move lost its hard error: %v", err)
	}
	if err := recordDirectoryRelocationIn(journal, root, "old/gone", "new/gone", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).ResolveRelocatedPath("old/gone"); !errors.Is(err, ErrRelocationDestinationMissing) || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("N14: a recorded directory move lost its hard error: %v", err)
	}
}

// Batch round 30, J12Operation: a schema 2 entry with no operation is
// refused at the write and read boundaries (R1).
func TestASchema2EntryNamesItsOperation(t *testing.T) {
	entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: "a.md", To: "b.md", Digest: "sha256:" + strings.Repeat("0", 64), Commit: strings.Repeat("a", 40), At: "2026-12-12T00:00:00Z"}
	if err := validateRelocationEntry(entry); err == nil {
		t.Fatal("J12Operation: a blank operation was accepted")
	}
	entry.Operation = "m"
	if err := validateRelocationEntry(entry); err != nil {
		t.Fatalf("a named operation was refused: %v", err)
	}
}
