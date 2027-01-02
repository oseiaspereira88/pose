package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPublishCIWaitsForPinnedRuns(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	good := publicationRun{ID: 1, Head: "abc", Name: "build", Status: "completed", Conclusion: "success"}
	other := publicationRun{ID: 2, Head: "abc", Name: "test", Status: "queued"}
	for _, conclusion := range []string{"success", "failure", "cancelled", "skipped"} {
		done := other
		done.Status, done.Conclusion = "completed", conclusion
		pages := [][]publicationRun{nil, {good}, {good, other}, {done, good}, {good, done}}
		result, err := watchPublication(ctx, "abc", func(context.Context) ([]publicationRun, error) {
			if len(pages) == 0 {
				t.Fatal("unexpected poll")
			}
			first := pages[0]
			pages = pages[1:]
			return first, nil
		}, 0)
		if (err != nil) != (conclusion == "failure" || conclusion == "cancelled") || len(pages) != 0 || !strings.Contains(result, "test (#2) "+conclusion) {
			t.Fatal(result, err)
		}
	}
}

func TestPublishCIRefusesUnobservedSuccess(t *testing.T) {
	t.Parallel()
	good := publicationRun{ID: 1, Head: "abc", Status: "completed", Conclusion: "success"}
	for _, runs := range [][]publicationRun{nil, {good, good}, {{ID: 1, Head: "other", Status: "completed", Conclusion: "success"}}, {{ID: 1, Head: "abc", Status: "completed", Conclusion: "unrecognized"}}} {
		result, err := watchPublication(context.Background(), "abc", func(context.Context) ([]publicationRun, error) { return runs, nil }, 0)
		if err == nil || result != "" {
			t.Fatal(result, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := watchPublication(ctx, "abc", nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	msg, err := observePublication(t.TempDir(), "invalid", "abc", "skip")
	if err != nil || msg != "CI não observado (delivery.ci_observation=skip)" {
		t.Fatal(msg, err)
	}
}

func TestPublishCIRestrictsProvider(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"git@github.com:owner/repo.git", "https://user:secret@github.com/owner/repo", "ssh://git@github.com/owner/repo.git"} {
		if got := publicationProject(raw); got != "owner/repo" {
			t.Fatal(got)
		}
	}
	for _, raw := range []string{"https://github.com.invalid/owner/repo", "https://github.com/a/b?token=x", "file:///tmp/remote", "https://github.com/owner/..", "https://github.com/a/b\nhttps://github.com/b/a"} {
		if got := publicationProject(raw); got != "" {
			t.Fatal(got)
		}
	}
}

func TestPublishCIReportAndCloseout(t *testing.T) {
	t.Parallel()
	for _, summary := range []string{"CI não observado (delivery.ci_observation=skip)", "CI observado: tests (#42) failure", "CI observado: lint (#1) success"} {
		var lines publishLines
		reportPublicationCI(&lines, "abc", summary)
		if strings.Join(lines.lines, "\n") != "publish.ci="+summary+"\npublish.closeout=abc "+summary {
			t.Fatal(lines.lines)
		}
	}
}

func TestPublishCISkipAfterPinnedPush(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "local.git")
	if err := exec.Command("git", "init", "--bare", "-q", remote).Run(); err != nil {
		t.Fatal(err)
	}
	git("remote", "add", "origin", remote)
	if code, out := runSettings(t, root, "set", "delivery.ci_observation", "skip", "--apply"); code != 0 {
		t.Fatal(out)
	}
	git("add", "-A")
	git("commit", "-m", "fixture")
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		return 0, ""
	}
	var lines publishLines
	if code := publishSteps(root, "alpha", "origin", &lines); code != 0 {
		t.Fatal(lines.lines)
	}
	head, err := exec.Command("git", "-C", remote, "rev-parse", "main").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := "publish.closeout=" + strings.TrimSpace(string(head)) + " CI não observado (delivery.ci_observation=skip)"
	if lines.lines[len(lines.lines)-1] != want {
		t.Fatal(lines.lines)
	}
}

func TestPublishCIGitHubAdapter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := `#!/bin/sh
[ "$4" = 'repos/owner/repo/actions/runs?head_sha=abc&per_page=100&page=1' ] || exit 1
echo '{"total_count":1,"workflow_runs":[{"id":2,"head_sha":"abc","name":"lint","status":"completed","conclusion":"success"}]}'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	runs, err := publicationRuns(context.Background(), "owner/repo", "abc")
	if err != nil || len(runs) != 1 || runs[0].ID != 2 {
		t.Fatal(runs, err)
	}
	if _, err := publicationRuns(context.Background(), "owner/repo", "different"); err == nil {
		t.Fatal("missing adapter error")
	}
}
