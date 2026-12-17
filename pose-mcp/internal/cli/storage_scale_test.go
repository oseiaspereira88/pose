package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStorageLintInputsStayLocal(t *testing.T) {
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
}
