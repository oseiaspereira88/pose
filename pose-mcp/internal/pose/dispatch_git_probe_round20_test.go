package pose

import (
	"context"
	"testing"
	"time"
)

// Batch round 20, dispatch-git-guard N1: the version probe runs on the
// caller's clock: a cancelled setup answers false and is not remembered, so
// a later probe on a live clock reads the version.
func TestTheGitProbeRunsOnTheCallersClock(t *testing.T) {
	gitNoLazyFetch.lock <- struct{}{}
	gitNoLazyFetch.known = false
	<-gitNoLazyFetch.lock
	t.Cleanup(func() {
		gitNoLazyFetch.lock <- struct{}{}
		gitNoLazyFetch.known = false
		<-gitNoLazyFetch.lock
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

// Batch round 21, ProbeLockContext: a caller waiting for a probe another
// caller runs stops waiting when its own context ends.
func TestAWaitForTheGitProbeEndsWithTheCallersContext(t *testing.T) {
	gitNoLazyFetch.lock <- struct{}{}
	saved := gitNoLazyFetch.known
	gitNoLazyFetch.known = false
	done := make(chan bool, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { done <- GitHonorsNoLazyFetchContext(ctx) }()
	cancel()
	select {
	case ok := <-done:
		if ok {
			t.Error("a cancelled wait answered true")
		}
	case <-time.After(5 * time.Second):
		t.Error("ProbeLockContext: the wait outlived the caller's context")
	}
	gitNoLazyFetch.known = saved
	<-gitNoLazyFetch.lock
}
