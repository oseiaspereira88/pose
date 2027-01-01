package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
)

func NewBoundedCapture(limit int64, cancel context.CancelFunc) *BoundedCapture {
	return &BoundedCapture{limit: limit, cancel: cancel}
}

// BoundedCapture bounds concurrent stdout/stderr as one budget. Cancellation is
// triggered on the first excess byte; subsequent writes do not grow storage.
type BoundedCapture struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int64
	overflow bool
	cancel   context.CancelFunc
}

func (w *BoundedCapture) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	remaining := w.limit - int64(w.buf.Len())
	if int64(n) > remaining {
		w.buf.Write(p[:int(remaining)])
		w.overflow = true
		if w.cancel != nil {
			w.cancel()
		}
	} else {
		w.buf.Write(p)
	}
	return n, nil
}
func (w *BoundedCapture) Result() ([]byte, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...), w.overflow
}

// LimitedBuffer refuses a write that would pass Limit, so the command that
// writes to it fails instead of being read in part.
type LimitedBuffer struct {
	Buf   *bytes.Buffer
	Limit int
}

func (w *LimitedBuffer) Write(p []byte) (int, error) {
	if w.Buf.Len()+len(p) > w.Limit {
		return 0, fmt.Errorf("bounded Git output exceeded %d bytes", w.Limit)
	}
	return w.Buf.Write(p)
}

// ErrStreamReadLimit is a streamed read past its own byte limit: the one
// failure a smaller read can avoid (spec pose-index-streamed-budget-follows-history).
// It is a result of that read, not a loss of the operation's view.
var ErrStreamReadLimit = errors.New("pose: a streamed Git read exceeded its own byte limit")

// ErrSpeculativeBudget is a speculative read the shared budget could not
// hold, as opposed to one cut by its own limit; it is also an
// ErrStreamReadLimit (batch round 30, Lookahead11).
var ErrSpeculativeBudget = fmt.Errorf("%w: the shared read budget could not hold it", ErrStreamReadLimit)
