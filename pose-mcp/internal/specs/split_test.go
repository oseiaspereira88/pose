package specs

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestSplitSpecReadPort(t *testing.T) {
	tree := fstest.MapFS{"intent.md": {Data: []byte("  # Example\n")}, "tasks.md": {}, "STATUS.md": {Data: []byte(" IN-PROGRESS ")}}
	paths := []string{"intent.md", "tasks.md", "STATUS.md"}
	for _, body := range []bool{false, true} {
		got, err := ParseSplit(tree, "dir", "sample", paths, body)
		if err != nil || got.Status != "in-progress" || got.Title != "Example" || got.Slug != "sample" || got.Path != "dir" || (!body && got.Body != "") || (body && got.Body != "# Example\n\nIN-PROGRESS") {
			t.Fatal(got, err)
		}
	}
	delete(tree, "tasks.md")
	if got, err := ParseSplit(tree, "dir", "sample", paths, true); got != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(got, err)
	}
}
