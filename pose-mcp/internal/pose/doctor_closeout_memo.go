package pose

import (
	"sync"
	"time"
)

const (
	doctorMemoMaxEntries      = 2048
	doctorMemoMaxVisited      = 256
	doctorMemoMaxTotalVisited = 32768
)

// This memo belongs only to CloseoutReviewsOwed's callback, not to the Store
// or even to the surrounding review operation. It retains only approvals:
// terminal verification also turns some errors into false, so false is never
// cached. An incomplete trace, a cycle or a project crossing disqualifies all
// enclosing computations. Limits fall back to the original verifier.
type doctorCloseoutMemo struct {
	mu      sync.Mutex
	view    *reviewOperationView
	at      time.Time
	closed  bool
	entries map[string]doctorCloseoutEntry
	visited int
	// Test observation of real verifier invocations; never substitutes a result.
	onCompute func(string)
}

type doctorCloseoutEntry struct{ visited []string }

type doctorCloseoutTrace struct {
	mu      sync.Mutex
	visited map[string]bool
	cut     bool
}

// AggregateDependencyClosed traces aggregate crossings. Remote spec proofs
// also use source stores, with their own clocks; exclude them before retaining
// an approval. The manifest keeps the named identity, so resolve its canonical
// destination too (a local name can redirect to another project). This reads
// through the same bound resolver snapshots and capture as the verifier.
func (s closeoutDependencies) traceDoctorCloseoutSources(state CloseoutState) {
	if s.closeoutTrace == nil || !state.Terminal || state.FederatedAcceptance == nil {
		return
	}
	for _, dep := range state.FederatedAcceptance.Manifest.Dependencies {
		resolved := s.resolver.Resolve(s.project, dep.Ref)
		identity := resolved.Identity
		if resolved.CanonicalIdentity != nil {
			identity = *resolved.CanonicalIdentity
		}
		if !resolved.Resolved || identity.Project != s.project {
			s.closeoutTrace.visit("", true)
			return
		}
	}
}

func (t *doctorCloseoutTrace) visit(scope string, cut bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cut = t.cut || cut
	if scope == "" || t.visited[scope] {
		return
	}
	if len(t.visited) >= doctorMemoMaxVisited {
		t.cut = true
		return
	}
	t.visited[scope] = true
}

func (t *doctorCloseoutTrace) snapshot() ([]string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	visited := make([]string, 0, len(t.visited))
	for scope := range t.visited {
		visited = append(visited, scope)
	}
	return visited, t.cut
}

func (t *doctorCloseoutTrace) merge(visited []string, cut bool) {
	t.visit("", cut)
	for _, scope := range visited {
		t.visit(scope, false)
	}
}

func withDoctorCloseoutMemo[R any](s ProjectRead, bind func(ProjectRead, proofWalk) R, run func(R)) {
	// Local review expiry/trust checks in this diagnostic observe the instant
	// the query starts (or its explicitly supplied review clock). They still
	// use current authority and the normal final input audit. The next query
	// gets a fresh clock and capture; this is no extension of a review budget.
	// Remote proofs keep their original clock handling and are not memoized.
	var walk proofWalk
	if s.capture.view == nil || !s.capture.view.matches(s.Root, FilesOrNative(s.FS), s.Federation) ||
		s.Federation.Resolver == nil || s.Federation.Resolver.Roots == nil ||
		s.Federation.Resolver.Authorize != nil {
		// A dynamic authorization callback must be asked on every traversal.
		run(bind(s, walk))
		return
	}
	// Fallback retains its existing clock semantics, including a live clock.
	s = atReviewTime(s, reviewClock(s.capture.policy.at))
	m := &doctorCloseoutMemo{view: s.capture.view, at: reviewClock(s.capture.policy.at), entries: map[string]doctorCloseoutEntry{}}
	walk.diagnostic.memo = m
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.closed, m.entries, m.visited = true, nil, 0
	}()
	run(bind(s, walk))
}

// A memo belongs to the diagnostic query. Its trace follows only one
// recursive branch, so changing that trace must not mutate sibling lookups.
type diagnosticContext struct {
	memo  *doctorCloseoutMemo
	trace *doctorCloseoutTrace
}

type receiptLookup struct {
	context   diagnosticContext
	ancestors []string
	eligible  func(*doctorCloseoutMemo) bool
	compute   func(string, *doctorCloseoutTrace) (bool, error)
}

func receiptLookupInWalk(s ProjectRead, walk proofWalk) receiptLookup {
	return receiptLookup{
		context: walk.diagnostic, ancestors: s.capture.policy.ancestors,
		eligible: func(m *doctorCloseoutMemo) bool {
			if s.capture.view != m.view || !m.view.matches(s.Root, FilesOrNative(s.FS), s.Federation) || s.capture.policy.at == nil || !s.capture.policy.at.Equal(m.at) ||
				s.Federation.Resolver == nil || s.Federation.Resolver.Authorize != nil {
				return false
			}
			view, _ := governanceReadViewFromFiles(FilesOrNative(s.FS))
			if view == nil {
				return false
			}
			view.mu.Lock()
			defer view.mu.Unlock()
			return !view.closed
		},
		compute: func(ref string, trace *doctorCloseoutTrace) (bool, error) {
			child := walk
			child.diagnostic.trace = trace
			return aggregateInWalk(s, child).computeClosedByReceipt(ref)
		},
	}
}

func (r receiptLookup) closed(ref string) (bool, error) {
	m := r.context.memo
	if m == nil || !r.eligible(m) {
		// A child under an incompatible context cannot leave a reusable parent.
		r.context.trace.visit("", true)
		return r.compute(ref, r.context.trace)
	}
	key := m.view.root + "\x00" + m.view.project + "\x00" + ref
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return r.compute(ref, r.context.trace)
	}
	entry, hit := m.entries[key]
	if hit {
		for _, ancestor := range r.ancestors {
			for _, visited := range entry.visited {
				if ancestor == visited {
					hit = false
					break
				}
			}
			if !hit {
				break
			}
		}
	}
	m.mu.Unlock()
	if hit {
		r.context.trace.merge(entry.visited, false)
		return true, nil
	}
	parent := r.context.trace
	trace := &doctorCloseoutTrace{visited: map[string]bool{}}
	trace.visit(ref, false)
	// Never hold a memo/trace lock (or Once) over recursive verification.
	if m.onCompute != nil {
		m.onCompute(ref)
	}
	closed, err := r.compute(ref, trace)
	visited, cut := trace.snapshot()
	parent.merge(visited, cut || err != nil)
	if closed && err == nil && !cut {
		m.mu.Lock()
		if _, exists := m.entries[key]; !m.closed && !exists &&
			len(m.entries) < doctorMemoMaxEntries && m.visited+len(visited) <= doctorMemoMaxTotalVisited {
			m.entries[key] = doctorCloseoutEntry{visited: visited}
			m.visited += len(visited)
		}
		m.mu.Unlock()
	}
	return closed, err
}
