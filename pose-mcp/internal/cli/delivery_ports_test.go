package cli

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// The renderings a published trailer set records: the one written now, and the
// one before it.
const (
	currentRendering    = "show/4"
	compressedRendering = "show/3"
)

// publishedChangeSets reads the change sets of the published index.
func publishedChangeSets(t *testing.T, root string) []delivery.ChangeSet {
	t.Helper()
	raw, err := posemodel.ReadPublishedIndexFileIn(posemodel.NativeFiles(), root, "delivery-integrity.json")
	if err != nil {
		t.Fatal(err)
	}
	var graph delivery.DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	return graph.ChangeSets
}

// localPatchAttributes keeps every attribute source inside root.
func localPatchAttributes(t *testing.T, root string) {
	t.Helper()
	t.Setenv("GIT_ATTR_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".git", "pose-test-config"))
}

type materialRepo struct {
	t    *testing.T
	root string
}

func newMaterialRepo(t *testing.T) *materialRepo {
	t.Helper()
	r := &materialRepo{t: t, root: t.TempDir()}
	artifactGit(t, r.root, "init", "-q", "-b", "main")
	artifactGit(t, r.root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, r.root, "config", "user.name", "POSE Tests")
	return r
}

func (r *materialRepo) write(path, body string) { writeArtifactTestFile(r.t, r.root, path, body) }

func (r *materialRepo) commit(msg string) string {
	artifactGit(r.t, r.root, "add", "-A", "--", ".")
	artifactGit(r.t, r.root, "commit", "-q", "--allow-empty", "-m", msg)
	return artifactGit(r.t, r.root, "rev-parse", "HEAD")
}
