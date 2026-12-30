package pose

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Batch round 27 (groups escalation lock wait): a wait for a held escalation
// lock ends with the caller's context, and opens nothing.
func TestAnEscalationLockWaitEndsWithTheContext(t *testing.T) {
	s := Store{Root: t.TempDir()}
	unlock, err := lockPrivateName((DelegationActivity{Root: s.Root}).DelegationPrivateDir, "escalation-locks", "sha256:held")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = lockPrivateNameContext((DelegationActivity{Root: s.Root}).DelegationPrivateDir, ctx, "escalation-locks", "sha256:held")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatalf("the wait did not end with its context: %v after %s", err, time.Since(start))
	}
}
