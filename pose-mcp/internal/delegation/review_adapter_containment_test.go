package delegation

import (
	"bytes"
	"context"
	"sync"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

func TestAdapterContainmentConcurrentCapture(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := core.NewBoundedCapture(1024, cancel)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_, _ = w.Write(bytes.Repeat([]byte("x"), 4096))
			}
		}()
	}
	wg.Wait()
	raw, overflow := w.Result()
	if len(raw) != 1024 || !overflow || ctx.Err() != context.Canceled {
		t.Fatal(len(raw), overflow, ctx.Err())
	}
}
