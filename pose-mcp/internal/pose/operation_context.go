package pose

import "sync/atomic"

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

// readCapture keeps the inventory allowance with the view that owns it.
// Multiple coordinators can adopt the same allowance for a single operation.
type readCapture struct {
	snapshots readSnapshots
	memoHits  *atomic.Int64
	view      *reviewOperationView
	inventory *reviewInventoryBudget
}

func (c readCapture) withInventory(files Files) readCapture {
	if c.inventory != nil && operationRetired(files, c.view) {
		c.inventory = nil
	}
	c.inventory = reviewInventory(files, c.inventory)
	return c
}

func (c *readCapture) adoptInventory(files Files) {
	if b := adoptOperationInventory(files, c.inventory); b != nil {
		c.inventory = b
	}
}

// WithMemoHits shares a counter across the command's read views. The
// resident memo never owns the counter and a new command supplies its own.
func WithMemoHits(s Store, hits *atomic.Int64) Store {
	s.capture.memoHits = hits
	return s
}

// Allocate a private catalogue for this producer, preserving absent authority.
func (b ProjectBinding) withSpecSnapshots() ProjectBinding {
	if b.Resolver != nil {
		pinned := b.Resolver.WithSpecSnapshots()
		b.Resolver = &pinned
	}
	return b
}

// A fresh observation retires the diagnostic cache and trace. The ancestry
// still belongs to the caller's dependency walk and prevents recursive proof.
type closeoutContext struct {
	ancestors  []string
	diagnostic diagnosticContext
}
