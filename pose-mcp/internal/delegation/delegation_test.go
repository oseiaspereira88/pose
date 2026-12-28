package delegation

import (
	"bytes"
	"reflect"
	"testing"
	"time"
)

func TestDelegationBoundaries(t *testing.T) {
	seconds := 300
	r := Request{TimeoutSeconds: &seconds, Agent: "--apply", Apply: true}
	if r.ValidateValues("pose_delegate_start") == nil {
		t.Fatal("accepted option")
	}
	wait, bound, err := r.Bounds("pose_delegate_wait")
	if err != nil || wait != 300*time.Second || bound != 330*time.Second {
		t.Fatal(wait, bound, err)
	}
	seconds++
	if _, _, err := r.Bounds("pose_delegate_wait"); err == nil {
		t.Fatal("unbounded wait")
	}
	kept, removed := WithoutParentSession([]string{"X=keep", "CODEX_SESSION_ID=drop", "EXTRA=drop"}, []string{"EXTRA"}, []string{"EXTRA=private", "CODEX_SESSION_ID=private"})
	if !reflect.DeepEqual(kept, []string{"X=keep"}) || !reflect.DeepEqual(removed, []string{"CODEX_SESSION_ID", "EXTRA"}) {
		t.Fatal(kept, removed)
	}
}
func TestDelegationProofProjection(t *testing.T) {
	proof := ReviewRunProof{Issuer: "fixture", Claim: ReviewRunProofClaim{RunID: "one"}}
	next := proof
	next.Signature = "fixture"
	next.ProofID = "ignored"
	if !bytes.Equal(SigningBytes(proof), SigningBytes(next)) || ProofIdentity(proof) == ProofIdentity(next) {
		t.Fatal("wrong field boundary")
	}
	next.Claim.RunID = "two"
	if bytes.Equal(SigningBytes(proof), SigningBytes(next)) {
		t.Fatal("lost run binding")
	}
}
func TestDelegationInterruptedContinuity(t *testing.T) {
	a := Attempt{Exhausted: true, Last: &Run{Status: "interrupted", Interruption: &Interruption{Resumable: true, ResetAt: "later"}}}
	if got, terminal := DelegationWaitOutcome(a); !terminal || got.Resumable || got.Code != 30 || got.ResetAt != "later" {
		t.Fatal(got, terminal)
	}
}

func TestDelegationContinuitySelection(t *testing.T) {
	f := Selection{Agent: "auto", Lead: "vendor/model"}
	if f.Mismatch(Selection{Lead: "vendor"}) != "" || f.Mismatch(Selection{Lead: "other"}) != "--lead vendor/model" {
		t.Fatal("lead")
	}
	f.Agent = "one"
	f.Access = "read"
	if f.Mismatch(Selection{}) != "--agent one" {
		t.Fatal("precedence")
	}
	for _, tc := range []struct {
		ref  string
		last *Continuation
		want string
	}{
		{"a", nil, "a"}, {"label", nil, ""}, {"label", &Continuation{"b", "interrupted", "a"}, "b"}, {"label", &Continuation{"b", "completed", "a"}, "a"}, {"label", &Continuation{"b", "completed", ""}, ""},
	} {
		if got, ok := ResumeTarget([]string{"a", "b"}, tc.ref, tc.last); got != tc.want || ok != (tc.want != "") {
			t.Fatal(tc, got, ok)
		}
	}
}
