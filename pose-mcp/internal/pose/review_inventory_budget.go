package pose

import (
	"io/fs"
	"os"
	"sync"
	"sync/atomic"
)

// reviewInventoryBudget is the one byte budget of an operation's review
// inventory reads — runs, witnesses, attempts, receipts, continuations and
// provenance — with the memo of what it already read. A record read again
// in the operation is served from the memo without a new charge, and the
// memo holds only what was charged (spec pose-inventory-reads-share-one-
// allowance R1, R2).
type reviewInventoryBudget struct {
	mu        sync.Mutex
	remaining int64
	memo      map[string]reviewInventoryMemo
	// transcripts is the transcript ledger of whoever shares this
	// allowance, standalone stores too (batch round 27, N802).
	transcripts *transcriptBudget
}

type reviewInventoryMemo struct {
	info fs.FileInfo
	raw  []byte
}

// reviewInventoryBudgetsMade counts the budgets made, so a test can tell an
// operation that shares one from one that makes one per read.
var reviewInventoryBudgetsMade atomic.Int64

func newReviewInventoryBudget(limit int64) *reviewInventoryBudget {
	reviewInventoryBudgetsMade.Add(1)
	return &reviewInventoryBudget{remaining: limit, memo: map[string]reviewInventoryMemo{}}
}

// reviewInventoryAllowance is the one byte allowance of an operation's
// review inventory: JSON records and run transcripts draw from the same
// counter (spec pose-inventory-reads-share-one-allowance R1, batch round 23
// Allowance4Aggregate).
const reviewInventoryAllowance = reviewLedgerReadBudget + reviewTranscriptOperationBudget

// operationInventory is the governed operation's one inventory budget:
// every store of the operation, whichever coordinator made it, gets the
// same. Outside a governed operation it is nil.
func operationInventory(sourceFS Files) *reviewInventoryBudget {
	return adoptOperationInventory(sourceFS, nil)
}

// adoptOperationInventory registers seed as the governed operation's budget
// when the operation has none yet, and returns the operation's budget: a
// coordinator that made its budget before opening the operation's view
// keeps it, and every later store of the operation gets the same.
func adoptOperationInventory(sourceFS Files, seed *reviewInventoryBudget) *reviewInventoryBudget {
	view, _ := governanceReadViewFromFiles(sourceFS)
	if view == nil || view.operation == nil {
		return nil
	}
	// One allowance per operation, whichever authorized project a store of
	// it reads: a federated root does not open an allowance of its own
	// (batch round 27, N807).
	b, err := operationScopedValue(sourceFS, "review-inventory-allowance", func() *reviewInventoryBudget {
		if seed != nil {
			return seed
		}
		return newReviewInventoryBudget(reviewInventoryAllowance)
	})
	if err != nil {
		return nil
	}
	return b
}

// WithReviewInventory gives the operation's store one inventory budget, kept
// by every copy of the store the operation passes on; a store that has one
// keeps it. Coordinators call it once, at the operation's start (R1). Inside
// a governed operation the budget is the operation's own, so two
// coordinators of one operation share it.
func (s Store) WithReviewInventory() Store {
	// The allowance of an operation that retired is not carried into the
	// next read, whichever entrypoint binds it (batch round 24, N506).
	if s.inventory != nil && operationRetired(s.fsys(), s.reviewView) {
		s.inventory = nil
	}
	if s.inventory == nil {
		if b := operationInventory(s.fsys()); b != nil {
			s.inventory = b
		} else {
			s.inventory = newReviewInventoryBudget(reviewInventoryAllowance)
		}
	}
	return s
}

// operationRetired reports whether the operation the store was bound to has
// closed: its review view, or the governance read view of its files.
func operationRetired(sourceFS Files, operationView *reviewOperationView) bool {
	if operationView != nil && operationView.closed.Load() {
		return true
	}
	if readView, _ := governanceReadViewFromFiles(sourceFS); readView != nil {
		readView.mu.Lock()
		defer readView.mu.Unlock()
		return readView.closed
	}
	return false
}

// reviewInventory is the store's budget, the governed operation's, or,
// outside both, a budget of its own for this read alone, as before.
func reviewInventory(sourceFS Files, inventory *reviewInventoryBudget) *reviewInventoryBudget {
	if inventory != nil {
		return inventory
	}
	if b := operationInventory(sourceFS); b != nil {
		return b
	}
	return newReviewInventoryBudget(reviewInventoryAllowance)
}

// take charges n bytes read outside the memo, such as a transcript; it
// reports false, charging nothing, when the allowance does not cover them.
func (b *reviewInventoryBudget) take(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n < 0 || n > b.remaining {
		return false
	}
	b.remaining -= n
	return true
}

// reviewReadBudget is the budget a caller passed, or the operation's.
func reviewReadBudget(sourceFS Files, inventory *reviewInventoryBudget, provided []*reviewInventoryBudget) *reviewInventoryBudget {
	if len(provided) > 0 && provided[0] != nil {
		return provided[0]
	}
	return reviewInventory(sourceFS, inventory)
}

// read charges path's bytes to the budget once: a record already read in
// the operation, still the same file, comes from the memo.
func (b *reviewInventoryBudget) read(files Files, path string, read func() ([]byte, error)) ([]byte, error) {
	files = FilesOrNative(files)
	info, err := files.Lstat(path)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	if m, ok := b.memo[path]; ok && sameInventoryRecord(m.info, info) {
		raw := append([]byte(nil), m.raw...)
		b.mu.Unlock()
		// The memoized bytes are bound to the consuming view's capture as
		// a content observation of the object its stat names, so its audit
		// confirms the content this consumer used, not only the stat
		// (batch round 28, N906).
		// The observation goes to the view and producer the consumer's
		// stat was routed to, a sibling project's included, so the stat and
		// the content are one consumer's observations of one project
		// (batch round 30, N1102).
		if view, viewFiles := governanceReadViewFromFiles(files); viewFiles != nil {
			if err := viewFiles.view.route(path, viewFiles.producer, viewFiles.project).captureConfined(path, viewFiles.producer, raw, info); err != nil {
				return nil, err
			}
		} else if view != nil {
			if err := view.captureConfined(path, "review-inventory-memo", raw, info); err != nil {
				return nil, err
			}
		}
		return raw, nil
	}
	defer b.mu.Unlock()
	if info.Size() < 0 || info.Size() > b.remaining {
		return nil, errReviewLedgerBudget
	}
	b.remaining -= info.Size()
	raw, err := read()
	if err != nil {
		return nil, err
	}
	if extra := int64(len(raw)) - info.Size(); extra > 0 {
		b.remaining -= extra
		if b.remaining < 0 {
			return nil, errReviewLedgerBudget
		}
	}
	b.memo[path] = reviewInventoryMemo{info: info, raw: append([]byte(nil), raw...)}
	return raw, nil
}

// sameInventoryRecord: the same file, unchanged, as far as its stat says;
// a stat without a file identity is never the same.
// The identity is compared by device and inode where the platform's stat
// gives them, not by os.SameFile: an operation's read view hands out its own
// FileInfo with a copy of the stat, which os.SameFile never recognizes, and
// every read missed the memo (spec pose-inventory-reads-share-one-allowance
// R2).
func sameInventoryRecord(a, b fs.FileInfo) bool {
	if a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()) || a.Mode() != b.Mode() {
		return false
	}
	idA, okA := inventoryFileID(a)
	idB, okB := inventoryFileID(b)
	if okA && okB {
		return idA == idB
	}
	// Where the platform's stat carries no device and inode, two stats the
	// operating system produced are still compared by its own file identity
	// (batch round 28, N907); a stat a read view copied is never matched.
	if !okA && !okB {
		return os.SameFile(a, b)
	}
	// Without an identity on either side, size, time and mode cannot tell a
	// replaced file from the memoized one: the file is read again, charged
	// to the allowance, instead of answered from stale bytes (batch round
	// 26, N704).
	return false
}

// exhausted reports whether nothing is left to read.
func (b *reviewInventoryBudget) exhausted() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.remaining <= 0
}
