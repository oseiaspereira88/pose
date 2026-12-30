package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

type TriageDecision struct {
	Version       int    `json:"version"`
	Subject       string `json:"subject"`
	Snapshot      string `json:"snapshot"`
	PreviewDigest string `json:"preview_digest"`
	Kind          string `json:"kind"`
	Owner         string `json:"owner"`
	Reason        string `json:"reason"`
	Condition     string `json:"condition"`
	Trigger       string `json:"trigger"`
	Until         string `json:"until,omitempty"`
	Previous      string `json:"previous,omitempty"`
}

type TriageReceipt struct {
	ID       string         `json:"request_id"`
	Digest   string         `json:"request_digest"`
	Revision int            `json:"revision"`
	Actor    string         `json:"actor"`
	Evidence ActionSubject  `json:"evidence"`
	Decision TriageDecision `json:"decision"`
	At       string         `json:"applied_at,omitempty"`
}

type TriageResult struct {
	Version    int             `json:"schema_version"`
	Proposed   TriageReceipt   `json:"proposal"`
	History    []TriageReceipt `json:"history"`
	Status     string          `json:"status"`
	Validity   string          `json:"validity"`
	Reconsider string          `json:"reconsider,omitempty"`
	Effects    string          `json:"effects"`
}

func (d TriageDecision) validity(now time.Time) string {
	if d.Kind == "revoke" {
		return "revoked"
	}
	end, err := time.Parse(time.RFC3339, d.Until)
	if err != nil {
		return "unknown"
	}
	if !now.Before(end) {
		return "expired"
	}
	return "current"
}

func triageReceipt(v ActionRequestView) (TriageReceipt, error) {
	r := v.Request
	var d TriageDecision
	raw := []byte(r.Context)
	origin, err := ParseArtifactRef(r.Origin)
	if err != nil || origin.Kind != "spec" || rejectDuplicateJSONKeys(raw, false, true) != nil || DecodeStrictJSON(raw, &d) != nil || d.Version != 1 || !triageKey.MatchString(d.Subject) || !strings.HasPrefix(d.Subject, "spec:"+origin.Slug+"#") ||
		r.Kind != ActionAcceptance || r.Subject == nil || r.Subject.Path == "" || r.Recipient.Role != "maintainer" || len(r.Targets) != 1 || r.Targets[0] != (NodeRef{Artifact: r.Origin}) || len(r.Effects) != 1 || r.Effects[0].Mode != EffectAdvisory || r.Effects[0].Phase != PhaseExecution || len(r.Effects[0].Scope) != 0 || len(v.Events) < 2 {
		return TriageReceipt{}, fmt.Errorf("expected a scoped advisory triage acceptance with path evidence")
	}
	if len(r.Options) != 2 || r.Recipient.Principal != "" {
		return TriageReceipt{}, fmt.Errorf("triage requires both accept and reject for the maintainer role")
	}
	for _, o := range r.Options {
		if strings.TrimSpace(o.Consequence) == o.ID {
			return TriageReceipt{}, fmt.Errorf("explicit consequences required")
		}
	}
	for _, x := range []string{d.Reason, d.Owner, d.Trigger, d.Condition, d.PreviewDigest} {
		if strings.TrimSpace(x) == "" {
			return TriageReceipt{}, fmt.Errorf("incomplete decision context")
		}
	}
	e := v.Events[len(v.Events)-1]
	if e.Type != ActionEventAnswered || e.Answer != "accept" || e.Assurance != ReviewIdentityAssuranceVerified {
		return TriageReceipt{}, ErrActionNotAuthorized
	}
	return TriageReceipt{ID: r.ID, Digest: r.RequestDigest, Revision: v.Revision, Actor: e.Actor, Decision: d, Evidence: *r.Subject}, nil
}

// Re-evaluate the recorded answer against current material and policy.
// The identifiers supplied by the caller are not proof.
func (s actionResolutionPolicy) currentTriageAuthority(v ActionRequestView, now time.Time) error {
	event := v.Events[len(v.Events)-1]
	if v.State != ActionStateAnswered || v.SubjectUnknown || v.Satisfaction != SatisfactionSatisfied {
		return ErrActionNotOpen
	}
	res := resolutionFromEvent(event, event.Seq-1)
	res.RequestID = v.Request.ID
	_, verified, pending, err := s.prepareActionResolutionAgainst(v, res, now, false)
	if err != nil {
		return err
	}
	if pending || verified.Assurance != ReviewIdentityAssuranceVerified {
		return ErrActionNotAuthorized
	}
	return nil
}

func (s ResidualTriage) TriageAction(id, actor, key string, apply bool, now time.Time) (result TriageResult, err error) {
	if !apply {
		return s.triageAction(id, actor, key, false, now)
	}
	err = s.guard("action.triage", func(g ResidualTriage) error {
		var e error
		result, e = g.triageAction(id, actor, key, true, now)
		return e
	})
	return
}

func (s ResidualTriage) triageAction(id, actor, key string, apply bool, now time.Time) (TriageResult, error) {
	out := TriageResult{Version: 1, Effects: "Intent decision only. Delivery obligations, evidence, policy and source disposition remain unchanged."}
	v, err := s.load(id)
	if err != nil {
		return out, err
	}
	project, err := s.policy.actionResolutionProjectID()
	if err != nil {
		return out, err
	}
	if v.Request.Project != project {
		return out, ErrActionForeignProject
	}
	rec, err := triageReceipt(v)
	if err != nil {
		return out, err
	}
	event := v.Events[len(v.Events)-1]
	if actor != rec.Actor || key == "" || key != event.IdempotencyKey {
		return out, ErrActionNotAuthorized
	}
	d := rec.Decision
	out.Proposed = rec
	name := "triage-" + digestHex([]byte(d.Subject)) + ".json"
	path := filepath.Join(InstancePath(s.root, actionDir), name)
	err = validateProjectPathIn(s.files, s.root, filepath.Join(actionDir, name))
	if err != nil {
		return out, err
	}
	const limit = 4 << 20
	old, err := readBoundedRegularIn(s.files, path, limit)
	exists := err == nil
	if !exists && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	if exists && (json.Unmarshal(old, &out.History) != nil || len(out.History) == 0) {
		return out, fmt.Errorf("invalid triage history")
	}
	var last TriageReceipt
	var latest ActionRequestView
	replay := false
	for _, h := range out.History {
		prior, e := s.load(h.ID)
		expected, proofErr := triageReceipt(prior)
		_, dateErr := time.Parse(time.RFC3339, h.At)
		expected.At = h.At
		if e != nil || prior.Request.Project != project || proofErr != nil || dateErr != nil || expected != h || h.Decision.Subject != d.Subject || h.Decision.Previous != last.ID {
			return out, fmt.Errorf("unverifiable triage history")
		}
		latest = prior
		last = h
		replay = replay || h.ID == id
	}
	if replay {
		out.Status = "recorded"
		out.Validity = last.Decision.validity(now)
		if out.Validity == "current" && s.policy.currentTriageAuthority(latest, now) != nil {
			out.Validity = "unknown"
			out.Reconsider = "authority or evidence no longer confirmed: " + last.Decision.Trigger
		} else if out.Validity == "expired" || out.Validity == "unknown" {
			out.Reconsider = out.Validity + ": " + last.Decision.Trigger
		}
		return out, nil
	}
	if d.Previous != last.ID {
		return out, fmt.Errorf("stale predecessor")
	}
	risk := last.Decision.Kind == "accept-risk" || last.Decision.Kind == "renew"
	switch d.Kind {
	case "renew", "revoke":
		if !risk {
			return out, fmt.Errorf("missing prior risk")
		}
	case "accept-risk", "defer", "wont-do":
		if risk {
			return out, fmt.Errorf("renew or revoke the existing risk first")
		}
	default:
		return out, fmt.Errorf("unknown decision")
	}
	out.Validity = d.validity(now)
	if d.Until != "" && out.Validity != "current" {
		return out, fmt.Errorf("expired or invalid validity")
	}
	if err := s.policy.currentTriageAuthority(v, now); err != nil {
		return out, err
	}
	preview, err := s.PreviewResidualTriage(d.Snapshot)
	if err != nil {
		return out, err
	}
	found := false
	for _, item := range preview.Current {
		if item.TrackedID == d.Subject && item.Open {
			found = true
		}
	}
	if !found || !preview.Complete || preview.PolicyDigest == "" || d.PreviewDigest != preview.Digest {
		return out, fmt.Errorf("stale or incomplete triage preview, identity or policy")
	}
	out.Status = "preview"
	if !apply {
		return out, nil
	}
	rec.At = now.UTC().Format(time.RFC3339Nano)
	history := append(out.History, rec)
	data, err := json.Marshal(history)
	if err != nil || len(data) > limit {
		return out, fmt.Errorf("triage history exceeds publication limit")
	}
	if err = s.files.Publish(path, data, 0644, PublishAuthoritative, ExpectBytes(old, exists)); err != nil {
		out.Status = "check-history"
		return out, fmt.Errorf("retry by request ID to reconcile publication: %w", err)
	}
	out.History = history
	out.Status = "applied"
	return out, nil
}

// ResidualTriage reopens the decision inputs under the write guard on apply.
type ResidualTriage struct {
	root   string
	files  Files
	load   func(string) (ActionRequestView, error)
	policy actionResolutionPolicy
	guard  func(string, func(ResidualTriage) error) error
}

func TriageFor(s Store) ResidualTriage {
	return ResidualTriage{root: s.Root, files: FilesOrNative(s.FS), load: ActionHistoryFor(s).LoadActionRequest, policy: actionResolutionPolicyFor(s.Root, s.FS, s.Federation),
		guard: func(op string, run func(ResidualTriage) error) error {
			return withGovernanceWriteGuard(s, op, func(g Store) error { return run(TriageFor(g)) })
		}}
}
