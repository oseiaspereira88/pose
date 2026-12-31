package pose

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// keyedFixture seals a bundle of spec:backend with one attestation, then
// keeps both where the keyed layout keeps them.
func keyedFixture(t *testing.T) (ProjectRead, ReviewBundle, ReviewAttestation) {
	t.Helper()
	store, bundle, now := retentionFixture(t)
	atts, err := ReviewArchiveFor(store).ListReviewAttestations(bundle.BundleID)
	if err != nil || len(atts) != 1 {
		t.Fatalf("attestations %v %v", atts, err)
	}
	_ = now
	moveToKeyed(t, store.Root, bundle.Path, ".pose/evidence/spec/backend/"+bundle.BundleID+"/bundle.json")
	moveToKeyed(t, store.Root, atts[0].Path, ".pose/evidence/spec/backend/"+bundle.BundleID+"/attestations/"+atts[0].AttestationID+".json")
	return store, bundle, atts[0]
}

func moveToKeyed(t *testing.T, root, from, to string) {
	t.Helper()
	dst := filepath.Join(root, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, filepath.FromSlash(ResolveInstanceRef(root, from))), dst); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceDirectoriesAreNamedByScope(t *testing.T) {
	for scope, want := range map[string]string{
		"spec:a":           ".pose/evidence/spec/a/rvb-0123456789abcdef",
		"roadmap:r":        ".pose/evidence/roadmap/r/rvb-0123456789abcdef",
		"milestone:r/core": ".pose/evidence/milestone/r/core/rvb-0123456789abcdef",
	} {
		got, err := EvidenceBundleRel(scope, "rvb-0123456789abcdef")
		if err != nil || got != want {
			t.Errorf("%s: %q %v, want %s", scope, got, err, want)
		}
	}
	for _, bad := range []string{"spec:../x", "batch:a", "milestone:r", "spec:a/b"} {
		if _, err := EvidenceScopeRel(bad); err == nil {
			t.Errorf("%s names a directory", bad)
		}
	}
	if _, err := EvidenceBundleRel("spec:a", "rvb-../../../etc"); err == nil {
		t.Error("an invalid bundle id names a directory")
	}
}

// Spec pose-evidence-ledgers-keyed-by-scope R1, R2: a keyed bundle and its
// attestations are read by scope, by bundle and by id, at their keyed paths.
func TestKeyedEvidenceIsReadByScopeBundleAndID(t *testing.T) {
	store, bundle, att := keyedFixture(t)
	read, err := ReviewArchiveFor(store).ReadReviewBundles("spec:backend")
	if err != nil || len(read.Bundles) != 1 || read.Bundles[0].BundleID != bundle.BundleID || len(read.Coverage.Losses) != 0 {
		t.Fatalf("scope read: %+v %v", read, err)
	}
	keyedDir := ".pose/evidence/spec/backend/" + bundle.BundleID
	if read.Bundles[0].Path != keyedDir+"/bundle.json" {
		t.Fatalf("bundle path %s", read.Bundles[0].Path)
	}
	if all, err := ReviewArchiveFor(store).ReadReviewBundles(""); err != nil || len(all.Bundles) != 1 {
		t.Fatalf("global read: %+v %v", all, err)
	}
	if other, err := ReviewArchiveFor(store).ReadReviewBundles("spec:other"); err != nil || len(other.Bundles) != 0 {
		t.Fatalf("another scope reads the bundle: %+v %v", other, err)
	}
	if loaded, err := Evidence(store).LoadReviewBundle(bundle.BundleID); err != nil || loaded.Path != keyedDir+"/bundle.json" {
		t.Fatalf("load by id: %+v %v", loaded.Path, err)
	}
	atts, err := ReviewArchiveFor(store).ReadReviewAttestations(bundle.BundleID)
	if err != nil || len(atts.Attestations) != 1 || atts.Attestations[0].Path != keyedDir+"/attestations/"+att.AttestationID+".json" {
		t.Fatalf("attestations of the bundle: %+v %v", atts, err)
	}
	if all, err := ReviewArchiveFor(store).ReadReviewAttestations(""); err != nil || len(all.Attestations) != 1 {
		t.Fatalf("every attestation: %+v %v", all, err)
	}
	if loaded, err := Evidence(store).LoadReviewAttestation(att.AttestationID); err != nil || loaded.BundleID != bundle.BundleID {
		t.Fatalf("attestation by id: %+v %v", loaded, err)
	}
}

// R3: a record kept under another scope or bundle than its own is a loss,
// never the record of the directory it is in.
func TestMisplacedKeyedEvidenceIsALoss(t *testing.T) {
	store, bundle, att := keyedFixture(t)
	from := ".pose/evidence/spec/backend/" + bundle.BundleID
	to := ".pose/evidence/spec/other/" + bundle.BundleID
	if err := os.MkdirAll(filepath.Join(store.Root, ".pose/evidence/spec/other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(store.Root, from), filepath.Join(store.Root, to)); err != nil {
		t.Fatal(err)
	}
	other, err := ReviewArchiveFor(store).ReadReviewBundles("spec:other")
	if err != nil || len(other.Bundles) != 0 || len(other.Coverage.Losses) != 1 {
		t.Fatalf("a misplaced bundle: %+v %v", other, err)
	}
	if own, err := ReviewArchiveFor(store).ReadReviewBundles("spec:backend"); err != nil || len(own.Bundles) != 0 {
		t.Fatalf("own scope: %+v %v", own, err)
	}
	// An attestation of another bundle in this bundle's directory.
	if err := os.Rename(filepath.Join(store.Root, to), filepath.Join(store.Root, from)); err != nil {
		t.Fatal(err)
	}
	stray := strings.Replace(bundle.BundleID, bundle.BundleID[4:8], "ffff", 1)
	strayDir := filepath.Join(store.Root, ".pose/evidence/spec/backend", stray, "attestations")
	if err := os.MkdirAll(strayDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(store.Root, from, "attestations", att.AttestationID+".json")
	if err := os.Rename(src, filepath.Join(strayDir, att.AttestationID+".json")); err != nil {
		t.Fatal(err)
	}
	all, err := ReviewArchiveFor(store).ReadReviewAttestations("")
	if err != nil || len(all.Attestations) != 0 || len(all.Coverage.Losses) != 1 {
		t.Fatalf("an attestation kept with another bundle: %+v %v", all, err)
	}
	if err := os.RemoveAll(filepath.Join(store.Root, ".pose/evidence/spec/backend", stray)); err != nil {
		t.Fatal(err)
	}
	// Something that is no keyed directory is reported, not skipped.
	if err := os.WriteFile(filepath.Join(store.Root, ".pose/evidence/spec/backend/notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if read, err := ReviewArchiveFor(store).ReadReviewBundles("spec:backend"); err != nil || len(read.Coverage.Losses) == 0 {
		t.Fatalf("a stray entry: %+v %v", read, err)
	}
}

// R3: the ledger directories of before are still read beside the keyed ones.
func TestLegacyAndKeyedEvidenceAreReadTogether(t *testing.T) {
	store, bundle, _ := keyedFixture(t)
	now := time.Date(2026, 8, 13, 13, 0, 0, 0, time.UTC)
	writeReviewFixture(t, store.Root, "api/server.go", "package api\n\nfunc Ready() bool { return false }\n")
	second, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	if second.BundleID == bundle.BundleID || !strings.Contains(second.Path, "review-bundles/") {
		t.Fatalf("second bundle %s at %s", second.BundleID, second.Path)
	}
	read, err := ReviewArchiveFor(store).ReadReviewBundles("spec:backend")
	if err != nil || len(read.Bundles) != 2 {
		t.Fatalf("both layouts: %+v %v", read, err)
	}
}

// R1: with keyed writes on, a layout-2 instance keeps a new bundle and its
// attestation in the bundle's directory.
func TestANewBundleStartsItsKeyedDirectory(t *testing.T) {
	store, _, now := retentionFixture(t)
	defer func(was bool) { keyedEvidenceWrites = was }(keyedEvidenceWrites)
	keyedEvidenceWrites = true
	defer func(was bool) { layoutV2ReadersReady = was }(layoutV2ReadersReady)
	layoutV2ReadersReady = true
	if _, err := os.Stat(filepath.Join(store.Root, ".git")); err != nil {
		snapshotTestGit(t, store.Root, "init", "-q")
	}
	snapshotTestGit(t, store.Root, "add", "-A")
	snapshotTestGit(t, store.Root, "commit", "-q", "-m", "fixture")
	plan, err := LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, store.Root, "api/server.go", "package api\n\nfunc Ready() bool { return false }\n")
	snapshotTestGit(t, store.Root, "add", "-A")
	snapshotTestGit(t, store.Root, "commit", "-q", "-m", "change")
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	dir := path.Join(".pose/evidence/spec/backend", bundle.BundleID)
	if bundle.Path != dir+"/bundle.json" {
		t.Fatalf("new bundle at %s", bundle.Path)
	}
	if _, err := os.Stat(filepath.Join(store.Root, filepath.FromSlash(bundle.Path))); err != nil {
		t.Fatal(err)
	}
	att, err := Attestations(store).RecordReviewAttestation(approvedBundleAttestation(bundle, "agent:test-review"), now.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if att.Path != dir+"/attestations/"+att.AttestationID+".json" {
		t.Fatalf("attestation at %s", att.Path)
	}
	if _, err := os.Stat(filepath.Join(store.Root, filepath.FromSlash(att.Path))); err != nil {
		t.Fatal(err)
	}
}

// R5: the record of a bundle moved by the layout and keyed migrations was
// added by its first commit, not by a move: an anchor after that commit does
// not precede the record.
func TestTheApprovalAnchorFindsTheRecordsFirstAddition(t *testing.T) {
	store, bundle, _ := keyedFixture(t)
	root := store.Root
	keyed := filepath.Join(root, ".pose/evidence/spec/backend", bundle.BundleID, "bundle.json")
	raw, err := os.ReadFile(keyed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, ".pose/evidence")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		snapshotTestGit(t, root, "init", "-q")
	}
	place := func(rel, msg string) string {
		for _, old := range []string{".pose/review-bundles", ".pose/evidence"} {
			os.RemoveAll(filepath.Join(root, old))
		}
		writeReviewFixture(t, root, rel, string(raw))
		snapshotTestGit(t, root, "add", "-A")
		snapshotTestGit(t, root, "commit", "-q", "-m", msg)
		return strings.TrimSpace(snapshotTestGit(t, root, "rev-parse", "HEAD"))
	}
	place(".pose/review-bundles/"+bundle.BundleID+".json", "add")
	moved := place(".pose/evidence/review-bundles/"+bundle.BundleID+".json", "layout move")
	place(".pose/evidence/spec/backend/"+bundle.BundleID+"/bundle.json", "keyed move")
	git := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	}
	if approvalEvidenceFor(store).approvalAnchorPrecedesRecord(git, bundle.BundleID, moved) {
		t.Fatal("an anchor after the record's addition was taken for one before it")
	}
	first := strings.TrimSpace(snapshotTestGit(t, root, "rev-list", "--max-parents=0", "HEAD"))
	if !approvalEvidenceFor(store).approvalAnchorPrecedesRecord(git, bundle.BundleID, first) {
		t.Fatal("the root commit does not precede the record")
	}
}

// R3: one bundle kept under two scopes is neither scope's.
func TestABundleKeptUnderTwoScopesIsNeithers(t *testing.T) {
	store, bundle, _ := keyedFixture(t)
	from := filepath.Join(store.Root, ".pose/evidence/spec/backend", bundle.BundleID, "bundle.json")
	raw, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, store.Root, ".pose/evidence/spec/other/"+bundle.BundleID+"/bundle.json", string(raw))
	if _, err := Evidence(store).LoadReviewBundle(bundle.BundleID); err == nil {
		t.Fatal("a bundle kept under two scopes was loaded by its id")
	}
	all, err := ReviewArchiveFor(store).ReadReviewBundles("")
	if err != nil || len(all.Bundles) != 0 || len(all.Coverage.Losses) < 2 {
		t.Fatalf("global read: %+v %v", all, err)
	}
}

// The ledger can enumerate a scope using only its file view and limits.
// An exhausted scan must never install a partial answer in the shared cache.
func TestEvidenceLedgerScanBudget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const id = "rvb-0123456789abcdef"
	dir := filepath.Join(root, ".pose", "evidence", "spec", "demo", id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ledger := EvidenceLedger{root: root, files: NativeFiles(), keyedScan: &keyedScanCache{values: map[string]any{}}}
	if _, err := ledger.keyedEvidence(); err != errLedgerSelectionLimit {
		t.Fatalf("exhausted scan: %v", err)
	}
	ledger.budget = ledgerSelectionBudget{records: 1, input: 4096, text: 4096}
	index, err := ledger.keyedEvidence()
	if err != nil || index.Bundles[id].Scope != "spec:demo" {
		t.Fatalf("retry: %+v, %v", index, err)
	}
	other := ledger
	other.root = t.TempDir()
	empty, err := other.keyedEvidence()
	if err != nil || len(empty.Bundles) != 0 {
		t.Fatalf("another root reused the scan: %+v, %v", empty, err)
	}
}
