package pose

import "testing"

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
	c := reviewCapture{view: &reviewOperationView{}}.withInventory(NativeFiles())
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
