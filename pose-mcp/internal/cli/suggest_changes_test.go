package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func suggestChangesRepo(t *testing.T) (string, func(args ...string)) {
	t.Helper()
	// The commits carry a fixed date after the trailer rule's adoption, so
	// the audit does not depend on the test machine's clock (batch round
	// 28, trailer-date-fixtures); a test that needs an earlier date sets it.
	setCommitDate(t, "2026-12-15T12:00:00Z")
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	files := map[string]string{
		".pose/policy/settings.json": `{"schema_version":1,"values":{"work.contract_surfaces":["api/**"]}}`,
		".pose/specs/alpha.md":       "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: alpha\n\n### Artifacts\n- modified: lib/a.go\n",
		".pose/specs/gamma.md":       "---\nslug: gamma\nstatus: done\ncreated_at: 2026-12-01\ncompleted_at: 2026-12-02\n---\n\n# Spec: gamma\n\n### Artifacts\n- modified: lib/old.go\n",
		"lib/a.go":                   "package lib\n",
		"lib/old.go":                 "package lib\n",
		"api/v1.json":                "{}\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	return root, git
}

// Spec pose-spec-need-is-measured R2: pose suggest --changes reports each
// touched path and the level, in text and JSON.
func TestSuggestChangesReportsTheLevel(t *testing.T) {
	root, git := suggestChangesRepo(t)
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // x\n"), 0o644)
	code, out := runPose(t, root, "suggest", "--changes")
	if code != 0 || !strings.Contains(out, "lib/a.go") || !strings.Contains(out, "suggest.changes.level=reuse:alpha") || !strings.Contains(out, "Does the change add or alter a requirement?") {
		t.Fatalf("text: %d %s", code, out)
	}
	git("commit", "-qam", "edit")
	os.WriteFile(filepath.Join(root, "api/v1.json"), []byte("{\"x\":1}\n"), 0o644)
	git("commit", "-qam", "api")
	code, out = runPose(t, root, "suggest", "--changes", "HEAD~2..HEAD", "--json")
	var doc struct {
		Schema string `json:"schema"`
		Level  string `json:"level"`
		Paths  []struct {
			Path     string `json:"path"`
			Contract string `json:"contract"`
		} `json:"paths"`
		Candidates []string `json:"candidates"`
		Questions  []string `json:"questions"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &doc) != nil || doc.Schema != "pose.suggest.changes/v1" || doc.Level != "spec" || len(doc.Paths) != 2 || len(doc.Questions) != 0 || strings.Join(doc.Candidates, ",") != "alpha" {
		t.Fatalf("json: %d %s", code, out)
	}
	if code, out := runPose(t, root, "suggest", "feature", "--changes"); code == 0 {
		t.Fatalf("a task type was taken with --changes: %s", out)
	}
}

// R4: check warns about an untrailed commit touching a declared surface and
// fails on a later commit carrying a closed spec's trailer.
func TestCheckAuditsSpecTrailersSinceTheTag(t *testing.T) {
	root, git := suggestChangesRepo(t)
	git("tag", "v1.0.0")
	os.WriteFile(filepath.Join(root, "api/v1.json"), []byte("{\"y\":1}\n"), 0o644)
	git("commit", "-qam", "api without a trailer")
	run := func() (string, int, int) {
		var out, errOut bytes.Buffer
		checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
		checker.checkSpecTrailers()
		return out.String(), checker.errors, checker.warnings
	}
	if out, errs, warns := run(); errs != 0 || warns != 1 || !strings.Contains(out, "api without a trailer") || !strings.Contains(out, "api/v1.json") {
		t.Fatalf("untrailed: %d %d %s", errs, warns, out)
	}
	os.WriteFile(filepath.Join(root, "lib/old.go"), []byte("package lib // later\n"), 0o644)
	git("commit", "-qam", "later change", "-m", "POSE-Spec: gamma")
	if out, errs, _ := run(); errs != 1 || !strings.Contains(out, "carries the trailer of spec gamma") {
		t.Fatalf("closed trailer: %d %s", errs, out)
	}
}

// Batch round 28, preflight-after-spec-creation: the feature workflow and
// skill, in the source, the translations and the scaffold, put the preflight
// at the decision to create a spec, before any implementation step.
func TestThePreflightComesAtTheSpecCreationDecision(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{
		".pose/workflows/feature.md", ".agents/skills/pose-feature/SKILL.md",
		"locales/pt-BR/.pose/workflows/feature.md", "locales/pt-BR/.agents/skills/pose-feature/SKILL.md",
		"pose-mcp/internal/scaffold/dist/.pose/workflows/feature.md", "pose-mcp/internal/scaffold/dist/.agents/skills/pose-feature/SKILL.md",
		"pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/feature.md", "pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-feature/SKILL.md",
	} {
		// This repository's own .pose/ is read where its layout keeps it.
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", filepath.FromSlash(posemodel.ResolveInstanceRef(filepath.Join("..", "..", ".."), rel))))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		preflight := strings.Index(text, "pose suggest --changes")
		create := strings.Index(text, "pose new-spec <slug>")
		if create < 0 {
			create = strings.Index(text, "criar a spec")
		}
		if create < 0 {
			create = strings.Index(text, "create the spec")
		}
		implement := strings.Index(text, "POSE-Spec: <slug>")
		if preflight < 0 || create < 0 || implement < 0 || preflight > implement || abs(preflight-create) > 600 {
			t.Fatalf("%s: the preflight (%d) is not at the creation decision (%d), before the implementation (%d)", rel, preflight, create, implement)
		}
	}
}

// setCommitDate fixes the author and committer dates of the commits a test
// makes from here on.
func setCommitDate(t *testing.T, date string) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_DATE", date)
	t.Setenv("GIT_COMMITTER_DATE", date)
}

// Batch round 28, trailer-date-fixtures: a closed spec's trailer on a commit
// dated before the rule's adoption is counted in one warning, not an error.
func TestAClosedTrailerBeforeTheRuleIsCounted(t *testing.T) {
	root, git := suggestChangesRepo(t)
	setCommitDate(t, "2026-12-03T12:00:00Z")
	git("tag", "v1.0.0")
	os.WriteFile(filepath.Join(root, "lib/old.go"), []byte("package lib // earlier\n"), 0o644)
	git("commit", "-qam", "earlier change", "-m", "POSE-Spec: gamma")
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkSpecTrailers()
	if checker.errors != 0 || !strings.Contains(out.String(), "predate the rule") {
		t.Fatalf("trailer-date-fixtures: %d errors: %s", checker.errors, out.String())
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Batch round 29, N14: an earlier commit carrying two closed trailers is one
// commit in the warning, not two.
func TestAnEarlierCommitWithTwoClosedTrailersCountsOnce(t *testing.T) {
	root, git := suggestChangesRepo(t)
	os.WriteFile(filepath.Join(root, ".pose/specs/delta.md"), []byte("---\nslug: delta\nstatus: done\ncreated_at: 2026-12-01\ncompleted_at: 2026-12-02\n---\n\n# Spec: delta\n\n### Artifacts\n- modified: lib/old.go\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "delta")
	setCommitDate(t, "2026-12-03T12:00:00Z")
	git("tag", "v1.0.0")
	os.WriteFile(filepath.Join(root, "lib/old.go"), []byte("package lib // earlier\n"), 0o644)
	git("commit", "-qam", "earlier change", "-m", "POSE-Spec: gamma\nPOSE-Spec: delta")
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkSpecTrailers()
	if checker.errors != 0 || !strings.Contains(out.String(), "1 commit(s)") {
		t.Fatalf("N14: %d errors: %s", checker.errors, out.String())
	}
}
