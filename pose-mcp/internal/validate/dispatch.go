package validate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Hooks bind an ordered validation run to its process and evidence adapters.
// Finish releases the waiting reader exactly once per eligible entry.
type Hooks[E, C any] struct {
	Eligible, Plain, Exclusive, Ready func(E) bool
	SetRecord                         func(E, string, *os.Root)
	Execute, Cancel, Finish           func(E)
	Coverage                          func([]E) C
	Derived                           func(E, C) bool
}

// Dispatch runs at most jobs checks together. The caller supplies a positive
// bound. Exclusive checks wait for earlier checks and run synchronously.
func Dispatch[E, C any](ctx context.Context, entries []E, jobs int, h Hooks[E, C]) {
	slots := make(chan struct{}, jobs)
	var running sync.WaitGroup
	// A plain go test check waits for the slices and is answered by them
	// when they ran its packages whole and passed; otherwise it runs then
	// (spec pose-validate-derives-integration-checks R4).
	records, _ := os.MkdirTemp("", "pose-validate-records-")
	var held *os.Root
	recordSeq := 0
	if records != "" {
		// Only the reserved names belong to this run. Never recursively
		// remove a replaced directory, a nested tree or a foreign file.
		var err error
		held, err = os.OpenRoot(records)
		if err != nil {
			records = ""
		} else {
			defer func() {
				for i := 1; i <= recordSeq; i++ {
					name := fmt.Sprintf("record-%d", i)
					if info, err := held.Lstat(name); err == nil && info.Mode().IsRegular() {
						_ = held.Remove(name)
					}
				}
				initial, err := held.Stat(".")
				_ = held.Close()
				if current, e := os.Lstat(records); err == nil && e == nil && os.SameFile(initial, current) {
					_ = os.Remove(records)
				}
			}()
		}
	}
	deferred := []E{}
	cancelled := func(entry E) bool {
		if ctx.Err() == nil {
			return false
		}
		h.Cancel(entry)
		h.Finish(entry)
		return true
	}
	for _, entry := range entries {
		if !h.Eligible(entry) {
			continue
		}
		if records != "" {
			if h.Plain(entry) {
				deferred = append(deferred, entry)
				continue
			}
			recordSeq++
			h.SetRecord(entry, filepath.Join(records, fmt.Sprintf("record-%d", recordSeq)), held)
		}
		if h.Exclusive(entry) {
			running.Wait()
			if cancelled(entry) {
				continue
			}
			if h.Ready(entry) {
				h.Execute(entry)
			}
			h.Finish(entry)
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			cancelled(entry)
			continue
		}
		if cancelled(entry) {
			<-slots
			continue
		}
		running.Add(1)
		go func(entry E) {
			defer running.Done()
			defer func() { <-slots }()
			if h.Ready(entry) {
				h.Execute(entry)
			}
			h.Finish(entry)
		}(entry)
	}
	if len(deferred) == 0 {
		running.Wait()
		return
	}
	running.Wait()
	coverage := h.Coverage(entries)
	for _, entry := range deferred {
		if cancelled(entry) {
			continue
		}
		if !h.Ready(entry) || h.Derived(entry, coverage) {
			h.Finish(entry)
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			cancelled(entry)
			continue
		}
		running.Add(1)
		go func(entry E) {
			defer running.Done()
			defer func() { <-slots }()
			h.Execute(entry)
			h.Finish(entry)
		}(entry)
	}
	running.Wait()
}
