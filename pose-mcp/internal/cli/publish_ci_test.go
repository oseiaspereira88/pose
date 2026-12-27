package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPublishCIWaitsForPinnedRuns(t *testing.T) {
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
