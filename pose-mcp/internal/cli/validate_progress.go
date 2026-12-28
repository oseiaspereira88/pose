package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"fmt"
	"io"
	"sync"
	"time"
)

// Only workers that actually entered execute announce themselves. The
// collector still owns the ordered result and the machine reports.
type validationProgress struct {
	mu  sync.Mutex
	out io.Writer
}

func (p *validationProgress) start(name string) func() {
	started := core.SystemClock().Now()
	write := func(state string) {
		p.mu.Lock()
		defer p.mu.Unlock()
		fmt.Fprintf(p.out, "[%s] %q %.1fs\n", state, name, time.Since(started).Seconds())
	}
	write("running")
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				write("running")
			}
		}
	}()
	return func() { close(stop); <-done; write("finished") }
}
