package pose

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A run's standing is not checked by reading origin objects a Git would
// fetch: in a partial repository with such a Git, the check refuses before
// materializing (batch round 15, gitlinks N2).
func TestARunsStandingIsNotCheckedByFetching(t *testing.T) {
	s, b, now := retentionFixture(t)
	base := ReviewRun{SchemaVersion: 1, Status: ReviewRunCompleted, Scope: "spec:backend", BundleID: b.BundleID, BundleDigest: b.BundleDigest, SealedCommit: b.Payload.Subject.Head, PolicyDigest: directoryDigest(filepath.Join(s.Root, ".pose/policy")), StartedAt: now.Format(time.RFC3339Nano), EndedAt: now.Format(time.RFC3339Nano)}
	run, err := recordB07FixtureRun(t, s, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); why != "" {
		t.Fatalf("control: %s", why)
	}
	saved := gitHonorsNoLazyFetch
	gitHonorsNoLazyFetch = func() bool { return false }
	defer func() { gitHonorsNoLazyFetch = saved }()
	if out, err := exec.Command("git", "-C", s.Root, "config", "remote.origin.promisor", "true").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if why := Provenance(s).ReviewRunStillGoverns(run); !strings.Contains(why, "without fetching") {
		t.Fatalf("a partial repository with a fetching Git was read: %q", why)
	}
}
