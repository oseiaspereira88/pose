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
	// A snapshot shares its layout only for a captured commit. Moving refs
	// and failed reads must not pin a historical spelling.
	for _, tc := range []struct {
		rev   string
		want  int
		fails bool
	}{{commit, LayoutVersion1, false}, {"HEAD", 0, false}, {strings.Repeat("f", len(commit)), 0, true}} {
		tree := releaseTree{root: root, commit: tc.rev}
		for _, rel := range []string{".pose/specs/x.md", ".pose/specs/y.md"} {
			spelled, err := tree.treeLayoutSpelling(rel)
			if (err != nil) != tc.fails || tree.layout != tc.want || (!tc.fails && spelled != rel) {
				t.Fatalf("revision %s: %s, layout %d, %v", tc.rev, spelled, tree.layout, err)
			}
		}
	}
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

// Batch round 24, N2: in a layout-1 instance, a layout-2-shaped name the
// tree does not hold is absent, though its layout-1 spelling is there.
func TestALayoutOneTreeKeepsAbsenceOfTheExactName(t *testing.T) {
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
	os.MkdirAll(filepath.Join(root, ".pose", "specs"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "specs", "x.md"), []byte("layout one\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "c")
	if _, _, object, found, err := gitTreeEntry(root, git("rev-parse", "HEAD"), ".pose/project/specs/x.md"); err != nil || found {
		t.Fatalf("an absent exact name answered with its layout-1 spelling: %s %v %v", object, found, err)
	}
}

// Batch round 24, N1 and N3: a layout-1 instance classifies a
// layout-2-shaped path by its own spelling; only layout 2 maps it back.
func TestALayoutOneInstanceClassifiesByItsOwnSpelling(t *testing.T) {
	differs, classDiffers := 0, 0
	for from, to := range layoutV2Map {
		if from == to {
			continue
		}
		shaped := ".pose/" + to + "/record.json"
		if isAdministrativePathIn(2, shaped) && !isAdministrativePathIn(1, shaped) {
			differs++
		}
		one, _ := reviewBundlePathClass(1, shaped, ScopeRef{Kind: "spec", Slug: "\x00none"}, nil)
		two, _ := reviewBundlePathClass(2, shaped, ScopeRef{Kind: "spec", Slug: "\x00none"}, nil)
		mapped, _ := reviewBundlePathClass(1, ".pose/"+from+"/record.json", ScopeRef{Kind: "spec", Slug: "\x00none"}, nil)
		if two != mapped {
			t.Fatalf("%s: layout 2 class %q, want the class of its layout-1 path %q", shaped, two, mapped)
		}
		if one != two {
			classDiffers++
		}
	}
	if classDiffers == 0 {
		t.Fatal("no layout-2-shaped path has another review class in a layout-1 instance; the check proves nothing")
	}
	if differs == 0 {
		t.Fatal("no layout-2-shaped path is classified differently in the two layouts; the check proves nothing")
	}
}
