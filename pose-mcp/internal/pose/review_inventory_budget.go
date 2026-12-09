package pose

import (
	"io/fs"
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

// WithReviewInventory gives the operation's store one inventory budget, kept
// by every copy of the store the operation passes on; a store that has one
// keeps it. Coordinators call it once, at the operation's start (R1).
func (s Store) WithReviewInventory() Store {
	if s.inventory == nil {
		s.inventory = newReviewInventoryBudget(reviewLedgerReadBudget)
	}
	return s
}

// reviewInventory is the operation's budget, or, outside an operation that
// set one, a budget of its own for this read alone, as before.
func (s Store) reviewInventory() *reviewInventoryBudget {
	if s.inventory != nil {
		return s.inventory
	}
	return newReviewInventoryBudget(reviewLedgerReadBudget)
}

// reviewReadBudget is the budget a caller passed, or the operation's.
func (s Store) reviewReadBudget(provided []*reviewInventoryBudget) *reviewInventoryBudget {
	if len(provided) > 0 && provided[0] != nil {
		return provided[0]
	}
	return s.reviewInventory()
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
	defer b.mu.Unlock()
	if m, ok := b.memo[path]; ok && sameInventoryRecord(m.info, info) {
		return append([]byte(nil), m.raw...), nil
	}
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

// sameInventoryRecord: the same file, unchanged, as far as its stat says.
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
	return okA == okB
}

// exhausted reports whether nothing is left to read.
func (b *reviewInventoryBudget) exhausted() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.remaining <= 0
}
