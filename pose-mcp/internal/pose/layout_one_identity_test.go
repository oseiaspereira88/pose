package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 23, Resolver6Identity: a layout-1 instance keeps a path with
// the shape of a layout-2 path as recorded; only a layout-2 instance maps it
// back.
func TestALayoutOneGraphKeepsRecordedPaths(t *testing.T) {
	shaped := ".pose/project/specs/x.md"
	claims := []ArtifactClaim{{Spec: "alpha", Action: "created", Path: shaped}}
	for _, c := range []struct {
		version int
		want    string
	}{{0, shaped}, {1, shaped}, {LayoutVersion2, ".pose/specs/x.md"}} {
		graph := BuildDeliveryIntegrity(nil, claims, nil, []string{shaped}, ArtifactPolicy{LayoutVersion: c.version})
		if len(graph.Claims) != 1 || graph.Claims[0].Path != c.want {
			t.Fatalf("layout %d: claims %+v, want path %s", c.version, graph.Claims, c.want)
		}
	}
}

// Batch round 23, Resolver6TreeIdentity: a layout-1 tree holding a file whose
// name has the shape of a layout-2 path answers for that exact file.
func TestALayoutOneTreeAnswersForTheExactRecordedName(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+root)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for rel, body := range map[string]string{".pose/project/specs/x.md": "shaped\n", ".pose/specs/x.md": "layout one\n"} {
		os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "c")
	commit := git("rev-parse", "HEAD")
	shapedBlob := git("rev-parse", "HEAD:.pose/project/specs/x.md")
	_, _, object, found, err := gitTreeEntry(root, commit, ".pose/project/specs/x.md")
	if err != nil || !found || object != shapedBlob {
		t.Fatalf("the exact recorded name was not answered: %s %v %v, want %s", object, found, err, shapedBlob)
	}
	// A layout-1 name still answers for itself.
	if _, _, object, found, err := gitTreeEntry(root, commit, ".pose/specs/x.md"); err != nil || !found || object != git("rev-parse", "HEAD:.pose/specs/x.md") {
		t.Fatalf("the layout-1 name: %s %v %v", object, found, err)
	}
}
