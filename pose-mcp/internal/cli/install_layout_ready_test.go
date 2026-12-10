package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-instance-layout-docs-and-scaffold R3 (batch review F5, F7): an
// engine whose readers are ready installs a fresh instance in layout 2: the
// project file declares it, the files are at their layout-2 places and no
// layout-1 directory is created. An empty precreated .pose/ is still fresh.
func TestAReadyEngineInstallsLayoutTwo(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a pose binary")
	}
	bin := filepath.Join(t.TempDir(), "pose-ready")
	build := exec.Command("go", "build", "-ldflags", "-X github.com/harne8/pose-mcp/internal/pose.layoutV2ReadinessOverride=ready", "-o", bin, "../../cmd/pose")
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, raw)
	}
	// "staging": the declaration of an interrupted install left only its
	// staging file, which is not instance content (batch round 14, N8);
	// "concurrent": two installs at once end in one layout-2 instance (N1).
	for _, mode := range []string{"absent", "empty", "staging", "concurrent"} {
		precreated := mode != "absent" && mode != "concurrent"
		repo := t.TempDir()
		env := append(os.Environ(), "LC_ALL=C", "POSE_PROJECT_ROOT=", "POSE_PROJECT_ROOTS=", "POSE_DEFAULT_PROJECT_ID=")
		if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
		if precreated {
			if err := os.Mkdir(filepath.Join(repo, ".pose"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		staging := filepath.Join(repo, ".pose", ".project.json.1234567890123456789.tmp")
		if mode == "staging" {
			if err := os.WriteFile(staging, []byte(`{"schema_version":2`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		runs := 1
		if mode == "concurrent" {
			runs = 2
		}
		errs := make(chan string, runs)
		for i := 0; i < runs; i++ {
			go func() {
				install := exec.Command(bin, "install", repo, "--skip-mcp")
				install.Env = env
				out, err := install.CombinedOutput()
				if err != nil {
					errs <- fmt.Sprintf("%v\n%s", err, out)
					return
				}
				// The residue is named for the person, never removed
				// (batch round 23, Round6Staging).
				if mode == "staging" && !strings.Contains(string(out), staging) {
					errs <- "Round6Staging: the install did not name the staging residue:\n" + string(out)
					return
				}
				errs <- ""
			}()
		}
		for i := 0; i < runs; i++ {
			if msg := <-errs; msg != "" {
				t.Fatalf("install (%s): %s", mode, msg)
			}
		}
		if _, err := os.Stat(staging); mode == "staging" && err != nil {
			t.Fatalf("Round6Staging: the install removed a staging file whose owner it cannot prove: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(repo, ".pose", "project.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			LayoutVersion int `json:"layout_version"`
		}
		if json.Unmarshal(raw, &doc) != nil || doc.LayoutVersion != 2 {
			t.Fatalf("%s: the project file declares %s", mode, raw)
		}
		for _, rel := range []string{".pose/project/specs", ".pose/governance/policy", ".pose/governance/validation-matrix.json"} {
			if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel))); err != nil {
				t.Fatalf("%s: %s is missing: %v", mode, rel, err)
			}
		}
		for _, rel := range []string{".pose/specs", ".pose/policy", ".pose/indexes/validation-matrix.json", ".pose/review-profiles", ".pose/workflows", ".pose/templates", ".pose/state"} {
			if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(rel))); err == nil {
				t.Fatalf("%s: the layout-1 path %s was created", mode, rel)
			}
		}
	}
	// Batch review round 3, F1: a .pose/ that already holds layout-1 content
	// without a project file is not fresh, and is not declared layout 2.
	legacy := t.TempDir()
	env := append(os.Environ(), "LC_ALL=C", "POSE_PROJECT_ROOT=", "POSE_PROJECT_ROOTS=", "POSE_DEFAULT_PROJECT_ID=")
	exec.Command("git", "-C", legacy, "init", "-q").Run()
	os.MkdirAll(filepath.Join(legacy, ".pose", "specs"), 0o755)
	os.WriteFile(filepath.Join(legacy, ".pose", "specs", "2026-01-01-legacy-work.md"), []byte("---\nslug: legacy-work\nstatus: draft\n---\n"), 0o644)
	install := exec.Command(bin, "install", legacy, "--skip-mcp")
	install.Env = env
	install.CombinedOutput()
	if raw, err := os.ReadFile(filepath.Join(legacy, ".pose", "project.json")); err == nil {
		var doc struct {
			LayoutVersion int `json:"layout_version"`
		}
		if json.Unmarshal(raw, &doc) == nil && doc.LayoutVersion == 2 {
			t.Fatalf("a .pose/ with layout-1 content was declared layout 2: %s", raw)
		}
	}
	if _, err := os.Stat(filepath.Join(legacy, ".pose", "specs", "2026-01-01-legacy-work.md")); err != nil {
		t.Fatalf("the legacy spec moved or vanished: %v", err)
	}
	// F2: a truncated project file stops the install before it writes.
	truncated := t.TempDir()
	exec.Command("git", "-C", truncated, "init", "-q").Run()
	os.MkdirAll(filepath.Join(truncated, ".pose"), 0o755)
	os.WriteFile(filepath.Join(truncated, ".pose", "project.json"), []byte(`{"schema_vers`), 0o644)
	install = exec.Command(bin, "install", truncated, "--skip-mcp")
	install.Env = env
	if out, err := install.CombinedOutput(); err == nil {
		t.Fatalf("install over a truncated project file succeeded:\n%s", out)
	}
	if entries, _ := os.ReadDir(filepath.Join(truncated, ".pose")); len(entries) != 1 {
		t.Fatalf("install wrote beside a truncated project file: %d entries", len(entries))
	}
}
