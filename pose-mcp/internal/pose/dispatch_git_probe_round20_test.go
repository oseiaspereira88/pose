package pose

import (
	"context"
	"testing"
)

// Batch round 20, dispatch-git-guard N1: the version probe runs on the
// caller's clock: a cancelled setup answers false and is not remembered, so
// a later probe on a live clock reads the version.
func TestTheGitProbeRunsOnTheCallersClock(t *testing.T) {
	gitNoLazyFetch.mu.Lock()
	gitNoLazyFetch.known = false
	gitNoLazyFetch.mu.Unlock()
	t.Cleanup(func() {
		gitNoLazyFetch.mu.Lock()
		gitNoLazyFetch.known = false
		gitNoLazyFetch.mu.Unlock()
	})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if GitHonorsNoLazyFetchContext(cancelled) {
		t.Fatal("N1: a probe under a cancelled setup ran")
	}
	if err := RequireGitNeverFetchesContext(cancelled); err == nil {
		t.Fatal("N1: the guard passed under a cancelled setup")
	}
	if !gitVersionHonorsNoLazyFetch(gitVersionForTest(t)) {
		t.Skip("this Git ignores GIT_NO_LAZY_FETCH")
	}
	if !GitHonorsNoLazyFetchContext(context.Background()) {
		t.Fatal("N1: a cancelled probe was remembered")
	}
}

func gitVersionForTest(t *testing.T) string {
	t.Helper()
	out, err := gitCommand("version").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
