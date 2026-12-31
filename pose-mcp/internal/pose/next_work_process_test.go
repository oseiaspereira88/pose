package pose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type queueProcessInput struct {
	Root, Claim string
	Attempt     DelegatedReviewAttempt
	Interrupt   bool
}

// Reenter the test binary with a separate lock table and file descriptors.
// Exit inside the guard to model loss of the dispatcher after the claim is
// durable but before the exclusive attempt publication.
func TestQueueDispatchProcess(t *testing.T) {
	if os.Getenv("POSE_TEST_QUEUE_PROCESS") == "1" {
		var input queueProcessInput
		if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
			t.Fatal(err)
		}
		s := ProjectRead{Root: input.Root}
		publish := DispatchRuns(s).begin().publish
		if input.Interrupt {
			publish = func(a DelegatedReviewAttempt, claim string, now func() time.Time) error {
				return publishQueueAttemptWith(s, a, claim, now, func(string, DelegatedReviewAttempt) error { os.Exit(23); return nil })
			}
		}
		err := publish(input.Attempt, input.Claim, time.Now)
		if err != nil {
			if input.Interrupt || !strings.Contains(err.Error(), "already assigned") && !errors.Is(err, ErrGovernanceWriteGuardBusy) {
				t.Fatal(err)
			}
			return
		}
		if input.Interrupt {
			t.Fatal("missed publication boundary")
		}
		return
	}
	for _, interrupt := range []bool{false, true} {
		name := "race"
		if interrupt {
			name = "interrupt"
		}
		t.Run(name, func(t *testing.T) {
			body := strings.Replace(startSpecBody, "status: draft", "status: in-progress", 1) + "\n## 4. Tasks\n- [x] done\n"
			s, _ := startFixture(t, true, body)
			item, err := WorkFor(s).NextWork("review")
			if err != nil {
				t.Fatal(err)
			}
			claim, err := ClaimNextWork(s, item, "owner")
			if err != nil {
				t.Fatal(err)
			}
			plan := attemptLedgerPlan()
			plan.Brief.Scope = claim.Scope
			var attempts []DelegatedReviewAttempt
			for _, id := range []string{"rvb-0123456789abcdef", "rvb-fedcba9876543210"} {
				plan.Bundle.BundleID = id
				a, err := prepareDelegatedReviewAttempt(attemptLedgerFor(s).reviewAttemptAdmission, plan, time.Now())
				if err != nil {
					t.Fatal(err)
				}
				attempts = append(attempts, a)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			var children []*exec.Cmd
			var logs [2]bytes.Buffer
			for i, a := range attempts {
				raw, err := json.Marshal(queueProcessInput{s.Root, claim.ReviewClaim, a, interrupt && i == 0})
				if err != nil {
					t.Fatal(err)
				}
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestQueueDispatchProcess$")
				cmd.Env = append(os.Environ(), "POSE_TEST_QUEUE_PROCESS=1", "TMPDIR="+t.TempDir())
				cmd.Stdin = bytes.NewReader(raw)
				cmd.Stdout = &logs[i]
				cmd.Stderr = &logs[i]
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				if interrupt && i == 0 {
					var exit *exec.ExitError
					if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != 23 {
						t.Fatalf("interruption: %v %s", err, &logs[i])
					}
				} else {
					children = append(children, cmd)
				}
			}
			for _, cmd := range children {
				if err := cmd.Wait(); err != nil {
					t.Fatalf("child: %v %v", err, cmd.Stdout)
				}
			}
			ledger, _, err := readWorkLedger(s.Root, time.Now())
			bound := ledger.Members["work"].Attempt
			if err != nil || bound == "" || CheckReviewClaim(s.Root, claim.Scope, claim.ReviewClaim, time.Now()) == nil {
				t.Fatal(ledger, err)
			}
			if interrupt && bound != attempts[0].AttemptID {
				t.Fatal("interrupted attempt reassigned")
			}
			published := 0
			for _, a := range attempts {
				raw, err := os.ReadFile(reviewAttemptPath(s.Root, a))
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				var record DelegatedReviewAttempt
				if err != nil || json.Unmarshal(raw, &record) != nil || record.AttemptID != bound || a.AttemptID != bound {
					t.Fatal(a, err)
				}
				published++
			}
			if (interrupt && published != 0) || (!interrupt && published != 1) {
				t.Fatalf("published %d attempts", published)
			}
			expires, err := time.Parse(time.RFC3339Nano, claim.ExpiresAt)
			if err != nil {
				t.Fatal(err)
			}
			after, _, err := readWorkLedger(s.Root, expires)
			if err != nil || after.Members["work"].Attempt != "" {
				t.Fatal(after, err)
			}
		})
	}
}
