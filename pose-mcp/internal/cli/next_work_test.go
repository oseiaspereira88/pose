package cli

import (
	"io"
	"testing"
)

func TestNextWorkFlags(t *testing.T) {
	for _, args := range [][]string{{"review", "--claim"}, {"spec:work", "--claim", "--agent", "one"}, {"implementation", "--claim"}, {"implementation", "--unexpected"}} {
		if cmdNextWork(t.TempDir(), args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
}
