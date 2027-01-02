package delegation

import "strings"

// Continues names the run r continues, by a resume or a handoff.
func (r ReviewRun) Continues() string {
	if r.Resumes != "" {
		return r.Resumes
	}
	return r.HandsOffFrom
}

// ReviewBatchCommit is one commit between the subject head and the batch head
// that other specs claim (a commit this scope shares with another is kept).
type ReviewBatchCommit struct {
	Commit  string   `json:"commit"`
	Specs   []string `json:"specs,omitempty"`
	Subject string   `json:"subject"`
}

// ReviewRun is one recorded dispatch.
type ReviewRun struct {
	Safety              *ReviewExecutionSafety `json:"safety,omitempty"`
	Provenance          *ReviewRunProvenance   `json:"provenance,omitempty"`
	SessionForRedaction string                 `json:"-"`
	EventsBytes         []byte                 `json:"-"`
	// AnswerSource is where the dispatch took the run's output from (file,
	// stream-final, transcript-tail, none), whether or not provenance
	// records it: the classifiers read the selected answer from it (batch
	// round 31, N81).
	AnswerSource string `json:"-"`
	Resumes      string `json:"resumes,omitempty"`
	// Nudged says this continuation's brief opened with the nudge an
	// unengaged or no-final session receives; a session is nudged once,
	// whatever resumed it before (batch round 24 of
	// pose-review-resumes-an-unengaged-session, Nudge-R2-History).
	Nudged bool `json:"nudged,omitempty"`
	// ResumesSession marks a task that continued a session POSE never
	// recorded, named by its caller (spec pose-delegation-parity-gate SA-07).
	ResumesSession bool `json:"resumes_session,omitempty"`
	// HandsOffFrom names the run this one continues with another agent, and
	// HandoffDigest the section its brief added (spec
	// pose-delegation-handoff R4, R5).
	HandsOffFrom  string `json:"hands_off_from,omitempty"`
	HandoffDigest string `json:"handoff_digest,omitempty"`
	// HandoffRenderer is the version of the renderer that listed the
	// predecessor's commands in the section; absent on runs recorded before it.
	HandoffRenderer int                 `json:"handoff_renderer,omitempty"`
	Interruption    *ReviewInterruption `json:"interruption,omitempty"`
	SessionDigest   string              `json:"session_digest,omitempty"`
	TreeDigest      string              `json:"tree_digest,omitempty"`
	BriefNotes      string              `json:"brief_notes,omitempty"`
	PartialDigest   string              `json:"partial_digest,omitempty"`
	LimitOf         string              `json:"limit_of,omitempty"`
	LedgerVersion   int                 `json:"ledger_version,omitempty"`
	AttemptID       string              `json:"attempt_id,omitempty"`
	Reason          string              `json:"reason,omitempty"`
	SchemaVersion   int                 `json:"schema_version"`
	RunID           string              `json:"run_id"`
	Scope           string              `json:"scope"`
	BundleID        string              `json:"bundle_id"`
	BundleDigest    string              `json:"bundle_digest"`
	SealedCommit    string              `json:"sealed_commit"`
	// CheckoutBasis is "batch-head" for a run checked out at the batch head,
	// past the bundle's checkout commit; BatchCommits are the other specs'
	// commits in between and BatchTouched the subject entries they changed
	// (spec pose-batch-review-checks-out-the-batch-head).
	CheckoutBasis string              `json:"checkout_basis,omitempty"`
	BatchCommits  []ReviewBatchCommit `json:"batch_commits,omitempty"`
	BatchTouched  []string            `json:"batch_touched,omitempty"`
	// BatchCommitsRange is the size of a range past the bound, when
	// BatchCommits holds only the commits that changed the subject entries.
	BatchCommitsRange int    `json:"batch_commits_range,omitempty"`
	Kind              string `json:"kind"`
	BriefDigest       string `json:"brief_digest"`
	Adapter           string `json:"adapter"`
	Vendor            string `json:"vendor"`
	Model             string `json:"model"`
	StartedAt         string `json:"started_at"`
	EndedAt           string `json:"ended_at"`
	ExitCode          int    `json:"exit_code"`
	Status            string `json:"status"`
	Failure           string `json:"failure,omitempty"`
	TranscriptDigest  string `json:"transcript_digest"`
	TranscriptPath    string `json:"transcript_path"`
	Output            string `json:"output"`
	PolicyDigest      string `json:"policy_digest,omitempty"`
	Supersedes        string `json:"supersedes,omitempty"`
	// Label, Purpose and Lead are given by pose delegate; EnvRemoved names the
	// parent session variables the child did not receive (never their values);
	// Events and EventsDigest bind the normalized event stream kept beside
	// the transcript (spec pose-delegation-surface R8, R9, R11).
	Label   string `json:"label,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	Lead    string `json:"lead,omitempty"`
	// Independence is the --independence opt-in of the dispatch; a
	// continuation or handoff routes under it, never under a weaker level
	// (batch round 24 of pose-reviewer-independence-levels, F10).
	Independence string   `json:"independence,omitempty"`
	EnvRemoved   []string `json:"env_removed,omitempty"`
	Events       string   `json:"events,omitempty"`
	EventsDigest string   `json:"events_digest,omitempty"`
	SupersededBy string   `json:"superseded_by,omitempty"`
	// Routing is how the run's agent was chosen and IndependenceAchieved what
	// it achieved against the implementation (spec pose-delegation-routing R8).
	Routing              *DelegationRoutingRecord `json:"routing,omitempty"`
	IndependenceAchieved string                   `json:"independence_achieved,omitempty"`
	// A task run (spec pose-delegation-task) records the access it ran with,
	// its directory and flags, the argv it ran, and the digests of the prompt
	// and the error stream kept beside its record; Recorded is --record.
	Access       string   `json:"access,omitempty"`
	Dir          string   `json:"dir,omitempty"`
	AddDirs      []string `json:"add_dirs,omitempty"`
	NoNetwork    bool     `json:"no_network,omitempty"`
	Recorded     bool     `json:"recorded,omitempty"`
	Argv         []string `json:"argv,omitempty"`
	PromptDigest string   `json:"prompt_digest,omitempty"`
	Effort       string   `json:"effort,omitempty"`
	StderrDigest string   `json:"stderr_digest,omitempty"`
	// Round is the round of the scope the run reviewed, DraftProblems what
	// keeps its draft from counting for that round, and Thread how its session
	// relates to the previous round's (spec
	// pose-delegated-review-round-protocol R1, R4, R6).
	Round int `json:"round,omitempty"`
	// BriefRound is what the run's brief said about earlier rounds; the
	// brief is re-rendered from it to verify, resume or hand off the run
	// (spec pose-run-verification-pins-brief-inputs R1, R2).
	BriefRound    *ReviewBriefRound `json:"brief_round,omitempty"`
	DraftProblems []string          `json:"draft_problems,omitempty"`
	Thread        *ReviewThread     `json:"thread,omitempty"`
	// Group names the review group the run belongs to: bundles reviewed in
	// one agent session, each run continuing the previous member's (spec
	// pose-review-groups-share-a-session).
	Group string `json:"group,omitempty"`
	Path  string `json:"-"`
	// EventsDir is where a task run's files are; a review run's are in
	// reviewRunsDir.
	EventsDir string `json:"-"`
}

const (
	ReviewRunCompleted   = "completed"
	ReviewRunFailed      = "failed"
	ReviewRunInterrupted = "interrupted"
)

// ReviewerArgv expands a command template: "{effort}" becomes the argv
// fragment of the effort level (the agent's default when level is ""), and
// "{output}" and "{session}" become their values. Schema 2 templates hold
// placeholders only as whole elements; schema 1 templates keep their
// in-element replacement.
func ReviewerArgv(command []string, output, session, level string, effort *ReviewerEffort) []string {
	argv := make([]string, 0, len(command))
	for _, arg := range command {
		if arg == "{effort}" {
			if effort != nil {
				if level == "" {
					level = effort.Default
				}
				argv = append(argv, effort.Levels[level]...)
			}
			continue
		}
		argv = append(argv, strings.ReplaceAll(strings.ReplaceAll(arg, "{output}", output), "{session}", session))
	}
	return argv
}

// ReviewOpenFinding is a finding a round must account for: its identity
// across rounds, the round it was first reported in, its details and, when it
// was carried, the account the last round gave it (R2, R5).
type ReviewOpenFinding struct {
	ID          string `json:"id"`
	Round       int    `json:"round"`
	Severity    string `json:"severity,omitempty"`
	Disposition string `json:"disposition,omitempty"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
	Summary     string `json:"summary,omitempty"`
	Carried     string `json:"carried,omitempty"`
	// Source is the run that reported the finding and Origin the id its
	// draft gave it. They are recorded with a run's brief_round for audit
	// and read back unchanged, since a run's identity is derived from its
	// record; nothing judges by them (spec
	// pose-run-verification-pins-brief-inputs D1).
	Source string `json:"source,omitempty"`
	Origin string `json:"origin,omitempty"`
}

// ReviewBriefRound is what a brief said about the rounds before it, recorded
// with the run at dispatch so the brief is re-rendered from it and not from a
// ledger that later records may have changed (spec
// pose-run-verification-pins-brief-inputs R1, R2).
type ReviewBriefRound struct {
	Number           int                 `json:"number"`
	PriorRunID       string              `json:"prior_run_id,omitempty"`
	PriorBundleID    string              `json:"prior_bundle_id,omitempty"`
	PriorHead        string              `json:"prior_head,omitempty"`
	PriorDraftDigest string              `json:"prior_draft_digest,omitempty"`
	Broken           string              `json:"broken,omitempty"`
	Open             []ReviewOpenFinding `json:"open,omitempty"`
}

const (
	ReviewThreadContinued = "continued"
)

// ReviewThread is how the session of a round after the first relates to the
// previous round's: continued from its run, or new with the reason (R6).
type ReviewThread struct {
	Round  int    `json:"round"`
	Mode   string `json:"mode"`
	From   string `json:"from,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func (t *ReviewThread) Continued() bool { return t != nil && t.Mode == ReviewThreadContinued }

// FailedContinuation is a run of the bundle that failed while continuing a
// session: nothing says why in terms common to every vendor, and resuming what
// just failed is not worth an attempt (spec
// pose-delegated-review-expired-session R1, D1).
// Only a continuation of the predecessor the round would resume counts: a
// failed group continuation of another scope's session on the same bundle is
// not a refusal of this scope's session (batch review group-r28-foreign-refusal).
func FailedContinuation(runs []ReviewRun, bundleID, from string) *ReviewRun {
	for i := range runs {
		if runs[i].BundleID == bundleID && runs[i].Status == ReviewRunFailed && runs[i].Thread.Continued() && runs[i].Thread.From == from && ReviewRunLaunched(runs[i]) {
			return &runs[i]
		}
	}
	return nil
}

func FailedContinuationReason(run *ReviewRun) string {
	reason := "the session could not be continued: run " + run.RunID + " failed"
	if failure := []rune(run.Failure); len(failure) > 200 {
		return reason + ": " + string(failure[:200]) + "…"
	} else if len(failure) > 0 {
		return reason + ": " + string(failure)
	}
	return reason
}

// ReviewRunLaunched reports whether the run's agent was started: a run that
// failed before launch says nothing about the session it would have continued
// (review round 3, group-r2-refusal-classification).
func ReviewRunLaunched(run ReviewRun) bool {
	if run.Provenance != nil {
		return run.Provenance.ExecutionState != "not-started"
	}
	// Without provenance the launch cannot be told from a signal's -1: the
	// run counts as launched, the safe side, since the next member then starts
	// a new session instead of retrying a refused one (accepted limit L3).
	return true
}

// reviewResumeNudge is the text that opens the brief of a resumed run
// stopped for cause, or "".
// ReviewSessionNudged reports whether run's session already received the
// nudge: run or a run it resumes, along the chain of resumes, was nudged.
func ReviewSessionNudged(runs []ReviewRun, run ReviewRun) bool {
	byID := map[string]ReviewRun{}
	for _, r := range runs {
		byID[r.RunID] = r
	}
	seen := map[string]bool{}
	for current, ok := run, true; ok && !seen[current.RunID]; current, ok = byID[reviewSessionPredecessor(byID, current)] {
		if current.Nudged {
			return true
		}
		seen[current.RunID] = true
		if reviewSessionPredecessor(byID, current) == "" {
			break
		}
	}
	return false
}
