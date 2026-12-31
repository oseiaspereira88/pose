package pose

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// countLedgerComputations counts every computation of a memoized ledger
// value by the kind of value (the key's first field).
func countLedgerComputations(t *testing.T) func() map[string]int {
	t.Helper()
	var mu sync.Mutex
	counts := map[string]int{}
	keys := map[string]int{}
	original := ledgerMemoComputed
	ledgerMemoComputed = func(key string) {
		mu.Lock()
		counts[strings.SplitN(key, "\x00", 2)[0]]++
		keys[key]++
		mu.Unlock()
	}
	t.Cleanup(func() { ledgerMemoComputed = original })
	return func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]int{}
		for kind, n := range counts {
			out[kind] = n
		}
		for key, n := range keys {
			if n > out["max-per-key"] {
				out["max-per-key"] = n
			}
			_ = key
		}
		return out
	}
}

func ledgerOperation(t *testing.T, store ProjectRead) ProjectRead {
	t.Helper()
	base, view := beginGovernanceReadView(store)
	if view == nil || view.operation == nil {
		t.Fatal("no read-view operation")
	}
	return view.bindProducer(base, "review")
}

// Spec pose-review-ledger-is-read-once-per-operation, R1 and R2: every
// verification of an operation after the first is answered without reading
// or checking the ledger again.
func TestReviewLedgerIsReadOncePerOperation(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	scope := f.bundle.Payload.Scope.Ref
	counts := countLedgerComputations(t)
	scoped := ledgerOperation(t, f.store)
	first, err := Verification(scoped).VerifyReviewBundle(scope)
	if err != nil {
		t.Fatal(err)
	}
	afterFirst := counts()
	for i := 0; i < 3; i++ {
		if _, err := Verification(scoped).VerifyReviewBundle(scope); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ReviewRuns(scoped).ReadReviewRuns(run.BundleID); err != nil {
			t.Fatal(err)
		}
	}
	after := counts()
	if afterFirst["review-runs"] == 0 || afterFirst["transcript"] == 0 || afterFirst["bundle-header"] == 0 {
		t.Fatalf("the first verification read no ledger: %v", afterFirst)
	}
	if after["max-per-key"] != 1 || !reflect.DeepEqual(after, afterFirst) {
		t.Fatalf("later verifications read the ledger again: first %v, after %v", afterFirst, after)
	}
	if !first.Approved {
		t.Fatalf("the fixture's verification is not approved: %v", first.Blockers)
	}
}

// R3: a store with no read-view operation reads the ledger on every call.
func TestReviewLedgerWithoutAnOperationIsReadEveryTime(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	counts := countLedgerComputations(t)
	for i := 0; i < 2; i++ {
		if _, _, err := ReviewRuns(f.store).ReadReviewRuns(run.BundleID); err != nil {
			t.Fatal(err)
		}
	}
	if got := counts()["review-runs"]; got != 2 {
		t.Fatalf("review runs read %d times without an operation, want 2", got)
	}
}

// R4: the answers are the same with and without the memo, a lost record and
// a caller that changes what it was given included.
func TestReviewLedgerMemoAnswersAsAFreshRead(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	scope := f.bundle.Payload.Scope.Ref
	broken := filepath.Join(f.store.Root, filepath.FromSlash(reviewRunsDir), "rrn-0000000000000000.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	freshRuns, freshLost, freshErr := ReviewRuns(f.store).ReadReviewRuns(run.BundleID)
	freshAtt, freshAttErr := ReviewArchiveFor(f.store).ReadReviewAttestations(run.BundleID)
	fresh, freshVerifyErr := Verification(f.store).VerifyReviewBundle(scope)
	scoped := ledgerOperation(t, f.store)
	for i := 0; i < 2; i++ {
		runs, lost, err := ReviewRuns(scoped).ReadReviewRuns(run.BundleID)
		if !reflect.DeepEqual(runs, freshRuns) || !reflect.DeepEqual(lost, freshLost) || (err == nil) != (freshErr == nil) {
			t.Fatalf("read %d: runs or losses differ from a fresh read: lost %v, want %v", i, lost, freshLost)
		}
		if len(runs) > 0 {
			runs[0].RunID = "changed by the caller"
		}
		att, attErr := ReviewArchiveFor(scoped).ReadReviewAttestations(run.BundleID)
		if !reflect.DeepEqual(att, freshAtt) || (attErr == nil) != (freshAttErr == nil) {
			t.Fatalf("read %d: attestations differ from a fresh read", i)
		}
		if len(att.Attestations) > 0 {
			att.Attestations[0].BundleID = "changed by the caller"
		}
		verification, err := Verification(scoped).VerifyReviewBundle(scope)
		if verification.Approved != fresh.Approved || verification.Fresh != fresh.Fresh || !reflect.DeepEqual(verification.Blockers, fresh.Blockers) || (err == nil) != (freshVerifyErr == nil) {
			t.Fatalf("read %d: verification differs from a fresh one: %v, want %v", i, verification.Blockers, fresh.Blockers)
		}
	}
	if len(freshLost) == 0 {
		t.Fatal("the unreadable run was not reported as lost")
	}
}

// Review F1: concurrent misses of one key in one operation compute once.
func TestReviewLedgerMemoComputesOnceForConcurrentMisses(t *testing.T) {
	f, _ := approvedByARunThenDone(t)
	scoped := ledgerOperation(t, f.store)
	var mu sync.Mutex
	computed := 0
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, _, _ := memoizedLedgerRead(FilesOrNative(scoped.FS), "concurrent", func() (int, error) {
				mu.Lock()
				computed++
				mu.Unlock()
				<-release
				return 7, nil
			})
			if value != 7 {
				t.Errorf("a waiter got %d", value)
			}
		}()
	}
	close(release)
	wg.Wait()
	if computed != 1 {
		t.Fatalf("16 concurrent misses computed %d times, want 1", computed)
	}
}

// Review F2 and F3: a caller that changes a nested field of what it was
// given does not change a later answer, and an empty answer keeps its shape.
func TestReviewLedgerMemoGivesIsolatedCopies(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	freshAtt, _ := ReviewArchiveFor(f.store).ReadReviewAttestations(run.BundleID)
	freshNone, _ := ReviewArchiveFor(f.store).ReadReviewAttestations("rvb-0000000000000000")
	freshRuns, _, _ := ReviewRuns(f.store).ReadReviewRuns("")
	scoped := ledgerOperation(t, f.store)
	for i := 0; i < 2; i++ {
		att, _ := ReviewArchiveFor(scoped).ReadReviewAttestations(run.BundleID)
		if !reflect.DeepEqual(att, freshAtt) {
			t.Fatalf("read %d: attestations differ from a fresh read", i)
		}
		if len(att.Attestations) == 0 || len(att.Attestations[0].Criteria) == 0 {
			t.Fatal("the fixture's attestation has no criteria")
		}
		att.Attestations[0].Criteria[0].Disposition = "changed by the caller"
		none, _ := ReviewArchiveFor(scoped).ReadReviewAttestations("rvb-0000000000000000")
		if !reflect.DeepEqual(none, freshNone) || (none.Attestations == nil) != (freshNone.Attestations == nil) {
			t.Fatalf("read %d: an empty answer changed shape: %#v, want %#v", i, none.Attestations, freshNone.Attestations)
		}
		runs, _, _ := ReviewRuns(scoped).ReadReviewRuns("")
		if !reflect.DeepEqual(runs, freshRuns) {
			t.Fatalf("read %d: runs differ from a fresh read", i)
		}
		if len(runs) > 0 {
			runs[0].eventsBytes = append(runs[0].eventsBytes[:0:0], 'x')
			runs[0].Argv = append(runs[0].Argv[:0:0], "changed by the caller")
			if len(runs[0].EnvRemoved) > 0 {
				runs[0].EnvRemoved[0] = "changed by the caller"
			}
			if runs[0].Provenance != nil {
				runs[0].Provenance.Project = "changed by the caller"
			}
		}
	}
	// A scope's runs are copies too, though only the scope's are copied
	// (spec pose-review-runs-are-decoded-once-per-process R2).
	freshScope, _, _ := ReviewRuns(f.store).ReadReviewRunsOfScope(run.Scope)
	if len(freshScope) == 0 {
		t.Fatal("the fixture's scope has no run")
	}
	for i := 0; i < 2; i++ {
		got, _, _ := ReviewRuns(scoped).ReadReviewRunsOfScope(run.Scope)
		if !reflect.DeepEqual(got, freshScope) {
			t.Fatalf("scope read %d: runs differ from a fresh read", i)
		}
		got[0].Status = "changed by the caller"
		got[0].Argv = append(got[0].Argv, "changed by the caller")
		if got[0].Provenance != nil {
			got[0].Provenance.Project = "changed by the caller"
		}
	}
}

// copyReviewRuns copies ReviewRun's unexported fields by name; a field added
// later must be added there too.
func TestCopyReviewRunsCoversEveryUnexportedField(t *testing.T) {
	want := map[string]bool{"sessionForRedaction": true, "eventsBytes": true, "eventsDir": true, "answerSource": true}
	runType := reflect.TypeOf(ReviewRun{})
	for i := 0; i < runType.NumField(); i++ {
		field := runType.Field(i)
		if !field.IsExported() && !want[field.Name] {
			t.Errorf("ReviewRun.%s is unexported and not copied by copyReviewRuns", field.Name)
		}
	}
}

// Review F4: a kept value is not served once the operation's view is
// finalized; the reader fails as a read through a finalized view does.
func TestReviewLedgerMemoIsNotServedAfterTheOperationEnds(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	scoped := ledgerOperation(t, f.store)
	if _, _, err := ReviewRuns(scoped).ReadReviewRuns(run.BundleID); err != nil {
		t.Fatal(err)
	}
	if _, err := ReviewArchiveFor(scoped).ReadReviewAttestations(run.BundleID); err != nil {
		t.Fatal(err)
	}
	view, _ := governanceReadViewFromFiles(FilesOrNative(scoped.FS))
	view.audit()
	if _, _, err := ReviewRuns(scoped).ReadReviewRuns(run.BundleID); !errors.Is(err, errGovernanceReadViewFinalized) {
		t.Fatalf("kept runs served after the operation ended: %v", err)
	}
	if _, err := ReviewArchiveFor(scoped).ReadReviewAttestations(run.BundleID); !errors.Is(err, errGovernanceReadViewFinalized) {
		t.Fatalf("kept attestations served after the operation ended: %v", err)
	}
}

// Review N1 and N2: after the operation ends, a transcript check reports a
// problem and a bundle header reports a read error, as reads would, instead
// of an intact transcript or an unreported omission.
func TestReviewLedgerMemoRefusalsStayVisible(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	scoped := ledgerOperation(t, f.store)
	runs, _, err := ReviewRuns(scoped).ReadReviewRuns(run.BundleID)
	if err != nil || len(runs) == 0 {
		t.Fatalf("runs: %d %v", len(runs), err)
	}
	if problem := runTranscriptsFor(scoped).reviewRunTranscriptIntact(runs[0]); problem != "" {
		t.Fatalf("the fixture's transcript is not intact: %s", problem)
	}
	dir := filepath.Join(f.store.Root, ".pose", "review-bundles")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("bundles: %v", err)
	}
	if observation := readReviewBundleHeader(FilesOrNative(scoped.FS), dir, entries[0].Name()); observation.loss != nil {
		t.Fatalf("the fixture's bundle header has a loss: %+v", observation.loss)
	}
	view, _ := governanceReadViewFromFiles(FilesOrNative(scoped.FS))
	view.audit()
	if problem := runTranscriptsFor(scoped).reviewRunTranscriptIntact(runs[0]); problem == "" {
		t.Fatal("a transcript check after the operation ended reports an intact transcript")
	}
	observation := readReviewBundleHeader(FilesOrNative(scoped.FS), dir, entries[0].Name())
	if observation.loss == nil || observation.loss.Kind != LossReadError {
		t.Fatalf("a header read after the operation ended reports no read error: %+v", observation)
	}
}

// Review N3: two producers that consume the ledger in one operation are both
// attributed a change of it by the final audit.
func TestReviewLedgerMemoAttributesEveryConsumingProducer(t *testing.T) {
	f, run := approvedByARunThenDone(t)
	base, view := beginGovernanceReadView(f.store)
	first := view.bindProducer(base, "producer-a")
	second := view.bindProducer(base, "producer-b")
	for _, s := range []ProjectRead{first, second} {
		if _, _, err := ReviewRuns(s).ReadReviewRuns(run.BundleID); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(f.store.Root, filepath.FromSlash(run.Path))
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, append(raw, ' '), 0o600); err != nil {
		t.Fatal(err)
	}
	audit := view.audit()
	for _, producer := range []string{"producer-a", "producer-b"} {
		if !audit.ChangedProducers[producer] {
			t.Errorf("the audit does not attribute the changed ledger to %s: %v", producer, audit.ChangedProducers)
		}
	}
}

func TestAttentionPolicyParseIsOperationLocal(t *testing.T) {
	root, store := reviewBundleFixture(t)
	want, original, err := loadReviewPolicy(store.Root, FilesOrNative(store.FS))
	if err != nil || len(want.Profiles) == 0 {
		t.Fatal(err, want)
	}
	count := countLedgerComputations(t)
	base, view := beginGovernanceReadView(store)
	scoped := view.bindProducer(base, "start")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, raw, err := loadReviewPolicy(scoped.Root, FilesOrNative(scoped.FS))
			if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(raw, original) {
				t.Errorf("policy mismatch: %v", err)
				return
			}
			got.Profiles["spec"] = "modified"
			raw[0] = '!'
		})
	}
	wg.Wait()
	if n := count()["review-policy"]; n != 1 {
		t.Fatalf("parsed %d times", n)
	}
	closeoutView := view.bindProducer(base, "closeout")
	if _, _, err := loadReviewPolicy(closeoutView.Root, FilesOrNative(closeoutView.FS)); err != nil || count()["review-policy"] != 2 {
		t.Fatal(err, count())
	}
	writeReviewFixture(t, root, ".pose/policy/review.json", "{")
	audit := view.audit()
	if !audit.ChangedProducers["start"] || !audit.ChangedProducers["closeout"] {
		t.Fatalf("changed policy not attributed to both consumers: %v", audit.ChangedProducers)
	}
	freshView := ledgerOperation(t, store)
	if _, _, err := loadReviewPolicy(freshView.Root, FilesOrNative(freshView.FS)); err == nil {
		t.Fatal("a new operation reused the previous policy")
	}
}

func TestReviewArchiveKeepsLossesLocalToTheOperation(t *testing.T) {
	store := ProjectRead{Root: t.TempDir()}
	const id = "rvb-0000000000000001"
	const path = ".pose/review-attestations/rva-00000000000000a1.json"
	writeCoverageFile(t, store.Root, path, `{"schema_version":1,"bundle_id":"`+id+`","decision":"rej`)
	scoped := ledgerOperation(t, store)
	archive := ReviewArchiveFor(scoped)
	read, err := archive.ReadReviewAttestations(id)
	if err != nil || len(read.Coverage.Losses) != 1 || read.Coverage.CompleteFor(id) {
		t.Fatalf("missing loss: %+v, %v", read, err)
	}
	original := read.Coverage.Losses[0].Artifact
	read.Coverage.Losses[0].Artifact = "changed by caller"
	again, err := archive.ReadReviewAttestations(id)
	if err != nil || len(again.Coverage.Losses) != 1 || again.Coverage.Losses[0].Artifact != original {
		t.Fatalf("shared mutable coverage: %+v, %v", again, err)
	}
	view, _ := governanceReadViewFromFiles(FilesOrNative(scoped.FS))
	view.audit()
	if _, err := archive.ReadReviewAttestations(id); !errors.Is(err, errGovernanceReadViewFinalized) {
		t.Fatalf("retired archive returned cached data: %v", err)
	}
}
