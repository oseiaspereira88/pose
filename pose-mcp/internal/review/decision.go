// Package review decides the next closeout action from selected facts.
package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Selection is the semantic input to Decide. A verdict does not certify
// freshness. The caller still audits the operation's read view before use.
type Selection struct {
	Ref, Kind, Slug, Roadmap                                  string
	Blocked, Required, Approved, LifecycleDone, CloseRequired bool
	HasChildren, ChildPending, FederatedBlocked               bool
	ChildScope, ChildAction                                   string
	RequestPending, StepPending                               bool
	Request, StepRequest                                      string
}

type Verdict struct {
	Terminal             bool
	Action, Code, Digest string
	Refs                 []string
}

func Decide(s Selection) Verdict {
	// Fixed fields only, no map or custom encoders. Bind the digest to this
	// decision schema independently of the external sealed bundle format.
	raw, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(append([]byte("closeout/1\x00"), raw...))
	v := Verdict{Terminal: !s.Blocked && (s.Approved || !s.Required) && s.LifecycleDone && !s.CloseRequired, Digest: "sha256:" + hex.EncodeToString(sum[:])}
	step := func(code, action string, refs ...string) { v.Code = code; v.Action = action; v.Refs = refs }
	switch {
	case v.Terminal:
		step("none", "none")
	case s.HasChildren:
		switch {
		case s.ChildPending:
			step("continue-child", "continue "+s.ChildScope+": "+s.ChildAction, s.ChildScope)
		case s.FederatedBlocked:
			roadmap := s.Slug
			if s.Kind == "milestone" {
				roadmap = s.Roadmap
			}
			step("resolve-federated-blockers", "resolve federated roadmap blockers for roadmap:"+roadmap, s.Ref)
		default:
			step("resolve-federated-blockers", "", s.Ref)
		}
		if !s.ChildPending && s.CloseRequired && !s.Blocked {
			v.Code = "close-scope"
		}
	case !s.Approved && s.Required:
		step("record-fresh-review", "record or remediate a fresh review for "+s.Ref, s.Ref)
	case !s.LifecycleDone:
		step("apply-lifecycle-transition", "apply the guarded lifecycle transition for "+s.Ref, s.Ref)
	case s.FederatedBlocked:
		step("resolve-federated-blockers", "", s.Ref)
	case s.CloseRequired && !s.Blocked:
		step("close-scope", "", s.Ref)
	default:
		step("resolve-closeout-blockers", "", s.Ref)
	}
	if v.Action == "" && s.Kind == "spec" && s.FederatedBlocked {
		v.Action = "resolve federated dependency blockers for " + s.Ref
	}
	if v.Action == "" && s.CloseRequired && !s.Blocked {
		v.Action = "close " + s.Ref + " with `pose close " + s.Ref + "`, which publishes its closeout receipt"
	}
	if v.Action == "" {
		v.Action = "resolve closeout blockers for " + s.Ref
	}
	if s.RequestPending {
		v.Action = "obtain a satisfying answer to action request " + s.Request + " (pose action show " + s.Request + ")"
	}
	if s.StepPending {
		v.Code = "answer-action-request"
		v.Refs = []string{s.StepRequest}
	}
	return v
}
