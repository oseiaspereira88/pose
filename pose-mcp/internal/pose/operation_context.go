package pose

import (
	"sync/atomic"
	"time"
)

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

// readContinuation carries only state that survives a new audited read.
// Each caller must supply the root and authority for that particular read.
// Never carry a catalogue, index pin, verification traversal or diagnostic.
type readContinuation struct {
	files     Files
	inventory *reviewInventoryBudget
	memoHits  *atomic.Int64
	at        *time.Time
	onVerify  func(string)
	ancestors []string
}

func continuationFor(s Store) readContinuation {
	return readContinuation{
		files: s.FS, inventory: s.capture.inventory, memoHits: s.capture.memoHits,
		at: s.review.at, onVerify: s.review.onVerify, ancestors: s.closeout.ancestors,
	}
}

func (c readContinuation) begin(root string, binding ProjectBinding) (Store, *governanceReadView) {
	return beginGovernanceReadView(c.store(root, binding))
}

func (c readContinuation) store(root string, binding ProjectBinding) Store {
	return Store{
		Root: root, FS: c.files, Federation: binding,
		capture:  readCapture{inventory: c.inventory, memoHits: c.memoHits},
		review:   reviewContext{at: c.at, onVerify: c.onVerify},
		closeout: closeoutContext{ancestors: c.ancestors},
	}
}
