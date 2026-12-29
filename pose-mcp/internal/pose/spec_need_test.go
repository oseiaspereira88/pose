package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func specNeedRepo(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	spec := func(slug, status string, paths ...string) {
		body := "---\nslug: " + slug + "\nstatus: " + status + "\ncreated_at: 2026-12-01\ncompleted_at:\n---\n\n# Spec: " + slug + "\n\n### Artifacts\n"
		for _, p := range paths {
			body += "- modified: " + p + "\n"
		}
		write(".pose/specs/"+slug+".md", body)
	}
	write(".pose/policy/settings.json", `{"schema_version":1,"values":{"work.contract_surfaces":["api/schemas/**","cli/help.go"]}}`)
	spec("alpha", "in-progress", "lib/a.go", "lib/shared.go")
	spec("beta", "in-progress", "lib/b.go", "lib/shared.go")
	spec("gamma", "done", "lib/old.go")
	for _, f := range []string{"lib/a.go", "lib/b.go", "lib/shared.go", "lib/old.go", "lib/free.go", "cli/help.go"} {
		write(f, "package lib\n")
	}
	write("api/schemas/v1/x.json", "{}\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	return root, git
}

// Spec pose-spec-need-is-measured R2, R3: the level follows the
// declarations and the contract surfaces.
func TestSpecNeedLevels(t *testing.T) {
	root, _ := specNeedRepo(t)
	s := Store{Root: root}
	for _, tc := range []struct {
		paths []string
		level string
		spec  string
	}{
		{[]string{"lib/a.go"}, SpecNeedReuse, "alpha"},
		{[]string{"lib/shared.go"}, SpecNeedChoose, ""},
		{[]string{"lib/old.go"}, SpecNeedClosed, "gamma"},
		{[]string{"lib/free.go"}, SpecNeedNone, ""},
		{[]string{"lib/a.go", "api/schemas/v1/x.json"}, SpecNeedSpec, ""},
		{[]string{"cli/help.go"}, SpecNeedSpec, ""},
	} {
		need, err := Needs(s).SpecNeedFor("test", tc.paths)
		if err != nil {
			t.Fatal(err)
		}
		if need.Level != tc.level || need.Spec != tc.spec {
			t.Errorf("%v: level %s:%s, want %s:%s (%+v)", tc.paths, need.Level, need.Spec, tc.level, tc.spec, need.Paths)
		}
		if (need.Level == SpecNeedSpec) != (len(need.Questions) == 0) {
			t.Errorf("%v: the judgment questions are listed only outside spec: %v", tc.paths, need.Questions)
		}
	}
	// A provider the integration detectors find is a contract surface
	// without a declared glob (R3).
	if err := os.WriteFile(filepath.Join(root, "lib/svc.proto"), []byte("syntax = \"proto3\";\nservice Billing {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lib/mcp_tools.json"), []byte(`{"tools":[{"name":"billing_charge","inputSchema":{"type":"object"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, protocol := range map[string]string{"lib/svc.proto": "provider:grpc", "lib/mcp_tools.json": "provider:mcp"} {
		need, err := Needs(s).SpecNeedFor("test", []string{path})
		if err != nil || need.Level != SpecNeedSpec || !strings.HasPrefix(need.Paths[0].Contract, "provider:") {
			t.Fatalf("a detected provider is not a contract surface: %s %v %+v", protocol, err, need)
		}
	}
}

// R2: the working tree against HEAD, untracked included, and a range.
func TestChangedPathsReadsTheTreeAndARange(t *testing.T) {
	root, git := specNeedRepo(t)
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edited\n"), 0o644)
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	paths, err := ChangedPaths(root, "")
	if err != nil || strings.Join(paths, ",") != "lib/a.go,lib/new.go" {
		t.Fatalf("working tree: %v %v", paths, err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "next")
	paths, err = ChangedPaths(root, "HEAD~1..HEAD")
	if err != nil || strings.Join(paths, ",") != "lib/a.go,lib/new.go" {
		t.Fatalf("range: %v %v", paths, err)
	}
	if _, err := ChangedPaths(root, "--output=/tmp/x"); err == nil {
		t.Fatal("an option was taken as a range")
	}
}

// R4: since the last tag, a commit touching a declared surface with no
// trailer is named, and a commit with the trailer of a spec done in its
// parent is named unless it holds derived outputs only.
func TestSpecTrailerAudit(t *testing.T) {
	root, git := specNeedRepo(t)
	s := Store{Root: root}
	if u, c, base, err := Changes(s).SpecTrailerAudit(); err != nil || base != "" || len(u)+len(c) != 0 {
		t.Fatalf("with no tag the audit reads nothing: %v %v %q %v", u, c, base, err)
	}
	git("tag", "v1.0.0")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // help\n"), 0o644)
	git("commit", "-qam", "help without a trailer")
	os.WriteFile(filepath.Join(root, "lib/free.go"), []byte("package lib // free\n"), 0o644)
	git("commit", "-qam", "free without a trailer")
	os.WriteFile(filepath.Join(root, "lib/old.go"), []byte("package lib // later\n"), 0o644)
	git("commit", "-qam", "later change of a closed spec", "-m", "POSE-Spec: gamma")
	os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{}\n"), 0o644)
	git("add", "-A")
	git("commit", "-qm", "index after closing gamma", "-m", "POSE-Spec: gamma")
	// The commit that closes a spec carries its trailer: its parent has it
	// in progress.
	raw, _ := os.ReadFile(filepath.Join(root, ".pose/specs/beta.md"))
	os.WriteFile(filepath.Join(root, ".pose/specs/beta.md"), []byte(strings.Replace(string(raw), "status: in-progress", "status: done", 1)), 0o644)
	git("commit", "-qam", "close beta", "-m", "POSE-Spec: beta")
	untrailed, closed, base, err := Changes(s).SpecTrailerAudit()
	if err != nil || base != "v1.0.0" {
		t.Fatal(base, err)
	}
	if len(untrailed) != 1 || untrailed[0].Subject != "help without a trailer" || strings.Join(untrailed[0].Paths, ",") != "cli/help.go" {
		t.Fatalf("untrailed: %+v", untrailed)
	}
	if len(closed) != 1 || closed[0].Spec != "gamma" || closed[0].Subject != "later change of a closed spec" || !AfterSpecTrailerRule(closed[0].Date) {
		t.Fatalf("closed: %+v", closed)
	}
}

func TestSurfaceGlobs(t *testing.T) {
	for glob, cases := range map[string]map[string]bool{
		"api/schemas/**": {"api/schemas/v1/x.json": true, "api/schemas": true, "api/other.json": false},
		"cli/*.go":       {"cli/help.go": true, "cli/sub/help.go": false},
		"**/openapi.yml": {"openapi.yml": true, "a/b/openapi.yml": true, "a/openapi.yaml": false},
	} {
		for name, want := range cases {
			if MatchSurfaceGlob(glob, name) != want {
				t.Errorf("%s ~ %s: want %v", glob, name, want)
			}
		}
	}
	for _, bad := range []string{`"x"`, `["/abs"]`, `["a/../b"]`, `["a//b"]`, `["["]`, `[""]`} {
		if _, err := settingapi.ParseSurfaceGlobs(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	if globs, err := settingapi.ParseSurfaceGlobs(`["a/**","b/*.go"]`); err != nil || len(globs) != 2 {
		t.Fatal(globs, err)
	}
}

// TestAMergeAnswersOnlyForWhatItChangesItself covers spec
// pose-check-warnings-are-real R3: a merge with no trailer that only brings
// trailed commits is no untrailed commit; the commits it brings are judged
// one by one, so one without a trailer is still named, and a merge that
// changes a surface itself, as a conflict's resolution, is named too.
func TestAMergeAnswersOnlyForWhatItChangesItself(t *testing.T) {
	root, git := specNeedRepo(t)
	s := Store{Root: root}
	git("tag", "v1.0.0")
	git("checkout", "-q", "-b", "topic")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // topic\n"), 0o644)
	git("commit", "-qam", "topic change", "-m", "POSE-Spec: alpha")
	git("checkout", "-q", "main")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // main\n"), 0o644)
	git("commit", "-qam", "main change", "-m", "POSE-Spec: alpha")
	git("merge", "-q", "--no-ff", "-m", "Merge branch 'topic'", "topic")
	if u, _, _, err := Changes(s).SpecTrailerAudit(); err != nil || len(u) != 0 {
		t.Fatalf("R3: a merge of trailed commits was named: %+v %v", u, err)
	}
	git("checkout", "-q", "-b", "bare")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // bare\n"), 0o644)
	git("commit", "-qam", "bare change")
	git("checkout", "-q", "main")
	git("merge", "-q", "--no-ff", "-m", "Merge branch 'bare'", "bare")
	u, _, _, err := Changes(s).SpecTrailerAudit()
	if err != nil || len(u) != 1 || u[0].Subject != "bare change" {
		t.Fatalf("R3: the untrailed commit a merge brought is not named alone: %+v %v", u, err)
	}
	// A conflict resolved in the merge is the merge's own change.
	git("checkout", "-q", "-b", "left")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // left\n"), 0o644)
	git("commit", "-qam", "left", "-m", "POSE-Spec: alpha")
	git("checkout", "-q", "main")
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // right\n"), 0o644)
	git("commit", "-qam", "right", "-m", "POSE-Spec: alpha")
	cmd := exec.Command("git", "-C", root, "merge", "-q", "left")
	cmd.Run()
	os.WriteFile(filepath.Join(root, "cli/help.go"), []byte("package lib // resolved\n"), 0o644)
	git("commit", "-qam", "Merge branch 'left' with a resolution")
	u, _, _, err = Changes(s).SpecTrailerAudit()
	if err != nil || len(u) != 2 || u[0].Subject != "Merge branch 'left' with a resolution" || strings.Join(u[0].Paths, ",") != "cli/help.go" {
		t.Fatalf("R3: the merge's own resolution is not named: %+v %v", u, err)
	}
}
