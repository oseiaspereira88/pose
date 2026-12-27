package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestValidationConcurrentOutputLimits(t *testing.T) {
	var matrix validationMatrix
	matrix.Defaults.MaxOutputBytes = 128
	var buf bytes.Buffer
	progress := &validationProgress{out: &buf}
	var entries []*validationEntry
	for _, name := range []string{"first", "second"} {
		entries = append(entries, &validationEntry{check: validationCheck{Name: name, Program: "sh", Args: []string{"-c", "printf '%01000d' 1"}}, done: make(chan struct{}), moduleDir: t.TempDir(), progress: progress})
	}
	dispatchValidationEntries(context.Background(), entries, 2, matrix)
	for _, entry := range entries {
		if !strings.Contains(entry.result.Output, "output limit exceeded") {
			t.Fatal(entry.result)
		}
		if !strings.Contains(buf.String(), entry.check.Name) {
			t.Fatal(buf.String())
		}
	}
	for _, msg := range []string{"[running]", "[finished]"} {
		if strings.Count(buf.String(), msg) != 2 {
			t.Fatal(buf.String())
		}
	}
}
