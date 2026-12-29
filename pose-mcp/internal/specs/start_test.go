package specs

import (
	"errors"
	"github.com/harne8/pose-mcp/internal/core"
	"testing"
)

func TestStartJournalRecovery(t *testing.T) {
	t.Parallel()
	raw := []byte("---\nslug: work\nstatus: draft\n---\n")
	plan := StartPlan[string, string, string]{Spec: "work", SpecDigest: core.DigestHex(raw), Ready: true}
	plan.Digest = plan.PlanDigest()
	plan.Warnings = []string{"advisory"}
	current := plan
	record := StartRecord[string]{Phase: "baseline-recorded", PlanDigest: plan.Digest, SpecDigestBefore: plan.SpecDigest, SpecDigestAfter: core.DigestHex([]byte(SetLifecycle(string(raw), "work", "in-progress")))}
	writes, removed, locks := 0, false, 0
	read := func(string) ([]byte, error) { return raw, nil }
	j := StartJournal[string, string, string]{
		Adopted: func() (bool, error) { return true, nil }, Validate: core.ValidateSlug,
		Lock:       func(string, string) (func(), error) { locks++; return func() { locks-- }, nil },
		ReadRecord: func(string) (StartRecord[string], bool, error) { return record, true, nil },
		ReadSource: read, ReadBySlug: read,
		Preview: func(string) (StartPlan[string, string, string], error) { return current, nil },
		WriteRecord: func(_ string, r StartRecord[string], exclusive bool) error {
			if exclusive || locks != 1 {
				t.Fatal("invalid journal update")
			}
			record = r
			return nil
		},
		Transition: func(_ string, next []byte, before string) error {
			if before != core.DigestHex(raw) || locks != 1 {
				t.Fatal("unguarded transition")
			}
			writes++
			raw = next
			return nil
		},
		RemoveRecord: func(string) error { removed = true; return nil },
	}
	check := func(want string) {
		t.Helper()
		got, err := j.Recovery("work", plan.Digest)
		if err != nil || got != want || locks != 0 {
			t.Fatalf("recovery %q, %v, locks %d", got, err, locks)
		}
	}
	check(StartRecoveryRetry)
	current.Ready = false
	current.Digest = current.PlanDigest()
	check(StartRecoveryStale)
	if _, err := j.Apply(plan, plan.Digest, nil, false); err == nil || err.Error() != "start: spec-not-ready" || writes != 0 {
		t.Fatalf("stale apply %v", err)
	}
	if err := j.Cancel("work"); err != nil || !removed {
		t.Fatalf("cancel %v", err)
	}
	// Restore the interrupted journal and retry with the original readiness.
	removed = false
	current = plan
	stop := errors.New("interrupted")
	if _, err := j.Apply(plan, plan.Digest, func(phase string) error {
		if phase == "transitioned" {
			return stop
		}
		return nil
	}, false); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	current.Ready = false
	check(StartRecoveryPublished)
	if err := j.Cancel("work"); err == nil || removed {
		t.Fatal("cancelled a published transition")
	}
	if _, err := j.Resume("work", plan.Digest, nil); err != nil || writes != 1 {
		t.Fatalf("resume %v, writes %d", err, writes)
	}
	check(StartRecoveryStarted)
}
