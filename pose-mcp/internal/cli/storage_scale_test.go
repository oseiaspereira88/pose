package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

func TestStorageLintInputsStayLocal(t *testing.T) {
	t.Parallel()
	first, second := newGitRepo(t), newGitRepo(t)
	inputs := newLintInputs()
	for _, root := range []string{first, second} {
		if got, err := inputs.rootAt(root); err != nil || got != root {
			t.Fatalf("%s: %v %s", root, err, got)
		}
		dir := filepath.Join(root, "specs")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		write := func(name string) {
			if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte("---\nslug: "+name+"\n---\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write("original")
		if got := inputs.followupSlugs(dir); !got["original"] || len(got) != 1 {
			t.Fatal(got)
		}
		write("later")
		if inputs.followupSlugs(dir)["later"] || !newLintInputs().followupSlugs(dir)["later"] {
			t.Fatal("expected one slug set per directory per lint invocation")
		}
	}
}

// The Linux qualification runner measures child I/O and transcript access.
// The matrix explicitly selects this end-to-end check with -run.
func TestStorageScale(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("the scale probe needs procfs and inotify")
	}
	script := filepath.Join("..", "..", "..", "scripts", "bench_governance.py")
	if _, err := os.Stat(script); os.IsNotExist(err) {
		t.Skip("engine-only checkout without the repository harness")
	}
	controls := exec.CommandContext(t.Context(), "python3", "-B", filepath.Join(filepath.Dir(script), "test_bench_pose_storage.py"))
	if out, err := controls.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	bin := filepath.Join(t.TempDir(), "pose")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "./cmd/pose")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	check := exec.CommandContext(t.Context(), "python3", "-B", script, "storage", "--binary", bin)
	if out, err := check.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	publication := exec.CommandContext(t.Context(), "python3", "-B",
		filepath.Join(filepath.Dir(script), "bench_index_publication.py"), "--binary", bin, "--require-reuse")
	if out, err := publication.CombinedOutput(); err != nil {
		t.Fatalf("index publication: %v: %s", err, out)
	}
}

func TestStorageIndexEmptyPublicationKeepsHead(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	head := gitOut(t, root, "rev-parse", "HEAD")
	hash, err := commitIndexPaths(root, nil, "chore(pose): index")
	if err != nil || hash != "" || gitOut(t, root, "rev-parse", "HEAD") != head {
		t.Fatalf("empty index publication made a commit or failed: %q %v", hash, err)
	}
}

func TestStorageIndexPublicationPreservesOnlyVerifiedSource(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"pure", "mixed", "wrong-generation", "no-trailer", "other-path"} {
		t.Run(kind, func(t *testing.T) {
			root := indexBuildFixtureRoot(t, "proj.cost")
			indexBuildWriteFixture(t, root, ".pose/specs/a.md", "---\nslug: a\nstatus: done\n---\n# A\n")
			indexBuildWriteFixture(t, root, ".pose/specs/b.md", "---\nslug: b\nstatus: draft\ndepends_on: spec:a\n---\n# B\n")
			fixtureGit(t, root, "init", "-q")
			withCommitIdentity(t, root)
			fixtureGit(t, root, "add", ".")
			fixtureGit(t, root, "commit", "-qm", "base")
			base := fixtureGit(t, root, "rev-parse", "HEAD")
			publish := func() string {
				t.Helper()
				if code, _, detail := runIndex(t, root); code != 0 {
					t.Fatalf("index: %s", detail)
				}
				generation, err := posepkg.CurrentIndexGenerationID(root)
				if err != nil {
					t.Fatal(err)
				}
				return generation
			}
			first := publish()
			body := posepkg.IndexCommitMessage("index", first)
			switch kind {
			case "mixed":
				body += "POSE-Spec: a\n"
			case "wrong-generation":
				body = posepkg.IndexCommitMessage("index", "gen-0000000000000000")
			case "no-trailer":
				body = "index"
			case "other-path":
				indexBuildWriteFixture(t, root, "other.txt", "other")
				fixtureGit(t, root, "add", "other.txt")
			}
			for _, name := range append([]string{"generation.json"}, posepkg.IndexGenerationFiles...) {
				fixtureGit(t, root, "add", ".pose/indexes/"+name)
			}
			fixtureGit(t, root, "commit", "-qm", body)
			head := fixtureGit(t, root, "rev-parse", "HEAD")
			assertSource := func(want string) {
				t.Helper()
				if !strings.Contains(string(indexBytes(t, root, "spec-graph.json")), `"source_revision": "`+want+`"`) {
					t.Fatalf("missing source revision %s", want)
				}
			}
			second := publish()
			if kind != "pure" {
				assertSource(head)
				return
			}
			if first != second {
				t.Fatalf("index-only commit caused another generation: %s -> %s", first, second)
			}
			assertSource(base)
			indexBuildWriteFixture(t, root, ".pose/specs/a.md", "---\nslug: a\nstatus: done\n---\n# Updated\n")
			if third := publish(); third == first {
				t.Fatal("changed inputs reused a previous generation")
			}
			assertSource(head)
		})
	}
}

func TestStorageLintVisitBinding(t *testing.T) {
	t.Parallel()
	a, b := newGitRepo(t), newGitRepo(t)
	inputs := newLintInputs()
	inputs.project = a
	inputs.visiting = &posepkg.Spec{Slug: "current", Body: "local"}
	lookup := inputs.lookup(a)
	got, err := lookup("current")
	if err != nil || got.Body != "local" {
		t.Fatal(got, err)
	}
	got.Body = "changed"
	if inputs.visiting.Body != "local" {
		t.Fatal("mutated visitor")
	}
	if _, err := lookup("other"); err == nil {
		t.Fatal("crossed slug")
	}
	if _, err := inputs.lookup(b)("current"); err == nil {
		t.Fatal("crossed project")
	}
	inputs.visiting = nil
	if _, err := lookup("current"); err == nil {
		t.Fatal("outlived visit")
	}
}
