package delivery

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeArtifactTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func artifactGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func artifactGitFixture(t *testing.T) (root, base, head string) {
	t.Helper()
	root = t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error","orphan":"warning"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- modified: internal/core.go\n- created: internal/new.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "internal/core.go", "package internal\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")
	base = artifactGit(t, root, "rev-parse", "HEAD")
	writeArtifactTestFile(t, root, "internal/core.go", "package internal\n// changed\n")
	writeArtifactTestFile(t, root, "internal/new.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/core.go", "internal/new.go")
	artifactGit(t, root, "commit", "-q", "-m", "implement alpha", "-m", "POSE-Spec: alpha")
	head = artifactGit(t, root, "rev-parse", "HEAD")
	return root, base, head
}

func groupGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func withCommitIdentity(t *testing.T, root string) {
	t.Helper()
	for _, kv := range [][2]string{{"user.name", "Closer"}, {"user.email", "closer@example.invalid"}} {
		if out, err := exec.Command("git", "-C", root, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("git config: %v %s", err, out)
		}
	}
}

// A standalone repository with every attribute source inside the root.
func localPatchAttributes(t *testing.T, root string) {
	t.Helper()
	t.Setenv("GIT_ATTR_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".git", "pose-test-config"))
}

// at is root read by Git directly, with no instance behind it.
func at(root string) Repository { return Repository{Root: root} }
