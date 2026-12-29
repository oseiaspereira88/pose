package specs

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

const StartSchemaVersion = 1

// StartPlan is the digest-bound preview of a start.
type StartPlan[W, D, B any] struct {
	SchemaVersion int    `json:"schema_version"`
	Spec          string `json:"spec"`
	SpecPath      string `json:"spec_path"`
	SpecDigest    string `json:"spec_digest"`
	Revision      string `json:"revision"`
	FromStatus    string `json:"from_status"`
	Ready         bool   `json:"ready"`
	WaitingOn     []W    `json:"waiting_on"`
	Reason        string `json:"reason,omitempty"`
	// PendingDependencies are in-progress spec dependencies a deferred-gates
	// start accepted; the dependent's closeout still needs them done (spec
	// pose-settings-and-deferred-gates-mode R6).
	PendingDependencies []string `json:"pending_dependencies,omitempty"`
	Obligations         []string `json:"obligations"`
	// ObligationItems types Obligations: each declared review criterion the
	// start leaves owed at closeout (spec pose-typed-producer-diagnostics).
	ObligationItems []D    `json:"obligation_items,omitempty"`
	Baseline        B      `json:"baseline"`
	Digest          string `json:"digest"`
	// Warnings report and do not refuse, so they stay outside the digest: closing
	// a predecessor between preview and apply does not change what was reviewed.
	Warnings []string `json:"warnings,omitempty"`
}

// StartRecord is the journal of one applied start.
type StartRecord[B any] struct {
	SchemaVersion    int    `json:"schema_version"`
	Spec             string `json:"spec"`
	PlanDigest       string `json:"plan_digest"`
	Revision         string `json:"revision"`
	SpecDigestBefore string `json:"spec_digest_before"`
	SpecDigestAfter  string `json:"spec_digest_after"`
	Baseline         B      `json:"baseline"`
	Phase            string `json:"phase"` // baseline-recorded | started
	RecordedAt       string `json:"recorded_at"`
}

// StartBaselineWriteError is a baseline that could not be published. The
// baseline is published whole or not at all, so nothing was recorded (spec
// pose-writer-coordination-and-atomic-publication R1/R6).
type StartBaselineWriteError struct{ Err error }

func (e *StartBaselineWriteError) Error() string { return e.Err.Error() }
func (e *StartBaselineWriteError) Unwrap() error { return e.Err }

// StartFailureHook is called after each phase apply reaches: tests return an
// error to interrupt it, and adapters observe which phases the call reached.
type StartFailureHook func(phase string) error

func startError(code string) error { return fmt.Errorf("start: %s", code) }

// CheckReadiness applies deferred gates first. Pending actions and the draft
// requirement still veto a start even when all dependencies can be deferred.
func (plan *StartPlan[W, D, B]) CheckReadiness(readErr error, deferWaiting func([]W) ([]string, bool), restrictions func() ([]W, error)) {
	if readErr != nil {
		plan.Ready = false
		plan.Reason = "readiness unavailable: " + readErr.Error()
	} else if !plan.Ready {
		if pending, ok := deferWaiting(plan.WaitingOn); ok {
			plan.Ready, plan.WaitingOn, plan.PendingDependencies = true, []W{}, pending
			plan.Reason = "ready under deferred gates; in-progress dependencies stay owed at closeout: " + strings.Join(pending, ", ")
		}
	}
	if actions, err := restrictions(); err != nil {
		plan.Ready = false
		plan.Reason = "governed effects could not be read: " + err.Error()
	} else if len(actions) > 0 {
		plan.WaitingOn = append(plan.WaitingOn, actions...)
		plan.Ready = false
		if plan.Reason == "" || plan.Reason == "ready" {
			plan.Reason = "an action request restricts start"
		}
	}
	if plan.FromStatus != "draft" {
		plan.Ready = false
		if plan.Reason == "" {
			plan.Reason = fmt.Sprintf("spec status is %q; start moves a draft", plan.FromStatus)
		}
	}
}

// The digest binds the entire preview except advisory warnings.
func (plan StartPlan[W, D, B]) PlanDigest() string {
	plan.Digest, plan.Warnings = "", nil
	raw, _ := json.Marshal(plan)
	return core.DigestHex(raw)
}

// StartJournal operates within the caller's governance write guard. The
// record, source and conditional writers must all use that same view.
type StartJournal[W, D, B any] struct {
	Adopted      func() (bool, error)
	Validate     func(string) error
	Lock         func(string, string) (func(), error)
	Preview      func(string) (StartPlan[W, D, B], error)
	ReadRecord   func(string) (StartRecord[B], bool, error)
	WriteRecord  func(string, StartRecord[B], bool) error
	RemoveRecord func(string) error
	ReadSource   func(string) ([]byte, error)
	ReadBySlug   func(string) ([]byte, error)
	Transition   func(string, []byte, string) error
	Clock        core.Clock
}

// Recovery states of a start that recorded its baseline and did not finish.
const (
	StartRecoveryStarted   = "started"              // nothing to recover
	StartRecoveryPublished = "transition-published" // the spec moved; the same digest finishes it
	StartRecoveryRetry     = "retry"                // nothing published and the plan is unchanged; the same digest applies it
	StartRecoveryStale     = "stale-baseline"       // nothing published, but the repository moved on: the digest can never apply
	StartRecoveryConflict  = "spec-conflict"        // the spec is in neither recorded state
	StartRecoveryNone      = ""                     // no record for this digest
)

func (j StartJournal[W, D, B]) Apply(plan StartPlan[W, D, B], expectedDigest string, failAfter StartFailureHook, exclusive bool) (StartRecord[B], error) {
	adopted, err := j.Adopted()
	if err != nil {
		return StartRecord[B]{}, err
	}
	if !adopted {
		return StartRecord[B]{}, startError("atomic-start-capability-not-adopted")
	}
	if expectedDigest == "" || plan.Digest != expectedDigest || plan.PlanDigest() != plan.Digest {
		return StartRecord[B]{}, startError("plan-digest-mismatch")
	}
	if j.Validate(plan.Spec) != nil {
		return StartRecord[B]{}, startError("invalid-spec")
	}
	unlock, err := j.Lock(plan.Spec, "start.apply")
	if err != nil {
		return StartRecord[B]{}, err
	}
	defer unlock()

	specPath := plan.SpecPath
	record, exists, err := j.ReadRecord(plan.Spec)
	if err != nil {
		return StartRecord[B]{}, err
	}
	if exists && exclusive {
		return StartRecord[B]{}, startError("already-claimed")
	}
	if exists && record.PlanDigest != plan.Digest {
		return record, startError("spec-already-started-with-another-plan")
	}
	if exists && record.Phase == "baseline-recorded" {
		currentSpec, readErr := j.ReadSource(specPath)
		if readErr != nil {
			return record, readErr
		}
		if core.DigestHex(currentSpec) == record.SpecDigestBefore {
			// A baseline record is not authority to perform a later transition.
			// Recompute readiness while both the root guard and lifecycle lock
			// are held; only a transition already published may be recovered
			// without evaluating today's restrictions again.
			current, planErr := j.Preview(plan.Spec)
			if planErr != nil {
				return record, planErr
			}
			if !current.Ready {
				return record, startError("spec-not-ready")
			}
			if current.Digest != record.PlanDigest || current.Digest != plan.Digest {
				return record, startError("stale-plan")
			}
		}
	}
	if !exists {
		current, err := j.Preview(plan.Spec)
		if err != nil {
			return StartRecord[B]{}, err
		}
		if current.Digest != plan.Digest {
			return StartRecord[B]{}, startError("stale-plan")
		}
		if !plan.Ready {
			return StartRecord[B]{}, startError("spec-not-ready")
		}
		raw, err := j.ReadSource(specPath)
		if err != nil {
			return StartRecord[B]{}, err
		}
		after := SetLifecycle(string(raw), plan.Spec, "in-progress")
		record = StartRecord[B]{SchemaVersion: StartSchemaVersion, Spec: plan.Spec, PlanDigest: plan.Digest, Revision: plan.Revision,
			SpecDigestBefore: plan.SpecDigest, SpecDigestAfter: core.DigestHex([]byte(after)), Baseline: plan.Baseline,
			Phase: "baseline-recorded", RecordedAt: j.Clock.Now().UTC().Format(time.RFC3339)}
		if err := j.WriteRecord(plan.Spec, record, true); err != nil {
			return StartRecord[B]{}, &StartBaselineWriteError{Err: err}
		}
	}
	return j.finish(specPath, plan.Spec, record, failAfter)
}

func (j StartJournal[W, D, B]) Resume(slug, digest string, failAfter StartFailureHook) (StartRecord[B], error) {
	adopted, err := j.Adopted()
	if err != nil {
		return StartRecord[B]{}, err
	}
	if !adopted {
		return StartRecord[B]{}, startError("atomic-start-capability-not-adopted")
	}
	if j.Validate(slug) != nil {
		return StartRecord[B]{}, startError("invalid-spec")
	}
	unlock, err := j.Lock(slug, "start.resume")
	if err != nil {
		return StartRecord[B]{}, err
	}
	defer unlock()
	current, err := j.Preview(slug)
	if err != nil {
		return StartRecord[B]{}, err
	}

	record, exists, err := j.ReadRecord(slug)
	if err != nil {
		return StartRecord[B]{}, err
	}
	if !exists || digest == "" || record.PlanDigest != digest {
		return record, startError("plan-digest-mismatch")
	}
	if record.Phase == "started" {
		return record, nil
	}
	// Only a transition that was already published is recovered here. A
	// spec still in its recorded "before" state has published nothing: its
	// start is judged again by the current plan, with today's readiness and
	// governed restrictions, never authorized by the persisted baseline.
	specPath := current.SpecPath
	raw, err := j.ReadSource(specPath)
	if err != nil {
		return record, err
	}
	switch core.DigestHex(raw) {
	case record.SpecDigestAfter:
		return j.finish(specPath, slug, record, failAfter)
	case record.SpecDigestBefore:
		return record, startError("transition-not-published")
	default:
		return record, startError("compare-and-swap-conflict")
	}
}

func (j StartJournal[W, D, B]) Recovery(slug, digest string) (string, error) {
	if j.Validate(slug) != nil {
		return StartRecoveryNone, startError("invalid-spec")
	}
	record, ok, err := j.ReadRecord(slug)
	if err != nil || !ok || record.PlanDigest != digest {
		return StartRecoveryNone, err
	}
	if record.Phase == "started" {
		return StartRecoveryStarted, nil
	}
	current, err := j.Preview(slug)
	if err != nil {
		return StartRecoveryNone, err
	}
	raw, err := j.ReadSource(current.SpecPath)
	if err != nil {
		return StartRecoveryNone, err
	}
	switch core.DigestHex(raw) {
	case record.SpecDigestAfter:
		return StartRecoveryPublished, nil
	case record.SpecDigestBefore:
		if current.Digest == digest {
			return StartRecoveryRetry, nil
		}
		return StartRecoveryStale, nil
	default:
		return StartRecoveryConflict, nil
	}
}

// finish moves the spec to in-progress, reconciling a transition an
// earlier run already wrote, and records the start as started.
func (j StartJournal[W, D, B]) finish(specPath, slug string, record StartRecord[B], failAfter StartFailureHook) (StartRecord[B], error) {
	if record.Phase == "started" {
		return record, nil
	}
	err := TransitionStart(slug, record.SpecDigestBefore, record.SpecDigestAfter,
		func() ([]byte, error) { return j.ReadSource(specPath) },
		func(after []byte) error { return j.Transition(specPath, after, record.SpecDigestBefore) }, failAfter)
	if err != nil {
		return record, err
	}
	record.Phase = "started"
	if err := j.WriteRecord(slug, record, false); err != nil {
		return record, err
	}
	return record, nil
}

func (j StartJournal[W, D, B]) Cancel(slug string) error {
	if j.Validate(slug) != nil {
		return startError("invalid-spec")
	}
	unlock, err := j.Lock(slug, "start.cancel")
	if err != nil {
		return err
	}
	defer unlock()

	record, exists, err := j.ReadRecord(slug)
	if err != nil {
		return err
	}
	if !exists {
		return startError("no-start-to-cancel")
	}
	raw, err := j.ReadBySlug(slug)
	if err != nil {
		return err
	}
	if record.Phase != "baseline-recorded" || core.DigestHex(raw) != record.SpecDigestBefore {
		return startError("start-already-transitioned")
	}
	return j.RemoveRecord(slug)
}
