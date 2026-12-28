package review

import (
	"reflect"
	"testing"
)

func TestDecisionBindsEverySelectedField(t *testing.T) {
	var s Selection
	original := Decide(s)
	if !reflect.DeepEqual(original, Decide(s)) {
		t.Fatal("unstable verdict")
	}
	for i := 0; i < reflect.TypeOf(s).NumField(); i++ {
		next := s
		f := reflect.ValueOf(&next).Elem().Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString("changed")
		case reflect.Bool:
			f.SetBool(true)
		default:
			t.Fatal(f.Kind())
		}
		if Decide(next).Digest == original.Digest {
			t.Fatal(reflect.TypeOf(s).Field(i).Name)
		}
	}
}

func TestDecisionPrecedence(t *testing.T) {
	for mask := 0; mask < 32; mask++ {
		input := Selection{Blocked: mask&1 != 0, Required: mask&2 != 0, Approved: mask&4 != 0, LifecycleDone: mask&8 != 0, CloseRequired: mask&16 != 0}
		want := mask == 8 || mask == 12 || mask == 14
		v := Decide(input)
		if v.Terminal != want || (v.Code == "none") != want || v.Action == "" {
			t.Fatal(mask, v)
		}
	}
	s := Selection{Ref: "milestone:a/b", Kind: "milestone", Roadmap: "a", HasChildren: true, ChildPending: true, ChildScope: "spec:s", ChildAction: "wait", Blocked: true, FederatedBlocked: true}
	if v := Decide(s); v.Action != "continue spec:s: wait" || v.Code != "continue-child" {
		t.Fatal(v)
	}
	s.ChildPending = false
	if v := Decide(s); v.Action != "resolve federated roadmap blockers for roadmap:a" || v.Code != "resolve-federated-blockers" {
		t.Fatal(v)
	}
	s.RequestPending = true
	s.Request = "z"
	s.StepPending = true
	s.StepRequest = "a"
	if v := Decide(s); v.Code != "answer-action-request" || v.Refs[0] != "a" || v.Action != "obtain a satisfying answer to action request z (pose action show z)" {
		t.Fatal(v)
	}
}
