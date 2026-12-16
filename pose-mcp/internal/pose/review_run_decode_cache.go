package pose

import (
	"encoding/json"
	"sync"
)

// reviewRunDecodeCacheMax bounds the records the process keeps decoded: the
// collection limit of ledger-selection/v1 (spec
// pose-governance-ledgers-indexed-by-scope). Past it, a record is decoded
// for its caller and not kept.
const reviewRunDecodeCacheMax = 10000

// reviewRunDecoded is what a run record's bytes, under its file name, decode
// and validate to. It depends on nothing else, so it is kept for the
// process: every operation still reads the record's bytes through its own
// view, and only bytes identical to the ones decoded find the entry (spec
// pose-review-runs-are-decoded-once-per-process R1).
type reviewRunDecoded struct {
	lax         ReviewRun
	laxErr      error
	validateErr error
	strictOnce  sync.Once
	strict      ReviewRun
	strictErr   error
}

var reviewRunDecodeCache = struct {
	sync.Mutex
	entries map[string]*reviewRunDecoded
}{entries: map[string]*reviewRunDecoded{}}

// decodeReviewRunRecord decodes raw, the bytes of the run record named name,
// as json.Unmarshal does, and validates it, keeping the result for identical
// bytes. digest is digestBytes(raw), passed when the caller has it. The
// entry is shared: a caller takes its run through laxRun or strictRun, which
// copy.
func decodeReviewRunRecord(name string, raw []byte, digest string) *reviewRunDecoded {
	if digest == "" {
		digest = digestBytes(raw)
	}
	key := name + "\x00" + digest
	reviewRunDecodeCache.Lock()
	entry, ok := reviewRunDecodeCache.entries[key]
	if !ok {
		entry = &reviewRunDecoded{}
		entry.laxErr = json.Unmarshal(raw, &entry.lax)
		if entry.laxErr == nil {
			entry.validateErr = validateReviewRunRecord(name, entry.lax)
		}
		if len(reviewRunDecodeCache.entries) < reviewRunDecodeCacheMax {
			reviewRunDecodeCache.entries[key] = entry
		}
	}
	reviewRunDecodeCache.Unlock()
	return entry
}

// laxRun is the record as json.Unmarshal decodes it; it shares nothing with
// the kept one.
func (d *reviewRunDecoded) laxRun() ReviewRun {
	return copyReviewRuns([]ReviewRun{d.lax})[0]
}

// strictRun decodes the record as strictJSONBytes does, once per entry; raw
// are the same bytes the entry was made from. A record strict decoding
// accepts decodes to the same value as the lax one, so validateErr holds for
// it too.
func (d *reviewRunDecoded) strictRun(raw []byte) (ReviewRun, error) {
	d.strictOnce.Do(func() {
		d.strictErr = strictJSONBytes(raw, &d.strict)
	})
	if d.strictErr != nil {
		return ReviewRun{}, d.strictErr
	}
	return copyReviewRuns([]ReviewRun{d.strict})[0], nil
}
