package cli

import (
	"io"
	"testing"
)

func TestEstimatePrevious(t *testing.T) {
	for _, args := range [][]string{{"--previous-json", "null"}, {"--previous-json", "{"}, {"project", "other"}} {
		if cmdEstimate(t.TempDir(), args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
}
