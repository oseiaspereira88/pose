package pose

import "testing"

// N94: a wait on a session the nudge did not engage is not resumable.
func TestAnExhaustedSessionIsNotResumable(t *testing.T) {
	run := ReviewRun{RunID: "rrn-1", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: ReviewInterruptionUnengaged, Resumable: true}}
	a := DelegationAttempt{AttemptID: "a", LatestRecord: &run}
	if got, _ := DelegationWaitOutcome(a); !got.Resumable {
		t.Fatal("a fresh unengaged session is not resumable")
	}
	a.Exhausted = true
	if got, _ := DelegationWaitOutcome(a); got.Resumable || got.Code != DelegationWaitInterrupted {
		t.Fatalf("N94: an exhausted session: %+v", got)
	}
}
