package cli

import (
	"os"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 14 of pose-patch-rendering-full-index, N1: a publication that
// exists and cannot be read stops the index with a diagnostic, instead of
// being taken for no publication and re-identifying every recorded set; an
// index without a descriptor is still read as no publication.
func TestAnUnreadablePublicationStopsTheIndex(t *testing.T) {
	root, _ := installFreshInstance(t)
	withCommitIdentity(t, root)
	if code, out := runPose(t, root, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	descriptor := posemodel.InstancePath(root, "indexes/generation.json")
	raw, err := os.ReadFile(descriptor)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(descriptor, raw[:len(raw)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "index")
	if code == 0 || !strings.Contains(strings.Join(strings.Fields(out), " "), "the published index cannot be read") {
		t.Fatalf("an unreadable publication was taken for none: %d\n%s", code, out)
	}
	if _, err := publishedChangeSetsChecked(nil, root); err == nil {
		t.Fatal("the checked reader accepted a broken descriptor")
	}
	if err := os.Remove(descriptor); err != nil {
		t.Fatal(err)
	}
	if sets, err := publishedChangeSetsChecked(nil, root); err != nil || sets != nil {
		t.Fatalf("an index without a descriptor is not read as no publication: %v %v", sets, err)
	}
}
