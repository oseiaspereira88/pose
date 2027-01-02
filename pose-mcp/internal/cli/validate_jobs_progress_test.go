package cli

import (
	"bytes"
	"context"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"strings"
	"testing"
)

func TestValidationConcurrentOutputLimits(t *testing.T) {
	t.Parallel()
	var matrix validationMatrix
	matrix.Defaults.MaxOutputBytes = 128
	var buf bytes.Buffer
	progress := &validationProgress{out: &buf}
	var entries []*valcap.Entry
	for _, name := range []string{"first", "second"} {
		entries = append(entries, &valcap.Entry{Check: validationCheck{Name: name, Program: "sh", Args: []string{"-c", "printf '%01000d' 1"}}, Dir: t.TempDir()})
	}
	dispatchValidation(context.Background(), entries, 2, matrix, progress)
	for _, entry := range entries {
		if !strings.Contains(entry.Result.Output, "output limit exceeded") {
			t.Fatal(entry.Result)
		}
		if !strings.Contains(buf.String(), entry.Check.Name) {
			t.Fatal(buf.String())
		}
	}
	for _, msg := range []string{"[running]", "[finished]"} {
		if strings.Count(buf.String(), msg) != 2 {
			t.Fatal(buf.String())
		}
	}
}
