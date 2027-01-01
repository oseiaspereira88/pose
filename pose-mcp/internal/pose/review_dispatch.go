package pose

// Delegated review dispatch (spec pose-delegated-review-dispatch, roadmap
// delegated-review).
//
// A run hands the brief of a sealed bundle to a configured reviewer command —
// another vendor's agent, typically — on a disposable worktree at the sealed
// commit, and records what happened. It never records an attestation: turning
// a run's conclusion into one is the engine's verified step (spec
// pose-delegated-review-capability). A run that changed files, exceeded its
// time or budget, or failed is recorded as failed, never as a review.

import (
	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/delivery"

	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// beforeRunResultPublished is a test seam called with a run just before its
// attempt result is published (spec pose-delegation-result-before-marker).
var beforeRunResultPublished = func(ReviewRun) {}

// duringSealedCheckoutVerification runs while the sealed checkout is verified,
// on the setup clock; a test ends the setup there.
var duringSealedCheckoutVerification = func(stopSetup func()) {}

// duringBaselineSnapshot lets a test end the setup while the baseline
// snapshot is taken.
var duringBaselineSnapshot = func(stopSetup func()) {}

// AdapterPipeGrace is how long a finished or killed adapter's children may
// hold its pipes before they are released. Tests that exercise a lingering
// child shorten it (spec pose-cli-test-wall-time R1).
var AdapterPipeGrace = 5 * time.Second

// ReviewersPolicySchemaVersion versions .pose/policy/reviewers.json.
const ReviewersPolicySchemaVersion = 1

const reviewRunsDir = ".pose/review-runs"

// ReviewerAdapter is one configured reviewer command.
type ReviewerAdapter struct {
	Containment *ReviewerContainment `json:"containment,omitempty"`
	// Command is the argv; "{output}" is replaced by a file the reviewer may
	// write its final message to. The brief arrives on stdin and the working
	// directory is the disposable worktree.
	Executor         string           `json:"executor,omitempty"`
	Command          []string         `json:"command"`
	Vendor           string           `json:"vendor"`
	Model            string           `json:"model"`
	Timeout          string           `json:"timeout,omitempty"`
	MaxRunsPerBundle int              `json:"max_runs_per_bundle,omitempty"`
	Limit            *ReviewerLimit   `json:"limit,omitempty"`
	Session          *ReviewerSession `json:"session,omitempty"`
	Resume           *ReviewerResume  `json:"resume,omitempty"`
	// Events and Effort come from a delegation.json agent (schema 2); a
	// schema 1 adapter has neither, so its projection is unchanged.
	Events string          `json:"events,omitempty"`
	Effort *ReviewerEffort `json:"effort,omitempty"`
}

// ReviewersPolicy is .pose/policy/reviewers.json.
type ReviewersPolicy struct {
	Provenance    *ReviewRunProvenancePolicy `json:"provenance,omitempty"`
	SchemaVersion int                        `json:"schema_version"`
	Adapters      map[string]ReviewerAdapter `json:"adapters"`
}

// ExampleReviewersPolicy is what POSE suggests and never enables by itself.
func ExampleReviewersPolicy() ReviewersPolicy {
	return ReviewersPolicy{SchemaVersion: ReviewersPolicySchemaVersion, Adapters: map[string]ReviewerAdapter{
		"codex": {Command: []string{"codex", "exec", "-m", "gpt-6.1-sol", "-c", `model_reasoning_effort="medium"`, "-s", "read-only", "--skip-git-repo-check", "-o", "{output}", "-"},
			Vendor: "openai", Model: "gpt-6.1-sol", Timeout: "60m", MaxRunsPerBundle: 3},
		"claude": {Command: []string{"claude", "-p", "--model", "claude-opus-5-5", "--permission-mode", "plan"},
			Vendor: "anthropic", Model: "claude-opus-5-5", Timeout: "60m", MaxRunsPerBundle: 3},
	}}
}

// LoadReviewersPolicy reads the adapters of the review purpose; an absent
// policy means none.
func (s ReviewSettings) LoadReviewersPolicy() (ReviewersPolicy, bool, error) {
	return s.LoadReviewersPolicyFor("review")
}

// LoadReviewersPolicyFor reads the adapters for the purpose that runs a brief
// of kind: delegation.json (schema 2) projected for that purpose, or
// reviewers.json (schema 1) through the same conversion.
func (s ReviewSettings) LoadReviewersPolicyFor(kind string) (ReviewersPolicy, bool, error) {
	policy, _, found, err := (DelegationSettings{Root: s.Root}).LoadDelegationPolicy()
	if err != nil || !found {
		return ReviewersPolicy{}, false, err
	}
	return policy.reviewersView(DelegationPurposeForKind(kind)), true, nil
}

// activeDelegationPolicyPath is the policy file the engine reads now.
func activeDelegationPolicyPath(root string) string {
	if _, err := os.Lstat(filepath.Join(InstancePath(root, delegationPolicyPath))); err == nil {
		return delegationPolicyPath
	}
	return reviewersPolicyPath
}

func parseReviewersPolicy(raw []byte) (ReviewersPolicy, error) {
	var policy ReviewersPolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return ReviewersPolicy{}, fmt.Errorf("pose: invalid .pose/policy/reviewers.json: %w", err)
	}
	if policy.SchemaVersion != ReviewersPolicySchemaVersion {
		return ReviewersPolicy{}, fmt.Errorf("pose: .pose/policy/reviewers.json schema_version %d is not supported", policy.SchemaVersion)
	}
	if err := validateExplicitReviewBudget(raw); err != nil {
		return ReviewersPolicy{}, err
	}
	if err := validateRunProvenancePolicy(policy); err != nil {
		return ReviewersPolicy{}, err
	}
	for name, adapter := range policy.Adapters {
		if adapter.Events != "" || adapter.Effort != nil {
			return ReviewersPolicy{}, fmt.Errorf("pose: reviewer adapter %s: events and effort are delegation.json fields", name)
		}
		if _, err := ResolveReviewerContainment(adapter); err != nil {
			return ReviewersPolicy{}, fmt.Errorf("adapter %s: %w", name, err)
		}
		if err := validateContinuityAdapter(adapter); err != nil {
			return ReviewersPolicy{}, fmt.Errorf("pose: reviewer adapter %s: %w", name, err)
		}
		if len(adapter.Command) == 0 || adapter.Vendor == "" || adapter.Model == "" {
			return ReviewersPolicy{}, fmt.Errorf("pose: reviewer adapter %s needs command, vendor and model", name)
		}
		if adapter.Timeout != "" {
			if _, err := time.ParseDuration(adapter.Timeout); err != nil {
				return ReviewersPolicy{}, fmt.Errorf("pose: reviewer adapter %s timeout: %w", name, err)
			}
		}
	}
	return policy, nil
}

// ReviewRun is one recorded dispatch.
type ReviewRun struct {
	Safety              *ReviewExecutionSafety `json:"safety,omitempty"`
	Provenance          *ReviewRunProvenance   `json:"provenance,omitempty"`
	sessionForRedaction string
	eventsBytes         []byte
	// answerSource is where the dispatch took the run's output from (file,
	// stream-final, transcript-tail, none), whether or not provenance
	// records it: the classifiers read the selected answer from it (batch
	// round 31, N81).
	answerSource string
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
	// eventsDir is where a task run's files are; a review run's are in
	// reviewRunsDir.
	eventsDir string
}

// Review run states.
const (
	ReviewRunCompleted   = "completed"
	ReviewRunFailed      = "failed"
	ReviewRunInterrupted = "interrupted"
	ReviewRunStale       = "stale"
)

// ListReviewRuns returns the recorded runs for bundleID ("" for all).
func (s ReviewRunReader) ListReviewRuns(bundleID string) ([]ReviewRun, error) {
	runs, _, err := s.ReadReviewRuns(bundleID)
	return runs, err
}

func (s ReviewRunReader) ReadReviewRuns(bundleID string) ([]ReviewRun, []string, error) {
	// The record read and the transcript stage share one allowance, also
	// outside a governed view (batch round 24, N503).
	s = s.withInventory()
	// Within a read-view operation the ledger is read and checked once per
	// root; every request of the operation is answered from that read,
	// filtered by bundle as below (spec pose-review-ledger-is-read-once-per-operation).
	// A keyed bundle's runs are read with its scope's (spec
	// pose-evidence-ledgers-keyed-by-scope R2).
	var all reviewRunsRead
	var err error
	if keyed, ok, kerr := s.evidence.keyedBundleRel(bundleID); kerr != nil {
		return nil, nil, kerr
	} else if bundleID != "" && ok {
		all, err = s.transcripts.readReviewRunsOfScopeMemo(keyed.Scope)
	} else {
		all, err = readReviewRunsMemo(s.root, s.files, s.transcripts.readWitnessed)
	}
	if err != nil {
		return nil, nil, err
	}
	selected := all.runs
	if bundleID != "" {
		filtered := []ReviewRun{}
		for _, run := range all.runs {
			if run.BundleID == bundleID {
				filtered = append(filtered, run)
			}
		}
		selected = filtered
	}
	out := copyReviewRuns(selected)
	lost, err := s.transcripts.reviewRunTranscriptLosses(all, func(run ReviewRun) bool { return bundleID == "" || run.BundleID == bundleID })
	if err != nil {
		return nil, nil, err
	}
	return out, lost, nil
}

// reviewRunRecords is every run record, read once per operation, without its
// losses: a caller that judges completeness reads a selection after it.
func (s ReviewRunReader) reviewRunRecords() ([]ReviewRun, []string, error) {
	// The record read and the transcript stage share one allowance, also
	// outside a governed view (batch round 24, N503).
	s = s.withInventory()
	all, err := readReviewRunsMemo(s.root, s.files, s.transcripts.readWitnessed)
	if err != nil {
		return nil, nil, err
	}
	return copyReviewRuns(all.runs), deepCopyValue(all.lost), nil
}

// ReadReviewRunsOfScope reads the runs of one scope; its losses name the
// whole ledger's record and witness problems and the transcripts of the
// scope's own runs (spec pose-governance-ledgers-indexed-by-scope D1; the
// transcripts a scope reads are spec pose-review-scope-reads-its-own-transcripts).
func (s ReviewRunReader) ReadReviewRunsOfScope(scope string) ([]ReviewRun, []string, error) {
	// The record read and the transcript stage share one allowance, also
	// outside a governed view (batch round 24, N503).
	s = s.withInventory()
	all, err := s.transcripts.readReviewRunsOfScopeMemo(scope)
	if err != nil {
		return nil, nil, err
	}
	// Only the scope's runs are copied (R2).
	out := []ReviewRun{}
	for _, run := range all.runs {
		if run.Scope == scope {
			out = append(out, copyReviewRuns([]ReviewRun{run})[0])
		}
	}
	lost, err := s.transcripts.reviewRunTranscriptLosses(all, func(run ReviewRun) bool { return run.Scope == scope })
	if err != nil {
		return nil, nil, err
	}
	return out, lost, nil
}

type reviewRunTranscriptRead struct{ why string }

// reviewRunTranscriptLosses adds, to the ledger's losses, the transcript
// findings of the witnessed runs match selects; each transcript is checked
// once per operation, whatever selections ask for it.
func (s runTranscripts) reviewRunTranscriptLosses(all reviewRunsRead, match func(ReviewRun) bool) ([]string, error) {
	lost := deepCopyValue(all.lost)
	// One budget for the whole read operation, charged only by transcripts
	// verified for the first time in it (batch review F3).
	budget, err := operationTranscriptBudget(s.files, s.inventory)
	if err != nil {
		return nil, err
	}
	for _, run := range all.witnessed {
		if !match(run) {
			continue
		}
		// The verdict is the view's: each scope verifies through its own
		// files, so its capture holds the reads its conclusion rests on; the
		// transcript is charged to the coordinator's allowance once (batch
		// review round 4, F1; batch round 27, N803).
		target := run.TranscriptPath
		if moved, err := s.resolve(run.TranscriptPath); err == nil {
			target = moved
		}
		_, _ = s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(target)))
		read, err := viewScopedValue(s.files, "review-run-transcript-verdict\x00"+filepath.Clean(s.root)+"\x00"+run.RunID, func() reviewRunTranscriptRead {
			// The file charged is the one verified, through the relocation
			// journal (F2).
			if why := budget.charge(s.files, run.RunID, filepath.Join(s.root, filepath.FromSlash(target))); why != "" {
				return reviewRunTranscriptRead{why: why}
			}
			return reviewRunTranscriptRead{why: s.reviewRunTranscriptIntact(run)}
		})
		if err != nil {
			return nil, err
		}
		if read.why != "" {
			lost = append(lost, run.RunID+": "+read.why)
		}
	}
	return uniqueSorted(lost), nil
}

// reviewRunsReader selects runs and their transcript losses in the caller's read view.
type reviewRunsReader func(bundleID string) ([]ReviewRun, []string, error)

// readReviewRunsMemo is the operation's one read of every run record, with
// the runs whose witness and record agree.
func readReviewRunsMemo(projectRoot string, sourceFS Files, readWitnessed func(string, *[]ReviewRun) ([]ReviewRun, []string, error)) (reviewRunsRead, error) {
	all, _, err := memoizedLedgerRead(sourceFS, "review-runs\x00"+filepath.Clean(projectRoot), func() (reviewRunsRead, error) {
		witnessed := []ReviewRun{}
		runs, lost, err := readWitnessed("", &witnessed)
		return reviewRunsRead{runs: runs, lost: lost, witnessed: witnessed}, err
	})
	return all, err
}

// readReviewRunsOfScopeMemo is the operation's one read of scope's runs:
// the keyed directory of the scope and the ledgers of before, when the
// instance keeps any keyed evidence; the read of every run otherwise (spec
// pose-evidence-ledgers-keyed-by-scope R2).
func (s runTranscripts) readReviewRunsOfScopeMemo(scope string) (reviewRunsRead, error) {
	index, err := s.keyedEvidence()
	if err != nil {
		return reviewRunsRead{}, err
	}
	if len(index.Bundles) == 0 {
		return readReviewRunsMemo(s.root, s.files, s.readWitnessed)
	}
	read, _, err := memoizedLedgerRead(s.files, "review-runs\x00"+filepath.Clean(s.root)+"\x00scope="+scope, func() (reviewRunsRead, error) {
		witnessed := []ReviewRun{}
		runs, lost, err := s.readWitnessed(scope, &witnessed)
		return reviewRunsRead{runs: runs, lost: lost, witnessed: witnessed}, err
	})
	return read, err
}

// readReviewRunsWitnessed reads every run of the ledgers of before and the
// keyed runs of scope, or every keyed run when scope is empty (spec
// pose-evidence-ledgers-keyed-by-scope R2).
func (s ReviewRunReader) readReviewRunsWitnessed(scope string, witnessed *[]ReviewRun) ([]ReviewRun, []string, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	s = s.withInventory()
	files := s.files
	dir := filepath.Join(InstancePath(s.root, reviewRunsDir))
	// The storage is read where the writer writes it: a link in its place is another place.
	if info, lerr := files.Lstat(dir); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, fmt.Errorf("pose: the review runs directory is a link, not the directory the runs are written to")
		}
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return nil, nil, lerr
	}
	var lost []string
	legacyMissing := false
	entries, err := ledgerEntriesIn(files, s.root, reviewRunsDir)
	if errors.Is(err, os.ErrNotExist) {
		if _, lerr := files.Lstat(dir); lerr == nil {
			return nil, nil, fmt.Errorf("pose: the review runs directory is a link whose target cannot be read")
		} else if !errors.Is(lerr, os.ErrNotExist) {
			return nil, nil, lerr
		}
		// Witnesses that name runs whose records are all gone are lost
		// history, never an empty inventory (batch review round 6,
		// absent-run-directory-hides-witnessed-history).
		legacyMissing = true
		entries = nil
		if witnesses, werr := ledgerEntriesIn(files, s.root, reviewRunLedgerDir); werr == nil {
			for _, w := range witnesses {
				if strings.HasSuffix(w.Name(), ".json") && !strings.HasPrefix(w.Name(), ".") {
					lost = append(lost, "missing run record "+strings.TrimSuffix(w.Name(), ".json"))
				}
			}
		} else if !errors.Is(werr, os.ErrNotExist) {
			// Witnesses that cannot be listed may name lost runs: that is an
			// error, never an empty inventory (batch review round 8, N8).
			return nil, nil, fmt.Errorf("pose: the review run witnesses cannot be listed: %w", werr)
		}
	} else if err != nil {
		return nil, nil, err
	}
	out := []ReviewRun{}
	readBudget := reviewInventory(s.files, s.transcripts.inventory)
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		full := filepath.Join(dir, e.Name())
		info, infoErr := files.Lstat(full)
		if infoErr != nil || !info.Mode().IsRegular() {
			lost = append(lost, e.Name()+" (not a regular file)")
			continue
		}
		if info.Size() < 0 || info.Size() > reviewLedgerMaxBytes {
			lost = append(lost, e.Name()+" (record exceeds bound or is unreadable)")
			continue
		}
		raw, err := readLedgerRawBudgetIn(files, full, readBudget)
		if err != nil {
			lost = append(lost, e.Name()+" ("+err.Error()+")")
			if errors.Is(err, errReviewLedgerBudget) {
				break
			}
			continue
		}
		// Decoded once per process for the same bytes (spec
		// pose-review-runs-are-decoded-once-per-process R1).
		decoded := decodeReviewRunRecord(e.Name(), raw, "")
		if decoded.laxErr != nil || decoded.lax.RunID == "" {
			lost = append(lost, e.Name()+" (not a review run)")
			continue
		}
		if verr := decoded.validateErr; verr != nil {
			lost = append(lost, e.Name()+" ("+verr.Error()+")")
			continue
		}
		run := decoded.laxRun()
		run.Path = filepath.ToSlash(filepath.Join(reviewRunsDir, e.Name()))
		out = append(out, run)
	}
	keyedRuns, keyedLost, err := s.evidence.readKeyedReviewRuns(scope, readBudget, witnessed)
	if err != nil {
		return nil, nil, err
	}
	out = append(out, keyedRuns...)
	lost = append(lost, keyedLost...)
	sort.Slice(out, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, out[i].StartedAt)
		b, _ := time.Parse(time.RFC3339Nano, out[j].StartedAt)
		if !a.Equal(b) {
			return a.Before(b)
		}
		return out[i].RunID < out[j].RunID
	})
	superseded := map[string]string{}
	for _, run := range out {
		if run.Supersedes != "" {
			superseded[run.Supersedes] = run.RunID
		}
	}
	for i := range out {
		out[i].SupersededBy = superseded[out[i].RunID]
	}
	checked := map[string][]DelegatedReviewAttempt{}
	for _, run := range out {
		// A keyed run's witness is checked with its record, in its directory.
		if run.LedgerVersion == 1 && !strings.HasPrefix(run.Path, KeyedEvidenceRoot+"/") {
			if _, err := files.Lstat(filepath.Join(InstancePath(s.root, reviewRunLedgerDir), run.RunID+".json")); err != nil {
				lost = append(lost, "missing run witness "+run.RunID)
			}
		}
		if run.AttemptID != "" {
			attempts, ok := checked[run.BundleID]
			if !ok {
				var aerr error
				attempts, aerr = readDelegatedReviewAttempts(s.root, s.files, s.transcripts.inventory, run.BundleID, readBudget)
				if aerr != nil {
					lost = append(lost, aerr.Error())
				}
				checked[run.BundleID] = attempts
			}
			// The reservation names the attempt's first agent; a continuation's
			// agent is checked against its own predecessor by the continuation
			// chain (a resume keeps it, a handoff changes it).
			found := false
			for _, a := range attempts {
				if a.AttemptID == run.AttemptID && a.BundleDigest == run.BundleDigest && a.Scope == run.Scope && (a.Adapter == run.Adapter || run.continues() != "") && a.Reason == run.Reason {
					found = true
					break
				}
			}
			if !found {
				lost = append(lost, "missing or conflicting attempt reservation "+run.AttemptID)
			}
		}
	}
	// Without a runs ledger, its witnesses were reported above.
	if !legacyMissing {
		findings, ledgerErr := s.transcripts.reviewRunLedgerFindingsMatching(nil, false, readBudget, witnessed)
		if ledgerErr != nil {
			lost = append(lost, ledgerErr.Error())
		}
		lost = append(lost, findings...)
	}
	lost = append(lost, s.reviewContinuationFindings(out, scope)...)
	return out, uniqueSorted(lost), nil
}

// DispatchPlan is what a dispatch will do.
type DispatchPlan struct {
	ReviewClaim string `json:"-"`
	// task marks a delegated task's classification: the review's
	// engagement rules (unengaged, no final) are a review's, never a
	// task's (batch round 30, N71).
	task                bool
	provenance          *ReviewRunProvenance
	PendingContinuation *PendingReviewContinuation
	processTimeout      time.Duration
	predecessor         *ReviewRun
	// nudged says the continuation's brief opens with a nudge.
	nudged bool
	// handoff makes the continuation another agent's, with handoffSection
	// appended to the brief (spec pose-delegation-handoff).
	handoff        bool
	handoffSection string
	session        string
	// round is the round of the scope the run reviews, and thread how a
	// round after the first relates to the previous round's session.
	round  int
	thread *ReviewThread
	// group is the review group the run joins and the previous member's run
	// whose session a first round continues; groupSection is what the brief
	// says about that continuation.
	group        *ReviewGroupMember
	groupSection string
	// checkoutBasis, batchCommits and batchTouched describe a batch-head
	// checkout; batchSection is what the brief says about it.
	checkoutBasis string
	batchCommits  []ReviewBatchCommit
	batchTouched  []string
	batchRange    int
	batchSection  string
	// nudge is the text the brief opens with on the resume of an unengaged
	// or no-final run (spec pose-review-resumes-an-unengaged-session R1).
	nudge string
	// extraChannels are outputs the interruption classifier reads beside the
	// transcript and the output, each on its own: a task's stderr.
	extraChannels  []string
	notes          string
	Existing       *ReviewRun
	LimitOf        string
	Reason         string
	PolicyDigest   string
	OriginWorktree string
	Adapter        string
	Config         ReviewerAdapter
	Brief          ReviewBrief
	Bundle         ReviewBundle
	SealedCommit   string
	PriorRuns      int
	// Effort is the requested effort level; "" means the agent's default.
	Effort string
	// Label, Purpose and Lead are recorded on the run (pose delegate).
	Label        string
	Purpose      string
	Lead         string
	Independence string
	// Routing is set by pose delegate; without it the run is compared with
	// the implementation the plan read (spec pose-delegation-routing R8).
	Routing        *DelegationRoutingRecord
	implementation *ReviewBundleImplementation
	// Warnings are printed before the run starts. SameVendorWarning is set
	// when the plan's agent shares the implementation's vendor; a caller that
	// named the agent prints it, routing does not (R9).
	Warnings          []string
	SameVendorWarning string
	// OnStart is called once the attempt is reserved and its marker written,
	// so a detached run can hand its reference back (spec
	// pose-delegated-review-completion-signal R1).
	OnStart func(attempt string) error
}

// Thread is how the run's session relates to an earlier one: a continued
// round or group member, or a new session with the reason; nil for a first
// session with nothing to relate to.
func (p DispatchPlan) Thread() *ReviewThread { return p.thread }

// Implementation is the identity the plan compares its agent with.
func (p DispatchPlan) Implementation() ReviewBundleImplementation {
	switch {
	case p.Routing != nil:
		return p.Routing.Implementation
	case p.implementation != nil:
		return *p.implementation
	}
	return ReviewBundleImplementation{Vendor: ImplementationUnknown, Model: ImplementationUnknown, Source: ImplementationDetected}
}

type continuationPlanner interface {
	PlanReviewHandoffContext(ctx context.Context, id, agent string) (DispatchPlan, error)
	PlanReviewResumeContext(ctx context.Context, id string) (DispatchPlan, error)
}

// replanContinuation plans a continuation again at execution, as a resume or
// as a handoff to the same agent, its waits bounded by the dispatch's ctx
// (spec pose-residuals-after-2026-11-28 R2).
func replanContinuation(s continuationPlanner, ctx context.Context, plan DispatchPlan) (DispatchPlan, error) {
	var fresh DispatchPlan
	var err error
	if plan.handoff {
		fresh, err = s.PlanReviewHandoffContext(ctx, plan.predecessor.RunID, plan.Adapter)
	} else {
		fresh, err = s.PlanReviewResumeContext(ctx, plan.predecessor.RunID)
	}
	if err != nil {
		return fresh, err
	}
	// What the caller set on the plan is kept: the hand-back of a detached run
	// and the routing that chose its agent (spec pose-delegation-mcp R4).
	fresh.OnStart, fresh.Purpose = plan.OnStart, plan.Purpose
	if fresh.Routing == nil {
		fresh.Routing = plan.Routing
	}
	return fresh, nil
}

// PlanImplementationWithLead reads the plan's implementation again with the
// --lead the caller declared, for a bundle that records none (R4), and records
// the agent as named.
func (s DelegationSettings) PlanImplementationWithLead(plan *DispatchPlan, lead string) {
	plan.Routing, plan.Warnings, plan.SameVendorWarning = nil, nil, ""
	planImplementation(s, plan, lead)
}

// routingAgainstAnotherBundle refuses a routing decision made against an
// implementation the plan's bundle does not record: the run would record an
// identity and an independence it did not have (spec pose-delegation-routing
// R8).
func routingAgainstAnotherBundle(plan DispatchPlan) string {
	if plan.Routing == nil || plan.Routing.ImplementationFrom != ImplementationFromBundle {
		return ""
	}
	sealed := plan.Bundle.Payload.Implementation
	if sealed == nil || !sameImplementation(*sealed, plan.Routing.Implementation) {
		return "the run was routed against another implementation than bundle " + plan.Bundle.BundleID + " records; route it again"
	}
	return ""
}

type implementationRouter interface {
	LoadDelegationPolicy() (DelegationPolicy, string, bool, error)
	RoutingImplementation(bundle ReviewBundle, policy DelegationPolicy, lead string) (ReviewBundleImplementation, string, error)
}

// planImplementation reads the identity a run of bundle is compared with,
// records the agent as named unless routing chose it (R8, R9), and warns when
// the policy still declares an identity the bundle overrides (R4).
func planImplementation(s implementationRouter, plan *DispatchPlan, lead string) {
	impl := ReviewBundleImplementation{Vendor: ImplementationUnknown, Model: ImplementationUnknown, Source: ImplementationDetected}
	from := ImplementationFromNone
	if policy, _, found, err := s.LoadDelegationPolicy(); err == nil && found {
		if read, readFrom, err := s.RoutingImplementation(plan.Bundle, policy, lead); err == nil {
			impl, from = read, readFrom
		}
		if plan.Bundle.Payload.Implementation != nil && policy.Provenance != nil && policy.Provenance.Implementation != (ModelIdentity{}) {
			plan.Warnings = append(plan.Warnings, "provenance.implementation in the delegation policy is ignored: bundle "+plan.Bundle.BundleID+" records the implementation it was sealed by; remove the policy entry")
		}
	}
	plan.implementation = &impl
	if plan.Routing == nil {
		record := ExplicitDelegationRoute(plan.Adapter, impl, from)
		plan.Routing = &record
	}
	if knownIdentityPart(impl.Vendor) && normalizeIdentityPart(plan.Config.Vendor) == impl.Vendor {
		plan.SameVendorWarning = "agent " + plan.Adapter + " shares the implementation's vendor (" + impl.Vendor + "); the run cannot achieve vendor independence"
	}
}

// PlanReviewDispatch resolves the bundle, brief and adapter without running.
func (s DispatchPlanner) PlanReviewDispatch(target, kind, notes, adapter string, reason ...string) (DispatchPlan, error) {
	return s.planReviewDispatch(context.Background(), target, kind, notes, adapter, nil, reason...)
}

// PlanReviewDispatchInGroup is PlanReviewDispatch for a member of a review
// group: a first round continues the session of the previous member's run
// when that session can be continued (spec pose-review-groups-share-a-session).
func (s DispatchPlanner) PlanReviewDispatchInGroup(target, kind, notes, adapter string, member *ReviewGroupMember, reason ...string) (DispatchPlan, error) {
	return s.PlanReviewDispatchInGroupContext(context.Background(), target, kind, notes, adapter, member, reason...)
}

// PlanReviewDispatchInGroupContext binds planning to the member's lifetime.
func (s DispatchPlanner) PlanReviewDispatchInGroupContext(ctx context.Context, target, kind, notes, adapter string, member *ReviewGroupMember, reason ...string) (DispatchPlan, error) {
	if member != nil && !reviewGroupNameRE.MatchString(member.Group) {
		return DispatchPlan{}, fmt.Errorf("pose: review group name %q is not a slug", member.Group)
	}
	return s.planReviewDispatch(ctx, target, kind, notes, adapter, member, reason...)
}

func (s DispatchPlanner) planReviewDispatch(ctx context.Context, target, kind, notes, adapter string, member *ReviewGroupMember, reason ...string) (DispatchPlan, error) {
	if err := ctx.Err(); err != nil {
		return DispatchPlan{}, err
	}
	if s.batchHead != nil {
		sel := *s.batchHead
		merged, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(sel.ctx, cancel)
		defer stop()
		if sel.ctx.Err() != nil {
			return DispatchPlan{}, sel.ctx.Err()
		}
		sel.ctx = merged
		s.batchHead = &sel
	}
	// Planning reads the inventory once, under one budget (spec
	// pose-inventory-reads-share-one-allowance R1).
	s = s.begin(s.batchHead)
	// The no-fetch prerequisite is met before the first object read, at the
	// origin and at every repository a gitlink checkout reads (batch review
	// round 5 of pose-review-dispatch-materializes-sealed-gitlinks,
	// partial-origin-guard-coverage).
	if err := RequireGitNeverFetchesContext(ctx); err != nil {
		return DispatchPlan{}, err
	}
	if err := validateReviewNotes(notes); err != nil {
		return DispatchPlan{}, err
	}
	if len(reason) > 1 {
		return DispatchPlan{}, fmt.Errorf("pose: one rerun reason is accepted")
	}
	why := ""
	if len(reason) == 1 {
		why = strings.TrimSpace(reason[0])
	}
	if err := ctx.Err(); err != nil {
		return DispatchPlan{}, err
	}
	brief, notes, err := s.brief(target, kind, notes)
	if err != nil {
		return DispatchPlan{}, err
	}
	bundle, err := s.bundle(brief.BundleID)
	if err != nil {
		return DispatchPlan{}, err
	}
	policy, found, err := s.reviewers(brief.Kind)
	if err != nil {
		return DispatchPlan{}, err
	}
	if !found || len(policy.Adapters) == 0 {
		return DispatchPlan{Brief: brief, Bundle: bundle}, ErrNoReviewerAdapter
	}
	config, ok := policy.Adapters[adapter]
	if !ok {
		names := make([]string, 0, len(policy.Adapters))
		for name := range policy.Adapters {
			names = append(names, name)
		}
		sort.Strings(names)
		return DispatchPlan{}, fmt.Errorf("pose: no reviewer adapter %q; configured: %s", adapter, strings.Join(names, ", "))
	}
	commit := bundle.CheckoutCommit()
	if commit == "" || engineEffects().Run(RawHistoryGitContext(ctx, s.root, "cat-file", "-e", commit+"^{commit}")) != nil {
		return DispatchPlan{}, fmt.Errorf("pose: the bundle's sealed commit %q is not in this repository", commit)
	}
	// The checkout head is not sealed: where it is used, it must still be a
	// descendant of the subject head across derived records only (review
	// round 1, N6).
	if why := checkoutHeadRefusalContext(ctx, s.root, bundle); why != "" {
		return DispatchPlan{}, fmt.Errorf("pose: %s", why)
	}
	// A batch review checks out at the batch head, where the batch's
	// validation lives (spec pose-batch-review-checks-out-the-batch-head).
	basis, batchSection := "", ""
	var batchCommits []ReviewBatchCommit
	var batchTouched []string
	var batchRange int
	if s.batchHead != nil {
		// Recorded even when the batch head is the bundle's own commit, so the
		// last member of a batch is audited as part of it (review round 1,
		// F11).
		batch, berr := batchHeadCheckout(s.batchHead, s.root, bundle)
		if berr != nil {
			return DispatchPlan{}, berr
		}
		commit, basis, batchCommits, batchTouched, batchRange = batch.commit, CheckoutBasisBatchHead, batch.commits, batch.touched, batch.cutRange
		batchSection = reviewBatchSection(basis, commit, batchCommits, batchTouched, batchRange)
		brief.Text += batchSection
	}
	origin, err := dispatchWorktreeIdentityContext(ctx, s.root)
	if err != nil {
		return DispatchPlan{}, err
	}
	plan := DispatchPlan{notes: notes, Reason: why, PolicyDigest: directoryDigestIn(s.files, InstancePath(s.root, "policy")), OriginWorktree: origin, Adapter: adapter, Config: config, Brief: brief, Bundle: bundle, SealedCommit: commit, PriorRuns: 0,
		checkoutBasis: basis, batchCommits: batchCommits, batchTouched: batchTouched, batchRange: batchRange, batchSection: batchSection}
	runs, losses, err := s.runs.ReadReviewRuns(bundle.BundleID)
	if err != nil {
		return DispatchPlan{}, err
	}
	if len(losses) > 0 {
		return DispatchPlan{}, fmt.Errorf("review history incomplete: %v", losses)
	}
	continued := map[string]bool{}
	for _, r := range runs {
		if r.continues() != "" {
			continued[r.continues()] = true
		}
	}
	for _, prior := range runs {
		if prior.Status == ReviewRunInterrupted && prior.SupersededBy == "" && !continued[prior.RunID] && prior.Interruption != nil && prior.Interruption.Cause == "usage-limit" && prior.Adapter != adapter {
			plan.LimitOf, plan.Reason = prior.RunID, "limit-of:"+prior.RunID
		}
	}
	_, currentCount, err := s.admit(plan)
	if err != nil {
		return DispatchPlan{}, err
	}
	if _, _, err := reviewAdapterEnvironment(config, "", brief.Text, notes); err != nil {
		return DispatchPlan{}, err
	}
	plan.PriorRuns = currentCount
	plan.group = member
	if brief.Kind == ReviewBriefKindReview {
		if err := s.thread(&plan); err != nil {
			return DispatchPlan{}, err
		}
	}
	planImplementation(DelegationSettings{Root: s.root}, &plan, "")
	plan.provenance, err = prepareRunProvenance(s.root, s.files, plan, policy)
	if err != nil {
		return DispatchPlan{}, err
	}
	return plan, ctx.Err()
}

// ErrNoReviewerAdapter means the project configured no reviewer.
var ErrNoReviewerAdapter = errors.New("pose: no agent is configured in .pose/policy/delegation.json")

// RunReviewDispatch executes plan and records the run, failed or completed.
func (s DispatchRunner) RunReviewDispatch(plan DispatchPlan, now func() time.Time) (ReviewRun, error) {
	return s.RunReviewDispatchContext(context.Background(), plan, now)
}

// RunReviewDispatchContext also propagates caller cancellation to the covered
// process set. Cleanup has its own bounded context and never respawns the adapter.
func (op DispatchRunner) RunReviewDispatchContext(parent context.Context, plan DispatchPlan, now func() time.Time) (result ReviewRun, resultErr error) {
	if err := parent.Err(); err != nil {
		return ReviewRun{}, err
	}
	// Every inventory read of the run, before and after the agent, shares one
	// budget; a record unchanged since it was read is not charged again (spec
	// pose-inventory-reads-share-one-allowance R1, R2).
	s := op.begin()
	if plan.ReviewClaim != "" {
		if plan.predecessor != nil || plan.task || plan.Purpose != "review" {
			return ReviewRun{}, errors.New("queue claim requires a new review")
		}
		if err := s.claim(plan.Brief.Scope, plan.ReviewClaim, now()); err != nil {
			return ReviewRun{}, err
		}
	}
	if why := routingAgainstAnotherBundle(plan); why != "" {
		return ReviewRun{}, errors.New("pose: " + why)
	}
	// The no-fetch prerequisite is checked again before execution verifies
	// the origin, since configuration can change after planning (batch
	// review round 6, origin-preflight-runs-after-verification).
	// Under the caller's context, so a cancellation stops it (batch review
	// round 8, N2).
	if err := RequireGitNeverFetchesContext(parent); err != nil {
		return ReviewRun{}, err
	}
	// pose delegate cancel stops the run through this context (R13).
	parent, cancelRun := context.WithCancel(parent)
	defer cancelRun()
	var cancelled *atomic.Bool
	if plan.PendingContinuation != nil {
		return ReviewRun{}, plan.PendingContinuation
	}
	if plan.Existing != nil {
		if plan.predecessor == nil {
			return ReviewRun{}, fmt.Errorf("existing continuation lacks predecessor")
		}
		fresh, err := replanContinuation(s.planner, parent, plan)
		if err != nil {
			return ReviewRun{}, err
		}
		if fresh.Existing == nil {
			return ReviewRun{}, fmt.Errorf("existing continuation disappeared")
		}
		return existingReviewDispatchResult(*fresh.Existing)
	}
	if _, _, err := reviewAdapterEnvironment(plan.Config, "", plan.Brief.Text, plan.notes); err != nil {
		return ReviewRun{}, err
	}
	run := ReviewRun{Provenance: plan.provenance, BriefNotes: plan.notes, LimitOf: plan.LimitOf, SchemaVersion: 1, Scope: plan.Brief.Scope, BundleID: plan.Bundle.BundleID, BundleDigest: plan.Bundle.BundleDigest,
		SealedCommit: plan.SealedCommit, CheckoutBasis: plan.checkoutBasis, BatchCommits: plan.batchCommits, BatchTouched: plan.batchTouched, BatchCommitsRange: plan.batchRange, Kind: plan.Brief.Kind, BriefDigest: plan.Brief.Digest, Adapter: plan.Adapter,
		Vendor: plan.Config.Vendor, Model: plan.Config.Model, Reason: plan.Reason, PolicyDigest: plan.PolicyDigest, StartedAt: now().UTC().Format(time.RFC3339Nano), ExitCode: -1,
		Label: plan.Label, Purpose: plan.Purpose, Lead: plan.Lead, Independence: plan.Independence, Events: plan.Config.Events, Routing: plan.Routing, Round: plan.round, Thread: plan.thread, BriefRound: plan.Brief.round}
	if plan.group != nil {
		run.Group = plan.group.Group
	}
	impl := plan.Implementation()
	run.IndependenceAchieved = AchievedIndependence(impl.Vendor, impl.Model, plan.Config.Vendor, plan.Config.Model)
	safety, err := ResolveReviewerContainment(plan.Config)
	if err != nil {
		return ReviewRun{}, err
	}
	if err := validateDispatchNotes(plan.notes); err != nil {
		return ReviewRun{}, err
	}
	run.Safety = safety
	var cleanup func() error
	// The runtime directory a continuation took before its claim.
	preparedRuntimeDir := ""
	var cleanupErr error
	var terminationFailed bool
	// clearUnconfirmed drops the runtime's unconfirmed mark once the run's
	// processes are confirmed ended (batch round 36, reclaims K1).
	var clearUnconfirmed func()
	cleaned := false
	doCleanup := func() {
		if cleaned {
			return
		}
		cleaned = true
		outcome := NewOperationResult("review.dispatch.cleanup", run.Scope)
		outcome.StepsRun = append(outcome.StepsRun, OperationStep{ID: "cleanup", Result: "done"})
		if terminationFailed {
			cleanupErr = fmt.Errorf("process termination incomplete; runtime resources retained")
		} else if clearUnconfirmed != nil {
			clearUnconfirmed()
		}
		if !terminationFailed && cleanup != nil {
			cleanupErr = cleanup()
		}
		if cleanupErr != nil {
			outcome.StepsRun[0].Result = "failed"
			outcome.Fail(OutcomeFailed, "cleanup", "cleanup-incomplete", cleanupErr.Error())
			outcome.Unconfirmed = []OperationUncertain{{Step: "cleanup", Reason: "owned resources may remain; no automatic respawn"}}
		} else {
			outcome.Outcome = OutcomeCompleted
		}
		run.Safety.Operation = outcome
	}
	defer func() {
		doCleanup()
		if cleanupErr != nil {
			resultErr = errors.Join(resultErr, cleanupErr)
		}
	}()
	transcript := []byte{}
	finish := func(status, failure string) (ReviewRun, error) {
		if cleanup == nil && preparedRuntimeDir != "" {
			// The continuation took its directory before the claim and fails
			// before it owns its cleanup: nothing is in it yet (review round
			// 1, N1).
			_ = os.Remove(preparedRuntimeDir)
		}
		doCleanup()
		if cancelled != nil && cancelled.Load() && status != ReviewRunCompleted {
			// A deliberate cancellation is a failure, never a resumable interruption,
			// and it returns no budget (spec pose-delegation-surface D2).
			status, failure = ReviewRunFailed, "cancelled by pose delegate cancel"
			run.Safety.ExecutionCause = "cancelled"
		}
		run.sessionForRedaction = ""
		run.Status, run.Failure = status, failure
		if status != ReviewRunInterrupted {
			run.Interruption, run.PartialDigest = nil, ""
		}
		run.EndedAt = now().UTC().Format(time.RFC3339Nano)
		return s.record(run, transcript)
	}
	// Recompute semantic freshness at execution time, not just preview time.
	if err := s.origin(plan); err != nil {
		return finish(ReviewRunFailed, "the run was not started: "+err.Error())
	}
	var attempt DelegatedReviewAttempt
	if plan.predecessor == nil {
		var err error
		attempt, err = prepareDelegatedReviewAttempt(s.admit, plan, now())
		if err != nil {
			return ReviewRun{}, err
		}
		run.AttemptID, run.Reason = attempt.AttemptID, attempt.Reason
	} else {
		// Re-plan at execution, before the exclusive predecessor claim.
		fresh, err := replanContinuation(s.planner, parent, plan)
		if err != nil {
			return ReviewRun{}, err
		}
		if fresh.PendingContinuation != nil {
			return ReviewRun{}, fresh.PendingContinuation
		}
		if fresh.Existing != nil {
			return existingReviewDispatchResult(*fresh.Existing)
		}
		plan = fresh
		run.Provenance = fresh.provenance
		run.AttemptID, run.Reason = fresh.predecessor.AttemptID, fresh.predecessor.Reason
		if fresh.handoff {
			run.HandsOffFrom, run.HandoffDigest, run.HandoffRenderer = fresh.predecessor.RunID, digestBytes([]byte(fresh.handoffSection)), handoffRenderer
		} else {
			run.Resumes = fresh.predecessor.RunID
			run.Nudged = fresh.nudged
		}
		run.TreeDigest = fresh.predecessor.TreeDigest
		// A continuation is the same task: it keeps the predecessor's name and purpose.
		run.Label, run.Purpose, run.Lead = fresh.predecessor.Label, continuationPurpose(fresh.predecessor.Purpose, plan.Purpose), fresh.predecessor.Lead
		if fresh.predecessor.Independence != "" {
			run.Independence = StrongerReviewerLevel(run.Independence, fresh.predecessor.Independence)
		}
		// The attempt's runtime directory is taken before the claim, and is
		// the lock: a resume that cannot take it claims nothing, so the
		// predecessor stays resumable, and one that lost the race to another
		// resume is told the continuation is pending (spec
		// pose-review-resume-runtime-dir-followups R1).
		beforeContinuationTake()
		dir, err := takeContinuationRuntimeDir(s.root, s.runs.ReadReviewRuns, parent, plan)
		var recorded *continuationRecorded
		if errors.As(err, &recorded) {
			return existingReviewDispatchResult(recorded.run)
		}
		if err != nil {
			return ReviewRun{}, err
		}
		preparedRuntimeDir = dir
		beforeContinuationClaim()
		if err := claimReviewContinuation(s.root, *fresh.predecessor, now()); err != nil {
			if dir != "" {
				_ = os.Remove(dir)
			}
			// Another resume claimed and may already have ended: its record
			// is the answer, not the publication conflict (R1).
			again, rerr := replanContinuation(s.planner, parent, plan)
			if rerr != nil {
				// The plan's own answer: handed off, already continued
				// (review round 1, N4).
				return ReviewRun{}, rerr
			}
			if again.Existing != nil {
				return existingReviewDispatchResult(*again.Existing)
			}
			if again.PendingContinuation != nil {
				return ReviewRun{}, again.PendingContinuation
			}
			return ReviewRun{}, err
		}
	}
	// The attempt result is published once: before the active marker goes
	// when the run was marked, at return otherwise (spec
	// pose-delegation-result-before-marker R1–R2).
	resultPublished := false
	reserved := plan.predecessor != nil
	publishResult := func() {
		if resultPublished || result.RunID == "" || !reserved {
			return
		}
		resultPublished = true
		beforeRunResultPublished(result)
		var err error
		if plan.predecessor == nil {
			err = finishDelegatedReviewAttempt(s.root, attempt, result)
		} else {
			err = finishReviewContinuation(s.root, result)
		}
		if err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("attempt result not confirmed: %w", err))
		}
	}
	defer publishResult()
	stopActive, cancelFlag, err := markDelegationActive(s.root, run, cancelRun)
	if err != nil {
		if plan.predecessor == nil {
			// The attempt is reserved anyway, so the failed run and its
			// receipt are recorded against it, as before the marker moved
			// ahead of the reservation (spec
			// pose-delegation-result-before-marker R1–R2).
			if perr := s.publish(attempt, plan.ReviewClaim, now); perr != nil {
				return ReviewRun{}, perr
			}
			reserved = true
		}
		return finish(ReviewRunFailed, "the run was not started: "+err.Error())
	}
	if plan.predecessor == nil {
		s.beforePublish(attempt)
		if err := s.publish(attempt, plan.ReviewClaim, now); err != nil {
			stopActive()
			return ReviewRun{}, err
		}
		reserved = true
	}
	// The marker goes only once the record and the attempt result are
	// published: without them it is the one trace of the reserved attempt,
	// and a waiter that sees it gone must find the receipt.
	defer func() {
		publishResult()
		stopActive(resultErr != nil || result.Path == "")
	}()
	cancelled = cancelFlag
	// A detached run that cannot hand its attempt back stops here: nobody
	// would know which attempt runs (R1).
	if plan.OnStart != nil {
		if err := plan.OnStart(run.AttemptID); err != nil {
			return finish(ReviewRunFailed, "the run was not started: its attempt could not be handed back: "+err.Error())
		}
	}
	// The dispatch is an activity event once the run is admitted, keyed by
	// its attempt: a resume says what it resumes, and the terminal event
	// carries the same attempt (spec pose-activity-events-journal R2; batch
	// round 19, J01 and J08).
	{
		kind := settingapi.ActivityRunDispatched
		payload := map[string]string{"attempt": run.AttemptID, "bundle": plan.Bundle.BundleID, "adapter": plan.Adapter, "scope": plan.Bundle.Payload.Scope.Ref}
		continued := run.Resumes
		if continued != "" {
			kind = settingapi.ActivityRunResumed
		} else if run.HandsOffFrom != "" {
			continued = run.HandsOffFrom
		}
		if continued != "" {
			payload["from"] = continued
		}
		emitActivity(s.activity, kind, activitySpecOf(plan.Bundle.Payload.Scope.Ref), payload, run.AttemptID, continued)
	}
	tmp, err := preparedRuntimeDir, error(nil)
	if tmp == "" {
		source, why := runtimeSourceFor(s.runs.ReadReviewRuns, plan, run.AttemptID)
		source = reviewRuntimeSourceHook(source)
		tmp, err = reviewRunRuntimeDir(source)
		if err != nil && errors.Is(err, fs.ErrExist) && source != run.AttemptID && plan.predecessor == nil {
			// The previous round's path was taken after the plan: the round
			// works in its own directory rather than fail with its attempt
			// reserved (R3). Whoever took the path may be resuming the same
			// session, so this run starts a new one instead of sharing it
			// (spec pose-review-groups-share-a-session, review rounds 2 and
			// 3): the thread, the brief and the provenance say so.
			why = "the previous round's checkout path " + filepath.Join(os.TempDir(), source) + " was taken after the round was planned"
			tmp, err = reviewRunRuntimeDir(run.AttemptID)
			if err == nil && plan.thread.continued() {
				if ferr := startFreshAfterLostSession(s.root, s.files, s.reviewers, &plan, &run, why, "in its own directory"); ferr != nil {
					// The replacement directory holds nothing yet; its removal
					// is the run's cleanup, reported with the run (review
					// rounds 5 and 6, N6/N4).
					cleanup = removeEmptyRuntimeDir(tmp)
					return finish(ReviewRunFailed, "the run could not start a new session: "+ferr.Error())
				}
			}
		}
		if why != "" && err == nil {
			// The continued session will not find its checkout where it saw
			// it; the run says so (R2, R3). When the run started a new session
			// instead, it says that (review round 4, group-fallback-diagnostic).
			if plan.thread != nil && plan.thread.Mode == ReviewThreadNew && plan.session == "" && strings.Contains(plan.thread.Reason, "a new session started") {
				safety.Limitations = append(safety.Limitations, "the checkout moved to "+filepath.Base(tmp)+" and a new session started there: "+why)
			} else {
				safety.Limitations = append(safety.Limitations, "the continued session's checkout moved to "+filepath.Base(tmp)+": "+why)
			}
		}
	}
	if err != nil {
		return finish(ReviewRunFailed, "runtime directory setup failed: "+err.Error())
	}
	safety.RuntimeID = filepath.Base(tmp)
	owned, err := os.Lstat(tmp)
	if err != nil {
		// Nothing is in it yet: removing it keeps the attempt's path free
		// for its next run (review round 1, N4).
		_ = os.Remove(tmp)
		return finish(ReviewRunFailed, "runtime directory identity unavailable")
	}
	runtimeRoot, err := os.OpenRoot(tmp)
	if err != nil {
		_ = os.Remove(tmp)
		return finish(ReviewRunFailed, "runtime root unavailable")
	}
	// Housekeeping tells a live run's directory from a killed one's by its
	// owner (spec pose-reclaims-its-own-leftovers R1); the run's cleanup
	// removes it with the rest of the directory.
	// A run whose owner is not recorded would age out under the retention
	// while it runs quietly: it does not start (batch round 32, N6).
	// The run holds its runtime lock for its whole life, released before
	// its cleanup removes the directory (batch round 33, N4 and N5).
	releaseOwner, err := writeRuntimeOwner(tmp, s.root, runtimeOwnerReviewOperation)
	if err != nil {
		runtimeRoot.Close()
		_ = os.RemoveAll(tmp)
		return finish(ReviewRunFailed, "runtime owner not recorded: "+err.Error())
	}
	defer releaseOwner()
	// The runtime is marked unconfirmed before anything launches, through
	// its root and exclusively, and the mark is cleared only once the run's
	// processes are confirmed ended: a run that fails to confirm, or is
	// killed, leaves it, and a full disk at the end cannot lose it (batch
	// round 36, reclaims K1 and K19).
	if err := markRunUnconfirmed(runtimeRoot); err != nil {
		// Nothing launched yet: the runtime goes with its handle (batch
		// round 38, reclaims W16).
		runtimeRoot.Close()
		_ = os.RemoveAll(tmp)
		return finish(ReviewRunFailed, "runtime not marked before the launch: "+err.Error())
	}
	clearUnconfirmed = func() { _ = clearRunUnconfirmed(runtimeRoot) }
	defer runtimeRoot.Close()
	var worktreeOwned os.FileInfo
	var gitMarker []byte
	var ownership *reviewCleanupOwnership
	worktree := filepath.Join(tmp, "worktree")
	cleanup = func() error {
		// With a worktree registered, the lock is held until its
		// registration is gone (batch round 34, reclaims C3).
		if ownership == nil {
			releaseOwner()
		} else {
			ownership.releaseLock = releaseOwner
		}
		return cleanupReviewResources(tmp, owned, worktree, worktreeOwned, gitMarker, ownership)
	}
	hooks := filepath.Join(tmp, "empty-hooks")
	if err := os.Mkdir(hooks, 0700); err != nil {
		return finish(ReviewRunFailed, "private hook directory setup failed")
	}
	// A Git that ignores GIT_NO_LAZY_FETCH would import missing objects into
	// a partial origin during setup: that origin is refused before any read
	// (batch review round 4 of pose-review-dispatch-materializes-sealed-gitlinks,
	// F1).
	setupCtx, stopSetup := context.WithTimeout(parent, 2*time.Minute)
	defer stopSetup()
	// Inside the setup's deadline and cancellation (batch review round 7,
	// N3).
	if err := RequireGitNeverFetchesContext(setupCtx); err != nil {
		return finish(ReviewRunFailed, err.Error())
	}
	setup := reviewSetupCommand(setupCtx, conversionCommand(setupCtx, "-C", s.root, "-c", "core.hooksPath="+hooks, "worktree", "add", "--no-checkout", "--detach", worktree, plan.SealedCommit))
	setupOutput := core.NewBoundedCapture(64<<10, stopSetup)
	setup.Stdout, setup.Stderr = setupOutput, setupOutput
	setupErr := engineEffects().Run(setup)
	_, setupOverflow := setupOutput.Result()
	terminationErr := killProcessGroup(setup)
	if terminationErr != nil {
		terminationFailed = true
	}
	setupCause := executionCause(setupCtx)
	if setupErr != nil || terminationErr != nil || setupOverflow {
		safety.ExecutionCause = setupCause
		if setupOverflow {
			safety.ExecutionCause = "setup-capture-limit"
		}
		return finish(ReviewRunFailed, "review worktree setup failed or termination incomplete")
	}

	worktreeOwned, err = os.Lstat(worktree)
	if err != nil {
		return finish(ReviewRunFailed, "worktree identity unavailable")
	}
	gitMarker, err = ReadReviewAdapterFile(filepath.Join(worktree, ".git"), 4096)
	if err != nil {
		return finish(ReviewRunFailed, "worktree marker unavailable")
	}
	ownership, err = captureReviewCleanupOwnership(s.root, runtimeRoot, worktree, gitMarker)
	if err != nil {
		return finish(ReviewRunFailed, "worktree registration ownership unavailable")
	}
	defer ownership.registry.Close()
	if err := checkoutReviewTree(setupCtx, worktree, plan.SealedCommit); err != nil {
		return finish(ReviewRunFailed, "review worktree checkout failed: "+err.Error())
	}

	// The gitlinks the checkout materializes, and so the ones its
	// verification requires, are the same entries: at a batch head an entry
	// that differs from the checkout is neither (batch review round 3 of
	// pose-review-dispatch-materializes-sealed-gitlinks, F1).
	material := plan.materialBundle(s.root)
	submodules := map[string]bool{}
	for _, entry := range material.Payload.Subject.Entries {
		if entry.Class == "submodule" {
			submodules[reviewBundleEntryPath(entry)] = true
		}
	}
	if len(submodules) > 0 && !ownership.committedKnown {
		return finish(ReviewRunFailed, "sealed gitlink setup failed: the checked-out tree's size is unknown")
	}
	committedWorktreeBytes := ownership.committedBytes
	gitlinks := reviewGitlinkSetup{
		ctx: setupCtx, cancel: stopSetup, hooks: hooks,
		metadata:          filepath.Join(tmp, reviewGitlinkMetadataDir),
		maxCommittedBytes: gitSnapshotCeilingBytes - committedWorktreeBytes,
		// The cleanup's entry bound, less the checkout and a margin for
		// what Git writes beside the tree (batch review F4).
		maxEntries:         reviewCleanupMaxEntries - ownership.committedEntries - 1024,
		metadataMaxEntries: reviewCleanupMaxEntries,
	}
	gitlinkErr := gitlinks.materialize(s.root, worktree, plan.SealedCommit, material.Payload.Subject.Entries)
	ownership.inventoryBytes = gitSnapshotBudget(committedWorktreeBytes + gitlinks.committedBytes)
	ownership.gitlinkMetadata = gitlinks.metadataOwned
	ownership.gitlinkMetadataBytes = gitSnapshotBudget(gitlinks.committedBytes + gitlinks.metadataBytes)
	if gitlinkErr != nil {
		terminationFailed = gitlinks.terminationFailure
		safety.ExecutionCause = executionCause(setupCtx)
		if gitlinks.captureOverflow {
			safety.ExecutionCause = "setup-capture-limit"
		}
		return finish(ReviewRunFailed, "sealed gitlink setup failed: "+gitlinkErr.Error())
	}
	storesBefore, err := gitlinks.administration(setupCtx)
	if err != nil {
		return finish(ReviewRunFailed, "private gitlink stores unreadable: "+err.Error())
	}
	duringSealedCheckoutVerification(stopSetup)
	// The checkout's verification is setup too: the clock stops after it,
	// and an expired setup never launches the adapter (batch round 14 of
	// pose-review-dispatch-materializes-sealed-gitlinks, N3).
	if prepared, err := s.checkout(worktree, plan.Brief.Scope); err != nil {
		return finish(ReviewRunFailed, "sealed checkout inputs unavailable: "+err.Error())
	} else if blockers := checkoutBlockers(prepared.Blockers); len(blockers) > 0 {
		return finish(ReviewRunFailed, fmt.Sprintf("sealed checkout blocked: %v", blockers))
	} else if differing := sealedInputsThatDiffer(material, prepared, worktree); len(differing) > 0 {
		// The subject is compared without the entries the batch moved
		// past, as the trees are: the checkout shows those at the batch
		// head (batch round 41, relocation-journal preflight).
		return finish(ReviewRunFailed, fmt.Sprintf("sealed checkout inputs differ: %v", differing))
	}
	if err := verifyDispatchWorktreeForContext(setupCtx, worktree, plan.SealedCommit, submodules); err != nil {
		return finish(ReviewRunFailed, setupFailure(setupCtx, safety, err))
	}
	if err := verifyBundleMaterializationContext(setupCtx, worktree, material); err != nil {
		return finish(ReviewRunFailed, setupFailure(setupCtx, safety, err))
	}
	// A setup whose clock ended during the verification takes no baseline:
	// the work past the deadline stops at the next stage, not only before
	// the launch (batch round 27, GL15-SetupClock).
	if setupCtx.Err() != nil {
		safety.ExecutionCause = executionCause(setupCtx)
		return finish(ReviewRunFailed, "sealed checkout setup ended (its time bound or a cancellation) before the baseline snapshot")
	}
	// The baseline snapshot is part of the setup: the deadline checked below
	// covers it, so the adapter never starts past the setup budget (batch
	// round 15, gitlinks N3).
	duringBaselineSnapshot(stopSetup)
	diskBefore, err := dispatchDiskSnapshotContext(setupCtx, worktree, gitlinks.committedBytes)
	if err != nil {
		return finish(ReviewRunFailed, setupFailure(setupCtx, safety, err))
	}
	if setupCtx.Err() != nil {
		safety.ExecutionCause = executionCause(setupCtx)
		return finish(ReviewRunFailed, "sealed checkout setup ended (its time bound or a cancellation) before the private stores were read")
	}
	storesReady, err := gitlinks.administration(setupCtx)
	if err != nil {
		return finish(ReviewRunFailed, "private gitlink stores unreadable: "+err.Error())
	}
	if !reflect.DeepEqual(storesReady, storesBefore) {
		return finish(ReviewRunFailed, "private gitlink administration changed during setup")
	}
	if setupCtx.Err() != nil {
		safety.ExecutionCause = executionCause(setupCtx)
		return finish(ReviewRunFailed, "sealed checkout setup ended (its time bound or a cancellation) before the reviewer started")
	}
	stopSetup()
	if plan.Purpose == DelegationPurposeReview && plan.Config.Events == DelegationEventsClaudeStreamJSON {
		policy, _, found, err := (DelegationSettings{Root: s.root}).LoadDelegationPolicy()
		if err != nil {
			return finish(ReviewRunFailed, "review staging policy unavailable")
		}
		if found && policy.Agents[plan.Adapter].ReviewProfile != nil {
			if err := prepareClaudeReviewStaging(runtimeRoot, plan.Bundle.Payload.Plan.Components); err != nil {
				return finish(ReviewRunFailed, "review staging directories unavailable")
			}
		}
	}
	// storesChanged is checked before any Git runs over the checkout after
	// the adapter (batch round 15, gitlinks N1).
	storesChanged := func() bool {
		after, err := gitlinks.administration(context.Background())
		return err != nil || !reflect.DeepEqual(storesBefore, after)
	}

	rawTree, err := json.Marshal(diskBefore)
	if err != nil {
		return finish(ReviewRunFailed, err.Error())
	}
	if plan.predecessor != nil && (!plan.handoff || plan.predecessor.TreeDigest != "") && digestBytes(rawTree) != plan.predecessor.TreeDigest {
		return finish(ReviewRunFailed, "recreated worktree tree digest differs")
	}
	run.TreeDigest = digestBytes(rawTree)
	outputFile := filepath.Join(tmp, "output.txt")
	command := plan.Config.Command
	if plan.predecessor != nil && !plan.handoff || plan.thread.continued() {
		command = plan.Config.Resume.Command
	}
	argv := ReviewerArgv(command, outputFile, plan.session, plan.Effort, plan.Config.Effort)
	timeout := time.Duration(safety.TimeoutMS) * time.Millisecond
	execPath := argv[0]
	if run.Provenance != nil {
		copy := *run.Provenance
		run.Provenance = &copy
		selected, resolved, err := provenanceExecutableSelection(argv[0], worktree)
		if err != nil {
			return finish(ReviewRunFailed, "provenance executable could not be resolved")
		}
		digest, err := reviewExecutableDigest(resolved)
		if err != nil {
			return finish(ReviewRunFailed, err.Error())
		}
		run.Provenance.ExecutableDigest = digest
		execPath = selected
		raw, _ := json.Marshal(argv)
		run.Provenance.ArgvDigest = digestBytes(raw)
	}
	if plan.processTimeout > 0 {
		started, err := time.Parse(time.RFC3339Nano, run.StartedAt)
		if err != nil {
			return finish(ReviewRunFailed, "invalid execution start")
		}
		setup := now().Sub(started)
		remaining := plan.processTimeout - setup
		if setup < 0 || remaining <= 0 {
			return finish(ReviewRunFailed, "accumulated wall-clock budget spent before adapter launch")
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := engineEffects().NewProcessContext(ctx, execPath, argv[1:]...)
	cmd.Args[0] = argv[0]
	// The adapter runs under the review run shim, which ends what the run
	// leaves in its subtree (review_shim.go).
	useShim := false
	var shimRead, shimWrite, gateRead, gateWrite *os.File
	if ReviewShimAvailable && runtime.GOOS == "linux" && cmd.Err == nil {
		// The adapter's path as resolved here, in the dispatcher's PATH. A
		// shim that cannot be set up fails the run: it never falls back to
		// the weaker environment search (review round 11, N1).
		self, err := os.Executable()
		if err != nil {
			return finish(ReviewRunFailed, "the review run shim could not be set up: "+err.Error())
		}
		r, w, err := os.Pipe()
		if err != nil {
			return finish(ReviewRunFailed, "the review run shim could not be set up: "+err.Error())
		}
		gr, gw, err := os.Pipe()
		if err != nil {
			r.Close()
			w.Close()
			return finish(ReviewRunFailed, "the review run shim could not be set up: "+err.Error())
		}
		useShim, shimRead, shimWrite, gateRead, gateWrite = true, r, w, gr, gw
		cmd = engineEffects().NewProcessContext(ctx, self, append([]string{ReviewShimArg, cmd.Path}, argv...)...)
		cmd.ExtraFiles = []*os.File{w, gr}
	}
	// A setup that fails before the reviewer starts closes the shim's
	// pipes, not the garbage collector (batch round 43, runs N185).
	unpipe := func() {
		for _, f := range []*os.File{shimRead, shimWrite, gateRead, gateWrite} {
			if f != nil {
				_ = f.Close()
			}
		}
	}
	cmd.Dir = worktree
	cmd.Stdin = strings.NewReader(plan.Brief.Text)
	env, secrets, err := reviewAdapterEnvironment(plan.Config, tmp, plan.Brief.Text, plan.notes)
	if err != nil {
		run.BriefNotes = ""
		unpipe()
		return finish(ReviewRunFailed, err.Error())
	}
	unset := []string{}
	if policy, _, found, perr := (DelegationSettings{Root: s.root}).LoadDelegationPolicy(); perr == nil && found {
		unset = policy.EnvUnset
	}
	env, run.EnvRemoved = withoutParentSession(env, unset)
	// The batch's children directory is the dispatch's, not the
	// reviewer's: a command the reviewer runs records nothing there. The
	// shim alone is told where to confirm its cleanup (batch round 35,
	// runs Proof10).
	batchDir := os.Getenv(BatchChildrenDirEnv)
	kept := env[:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, BatchChildrenDirEnv+"=") {
			kept = append(kept, kv)
		}
	}
	env = kept
	// The reviewer works in a sealed checkout: diagnostics it runs must not
	// publish derived records into it (SealedCheckoutEnv).
	env = append(env, SealedCheckoutEnv+"="+worktree)
	if useShim {
		env = append(env, ReviewShimReportEnv+"="+fmt.Sprint(os.Getpid()), ReviewShimGateEnv+"=4")
		if batchDir != "" {
			env = append(env, ReviewShimCleanupDirEnv+"="+batchDir)
		}
	}
	// The reviewer checks its draft against the sealed bundle and the round
	// before it finishes (spec pose-review-readiness-before-seal R3), as the
	// brief tells it to. A check that cannot be set up stops the run before
	// the reviewer starts, so no round is spent without it (batch round 15,
	// continuation DraftCheckerSetupLoss).
	if plan.Purpose == DelegationPurposeReview {
		checkEnv, err := reviewDraftCheckEnv(func() (string, error) {
			draftCtx, err := reviewDraftContextBriefed(s.round, plan.Bundle, plan.Brief.round)
			if err != nil {
				return "", err
			}
			return writeReviewDraftContext(tmp, draftCtx)
		}, os.Executable)
		if err != nil {
			unpipe()
			return finish(ReviewRunFailed, "the reviewer's draft check could not be set up, and the reviewer was not started: "+err.Error())
		}
		env = append(env, checkEnv...)
	}
	cmd.Env = env
	combined := core.NewBoundedCapture(safety.StreamBytes, cancel)
	cmd.Stdout, cmd.Stderr = combined, combined
	// pose delegate watch follows the normalized, redacted events as they come
	// (spec pose-delegated-review-completion-signal R9); the file goes when
	// the record is published.
	sessionPattern := ""
	if plan.Config.Session != nil {
		sessionPattern = plan.Config.Session.Pattern
	}
	if live := startDelegationLive(s.root, run.AttemptID, plan.Config.Events, secrets, sessionPattern, plan.session, safety.StreamBytes); live != nil {
		tee := io.MultiWriter(combined, live)
		cmd.Stdout, cmd.Stderr = tee, tee
		defer func() { _ = os.Remove(delegationLivePath(s.root, run.AttemptID)) }()
		defer live.Close()
	}
	// Adapters such as `codex exec` and `claude -p` start children; killing
	// only the parent left a child holding stdout, so the timeout never fired
	// (found in review). The run gets its own process group, the whole group
	// is killed on timeout and after the run, and pipes are released at most
	// a few seconds after the kill.
	opaqueBaseline := reviewOpaqueProcessBaseline()
	// Orphans of the run are reparented to this process, so one that left
	// the group and cleared its environment is still found (review round 6, N2).
	isolateProcessGroup(cmd)
	cmd.WaitDelay = AdapterPipeGrace
	var shimReport []byte
	shimReportDone := make(chan struct{})
	if useShim {
		// A timeout asks the shim to end the run's subtree first; the group
		// kill after Wait remains the backstop (review round 8, N3).
		cmd.Cancel = stopReviewShim(cmd)
		cmd.WaitDelay = AdapterPipeGrace + reviewReapWait
		go func() {
			defer close(shimReportDone)
			shimReport, _ = io.ReadAll(io.LimitReader(shimRead, 64<<10))
			// Whatever exceeds the bound is drained, so the shim never blocks.
			_, _ = io.Copy(io.Discard, shimRead)
		}()
	} else {
		close(shimReportDone)
	}
	var runErr error
	var termination reviewTermination
	// admit registers the started run with the batch running this
	// dispatch, then opens the shim's gate; a run that cannot be registered
	// is not admitted: the gate closes unopened and the run fails (batch
	// round 33, runs N1).
	admit := func() (func(), error) {
		if gateRead != nil {
			_ = gateRead.Close()
		}
		release, err := holdBatchReviewProcess(cmd, useShim)
		if gateWrite != nil {
			if err == nil {
				if _, werr := gateWrite.Write([]byte{1}); werr != nil {
					err = fmt.Errorf("the review run shim could not be started: %w", werr)
				}
			}
			_ = gateWrite.Close()
		}
		if err != nil {
			release()
			_ = termination.observe(cmd, func() error { return killProcessGroup(cmd) })
			return func() {}, err
		}
		return release, nil
	}
	prepareReviewProcessTree(cmd)
	if !useShim {
		termination.watch(cmd)
	}
	if run.Provenance == nil {
		if runErr = engineEffects().Start(cmd); runErr == nil {
			if runErr = attachReviewProcessTree(cmd); runErr == nil {
				release, aerr := admit()
				runErr = engineEffects().Wait(cmd)
				release()
				if aerr != nil {
					runErr = aerr
				}
			} else {
				_ = engineEffects().Wait(cmd)
			}
		} else if gateWrite != nil {
			_ = gateRead.Close()
			_ = gateWrite.Close()
		}
	} else {
		digest, n, complete, started, err := runProvenanceCommand(cmd, plan.Brief.Text, admit)
		if gateWrite != nil && !started {
			_ = gateRead.Close()
			_ = gateWrite.Close()
		}
		runErr = err
		run.Provenance.WireDigest, run.Provenance.WireBytes, run.Provenance.WireComplete = digest, n, complete
		if started {
			run.Provenance.ExecutionState = "started"
		}
	}
	if useShim && safety != nil {
		// With the shim the run's leftovers are its subtree, not an
		// environment match (review round 9, N1).
		for i, limit := range safety.Limitations {
			if strings.HasPrefix(limit, "no memory/CPU quota;") {
				safety.Limitations[i] = "no memory/CPU quota; the review run shim ends every process left in the run's subtree, including one in its own session"
			}
		}
	}
	if useShim {
		_ = shimWrite.Close()
		<-shimReportDone
		_ = shimRead.Close()
	}
	terminationErr = termination.finish(cmd)
	if terminationErr != nil && safety != nil {
		safety.Limitations = append(safety.Limitations, "process group termination or runtime release could not be verified")
	}
	if note := termination.description(); safety != nil && note != "" {
		safety.Limitations = append(safety.Limitations, note)
	}
	// Outside the group, a copied checkout marker cannot prove ownership.
	// The shim instead has a subtree by construction.
	var reaped []string
	shimMore := 0
	var opaque int
	var reapErr error
	if !useShim {
		reaped, opaque, reapErr = reapSealedCheckoutProcesses(worktree, opaqueBaseline)
		if reapErr != nil {
			terminationErr = errors.Join(terminationErr, reapErr)
			if safety != nil {
				safety.Limitations = append(safety.Limitations, "sealed checkout process inventory: "+reapErr.Error())
			}
		}
	}
	if useShim && cmd.ProcessState != nil {
		if report, err := parseReviewShimReport(shimReport); err != nil {
			terminationErr = errors.Join(terminationErr, err)
			if safety != nil {
				safety.Limitations = append(safety.Limitations, "the review run shim supplied no valid termination report")
			}
		} else {
			for _, pid := range report.Ended {
				reaped = append(reaped, pid+" (orphaned)")
			}
			if more := report.EndedTotal - len(report.Ended); more > 0 {
				// Counted from the total, not from the listed pids (review
				// round 12, N3).
				shimMore = more
			}
			if report.Error != "" {
				terminationErr = errors.Join(terminationErr, errors.New(report.Error))
				// The shim's own words go into the record, not only the
				// generic failure (review round 10, N3).
				if safety != nil {
					safety.Limitations = append(safety.Limitations, "the review run shim could not end the whole subtree: "+report.Error)
				}
			}
		}
	}
	if endedCount := len(reaped) + shimMore; endedCount > 0 && safety != nil {
		listed := strings.Join(reaped, ", ")
		if shimMore > 0 {
			listed += fmt.Sprintf(" and %d more (orphaned)", shimMore)
		}
		safety.Limitations = append(safety.Limitations, "ended "+fmt.Sprint(endedCount)+" process(es) the run left running: "+listed)
	}
	if opaque > 0 && reapErr == nil && safety != nil {
		safety.Limitations = append(safety.Limitations, fmt.Sprint(opaque)+" process(es) of this user that existed before the run could not be inspected for its environment entry")
	}
	terminationFailed = terminationErr != nil
	// The adapter exited and a child it left still held the output when
	// WaitDelay expired: the run finished, its leftover is killed above, and
	// the exit status decides (found in review).
	if errors.Is(runErr, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		runErr = nil
	}
	transcript, overflow := combined.Result()
	safety.CaptureComplete = !overflow
	if cmd.ProcessState != nil {
		run.ExitCode = cmd.ProcessState.ExitCode()
	}
	raw, outputErr := readReviewAdapterOutput(runtimeRoot, safety.OutputBytes)
	if outputErr != nil && !errors.Is(outputErr, os.ErrNotExist) {
		safety.CaptureComplete = false
	}
	if final, selected := selectReviewAnswer(&run, raw, outputErr, plan.Config.Events, transcript, safety.OutputBytes); selected {
	} else if strings.TrimSpace(final) == "" && !overflow && plan.Config.Events != "" && plan.Config.Events != DelegationEventsPlain && plan.Config.Resume != nil && len(plan.Config.Resume.Command) > 0 && outputFileIsNoAnswer(raw, outputErr) {
		// An output file that is empty or only whitespace is no answer, as
		// a missing one is (batch round 28, N54).
		// A structured stream captured whole that names no final message:
		// the reviewer ended its turn without answering. Nothing of the
		// stream is kept as its output, and the capture is complete; the
		// classifier resumes the session asking for the final message
		// (batch round 23, no-final).
		run.Output = ""
		if run.Provenance != nil {
			run.Provenance.OutputComplete = false
			run.Provenance.OutputSource = "none"
		}
	} else {
		run.Output = tail(string(transcript), 20000)
		if len(transcript) > 20000 || int64(len(transcript)) > safety.OutputBytes {
			safety.CaptureComplete = false
		}
		if run.Provenance != nil {
			run.Provenance.OutputComplete = len(transcript) > 0 && len(transcript) <= 20000
			run.Provenance.OutputSource = "transcript-tail"
		}
	}
	if run.Provenance != nil {
		run.Provenance.RawTranscriptDigest = digestBytes(transcript)
		run.Provenance.RawOutputDigest = digestBytes([]byte(run.Output))
	}
	if runErr != nil && cmd.ProcessState == nil {
		run.Output, transcript = "", nil
		if run.Provenance != nil {
			run.Provenance.OutputComplete = false
		}
		return finish(ReviewRunFailed, "reviewer command could not start")
	}
	// Raw provenance hashes above precede redaction; only complete, bounded
	// redacted channels can be retained. Partial boundaries can expose a secret.
	safety.ExecutionCause = executionCause(ctx)
	if !utf8.ValidString(run.Output) || terminationErr != nil {
		safety.CaptureComplete = false
	}
	if !safety.CaptureComplete {
		transcript = nil
		run.Output = ""
		if run.Provenance != nil {
			run.Provenance.OutputComplete = false
		}
		if terminationErr != nil {
			return finish(ReviewRunFailed, "process group termination failed; descendants may remain")
		}
		safety.ExecutionCause = "capture-incomplete"
		return finish(ReviewRunFailed, "adapter capture incomplete: stream/output limit or unsafe output file")
	}
	captureStage := "session/interrupt recognition"
	status, failure, captureErr := classifyReviewInterruption(s.root, &run, plan, transcript, runErr, ctx.Err())
	if captureErr == nil {
		var redactErr error
		raw := transcript
		captureStage = "stdout"
		transcript, redactErr = redactReviewCapture(transcript, secrets, run.sessionForRedaction, safety.StreamBytes)
		var output []byte
		if redactErr == nil {
			captureStage = "final output"
			output, redactErr = redactReviewCapture([]byte(run.Output), secrets, run.sessionForRedaction, safety.OutputBytes)
		}
		run.Output = string(output)
		if redactErr == nil && run.Events != "" {
			captureStage = "normalized events"
			// Events are parsed from the decoded stream, where a JSON escape no longer
			// hides a value: each text is redacted again after decoding.
			run.eventsBytes, redactErr = redactedDelegationEvents(run.Events, raw, run.Output, secrets, run.sessionForRedaction)
		}
		if redactErr != nil {
			captureErr = redactErr
		}
	}
	if captureErr != nil {
		run.Output, transcript = "", nil
		safety.CaptureComplete = false
		safety.ExecutionCause = "capture-incomplete"
		if run.Provenance != nil {
			run.Provenance.OutputComplete = false
		}
		return finish(ReviewRunFailed, "adapter capture failed; unredacted output withheld; "+delegationCaptureFailure(run.Adapter, run.Events, captureStage, captureErr))
	}
	run.sessionForRedaction = ""

	if status != "" {
		// Partial drafts are evidence only after the same containment checks.
		after, err := dispatchDiskSnapshot(worktree, gitlinks.committedBytes)
		if err != nil || !reflect.DeepEqual(diskBefore, after) || storesChanged() {
			return finish(ReviewRunFailed, "interrupted adapter changed or obscured the sealed worktree")
		}
		if err := verifyDispatchWorktreeFor(worktree, plan.SealedCommit, submodules); err != nil {
			return finish(ReviewRunFailed, err.Error())
		}
		if err := s.origin(plan); err != nil {
			return finish(ReviewRunFailed, "origin changed during interruption: "+err.Error())
		}
		if status == ReviewRunInterrupted {
			run.PartialDigest = digestBytes([]byte(run.Output))
		}
		return finish(status, failure)
	}
	diskAfter, err := dispatchDiskSnapshot(worktree, gitlinks.committedBytes)
	if err != nil {
		return finish(ReviewRunFailed, err.Error())
	}
	if !reflect.DeepEqual(diskBefore, diskAfter) {
		changed := []string{}
		for path, digest := range diskBefore {
			if diskAfter[path] != digest {
				changed = append(changed, path)
			}
		}
		for path := range diskAfter {
			if _, exists := diskBefore[path]; !exists {
				changed = append(changed, path)
			}
		}
		sort.Strings(changed)
		return finish(ReviewRunFailed, fmt.Sprintf("the run changed files in the sealed worktree (including ignored materialization): %q", changed))
	}
	if storesChanged() {
		return finish(ReviewRunFailed, "the run changed the configuration of a private gitlink store; the checkout is not verified with it")
	}
	if err := verifyDispatchWorktreeFor(worktree, plan.SealedCommit, submodules); err != nil {
		return finish(ReviewRunFailed, err.Error())
	}
	if err := s.origin(plan); err != nil {
		return finish(ReviewRunFailed, "origin or policy changed: "+err.Error())
	}

	events := run.eventsBytes
	if run.Kind == ReviewBriefKindReview {
		// The round and the draft's account of it are judged when the run
		// completes, against the rounds before it (R1, R4).
		round, err := s.round(plan.Bundle)
		if err != nil {
			return finish(ReviewRunFailed, "the round of the bundle cannot be derived: "+err.Error())
		}
		// A run is judged against the rounds its brief stated (spec
		// pose-run-verification-pins-brief-inputs D1; review round 1, N4).
		judged, problems := briefedRoundDraft(round, plan.Brief.round, run.Output)
		run.Round, run.DraftProblems = judged.Number, problems
	}
	published, err := finish(ReviewRunCompleted, "")
	if err != nil {
		return published, err
	}
	if why := s.origin(plan); why != nil {
		late := published
		late.RunID, late.Path, late.TranscriptDigest, late.TranscriptPath = "", "", "", ""
		late.Status, late.Failure, late.Supersedes = ReviewRunFailed, why.Error(), published.RunID
		late.eventsBytes = events
		late.EndedAt = now().UTC().Format(time.RFC3339Nano)
		return s.record(late, transcript)
	}
	return published, nil
}

// Materialize only empty vendor staging directories in the disposable checkout,
// before its integrity snapshot. Files created there remain visible as mutations.
// The source repository and the legacy read profile are untouched.
func prepareClaudeReviewStaging(runtime *os.Root, components []ReviewPlanComponent) error {
	root, err := runtime.OpenRoot("worktree")
	if err != nil {
		return err
	}
	defer root.Close()
	paths := []string{"."}
	for _, component := range components {
		if !filepath.IsLocal(component.Path) {
			return fmt.Errorf("review staging component is not confined")
		}
		paths = append(paths, component.Path)
	}
	for _, path := range paths {
		if err := root.MkdirAll(filepath.Join(path, ".claude", ".cc-writes"), 0o700); err != nil {
			return err
		}
	}
	return nil
}

// The adapter has no authenticated producer/output declaration. Until such a
// declaration exists, a directory name cannot authorize regenerated evidence.
func verifyDispatchWorktree(root, commit string) error {
	return verifyDispatchWorktreeFor(root, commit, nil)
}
func verifyDispatchWorktreeFor(root, commit string, submodules map[string]bool) error {
	return verifyDispatchWorktreeForContext(context.Background(), root, commit, submodules)
}

func verifyDispatchWorktreeForContext(ctx context.Context, root, commit string, submodules map[string]bool) error {
	head, err := snapshotGitContext(ctx, root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(head)) != commit {
		return fmt.Errorf("the run moved the worktree off the sealed commit")
	}
	paths, err := WorktreeDivergenceForContext(ctx, root, commit, nil, func(p string) bool { return submodules == nil || submodules[p] })
	if err != nil {
		return err
	}

	if len(paths) > 0 {
		return fmt.Errorf("the run changed files in the sealed worktree: %q", paths)
	}
	return nil
}

func (s dispatchOrigin) checkDispatchOrigin(plan DispatchPlan) error {
	// Every origin verification reads objects: the no-fetch prerequisite is
	// part of each, not only of the one after the agent (batch review round
	// 9, origin-rechecks-without-guard).
	if err := RequireGitNeverFetches(); err != nil {
		return err
	}
	origin, err := dispatchWorktreeIdentity(s.root)
	if err != nil {
		return err
	}
	if plan.OriginWorktree == "" || origin != plan.OriginWorktree {
		return fmt.Errorf("dispatch origin conflict: worktree identity changed")
	}
	if _, err := dispatchRegularInputPath(s.root, InstanceRel(s.root, activeDelegationPolicyPath(s.root))); err != nil {
		return err
	}
	policy, found, err := s.loadReviewersPolicyFor(plan.Brief.Kind)
	if err != nil {
		return fmt.Errorf("dispatch adapter policy unavailable: %w", err)
	}
	if !found || !reflect.DeepEqual(policy.Adapters[plan.Adapter], plan.Config) {
		return fmt.Errorf("dispatch origin stale: reviewer adapter policy changed")
	}
	if !runCheckoutMatches(s.root, plan.Bundle, plan.SealedCommit, plan.checkoutBasis) || plan.Brief.BundleID != plan.Bundle.BundleID || plan.Brief.BundleDigest != plan.Bundle.BundleDigest {
		return fmt.Errorf("dispatch input conflict: plan does not identify its sealed bundle")
	}
	// A handoff brief is the generated brief followed by its section; the
	// generated part keeps its own digest (spec pose-delegation-handoff R4).
	text := plan.Brief.Text
	if plan.handoff {
		generated, ok := strings.CutSuffix(text, plan.handoffSection)
		if !ok || plan.handoffSection == "" {
			return fmt.Errorf("dispatch input conflict: handoff section changed")
		}
		text = generated
	}
	if plan.groupSection != "" {
		generated, ok := strings.CutSuffix(text, plan.groupSection)
		if !ok {
			return fmt.Errorf("dispatch input conflict: review group section changed")
		}
		text = generated
	}
	if plan.nudge != "" {
		generated, ok := strings.CutPrefix(text, plan.nudge)
		if !ok {
			return fmt.Errorf("dispatch input conflict: the nudge changed")
		}
		text = generated
	}
	if plan.batchSection != "" {
		generated, ok := strings.CutSuffix(text, plan.batchSection)
		if !ok || plan.batchSection != reviewBatchSection(plan.checkoutBasis, plan.SealedCommit, plan.batchCommits, plan.batchTouched, plan.batchRange) {
			return fmt.Errorf("dispatch input conflict: batch head section changed")
		}
		text = generated
	}
	body, ok := strings.CutSuffix(text, "\n<!-- brief-digest: "+plan.Brief.Digest+" -->\n")
	if !ok || digestBytes([]byte(body)) != plan.Brief.Digest {
		return fmt.Errorf("dispatch input conflict: brief digest changed")
	}
	if _, err := snapshotGit(s.root, "rev-parse", "--verify", "HEAD"); err != nil {
		return err
	}
	if _, err := gitChangedPaths(s.root); err != nil {
		return err
	}
	digest, err := reviewBundlePayloadDigest(plan.Bundle.Payload)
	if err != nil || digest != plan.Bundle.BundleDigest {
		return fmt.Errorf("dispatch input conflict: bundle payload no longer matches its sealed digest")
	}
	// Inspect types and bytes before a freshness reader can follow an input.
	if err := verifyBundleMaterialization(s.root, plan.materialBundle(s.root)); err != nil {
		return err
	}
	if mismatch := sourceMaterializationDiffers(s.root, plan.SealedCommit, materialEntriesFor(s.root, plan.Bundle, plan.SealedCommit, plan.checkoutBasis, plan.batchTouched)); mismatch != "" {
		return fmt.Errorf("source materialization differs: %s", mismatch)
	}
	if reason := s.dispatchNoLongerGoverns(plan); reason != "" {
		return fmt.Errorf("%s", reason)
	}

	return nil
}

func dispatchWorktreeIdentity(root string) (string, error) {
	return dispatchWorktreeIdentityContext(context.Background(), root)
}

func dispatchWorktreeIdentityContext(ctx context.Context, root string) (string, error) {
	top, err := snapshotGitContext(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	topPath, err := filepath.EvalSymlinks(strings.TrimSpace(string(top)))
	if err != nil || abs != topPath {
		return "", fmt.Errorf("dispatch origin conflict: Git selected a different worktree")
	}
	dir, err := snapshotGitContext(ctx, root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return string(top) + "\x00" + string(dir), nil
}

func verifyBundleMaterialization(root string, bundle ReviewBundle) error {
	return verifyBundleMaterializationContext(context.Background(), root, bundle)
}

func verifyBundleMaterializationContext(ctx context.Context, root string, bundle ReviewBundle) error {
	for _, entry := range bundle.Payload.Subject.Entries {
		path := entry.Path
		if entry.NewPath != "" {
			path = entry.NewPath
		}
		if entry.Class == "submodule" {
			full, err := dispatchInputPath(root, path)
			if err != nil {
				return err
			}
			if _, err := dispatchWorktreeIdentityContext(ctx, full); err != nil {
				return err
			}
			head, err := snapshotGitContext(ctx, full, "rev-parse", "--verify", "HEAD")
			if err != nil {
				return err
			}
			if digestBytes([]byte(strings.TrimSpace(string(head)))) != entry.Digest {
				return fmt.Errorf("dispatch input conflict: submodule %q moved", path)
			}
			// The child's recursive check runs on the setup clock too
			// (batch round 28, GL16-N1).
			if err := verifyDispatchWorktreeForContext(ctx, full, strings.TrimSpace(string(head)), nil); err != nil {
				return err
			}
			continue
		}
		if entry.Action == "removed" {
			if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path))); !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("dispatch input conflict: removed path %q exists or is unreadable", path)
			}
			continue
		}
		if err := verifyDispatchInput(root, path, entry.Digest, true); err != nil {
			return err
		}
	}
	for _, input := range bundle.Payload.ConsumedInputs {
		switch input.Kind {
		case "governed-config", "review-profile", "rule":
			if err := verifyDispatchInput(root, input.Path, input.Digest, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// verifyBundleAtCommit checks that commit still holds every input the bundle
// sealed, with the sealed bytes: the persisted inputs of a review whose
// worktree files moved since.
func verifyBundleAtCommit(root string, bundle ReviewBundle, commit string) error {
	return verifyBundleAtCommitIn(NativeFiles(), root, bundle, commit)
}

func verifyBundleAtCommitIn(files Files, root string, bundle ReviewBundle, commit string) error {
	if !isGitRevision(commit) {
		return fmt.Errorf("the run names no sealed commit to verify its inputs at")
	}
	// Every read is bounded in bytes and time through the governed capture,
	// and an entry's presence is read from its tree listing, never inferred
	// from a failed read (batch round 28, Carry2Material and
	// Carry2ReadBudget).
	ctx, cancel := context.WithTimeout(context.Background(), approvalCarryHistoryTimeout)
	defer cancel()
	capture := func(limit int64, args ...string) ([]byte, error) {
		return CaptureGovernanceRawHistoryGitContextIn(files, ctx, root, "review-inputs-at-commit", limit, args...)
	}
	treeEntry := func(path string) (string, string, error) {
		out, err := capture(1<<20, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", commit, "--", path)
		if err != nil {
			return "", "", &GitSnapshotError{"tree entry " + path + " at " + commit, err}
		}
		record := strings.TrimSuffix(string(out), "\x00")
		if record == "" {
			return "", "", nil
		}
		meta, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !ok || name != path || len(fields) != 3 {
			return "", "", &GitSnapshotError{"tree entry " + path + " at " + commit, fmt.Errorf("unexpected listing %q", record)}
		}
		return fields[1], fields[2], nil
	}
	blob := func(path string) ([]byte, error) {
		kind, _, err := treeEntry(path)
		if err != nil {
			return nil, err
		}
		if kind != "blob" {
			return nil, &GitSnapshotError{"input " + path + " at " + commit, fmt.Errorf("not a file there (%q)", kind)}
		}
		out, err := capture(256<<20, "cat-file", "blob", commit+":"+path)
		if err != nil {
			return nil, &GitSnapshotError{"input " + path + " at " + commit, err}
		}
		return out, nil
	}
	for _, entry := range bundle.Payload.Subject.Entries {
		path := entry.Path
		if entry.NewPath != "" {
			path = entry.NewPath
			// The old side of a rename is gone at the commit, as it was
			// when sealed. A rename names it in OldPath and leaves Path
			// empty, which is no pathspec (batch round 31, Rename).
			oldPath := entry.OldPath
			if oldPath == "" {
				oldPath = entry.Path
			}
			if oldPath != "" {
				if kind, _, err := treeEntry(oldPath); err != nil {
					return err
				} else if kind != "" {
					return fmt.Errorf("dispatch input conflict: renamed path %q still exists at %s", oldPath, commit)
				}
			}
		}
		switch {
		case entry.Class == "submodule":
			kind, oid, err := treeEntry(path)
			if err != nil {
				return err
			}
			if kind != "commit" || digestBytes([]byte(oid)) != entry.Digest {
				return fmt.Errorf("dispatch input conflict: submodule %q is not the one sealed at %s", path, commit)
			}
		case entry.Action == "removed":
			kind, _, err := treeEntry(path)
			if err != nil {
				return err
			}
			if kind != "" {
				return fmt.Errorf("dispatch input conflict: removed path %q exists at %s", path, commit)
			}
		default:
			raw, err := blob(path)
			if err != nil {
				return err
			}
			if digestBytes(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))) != entry.Digest {
				return fmt.Errorf("dispatch input conflict: sealed bytes changed for %q at %s", path, commit)
			}
		}
	}
	for _, input := range bundle.Payload.ConsumedInputs {
		switch input.Kind {
		case "governed-config", "review-profile", "rule":
			raw, err := blob(input.Path)
			if err != nil {
				return err
			}
			if digestBytes(raw) != input.Digest {
				return fmt.Errorf("dispatch input conflict: sealed bytes changed for %q at %s", input.Path, commit)
			}
		}
	}
	return nil
}

func dispatchInputPath(root, path string) (string, error) {
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return "", &GitSnapshotError{"root", err}
	}
	if path == "" || filepath.IsAbs(path) || filepath.ToSlash(filepath.Clean(path)) != path || path == ".." || strings.HasPrefix(path, "../") {
		return "", fmt.Errorf("dispatch input conflict: unsafe path %q", path)
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	for parent := full; parent != root; parent = filepath.Dir(parent) {
		info, err := os.Lstat(parent)
		if err != nil {
			return "", &GitSnapshotError{"input " + path, err}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("dispatch input conflict: symlink %q", path)
		}
	}
	return full, nil
}

func verifyDispatchInput(root, path, digest string, normalize bool) error {
	full, err := dispatchRegularInputPath(root, path)
	if err != nil {
		return err
	}
	file, err := os.Open(full)
	if err != nil {
		return &GitSnapshotError{"input " + path, err}
	}
	raw, readErr := readEvidencePayload(file, 256<<20, fmt.Errorf("input exceeds 256 MiB"))
	closeErr := file.Close()
	if readErr != nil {
		return &GitSnapshotError{"input " + path, readErr}
	}
	if closeErr != nil {
		return &GitSnapshotError{"input " + path, closeErr}
	}

	if normalize {
		raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	}
	if digest == "" || digestBytes(raw) != digest {
		return fmt.Errorf("dispatch input conflict: sealed bytes changed for %q", path)
	}
	return nil
}

func dispatchRegularInputPath(root, path string) (string, error) {
	full, err := dispatchInputPath(root, path)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return "", &GitSnapshotError{"input " + path, err}
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("dispatch input conflict: %q is not a regular file", path)
	}
	return full, nil
}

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

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// afterRunWitnessPublished runs between a run's witness and its record;
// tests use it to stop a recording there.
var afterRunWitnessPublished = func(ReviewRun) error { return nil }

// beforeAttemptPublished runs between the active marker and the reservation;
// tests use it to stop a dispatch there.
var beforeAttemptPublished = func(string, DelegatedReviewAttempt) {}

// identifiedReviewRun is run as recordReviewRun persists it, with its
// content identity: the same content always yields the same run id.
func identifiedReviewRun(run ReviewRun, transcript []byte) (ReviewRun, []byte) {
	// Identity covers only persisted content, never fields derived by a reader
	// or a previous write of a copied record.
	run.RunID, run.Path, run.TranscriptPath, run.SupersededBy = "", "", "", ""
	run.LedgerVersion = 1
	sum := sha256.Sum256(transcript)
	run.TranscriptDigest = "sha256:" + hex.EncodeToString(sum[:])
	var events []byte
	run.EventsDigest = ""
	if run.Events != "" {
		events = run.eventsBytes
		run.EventsDigest = digestBytes(events)
	}
	run.eventsBytes = nil // never part of the record or of a copy compared with it
	// The review group stays out of the identity: an engine that does not know
	// the field drops it when it reads the record and derives the same id; the
	// witness, over the record's bytes, still binds it (spec
	// pose-review-groups-share-a-session, review round 4).
	group := run.Group
	run.Group = ""
	identity, _ := json.Marshal(run)
	run.Group = group
	idSum := sha256.Sum256(identity)
	run.RunID = "rrn-" + hex.EncodeToString(idSum[:])[:16]
	return run, events
}

func (s RunWriter) recordReviewRun(run ReviewRun, transcript []byte) (ReviewRun, error) {
	run, events := identifiedReviewRun(run, transcript)
	// A run is kept where its bundle is (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	place, err := s.evidence.reviewRunPlaceFor(run.BundleID, run.RunID)
	if err != nil {
		return ReviewRun{}, err
	}
	dir, err := ensureReviewArtifactDirIn(s.files, s.root, place.Dir, true)
	if err != nil {
		return ReviewRun{}, err
	}
	run.TranscriptPath = place.Transcript
	pretty, err := json.MarshalIndent(run, "", "  ")
	if err != nil {
		return ReviewRun{}, err
	}
	pretty = append(pretty, '\n')
	if len(pretty) > reviewLedgerMaxBytes {
		return ReviewRun{}, fmt.Errorf("review run record exceeds %d-byte bound; nothing published", reviewLedgerMaxBytes)
	}
	if len(transcript) > reviewTranscriptMaxBytes {
		return ReviewRun{}, fmt.Errorf("review transcript exceeds %d-byte bound; nothing published", reviewTranscriptMaxBytes)
	}

	witness := reviewRunWitness{SchemaVersion: 1, RunID: run.RunID, BundleID: run.BundleID, Scope: run.Scope, RecordDigest: digestBytes(pretty), TranscriptDigest: run.TranscriptDigest}
	// A publication of identical bytes is accepted, so a recording interrupted
	// after the witness completes when the same content is recorded again
	// (spec pose-review-run-reaps-lingering-reviewer-processes, review round
	// 14, N5).
	if err := publishLedgerJSON(s.root, place.Witness, witness); err != nil {
		return ReviewRun{}, err
	}
	if err := afterRunWitnessPublished(run); err != nil {
		return ReviewRun{}, err
	}
	if run.Safety != nil && int64(len(pretty)+len(transcript)+len(events)) > run.Safety.RetainedBytes {
		return ReviewRun{}, fmt.Errorf("retained run exceeds containment byte budget; attempt remains incomplete")
	}
	if err := publishPrivateProof("review-transcript", filepath.Join(dir, path.Base(place.Transcript)), transcript); err != nil {
		return ReviewRun{}, err
	}
	if run.EventsDigest != "" {
		if err := publishDelegationEventsAt(filepath.Join(dir, path.Base(place.Events)), events); err != nil {
			return ReviewRun{}, err
		}
	}
	var inputs proofInputs
	if err := inputs.pin(NativeFiles(), filepath.Join(dir, path.Base(place.Transcript)), transcript); err != nil {
		return ReviewRun{}, err
	}
	if run.EventsDigest != "" {
		if err := inputs.pin(NativeFiles(), filepath.Join(dir, path.Base(place.Events)), events); err != nil {
			return ReviewRun{}, err
		}
	}
	if _, err := publishVerifiedOutput(NativeFiles(), "proof", "review-record", filepath.Join(dir, path.Base(place.Record)), pretty, 0600, inputs.bind(PublishExpectation{Mode: ExpectAbsent})); err != nil {
		return ReviewRun{}, err
	}
	run.Path = place.Record
	// The run's end is an activity event: interrupted (with its cause and
	// when the limit lifts) or concluded with its status (spec
	// pose-activity-events-journal R2).
	{
		kind := settingapi.ActivityRunConcluded
		payload := map[string]string{"run": run.RunID, "attempt": run.AttemptID, "bundle": run.BundleID, "status": run.Status, "adapter": run.Adapter, "scope": run.Scope}
		if run.Status == ReviewRunInterrupted {
			kind = settingapi.ActivityRunInterrupted
			if run.Interruption != nil {
				payload["cause"] = run.Interruption.Cause
				payload["release_at"] = run.Interruption.ResetAt
			}
		}
		emitActivity(s.activity, kind, activitySpecOf(run.Scope), payload, run.RunID)
	}
	return run, nil
}

// dispatchBundleAndPolicyHold is what of a dispatch's governance does not
// depend on the scope's current subject: the reviewed bundle is unchanged and
// the policy is the one the dispatch read.
func (s dispatchOrigin) dispatchBundleAndPolicyHold(plan DispatchPlan) string {
	current, err := s.loadBundle(plan.Bundle.BundleID)
	if err != nil {
		return "stale: the bundle the run reviewed can no longer be read: " + err.Error()
	}
	if current.BundleDigest != plan.Bundle.BundleDigest {
		return "stale: the bundle the run reviewed changed while it ran"
	}
	// The baseline is a digest of a policy that was read whole, and the policy must still
	// read whole and unchanged: a policy that cannot be read now is not an unchanged one.
	if !directoryDigestKnown(plan.PolicyDigest) {
		return "stale: the dispatch has no readable policy baseline (" + plan.PolicyDigest + ")"
	}
	if now := directoryDigestIn(s.files, InstancePath(s.root, "policy")); now != plan.PolicyDigest {
		// A run recorded before pose update converted reviewers.json keeps its
		// baseline while delegation.json is exactly that conversion (D7).
		if before, ok := migratedPolicyBaseline(s.root, s.files); !ok || before != plan.PolicyDigest {
			return "stale: the policy changed or can no longer be read whole while the run was going (" + now + ")"
		}
	}
	return ""
}

func (s dispatchOrigin) dispatchNoLongerGoverns(plan DispatchPlan) string {
	if why := s.dispatchBundleAndPolicyHold(plan); why != "" {
		return why
	}
	// Every sealed bundle of the scope must have been read: one that cannot be read may be
	// the one that superseded this.
	read, readErr := s.readReviewBundles(plan.Brief.Scope)
	if readErr != nil {
		return "stale: the bundles of the scope could not be read: " + readErr.Error()
	}
	if !read.Coverage.CompleteFor(plan.Brief.Scope) {
		return "stale: a sealed bundle of the scope could not be read, so the run cannot be tied to the one that governs it"
	}
	// The bundle governs while the inputs it sealed are the ones the repository has now:
	// the semantic digest of today's preparation, not the order of identifiers.
	prepared, prepErr := s.prepareReviewBundle(plan.Brief.Scope)
	if prepErr != nil {
		return "stale: the inputs of the scope could not be prepared again: " + prepErr.Error()
	}
	if !sealedBundleMatches(plan.Bundle, prepared) {
		return "stale: the bundle was superseded or its inputs changed while the run was going (the scope now prepares " + prepared.BundleDigest + ")"
	}
	// Equal content is not the governing bundle: a later seal may have replaced
	// the implementation identity this run was compared with.
	if governing := governingSealedBundle(read.Bundles, prepared); governing == nil || governing.BundleID != plan.Bundle.BundleID {
		return "stale: another sealed bundle of the same content now governs the scope (its implementation identity was sealed again)"
	}
	// An equal digest is not an eligible preparation: a preparation that carries blockers
	// (an unreadable Git status among them) did not read what it says it read.
	if len(prepared.Blockers) > 0 {
		return "stale: the scope cannot be prepared for review without blockers: " + strings.Join(prepared.Blockers, "; ")
	}
	// The digest of a file is its bytes; the mode the commit recorded is part of what was
	// sealed, and a status that is told to ignore modes cannot be the witness of it.
	// The revision of the source must be readable: an unreadable HEAD is not a HEAD that did not move.
	if hasGitMetadata(s.root) {
		if _, headErr := ReadGitHead(s.root); headErr != nil && !errors.Is(headErr, ErrGitUnavailable) {
			return "stale: the revision of the source could not be read: " + headErr.Error()
		}
	}
	if mismatch := sourceMaterializationDiffers(s.root, plan.SealedCommit, materialEntriesFor(s.root, plan.Bundle, plan.SealedCommit, plan.checkoutBasis, plan.batchTouched)); mismatch != "" {
		return "stale: the source file " + mismatch + " differs from what the sealed commit records"
	}
	return ""
}

// ReviewRunRecordStands says why the record of a completed run no longer stands, or "": the
// run completed with a safe record, no other run superseded it, the persisted record is the
// copy in hand, its transcript is intact and the bundle it names reads with the digest, scope
// and sealed commit it recorded. It asks nothing of the repository as it is now.
func (s ReviewRunReader) ReviewRunRecordStands(run ReviewRun) string {
	if why := reviewSafetyConflict(run); why != "" {
		return why
	}
	if run.Status != ReviewRunCompleted {
		return "the run is " + run.Status + ", not completed"
	}
	// Supersession is a property of the records: every record is read, and
	// only this run's own transcript is verified below, so a transcript lost
	// from another run does not unseat it (spec
	// pose-review-groups-share-a-session, review round 26).
	runs, lost, err := s.reviewRunRecords()
	if err != nil {
		return "the runs of the bundle could not be read: " + err.Error()
	}
	if len(lost) > 0 {
		return "a run record could not be read and may supersede this run: " + strings.Join(lost, ", ")
	}
	var persisted *ReviewRun
	for i, other := range runs {
		if other.Supersedes == run.RunID {
			return "the run was superseded by " + other.RunID
		}
		if other.RunID == run.RunID {
			persisted = &runs[i]
		}
	}
	// The copy in hand is not the run: the record is, and it must be there and say the same.
	if persisted == nil {
		return "the record of the run is not in the review runs"
	}
	a, b := *persisted, run
	a.Path, a.SupersededBy, b.Path, b.SupersededBy = "", "", "", ""
	if !reflect.DeepEqual(a, b) {
		return "the record of the run differs from the copy that is being consulted"
	}
	if why := s.transcripts.reviewRunTranscriptIntact(*persisted); why != "" {
		return why
	}
	bundle, err := s.evidence.LoadReviewBundle(run.BundleID)
	if err != nil {
		return "the bundle of the run can no longer be read: " + err.Error()
	}
	// The record says what it reviewed; what it says must be what the bundle is.
	if run.BundleDigest != bundle.BundleDigest || run.Scope != bundle.Payload.Scope.Ref || !runCheckoutMatches(s.root, bundle, run.SealedCommit, run.CheckoutBasis) {
		return "the run record does not describe the bundle it names (bundle digest, scope or sealed commit differ)"
	}
	return ""
}

// ReviewRunStillGoverns says why a run no longer governs its scope as the repository is now,
// or "": its record stands, Git answers, the persisted review inputs still materialize and the
// bundle it reviewed is still what the scope prepares.
func (s RunProvenance) ReviewRunStillGoverns(run ReviewRun) string {
	why, bundle := s.reviewRunGoverns(run, false)
	if why != "" {
		return why
	}
	return s.origin.dispatchNoLongerGoverns(DispatchPlan{Bundle: bundle, Brief: ReviewBrief{Scope: run.Scope}, SealedCommit: run.SealedCommit, checkoutBasis: run.CheckoutBasis, batchTouched: run.BatchTouched,
		PolicyDigest: run.PolicyDigest})
}

// reviewRunGoverns is the check of a run's governance apart from today's
// subject; carried, the persisted inputs are verified against the commit the
// run sealed, not the worktree, whose files other scopes' commits changed
// (batch round 27, RC-02).
func (s RunProvenance) reviewRunGoverns(run ReviewRun, carried bool) (string, ReviewBundle) {
	if why := s.runs.ReviewRunRecordStands(run); why != "" {
		return why, ReviewBundle{}
	}
	if _, err := dispatchWorktreeIdentity(s.origin.root); err != nil {
		return "origin Git identity unknown: " + err.Error(), ReviewBundle{}
	}
	if _, err := ReadGitHead(s.origin.root); err != nil {
		return "origin HEAD unknown: " + err.Error(), ReviewBundle{}
	}
	bundle, err := s.origin.loadBundle(run.BundleID)
	if err != nil {
		return "the bundle of the run can no longer be read: " + err.Error(), ReviewBundle{}
	}
	// The materialization below reads origin objects recursively: on a Git
	// that would fetch a missing object of a partial repository, it is not
	// run, as dispatch does not run it (batch round 15, gitlinks N2).
	if err := RequireGitNeverFetches(); err != nil {
		return "persisted review inputs cannot be checked without fetching: " + err.Error(), ReviewBundle{}
	}
	material := batchMaterialBundle(s.origin.root, bundle, run.SealedCommit, run.CheckoutBasis, run.BatchTouched)
	verify := verifyBundleMaterialization
	if carried {
		// The sealed commit's objects are the inputs; the live checkout is
		// still verified against current HEAD's records, so a local mode
		// change Git does not report (core.fileMode=false) is not hidden
		// behind the carry (batch round 30, C43). The reads go through the
		// store's operation capture (C46).
		verify = func(root string, b ReviewBundle) error {
			if err := verifyBundleAtCommitIn(s.origin.files, root, b, run.SealedCommit); err != nil {
				return err
			}
			head, err := ReadGitHead(root)
			if err != nil {
				return err
			}
			if mismatch := liveCheckoutDiffersFromHead(s.origin.files, root, head, b.Payload.Subject.Entries); mismatch != "" {
				return fmt.Errorf("the checkout differs from HEAD at %s", mismatch)
			}
			return nil
		}
	}
	if err := verify(s.origin.root, material); err != nil {
		return "persisted review inputs no longer materialize: " + err.Error(), ReviewBundle{}
	}
	return s.origin.dispatchBundleAndPolicyHold(DispatchPlan{Bundle: bundle, Brief: ReviewBrief{Scope: run.Scope}, SealedCommit: run.SealedCommit, checkoutBasis: run.CheckoutBasis, batchTouched: run.BatchTouched,
		PolicyDigest: run.PolicyDigest}), bundle
}

func validateReviewRunRecord(name string, run ReviewRun) error {
	if name != run.RunID+".json" {
		return fmt.Errorf("the file is not named after the run it holds")
	}
	if run.LedgerVersion != 0 && run.LedgerVersion != 1 {
		return fmt.Errorf("unknown ledger version %d", run.LedgerVersion)
	}
	if run.SchemaVersion != 1 {
		return fmt.Errorf("schema_version %d is not read by this engine", run.SchemaVersion)
	}
	switch run.Status {
	case ReviewRunCompleted, ReviewRunFailed, ReviewRunStale, ReviewRunInterrupted:
	default:
		return fmt.Errorf("status %q is not a state of a run", run.Status)
	}
	if err := validateContinuityRun(run); err != nil {
		return err
	}
	if run.BundleID == "" || run.Scope == "" {
		return fmt.Errorf("the bundle or scope is missing")
	}
	for _, at := range []string{run.StartedAt, run.EndedAt} {
		if _, err := time.Parse(time.RFC3339Nano, at); err != nil {
			return fmt.Errorf("an instant of the run is not RFC3339: %q", at)
		}
	}
	if run.TranscriptPath != filepath.ToSlash(filepath.Join(reviewRunsDir, run.RunID+".transcript")) {
		// A keyed run records the transcript in its own directory, derived
		// from its scope and bundle (spec pose-evidence-ledgers-keyed-by-scope R1).
		if keyed, err := keyedRunTranscriptRel(run.Scope, run.BundleID, run.RunID); err != nil || run.TranscriptPath != keyed {
			return fmt.Errorf("the transcript path is not the one the run is written with")
		}
	}
	unsealed := run
	unsealed.RunID, unsealed.TranscriptPath, unsealed.SupersededBy, unsealed.Path = "", "", "", ""
	// The group is outside the identity, as identifiedReviewRun derives it;
	// a grouped run recorded before that rule (2026-12-02/03) derived its id
	// with the group and is still accepted.
	derived := func(r ReviewRun) string {
		identity, _ := json.Marshal(r)
		sum := sha256.Sum256(identity)
		return "rrn-" + hex.EncodeToString(sum[:])[:16]
	}
	legacy := derived(unsealed)
	unsealed.Group = ""
	if run.RunID != derived(unsealed) && (run.Group == "" || run.RunID != legacy) {
		return fmt.Errorf("the identity of the run is not derived from its content")
	}
	return nil
}

const reviewTranscriptMaxBytes = 256 << 20

// outputFileIsNoAnswer reports an output file that holds no answer: missing,
// empty or only whitespace (batch round 28, N54).
func outputFileIsNoAnswer(raw []byte, err error) bool {
	return errors.Is(err, os.ErrNotExist) || (err == nil && len(bytes.TrimSpace(raw)) == 0)
}

// transcriptVerificationReads counts the transcripts read to verify, so a
// test can tell one read per object from one per consumer.
var transcriptVerificationReads atomic.Int64

func (s runTranscripts) reviewRunTranscriptIntact(run ReviewRun) string {
	// One verification per operation, whichever caller asks (scope
	// selection, a review round, provenance); each producer still observes
	// the transcript through its own files, so the final audit attributes a
	// change to it (spec R3; batch review round 5, transcript-verdict-bypass).
	// The verified content is reused across the operation's consumers, the
	// coordinator's sweep and standalone history included, while each
	// consumer observes the object through its own files: a verdict is
	// reused only for the object this consumer's stat names, so one charge
	// is one read (batch round 28, N901).
	target := run.TranscriptPath
	if moved, err := s.resolve(run.TranscriptPath); err == nil {
		target = moved
	}
	full := filepath.Join(s.root, filepath.FromSlash(target))
	observed, statErr := s.files.Lstat(full)
	ledger, _ := operationTranscriptBudget(s.files, s.inventory)
	key, identified := "", false
	if statErr == nil && ledger != nil {
		key, identified = transcriptObjectKey(full, observed)
	}
	if identified {
		if why, ok := ledger.verifiedAnswer(key, run.TranscriptDigest); ok {
			return why
		}
	}
	problem, err := viewScopedValue(s.files, "transcript\x00"+filepath.Clean(s.root)+"\x00"+run.TranscriptPath+"\x00"+run.TranscriptDigest, func() string {
		return s.checkReviewRunTranscript(run)
	})
	if err == nil && identified {
		// Recorded only when the object is still the one observed.
		if again, err := s.files.Lstat(full); err == nil {
			if now, ok := transcriptObjectKey(full, again); ok && now == key {
				ledger.recordVerified(key, run.TranscriptDigest, problem)
			}
		}
	}
	if err != nil {
		// A refused read is not an intact transcript (review N1).
		return "the transcript of the run cannot be inspected: " + err.Error()
	}
	return problem
}

// checkReviewRunTranscript reads a run's transcript and checks it against
// the digest the run names; it returns the problem, or "".
func (s runTranscripts) checkReviewRunTranscript(run ReviewRun) string {
	transcriptVerificationReads.Add(1)
	full := filepath.Join(s.root, filepath.FromSlash(run.TranscriptPath))
	files := s.files
	// A transcript moved by the engine is found through the relocation
	// journal; the run keeps the path it was sealed with (spec
	// pose-instance-relocation-journal).
	// The ADR's order, as the bundle reader follows it: the recorded path,
	// then the journal, then the layout spelling (batch review round 3,
	// journal-precedence).
	moved, rerr := s.resolve(run.TranscriptPath)
	switch {
	case rerr == nil:
		full = filepath.Join(s.root, filepath.FromSlash(moved))
	case !errors.Is(rerr, fs.ErrNotExist):
		// A conflicting, mismatched or malformed move is not a missing
		// transcript: say which (batch review, lost-diagnostic).
		return "the transcript of the run was relocated, and the move cannot be followed: " + boundedDiagnostic(rerr.Error())
	}
	var file fs.File
	// Through a governance read view over the disk, the view observes the
	// transcript's metadata, which its audit checks, and the bytes are
	// streamed into the digest from the disk without being retained: the
	// ledger's transcripts outgrow any retained-bytes budget, and their
	// content is bound by the digest the sealed run records (round 20: 405
	// MB of transcripts exceeded the 512 MiB read view budget).
	native := IsNativeFiles(files)
	var observed fs.FileInfo
	if u, ok := files.(interface{ UnderlyingFiles() Files }); !native && ok && IsNativeFiles(u.UnderlyingFiles()) {
		info, err := files.Lstat(full)
		if err != nil {
			return "the transcript of the run cannot be inspected: " + err.Error()
		}
		if !info.Mode().IsRegular() {
			return "the transcript of the run is not a regular file"
		}
		if info.Size() > reviewTranscriptMaxBytes {
			return "the transcript exceeds the 256 MiB verification bound"
		}
		native, observed = true, info
	}
	if native {
		// On the disk the transcript's directory is opened from the project
		// root without following a link, and the transcript is opened in it
		// without blocking, its type and size from the opened descriptor
		// (spec pose-instance-io-is-bound-to-the-checked-object R3).
		// The path the native filesystem would open: a layout-v1 spelling
		// is mapped as nativeFiles.Open maps it.
		rel, err := filepath.Rel(s.root, layoutPath(full))
		if err != nil {
			return "the transcript of the run cannot be inspected: " + err.Error()
		}
		dir, err := OpenInstanceDir(s.root, filepath.ToSlash(filepath.Dir(rel)), false)
		if err != nil {
			return "the transcript of the run cannot be inspected: " + err.Error()
		}
		opened, info, exists, err := OpenRegularIn(dir, filepath.Base(rel), reviewTranscriptMaxBytes)
		dir.Close()
		switch {
		case !exists:
			return "the transcript of the run cannot be inspected: " + fs.ErrNotExist.Error()
		case info != nil && !info.Mode().IsRegular():
			return "the transcript of the run is not a regular file"
		case info != nil && info.Size() > reviewTranscriptMaxBytes:
			return "the transcript exceeds the 256 MiB verification bound"
		case err != nil:
			return "the transcript of the run cannot be read: " + err.Error()
		}
		if observed != nil && !sameObservedFile(observed, info) {
			opened.Close()
			return "the transcript changed while opening"
		}
		file = opened
	} else {
		info, err := files.Lstat(full)
		if err != nil {
			return "the transcript of the run cannot be inspected: " + err.Error()
		}
		if !info.Mode().IsRegular() {
			return "the transcript of the run is not a regular file"
		}
		if info.Size() > reviewTranscriptMaxBytes {
			return "the transcript exceeds the 256 MiB verification bound"
		}
		opened, err := files.Open(full)
		if err != nil {
			return "the transcript of the run cannot be read: " + err.Error()
		}
		openedInfo, statErr := opened.Stat()
		if statErr != nil || !openedInfo.Mode().IsRegular() || !sameObservedFile(info, openedInfo) {
			opened.Close()
			return "the transcript changed while opening"
		}
		file = opened
	}
	hash := sha256.New()
	n, readErr := io.Copy(hash, io.LimitReader(file, reviewTranscriptMaxBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return fmt.Sprintf("the transcript could not be verified: %v %v", readErr, closeErr)
	}
	if n > reviewTranscriptMaxBytes {
		return "the transcript exceeds the 256 MiB verification bound"
	}
	if "sha256:"+hex.EncodeToString(hash.Sum(nil)) != run.TranscriptDigest {
		return "the transcript of the run is not the one its digest names"
	}
	return ""
}

func removedSides(entry ReviewBundleSubjectEntry) []string {
	switch entry.Action {
	case "removed":
		if p := reviewBundleEntryPath(entry); p != "" {
			return []string{p}
		}
	case "renamed":
		if entry.OldPath != "" {
			return []string{entry.OldPath}
		}
	}
	return nil
}

func sealedInputsThatDiffer(sealed, other ReviewBundle, checkout string) []string {
	key := func(kind, p string) string { return kind + " " + p }
	collect := func(b ReviewBundle) map[string]string {
		out := map[string]string{}
		for _, in := range b.Payload.Scope.Sections {
			out[key(in.Kind, in.Path)] = in.Digest
		}
		for _, in := range b.Payload.ConsumedInputs {
			switch in.Kind {
			case "governed-config", "review-profile", "rule":
				out[key(in.Kind, in.Path)] = in.Digest
			}
		}
		return out
	}
	want, got := collect(sealed), collect(other)
	var differing []string
	for k, digest := range want {
		if got[k] != digest {
			differing = append(differing, k)
		}
	}
	// The implementation the bundle sealed: each file of its subject, as the checkout holds it.
	for _, entry := range sealed.Payload.Subject.Entries {
		if entry.Digest == "" || entry.Action == "removed" || entry.Class == "submodule" {
			continue
		}
		rel := reviewBundleEntryPath(entry)
		if strings.HasPrefix(filepath.ToSlash(rel), delivery.PendingFragmentDir) {
			continue // archived since: the ledger, not the path, holds it
		}
		raw, err := os.ReadFile(filepath.Join(checkout, filepath.FromSlash(rel)))
		if err != nil || digestBytes(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))) != entry.Digest {
			differing = append(differing, "subject "+rel)
		}
	}
	sort.Strings(differing)
	return differing
}

// checkoutBlockers are the blockers of the sealed checkout that hold there. Two kinds do not,
// because they concern evidence that is not part of the sealed subject and that a checkout of
// the sealed commit cannot hold: the delivery integrity index (derived, not checked out) and the
// sealed review bundles of the children of a roadmap or milestone. The children are reviewed and
// committed before the roadmap bundle is sealed, but the subject's head is the last commit that
// changed a subject path, which is older than their records; the bundle sealed at the real head
// already judged them, and closing the scope judges them again (spec
// pose-sealed-checkout-does-not-require-later-child-evidence).
func checkoutBlockers(blockers []string) []string {
	var out []string
	for _, blocker := range blockers {
		if strings.Contains(blocker, "delivery integrity is unavailable") || isChildReviewEvidenceBlocker(blocker) {
			continue
		}
		out = append(out, blocker)
	}
	return out
}

// isChildReviewEvidenceBlocker recognises "child <scope> has no sealed review bundle[: why]".
func isChildReviewEvidenceBlocker(blocker string) bool {
	return strings.HasPrefix(blocker, "child ") && strings.Contains(blocker, " has no sealed review bundle")
}

func sourceMaterializationDiffers(root, commit string, entries []ReviewBundleSubjectEntry) string {
	return materializationDiffers(root, commit, entries, func(args ...string) ([]byte, error) {
		return engineEffects().Output(gitCommand(append([]string{"-C", root}, args...)...))
	}, false)
}

// liveCheckoutDiffersFromHead is sourceMaterializationDiffers for a carried
// approval's live checkout: the reads go through the store's bounded
// operation capture, a regular file's bytes are compared with its blob in
// HEAD, so an edit Git does not report (assume-unchanged, skip-worktree)
// cannot carry, and a submodule must have HEAD's gitlink checked out with
// no change of its own (batch round 31, Live and Reads).
func liveCheckoutDiffersFromHead(files Files, root, head string, entries []ReviewBundleSubjectEntry) string {
	ctx, cancel := context.WithTimeout(context.Background(), approvalCarryHistoryTimeout)
	defer cancel()
	capture := func(args ...string) ([]byte, error) {
		return CaptureGovernanceRawHistoryGitContextIn(files, ctx, root, "approval-carry-live", 1<<20, args...)
	}
	if mismatch := materializationDiffers(root, head, entries, capture, true); mismatch != "" {
		return mismatch
	}
	for _, entry := range entries {
		if entry.Class != "submodule" || entry.Action == "removed" {
			continue
		}
		rel := reviewBundleEntryPath(entry)
		out, err := capture("--literal-pathspecs", "ls-tree", "-z", head, "--", rel)
		if err != nil {
			return rel + " (its record in HEAD could not be read: " + err.Error() + ")"
		}
		meta, _, ok := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) < 3 || fields[0] != "160000" {
			return rel + " (HEAD does not record it as a submodule)"
		}
		sub := filepath.Join(root, filepath.FromSlash(rel))
		// The submodule is read only at its own directory: a link there,
		// or above it, to another clean checkout of the same pin would
		// pass every check below (batch round 38, approval Pin12; as the
		// ordinary dispatch refuses).
		if linkAbove(root, rel, map[string]bool{}) {
			return rel + " (a directory above the submodule is a link, or not a directory)"
		}
		if info, err := os.Lstat(sub); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return rel + " (the submodule's checkout is not a directory of its own)"
		}
		subCapture := func(args ...string) ([]byte, error) {
			return CaptureGovernanceRawHistoryGitContextIn(files, ctx, sub, "approval-carry-live", 1<<20, args...)
		}
		checked, err := subCapture("rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(string(checked)) != fields[2] {
			return rel + " (the submodule's checkout is not the commit HEAD pins)"
		}
		// The mode is compared whatever the child configures: with
		// core.fileMode=false a chmod of a tracked file would not show
		// (batch round 33, Child7). Git passes the setting on to the
		// nested submodules it inspects.
		status, err := subCapture("-c", "core.fileMode=true", "status", "--porcelain=v1", "-z", "--ignore-submodules=none", "--untracked-files=all")
		if err != nil || len(status) != 0 {
			return rel + " (the submodule has changes of its own)"
		}
		// Status cannot see an edit to an entry marked assume-unchanged or
		// skip-worktree: a child holding one is not shown to match its
		// pin, so it carries nothing (batch round 32, Child6).
		if hidden, err := hiddenIndexEntry(subCapture); err != nil || hidden != "" {
			if err != nil {
				return rel + " (the submodule's index could not be read: " + err.Error() + ")"
			}
			return rel + " (the submodule marks " + hidden + " assume-unchanged or skip-worktree, so its working copy cannot be compared)"
		}
		if why := materializedModesDiffer(subCapture, sub, rel); why != "" {
			return why
		}
		// Its own pinned submodules are held to the same, all the way down:
		// status sees a grandchild only through its gitlink, so an edit it
		// hides is not shown (batch round 34, Nested8).
		if why := nestedPinsDiffer(files, ctx, sub, rel, 1); why != "" {
			return why
		}
		// After the more specific checks above, its files' bytes are what a checkout of its pinned commit writes,
		// all the way down: a line made CRLF under text eol=lf is cleaned
		// back by Git, so status stays clean, but the bytes differ (batch
		// round 36, approval N1).
		if changed, err := gitMaterializedChangesForInContext(ctx, files, sub, fields[2], nil, ""); err != nil || len(changed) > 0 {
			if err != nil {
				return rel + " (the submodule's files could not be compared with its pin: " + err.Error() + ")"
			}
			return rel + "/" + changed[0] + " (its bytes differ from what the submodule's pinned commit writes)"
		}
	}
	return ""
}

// nestedPinsDepthMax bounds how deep nested submodules are followed.
const nestedPinsDepthMax = 16

// nestedPinsDiffer reports the first submodule below dir whose checkout is
// not the commit dir's index pins, or that holds an entry Git was told not
// to compare, recursively.
func nestedPinsDiffer(files Files, ctx context.Context, dir, rel string, depth int) string {
	if depth > nestedPinsDepthMax {
		return rel + " (its submodules nest deeper than " + fmt.Sprint(nestedPinsDepthMax) + " levels)"
	}
	capture := func(args ...string) ([]byte, error) {
		return CaptureGovernanceRawHistoryGitContextIn(files, ctx, dir, "approval-carry-live", 1<<20, args...)
	}
	out, err := capture("ls-files", "-s", "-z")
	if err != nil {
		return rel + " (its index could not be read: " + err.Error() + ")"
	}
	for _, record := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) < 2 || fields[0] != "160000" {
			continue
		}
		childRel := rel + "/" + path
		child := filepath.Join(dir, filepath.FromSlash(path))
		childCapture := func(args ...string) ([]byte, error) {
			return CaptureGovernanceRawHistoryGitContextIn(files, ctx, child, "approval-carry-live", 1<<20, args...)
		}
		checked, err := childCapture("rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(string(checked)) != fields[1] {
			return childRel + " (the nested submodule's checkout is not the commit its parent pins)"
		}
		if hidden, err := hiddenIndexEntry(childCapture); err != nil || hidden != "" {
			if err != nil {
				return childRel + " (the nested submodule's index could not be read: " + err.Error() + ")"
			}
			return childRel + " (the nested submodule marks " + hidden + " assume-unchanged or skip-worktree, so its working copy cannot be compared)"
		}
		if why := materializedModesDiffer(childCapture, child, childRel); why != "" {
			return why
		}
		if why := nestedPinsDiffer(files, ctx, child, childRel, depth+1); why != "" {
			return why
		}
	}
	return ""
}

// materializedModesDiffer reports the first tracked file of the repository
// at dir whose working copy is not materialized as its index records it:
// Git sees only the owner's execute bit, so a group or other execute bit
// added to a 0644 file passes status while ordinary verification refuses it
// (batch round 35, Mode9). Windows does not materialize POSIX execute bits.
func materializedModesDiffer(capture func(args ...string) ([]byte, error), dir, rel string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	out, err := capture("ls-files", "-s", "-z")
	if err != nil {
		return rel + " (its index could not be read: " + err.Error() + ")"
	}
	for _, record := range strings.Split(string(out), "\x00") {
		meta, path, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) < 1 {
			continue
		}
		mode := fields[0]
		if mode != "100644" && mode != "100755" && mode != "120000" {
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(path)))
		if err != nil {
			return rel + "/" + path + " (its working copy cannot be read)"
		}
		if mode == "120000" {
			if info.Mode()&os.ModeSymlink == 0 {
				return rel + "/" + path + " (its working copy is not the link its pin records)"
			}
			continue
		}
		if !info.Mode().IsRegular() || (info.Mode().Perm()&0o111 != 0) != (mode == "100755") {
			return rel + "/" + path + " (its working copy's mode is not the one its pin records)"
		}
	}
	return ""
}

// hiddenIndexEntry is the first index entry of the repository capture reads
// that Git was told not to compare with the working copy: a lowercase tag of
// ls-files -v is assume-unchanged, S is skip-worktree.
func hiddenIndexEntry(capture func(args ...string) ([]byte, error)) (string, error) {
	out, err := capture("ls-files", "-v", "-z")
	if err != nil {
		return "", err
	}
	for _, record := range strings.Split(string(out), "\x00") {
		if len(record) < 3 || record[1] != ' ' {
			continue
		}
		if tag := record[0]; tag == 'S' || (tag >= 'a' && tag <= 'z') {
			return record[2:], nil
		}
	}
	return "", nil
}

// absentThroughDirectories reports whether rel is absent under root, read
// through real directories only: a missing directory above it proves it
// absent, and a link or a non-directory above it proves nothing, as the
// presence of a file outside the checkout must never decide (batch round
// 39, approval Ancestor13 and Parent13). why says what could not be
// proven.
func absentThroughDirectories(root, rel string) (bool, string) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	dir := root
	for i, part := range parts {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return true, ""
		}
		if err != nil {
			return false, err.Error()
		}
		if i == len(parts)-1 {
			return false, ""
		}
		if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
			return false, "a directory above it is a link, or not a directory"
		}
	}
	return false, ""
}

// liveFileMaxBytes bounds a live file a carried approval compares with its
// blob.
const liveFileMaxBytes = 64 << 20

func materializationDiffers(root, commit string, entries []ReviewBundleSubjectEntry, capture func(args ...string) ([]byte, error), compareBytes bool) string {
	if commit == "" || !hasGitMetadata(root) {
		// No sealed commit, or no repository at all: nothing to compare with (a dispatch has both).
		return ""
	}
	checkedDirs := map[string]bool{}
	for _, entry := range entries {
		// The absence the bundle sealed is part of what it reviewed: a removed path, and the old
		// side of a rename, must still be absent, whatever Git was told to ignore. A renamed
		// submodule's old path is held to it too (batch round 38, approval OldPin12), and only
		// a path proven absent passes: one that cannot be inspected is not (approval Absent12).
		for _, gone := range removedSides(entry) {
			if absent, why := absentThroughDirectories(root, gone); !absent {
				if why != "" {
					return gone + " (the bundle sealed it as removed, and its absence cannot be proven: " + why + ")"
				}
				return gone + " (the bundle sealed it as removed, and it is there)"
			}
			// Deleting it from the checkout proves nothing of the commit:
			// the commit compared must not record it either (batch round
			// 39, approval Gone13).
			// Every path is literal: a name such as :old.go is that file,
			// never pathspec magic (batch round 40, approval Literal14).
			out, err := capture("--literal-pathspecs", "ls-tree", "-z", commit, "--", gone)
			if err != nil {
				return gone + " (the bundle sealed it as removed, and its record in the commit could not be read: " + err.Error() + ")"
			}
			if len(bytes.TrimSpace(out)) != 0 {
				return gone + " (the bundle sealed it as removed, and the commit records it)"
			}
		}
		if entry.Class == "submodule" {
			continue
		}
		if entry.Action == "removed" {
			continue
		}
		rel := reviewBundleEntryPath(entry)
		out, err := capture("--literal-pathspecs", "ls-tree", "-z", commit, "--", rel)
		if err != nil {
			return rel + " (its record in the sealed commit could not be read: " + err.Error() + ")"
		}
		meta, _, ok := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) < 3 {
			// Not in the commit. A live comparison requires it proven
			// absent: a file recreated under an ignore rule is not shown
			// by status, and its local bytes would otherwise carry an
			// approval nobody reviewed (batch round 36, approval N2). A
			// directory above it that is gone proves it absent too, as a
			// fresh checkout of a witnessed deletion leaves it (batch
			// round 39, approval Parent13).
			if compareBytes {
				if absent, _ := absentThroughDirectories(root, rel); !absent {
					return rel + " (the commit does not record it, and it is not proven absent from the checkout)"
				}
			}
			continue
		}
		if linkAbove(root, rel, checkedDirs) {
			return rel + " (a directory above it is a link, or not a directory)"
		}
		mode, object := fields[0], fields[2]
		info, lerr := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
		if lerr != nil {
			return rel + " (it cannot be inspected: " + lerr.Error() + ")"
		}
		switch mode {
		case "120000":
			// A carried approval never covers a link: the bundle hashed
			// its target, which can change with no commit, and the link
			// text alone does not bind it (batch round 37, approval
			// Link11; as dispatch inputs refuse links).
			if compareBytes {
				return rel + " (it is a link, whose target a carried approval cannot bind)"
			}
			target, rerr := os.Readlink(filepath.Join(root, filepath.FromSlash(rel)))
			if info.Mode()&os.ModeSymlink == 0 || rerr != nil || gitBlobID("sha1", []byte(target)) != object && gitBlobID("sha256", []byte(target)) != object {
				return rel + " (it is not the link the sealed commit records)"
			}
		default:
			if !info.Mode().IsRegular() {
				return rel + " (it is not a regular file, and the sealed commit records one)"
			}
			if runtime.GOOS != "windows" && (info.Mode().Perm()&0o111 != 0) != (mode == "100755") {
				return rel + " (its executable bit differs)"
			}
			if compareBytes {
				if info.Size() > liveFileMaxBytes {
					return rel + " (it is larger than a live comparison reads)"
				}
				raw, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
				if rerr != nil {
					return rel + " (it cannot be read: " + rerr.Error() + ")"
				}
				// The checkout may hold the blob with CRLF line ends; any
				// other difference is an edit.
				lf := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
				if !containsString([]string{gitBlobID("sha1", raw), gitBlobID("sha256", raw), gitBlobID("sha1", lf), gitBlobID("sha256", lf)}, object) {
					return rel + " (its bytes differ from the blob the commit records)"
				}
			}
		}
	}
	return ""
}

// reviewRunRuntimeHex is how many hex digits of the attempt id name its
// runtime directory: no more than the longest random suffix of
// os.MkdirTemp, a uint32 in decimal (ten digits).
const reviewRunRuntimeHex = 10

// reviewRuntimeNameRE is the form of a runtime directory name a run records
// in safety.runtime_id: the stable one, or the random one earlier engines
// and runs without an attempt used.
var reviewRuntimeNameRE = regexp.MustCompile(`^pose-review-run-[0-9A-Za-z]{1,40}$`)

// runtimeSourceOf is what names the runtime directory of a continuation of
// prior: the name prior recorded, so the session finds the checkout where it
// saw it, also when an earlier engine named it at random (spec
// pose-review-resume-runtime-dir-followups R2); otherwise prior's attempt.
func runtimeSourceOf(prior ReviewRun) string {
	if prior.Safety != nil && reviewRuntimeNameRE.MatchString(prior.Safety.RuntimeID) {
		return prior.Safety.RuntimeID
	}
	return prior.AttemptID
}

// runtimeSourceFor is what names the runtime directory of a run of plan: the
// predecessor's, for a continuation; the previous round's run, for a round
// that continues its thread, whose session saw that checkout; the attempt
// otherwise. The second value says why a continued round could not take the
// previous round's name (spec pose-review-resume-residuals R2).
func runtimeSourceFor(readRuns reviewRunsReader, plan DispatchPlan, attemptID string) (string, string) {
	if plan.predecessor != nil {
		return runtimeSourceOf(*plan.predecessor), ""
	}
	if !plan.thread.continued() {
		return attemptID, ""
	}
	// A group member's predecessor was already selected and checked by the
	// plan (review round 2, N7).
	if plan.group != nil && plan.group.Prior != nil && plan.thread.From == plan.group.Prior.RunID {
		return runtimeSourceOf(*plan.group.Prior), ""
	}
	runs, lost, err := readRuns("")
	source := runtimeSourceAmong(plan, attemptID, runs)
	switch {
	case err != nil:
		return source, "the run ledger could not be read: " + err.Error()
	case source == attemptID && len(lost) > 0:
		return source, fmt.Sprintf("the previous round's run %s is not readable in the ledger", plan.thread.From)
	case source == attemptID:
		return source, "the previous round's run " + plan.thread.From + " was not found in the ledger"
	}
	return source, ""
}

// runtimeSourceAmong is runtimeSourceFor over the recorded runs given.
func runtimeSourceAmong(plan DispatchPlan, attemptID string, runs []ReviewRun) string {
	if plan.predecessor != nil {
		return runtimeSourceOf(*plan.predecessor)
	}
	if plan.thread.continued() && plan.thread.From != "" {
		for _, r := range runs {
			if r.RunID == plan.thread.From {
				return runtimeSourceOf(r)
			}
		}
	}
	return attemptID
}

// reviewAttemptIDRE is the form of a delegated review attempt's id.
var reviewAttemptIDRE = regexp.MustCompile(`^rat-[0-9a-f]{64}$`)

// reviewRunRuntimeDir creates the private directory of one run. Every run of
// an attempt uses the same path, so a resumed reviewer session, which still
// refers to the sealed checkout it worked in, finds the checkout recreated
// there after the interrupted run removed it (spec
// pose-review-resume-keeps-the-sealed-checkout R1). The directory is created
// exclusively and never followed: when the path already exists, from an
// unfinished cleanup or from someone else, the run fails instead of sharing
// it. A run without an attempt keeps a random name.
func reviewRunRuntimeDir(attemptID string) (string, error) {
	dir, ok := reviewRunRuntimeDirPath(attemptID)
	if !ok {
		return os.MkdirTemp("", "pose-review-run-*")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("the attempt's runtime directory %s already exists; an earlier run of the attempt did not clean up, or another process holds the path; when no run of the attempt is live, remove it, then run again: %w", dir, fs.ErrExist)
		}
		return "", err
	}
	return dir, nil
}

// reviewRunRuntimeDirPath is the runtime directory every run of an attempt
// uses, or false for a run without an attempt.
func reviewRunRuntimeDirPath(attemptID string) (string, bool) {
	// A runtime name a run recorded is used as it is (spec
	// pose-review-resume-runtime-dir-followups R2, R3).
	if reviewRuntimeNameRE.MatchString(attemptID) {
		return filepath.Join(os.TempDir(), attemptID), true
	}
	if !reviewAttemptIDRE.MatchString(attemptID) {
		return "", false
	}
	// The name is no longer than the longest random one it replaces: the adapter's
	// TMPDIR is this directory, and a sandboxed reviewer creates Unix
	// sockets under it, whose paths are bounded (about 108 bytes); the
	// 32-hex name made the Claude sandbox fail to start (review rounds 1
	// to 3). Ten hex digits name the attempt; a clash with another attempt
	// only fails the later run, as the directory is created exclusively.
	return filepath.Join(os.TempDir(), "pose-review-run-"+attemptID[len("rat-"):len("rat-")+reviewRunRuntimeHex]), true
}

// reviewRunRuntimeDirFree refuses a continuation whose runtime directory is
// still there, before the continuation is claimed, so removing the
// directory restores the resume instead of losing it to a failed run
// (review round 1, N1).
func reviewRunRuntimeDirFree(attemptID, verb string) error {
	dir, ok := reviewRunRuntimeDirPath(attemptID)
	if !ok {
		return nil
	}
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("the attempt's runtime directory %s still exists although its last run cleaned up; another process holds the path, or a run of the attempt is starting; when none is live, remove it, then %s again", dir, verb)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the attempt's runtime directory %s cannot be checked: %w", dir, err)
	}
	return nil
}

// takeContinuationRuntimeDir creates the attempt's runtime directory for a
// continuation before its claim. When the directory is there, a claim that
// appears meanwhile means another resume holds it: the continuation is
// pending. Otherwise the directory belongs to no run of the attempt, and the
// resume is refused with nothing claimed.
func takeContinuationRuntimeDir(projectRoot string, readRuns reviewRunsReader, ctx context.Context, plan DispatchPlan) (string, error) {
	source := runtimeSourceOf(*plan.predecessor)
	if _, ok := reviewRunRuntimeDirPath(source); !ok {
		return "", nil
	}
	dir, err := reviewRunRuntimeDir(source)
	if err == nil {
		return dir, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	// The resume that took it claims right after; look for that claim.
	existing, pending := awaitContinuationClaim(projectRoot, readRuns, ctx, *plan.predecessor)
	if pending != nil {
		return "", pending
	}
	if existing != nil {
		if why := continuationKindMismatch(plan, *existing); why != nil {
			return "", why
		}
		return "", &continuationRecorded{run: *existing}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", err
}

// continuationKindMismatch refuses a recorded continuation of another kind
// than plan's, as the plans do: a resume that met a handoff, or a handoff
// that met a resume or another agent's handoff (spec
// pose-review-resume-residuals, review round 1, N1).
func continuationKindMismatch(plan DispatchPlan, existing ReviewRun) error {
	prior := plan.predecessor.RunID
	if plan.handoff {
		if existing.HandsOffFrom != prior || existing.Adapter != plan.Adapter {
			return fmt.Errorf("pose: run %s was already continued by run %s", prior, existing.RunID)
		}
		return nil
	}
	if existing.HandsOffFrom == prior {
		return fmt.Errorf("pose: run %s was handed off to run %s; it is not resumed", prior, existing.RunID)
	}
	return nil
}

// beforeContinuationTake and beforeContinuationClaim let a test make another
// continuation win between the replan and the take, or between the take and
// the claim (review round 1, N2).
var (
	beforeContinuationTake  = func() {}
	beforeContinuationClaim = func() {}
	// reviewRuntimeSourceHook lets a test name a run's runtime directory as
	// an earlier engine did, with a random name (spec
	// pose-residuals-after-2026-11-28 R2).
	reviewRuntimeSourceHook = func(source string) string { return source }
	// beforeContinuationAwait lets a test make another continuation claim,
	// or claim and end, while a plan waits for it (spec
	// pose-residuals-after-2026-11-28 R2).
	beforeContinuationAwait = func() {}
)

// continuationRecorded carries a continuation another resume already ended,
// so the dispatch returns it as the recorded result.
type continuationRecorded struct{ run ReviewRun }

func (c *continuationRecorded) Error() string {
	return "the continuation was already recorded as run " + c.run.RunID
}

// awaitContinuationClaim waits briefly for another resume's claim on prior's
// continuation. It returns the recorded continuation when one has ended, the
// pending one while it runs, or neither when no claim appears. It reads the
// ledger only once a claim file is there, and stops when ctx ends (spec
// pose-review-resume-residuals R1).
func awaitContinuationClaim(projectRoot string, readRuns reviewRunsReader, ctx context.Context, prior ReviewRun) (*ReviewRun, *PendingReviewContinuation) {
	beforeContinuationAwait()
	claim := InstancePath(projectRoot, continuationPath(prior.RunID, false))
	for i := 0; i < 20; i++ {
		if _, err := os.Lstat(claim); err == nil {
			if runs, _, err := readRuns(""); err == nil {
				existing, e := existingReviewContinuation(projectRoot, prior, runs)
				var pending *PendingReviewContinuation
				if errors.As(e, &pending) {
					return nil, pending
				}
				if e == nil && existing != nil {
					return existing, nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil, nil
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil, nil
}

// checkoutHeadRefusal says why a bundle's checkout head cannot be used, or
// "" when it can (or there is none).
func checkoutHeadRefusal(root string, b ReviewBundle) string {
	return checkoutHeadRefusalContext(context.Background(), root, b)
}
func checkoutHeadRefusalContext(ctx context.Context, root string, b ReviewBundle) string {
	checkout := b.Payload.Subject.CheckoutHead
	if checkout == "" {
		return ""
	}
	scope, err := ParseScopeRef(b.Payload.Scope.Ref)
	if err != nil {
		return "the bundle's scope cannot be read: " + err.Error()
	}
	if _, ok := checkoutHeadChangesContext(ctx, root, b.Payload.Subject.Head, checkout, scope, b.Payload.Plan.Components); !ok {
		return "the bundle's checkout head " + checkout + " is not its subject head followed by derived records only"
	}
	return ""
}

// materialEntriesAt is the subject entries the checkout commit must hold as
// sealed: at a checkout head past the subject head, the entries the commits
// after it changed are left out, and only those (review round 1, N3).
func materialEntriesAt(root string, b ReviewBundle) []ReviewBundleSubjectEntry {
	if b.Payload.Subject.CheckoutHead == "" {
		return b.Payload.Subject.Entries
	}
	scope, _ := ParseScopeRef(b.Payload.Scope.Ref)
	changed, _ := checkoutHeadChanges(root, b.Payload.Subject.Head, b.Payload.Subject.CheckoutHead, scope, b.Payload.Plan.Components)
	moved := map[string]bool{}
	for _, p := range changed {
		moved[p] = true
	}
	out := make([]ReviewBundleSubjectEntry, 0, len(b.Payload.Subject.Entries))
	for _, e := range b.Payload.Subject.Entries {
		if !moved[reviewBundleEntryPath(e)] {
			out = append(out, e)
		}
	}
	return out
}

// startFreshAfterLostSession turns a planned continuation into a new session
// when the continued session's checkout path was taken after the plan: the
// thread records why, the group section leaves the brief, and the provenance
// is prepared again for the command of a new session.
func startFreshAfterLostSession(projectRoot string, sourceFS Files, readPolicy func(string) (ReviewersPolicy, bool, error), plan *DispatchPlan, run *ReviewRun, why, where string) error {
	from := ""
	if plan.thread != nil {
		from = plan.thread.From
	}
	round := plan.round
	if round < 1 {
		round = 1
	}
	plan.thread = &ReviewThread{Round: round, Mode: ReviewThreadNew, From: from, Reason: why + "; a new session started " + where}
	plan.session = ""
	if plan.groupSection != "" {
		plan.Brief.Text = strings.TrimSuffix(plan.Brief.Text, plan.groupSection)
		plan.groupSection = ""
	}
	policy, _, err := readPolicy(plan.Brief.Kind)
	if err != nil {
		return err
	}
	provenance, err := prepareRunProvenance(projectRoot, sourceFS, *plan, policy)
	if err != nil {
		return err
	}
	plan.provenance, run.Provenance, run.Thread = provenance, provenance, plan.thread
	// The new session is launched only once the active marker no longer
	// claims the continuation (review round 19).
	return setDelegationMarkerContinuation(projectRoot, run.AttemptID, "")
}

// removeEmptyRuntimeDir is the cleanup of a runtime directory a run created
// and never used: its error, other than its absence, is the cleanup's result.
func removeEmptyRuntimeDir(dir string) func() error {
	return func() error {
		if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the unused runtime directory %s could not be removed: %w", dir, err)
		}
		return nil
	}
}

// materialBundle is the bundle the run's trees are compared with: for a
// batch-head run, without the entries the batch moved past (review round 1,
// F1).
func (plan DispatchPlan) materialBundle(root string) ReviewBundle {
	return batchMaterialBundle(root, plan.Bundle, plan.SealedCommit, plan.checkoutBasis, plan.batchTouched)
}

// boundedDiagnostic keeps a diagnostic on one line of at most 512 bytes.
func boundedDiagnostic(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 512 {
		text = text[:512]
	}
	return text
}

// reviewTranscriptOperationBudget bounds the transcript bytes one read
// operation verifies. The instance's transcripts passed 512 MiB in batch
// round 26 (2026-12-11), so a check left 14 runs unverified; the bound is
// raised until the ledger is read per scope (spec 17,
// pose-evidence-ledgers-keyed-by-scope), not per instance.
const reviewTranscriptOperationBudget = 2 << 30

// transcriptBudgetSpent is the answer of a transcript the operation's
// inventory allowance no longer covers.
const transcriptBudgetSpent = "run transcript verification exceeds the operation's review inventory allowance"

// operationTranscriptBudget is the operation's one transcript ledger, the
// same for the scope reads and the ledger sweep (spec
// pose-inventory-reads-share-one-allowance R1, batch round 14 N710). Its
// bytes come from the operation's inventory allowance, the counter the JSON
// records draw from (batch round 23, Allowance4Aggregate).
func operationTranscriptBudget(sourceFS Files, inventory *reviewInventoryBudget) (*transcriptBudget, error) {
	// The ledger lives with the allowance it charges: whoever shares the
	// allowance, an operation or a standalone store that took one with
	// WithReviewInventory, shares the ledger, so a transcript is charged and
	// verified once across their reads (batch round 27, N802).
	inventory = reviewInventory(sourceFS, inventory)
	inventory.mu.Lock()
	defer inventory.mu.Unlock()
	if inventory.transcripts == nil {
		inventory.transcripts = &transcriptBudget{allowance: inventory, charged: map[string]string{}}
	}
	return inventory.transcripts, nil
}

// transcriptBudget is a read operation's transcript ledger: which run was
// charged and what its charge answered, against the inventory allowance.
type transcriptBudget struct {
	mu        sync.Mutex
	allowance *reviewInventoryBudget
	// charged and verified are keyed by the object read, its resolved path
	// and file identity, never by the run alone: two roots holding the same
	// run with distinct transcripts are admitted and verified each (batch
	// round 28, N902). A file without an identity is never matched, so its
	// every read is admitted.
	charged  map[string]string // object -> the answer its first charge gave
	verified map[string]string // object and digest -> the verification's answer
}

// transcriptObjectKey names the transcript object info describes at path;
// false without a file identity.
func transcriptObjectKey(path string, info fs.FileInfo) (string, bool) {
	if info == nil {
		return "", false
	}
	id, ok := inventoryFileID(info)
	if !ok {
		return "", false
	}
	// The status-change time is part of the object's state: an in-place
	// rewrite of equal length with its modification time set back still
	// moves it, so a verdict is never reused for bytes it did not read
	// (batch round 30, N1101).
	// Without one (AIX), no verdict is reused for the object (batch round
	// 32, N1301).
	ctime, ok := inventoryChangeTimeOf(info)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s\x00%v\x00%d\x00%d\x00%v\x00%d", filepath.Clean(path), id, info.Size(), info.ModTime().UnixNano(), info.Mode(), ctime), true
}

// verifiedAnswer is the recorded verification of the object at key with
// digest, if any.
func (b *transcriptBudget) verifiedAnswer(key, digest string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	why, ok := b.verified[key+"\x00"+digest]
	return why, ok
}

// recordVerified keeps the verification of the object at key with digest.
func (b *transcriptBudget) recordVerified(key, digest, why string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.verified == nil {
		b.verified = map[string]string{}
	}
	b.verified[key+"\x00"+digest] = why
}

// charge takes a transcript's size from the budget: a transcript past the
// per-file bound is its own finding and charges nothing; an exhausted budget
// is a finding of the run it stops (batch review F3, F4).
func (b *transcriptBudget) charge(files Files, run, path string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	// A transcript object is charged once per operation, whichever
	// producer asks (F3); the object, not the run, is the key (N902).
	info, err := files.Lstat(path)
	key, identified := "", false
	if err == nil {
		key, identified = transcriptObjectKey(path, info)
	}
	if why, seen := b.charged[key]; identified && seen {
		return why
	}
	why := ""
	switch {
	case err != nil:
	case info.Size() > reviewTranscriptMaxBytes:
		why = fmt.Sprintf("the transcript of the run is %d bytes, more than the %d a verification reads", info.Size(), int64(reviewTranscriptMaxBytes))
	case !b.allowance.take(info.Size()):
		why = transcriptBudgetSpent
	}
	if b.charged != nil && identified {
		b.charged[key] = why
	}
	return why
}

// continuationPurpose is the purpose a continuation records: the
// predecessor's, or, for a legacy predecessor that recorded none, the plan's
// normalized one, which the dispatch already acts on (batch round 14,
// legacy-purpose-lost-at-publication).
func continuationPurpose(predecessor, planned string) string {
	if predecessor != "" {
		return predecessor
	}
	return planned
}

// reviewDraftCheckEnv is the environment that gives a reviewer the engine's
// draft check: the written context and the dispatching executable. Either
// one failing is an error, never an environment without the check.
func reviewDraftCheckEnv(context func() (string, error), executable func() (string, error)) ([]string, error) {
	path, err := context()
	if err != nil {
		return nil, err
	}
	// The reviewer's shell may resolve another `pose` first; the engine
	// that dispatched the run is the one that checks it.
	self, err := executable()
	if err != nil {
		return nil, err
	}
	return []string{ReviewDraftContextEnv + "=" + path, ReviewCLIEnv + "=" + self}, nil
}

// RenderDispatchBrief is the brief a run of kind on target is given: the
// review policy's convergence rule goes before the implementer's notes, for
// the round this brief is (spec pose-review-convergence-is-policy R2). A
// request, the brief preview and the dispatch all render it here, so the
// digest a request binds is the digest the dispatch checks (batch round 15,
// convergence N1). It returns the notes the brief carries.
func (s BriefRenderer) RenderDispatchBrief(target, kind, notes string) (ReviewBrief, string, error) {
	brief, err := s.RenderReviewBrief(target, kind, notes)
	if err != nil {
		return ReviewBrief{}, notes, err
	}
	policy, perr := s.policy()
	if perr != nil || policy.Convergence == nil {
		return brief, notes, nil
	}
	round := 1
	if brief.round != nil {
		round = brief.round.Number
	}
	rule, err := ReviewConvergenceNote(policy.Convergence, round)
	if err != nil {
		return ReviewBrief{}, notes, err
	}
	if len(rule) > ReviewConvergenceRuleMaxBytes {
		return ReviewBrief{}, notes, fmt.Errorf("pose: the review policy's convergence rule renders %d bytes, more than the %d it may take; shorten the rule in the policy", len(rule), ReviewConvergenceRuleMaxBytes)
	}
	if strings.TrimSpace(notes) != "" {
		rule += "\n" + notes
	}
	if err := validateDispatchNotes(rule); err != nil {
		return ReviewBrief{}, notes, fmt.Errorf("pose: the convergence rule and the notes together are too long: %w", err)
	}
	brief, err = s.RenderReviewBrief(target, kind, rule)
	return brief, rule, err
}

// setupFailure is the failure of a setup stage: one that failed because the
// setup's clock ended says so, with the cause recorded, rather than passing
// the cancelled Git read off as the stage's own failure (batch round 27,
// GL15-SetupClock).
func setupFailure(setupCtx context.Context, safety *ReviewExecutionSafety, err error) string {
	if setupCtx.Err() != nil {
		if safety != nil {
			safety.ExecutionCause = executionCause(setupCtx)
		}
		return "sealed checkout setup ended (its time bound or a cancellation) during the checkout's verification"
	}
	return err.Error()
}

// selectReviewAnswer takes the run's answer as the dispatch does: the
// output file when it holds anything, otherwise the stream's final message
// within the output bound, and records which one it took; the classifiers
// read the answer through that source (batch round 31, N81; round 32, N95).
// It returns the stream's final message and whether an answer was taken.
func selectReviewAnswer(run *ReviewRun, raw []byte, outputErr error, events string, transcript []byte, outputBytes int64) (string, bool) {
	if outputErr == nil && len(bytes.TrimSpace(raw)) > 0 {
		run.Output = string(raw)
		run.answerSource = "file"
		if run.Provenance != nil {
			run.Provenance.OutputComplete = true
			run.Provenance.OutputSource = "file"
		}
		return "", true
	}
	final := DelegationStreamFinal(events, transcript)
	if strings.TrimSpace(final) != "" && int64(len(final)) <= outputBytes {
		// The agent writes no output file; its stream names its final message.
		run.Output = final
		run.answerSource = "stream-final"
		if run.Provenance != nil {
			run.Provenance.OutputComplete = true
			run.Provenance.OutputSource = "stream-final"
		}
		return final, true
	}
	return final, false
}

type dispatchOrigin struct {
	loadReviewersPolicyFor func(kind string) (ReviewersPolicy, bool, error)
	prepareReviewBundle    func(ref string) (ReviewBundle, error)
	readReviewBundles      func(scope string) (ReviewBundlesRead, error)
	root                   string
	files                  Files
	loadBundle             func(string) (ReviewBundle, error)
}

func dispatchOriginFor(s ProjectRead) dispatchOrigin { return dispatchOriginInWalk(s, proofWalk{}) }

func dispatchOriginInWalk(s ProjectRead, walk proofWalk) dispatchOrigin {
	return dispatchOrigin{
		loadReviewersPolicyFor: ReviewSettingsFor(s.Root, s.FS).LoadReviewersPolicyFor,
		prepareReviewBundle:    bundlesInWalk(s, walk).PrepareReviewBundle,
		readReviewBundles:      ReviewArchiveFor(s).ReadReviewBundles,
		root:                   s.Root,
		files:                  FilesOrNative(s.FS),
		loadBundle:             Evidence(s).LoadReviewBundle,
	}
}

// Keep the producer's files for observations and the operation's shared
// inventory for accounting. A new reader must not reset the allowance.
type runTranscripts struct {
	keyedEvidence func() (keyedEvidenceIndex, error)

	root          string
	files         Files
	inventory     *reviewInventoryBudget
	resolve       func(string) (string, error)
	readWitnessed func(string, *[]ReviewRun) ([]ReviewRun, []string, error)
}

func runTranscriptsFor(s ProjectRead) runTranscripts {
	source := historySource(s)
	return transcriptsForScan(source, source.ledger)
}

func transcriptsForScan(s runHistorySource, ledger EvidenceLedger) runTranscripts {
	return runTranscripts{
		keyedEvidence: ledger.keyedEvidence,

		root: ledger.root, files: ledger.files, inventory: s.inventory,
		resolve: ledger.ResolveRelocatedPath,
		readWitnessed: func(scope string, witnessed *[]ReviewRun) ([]ReviewRun, []string, error) {
			return reviewRunsForScan(s, ledger.keyedScan).readReviewRunsWitnessed(scope, witnessed)
		},
	}
}
