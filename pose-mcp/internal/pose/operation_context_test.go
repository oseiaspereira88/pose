package pose

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestProjectBindingIsolatesProducerSnapshots(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := newGovernanceReadView(root, NativeFiles()).filesFor("test")
	resolver := ArtifactResolver{Roots: NewRoots(RootsConfig{DefaultRoot: root, DefaultProjectID: "local"}), Authorize: func(id string) bool { return id == "local" }}.WithSpecSnapshots()
	original := ProjectBinding{ProjectID: "local", Resolver: &resolver}
	bound := original.forProducer(files, nil, "test")
	if bound.ProjectID != "local" || bound.Resolver == nil || bound.Resolver == original.Resolver || bound.Resolver.Roots == resolver.Roots || bound.Resolver.FS != files {
		t.Fatal("producer did not receive its own resolver and captured roots")
	}
	if bound.Resolver.Authorize == nil || bound.Resolver.Authorize("foreign") || !bound.Resolver.Authorize("local") {
		t.Fatal("rebinding changed project authorization")
	}
	if bound.Resolver.snapshots != nil || resolver.snapshots == nil || resolver.FS != nil {
		t.Fatal("producer inherited snapshots or mutated its parent")
	}
	for _, r := range []*ArtifactResolver{nil, {}} {
		next := (ProjectBinding{Resolver: r}).forProducer(files, nil, "test")
		if (next.Resolver == nil) != (r == nil) || next.Resolver != nil && next.Resolver.Roots != nil {
			t.Fatal("implicit and explicitly empty authority must stay distinct")
		}
	}
}

func TestReviewCaptureRenewsRetiredAllowance(t *testing.T) {
	c := readCapture{view: &reviewOperationView{}}.withInventory(NativeFiles())
	if !c.inventory.take(1) {
		t.Fatal("fresh inventory exhausted")
	}
	child := c.withInventory(NativeFiles())
	if child.inventory != c.inventory {
		t.Fatal("a nested read received a new budget")
	}
	c.view.closed.Store(true)
	next := child.withInventory(NativeFiles())
	if next.inventory == c.inventory || next.inventory.remaining != reviewInventoryAllowance || c.inventory.remaining != reviewInventoryAllowance-1 {
		t.Fatal("retired inventory was reused or reset in place")
	}
}

func TestReadCaptureAndCloseoutLifetimes(t *testing.T) {
	t.Parallel()
	var first, second atomic.Int64
	base := WithMemoHits(WithReviewInventory(Store{Root: t.TempDir()}), &first)
	base.closeout.ancestors = []string{"roadmap:a"}
	base.closeout.diagnostic.memo = &doctorCloseoutMemo{}
	base.capture.snapshots.specs = &specSnapshot{}
	bound := newGovernanceReadView(base.Root, NativeFiles()).bindProducer(base, "test")
	detached := withoutGovernanceReadView(bound)
	for _, v := range []Store{bound, detached} {
		if v.capture.memoHits != &first || v.capture.inventory != base.capture.inventory || v.closeout.diagnostic.memo != nil || len(v.closeout.ancestors) != 1 || v.closeout.ancestors[0] != "roadmap:a" {
			t.Fatal("rebinding lost command state or leaked the diagnostic memo")
		}
	}
	if bound.capture.snapshots.specs != base.capture.snapshots.specs || detached.capture.snapshots.specs != nil {
		t.Fatal("catalogue pin crossed the operation boundary")
	}
	next := WithMemoHits(detached, &second)
	if next.capture.memoHits != &second || base.capture.memoHits != &first || detached.capture.memoHits != &first {
		t.Fatal("command counter escaped its copy")
	}
}

func TestProjectBindingPinsIndependentCatalogues(t *testing.T) {
	t.Parallel()
	original := ProjectBinding{ProjectID: "local", Resolver: &ArtifactResolver{Authorize: func(p string) bool { return p == "local" }}}
	a, b := original.withSpecSnapshots(), original.withSpecSnapshots()
	if original.Resolver.snapshots != nil || a.Resolver.snapshots == nil || b.Resolver.snapshots == nil || a.Resolver.snapshots == b.Resolver.snapshots || a.ProjectID != "local" || a.Resolver.Authorize("foreign") || !a.Resolver.Authorize("local") {
		t.Fatal("producer catalogue shared state or changed authorization")
	}
	if (ProjectBinding{}).withSpecSnapshots().Resolver != nil {
		t.Fatal("absent resolver was synthesized")
	}
}

func TestFileCallbacksUseSuppliedView(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	view := newGovernanceReadView(root, NativeFiles())
	supplied := Store{Root: root, FS: view.filesFor("test")}
	calls := 0
	check := func(path string, files Files) error {
		calls++
		if path != root || files != supplied.FS {
			t.Fatal("callback lost its guarded or audited input")
		}
		return ErrInstanceFileChanged
	}
	if GuardedFiles(nil) != nil || GuardedFiles(check)(supplied) != ErrInstanceFileChanged {
		t.Fatal("guard callback contract changed")
	}
	actions := actionProjectionFor(supplied)
	worker := obligationProducer{name: "action-requests", run: func() ([]Obligation, error) { return nil, check(actions.root, actions.files) }}
	_, err := worker.run()
	if calls != 2 || err != ErrInstanceFileChanged {
		t.Fatal("projection lost its callback error")
	}
}

// Keep the read boundary explicit, including the inputs used to resume a
// scope or to compute index material in isolation.
func TestReadCoordinatorsDoNotRetainStore(t *testing.T) {
	t.Parallel()
	store := reflect.TypeOf(Store{})
	for _, value := range []any{obligationProducer{}, actionProjection{}, federatedProofReader{}, obligationProducerInputs{}, ObligationReader{}, governanceReadViewRoot{}, governanceReadViewOperation{}, reviewOperationView{}, reviewScopeSource{}, readContinuation{}, reviewReader{}, specFileSource{}, IndexReader{}, Roots{}, guardedProject{}, governanceRootVectorFiles{}, governanceRootFile{}} {
		typ := reflect.TypeOf(value)
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			ft := field.Type
			for ft.Kind() == reflect.Pointer || ft.Kind() == reflect.Map || ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array {
				ft = ft.Elem()
			}
			if ft == store {
				t.Errorf("%s.%s retains Store", typ, field.Name)
			}
		}
	}
}

func TestReviewScopeResumesOriginalInputs(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	var hits atomic.Int64
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	original := WithMemoHits(WithReviewInventory(atReviewTime(Store{Root: root}, now)), &hits)
	original.closeout.ancestors = []string{"roadmap:ancestor"}
	var observed string
	original.review.onVerify = func(scope string) { observed = scope }
	err := WithReviewCoordinator(original, func(shared Store) error {
		// Caller-local mutations are not the source of the next scope.
		shared.capture.inventory = nil
		shared.capture.memoHits = nil
		shared.capture.snapshots.index = &IndexGenerationView{}
		shared.review = reviewContext{reuse: newReviewReuseTraversal()}
		shared.closeout = closeoutContext{diagnostic: diagnosticContext{memo: &doctorCloseoutMemo{}}}
		return WithReviewScopeOperationView(shared, func(scoped Store) error {
			if scoped.Root != root || scoped.Federation.Resolver != nil || scoped.Federation.ProjectID != shared.Federation.ProjectID {
				t.Fatal("scope widened the original binding")
			}
			if scoped.capture.inventory != original.capture.inventory || scoped.capture.memoHits != &hits || scoped.review.at != original.review.at || scoped.review.onVerify == nil || !reflect.DeepEqual(scoped.closeout.ancestors, original.closeout.ancestors) {
				t.Fatal("scope lost command inputs")
			}
			if scoped.capture.snapshots.index != nil || scoped.review.reuse != nil || scoped.closeout.diagnostic.memo != nil || scoped.capture.view == shared.capture.view {
				t.Fatal("scope borrowed a local cache or review view")
			}
			scoped.review.onVerify("spec:child")
			return nil
		})
	})
	if err != nil || observed != "spec:child" {
		t.Fatalf("scope observer=%q err=%v", observed, err)
	}
}

func TestOrdinaryReviewViewCannotOpenScope(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	var refused error
	_ = WithReviewOperationView(Store{Root: root}, func(shared Store) {
		refused = WithReviewScopeOperationView(shared, func(Store) error { t.Fatal("ordinary view granted a coordinator scope"); return nil })
	})
	if refused == nil {
		t.Fatal("ordinary view did not reject scope")
	}
}

func TestObligationProducerInputsShareOnlyPinnedGeneration(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	resolver := ArtifactResolver{Authorize: func(id string) bool { return id == "local" }}.WithSpecSnapshots()
	base := withSpecSnapshot(Store{Root: root, Federation: ProjectBinding{ProjectID: "local", Resolver: &resolver}})
	base.capture.snapshots.index = &IndexGenerationView{}
	reader := ObligationsFor(base)
	view := newGovernanceReadView(root, NativeFiles())
	a := reader.openProducer(reader.producerInputs(view, "readiness"))
	b := reader.openProducer(reader.producerInputs(view, "closeout"))
	if a.FS == b.FS || a.capture.snapshots.specs == b.capture.snapshots.specs || a.Federation.Resolver.snapshots == b.Federation.Resolver.snapshots {
		t.Fatal("workers share an observation or spec catalogue")
	}
	for _, worker := range []Store{a, b} {
		pins := worker.capture.snapshots
		r := worker.Federation.Resolver
		if pins.index != base.capture.snapshots.index || pins.specs == nil || pins.specs == base.capture.snapshots.specs || r.snapshots == nil || r.snapshots == resolver.snapshots {
			t.Fatal("worker lost the index pin or reused a parent catalogue")
		}
		if r.FS != worker.FS || !r.Authorize("local") || r.Authorize("peer") {
			t.Fatal("worker lost its audited files or expanded authorization")
		}
	}
}

func TestObligationProducerContextLifetimes(t *testing.T) {
	t.Parallel()
	now := time.Now()
	base := WithReviewInventory(Store{Root: t.TempDir(), Federation: ProjectBinding{ProjectID: "local", Resolver: &ArtifactResolver{Authorize: func(project string) bool { return project == "local" }}}})
	base.review = reviewContext{at: &now, reuse: newReviewReuseTraversal()}
	base.closeout.ancestors = []string{"roadmap:parent"}
	base.closeout.diagnostic.memo = &doctorCloseoutMemo{}
	base.capture.view = &reviewOperationView{}
	reader := ObligationsFor(base)
	view := newGovernanceReadView(base.Root, NativeFiles())
	child := reader.openProducer(reader.producerInputs(view, "closeout"))
	if child.Federation.ProjectID != "local" || child.Federation.Resolver.Authorize("peer") || !child.Federation.Resolver.Authorize("local") {
		t.Fatal("producer changed project authority")
	}
	if child.capture.inventory != base.capture.inventory || child.review.at != &now || !reflect.DeepEqual(child.closeout.ancestors, base.closeout.ancestors) {
		t.Fatal("producer lost its inventory, clock or closeout ancestry")
	}
	if child.capture.view != nil || child.review.reuse != nil || child.closeout.diagnostic.memo != nil {
		t.Fatal("producer inherited a review traversal or diagnostic")
	}
	if base.capture.view == nil || base.review.reuse == nil || base.closeout.diagnostic.memo == nil {
		t.Fatal("producer cleared parent state")
	}
}
