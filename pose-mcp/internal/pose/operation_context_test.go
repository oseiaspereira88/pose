package pose

import (
	"sync/atomic"
	"testing"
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
	_, err := obligationFiles(func(path string, files Files) ([]Obligation, error) { return nil, check(path, files) })(supplied)
	if calls != 2 || err != ErrInstanceFileChanged {
		t.Fatal("projection lost its callback error")
	}
}
