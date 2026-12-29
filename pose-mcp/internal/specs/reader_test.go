package specs

import (
	"errors"
	"testing"
)

func TestCatalogueReopensAndChecksFallback(t *testing.T) {
	t.Parallel()
	changed := errors.New("changed")
	snap := Snapshot{Entries: []Spec{{Slug: "work", Components: []string{"engine"}}}}
	opens := 0
	c := Catalogue{Open: func() (View, error) {
		opens++
		return View{Changed: changed, ReviewList: func(string, string) ([]Spec, bool, error) { return nil, false, nil }, Served: func(int) {}, Snapshot: func() *Snapshot { return &snap }, Scan: func(visit func(Spec)) ([32]byte, error) { visit(snap.Entries[0]); return [32]byte{1}, nil }}, nil
	}}
	list := c.List
	first, err := list("", "engine")
	if err != nil || len(first) != 1 {
		t.Fatalf("list %v, %v", first, err)
	}
	first[0].Components[0] = "edited"
	snap.Fallback = true
	if items, err := list("", ""); items != nil || !errors.Is(err, changed) {
		t.Fatalf("changed %v, %v", items, err)
	}
	snap.Digest[0] = 1
	if items, err := list("", "engine"); err != nil || len(items) != 1 || opens != 3 {
		t.Fatalf("reopen %v, %v, opens %d", items, err, opens)
	}
}
