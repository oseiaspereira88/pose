package pose

import "sync"

// The review ledger of a project is read by every bundle verification an
// operation makes: a closeout that verifies 64 federated dependencies read
// pose-dist's ledger 280 times and checked transcript digests 29,680 times.
// Within a read-view operation the view already returns the same bytes for
// the same read, so a value derived only from those reads is the same on
// every request: it is computed once and kept for the life of the operation
// (spec pose-review-ledger-is-read-once-per-operation, ADR
// governance-reads-use-bounded-operation-scoped-views D14). The first
// computation reads through the view, so the operation's closure and final
// audit cover every input as before.

type reviewRunsRead struct {
	runs []ReviewRun
	lost []string
	// witnessed are the runs whose witness and record agree, whose
	// transcripts a selection checks (spec
	// pose-review-scope-reads-its-own-transcripts).
	witnessed []ReviewRun
}

// ledgerMemoCell computes its value once: concurrent requests for the same
// key wait for the one computation.
type ledgerMemoCell[V any] struct {
	once  sync.Once
	value V
	err   error
}

// ledgerMemoComputed sees each computation; tests count them.
var ledgerMemoComputed = func(key string) {}

// memoizedLedgerRead returns compute's result, kept per key in the
// read-view operation of files; without an operation it computes every
// time. The bool reports whether the value came from the memo.
func memoizedLedgerRead[V any](files Files, key string, compute func() (V, error)) (V, bool, error) {
	view, viewFiles := governanceReadViewFromFiles(files)
	if view == nil || view.operation == nil || viewFiles == nil {
		// Without an operation, or without the producer the reads are
		// attributed to, every request computes and reads for itself.
		ledgerMemoComputed(key)
		value, err := compute()
		return value, false, err
	}
	// A kept value is served only while the view is open, as a read is: a
	// finalized view rejects it (review F4).
	if err := view.begin(); err != nil {
		var zero V
		return zero, false, err
	}
	defer view.end()
	// A kept value is the producer's own: each producer reads once through
	// the view, so the final audit attributes a changed input to every
	// producer that consumed it (review N3).
	key += "\x00producer=" + viewFiles.producer + "\x00project=" + viewFiles.project
	kept, _ := view.operation.ledgerMemo.LoadOrStore(key, &ledgerMemoCell[V]{})
	cell := kept.(*ledgerMemoCell[V])
	computed := false
	cell.once.Do(func() {
		computed = true
		ledgerMemoComputed(key)
		cell.value, cell.err = compute()
	})
	return cell.value, !computed, cell.err
}

// copyReviewRuns gives a caller runs that share nothing with the kept ones:
// deepCopyValue copies every exported field, and the unexported ones are
// copied here (a reflection test holds this list to ReviewRun's fields).
func copyReviewRuns(runs []ReviewRun) []ReviewRun {
	if runs == nil {
		return nil
	}
	out := make([]ReviewRun, len(runs))
	for i, run := range runs {
		out[i] = deepCopyValue(run)
		out[i].sessionForRedaction = run.sessionForRedaction
		out[i].eventsDir = run.eventsDir
		out[i].answerSource = run.answerSource
		if run.eventsBytes != nil {
			out[i].eventsBytes = append(make([]byte, 0, len(run.eventsBytes)), run.eventsBytes...)
		}
	}
	return out
}

// operationScopedValue keeps one value per key for the whole read-view
// operation, shared by every producer: accounting, never a read, whose audit
// attribution stays per producer (batch review round 3 of
// pose-review-scope-reads-its-own-transcripts, F3).
func operationScopedValue[V any](files Files, key string, compute func() V) (V, error) {
	return scopedValue(files, key, true, compute)
}

// viewScopedValue keeps one value per key for the read view that asks, not
// for its coordinator: a judgement made from reads is reused only by the view
// whose capture and audit hold those reads. Sharing a transcript verdict with
// another scope would hand it a conclusion without its inputs (batch round
// 27, inventory N803); the charge stays the coordinator's, so the second
// verification reads again without drawing the allowance twice. A caller
// may answer before asking here: reviewRunTranscriptIntact returns the
// operation's recorded verdict for the very object its own stat names
// (identity, size, times, mode and status-change time), which that view
// still captures and audits; only an object no verdict names reaches the
// per-view value (batch round 30, N1112).
func viewScopedValue[V any](files Files, key string, compute func() V) (V, error) {
	return scopedValue(files, key, false, compute)
}

func scopedValue[V any](files Files, key string, coordinator bool, compute func() V) (V, error) {
	view, _ := governanceReadViewFromFiles(files)
	if view == nil || view.operation == nil {
		ledgerMemoComputed(key)
		return compute(), nil
	}
	// Served only while the view is open, as a read is (review F4).
	if err := view.begin(); err != nil {
		var zero V
		return zero, err
	}
	defer view.end()
	// A scope operation keeps its operation values in the coordinator's
	// memo: scope and sweep draw from one allowance, so a transcript they
	// both read is admitted and verified once (batch round 26, inventory
	// N702).
	owner := view.operation
	for coordinator && owner.indexInputsFrom != nil {
		owner = owner.indexInputsFrom
	}
	kept, _ := owner.ledgerMemo.LoadOrStore("operation\x00"+key, &ledgerMemoCell[V]{})
	cell := kept.(*ledgerMemoCell[V])
	cell.once.Do(func() {
		ledgerMemoComputed(key)
		cell.value = compute()
	})
	return cell.value, nil
}
