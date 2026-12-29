package pose

// ProjectBinding pairs a project identity with its authorized resolver.
// A nil resolver permits environment lookup where the operation allows it.
// An explicitly supplied empty resolver must never widen that authority.
type ProjectBinding struct {
	ProjectID string
	Resolver  *ArtifactResolver
}

// Each producer gets its own resolver and captured files. Keep the original
// project identity and authorization callback, but discard stale snapshots.
func (b ProjectBinding) forProducer(files Files, op *governanceReadViewOperation, producer string) ProjectBinding {
	if b.Resolver == nil {
		return b
	}
	resolver := *b.Resolver
	resolver.FS = files
	if op != nil {
		resolver.Roots = op.rootsForProducer(resolver.Roots, files, producer)
	} else {
		resolver.Roots = cloneRootsWithFiles(resolver.Roots, files)
	}
	resolver.governanceDepthLimit = 8
	resolver.snapshots = nil
	b.Resolver = &resolver
	return b
}

// readSnapshots is copied by value so a child may replace one pin without
// changing its parent. Both pins expire when the operation is detached.
type readSnapshots struct {
	specs *specSnapshot
	index *IndexGenerationView
}

// reviewCapture keeps the inventory allowance with the view that owns it.
// Multiple coordinators can adopt the same allowance for a single operation.
type reviewCapture struct {
	view      *reviewOperationView
	inventory *reviewInventoryBudget
}

func (c reviewCapture) withInventory(files Files) reviewCapture {
	if c.inventory != nil && operationRetired(files, c.view) {
		c.inventory = nil
	}
	c.inventory = reviewInventory(files, c.inventory)
	return c
}

func (c *reviewCapture) adoptInventory(files Files) {
	if b := adoptOperationInventory(files, c.inventory); b != nil {
		c.inventory = b
	}
}
