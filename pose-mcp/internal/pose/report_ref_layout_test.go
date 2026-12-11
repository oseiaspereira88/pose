package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 26, Round9ReportIdentity: in a layout-1 instance a
// layout-2-shaped report path is its own name, not the reports directory.
func TestALayoutOneReportRefKeepsItsNamespace(t *testing.T) {
	root := t.TempDir()
	shaped := filepath.Join(root, ".pose", "reports", "notes.md")
	if err := os.MkdirAll(filepath.Dir(shaped), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shaped, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	v2 := ".pose/" + mapLayoutV2("reports") + "/"
	if v2 == ".pose/reports/" {
		t.Skip("reports does not move in layout 2")
	}
	// The layout-2-shaped file exists, but in layout 1 the ref is not under
	// the reports directory: it is joined under .pose/reports, as before the
	// resolver, where nothing exists, so it does not resolve.
	other := filepath.Join(root, filepath.FromSlash(v2), "notes.md")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateReviewEvidenceRef(NativeFiles(), root, "report:"+v2+"notes.md"); err == nil {
		t.Fatal("Round9ReportIdentity: a layout-1 instance resolved a layout-2-shaped report name to its reports directory")
	}
	if err := validateReviewEvidenceRef(NativeFiles(), root, "report:notes.md"); err != nil {
		t.Fatalf("a plain report name did not resolve: %v", err)
	}
}
