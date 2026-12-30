package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 26, Cache11Trace: in a layout-2 instance the extension lock
// and the module metadata are loaded from governance/, not only named there.
func TestLayoutTwoLoadsGovernanceInputsFromGovernance(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/project.json", `{"layout_version":2}`)
	defer ForgetInstanceLayoutVersion(root)
	write(".pose/governance/extensions.lock.json", `{"extensions":{"pose-rule-x":{"version":"1.0.0","kind":"rule","installed_at":"2026-12-11T00:00:00Z","digest":"sha256:x","files":{}}}}`)
	write(".pose/governance/module-metadata.json", `{"modules":{"pose-mcp":{"criticality":"high"}}}`)
	// The layout-1 places hold other content: a read from there fails the test.
	write(".pose/indexes/extensions.lock.json", `{"extensions":{}}`)
	write(".pose/indexes/module-metadata.json", `{"modules":{}}`)
	if err := os.MkdirAll(filepath.Join(root, "pose-mcp"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Store{Root: root}
	exts, err := ProjectFor(s.Root, s.FS).ListExtensions()
	if err != nil || len(exts) != 1 {
		t.Fatalf("the extension lock was not loaded from governance/: %+v %v", exts, err)
	}
	if meta := componentMetadata(s.Root, "pose-mcp"); meta["criticality"] != "high" {
		t.Fatalf("the module metadata was not loaded from governance/: %v", meta)
	}
}
