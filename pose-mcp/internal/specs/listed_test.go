package specs

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func TestListedReaderChecksSectionsBeforeObservation(t *testing.T) {
	files := fstest.MapFS{"work/intent.md": {Data: []byte("# Work")}}
	observed := false
	stale := errors.New("catalog changed")
	r := ListedReader{Files: files, Sections: func(string) []string { return []string{"work/intent.md"} }, Within: func(path string) (bool, error) { return path == "work", nil }, Observe: func(Spec, *Spec) error { observed = true; return stale }}
	match := Spec{Slug: "work", Path: "work"}
	if _, err := r.Read(match, nil); err == nil || !strings.Contains(err.Error(), "split spec path escapes project") || observed {
		t.Fatal(err, observed)
	}
	r.Within = func(string) (bool, error) { return true, nil }
	var raw string
	if got, err := r.Read(match, &raw); !errors.Is(err, stale) || got != nil || !observed || raw != "# Work" {
		t.Fatal(got, err, observed, raw)
	}
}
