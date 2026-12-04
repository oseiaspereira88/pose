package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-instance-cache-family R3, R4 (batch review F3, F5): deleting the
// instance cache changes no index output and no check verdict, and the
// extensions lock is read where the instance's layout keeps it.
func TestDeletingTheCacheChangesNoIndexOrCheck(t *testing.T) {
	root, _ := installFreshInstance(t)
	run := func() (int, []byte) {
		t.Helper()
		var out, errOut bytes.Buffer
		inDir(t, root, func() { _ = Main([]string{"index"}, &out, &errOut) })
		raw, err := os.ReadFile(posemodel.InstancePath(root, "indexes/delivery-integrity.json"))
		if err != nil {
			t.Fatalf("index: %v %s%s", err, out.String(), errOut.String())
		}
		code, _ := runPose(t, root, "check", "--strict")
		return code, raw
	}
	beforeCode, before := run()
	if _, err := posemodel.EnsureInstanceCache(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(posemodel.InstancePath(root, "cache"), "scratch"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(posemodel.InstancePath(root, "cache")); err != nil {
		t.Fatal(err)
	}
	afterCode, after := run()
	if beforeCode != afterCode || !bytes.Equal(before, after) {
		t.Fatalf("deleting the cache changed the index or the check: %d→%d, equal=%v", beforeCode, afterCode, bytes.Equal(before, after))
	}
	if got, want := extensionLockPath(root), posemodel.InstancePath(root, "indexes/extensions.lock.json"); got != want {
		t.Fatalf("the extensions lock is read at %s, the layout keeps it at %s", got, want)
	}
}
