package delegation

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// DelegationActiveRun is the marker of a run in progress.
type DelegationActiveRun struct {
	SchemaVersion int    `json:"schema_version"`
	AttemptID     string `json:"attempt_id"`
	// RunToken names this run of the attempt: a cancellation request carries
	// it, so a request meant for one run never stops another.
	RunToken  string              `json:"run_token"`
	Resumes   string              `json:"resumes,omitempty"`
	Label     string              `json:"label,omitempty"`
	Purpose   string              `json:"purpose"`
	Agent     string              `json:"agent"`
	Scope     string              `json:"scope"`
	BundleID  string              `json:"bundle_id"`
	StartedAt string              `json:"started_at"`
	Owner     core.StartLockOwner `json:"owner"`
	// HeartbeatAt is rewritten every HeartbeatEvery seconds by the process
	// that runs the attempt (spec pose-delegated-review-completion-signal R4,
	// D2).
	HeartbeatAt    string `json:"heartbeat_at,omitempty"`
	HeartbeatEvery int    `json:"heartbeat_every,omitempty"`
	// StalledAt is computed by the reader from the stall claim the first
	// reader that found the run stalled published.
	StalledAt string `json:"stalled_at,omitempty"`
	// Liveness is computed by the reader: owner-active, owner-dead or owner-unknown.
	Liveness string `json:"liveness,omitempty"`
	Detail   string `json:"detail,omitempty"`
	// CancelRequested is computed by the reader.
	CancelRequested bool `json:"cancel_requested,omitempty"`
	// Round is the review round the run reviews (spec
	// pose-delegated-review-round-protocol R1).
	Round int `json:"round,omitempty"`
	// ContinuesFrom and Group keep, for a release of a stalled run, the run
	// whose session it continued and its review group: a release records them,
	// so a later round does not resume a session this run already used (spec
	// pose-review-groups-share-a-session, review round 17).
	ContinuesFrom string `json:"continues_from,omitempty"`
	Group         string `json:"group,omitempty"`
}

// DelegationAttempt is one attempt and its continuations.
type DelegationAttempt struct {
	AttemptID    string              `json:"attempt_id"`
	Runs         []string            `json:"runs"`
	LatestRun    string              `json:"latest_run,omitempty"`
	State        string              `json:"state"`
	Purpose      string              `json:"purpose"`
	Agent        string              `json:"agent"`
	Vendor       string              `json:"vendor,omitempty"`
	Model        string              `json:"model,omitempty"`
	Label        string              `json:"label,omitempty"`
	Lead         string              `json:"lead,omitempty"`
	Access       string              `json:"access"`
	Scope        string              `json:"scope"`
	BundleID     string              `json:"bundle_id"`
	StartedAt    string              `json:"started_at"`
	EndedAt      string              `json:"ended_at,omitempty"`
	Turns        int                 `json:"turns"`
	LastStep     string              `json:"last_step,omitempty"`
	Failure      string              `json:"failure,omitempty"`
	Interruption *ReviewInterruption `json:"interruption,omitempty"`
	// Partial says an interrupted run kept a partial draft; TimeLeft is the
	// wait until its recorded reset, when there is one.
	Partial         bool   `json:"partial,omitempty"`
	TimeLeft        string `json:"time_left,omitempty"`
	Active          bool   `json:"active"`
	Liveness        string `json:"liveness,omitempty"`
	CancelRequested bool   `json:"cancel_requested,omitempty"`
	// HeartbeatAge is how long ago the running process last beat; a stalled
	// run is not active (spec pose-delegated-review-completion-signal R4, R6).
	HeartbeatAge string `json:"heartbeat_age,omitempty"`
	StalledAt    string `json:"stalled_at,omitempty"`
	// HookFailure is why the latest run's on_terminal hook failed (R7).
	HookFailure string `json:"hook_failure,omitempty"`
	// Round is the review round of the scope the latest run reviewed (spec
	// pose-delegated-review-round-protocol R1).
	Round int `json:"round,omitempty"`
	// Sessions are the private sessions a reference may name by prefix.
	Sessions     []string   `json:"-"`
	LatestRecord *ReviewRun `json:"-"`
	// Exhausted marks a latest run whose session was nudged and still did
	// not engage: no resume takes it (batch round 32, N94).
	Exhausted bool `json:"-"`
}

// Latest is the latest recorded run of the attempt, if any.
func (a DelegationAttempt) Latest() *ReviewRun { return a.LatestRecord }

// DelegationRunning is the state of an attempt whose process is still there;
// DelegationStalled, of one whose process is gone without a record.
const (
	DelegationRunning = "running"
	DelegationStalled = "stalled"
	// DelegationAbandonedCause is the failure of a stalled attempt whose
	// dispatch ended before recording its run.
	DelegationAbandonedCause = "abandoned: the dispatching process ended before the run was recorded"
)

// Orphan is a reservation left without a marker or a run.
type Orphan struct{ AttemptID, ReservedAt, Adapter, Scope, BundleID string }

// AttemptSources is what a listing reads, in the order it reads it: the
// markers first, then the runs, then each run's private files.
type AttemptSources struct {
	Runs       []ReviewRun
	Lost       []string
	Active     []DelegationActiveRun
	ActiveLost []string
	ActiveErr  error
	// Session returns the private session a digest names; an unreadable one is
	// left out of the references an attempt answers to.
	Session     func(digest string) (string, error)
	Events      func(ReviewRun) ([]DelegationEvent, error)
	HookFailure func(runID string) string
	Live        func(attempt string) ([]DelegationEvent, error)
	// Orphans lists the reservations that have neither a marker nor a run.
	Orphans func() ([]Orphan, []string, error)
}

// GroupAttempts joins recorded runs, runs in progress and orphan reservations
// into one row per attempt, oldest first, and returns what could not be read.
func GroupAttempts(s AttemptSources) ([]DelegationAttempt, []string) {
	runs, lost := s.Runs, s.Lost
	byAttempt := map[string]*DelegationAttempt{}
	order := []string{}
	for i := range runs {
		run := runs[i]
		key := run.AttemptID
		if key == "" {
			key = run.RunID // a run recorded before attempts existed is its own attempt
		}
		row, ok := byAttempt[key]
		if !ok {
			row = &DelegationAttempt{AttemptID: key, StartedAt: run.StartedAt}
			byAttempt[key] = row
			order = append(order, key)
		}
		row.Runs = append(row.Runs, run.RunID)
		row.LatestRecord = &runs[i]
		if run.SessionDigest != "" {
			if value, err := s.Session(run.SessionDigest); err == nil {
				row.Sessions = append(row.Sessions, value)
			}
		}
		events, err := s.Events(run)
		if err != nil {
			// A turn count read from nothing would report a whole history.
			lost = append(lost, "the events of run "+run.RunID+" could not be read: "+err.Error())
		} else {
			for _, e := range events {
				if e.Kind == DelegationEventTurn {
					row.Turns++
				}
			}
			if len(events) > 0 {
				row.LastStep = delegationStepText(events[len(events)-1])
			}
		}
	}
	for _, key := range order {
		row := byAttempt[key]
		latest := row.LatestRecord
		row.LatestRun, row.State, row.Agent, row.Vendor, row.Model = latest.RunID, latest.Status, latest.Adapter, latest.Vendor, latest.Model
		row.Label, row.Scope, row.BundleID, row.EndedAt, row.Failure, row.Interruption = latest.Label, latest.Scope, latest.BundleID, latest.EndedAt, latest.Failure, latest.Interruption
		row.Purpose, row.Lead, row.Access = latest.Purpose, latest.Lead, DelegationAccessRead
		if latest.Access != "" {
			row.Access = latest.Access
		}
		row.Round = latest.Round
		row.HookFailure = s.HookFailure(latest.RunID)
		if row.Purpose == "" {
			row.Purpose = DelegationPurposeForKind(latest.Kind)
		}
		if latest.Status == ReviewRunInterrupted {
			if i := latest.Interruption; i != nil && (i.Cause == ReviewInterruptionUnengaged || i.Cause == ReviewInterruptionNoFinal) && ReviewSessionNudged(runs, *latest) {
				row.Exhausted = true
			}
			row.Partial = strings.TrimSpace(latest.Output) != ""
			if latest.Interruption != nil && latest.Interruption.ResetAt != "" {
				if at, err := time.Parse(time.RFC3339Nano, latest.Interruption.ResetAt); err == nil {
					left := time.Until(at)
					if left < 0 {
						left = 0
					}
					row.TimeLeft = left.Round(time.Second).String()
				}
			}
		}
	}
	if s.ActiveErr != nil {
		lost = append(lost, "active runs could not be read: "+s.ActiveErr.Error())
	}
	lost = append(lost, s.ActiveLost...)
	for _, marker := range s.Active {
		row, ok := byAttempt[marker.AttemptID]
		if !ok {
			row = &DelegationAttempt{AttemptID: marker.AttemptID, Runs: []string{}, StartedAt: marker.StartedAt, Purpose: marker.Purpose, Access: DelegationAccessRead, Agent: marker.Agent, Label: marker.Label, Scope: marker.Scope, BundleID: marker.BundleID}
			byAttempt[marker.AttemptID] = row
			order = append(order, marker.AttemptID)
		}
		row.State, row.Active, row.Liveness, row.CancelRequested = DelegationRunning, true, marker.Liveness, marker.CancelRequested
		if marker.Round > 0 {
			row.Round = marker.Round
		}
		row.EndedAt, row.Failure, row.Interruption, row.Partial, row.TimeLeft = "", "", nil, false, ""
		if beat, err := time.Parse(time.RFC3339Nano, marker.HeartbeatAt); err == nil {
			row.HeartbeatAge = time.Since(beat).Round(time.Second).String()
		}
		if marker.StalledAt != "" {
			row.State, row.Active, row.StalledAt = DelegationStalled, false, marker.StalledAt
			if row.LatestRun == "" {
				// The dispatch ended before recording its run: the cause and
				// the release are said, not left to inspection (review round
				// 1, N2).
				row.Failure = DelegationAbandonedCause + "; release it with `pose delegate cancel " + marker.AttemptID + "`"
			}
		}
		// A running run's progress comes from its live events (R12).
		if live, err := s.Live(marker.AttemptID); err == nil && len(live) > 0 {
			for _, e := range live {
				if e.Kind == DelegationEventTurn {
					row.Turns++
				}
			}
			row.LastStep = delegationStepText(live[len(live)-1])
		}
	}
	// A reservation an earlier engine left without a marker or a run is
	// listed too, so it can be named and released (review round 2, N1).
	if orphans, orphanLost, err := s.Orphans(); err != nil {
		lost = append(lost, "abandoned reservations could not be read: "+err.Error())
	} else {
		lost = append(lost, orphanLost...)
		for _, a := range orphans {
			if _, ok := byAttempt[a.AttemptID]; ok {
				continue
			}
			byAttempt[a.AttemptID] = &DelegationAttempt{AttemptID: a.AttemptID, Runs: []string{}, StartedAt: a.ReservedAt, Purpose: DelegationPurposeReview, Access: DelegationAccessRead, Agent: a.Adapter, Scope: a.Scope, BundleID: a.BundleID,
				State: DelegationStalled, StalledAt: a.ReservedAt, Failure: "no owner record: an earlier engine reserved it without a marker, so nothing proves its dispatch ended; if none is running, release it with `pose delegate cancel " + a.AttemptID + " --confirm-abandoned`"}
			order = append(order, a.AttemptID)
		}
	}
	out := make([]DelegationAttempt, 0, len(order))
	for _, key := range order {
		out = append(out, *byAttempt[key])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt < out[j].StartedAt })
	return out, lost
}

func delegationStepText(e DelegationEvent) string {
	text := strings.Join(strings.Fields(e.Text), " ")
	if len(text) > 80 {
		cut := 77
		for cut > 0 && !Utf8RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + "..."
	}
	switch e.Kind {
	case DelegationEventToolCall:
		return "▶ " + text
	case DelegationEventToolOutput:
		if e.ExitCode != nil && *e.ExitCode != 0 {
			return fmt.Sprintf("✗ exit %d", *e.ExitCode)
		}
		return "✓ exit 0"
	case DelegationEventTurn:
		return "turn"
	}
	if text == "" {
		return e.Kind
	}
	return e.Kind + ": " + text
}

// ErrDelegationRefAmbiguous carries the candidates of an ambiguous reference.
// Neither reference error carries the reference: it may be a session, which
// no output names.
type ErrDelegationRefAmbiguous struct {
	Candidates []string
}

func (e *ErrDelegationRefAmbiguous) Error() string {
	return "pose: the reference names more than one delegated run: " + strings.Join(e.Candidates, ", ")
}

// ErrDelegationRefUnknown means no attempt matches.
type ErrDelegationRefUnknown struct{}

func (e *ErrDelegationRefUnknown) Error() string {
	return "pose: no delegated run matches the reference (a run id, an attempt id, a label or a session prefix of six characters or more)"
}

// ResolveDelegationRef finds the one attempt ref names (R11).
func ResolveDelegationRef(attempts []DelegationAttempt, ref string) (DelegationAttempt, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return DelegationAttempt{}, &ErrDelegationRefUnknown{}
	}
	// An identifier is exact and wins over a label or a session prefix.
	for _, a := range attempts {
		if a.AttemptID == ref || slices.Contains(a.Runs, ref) {
			return a, nil
		}
	}
	var matched []DelegationAttempt
	for _, a := range attempts {
		hit := a.Label == ref
		if !hit && len(ref) >= 6 {
			for _, session := range a.Sessions {
				if strings.HasPrefix(session, ref) {
					hit = true
				}
			}
		}
		if hit {
			matched = append(matched, a)
		}
	}
	switch len(matched) {
	case 0:
		return DelegationAttempt{}, &ErrDelegationRefUnknown{}
	case 1:
		return matched[0], nil
	}
	candidates := make([]string, 0, len(matched))
	for _, a := range matched {
		name := a.AttemptID
		if a.Label != "" {
			name += " (" + a.Label + ", " + a.State + ")"
		}
		candidates = append(candidates, name)
	}
	return DelegationAttempt{}, &ErrDelegationRefAmbiguous{Candidates: candidates}
}

// WaitInput projects a listed attempt to what a wait decides on. decide reads
// the decision a completed review's answer carries.
func WaitInput(a DelegationAttempt, decide func(output string) string) Attempt {
	in := Attempt{AttemptID: a.AttemptID, LatestRun: a.LatestRun, State: a.State, Active: a.Active, Exhausted: a.Exhausted}
	if r := a.Latest(); r != nil && !a.Active && a.State != DelegationStalled {
		in.Last = &Run{Status: r.Status, Purpose: r.Purpose, ExitCode: r.ExitCode, InvalidDraft: len(r.DraftProblems) > 0}
		if r.Status == ReviewRunCompleted && r.Purpose != DelegationPurposeTask {
			in.Last.Decision = decide(r.Output)
		}
		if i := r.Interruption; i != nil {
			in.Last.Interruption = &Interruption{Resumable: i.Resumable, ResetAt: i.ResetAt}
		}
	}
	return in
}
