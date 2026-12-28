package specs

import (
	"bytes"
	"errors"
	"testing"

	"github.com/harne8/pose-mcp/internal/core"
)

func TestTransitionStartResume(t *testing.T) {
	t.Parallel()
	before := []byte("---\nslug: a\nstatus: draft\n---\nstatus: draft\n")
	after := []byte("---\nslug: a\nstatus: in-progress\n---\nstatus: draft\n")
	current := before
	writes := 0
	run := func(hook func(string) error) error {
		return TransitionStart("a", core.DigestHex(before), core.DigestHex(after), func() ([]byte, error) { return current, nil }, func(raw []byte) error { writes++; current = raw; return nil }, hook)
	}
	interrupted := errors.New("interrupted")
	err := run(func(phase string) error {
		if phase == "transitioned" {
			return interrupted
		}
		return nil
	})
	if !errors.Is(err, interrupted) || !bytes.Equal(current, after) {
		t.Fatal(err, string(current))
	}
	if err := run(nil); err != nil || writes != 1 {
		t.Fatal(err, writes)
	}
	current = []byte("other")
	if err := run(nil); err == nil || writes != 1 {
		t.Fatal("unexpected overwrite", writes)
	}
}
