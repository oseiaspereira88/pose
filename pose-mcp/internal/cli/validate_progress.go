package cli

import (
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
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
		writeContractLine(p.out, fmt.Sprintf("[%s] %q %.1fs", state, name, time.Since(started).Seconds()))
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
