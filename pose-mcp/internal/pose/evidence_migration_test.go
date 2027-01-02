package pose

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// approvedLayoutTwoFixture is a delegated review concluded and approved in
// the ledgers of before, in an instance migrated to layout 2 and committed.
func approvedLayoutTwoFixture(t *testing.T) (runProvenanceFixture, ReviewRun, ReviewConclusion) {
	t.Helper()
	f, draftPath := conclusionFixture(t)
	if err := os.WriteFile(draftPath, []byte(draftFrom(t, approvedBundleAttestation(f.bundle, "agent:reviewer"), nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := dispatchConclusion(t, f, "the typed conclusion")
	conclusion, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now())
	if err != nil || conclusion.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	commitKeyedFixture(t, f.store.Root, "review")
	plan, err := LayoutFor(f.store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(f.store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	commitKeyedFixture(t, f.store.Root, "layout 2")
	return f, run, conclusion
}

func commitKeyedFixture(t *testing.T, root, msg string) {
	t.Helper()
	snapshotTestGit(t, root, "add", "-A")
	snapshotTestGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

// listedDirFiles counts the listings of one directory.
type listedDirFiles struct {
	Files
	dir   string
	lists int
}

func (f *listedDirFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	if strings.HasSuffix(filepath.ToSlash(name), f.dir) {
		f.lists++
	}
	return f.Files.ReadDir(name)
}

// Spec pose-evidence-ledgers-keyed-by-scope R4, R5: the keyed migration
// moves every record into its bundle's directory, resumes when interrupted,
// records one keyed journal entry per ledger, and what was approved stays
// approved, found through the paths its records recorded.
func TestTheKeyedMigrationMovesResumesAndKeepsTheApproval(t *testing.T) {
	f, run, conclusion := approvedLayoutTwoFixture(t)
	root := f.store.Root
	store := Store{Root: root}
	before, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Provenance(store).VerifyReviewRunProofAsSealed(run.RunID, conclusion.ProofID); err != nil {
		t.Fatalf("the proof before: %v", err)
	}
	plan, err := Evidence(store).PlanEvidenceMigration()
	if err != nil || len(plan.Moves) == 0 || len(plan.Conflicts) != 0 || len(plan.Unplaced) != 0 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	bundleDir := path.Join(".pose/evidence/spec/backend", f.bundle.BundleID)
	runDir := path.Join(bundleDir, "runs", run.RunID)
	// Interrupt: halfway through, a destination holds other bytes.
	last := plan.Moves[len(plan.Moves)-1]
	blocker := filepath.Join(root, filepath.FromSlash(last.To))
	evidenceBeforeMove = func(i int, _ EvidenceMove) {
		if i == len(plan.Moves)/2 {
			os.MkdirAll(filepath.Dir(blocker), 0o755)
			os.WriteFile(blocker, []byte("other"), 0o644)
		}
	}
	_, err = Evidence(store).ApplyEvidenceMigration(plan.Digest)
	evidenceBeforeMove = nil
	if err == nil {
		t.Fatal("a destination holding other bytes did not stop the migration")
	}
	if pending, err := Evidence(store).PendingEvidenceMigration(); err != nil || pending != plan.Digest {
		t.Fatalf("the interrupted plan is not pending: %q %v", pending, err)
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).ApplyEvidenceMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	if pending, _ := Evidence(store).PendingEvidenceMigration(); pending != "" {
		t.Fatal("the checkpoint was left")
	}
	for _, rel := range []string{bundleDir + "/bundle.json", bundleDir + "/attestations/" + conclusion.Attestation + ".json", runDir + "/record.json", runDir + "/transcript", runDir + "/witness.json", runDir + "/proofs/" + conclusion.ProofID + ".json", bundleDir + "/conclusions/" + run.RunID + ".json"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
	for _, v1 := range evidenceLedgers {
		if _, err := os.Stat(InstancePath(root, v1)); err == nil {
			t.Errorf("the ledger %s was left", v1)
		}
	}
	entries, err := Evidence(store).ReadRelocations()
	if err != nil {
		t.Fatal(err)
	}
	keyed := 0
	for _, e := range entries {
		if e.Kind == RelocationKeyedKind {
			keyed++
		}
	}
	if keyed != len(plan.Ledgers) {
		t.Fatalf("%d keyed journal entries for %d ledgers", keyed, len(plan.Ledgers))
	}
	commitKeyedFixture(t, root, "keyed")
	after, err := Verification(store).VerifyReviewBundle("spec:backend")
	if err != nil || after.Approved != before.Approved || strings.Join(after.Blockers, ";") != strings.Join(before.Blockers, ";") {
		t.Fatalf("the verdict changed: before %v %v, after %v %v (%v)", before.Approved, before.Blockers, after.Approved, after.Blockers, err)
	}
	if _, err := Provenance(store).VerifyReviewRunProofAsSealed(run.RunID, conclusion.ProofID); err != nil {
		t.Fatalf("the proof after the migration: %v", err)
	}
	if runs, lost, err := ReviewRuns(store).ReadReviewRunsOfScope("spec:backend"); err != nil || len(lost) != 0 || len(runs) != 2 {
		t.Fatalf("scope runs: %d %v %v", len(runs), lost, err)
	}
	// The whole read follows each run's moved paths, and lists the bundle's
	// runs for its index and its own pass alone, not once for each path.
	counted := &listedDirFiles{Files: NativeFiles(), dir: path.Join(bundleDir, "runs")}
	if runs, lost, err := ReviewRuns(Store{Root: root, FS: counted}).ReadReviewRuns(""); err != nil || len(lost) != 0 || len(runs) != 2 || counted.lists > 2 {
		t.Fatalf("every run: %d %v %v, listed %d time(s)", len(runs), lost, err, counted.lists)
	}
	// The path the sealed record recorded leads to the keyed transcript.
	if moved, err := Evidence(store).ResolveRelocatedPath(run.TranscriptPath); err != nil || moved != runDir+"/transcript" {
		t.Fatalf("%s resolves to %q %v", run.TranscriptPath, moved, err)
	}
	findings, err := ReviewRuns(store).ReviewRunHistoryFindings()
	if err != nil || strings.Contains(strings.Join(findings, "\n"), "immutable review evidence changed") {
		t.Fatalf("history: %v %v", findings, err)
	}
	if again, err := Evidence(store).PlanEvidenceMigration(); err != nil || len(again.Moves) != 0 {
		t.Fatalf("a second plan: %+v %v", again, err)
	}
	// A spec that declared the attestation where it was before still finds
	// it: the delivery graph follows the keyed rule (found migrating
	// pose-dist).
	relocations := LoadRelocationsIn(NativeFiles(), root)
	tracked := strings.Fields(snapshotTestGit(t, root, "ls-files"))
	claims := []ArtifactClaim{{Spec: "backend", Action: "created", Path: ".pose/review-attestations/" + conclusion.Attestation + ".json"}}
	graph := BuildDeliveryIntegrityWithJournalIn(NativeFiles(), nil, claims, nil, tracked, ArtifactPolicy{LayoutVersion: LayoutVersion2}, nil, nil, relocations)
	for _, finding := range graph.Findings {
		if strings.Contains(finding.Message, "not tracked at the selected head") {
			t.Fatalf("the declared attestation of before is lost: %+v", finding)
		}
	}
	relocated := false
	for _, edge := range graph.Edges {
		relocated = relocated || (edge.Type == "relocated-to" && edge.To == "artifact:"+bundleDir+"/attestations/"+conclusion.Attestation+".json")
	}
	if !relocated {
		t.Fatalf("no relocated-to edge to the keyed attestation: %+v", graph.Edges)
	}
}

// R4: a record whose bundle is not known stays where it is, and is listed.
func TestAnUnplacedRecordStaysAndIsListed(t *testing.T) {
	f, _, _ := approvedLayoutTwoFixture(t)
	stray := InstancePath(f.store.Root, "review-attestations/rva-00000000000000ff.json")
	if err := os.WriteFile(stray, []byte(`{"bundle_id":"rvb-00000000000000ee"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	commitKeyedFixture(t, f.store.Root, "stray")
	plan, err := Evidence(f.store).PlanEvidenceMigration()
	if err != nil || len(plan.Unplaced) != 1 || !strings.HasSuffix(plan.Unplaced[0], "rva-00000000000000ff.json") {
		t.Fatalf("plan: %+v %v", plan.Unplaced, err)
	}
	if _, err := Evidence(f.store).ApplyEvidenceMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Fatalf("the unplaced record moved: %v", err)
	}
}

// R4: a layout-1 instance is migrated by layout first.
func TestTheKeyedMigrationNeedsLayoutTwo(t *testing.T) {
	_, store := reviewBundleFixture(t)
	if _, err := Evidence(store).PlanEvidenceMigration(); err == nil || !strings.Contains(err.Error(), "migrate the layout first") {
		t.Fatalf("layout 1: %v", err)
	}
}

// R5: the rule resolves only after the journal records the ledger's move,
// and a resumed apply that finds the move recorded records it once.
func TestTheRuleWaitsForTheJournalAndAResumeRecordsOnce(t *testing.T) {
	f, run, _ := approvedLayoutTwoFixture(t)
	store := Store{Root: f.store.Root}
	plan, err := Evidence(store).PlanEvidenceMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).ApplyEvidenceMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	recorded, err := Evidence(store).ReadRelocations()
	if err != nil {
		t.Fatal(err)
	}
	stamps := map[string]RelocationEntry{}
	for _, e := range recorded {
		stamps[e.From] = e
	}
	time.Sleep(1100 * time.Millisecond)
	// Interrupted after the journal, before the checkpoint went: resumed.
	raw, _ := json.MarshalIndent(plan, "", "  ")
	if err := os.WriteFile(InstancePath(store.Root, Evidence(store).evidenceCheckpointRel()), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(store).ApplyEvidenceMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	entries, err := Evidence(store).ReadRelocations()
	if err != nil {
		t.Fatal(err)
	}
	keyed := []string{}
	for _, e := range entries {
		if e.Kind == RelocationKeyedKind {
			keyed = append(keyed, e.From)
		}
	}
	if len(keyed) != len(plan.Ledgers) {
		t.Fatalf("a resume recorded the ledgers again: %v", keyed)
	}
	for _, e := range entries {
		if e != stamps[e.From] {
			t.Fatalf("a resume rewrote the journal entry of %s: %+v, was %+v", e.From, e, stamps[e.From])
		}
	}
	// Without the journal's word, a recorded path of before is not moved.
	for _, e := range entries {
		if e.Kind == RelocationKeyedKind && strings.HasSuffix(e.From, "review-runs") {
			if err := os.Remove(filepath.Join(InstancePath(store.Root, "relocations"), relocationEntryName(e))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if moved, err := Evidence(store).ResolveRelocatedPath(run.TranscriptPath); err == nil {
		t.Fatalf("%s resolved to %s without the journal", run.TranscriptPath, moved)
	}
}

// R4: a keyed journal entry moves a ledger into the keyed tree, never
// elsewhere.
func TestAKeyedEntryLeadsOnlyIntoTheKeyedTree(t *testing.T) {
	entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: ".pose/review/runs", To: KeyedEvidenceRoot, Kind: RelocationKeyedKind, Digest: RelocationKeyedDigest, Operation: keyedEvidenceOperation, Commit: strings.Repeat("a", 40)}
	if err := validateRelocationEntry(entry); err != nil {
		t.Fatal(err)
	}
	entry.To = ".pose/elsewhere"
	if err := validateRelocationEntry(entry); err == nil {
		t.Fatal("a keyed entry into another tree was accepted")
	}
	entry.To, entry.Digest = KeyedEvidenceRoot, "sha256:"+strings.Repeat("0", 64)
	if err := validateRelocationEntry(entry); err == nil {
		t.Fatal("a keyed entry with a content digest was accepted")
	}
}
