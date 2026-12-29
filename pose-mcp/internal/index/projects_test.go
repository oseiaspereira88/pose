package index

import (
	"slices"
	"testing"
)

func TestProjectSetKeepsUnboundReferences(t *testing.T) {
	t.Parallel()
	p := ProjectSet{Local: "local", Available: func(id string) bool { return id != "missing" }}
	for _, id := range []string{"", "z", "missing", "local", "a", "a"} {
		p.Add(id)
	}
	roots, refs := p.Sorted()
	if !slices.Equal(roots, []string{"a", "z"}) || !slices.Equal(refs, []string{"a", "missing", "z"}) {
		t.Fatal(roots, refs)
	}
}
