package core

import (
	"bytes"
	"context"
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
