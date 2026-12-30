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
	policy    proofPolicy
	snapshots readSnapshots
	memoHits  *atomic.Int64
	view      *reviewOperationView
	inventory *reviewInventoryBudget
}

func inventoryForRead(files Files, view *reviewOperationView, inventory *reviewInventoryBudget) *reviewInventoryBudget {
	if inventory != nil && operationRetired(files, view) {
		inventory = nil
	}
	return reviewInventory(files, inventory)
}

func (c readCapture) withInventory(files Files) readCapture {
	c.inventory = inventoryForRead(files, c.view, c.inventory)
	return c
}

func (c *readCapture) adoptInventory(files Files) {
	if b := adoptOperationInventory(files, c.inventory); b != nil {
		c.inventory = b
	}
}

// WithMemoHits shares a counter across the command's read views. The
// resident memo never owns the counter and a new command supplies its own.
func WithMemoHits[S readInput](input S, hits *atomic.Int64) ProjectRead {
	s := projectRead(input)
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

// Only the clock, observer and cycle boundary survive a fresh observation.
type proofPolicy struct {
	at        *time.Time
	onVerify  func(string)
	ancestors []string
}

// A walk belongs to one verification branch. Pass it explicitly only to
// proof constructors. Producers and guarded callbacks cannot inherit it.
type proofWalk struct {
	reuse      *reviewReuseTraversal
	diagnostic diagnosticContext
}

// readContinuation carries only state that survives a new audited read.
// Each caller must supply the root and authority for that particular read.
// Never carry a catalogue, index pin, verification traversal or diagnostic.
type readContinuation struct {
	files     Files
	inventory *reviewInventoryBudget
	memoHits  *atomic.Int64
	policy    proofPolicy
}

func continuationFor(s ProjectRead) readContinuation {
	return readContinuation{
		files: s.FS, inventory: s.capture.inventory, memoHits: s.capture.memoHits,
		policy: s.capture.policy,
	}
}

func (c readContinuation) begin(root string, binding ProjectBinding) (ProjectRead, *governanceReadView) {
	return beginGovernanceReadView(c.store(root, binding))
}

func (c readContinuation) store(root string, binding ProjectBinding) ProjectRead {
	return ProjectRead{
		Root: root, FS: c.files, Federation: binding,
		capture: readCapture{inventory: c.inventory, memoHits: c.memoHits, policy: c.policy},
	}
}

// readInput is closed to prevent callers from substituting a resolver or
// reconstructing a captured read from only its filesystem.
type readInput interface{ Store | ProjectRead }

func projectRead[S readInput](input S) ProjectRead {
	switch s := any(input).(type) {
	case Store:
		return ProjectRead{Root: s.Root, FS: s.FS}
	case ProjectRead:
		return s
	default:
		panic("unreachable read input")
	}
}
