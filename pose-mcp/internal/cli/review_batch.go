package cli

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/harne8/pose-mcp/internal/core"
	"github.com/harne8/pose-mcp/internal/delegation"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

// The review batch (ADR engine-runs-the-review-batch; specs
// pose-review-batch-prepares-in-a-worktree and
// pose-review-batch-runs-and-closes): the engine owns the order that every
// batch round needs — one validation at the batch head, the seals, one group
// at a time, each conclusion recorded and each approval closed at once — in a
// worktree of the repository itself, so every commit is ordinary history.

const reviewBatchSchema = "pose.review.batch/v1"

// States of a scope in a batch.
const (
	batchSealed           = "sealed"
	batchSkipped          = "skipped"
	batchInterrupted      = "interrupted"
	batchNotStarted       = "not-started"
	batchApproved         = "approved"
	batchChangesRequested = "changes-requested"
	batchClosed           = "closed"
	batchFailed           = "failed"
)

// memberStopsBatch tells whether a member's settled run stops the batch
// before its next group: an interruption not waiting for a nudge, or a usage
// limit with no session to resume, with or without a reset time (R2; batch
// round 28, N703).
func memberStopsBatch(s *reviewBatchScope) bool {
	switch s.State {
	case batchInterrupted:
		return !s.Nudge
	case batchNotStarted:
		return s.ResetAt != "" || s.UsageLimited
	}
	return false
}

type reviewBatchScope struct {
	// closeDeferred holds the close while a pass settles its groups; it is
	// never recorded.
	closeDeferred bool
	// Persist recovery objects independently of the latest close diagnostic.
	RecoveryStashes []string `json:"recovery_stashes,omitempty"`
	Slug            string   `json:"slug"`
	State           string   `json:"state"`
	Reason          string   `json:"reason,omitempty"`
	Bundle          string   `json:"bundle,omitempty"`
	Group           string   `json:"group,omitempty"`
	Run             string   `json:"run,omitempty"`
	ResetAt         string   `json:"reset_at,omitempty"`
	// UsageLimited is set when the member's run stopped at a typed usage
	// limit with no session to resume: the batch stops on it whether or not
	// the reviewer gave a reset (batch round 28, N703).
	UsageLimited bool `json:"usage_limited,omitempty"`
	// FollowUps are the conclusion's follow-ups, each to be judged on its
	// merit (spec pose-follow-ups-judged-on-merit).
	FollowUps []string `json:"follow_ups,omitempty"`
	// Triage is each follow-up with the implementer's decision (spec
	// pose-review-batch-asks-a-disposition-per-follow-up).
	Triage []batchFollowUp `json:"triage,omitempty"`
	// Blockers are what the conclusion asks to change, by finding (batch
	// round 15, triage F01).
	Blockers []string `json:"blockers,omitempty"`
	// Approved is the conclusion's own decision, kept while a fix chosen in
	// triage sends the scope back (triage F05).
	Approved bool `json:"approved,omitempty"`
	// Unengaged are the runs of this member whose reviewer answered without
	// a single tool call and whose conclusion was refused: each sent the
	// member back to be dispatched again, at most batchUnengagedRetries
	// times (spec pose-review-batch-retries-an-unengaged-run R1).
	Unengaged []string `json:"unengaged_runs,omitempty"`
	// FollowUpsUnknown says the member's conclusion was recorded but its
	// follow-ups could not be read: finish treats them as owed a decision
	// (batch round 22, L410).
	FollowUpsUnknown bool `json:"follow_ups_unknown,omitempty"`
	// Nudge says the member's run answered without a tool call and waits to
	// be resumed in its own session with a nudge; it does not stop the batch
	// (spec pose-review-resumes-an-unengaged-session R2).
	Nudge bool `json:"nudge,omitempty"`
}

// batchUnengagedRetries bounds how many times a member whose reviewer did
// not engage is dispatched again.
const batchUnengagedRetries = 2

// unengaged reports whether run is one this member was sent back from.
func (s *reviewBatchScope) unengaged(runID string) bool {
	for _, id := range s.Unengaged {
		if id == runID {
			return true
		}
	}
	return false
}

// chargeRefusedNudge records a pending nudge that cannot be sent as a
// fresh session spent; false, with the member failed, when the bound is
// already reached (batch round 28, N52).
func (s *reviewBatchScope) chargeRefusedNudge(why string) bool {
	if s.Nudge && s.Run != "" && !s.unengaged(s.Run) {
		if len(s.Unengaged) >= batchUnengagedRetries {
			s.State, s.Nudge = batchFailed, false
			s.Reason = "the reviewer did not complete: run " + s.Run + " could not receive its nudge (" + why + ") after " + strconv.Itoa(batchUnengagedRetries) + " new sessions"
			return false
		}
		s.Unengaged = append(s.Unengaged, s.Run)
	}
	s.Nudge = false
	return true
}

// resumeRefusalReseals reports a resume refusal the batch settles by
// sealing the member again for a fresh session in a group of its own: a
// continuation across scopes, a nudged session spent, or an attempt whose
// continuation budget is spent (batch round 27, N45), which would otherwise
// stop the batch and every unrelated member with it.
func resumeRefusalReseals(err error) bool {
	return errors.Is(err, posemodel.ErrCrossScopeContinuation) || errors.Is(err, posemodel.ErrNudgedSessionExhausted) || posemodel.DelegationReasonCode(err) == posemodel.DelegationReasonBudgetExhausted
}

// runMadeNoToolCall reports whether the run's normalized events hold no tool
// call: its reviewer answered from the brief alone. Events that cannot be
// read never count as no call.
func runMadeNoToolCall(root string, run posemodel.ReviewRun) bool {
	events, err := (posemodel.DelegationActivity{Root: root}).ReadDelegationEvents(run)
	if err != nil || len(events) == 0 {
		return false
	}
	// Only a stream that records tool calls can show none were made: a
	// plain adapter's stream holds the final answer alone, whatever tools
	// the reviewer used, so it is never read as tool-free. A structured
	// stream records its turns (batch round 30, N803).
	// The adapter's configured format is the evidence: a structured
	// stream that holds only its readable final message, with no turn
	// event, still records tool calls (batch round 31, N903).
	// A structured adapter that printed plain text records the incomplete
	// error event, which is no evidence that no tool ran (batch round 32,
	// Stream10); a decoded result alone, as a Claude result event, is a
	// structured answer and is read (batch round 33, Claude11).
	structured := false
	if policy, _, found, perr := (posemodel.DelegationSettings{Root: root}).LoadDelegationPolicy(); perr == nil && found {
		if agent, ok := policy.Agents[run.Adapter]; ok && agent.Events != "" && agent.Events != posemodel.DelegationEventsPlain {
			structured = true
		}
	}
	for _, e := range events {
		if e.Kind == posemodel.DelegationEventTurn {
			structured = true
		}
	}
	if !structured {
		return false
	}
	for _, e := range events {
		// An error, among them an event the stream held that could not be
		// read, is no evidence that no tool ran (batch round 27, N501).
		if e.Kind == posemodel.DelegationEventToolCall || e.Kind == posemodel.DelegationEventToolOutput || e.Kind == posemodel.DelegationEventError {
			return false
		}
	}
	return true
}

type reviewBatchGroup struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
	Done    bool     `json:"done"`
	// Reason says why the group is a part of a larger one (spec
	// pose-review-batch-groups-fit-the-workers R3).
	Reason string `json:"reason,omitempty"`
	// Edges are the links between the group's members that formed it; a
	// split keeps each part linked by them (batch round 28, F2).
	Edges [][2]string `json:"edges,omitempty"`
	// SplitFrom and Original name the proposed group a part was split from
	// and its members in order, so a run that resolves another worker
	// count fits the groups no member started again (batch round 28, F1).
	SplitFrom     string      `json:"split_from,omitempty"`
	Original      []string    `json:"original,omitempty"`
	OriginalEdges [][2]string `json:"original_edges,omitempty"`
}

// reviewBatchFamily is a proposed group as it was before it was split.
type reviewBatchFamily struct {
	Members []string    `json:"members"`
	Edges   [][2]string `json:"edges,omitempty"`
}

// recordedForm is b as its record holds it: each split family's original
// members and links once, in SplitFamilies, and no copy in its parts.
func (b *reviewBatch) recordedForm() reviewBatch {
	out := *b
	out.Groups = make([]reviewBatchGroup, len(b.Groups))
	out.SplitFamilies = nil
	for i, g := range b.Groups {
		if g.SplitFrom != "" {
			if out.SplitFamilies == nil {
				out.SplitFamilies = map[string]reviewBatchFamily{}
			}
			if _, seen := out.SplitFamilies[g.SplitFrom]; !seen {
				out.SplitFamilies[g.SplitFrom] = reviewBatchFamily{Members: g.Original, Edges: g.OriginalEdges}
			}
			g.Original, g.OriginalEdges = nil, nil
		}
		out.Groups[i] = g
	}
	return out
}

// restoreSplitFamilies gives every part its family's original members and
// links again, from the record's SplitFamilies; a record written before
// them carries its copies in the parts.
func (b *reviewBatch) restoreSplitFamilies() {
	for i := range b.Groups {
		g := &b.Groups[i]
		if f, ok := b.SplitFamilies[g.SplitFrom]; ok && g.SplitFrom != "" && len(g.Original) == 0 {
			g.Original, g.OriginalEdges = append([]string(nil), f.Members...), f.Edges
		}
	}
	b.SplitFamilies = nil
}

type reviewBatch struct {
	MutationStatus []mutationStatus   `json:"mutations,omitempty"` // output only
	Schema         string             `json:"schema"`
	ID             string             `json:"id"`
	State          string             `json:"state"`
	Branch         string             `json:"branch"`
	Worktree       string             `json:"worktree"`
	Origin         string             `json:"origin"`
	BaseCommit     string             `json:"base_commit"`
	Head           string             `json:"head,omitempty"`
	Trailer        string             `json:"trailer"`
	Lead           string             `json:"lead"`
	CreatedAt      string             `json:"created_at"`
	Scopes         []reviewBatchScope `json:"scopes"`
	Groups         []reviewBatchGroup `json:"groups"`
	// SplitFamilies hold, once per proposed group that was split, its
	// members in order and its links; the parts name it by split_from (batch
	// round 32, Fit52: a copy per part outgrew the record).
	SplitFamilies map[string]reviewBatchFamily `json:"split_families,omitempty"`
	// PendingIndex is a merge whose regenerated index is not yet committed.
	PendingIndex bool `json:"pending_index,omitempty"`
	// Parallel is how many groups the last run dispatched at once, and
	// Running the groups whose dispatch is under way (spec
	// pose-review-batch-runs-groups-in-parallel R5).
	Parallel int      `json:"parallel,omitempty"`
	Running  []string `json:"running,omitempty"`
	// RunningAbandoned is said by status, never saved: no batch command
	// holds the lock, so the groups recorded as running are not.
	RunningAbandoned bool `json:"running_abandoned,omitempty"`
	// GroupsNote says why every scope was reviewed alone when the proposed
	// groups could not be read (batch round 26, N803).
	GroupsNote string `json:"groups_note,omitempty"`
	// Cleanup is what the verb collected under TMPDIR once a batch ended
	// (spec pose-reclaims-its-own-leftovers R3); said, never saved.
	Cleanup *posemodel.AutoCleanup `json:"cleanup,omitempty"`
}

// proposedBatchGroups reads `pose review groups --json`; when it fails or
// cannot be decoded, no group is proposed and the note says why.
func proposedBatchGroups(code int, out, errOut string) ([]reviewBatchGroup, string) {
	var proposed struct {
		Groups   []reviewBatchGroup `json:"groups"`
		Problems []string           `json:"problems"`
		Error    string             `json:"error"`
	}
	decodeErr := json.Unmarshal([]byte(out), &proposed)
	if code != 0 {
		// With --json the problems are on stdout, beside the proposal the
		// command still made (a member cap it could not use falls back to
		// the default): those groups are used and the problems are said
		// (batch round 31, Fit44).
		why := strings.TrimSpace(errOut)
		if decodeErr == nil && len(proposed.Problems) > 0 {
			why = strings.Join(proposed.Problems, "; ")
		}
		// A failure that stopped the proposal is the document's error
		// (batch round 32, Fit53).
		if decodeErr == nil && proposed.Error != "" {
			why = proposed.Error
		}
		if why == "" {
			why = "no reason given"
		}
		if len(why) > 300 {
			why = why[:300] + "..."
		}
		if decodeErr == nil && len(proposed.Problems) > 0 && len(proposed.Groups) > 0 {
			return proposed.Groups, fmt.Sprintf("pose review groups exited %d (%s); its proposal is used", code, why)
		}
		return nil, fmt.Sprintf("pose review groups exited %d (%s); each scope is reviewed alone", code, why)
	}
	if decodeErr != nil {
		return nil, "pose review groups printed no readable proposal (" + decodeErr.Error() + "); each scope is reviewed alone"
	}
	return proposed.Groups, ""
}

func (b *reviewBatch) scope(slug string) *reviewBatchScope {
	for i := range b.Scopes {
		if b.Scopes[i].Slug == slug {
			return &b.Scopes[i]
		}
	}
	return nil
}

// rollbackPreparation removes what a failed prepare created: the worktree,
// the branch and, only once both are gone, the preparing record. It returns
// what the cleanup left, "" when nothing: a failed cleanup keeps the record,
// which the next prepare refuses on and `finish --abandon` clears (batch
// round 24, N601).
func rollbackPreparation(root string, b *reviewBatch) string {
	_, _ = batchGit(root, "worktree", "remove", "--force", b.Worktree)
	_, _ = batchGit(root, "branch", "-D", b.Branch)
	left := []string{}
	if _, err := os.Lstat(b.Worktree); err == nil || !errors.Is(err, fs.ErrNotExist) {
		left = append(left, "the worktree "+b.Worktree)
	}
	if _, err := batchGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Branch); err == nil {
		left = append(left, "the branch "+b.Branch)
	}
	if len(left) > 0 {
		return strings.Join(left, " and ")
	}
	if d, derr := batchGitDir(root); derr == nil {
		_ = os.Remove(batchRecordPath(d, b.ID))
	}
	return ""
}

// batchGitDir is the repository's common git directory: the batch's record
// and worktree are local operational state, outside every worktree's status.
func batchGitDir(root string) (string, error) {
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if err != nil {
		return "", fmt.Errorf("git rev-parse --git-common-dir: %w", err)
	}
	return filepath.Join(valcap.GitLine(out), "pose-batches"), nil
}

func batchRecordPath(dir, id string) string { return filepath.Join(dir, id+".json") }

func loadOpenBatch(root string) (*reviewBatch, error) {
	dir, err := batchGitDir(root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	// Every record is looked at: one that does not read hides no open batch
	// after it, and is reported only when no open batch is found. A record
	// is read only as a bounded regular file, so a FIFO cannot stall the
	// lookup (batch round 30, N6).
	var unreadable error
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			if unreadable == nil {
				unreadable = fmt.Errorf("%s is not a regular review batch record", e.Name())
			}
			continue
		}
		// A record above the bound, from an engine that wrote one, is named
		// with how to set it aside (batch round 31, Record).
		if info.Size() > reviewBatchRecordMaxBytes {
			if unreadable == nil {
				unreadable = fmt.Errorf("%s is %d bytes, above the %d a batch record reads; set it aside (`mv %s %s.oversized`), and the next prepare opens a new batch that reviews its scopes again", e.Name(), info.Size(), reviewBatchRecordMaxBytes, shellOperand(path), shellOperand(path))
			}
			continue
		}
		raw, err := posemodel.ReadRegularFileBounded(path, info, reviewBatchRecordMaxBytes)
		if err != nil {
			if unreadable == nil {
				unreadable = err
			}
			continue
		}
		var b reviewBatch
		if err := json.Unmarshal(raw, &b); err != nil || b.Schema != reviewBatchSchema {
			if unreadable == nil {
				unreadable = fmt.Errorf("%s does not read as a review batch", e.Name())
			}
			continue
		}
		if b.State == "open" || b.State == batchPreparing {
			b.restoreSplitFamilies()
			boundGroupNames(&b)
			return &b, nil
		}
		// Only a finished record is closed: a missing or unknown state
		// cannot say the batch is over (batch round 32, N406).
		if b.State != "finished" && unreadable == nil {
			unreadable = fmt.Errorf("%s has the unknown state %q", e.Name(), escapeFindingText(b.State))
		}
	}
	return nil, unreadable
}

// reviewBatchRecordMaxBytes bounds a batch record read.
const reviewBatchRecordMaxBytes = 16 << 20

// batchRecordBytes is the batch record as saveBatch writes it, refused when
// it would be larger than it reads back: the next run or finish could not
// open it (batch round 31, Record).
func batchRecordBytes(b *reviewBatch) ([]byte, error) {
	recorded := b.recordedForm()
	raw, err := json.MarshalIndent(&recorded, "", "  ")
	if err != nil {
		return nil, err
	}
	if int64(len(raw))+1 > reviewBatchRecordMaxBytes {
		return nil, fmt.Errorf("the batch record would be %d bytes, above the %d it reads back; nothing was saved: shorten the longest triage reasons and run again", len(raw)+1, reviewBatchRecordMaxBytes)
	}
	return raw, nil
}

func saveBatch(root string, b *reviewBatch) error {
	dir, err := batchGitDir(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := batchRecordBytes(b)
	if err != nil {
		return err
	}
	tmp := batchRecordPath(dir, b.ID) + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, batchRecordPath(dir, b.ID))
}

// batchStep runs one pose command in dir, in this process, and returns its
// exit code and output.
// batchValidate runs the batch head's validation. In a repository that holds
// the engine, it runs the engine built from the batch head, as pose publish
// does, never the binary the operator ran: the validation is of that head's
// engine, and a validation publish kept for the same engine source carries
// (spec pose-validation-and-review-cost-less R3). Elsewhere it runs in this
// process.
func batchValidate(wt string, args []string) (int, string, string) {
	scratch, err := os.MkdirTemp("", "pose-publish-")
	if err != nil {
		return 1, "", "the batch engine cannot be built: " + err.Error()
	}
	defer os.RemoveAll(scratch)
	release, err := posemodel.HoldScratchOwner(scratch, wt, posemodel.ScratchOwnerPublishOperation)
	if err != nil {
		return 1, "", "the batch engine's scratch owner is not recorded: " + err.Error()
	}
	defer release()
	bin, code, out := buildEngineAt(wt, scratch)
	if code != 0 {
		return code, "", "the engine of the batch head could not be built: " + scrubbedOutputTail(out)
	}
	if bin == "" {
		return batchStep(wt, args...)
	}
	code, out = publishRunner(wt, nil, bin, args...)
	return code, out, ""
}

func batchStep(dir string, args ...string) (int, string, string) {
	out, errOut := &batchCapture{limit: batchStepOutputLimit}, &batchCapture{limit: batchStepOutputLimit}
	code := invocationIn(dir).Main(args, out, errOut)
	if out.truncated || errOut.truncated {
		// A step whose output outgrew the bound is not read as if it were
		// whole: a JSON answer cut short is no answer (batch round 24,
		// prepares N604).
		return max(code, 1), out.String(), errOut.String() + fmt.Sprintf("\nthe output of pose %s exceeded %d bytes and was cut", strings.Join(args, " "), batchStepOutputLimit)
	}
	return code, out.String(), errOut.String()
}

// batchStepOutputLimit bounds what the batch keeps of one step's or one Git
// command's output on each stream (batch round 24, prepares N604).
const batchStepOutputLimit = 16 << 20

// batchCapture keeps at most limit bytes and records that more were
// written; it never fails a write, so the producer runs to its end.
type batchCapture struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (c *batchCapture) Write(p []byte) (int, error) {
	if room := c.limit - c.buf.Len(); len(p) > room {
		c.truncated = true
		c.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return c.buf.Write(p)
}

func (c *batchCapture) String() string { return c.buf.String() }

func batchGit(dir string, args ...string) (string, error) {
	cmd := posemodel.RawHistoryGit(dir, args...)
	out := &batchCapture{limit: batchStepOutputLimit}
	cmd.Stdout, cmd.Stderr = out, out
	err := core.SystemProcesses().Run(cmd)
	if err == nil && out.truncated {
		err = fmt.Errorf("output exceeded %d bytes", batchStepOutputLimit)
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// A batch step commits only what it produced (batch round 20, BP203, N303,
// BR307): the step starts from a clean worktree (requireCleanStep), and
// every path it changed is one of its declared outputs; anything else stops
// it, with nothing committed.

// requireCleanStep refuses to run step over changes no step owns.
func requireCleanStep(dir, step string) error {
	paths, err := stepChanges(dir)
	if err != nil {
		return err
	}
	if len(paths) > 0 {
		return fmt.Errorf("the batch worktree has changes before %s that no batch step produced: %s; nothing was run: inspect them in %s", step, strings.Join(paths, ", "), dir)
	}
	return nil
}

// batchStepOutputs are the instance outputs of a step: a name ending in /
// is a directory, any other an exact file.
func batchStepOutputs(dir string, names ...string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.HasSuffix(n, "/") {
			out = append(out, strings.TrimSuffix(posemodel.InstanceRel(dir, strings.TrimSuffix(n, "/")), "/")+"/")
			// A bundle sealed by scope is kept in its own directory (spec
			// pose-evidence-ledgers-keyed-by-scope R1).
			if n == "review-bundles/" {
				out = append(out, keyedBundlesOutput)
			}
		} else {
			out = append(out, n)
		}
	}
	return out
}

// keyedBundlesOutput names, among a step's outputs, the bundle records kept
// by scope; it is never a path.
const keyedBundlesOutput = "\x00keyed-bundles"

// commitStepUnder commits what a step produced under one trailer.
func commitStepUnder(dir, subject, slug string, outputs []string) (string, error) {
	// A closeout checkpoint a close left is neither committed nor held
	// against the step (batch round 26: the validation after a stopped close
	// was refused over it).
	paths, err := stepChanges(dir)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	unexpected := []string{}
	for _, p := range paths {
		owned := false
		for _, o := range outputs {
			if o == keyedBundlesOutput {
				if rec, ok := posemodel.EvidenceRecordOf(p); ok && rec.Keyed && rec.Kind == posemodel.EvidenceBundle {
					owned = true
					break
				}
				continue
			}
			if ownsStepOutput(o, p) {
				owned = true
				break
			}
		}
		if !owned {
			unexpected = append(unexpected, p)
		}
	}
	if len(unexpected) > 0 {
		return "", fmt.Errorf("the batch step changed paths it does not produce: %s; nothing was committed: inspect them in %s", strings.Join(unexpected, ", "), dir)
	}
	return commitPaths(dir, paths, subject, slug)
}

// lockBatches holds the repository's batch lock, in the common Git
// directory every worktree shares.
func lockBatches(root string) (func(), error) {
	dir, err := batchGitDir(root)
	if err != nil {
		return nil, err
	}
	release, err := posemodel.LockExclusive(filepath.Join(dir, ".lock"))
	if err != nil {
		return nil, fmt.Errorf("another `pose review batch` prepare, run or finish holds the batch lock (%s): wait for it, or use `pose review batch status`", err)
	}
	return release, nil
}

// sealingExecutionPresent refuses a preparation whose seals would name no
// implementation execution: the agent session's reference is not in the
// environment.
func sealingExecutionPresent(root, lead string) error {
	identity, _, err := posemodel.Sealer(cliGovernedStore(root)).SealingIdentity(lead)
	if err != nil {
		return err
	}
	if identity.Vendor == posemodel.ImplementationUnknown || identity.ExecutionDigest == "" {
		return fmt.Errorf("the seals would name no implementation execution: no %s session reference (CLAUDE_CODE_SESSION_ID, CODEX_THREAD_ID or CODEX_SESSION_ID) is in this environment, so no approval could close; prepare the batch from the implementing agent's session, without unsetting its variables in that shell", identity.Vendor)
	}
	return nil
}

// pathOperand passes a relative path as an operand even when it starts with
// a dash, which a command would otherwise read as an option: a results path
// such as --results.json is valid (batch round 32, N401).
func pathOperand(p string) string {
	if strings.HasPrefix(p, "-") {
		return "./" + p
	}
	return p
}

// batchRecordMatchLimit bounds a record the batch reads to tell its run.
const batchRecordMatchLimit = 4 << 20

// commitRecordsUnder commits the worktree's review records under one trailer.
func commitRecordsUnder(dir, subject, slug string, of ...posemodel.ReviewRun) (string, error) {
	paths, err := worktreeChanges(dir)
	if err != nil {
		return "", err
	}
	var records []string
	if len(of) == 0 {
		records, _ = splitReviewRecords(dir, paths)
	}
	// A member's records are its runs': in a parallel pass the other
	// groups' records are committed in their own group's turn, so the
	// record commits follow the group order (batch round 27, parallel N3).
	if len(of) > 0 {
		// The owner match reads a record up to 4 MiB: a JSON record past
		// that is not decoded here first; it stays a candidate the match
		// keeps by its run's name or reports as unresolved (batch round 31,
		// Read6).
		records, _ = splitReviewRecordsWithin(dir, paths, batchRecordMatchLimit)
		var unresolved []string
		records, unresolved = recordsOfRunsChecked(dir, records, of)
		if len(unresolved) > 0 {
			return "", fmt.Errorf("the run that owns %s cannot be told: it is not a regular file of at most 4 MiB that can be read; move it out of the worktree or commit it by hand, then run again", boundedRecordList(unresolved))
		}
		// A record past the match bound was kept by its run's name alone:
		// before it is committed it must still be one JSON object whose
		// identifier is its name, as every other record is (batch round
		// 32, runs N12).
		malformed := []string{}
		for _, r := range records {
			if !oversizedReviewRecordValid(dir, r, batchRecordMatchLimit) {
				malformed = append(malformed, r)
			}
		}
		if len(malformed) > 0 {
			return "", fmt.Errorf("%s is past the 4 MiB a record is matched within and does not read as the record its name says; move it out of the worktree or commit it by hand, then run again", boundedRecordList(malformed))
		}
	}
	return commitPaths(dir, records, subject, slug)
}

// recordsOfRuns keeps the records that belong to the runs: named by a run,
// its bundle or its attempt, or holding a run's id (an attestation, an
// attempt's result); an attempt's directory goes whole when one of its
// files does.
func recordsOfRuns(dir string, records []string, runs []posemodel.ReviewRun) []string {
	kept, _ := recordsOfRunsChecked(dir, records, runs)
	return kept
}

// boundedRecordList names at most five records, escaped.
func boundedRecordList(records []string) string {
	shown := []string{}
	for i, r := range records {
		if i == 5 {
			shown = append(shown, fmt.Sprintf("and %d more", len(records)-5))
			break
		}
		shown = append(shown, escapeFindingText(r))
	}
	return strings.Join(shown, ", ")
}

// recordsOfRunsChecked is recordsOfRuns with the records whose owner cannot
// be told: a name that names no run and a content that cannot be read as a
// bounded regular file, opened without following a link (batch round 28,
// Round3BoundedRead).
func recordsOfRunsChecked(dir string, records []string, runs []posemodel.ReviewRun) ([]string, []string) {
	const recordLimit = batchRecordMatchLimit
	unresolved := []string{}
	seen := map[string]bool{}
	names := []string{}
	for _, r := range runs {
		// A resume's records include its continuation, named by the run
		// it continues.
		for _, n := range []string{r.RunID, r.BundleID, r.Resumes, r.HandsOffFrom} {
			if n != "" {
				names = append(names, n)
			}
		}
	}
	mentions := func(p string) bool {
		for _, n := range names {
			if strings.Contains(p, n) {
				return true
			}
		}
		path := filepath.Join(dir, filepath.FromSlash(p))
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		var raw []byte
		if err == nil && info.Mode().IsRegular() {
			raw, err = posemodel.ReadRegularFileBounded(path, info, recordLimit)
		} else if err == nil {
			err = fmt.Errorf("not a regular file")
		}
		if err != nil {
			if !seen[p] {
				seen[p] = true
				unresolved = append(unresolved, p)
			}
			return false
		}
		for _, r := range runs {
			if r.RunID != "" && bytes.Contains(raw, []byte(r.RunID)) {
				return true
			}
		}
		return false
	}
	attempts := posemodel.InstanceRel(dir, "review-attempts/")
	ownAttempt := map[string]bool{}
	for _, p := range records {
		if rest, ok := strings.CutPrefix(p, attempts); ok && mentions(p) {
			id, _, _ := strings.Cut(rest, "/")
			ownAttempt[id] = true
		}
	}
	out := []string{}
	for _, p := range records {
		if rest, ok := strings.CutPrefix(p, attempts); ok {
			id, _, _ := strings.Cut(rest, "/")
			if ownAttempt[id] {
				out = append(out, p)
			}
			continue
		}
		if mentions(p) {
			out = append(out, p)
		}
	}
	return out, unresolved
}

func cmdReviewBatch(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose review batch prepare --trailer <spec slug> --lead <vendor/model> [--supersede-interrupted] [--json]\n" +
		"       pose review batch run [--agent <name>] [--independence vendor|model|session] [--note-file <path>] [--parallel <n>] [--now] [--json]\n" +
		"       pose review batch dispatch [--trailer <spec slug>] [--lead <vendor/model>] [--agent <name>] [--independence vendor|model|session] [--note-file <path>] [--parallel <n>] [--now] [--apply] [--json]\n" +
		"       pose review batch status [--json]\n" +
		"       pose review batch triage <spec slug> <follow-up> fix|wait --reason <why> [--json]\n" +
		"       pose review batch triage --from <file> [--json]\n" +
		"       pose review batch finish [--abandon] [--json]"
	if len(args) == 0 {
		return usageError(stderr, usage)
	}
	if args[0] == "triage" {
		return cmdReviewBatchTriage(root, args[1:], stdout, stderr)
	}
	opts := map[string]string{}
	flags := map[string]bool{}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--json", "--now", "--supersede-interrupted", "--abandon", "--apply":
			flags[args[i]] = true
		case "--trailer", "--lead", "--agent", "--note-file", "--independence", "--parallel":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				render(io.Discard, stderr).Failure("pose review batch: " + args[i] + " needs a value")
				return usageError(stderr, usage)
			}
			opts[args[i]] = args[i+1]
			i++
		default:
			return usageError(stderr, usage)
		}
	}
	switch args[0] {
	case "prepare", "run", "dispatch", "status", "finish":
	default:
		return usageError(stderr, usage)
	}
	// Each verb takes only its own options: one meant for another verb is
	// refused, not ignored (batch round 26, N805).
	allowed := map[string][]string{
		"prepare":  {"--json", "--supersede-interrupted", "--trailer", "--lead"},
		"run":      {"--json", "--now", "--agent", "--note-file", "--independence", "--parallel"},
		"dispatch": {"--json", "--apply", "--now", "--trailer", "--lead", "--agent", "--note-file", "--independence", "--parallel"},
		"status":   {"--json"},
		"finish":   {"--json", "--abandon"},
	}[args[0]]
	given := []string{}
	for k := range flags {
		given = append(given, k)
	}
	for k := range opts {
		given = append(given, k)
	}
	sort.Strings(given)
	for _, k := range given {
		if !slices.Contains(allowed, k) {
			render(io.Discard, stderr).Failure("pose review batch " + args[0] + ": " + k + " is not an option of " + args[0])
			return usageError(stderr, usage)
		}
	}
	if v, ok := opts["--parallel"]; ok {
		n, perr := strconv.Atoi(v)
		if args[0] != "run" && args[0] != "dispatch" || perr != nil || n < 1 {
			render(io.Discard, stderr).Failure("pose review batch: --parallel takes a positive number of groups, on run and dispatch only")
			return usageError(stderr, usage)
		}
	}
	if opts["--trailer"] != "" {
		if err := posemodel.ValidateSlug(strings.TrimPrefix(opts["--trailer"], "spec:")); err != nil {
			render(io.Discard, stderr).Failure("pose review batch " + args[0] + ": --trailer: " + strings.TrimPrefix(err.Error(), "pose: "))
			return 2
		}
	}
	if args[0] == "prepare" && (opts["--trailer"] == "" || opts["--lead"] == "") {
		render(io.Discard, stderr).Failure("pose review batch prepare: --trailer and --lead are required: the batch's commits carry the trailer, and every seal names the implementing lead")
		return usageError(stderr, usage)
	}
	if args[0] == "dispatch" {
		independence, problem := batchIndependence(root, opts)
		if problem != "" {
			render(stdout, stderr).Failure("pose review batch dispatch: " + problem)
			return 2
		}
		parallel, _ := strconv.Atoi(opts["--parallel"])
		r, err := dispatchReviewBatch(root, dispatchOptions{trailer: strings.TrimPrefix(opts["--trailer"], "spec:"), lead: opts["--lead"], apply: flags["--apply"],
			run: batchRunOptions{agent: opts["--agent"], noteFile: opts["--note-file"], independence: independence, parallel: parallel, now: flags["--now"]}}, stderr)
		return reportDispatch(stdout, stderr, r, err, flags["--json"])
	}
	var b *reviewBatch
	var err error
	// One batch writer at a time per repository: prepare, run and finish
	// read the record and act on it (batch round 14, F01/F02).
	if args[0] != "status" {
		release, lerr := lockBatches(root)
		if lerr != nil {
			err = lerr
		} else {
			defer release()
		}
	}
	// A prepare that finds the previous batch finished collects what its
	// runs left, as that batch's finish does (spec
	// pose-reclaims-its-own-leftovers R3).
	// The collection waits for the prepare to succeed: a prepare its
	// preflight refuses removes nothing, and one that returns no batch
	// would have no result to report the removals in (batch round 32,
	// N10).
	var cleanup *posemodel.AutoCleanup
	collectAfterPrepare := err == nil && args[0] == "prepare" && previousBatchFinished(root)
	if err == nil {
		switch args[0] {
		case "prepare":
			b, err = prepareReviewBatch(root, strings.TrimPrefix(opts["--trailer"], "spec:"), opts["--lead"], flags["--supersede-interrupted"], nil, stderr)
			if collectAfterPrepare && err == nil && b != nil {
				cleanup = collectBatchLeftovers(root, "", stderr)
			}
		case "run":
			independence, problem := batchIndependence(root, opts)
			if problem != "" {
				render(stdout, stderr).Failure("pose review batch run: " + problem)
				return 2
			}
			parallel, _ := strconv.Atoi(opts["--parallel"])
			b, err = runReviewBatch(root, batchRunOptions{agent: opts["--agent"], noteFile: opts["--note-file"], independence: independence, parallel: parallel, now: flags["--now"]}, stderr)
		case "status":
			b, err = loadOpenBatch(root)
			if err == nil && b == nil {
				err = errors.New("no review batch is open; `pose review batch prepare` opens one")
			}
			// Groups recorded as running are running only while a batch
			// command holds the lock: a lock status can take means the pass
			// that recorded them ended (batch round 28, Round3StaleStatus).
			if err == nil && len(b.Running) > 0 {
				if release, lerr := lockBatches(root); lerr == nil {
					release()
					b.RunningAbandoned = true
				}
			}
		case "finish":
			b, err = finishReviewBatch(root, flags["--abandon"])
			if err == nil && b != nil && b.State == "finished" {
				cleanup = collectBatchLeftovers(root, b.ID, stderr)
			}
		}
	}
	if b != nil && cleanup != nil {
		b.Cleanup = cleanup
	}
	if err == nil {
		recordBatchActivity(root, args[0], b, stderr)
	}
	if b != nil && len(b.Scopes) > 0 && args[0] != "finish" {
		projected := *b
		projected.MutationStatus = batchMutationStatuses(root, b)
		b = &projected
	}
	return reportBatch(stdout, stderr, args[0], b, err, flags["--json"])
}

// recordBatchActivity: prepare, run and finish are activity events of the
// batch (spec pose-activity-events-journal R2); status changes nothing.
func recordBatchActivity(root, verb string, b *reviewBatch, stderr io.Writer) {
	kind := map[string]string{"prepare": settingapi.ActivityBatchPrepared, "run": settingapi.ActivityBatchRan, "finish": settingapi.ActivityBatchFinished}[verb]
	if kind == "" || b == nil {
		return
	}
	// The event is keyed by the state the verb left, so two runs that leave
	// the batch open with different members advanced are two events (batch
	// round 19, J07).
	warnActivity(stderr, posemodel.Activities(root, "").RecordActivity(kind, "", map[string]string{"batch": b.ID, "status": b.State}, b.ID, b.State, batchActivityState(b)))
}

// batchIndependence is the --independence given, or why it is refused.
func batchIndependence(root string, opts map[string]string) (string, string) {
	independence, given := opts["--independence"]
	// An unknown level is refused before the run does anything, as pose
	// delegate review refuses it (batch round 26, N38); an empty value given
	// explicitly is no level either (batch round 30, N701).
	if given && !posemodel.ValidReviewerLevel(independence) {
		return "", "--independence takes vendor, model or session"
	}
	// A level weaker than the project's default is refused here too, before
	// any approval is settled or run resumed, as the dispatch refuses it
	// (batch round 27, N401).
	if independence != "" {
		def, err := posemodel.ReviewerIndependenceDefault(root)
		if err != nil {
			return "", err.Error()
		}
		if posemodel.ReviewerLevelBelow(independence, def) {
			return "", "--independence " + independence + " is weaker than the project's default " + def + "; it only raises the level"
		}
	}
	return independence, ""
}

// batchesApproved names the scopes an ended batch recorded approved, or
// skipped as already approved: the scopes that held an approval.
func batchesApproved(root string) map[string]bool {
	held := map[string]bool{}
	dir, err := batchGitDir(root)
	if err != nil {
		return held
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return held
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		raw, err := posemodel.ReadRegularFileBounded(filepath.Join(dir, e.Name()), info, reviewBatchRecordMaxBytes)
		if err != nil {
			continue
		}
		var b reviewBatch
		if json.Unmarshal(raw, &b) != nil || b.Schema != reviewBatchSchema || b.State != "finished" {
			continue
		}
		for _, sc := range b.Scopes {
			// An approval sent back for a follow-up chosen to fix keeps
			// its approval flag while it ends as changes requested (round
			// 45, F3).
			if sc.State == batchApproved || sc.Approved || (sc.State == batchSkipped && strings.HasPrefix(sc.Reason, "already approved")) {
				held[sc.Slug] = true
			}
		}
	}
	return held
}

// previousBatchFinished says whether root holds a batch record and none is
// open: the batch before the one a prepare opens has ended.
func previousBatchFinished(root string) bool {
	if open, err := loadOpenBatch(root); err != nil || open != nil {
		return false
	}
	dir, err := batchGitDir(root)
	if err != nil {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	// Only a record that reads as a finished batch says one ended: any
	// other JSON there is no such proof (batch round 32, N13).
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		raw, err := posemodel.ReadRegularFileBounded(filepath.Join(dir, e.Name()), info, reviewBatchRecordMaxBytes)
		if err != nil {
			continue
		}
		var b reviewBatch
		if json.Unmarshal(raw, &b) == nil && b.Schema == reviewBatchSchema && b.State == "finished" && b.ID != "" {
			return true
		}
	}
	return false
}

// forgetBatchWorktree drops the registration of the batch's own worktree
// once the worktree is gone, and no other registration: a prune would also
// forget a user's worktree on an unmounted volume (batch round 32, N2). A
// registration that is not there, or is locked, is left as it is. The
// removal is never forced: Git forgets a missing worktree's registration
// either way, and refuses a checkout that came back with changes, so no
// edit is deleted (batch round 34, reclaims C6).
//
// Only a registration whose worktree is gone and holds no lock is removed,
// by the check the cleanup's prune uses: a clean checkout remounted at the
// path is never deleted by the removal (batch round 35, reclaims J5).
//
// It returns why a registration still listed was kept, or the removal's
// failure: a recovery says so rather than report a clean end (batch round
// 35, reclaims J12). A registration Git no longer lists is no failure.
func forgetBatchWorktree(root, worktree string) error {
	if _, err := worktreeAdminDir(root, worktree); err != nil {
		return nil
	}
	// Its name is reserved for the removal: the worktree is a sibling of
	// the project, whose parent no file can hold (batch round 37, reclaims
	// S4).
	if out, err := removeGoneRegistration(root, worktree); err != nil {
		if len(out) > 0 {
			return fmt.Errorf("the registration of %s could not be removed: %w: %s", worktree, err, sanitizeGitDiagnostic(strings.TrimSpace(string(out))))
		}
		return fmt.Errorf("the registration of %s could not be removed: %w", worktree, err)
	}
	return nil
}

// removalID is a fresh identity for one recorded removal.
func removalID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(core.SystemClock().Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}

// collectBatchLeftovers collects under TMPDIR what housekeeping.auto_cleanup
// allows and records each removal in the activity journal, keyed by the
// batch that ended (by the directory when a prepare collects).
func collectBatchLeftovers(root, batch string, stderr io.Writer) *posemodel.AutoCleanup {
	store := posemodel.ProjectRead{Root: root}
	mode, policyErr := posemodel.HousekeepingAutoCleanupMode(root)
	skipped := &posemodel.AutoCleanup{Mode: mode, Removed: []posemodel.Leftover{}}
	if policyErr != nil {
		skipped.Note = policyErr.Error()
		return skipped
	}
	round, err := posemodel.BeginMaintenance(root)
	if err != nil {
		skipped.Note = err.Error()
		return skipped
	}
	if round == nil {
		return skipped
	}
	// A removal's intent is written before it runs and dropped once its
	// record is journaled: a failed append, or a stop between the removal
	// and its record, leaves the intent, which the next collection
	// journals (batch round 35, reclaims J9). Its deletion is finished
	// only where the setting lets the flow collect, and counted with this
	// collection's (batch round 38, reclaims W5).
	activity := posemodel.Activities(store.Root, store.Federation.ProjectID)
	resumed := reconcileRemovalIntents(store.Root, activity, round.Mode, stderr, round)
	// An aside an unsettled intent names is its removal's alone: no new
	// removal takes it under another identity (batch round 38, reclaims
	// W7).
	reserved := pendingRemovalAsides(root)
	// Each removal is journaled as it succeeds, before the next starts
	// (batch round 34, reclaims C21).
	result := posemodel.CollectMaintenance(round, root, "", core.SystemClock().Now(), func(e posemodel.Leftover) (posemodel.LeftoverRemoval, func(bool), error) {
		if reserved[filepath.Base(e.Path)] {
			return posemodel.LeftoverRemoval{}, nil, posemodel.ErrLeftoverReserved
		}
		// Each removal carries its own identity: the same resumed name
		// removed again at an unchanged HEAD is a second record, not a
		// repeat of the first (batch round 32, N12). Its aside is named
		// by it, and the intent records once the aside is verified, so a
		// recovery acts on that aside only and needs no inode (batch
		// round 38, reclaims W1 and W6).
		id := removalID()
		intent := removalIntent{Removal: id, Family: e.Family, Entry: filepath.Base(e.Path), Path: e.Path, Bytes: e.Bytes, Batch: batch, Aside: posemodel.CollectingName(filepath.Base(e.Path), id[:12]), Basis: e.Basis}
		if err := writeRemovalIntent(root, intent); err != nil {
			return posemodel.LeftoverRemoval{}, nil, fmt.Errorf("its removal cannot be recorded first: %w", err)
		}
		how := posemodel.LeftoverRemoval{Suffix: id[:12], Owner: root, Removal: id, Verified: func(identity string) error {
			intent.Verified, intent.AsideIdentity = true, identity
			return writeRemovalIntent(root, intent)
		}}
		return how, func(removed bool) {
			if !removed {
				_ = dropRemovalIntent(root, intent.Removal)
				return
			}
			// The removal is recorded done before it is journaled: a
			// directory a resume recreates at the name before the next
			// reconciliation does not cancel the record (batch round 36,
			// reclaims K4).
			intent.Completed = true
			_ = writeRemovalIntent(root, intent)
			if journalRemoval(activity, intent, stderr) {
				_ = dropRemovalIntent(root, intent.Removal)
			}
		}, nil
	})
	for _, e := range resumed {
		result.Removed = append(result.Removed, e)
		result.Freed += e.Bytes
	}
	round.Finish(&result)
	return &result
}

// removalIntent is a removal written down before it runs.
type removalIntent struct {
	Removal   string `json:"removal"`
	Family    string `json:"family"`
	Entry     string `json:"entry"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	Batch     string `json:"batch,omitempty"`
	Completed bool   `json:"completed,omitempty"`
	// Identity is the removed directory's device and inode, in an intent
	// an engine before Aside wrote (batch round 37, reclaims S5).
	Identity string `json:"identity,omitempty"`
	// Aside is the exact name the removal moves the entry to, and
	// Verified says the aside was proven the tree the scan judged before
	// its deletion began (batch round 38, reclaims W1 and W6).
	Aside    string `json:"aside,omitempty"`
	Verified bool   `json:"verified,omitempty"`
	// AsideIdentity is the identity of the aside verified, the only
	// object a recovery deletes (batch round 39, reclaims Z1); Basis is
	// what the collection stood on, owner or retention, which the mode at
	// the recovery must still allow (Z4).
	AsideIdentity string `json:"aside_identity,omitempty"`
	Basis         string `json:"basis,omitempty"`
}

// removalIntentMaxBytes bounds an intent record when read.
const removalIntentMaxBytes = 4 << 10

var removalIDPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// reviewBatchIDPattern is the form prepare gives a batch ID.
var reviewBatchIDPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}-[0-9a-f]{8}$`)

// valid says whether the intent is one this engine writes: a fresh removal
// ID, an engine leftover's name of its family, and a path of that name.
func (i removalIntent) valid() bool {
	// The family must be one the engine names: an unknown entry's empty
	// family would equal an omitted one (batch round 37, reclaims S7).
	return removalIDPattern.MatchString(i.Removal) && i.Entry != "" && i.Family != "" && posemodel.LeftoverFamilyOf(i.Entry) == i.Family &&
		filepath.IsAbs(i.Path) && filepath.Base(i.Path) == i.Entry && i.Bytes >= 0 && (i.Batch == "" || reviewBatchIDPattern.MatchString(i.Batch)) &&
		(i.Aside == "" || i.Aside == posemodel.CollectingName(i.Entry, i.Removal[:12])) && (!i.Verified || i.Aside != "")
}

// openRemovalIntents opens the intents' directory through the instance's
// root: a link inside the instance never leads the writes, reads or
// removals elsewhere (batch round 36, reclaims K6).
func openRemovalIntents(root string, create bool) (*os.Root, error) {
	instance, err := os.OpenRoot(posemodel.InstancePath(root, ""))
	if err != nil {
		return nil, err
	}
	defer instance.Close()
	if create {
		if err := instance.MkdirAll("housekeeping/removals", 0o700); err != nil {
			return nil, err
		}
	}
	return instance.OpenRoot("housekeeping/removals")
}

func writeRemovalIntent(root string, intent removalIntent) error {
	if !intent.valid() {
		return fmt.Errorf("the removal of %s cannot be described", intent.Path)
	}
	dir, err := openRemovalIntents(root, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	raw, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	name := intent.Removal + ".json"
	tmp := "." + name + ".tmp"
	_ = dir.Remove(tmp)
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		_ = dir.Remove(tmp)
	}
	return err
}

func dropRemovalIntent(root, removal string) error {
	dir, err := openRemovalIntents(root, false)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Remove(removal + ".json")
}

// readRemovalIntent reads one intent, bounded, as a regular file of the
// intents' directory.
func readRemovalIntent(dir *os.Root, name string) (removalIntent, bool) {
	var intent removalIntent
	f, err := dir.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return intent, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > removalIntentMaxBytes {
		return intent, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, removalIntentMaxBytes+1))
	if err != nil || len(raw) > removalIntentMaxBytes || json.Unmarshal(raw, &intent) != nil || !intent.valid() || intent.Removal+".json" != name {
		return removalIntent{}, false
	}
	return intent, true
}

// journalRemoval records a removal, and reports whether it was recorded.
func journalRemoval(activity posemodel.ActivityWriter, intent removalIntent, stderr io.Writer) bool {
	payload := map[string]string{"family": intent.Family, "entry": intent.Entry, "bytes": strconv.FormatInt(intent.Bytes, 10), "removal": intent.Removal}
	if intent.Batch != "" {
		payload["batch"] = intent.Batch
	}
	err := activity.RecordActivity(settingapi.ActivityLeftoverCollected, "", payload, intent.Batch, intent.Entry, intent.Removal)
	warnActivity(stderr, err)
	return err == nil
}

// removalJournaled reports whether the journal already holds the removal:
// an event's identity includes the head, so a replay after a commit is
// recognized by the removal's own ID (batch round 36, reclaims K5). ok is
// false when the journal cannot be read.
func removalJournaled(root, removal string) (journaled, ok bool) {
	events, err := posemodel.ReadActivity(root, posemodel.ActivityFilter{})
	if err != nil {
		return false, false
	}
	for _, e := range events {
		if e.Kind == settingapi.ActivityLeftoverCollected && e.Payload["removal"] == removal {
			return true, true
		}
	}
	return false, true
}

// removalIntentNames lists the intents' file names.
func removalIntentNames(dir *os.Root) []string {
	f, err := dir.Open(".")
	if err != nil {
		return nil
	}
	defer f.Close()
	// Every page is read: a page of records that are not intents never
	// hides the ones after it (batch round 38, reclaims W17).
	names := []string{}
	for {
		entries, err := f.ReadDir(1024)
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
				names = append(names, e.Name())
			}
		}
		if err != nil {
			return names
		}
	}
}

// pendingRemovalAsides are the asides that root's unsettled intents name.
func pendingRemovalAsides(root string) map[string]bool {
	out := map[string]bool{}
	dir, err := openRemovalIntents(root, false)
	if err != nil {
		return out
	}
	defer dir.Close()
	for _, name := range removalIntentNames(dir) {
		if intent, ok := readRemovalIntent(dir, name); ok && !intent.Completed && intent.Aside != "" {
			out[intent.Aside] = true
		}
	}
	return out
}

// reconcileRemovalIntents settles the intents an earlier collection left,
// for entries of the trusted temporary directory only (batch round 38,
// reclaims W1). One recorded done is journaled, once. One that named its
// aside is settled by it: an aside never verified is put back, one
// verified is deleted when destroy allows, and the removal is journaled
// when the directory went. An intent from an engine before the aside was
// named is judged by its identity, and nothing is deleted for it. It
// returns the removals journaled now.
func reconcileRemovalIntents(root string, activity posemodel.ActivityWriter, mode string, stderr io.Writer, round *posemodel.MaintenanceRound) []posemodel.Leftover {
	deletedNow := []posemodel.Leftover{}
	dir, err := openRemovalIntents(root, false)
	if err != nil {
		return deletedNow
	}
	defer dir.Close()
	trusted := filepath.Clean(os.TempDir())
	for _, name := range removalIntentNames(dir) {
		if !round.Admit() {
			break
		}
		intent, ok := readRemovalIntent(dir, name)
		if !ok || filepath.Dir(intent.Path) != trusted {
			continue
		}
		switch {
		case intent.Completed:
			// Counted by the collection that deleted it: only its record
			// is left to journal (batch round 39, reclaims Z5).
		case intent.Aside != "":
			// The mode now must still allow what the collection stood on:
			// a retention removal is not finished under proven (batch
			// round 39, reclaims Z4).
			destroy := mode == settingapi.AutoCleanupRetention || (mode == settingapi.AutoCleanupProven && intent.Basis == posemodel.LeftoverBasisOwner)
			if destroy && !round.Reserve(intent.Bytes) {
				continue
			}
			outcome, err := posemodel.SettleInterruptedCollection(trusted, intent.Path, intent.Aside, intent.AsideIdentity, intent.Verified, destroy)
			if err != nil {
				// Said, not dropped: the entry stays reserved until its
				// removal settles (batch round 39, reclaims Z17).
				warnActivity(stderr, fmt.Errorf("the interrupted removal of %s is not settled: %w", intent.Path, err))
				continue
			}
			if outcome == posemodel.SettleKept {
				continue
			}
			if outcome == posemodel.SettlePutBack {
				_ = dir.Remove(name)
				continue
			}
			// Counted only when this pass deleted it: an aside already gone
			// was deleted, and counted, by an earlier pass whose record of
			// it was not saved, so a replay never counts it again, whatever
			// the mode (batch round 40, reclaims N2). It is recorded done
			// before its journal is appended (batch round 39, reclaims Z5),
			// and a record that cannot be saved is said.
			if outcome == posemodel.SettleDeleted {
				deletedNow = append(deletedNow, posemodel.Leftover{Family: intent.Family, Path: intent.Path, Bytes: intent.Bytes, Decision: posemodel.LeftoverCollect, Reason: "an interrupted removal, finished"})
			}
			intent.Completed = true
			if err := writeRemovalIntentOf(root, intent); err != nil {
				warnActivity(stderr, fmt.Errorf("the finished removal of %s could not be recorded done: %w; the next collection records it without counting it again", intent.Path, err))
				continue
			}
		default:
			if info, err := os.Lstat(intent.Path); err == nil {
				if intent.Identity == "" || posemodel.FileIdentity(info) == intent.Identity {
					_ = dir.Remove(name)
					continue
				}
				// Another directory at the name: the one removed is gone,
				// and its removal is recorded.
			} else if !errors.Is(err, os.ErrNotExist) {
				continue
			}
		}
		journaled, ok := removalJournaled(root, intent.Removal)
		if !ok {
			continue
		}
		if journaled || journalRemovalOf(activity, intent, stderr) {
			_ = dir.Remove(name)
		}
	}
	return deletedNow
}

// writeRemovalIntentOf saves a recovered removal's record; tests stand in
// a failed save.
var writeRemovalIntentOf = writeRemovalIntent

// journalRemovalOf appends a recovered removal's record; tests stand in a
// failed append.
var journalRemovalOf = journalRemoval

// reportBatch renders a batch verb's result, as text or JSON.
func reportBatch(stdout, stderr io.Writer, command string, b *reviewBatch, err error, asJSON bool) int {
	if asJSON {
		doc := map[string]any{"schema": reviewBatchSchema + "/result", "command": command}
		if b != nil {
			doc["batch"] = b
			doc["next_action"] = batchNextAction(b)
			// The guidance the human renderer prints goes with the
			// follow-ups in JSON too (batch round 14, runs F10).
			for _, s := range b.Scopes {
				if len(s.FollowUps) > 0 || len(s.Triage) > 0 {
					doc["follow_up_guidance"] = reviewFollowUpGuidance()
					break
				}
			}
			if odd := batchVerdictsWithoutBlocker(b); len(odd) > 0 {
				doc["verdicts_without_blocker"] = odd
				// Whether they are against an adopted rule is said too
				// (batch round 34, convergence NStatus).
				doc["verdicts_against_convergence_rule"] = batchConvergenceAdopted(b)
			}
		}
		if err != nil {
			doc["error"] = err.Error()
		}
		if writeJSON(stdout, doc) != 0 || err != nil {
			return 1
		}
		return 0
	}
	out := render(stdout, stderr)
	if b != nil {
		renderBatch(out, b)
	}
	if err != nil {
		out.Failure("pose review batch " + command + ": " + err.Error())
		return 1
	}
	return 0
}

func renderBatch(out interface{ Field(string, string) }, b *reviewBatch) {
	out.Field("review_batch.id", b.ID)
	for _, status := range b.MutationStatus {
		out.Field("review_batch.mutation", status.String())
	}
	out.Field("review_batch.state", b.State)
	out.Field("review_batch.worktree", b.Worktree)
	if c := b.Cleanup; c != nil {
		out.Field("review_batch.cleanup.mode", c.Mode)
		if c.Mode != settingapi.AutoCleanupOff {
			out.Field("review_batch.cleanup.removed", fmt.Sprintf("%d (%s)", len(c.Removed), humanBytes(c.Freed)))
		}
		if c.Unproven > 0 {
			out.Field("review_batch.cleanup.unproven", fmt.Sprintf("%d kept without an owner file; pose cleanup --apply collects them past the retention", c.Unproven))
		}
		for _, f := range c.Failed {
			out.Field("review_batch.cleanup.failed", f)
		}
		for _, p := range c.Problems {
			out.Field("review_batch.cleanup.kept", p+"; kept, not judged")
		}
		if c.Note != "" {
			out.Field("review_batch.cleanup.note", c.Note)
		}
	}
	out.Field("review_batch.branch", b.Branch)
	if b.Head != "" {
		out.Field("review_batch.head", b.Head)
	}
	if b.GroupsNote != "" {
		out.Field("review_batch.groups_note", b.GroupsNote)
	}
	// The parallelism in use and the groups under way (spec
	// pose-review-batch-runs-groups-in-parallel R5).
	if b.Parallel > 0 {
		out.Field("review_batch.parallel", strconv.Itoa(b.Parallel))
	}
	if len(b.Running) > 0 {
		if b.RunningAbandoned {
			out.Field("review_batch.running", "none: "+strings.Join(b.Running, ", ")+" were recorded by a pass that ended; `pose review batch run` settles them")
		} else {
			out.Field("review_batch.running", strings.Join(b.Running, ", "))
		}
	}
	for _, g := range b.Groups {
		if g.Reason != "" {
			out.Field("review_batch.group."+g.Name, strings.Join(g.Members, ", ")+" — "+g.Reason)
		}
	}
	for _, s := range b.Scopes {
		line := s.State
		if s.Group != "" {
			line += " group=" + s.Group
		}
		if s.Run != "" {
			line += " run=" + s.Run
		}
		if s.ResetAt != "" {
			line += " reset_at=" + s.ResetAt
		}
		if s.Reason != "" {
			line += " — " + s.Reason
		}
		out.Field("review_batch.scope."+s.Slug, line)
		for _, id := range s.RecoveryStashes {
			out.Field("review_batch.recovery."+s.Slug, batchStashNote(b.Worktree, id))
		}
		for _, f := range s.Triage {
			// The decision reason is a person's text: escaped as finding
			// text is, so it cannot add lines or drive the terminal (batch
			// round 24, asks-disposition N604).
			line := f.ID + " " + f.Severity + " " + escapeFindingText(f.Text)
			if f.Disposition != "" {
				line += " [" + escapeFindingText(f.Disposition) + ": " + escapeFindingText(f.Reason) + "]"
			} else {
				line += " [no decision]"
			}
			out.Field("review_batch.follow_up."+s.Slug, line)
		}
		if len(s.Triage) == 0 {
			for _, f := range s.FollowUps {
				out.Field("review_batch.follow_up."+s.Slug, f)
			}
		}
	}
	for _, s := range b.Scopes {
		if len(s.FollowUps) > 0 || len(s.Triage) > 0 {
			out.Field("review_batch.follow_up_guidance", reviewFollowUpGuidance())
			break
		}
	}
	// The verdict is called inconsistent with the convergence rule only
	// where the project adopted one (batch round 33, N4).
	adopted := batchConvergenceAdopted(b)
	for _, slug := range batchVerdictsWithoutBlocker(b) {
		if adopted {
			out.Field("review_batch.verdict_without_blocker."+slug, tr("the review asked for changes and named no blocker, against the convergence rule: what does not block is a follow-up; read its findings, judge each follow-up on its merit, and say the inconsistency in the next round",
				"a revisão pediu mudanças sem nomear bloqueante, contra a regra de convergência: o que não bloqueia é follow-up; leia os achados, julgue cada follow-up pelo mérito e aponte a inconsistência na próxima rodada"))
		} else {
			out.Field("review_batch.verdict_without_blocker."+slug, tr("the review asked for changes and named no blocker: read its findings and judge each follow-up on its merit",
				"a revisão pediu mudanças sem nomear bloqueante: leia os achados e julgue cada follow-up pelo mérito"))
		}
	}
	out.Field("review_batch.next_action", batchNextAction(b))
}

// batchConvergenceAdopted reports whether the project's review policy, as
// the batch's worktree holds it, declares a convergence rule.
func batchConvergenceAdopted(b *reviewBatch) bool {
	if b == nil || b.Worktree == "" {
		return false
	}
	policy, err := (posemodel.ReviewSettings{Root: b.Worktree}).GetReviewPolicy()
	return err == nil && policy.Convergence != nil
}

// batchVerdictsWithoutBlocker names the members whose recorded conclusion
// asked for changes with no blocker: a verdict the convergence rule does not
// explain, which the lead is told about rather than left to notice (spec
// pose-review-convergence-rule-in-the-flow R3). A member the triage sent
// back from an approval, or whose conclusion could not be read, is not one.
func batchVerdictsWithoutBlocker(b *reviewBatch) []string {
	var out []string
	for _, s := range b.Scopes {
		if s.State == batchChangesRequested && s.Run != "" && !s.Approved && !s.FollowUpsUnknown && len(s.Blockers) == 0 {
			out = append(out, s.Slug)
		}
	}
	return out
}

// Old batches can still contain approvals held under the previous
// dependency policy. Only a named dependency with changes blocks a retry.
func blockedApproval(b *reviewBatch, reason string) bool {
	_, names, ok := strings.Cut(reason, "waits for its dependencies: ")
	if !ok {
		return false
	}
	names, _, _ = strings.Cut(names, ";")
	for _, name := range strings.Split(names, ",") {
		// Earlier batches rendered each dependency as "slug (status)".
		name, _, _ = strings.Cut(strings.TrimSpace(name), " (")
		name = strings.TrimPrefix(name, "spec:")
		if dep := b.scope(name); dep != nil && dep.State == batchChangesRequested {
			return true
		}
	}
	return false
}

func groupSettled(b *reviewBatch, g *reviewBatchGroup) bool {
	for _, slug := range g.Members {
		s := b.scope(slug)
		if s == nil {
			return false
		}
		if memberOfGroup(s, g.Name) && s.State != batchApproved && s.State != batchClosed && s.State != batchChangesRequested {
			return false
		}
	}
	return true
}

// batchNextAction names the command that moves the batch on (R5).
func batchNextAction(b *reviewBatch) string {
	if b.State == batchPreparing {
		return errPreparing(b).Error()
	}
	if b.State != "open" {
		return "the batch is finished"
	}
	pending, limited := false, ""
	for _, g := range b.Groups {
		if !g.Done {
			pending = true
		}
	}
	for _, s := range b.Scopes {
		// A member the run did not start for the limit holds the reset
		// too: the advice is to wait or use --now, not to run the rest
		// (batch round 26, ResetAdvice5).
		if s.State == batchInterrupted || (s.State == batchNotStarted && (s.ResetAt != "" || s.UsageLimited)) {
			pending = true
			// A reset already past no longer limits the reviewer: the next
			// run resumes the scope (batch round 15).
			// The run stops while any member's reset is ahead, so the advice
			// is the latest of them, not the last scope's (batch round 28,
			// Round3ResetAdvice).
			if at, err := time.Parse(time.RFC3339Nano, s.ResetAt); err == nil && at.After(core.SystemClock().Now()) {
				if prev, perr := time.Parse(time.RFC3339Nano, limited); limited == "" || perr != nil || at.After(prev) {
					limited = s.ResetAt
				}
			}
		}
	}
	for _, s := range b.Scopes {
		if len(s.FollowUps) > 0 && len(s.Triage) == 0 {
			return "follow-ups of " + s.Slug + " were recorded before triage: run `pose review batch run` to read them again from the conclusion"
		}
	}
	closing := []string{}
	blocked := false
	for _, s := range b.Scopes {
		if s.State == batchFailed && (s.Group != "" || s.Run != "" || strings.Contains(s.Reason, "conclusion")) && !s.FollowUpsUnknown {
			return "inspect the failed review of " + s.Slug + ": " + s.Reason + "; resolve the failure before completing the batch"
		}
		if s.State == batchApproved && len(s.undecided()) == 0 {
			if blockedApproval(b, s.Reason) {
				blocked = true
				continue
			}
			closing = append(closing, s.Slug)
		}
	}
	triage := triageNextAction(b)
	// With no triage open, a verdict against the adopted rule is still said
	// beside the run or close instruction (batch round 35, convergence
	// Mixed4); the triage advice says it itself.
	if triage == "" && (pending || limited != "" || len(closing) > 0) {
		triage = convergenceInconsistencyNote(b)
	}
	switch {
	case blocked && !pending && triage == "":
		return "fix " + strings.Join(fixList(b), "; ") + " before retrying dependent approvals"
	case len(closing) > 0 && limited == "" && !pending:
		// The triage another scope still owes is said beside the close
		// retry (batch round 24, N602).
		action := "`pose review batch run` closes the approved " + strings.Join(closing, ", ") + ", whose close stopped"
		if triage != "" {
			action += "; meanwhile, " + triage
		}
		return action
	case limited != "":
		action := "the reviewer is limited until " + limited + ": `pose review batch run` after it, or `pose review batch run --now` if the agent is available again"
		if triage != "" {
			action += "; meanwhile, " + triage
		}
		return action
	case pending:
		action := "`pose review batch run` reviews the remaining groups"
		if triage != "" {
			action += "; meanwhile, " + triage
		}
		return action
	case triage != "":
		return triage
	default:
		action := "every group is reviewed and every follow-up has a decision: "
		if fix := fixList(b); len(fix) > 0 {
			// A named blocker is rechecked before it is fixed: the rule
			// decides what blocks, and the rest is judged on its merit
			// (batch round 33, N2).
			recheck := "recheck each named blocker against the reviewer's severity and impact, "
			if batchConvergenceAdopted(b) {
				recheck = "recheck each named blocker against the review policy's convergence rule (what it says blocks is fixed; anything else is a follow-up), "
			}
			action += recheck + "judge every follow-up on its merit, and fix " + strings.Join(fix, "; ") + ", recording the follow-ups that wait under ### Follow-ups with their reason; then "
		}
		return action + "`pose review batch finish` brings the batch into " + b.Origin
	}
}

func newBatchID() string {
	var raw [4]byte
	_, _ = rand.Read(raw[:])
	return core.SystemClock().Now().UTC().Format("20060102T150405") + "-" + hex.EncodeToString(raw[:])
}

// prepareReviewBatch is R1–R5 of pose-review-batch-prepares-in-a-worktree.
// leaveOut names scopes an automated dispatch does not seal, with the reason.
func prepareReviewBatch(root, trailer, lead string, supersede bool, leaveOut map[string]string, stderr io.Writer) (retBatch *reviewBatch, retErr error) {
	if open, err := loadOpenBatch(root); err != nil {
		return nil, err
	} else if open != nil {
		if open.State == batchPreparing {
			return open, errPreparing(open)
		}
		return open, errors.New("batch " + open.ID + " is still open: `pose review batch run` continues it, `pose review batch finish` ends it")
	}
	// The seals need the implementing execution; without it every approval
	// is refused after the whole validation ran, so the preparation stops
	// before it starts (spec pose-engine-diagnoses-operating-pitfalls R1).
	if err := sealingExecutionPresent(root, lead); err != nil {
		return nil, err
	}
	origin, err := batchGit(root, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return nil, errors.New("the batch starts from a branch, and HEAD is detached")
	}
	base, err := batchGit(root, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	dir, err := batchGitDir(root)
	if err != nil {
		return nil, err
	}
	_ = dir
	top, err := batchGit(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	// A new validation supersedes the bundle of every interrupted run: one
	// still resumable is resumed first, or given up explicitly (batch round
	// 14).
	if !supersede {
		origin := cliGovernedStore(root)
		runs, _ := posemodel.ReviewRuns(origin).ListReviewRuns("")
		specs, _ := posemodel.Specs(origin).List("in-progress", "")
		held := []string{}
		for _, spec := range specs {
			if run := resumableRun(runs, "spec:"+spec.Slug); run != nil && canResume(posemodel.DispatchPlans(origin), run.RunID) {
				held = append(held, run.RunID+" ("+spec.Slug+")")
			}
		}
		if len(held) > 0 {
			return nil, fmt.Errorf("%d interrupted run(s) can still resume: %s; a new batch's validation would supersede their bundles and lose their work. Resume them first (`pose delegate resume <run>`, or `pose review batch run` in the open batch), or prepare with --supersede-interrupted to seal those scopes anew", len(held), strings.Join(held, ", "))
		}
	}
	id := newBatchID()
	// The worktree sits beside the repository, not inside it: nothing of it
	// shows in the origin's status, and no tool reads it as a dot directory.
	worktree := filepath.Join(filepath.Dir(top), "."+filepath.Base(top)+".pose-batch-"+id)
	// The batch is preparing until its inventory is complete: a prepare
	// that stopped leaves a record run and finish refuse (batch round 20,
	// BP201).
	b := &reviewBatch{Schema: reviewBatchSchema, ID: id, State: batchPreparing, Branch: "pose-batch/" + id, Worktree: worktree, Origin: origin, BaseCommit: base, Trailer: trailer, Lead: lead, CreatedAt: core.SystemClock().Now().UTC().Format(time.RFC3339)}
	// A preparation that fails before sealing leaves nothing worth keeping:
	// the worktree, the branch and the record go, and a new prepare can run.
	// The cleanup is in place before the worktree is created, so a failure
	// of the creation or of the first save leaves nothing either (batch
	// round 14, prepares F02).
	sealing := false
	defer func() {
		if retErr != nil && !sealing {
			if left := rollbackPreparation(root, b); left != "" {
				retErr = fmt.Errorf("%w; the cleanup left %s, so the preparing record is kept: `pose review batch finish --abandon` removes them", retErr, left)
				return
			}
			retBatch = nil
		}
	}()
	// The preparing record is saved before the worktree exists: a prepare
	// stopped between the two leaves a batch the next prepare recognizes
	// and `finish --abandon` removes (batch round 23, N501).
	if err := saveBatch(root, b); err != nil {
		return b, err
	}
	if _, err := batchGit(root, "worktree", "add", "-q", "-b", b.Branch, b.Worktree, base); err != nil {
		return b, err
	}
	wt := b.Worktree
	progress := render(io.Discard, stderr)
	// A current approval is closed before the batch's validation, which
	// would supersede the results it was given on (batch round 14, prepares
	// F04); one whose close stops is reported, not reviewed again.
	approvedBefore := map[string]*reviewBatchScope{}
	// The scopes that held an approval in an ended batch are told why it
	// was not carried, when they are sealed again (spec
	// pose-approval-outlives-other-specs-changes R2).
	heldBefore := batchesApproved(root)
	if specs, err := posemodel.Specs(cliGovernedStore(wt)).List("in-progress", ""); err == nil {
		approving := cliGovernedStore(wt)
		for _, spec := range specs {
			if spec.Slug == trailer || !batchApprovalHolds(posemodel.Verification(approving), "spec:"+spec.Slug) {
				continue
			}
			// An approval whose follow-ups no batch decided is not closed
			// over them: R3 closes an approval once each has a disposition
			// (batch round 23, N501).
			n, readErr := approvalFollowUps(posemodel.Verification(approving), wt, "spec:"+spec.Slug)
			if readErr != nil {
				return b, readErr
			}
			if n > 0 || len(approvalFixes(posemodel.Verification(approving), wt, "spec:"+spec.Slug)) > 0 {
				continue
			}
			scope := &reviewBatchScope{Slug: spec.Slug, State: batchApproved}
			progress.Hint("pose review batch: closing the approved " + spec.Slug + " before the validation")
			closeApproved(wt, scope)
			approvedBefore[spec.Slug] = scope
		}
	}
	// One validation at the batch head, into the results the closeout gates
	// read (results_path), committed under the batch's trailer.
	policy, err := posemodel.LoadDeliveryPolicy(wt)
	if err != nil {
		return b, err
	}
	results := policy.ResultsPath
	if results == "" {
		results = posemodel.InstanceRel(wt, "results/delivery-validation.json")
	}
	progress.Hint("pose review batch: validating at " + base[:12])
	progress.Hint("pose review batch: reuse the current index for planning and rebuild once after recording validation, because the new commit changes indexed evidence")
	if err := cleanForValidation(wt); err != nil {
		return b, err
	}
	// The validation writes its results; the index writes the instance
	// indexes and any generated index copy a distributed tree keeps.
	validationOutputs := append(batchStepOutputs(wt, results, "indexes/"), generatedIndexCopies(wt)...)
	// A whole run kept at an ancestor of the batch head seeds the results,
	// and the validation carries what the change since did not touch: only
	// the modules it touched run again (spec
	// pose-review-batch-prepare-reuses-and-parallelizes R1). Without a kept
	// run, or when the carry does not apply, the validation runs whole.
	validateArgs := []string{"validate", "--strict", "--json-out", pathOperand(results)}
	if policy.ResultsPath != "" {
		if seeded := seedValidationCarry(wt, results, "strict"); seeded != "" {
			// The seed is offered, not promised: validate --carry checks the
			// matrix and the engine first and runs whole when they differ,
			// and its results say which (batch round 29, CarrySignal).
			progress.Hint("pose review batch: offering the validation kept at " + seeded[:12] + " to carry; the results record whether it was used")
			validateArgs = append(validateArgs, "--carry")
		}
	}
	if len(validateArgs) == 4 {
		progress.Hint("pose review batch: run the matrix in full because no retained validation was selected")
	} else {
		progress.Hint("pose review batch: carry unchanged modules for spec prose edits only when the matrix, engine and declared inputs still match. Recheck affected modules for code changes")
	}
	{
		code, out, errOut := batchValidate(wt, validateArgs)
		for _, line := range strings.Split(out+"\n"+errOut, "\n") {
			if strings.HasPrefix(line, "[carry] ") {
				progress.Hint(line)
			}
		}
		if code != 0 {
			return b, fmt.Errorf("the batch validation failed (%d): %s%s", code, lastLine(strings.TrimSpace(out+"\n"+errOut)), failedSteps(out+"\n"+errOut))
		}
	}
	// The results are committed first and the index regenerated once, from
	// that commit: an index before it would be rewritten right after (spec
	// pose-review-batch-prepare-reuses-and-parallelizes R2).
	if _, err := commitStepUnder(wt, "chore(pose): record the batch validation at the batch head", trailer, validationOutputs); err != nil {
		return b, err
	}
	if code, out, errOut := batchStep(wt, "index"); code != 0 {
		return b, fmt.Errorf("pose index failed: %s", lastLine(strings.TrimSpace(out+"\n"+errOut)))
	}
	if _, err := commitStepUnder(wt, "chore(pose): regenerate indexes after the batch validation", trailer, validationOutputs); err != nil {
		return b, err
	}
	// Seal every in-progress scope still to review (R2).
	if err := requireCleanStep(wt, "the seals"); err != nil {
		return b, err
	}
	sealing = true
	store := cliGovernedStore(wt)
	specs, err := posemodel.Specs(store).List("in-progress", "")
	if err != nil {
		return b, err
	}
	runs, _ := posemodel.ReviewRuns(store).ListReviewRuns("")
	sort.Slice(specs, func(i, j int) bool { return specs[i].Slug < specs[j].Slug })
	// One catalogue read for every candidate, not one per candidate (batch
	// round 28, TraceCatalogue).
	lookupSpec, lookupErr := posemodel.SpecDiscoveryFor(store).SpecLookup()
	if lookupErr != nil {
		lookupSpec = posemodel.Specs(store).Get
	}
	sealed := map[string]bool{}
	toSeal := []batchSealJob{}
	for _, spec := range specs {
		scope := reviewBatchScope{Slug: spec.Slug}
		ref := "spec:" + spec.Slug
		holds, notCarried := false, ""
		if approvedBefore[spec.Slug] == nil && spec.Slug != trailer {
			holds, notCarried = batchApprovalWhy(posemodel.Verification(store), ref)
			if !heldBefore[spec.Slug] {
				notCarried = ""
			}
		}
		switch {
		case spec.Slug == trailer:
			scope.State, scope.Reason = batchSkipped, "carries the batch's own trailer; its change set spans the batch"
		case approvedBefore[spec.Slug] != nil:
			scope = *approvedBefore[spec.Slug]
		case holds:
			scope.State, scope.Reason = batchSkipped, "already approved: close it (`pose close "+ref+" --apply --commit`) instead of reviewing it again"
			fixDecisions := approvalFixDecisions(posemodel.Verification(store), wt, ref)
			fixes := []string{}
			for _, f := range fixDecisions {
				fixes = append(fixes, f.ID)
			}
			if carried, ok := carryApprovalWithFixes(posemodel.Verification(store), posemodel.ReviewRuns(store), wt, ref, fixDecisions); ok {
				// The siblings no batch decided come in for triage even when
				// one was chosen to fix; the chosen fix keeps the approval
				// from closing (batch round 28, Triage10MixedFix).
				carried.Slug = spec.Slug
				scope = carried
			} else if len(fixes) > 0 {
				scope.Reason = "a batch decided to fix " + strings.Join(fixes, ", ") + ": commit the correction under its trailer, and the next batch reviews it; it is not closed before"
			} else if carried, ok := carryUndecidedApproval(posemodel.Verification(store), posemodel.ReviewRuns(store), wt, ref); ok {
				// The current approval's undecided follow-ups come into this
				// batch with its run, for triage as usual: status lists them,
				// triage decides them, and run closes the approval once each
				// has a decision (batch round 27, N901).
				carried.Slug = spec.Slug
				scope = carried
			}
		default:
			if run := resumableRun(runs, ref); run != nil && canResume(posemodel.DispatchPlans(store), run.RunID) {
				scope.State, scope.Run, scope.Reason = batchInterrupted, run.RunID, "an interrupted run is resumable in its session; `pose review batch run` resumes it before anything else"
				if run.Interruption != nil {
					scope.ResetAt = run.Interruption.ResetAt
				}
				break
			}
			// A spec whose requirement trace is incomplete is not reviewed:
			// its approval could not close, and completing the trace after
			// it would cost another round (spec
			// pose-review-batch-seals-only-closable-specs R1).
			full, gerr := lookupSpec(spec.Slug)
			if gerr != nil {
				scope.State, scope.Reason = batchFailed, "not sealed: the spec cannot be read: "+gerr.Error()
				break
			}
			if blockers := posemodel.RequirementTraceCloseoutBlockers(full.Body); len(blockers) > 0 {
				scope.State, scope.Reason = batchFailed, "not sealed: requirement trace incomplete: "+boundTraceBlockers(blockers)+" — declare each under `### Requirement trace` and commit; the next batch seals it, once this one is finished (`pose review batch finish`); an approval without it cannot close"
				break
			}
			// A lapsed approval is sealed again whatever asks for the batch.
			if why := leaveOut[spec.Slug]; why != "" && notCarried == "" {
				scope.State, scope.Reason = batchSkipped, "left out of the dispatch: "+why
				break
			}
			// Sealed below, with the others, one after another (D2). A scope
			// that held an approval says why it was not carried (spec
			// pose-approval-outlives-other-specs-changes R2).
			if notCarried != "" {
				scope.Reason = "its approval was not carried: " + notCarried
			}
			toSeal = append(toSeal, batchSealJob{scope: len(b.Scopes), ref: ref})
		}
		b.Scopes = append(b.Scopes, scope)
		delete(approvedBefore, spec.Slug)
	}
	// The seals run in this process, one after another, recorded in scope
	// order.
	for _, job := range runBatchSeals(posemodel.Sealer(cliGovernedStore(wt)), lead, toSeal) {
		scope := &b.Scopes[job.scope]
		text := job.out + "\n" + job.errOut
		// A seal without the implementing execution can never be
		// approved: the whole preparation stops (R5).
		if batchSealFatal(job) {
			return b, fmt.Errorf("%s was sealed without the implementing execution; prepare the batch from the implementing session", job.ref)
		}
		if job.code != 0 {
			scope.State, scope.Reason = batchFailed, "seal refused: "+lastLine(strings.TrimSpace(text))
			continue
		}
		scope.State = batchSealed
		for _, line := range strings.Split(job.out, "\n") {
			if v, ok := strings.CutPrefix(line, "review_bundle.id="); ok {
				scope.Bundle = strings.TrimSpace(v)
			}
		}
		sealed[scope.Slug] = true
	}
	// A spec closed before the validation is no longer in progress: it is
	// listed with its close.
	closedFirst := make([]string, 0, len(approvedBefore))
	for slug := range approvedBefore {
		closedFirst = append(closedFirst, slug)
	}
	sort.Strings(closedFirst)
	for _, slug := range closedFirst {
		b.Scopes = append(b.Scopes, *approvedBefore[slug])
	}
	if _, err := commitStepUnder(wt, "chore(pose): seal the batch review bundles", trailer, batchStepOutputs(wt, "review-bundles/")); err != nil {
		return b, err
	}
	if b.Head, err = batchGit(wt, "rev-parse", "HEAD"); err != nil {
		return b, err
	}
	// The proposed groups, restricted to what was sealed; the rest alone.
	code, out, errOut := batchStep(wt, "review", "groups", "--json")
	proposed, note := proposedBatchGroups(code, out, errOut)
	b.GroupsNote = note
	b.Groups = append(b.Groups, preparedBatchGroups(root, id, proposed, b.Scopes, sealed)...)
	for _, g := range b.Groups {
		for _, m := range g.Members {
			b.scope(m).Group = g.Name
		}
	}
	b.State = "open"
	return b, saveBatch(root, b)
}

func batchApprovalHolds(verifier posemodel.BundleVerifier, ref string) bool {
	approved, err := batchApproval(verifier, ref)
	return err == nil && approved
}

// batchCloseHeld, set by a test, holds the close of an approved scope with
// the reason it returns, as a close that cannot run in this batch.
var batchCloseHeld func(slug string) string

// batchApprovalWhy is batchApprovalHolds with, when the approval does not
// hold, the reason the verification gives for not carrying an earlier one.
func batchApprovalWhy(verifier posemodel.BundleVerifier, ref string) (bool, string) {
	v, err := verifier.VerifyReviewBundle(ref)
	if err != nil {
		return false, ""
	}
	return approvalWhyFrom(v)
}

// approvalWhyFrom is batchApprovalWhy over a verification already read.
func approvalWhyFrom(v posemodel.ReviewBundleVerification) (bool, string) {
	if v.Approved {
		return true, ""
	}
	for _, w := range v.Warnings {
		if why, ok := strings.CutPrefix(w, "approval not carried: "); ok {
			return false, escapeFindingText(why)
		}
	}
	// An approval lost before the carry was weighed, such as a new bundle
	// with no attestation yet, is said by the verification's first blocker,
	// bounded, so the sealed row is never left unexplained (batch round 47,
	// Reason3).
	if len(v.Blockers) > 0 {
		why := v.Blockers[0]
		if len(why) > 300 {
			cut := 300
			for cut > 0 && !utf8.RuneStart(why[cut]) {
				cut--
			}
			why = why[:cut] + "…"
		}
		return false, escapeFindingText("the earlier approval does not verify: " + why)
	}
	// With no blocker either, such as a spec with no bundle of its own yet
	// on this branch, the verification's state says it (batch round 48,
	// Empty4).
	if state := strings.TrimSpace(v.State); state != "" {
		why := "the earlier approval is not this branch's: the review is " + state
		if next := strings.TrimSpace(v.NextAction); next != "" {
			why += " (" + next + ")"
		}
		if len(why) > 300 {
			cut := 300
			for cut > 0 && !utf8.RuneStart(why[cut]) {
				cut--
			}
			why = why[:cut] + "…"
		}
		return false, escapeFindingText(why)
	}
	return false, "the earlier approval no longer verifies"
}

// approvalFollowUps counts the follow-ups of the scope's current approval
// that no batch decided: a committed triage record of the approving run
// settles the follow-ups it decided (batch round 23, N501).
// recordedWaits reads the follow-ups a triage record of ref's run decided
// to wait on. A fix sends the approval back; only a wait lets it close, and
// only a valid one: a wait with a blank reason is no decision, as adoption
// reads it (batch round 24, N601).
func recordedWaits(raw []byte, ref, run string) map[string]bool {
	decided := map[string]bool{}
	for id := range recordedWaitDecisions(raw, ref, run) {
		decided[id] = true
	}
	return decided
}

// recordedWaitDecisions is each wait a committed triage record of ref's run
// holds, with its reason and time, so a batch that carries the approval
// again keeps them in the record it rewrites (batch round 28, Triage10Carry).
func recordedWaitDecisions(raw []byte, ref, run string) map[string]batchFollowUp {
	decided := map[string]batchFollowUp{}
	var doc struct {
		Schema    string          `json:"schema"`
		Scope     string          `json:"scope"`
		Run       string          `json:"run"`
		FollowUps []batchFollowUp `json:"follow_ups"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Schema != reviewTriageSchema || doc.Scope != ref || doc.Run != run {
		return decided
	}
	for _, f := range doc.FollowUps {
		if f.Disposition == triageWait && strings.TrimSpace(f.Reason) != "" {
			decided[f.ID] = f
		}
	}
	return decided
}

// approvalFixes lists the follow-ups of the scope's current approval a
// committed triage record decided to fix: the correction is owed, and it
// outlives the batch that decided it (batch round 26, N801).
func approvalFixes(verifier posemodel.BundleVerifier, wt, ref string) []string {
	var fixes []string
	for _, f := range approvalFixDecisions(verifier, wt, ref) {
		fixes = append(fixes, f.ID)
	}
	return fixes
}

// approvalFixDecisions is each fix a committed triage record of the current
// approval holds, with its reason and time, so a batch that carries the
// approval again keeps them in the record it rewrites (batch round 30,
// Carry12).
func approvalFixDecisions(verifier posemodel.BundleVerifier, wt, ref string) []batchFollowUp {
	v, err := verifier.VerifyReviewBundle(ref)
	if err != nil || v.Attestation == nil || v.Attestation.Run == nil || v.Attestation.Run.RunID == "" {
		return nil
	}
	run := v.Attestation.Run.RunID
	raw, err := readTriageRecord(wt, triageRecordRel(wt, strings.TrimPrefix(ref, "spec:"), run))
	if err != nil {
		return nil
	}
	var doc struct {
		Schema    string          `json:"schema"`
		Scope     string          `json:"scope"`
		Run       string          `json:"run"`
		FollowUps []batchFollowUp `json:"follow_ups"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Schema != reviewTriageSchema || doc.Scope != ref || doc.Run != run {
		return nil
	}
	var fixes []batchFollowUp
	for _, f := range doc.FollowUps {
		if f.Disposition == triageFix {
			fixes = append(fixes, f)
		}
	}
	return fixes
}

func approvalFollowUps(verifier posemodel.BundleVerifier, wt, ref string) (int, error) {
	v, err := verifier.VerifyReviewBundle(ref)
	if err != nil || v.Attestation == nil {
		return 0, nil
	}
	decided := map[string]bool{}
	if v.Attestation.Run != nil && v.Attestation.Run.RunID != "" {
		slug := strings.TrimPrefix(ref, "spec:")
		rel := triageRecordRel(wt, slug, v.Attestation.Run.RunID)
		raw, err := readTriageRecord(wt, rel)
		if err == nil {
			var doc struct {
				FollowUps []batchFollowUp `json:"follow_ups"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				return 0, fmt.Errorf("cannot decode triage %s: %w", rel, err)
			}
			decided = recordedWaits(raw, ref, v.Attestation.Run.RunID)
		} else if !os.IsNotExist(err) {
			return 0, fmt.Errorf("cannot read triage %s: %w", rel, err)
		}
	}
	// Every finding an approval records is a follow-up: the conclusion
	// writes a reviewer's follow-up as accepted-risk, within-limit or open.
	n := 0
	for _, f := range v.Attestation.Findings {
		if !decided[f.ID] {
			n++
		}
	}
	return n, nil
}

// carryUndecidedApproval is the batch member of a current approval whose
// follow-ups no batch decided: approved, with the approving run and the
// undecided findings as its triage. False when every one is decided.
func carryUndecidedApproval(verifier posemodel.BundleVerifier, runs posemodel.ReviewRunReader, wt, ref string) (reviewBatchScope, bool) {
	v, err := verifier.VerifyReviewBundle(ref)
	if err != nil || v.Attestation == nil || v.Attestation.Run == nil || v.Attestation.Run.RunID == "" {
		return reviewBatchScope{}, false
	}
	run := v.Attestation.Run.RunID
	decided := map[string]batchFollowUp{}
	if raw, err := readTriageRecord(wt, triageRecordRel(wt, strings.TrimPrefix(ref, "spec:"), run)); err == nil {
		decided = recordedWaitDecisions(raw, ref, run)
	}
	// The whole inventory comes into the batch, the decided follow-ups with
	// their decision, reason and time, so the record this batch rewrites
	// keeps them (batch round 28, Triage10Carry).
	follow := []reviewFollowUp{}
	undecided := 0
	scope := reviewBatchScope{State: batchApproved, Run: run, Approved: true, Bundle: v.Attestation.BundleID}
	// The run's draft gives each follow-up its summary and location, as a
	// normal triage shows them; the attested action stands in only where the
	// draft cannot be read (batch round 28, Triage10Context).
	drafted := map[string]reviewFollowUp{}
	for _, f := range reviewRunFollowUps(runs, v.Attestation.BundleID, run) {
		drafted[f.ID] = f
	}
	for _, f := range v.Attestation.Findings {
		item, ok := drafted[f.ID]
		if !ok || strings.TrimSpace(item.Summary) == "" {
			summary := f.Action
			if summary == "" {
				summary = f.Evidence
			}
			item = reviewFollowUp{ID: f.ID, Severity: f.Severity, Summary: summary}
		}
		item.Severity = f.Severity
		follow = append(follow, item)
		if _, ok := decided[f.ID]; !ok {
			undecided++
			text := triageFollowUps([]reviewFollowUp{item})[0].Text
			scope.FollowUps = append(scope.FollowUps, strings.TrimSpace(f.ID+" "+f.Severity+" — "+text))
		}
	}
	if undecided == 0 {
		return reviewBatchScope{}, false
	}
	scope.Triage = triageFollowUps(follow)
	for i := range scope.Triage {
		if d, ok := decided[scope.Triage[i].ID]; ok {
			scope.Triage[i].Disposition, scope.Triage[i].Reason, scope.Triage[i].DecidedAt = d.Disposition, d.Reason, d.DecidedAt
		}
	}
	scope.Reason = fmt.Sprintf("approved by %s; %d follow-up(s) no batch decided: decide each with `pose review batch triage`, and run closes it", run, undecided)
	return scope, true
}

// carryApprovalWithFixes carries the approval's undecided follow-ups when a
// committed triage chose others to fix: those stay decided as fixes, so the
// run settles the scope as changes requested and never closes it. It
// answers false when nothing chosen to fix or nothing undecided remains.
func carryApprovalWithFixes(verifier posemodel.BundleVerifier, runs posemodel.ReviewRunReader, wt, ref string, decisions []batchFollowUp) (reviewBatchScope, bool) {
	if len(decisions) == 0 {
		return reviewBatchScope{}, false
	}
	carried, ok := carryUndecidedApproval(verifier, runs, wt, ref)
	if !ok {
		return reviewBatchScope{}, false
	}
	fixed := map[string]batchFollowUp{}
	fixes := []string{}
	for _, d := range decisions {
		fixed[d.ID] = d
		fixes = append(fixes, d.ID)
	}
	triage, follow, undecided := []batchFollowUp{}, []string{}, 0
	for _, f := range carried.Triage {
		// The fix keeps its reason and time, as a carried wait does (batch
		// round 30, Carry12).
		if d, ok := fixed[f.ID]; ok {
			f.Disposition, f.Reason, f.DecidedAt = triageFix, d.Reason, d.DecidedAt
		}
		// A follow-up decided before (a wait the carry kept) is neither
		// counted nor listed again (batch round 28, Triage10Carry).
		if f.Disposition == "" {
			undecided++
			follow = append(follow, strings.TrimSpace(f.ID+" "+f.Severity+" — "+f.Text))
		}
		triage = append(triage, f)
	}
	if undecided == 0 {
		return reviewBatchScope{}, false
	}
	carried.Triage, carried.FollowUps = triage, follow
	carried.Reason = fmt.Sprintf("approved by %s; a batch chose to fix %s, and %d follow-up(s) no batch decided: decide each with `pose review batch triage`; the approval does not close before the fix", carried.Run, strings.Join(fixes, ", "), undecided)
	return carried, true
}

// batchApproval says whether the scope's review bundle carries a current
// approval, and why it could not tell.
func batchApproval(verifier posemodel.BundleVerifier, ref string) (bool, error) {
	v, err := verifier.VerifyReviewBundle(ref)
	if err != nil {
		return false, err
	}
	return v.Approved, nil
}

// resumableRun is the latest run of ref when it stopped resumably and was
// not continued.
func resumableRun(runs []posemodel.ReviewRun, ref string) *posemodel.ReviewRun {
	var latest *posemodel.ReviewRun
	for i := range runs {
		if runs[i].Scope == ref && (latest == nil || instantAfter(runs[i].StartedAt, latest.StartedAt)) {
			latest = &runs[i]
		}
	}
	if latest == nil || latest.Interruption == nil || !latest.Interruption.Resumable {
		return nil
	}
	for i := range runs {
		if runs[i].Resumes == latest.RunID || runs[i].HandsOffFrom == latest.RunID {
			return nil
		}
	}
	return latest
}

// requeueAbandoned returns to its group each failed member whose latest
// run there was abandoned before it was recorded.
func requeueAbandoned(b *reviewBatch, runs []posemodel.ReviewRun) {
	for i := range b.Scopes {
		s := &b.Scopes[i]
		if s.State != batchFailed || s.Group == "" {
			continue
		}
		run := latestRunOf(runs, "spec:"+s.Slug, s.Group)
		if run == nil || !abandonedRun(run) {
			continue
		}
		s.State, s.Run, s.Reason = batchNotStarted, "", "its run was abandoned before it was recorded: "+run.RunID
		reopenGroup(b, s.Group)
	}
}

// reopenGroup marks the named group to do again.
func reopenGroup(b *reviewBatch, name string) {
	for gi := range b.Groups {
		if b.Groups[gi].Name == name {
			b.Groups[gi].Done = false
		}
	}
}

// continuationOf is the run that resumes or hands off run, if any.
func continuationOf(runs []posemodel.ReviewRun, run string) *posemodel.ReviewRun {
	var found *posemodel.ReviewRun
	for i := range runs {
		if runs[i].Resumes == run || runs[i].HandsOffFrom == run {
			found = &runs[i]
		}
	}
	return found
}

// supersededRun: the scope's current sealed bundle is not the one run
// reviewed, so the run can no longer govern it.
func supersededRun(wt string, runs []posemodel.ReviewRun, slug, run string) bool {
	var bundle string
	for _, r := range runs {
		if r.RunID == run {
			bundle = r.BundleID
		}
	}
	current, err := posemodel.Bundles(cliGovernedStore(wt)).CurrentReviewBundle("spec:" + slug)
	return bundle != "" && err == nil && (current == nil || current.BundleID != bundle)
}

// batchUsageLimitCause is the interruption cause of a reviewer's usage limit.
const batchUsageLimitCause = "usage-limit"

// batchLedger reads the worktree's review runs, refusing a read that lost
// records (batch round 16, BatchLedgerRecovery).
// batchLedgerRead reads a batch worktree's ledger; tests replace it.
var batchLedgerRead = batchLedger

func batchLedger(wt string) ([]posemodel.ReviewRun, error) {
	runs, lost, err := posemodel.ReviewRuns(cliGovernedStore(wt)).ReadReviewRuns("")
	if err != nil {
		return nil, fmt.Errorf("the review ledger cannot be read, so the batch dispatches nothing: %w", err)
	}
	if len(lost) > 0 {
		return nil, fmt.Errorf("the review ledger was not read completely (%s), so the batch dispatches nothing", strings.Join(lost, "; "))
	}
	return runs, nil
}

// abandonedRun is a run released after its dispatching process ended
// before the run was recorded: no review took place.
func abandonedRun(run *posemodel.ReviewRun) bool {
	return strings.HasPrefix(run.Failure, posemodel.DelegationAbandonedCause)
}

func latestRunOf(runs []posemodel.ReviewRun, ref, group string) *posemodel.ReviewRun {
	var latest *posemodel.ReviewRun
	for i := range runs {
		if runs[i].Scope == ref && (group == "" || runs[i].Group == group) && (latest == nil || instantAfter(runs[i].StartedAt, latest.StartedAt)) {
			latest = &runs[i]
		}
	}
	return latest
}

// runReviewBatch is pose-review-batch-runs-and-closes R1–R4 and R6.
// batchRunOptions is what one `pose review batch run` asked for. It belongs
// to that run, not to the process.
type batchRunOptions struct {
	agent, noteFile, independence string
	// parallel is --parallel; 0 takes the setting.
	parallel int
	now      bool
	// holdGroups settles what the batch began and dispatches no group: its
	// evidence is of a base that moved.
	holdGroups bool
}

func runReviewBatch(root string, asked batchRunOptions, stderr io.Writer) (*reviewBatch, error) {
	b, err := loadOpenBatch(root)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errors.New("no review batch is open; `pose review batch prepare` opens one")
	}
	if b.State == batchPreparing {
		return b, errPreparing(b)
	}
	wt := b.Worktree
	// An explicit parallelism above the ceiling is refused before the run
	// closes, resumes or dispatches anything (batch round 26, F06).
	// A done group needs no worker: a ceiling that follows the groups counts
	// the ones still to do, so a resumed run does not split a fresh group
	// to fill a worker the done one held (batch round 30, G32).
	// The groups no member started are fitted to the workers this run
	// resolves, not to the ceiling the prepare read (batch round 28, F1). A
	// group an earlier run was dispatching, or whose members have a run in
	// the ledger since the batch opened, keeps its identity: a crash between
	// dispatch and settlement leaves its members sealed with no run, and
	// renaming it would hide that run from recovery (batch round 30, G31).
	// A ledger that cannot be read stops the run here, as the dispatch
	// below would: a read that succeeded only later would dispatch the
	// prepare's split unfitted (batch round 31, Fit43).
	runs, lerr := batchLedgerRead(wt)
	if lerr != nil {
		return b, lerr
	}
	started := map[string]bool{}
	for _, name := range b.Running {
		started[name] = true
	}
	for _, g := range b.Groups {
		for _, m := range g.Members {
			if run := latestRunOf(runs, "spec:"+m, g.Name); run != nil && !instantAfter(b.CreatedAt, run.StartedAt) {
				started[g.Name] = true
			}
		}
	}
	parallel, parallelProblem, err := batchRunParallelism(root, b, started, asked.parallel)
	if err != nil {
		return b, err
	}
	refitFreshGroups(b, parallel, started)
	// Groups a run left under way are not under way any more: this run holds
	// the batch lock that run held. A child a forced exit left running still
	// is: the run refuses until it ends, never settling over live work
	// (batch round 28, Round3Ownership).
	if live, err := liveBatchChildren(root); err != nil {
		return b, fmt.Errorf("the children an earlier run started cannot be checked: %w", err)
	} else if len(live) > 0 {
		pids := make([]string, len(live))
		for i, pid := range live {
			pids[i] = strconv.Itoa(pid)
		}
		return b, fmt.Errorf("processes an earlier batch run started are still running (pid %s); wait for them to end or stop them, then run again", strings.Join(pids, ", "))
	}
	b.Running = nil
	progress := render(io.Discard, stderr)
	if parallelProblem != "" {
		progress.Hint("pose review batch: " + parallelProblem + "; one group at a time")
	}
	limited := func(s *reviewBatchScope) bool {
		if s.ResetAt == "" || asked.now {
			return false
		}
		at, err := time.Parse(time.RFC3339Nano, s.ResetAt)
		return err == nil && at.After(core.SystemClock().Now())
	}
	// Older records stored rendered findings only. Recover the exact inventory
	// from this run before accepting any decisions or attempting a close.
	for i := range b.Scopes {
		s := &b.Scopes[i]
		if len(s.FollowUps) == 0 || len(s.Triage) != 0 {
			continue
		}
		store := cliGovernedStore(wt)
		c, err := posemodel.Conclusions(store).ReadReviewConclusion(s.Run)
		if err != nil || c == nil || c.State != posemodel.ReviewConclusionRecorded || c.Scope != "spec:"+s.Slug || c.RunID != s.Run || (s.Bundle != "" && s.Bundle != c.BundleID) {
			return b, fmt.Errorf("cannot recover the recorded conclusion for legacy follow-ups of %s (run %s)", s.Slug, s.Run)
		}
		findings, err := reviewRunFollowUpsChecked(posemodel.ReviewRuns(store), c.BundleID, c.RunID)
		if err != nil {
			return b, err
		}
		if len(findings) != len(s.FollowUps) {
			return b, fmt.Errorf("legacy follow-ups of %s disagree with its conclusion", s.Slug)
		}
		s.Triage = triageFollowUps(findings)
		if err := saveBatch(root, b); err != nil {
			return b, err
		}
	}
	// Approved scopes whose close stopped are closed first (runs F08).
	for i := range b.Scopes {
		if s := &b.Scopes[i]; s.State == batchApproved {
			if len(s.undecided()) == 0 {
				progress.Hint("pose review batch: closing " + s.Slug)
			}
			settleApproval(wt, s)
			if err := saveBatch(root, b); err != nil {
				return b, err
			}
		}
	}
	// The ledger is read whole before anything is dispatched: a run the
	// batch did not save (a stopped run, an abandoned one) is recovered
	// first, and an unreadable ledger dispatches nothing, since a previous
	// effect could not be ruled out (batch round 16, BatchLedgerRecovery).
	runs, err = batchLedgerRead(wt)
	if err != nil {
		return b, err
	}
	// A member whose only run was abandoned before it was recorded was never
	// reviewed: it goes back to its group (batch round 15: a session that
	// ended mid-dispatch left a member failed without a review).
	requeueAbandoned(b, runs)
	// Interrupted runs first, in their own sessions (R1).
	for i := range b.Scopes {
		s := &b.Scopes[i]
		if s.State != batchInterrupted || s.Run == "" {
			continue
		}
		// A reset still ahead holds the member whatever follows: resealing
		// it clears the reset and would dispatch a new run under the limit
		// (batch round 24, R7Reset). --now lifts the hold as before.
		if limited(s) {
			return b, saveBatch(root, b)
		}
		// A run whose bundle a newer seal superseded cannot resume: its scope
		// is sealed again at the batch head and reviewed in its own group
		// (batch round 14). Any other reason the resume cannot be planned is
		// reported and stops the batch, the interrupted run kept: it does not
		// show the old review cannot govern (batch round 16,
		// ResumePreflightClassification).
		if _, perr := posemodel.DispatchPlans(cliGovernedStore(wt)).PlanReviewResume(s.Run); perr != nil {
			why := strings.TrimPrefix(perr.Error(), "pose: ")
			// A member that continued an earlier member's session is sealed
			// again and reviewed in a group of its own, as the pose-delegate
			// skill says (batch round 23, R6BatchRecovery).
			if supersededRun(wt, runs, s.Slug, s.Run) || resumeRefusalReseals(perr) {
				// A pending nudge that cannot be sent is a fresh session
				// spent: the rejected run is recorded as sent back, so the
				// resealed group never recovers it as pending again, and
				// the bound on fresh sessions applies (batch round 28, N52).
				if !s.chargeRefusedNudge(why) {
					continue
				}
				if err := resealScope(wt, b, s, why); err != nil {
					return b, err
				}
				continue
			}
			if err := saveBatch(root, b); err != nil {
				return b, err
			}
			return b, fmt.Errorf("the interrupted run %s of %s cannot resume: %s", s.Run, s.Slug, why)
		}
		progress.Hint("pose review batch: resuming " + s.Run + " (" + s.Slug + ")")
		code, out, errOut := batchStep(wt, "delegate", "resume", s.Run, "--json")
		note := dispatchNote(out, errOut)
		// Only the run that continues this one settles the scope: a resume
		// that continued nothing is the resume's refusal, never the newest
		// run of the scope (batch round 16, ResumeResultBinding).
		after, err := batchLedger(wt)
		if err != nil {
			return b, err
		}
		if continuationOf(after, s.Run) == nil {
			if supersededRun(wt, after, s.Slug, s.Run) {
				// The nudge this resume would have sent is charged as the
				// preflight's refusal is: past the bound the member fails
				// instead of opening another session (batch round 30,
				// N74).
				if !s.chargeRefusedNudge("the resume was refused: " + note) {
					continue
				}
				if err := resealScope(wt, b, s, "the resume was refused: "+note); err != nil {
					return b, err
				}
				continue
			}
			s.Reason = strings.TrimSpace("stopped; the resume exited " + strconv.Itoa(code) + " without continuing the run: " + note)
			if err := saveBatch(root, b); err != nil {
				return b, err
			}
			return b, fmt.Errorf("the resume of %s (%s) did not continue it: %s", s.Run, s.Slug, note)
		}
		s.Nudge = false
		if err := settleScope(wt, b, s, "", note); err != nil {
			return b, err
		}
		if s.State == batchInterrupted && !s.Nudge {
			return b, saveBatch(root, b)
		}
		// A member the resume sent back (a nudge refused, say) is
		// dispatched again by its group, which may already be done (batch
		// round 24, Nudge-R2-Group).
		if s.State == batchNotStarted {
			reopenGroup(b, s.Group)
		}
		if err := saveBatch(root, b); err != nil {
			return b, err
		}
	}
	// Then the groups, one at a time; a usage limit stops the batch (R2).
	// A pass that sent members back for an unengaged run is followed by
	// another, which dispatches them again (spec
	// pose-review-batch-retries-an-unengaged-run R1).
	// groupFailures holds, per group, a dispatch that failed before any
	// member ran; a later pass in which the group runs clears it, and a
	// group never revisited keeps it (batch round 23, F2; round 24, N3).
	groupFailures := map[string]string{}
	// A group that failed before any member ran fails the command, however
	// the run ends (a pending reset included: batch round 26, N402); the
	// members keep their own diagnostics (GroupDiagnostics).
	groupFailed := func() error {
		if len(groupFailures) == 0 {
			return nil
		}
		names := make([]string, 0, len(groupFailures))
		for name := range groupFailures {
			names = append(names, name)
		}
		sort.Strings(names)
		failures := make([]string, 0, len(names))
		for _, name := range names {
			failures = append(failures, groupFailures[name])
		}
		return fmt.Errorf("the group dispatch failed before any member ran: %s", strings.Join(failures, "; "))
	}
	held := func() (*reviewBatch, error) {
		if err := saveBatch(root, b); err != nil {
			return b, err
		}
		return b, groupFailed()
	}
	// prepareGroup decides what a group dispatches: the members still to
	// review, sealed at the batch head. Its outcome is groupStepSkip (nothing to
	// dispatch), groupStepHold (the batch stops here, the record saved),
	// groupStepHalt (it stops, the record already saved) or groupDispatch.
	prepareGroup := func(g *reviewBatchGroup) (groupStep, []string, []string, error) {
		// Only members still to review are dispatched: a resumed run already
		// settled its member, and an interrupted one waits for its resume.
		pending := []string{}
		runs, err := batchLedger(wt)
		if err != nil {
			return groupStepHalt, nil, nil, err
		}
		for _, m := range g.Members {
			s := b.scope(m)
			if st := s.State; st != batchSealed && st != batchNotStarted {
				continue
			}
			// A member sealed again belongs to its new group: the run its old
			// group left is not its run any more, and settling it here put
			// the member back to that run on every batch run (batch round 16).
			if !memberOfGroup(s, g.Name) {
				continue
			}
			// A run this batch already started for the member (a run whose
			// record was not saved) is settled, never dispatched again.
			if run := latestRunOf(runs, "spec:"+m, g.Name); run != nil && !instantAfter(b.CreatedAt, run.StartedAt) && !abandonedRun(run) && !s.unengaged(run.RunID) {
				// A member's run establishes that the group executed: a
				// failure recorded for it as a group no member ran in is
				// stale (batch round 31, N901; round 32, Recover10).
				delete(groupFailures, g.Name)
				if err := settleScope(wt, b, s, g.Name, ""); err != nil {
					return groupStepHalt, nil, nil, err
				}
				if err := saveBatch(root, b); err != nil {
					return groupStepHalt, nil, nil, err
				}
				// A recovered run that stopped at a usage limit stops the
				// batch as if it had just stopped (R2).
				if s.State == batchInterrupted && !s.Nudge {
					return groupStepHalt, nil, nil, nil
				}
				// A recovered run that sent its member back (an
				// unengaged run) leaves the member to dispatch now
				// (batch round 23, F1).
				if s.State == batchNotStarted {
					pending = append(pending, m)
				}
				continue
			}
			pending = append(pending, m)
		}
		if len(pending) == 0 {
			g.Done = groupSettled(b, g)
			return groupStepSkip, nil, nil, nil
		}
		if asked.holdGroups {
			return groupStepSkip, nil, nil, nil
		}
		// A member that stopped at a usage limit waits for its reset like an
		// interrupted run (R6).
		for _, m := range pending {
			if limited(b.scope(m)) {
				return groupStepHold, nil, nil, nil
			}
		}
		// A member whose bundle is no longer the current one (a later commit
		// of the batch moved its semantic inputs) is sealed again at the
		// batch head, in its group, before the group is dispatched: the
		// delegate refuses a stale member and the whole group never started
		// (batch round 16).
		for _, m := range pending {
			s := b.scope(m)
			if current, err := posemodel.Bundles(cliGovernedStore(wt)).CurrentReviewBundle("spec:" + m); err == nil && current != nil && (s.Bundle == "" || current.BundleID == s.Bundle) {
				continue
			}
			if err := resealMember(wt, b, s); err != nil {
				return groupStepHalt, nil, nil, err
			}
		}
		kept := pending[:0]
		for _, m := range pending {
			if b.scope(m).State != batchFailed {
				kept = append(kept, m)
			}
		}
		if pending = kept; len(pending) == 0 {
			g.Done = groupSettled(b, g)
			if err := saveBatch(root, b); err != nil {
				return groupStepHalt, nil, nil, err
			}
			return groupStepSkip, nil, nil, nil
		}
		args := []string{"delegate", "review", "--group", g.Name, "--batch-head", "--reason", "batch review " + b.ID, "--json"}
		if asked.agent != "" {
			args = append(args, "--agent", asked.agent)
		}
		// The opt-in level reaches every group's dispatch (spec
		// pose-reviewer-independence-levels R2).
		if asked.independence != "" {
			args = append(args, "--independence", asked.independence)
		}
		if asked.noteFile != "" {
			abs, _ := filepath.Abs(asked.noteFile)
			args = append(args, "--note-file", abs)
		}
		for _, m := range pending {
			args = append(args, "spec:"+m)
		}
		return groupStepDispatch, pending, args, nil
	}
	// settleGroup records what a finished dispatch did to each member, one
	// group at a time; it reports whether the batch stops at a usage limit.
	settleGroup := func(g *reviewBatchGroup, pending []string, code int, out, errOut string) (bool, error) {
		note := dispatchNote(out, errOut)
		// The group's exit status reaches the members it did not settle
		// (batch round 14, runs F06).
		if code != 0 && note == "" {
			note = "the group dispatch exited " + strconv.Itoa(code)
		}
		g.Done = false
		stop := false
		// Each member is settled by the run the dispatch reported for it,
		// never by the newest run of its scope; a member with no run keeps
		// what the dispatch said about it (batch round 16,
		// DispatchResultBinding, GroupDiagnostics).
		reported := parseGroupDispatch(out)
		unreadable := !json.Valid([]byte(out)) && (len(out) >= batchStepOutputLimit || strings.HasPrefix(strings.TrimSpace(out), "{") || strings.Contains(errOut, "bytes and was cut"))
		if unreadable {
			ledger, err := batchLedger(wt)
			if err != nil {
				return true, err
			}
			reported = recoverGroupDispatch(ledger, b, g.Name, pending)
			note = "group report unreadable; check the review ledger before retrying"
			stop = true
		}
		ran := false
		for _, m := range pending {
			s := b.scope(m)
			member := reported.member("spec:" + m)
			if member == nil || member.Result.Run == "" {
				if s.State != batchInterrupted {
					s.State, s.Reason = batchNotStarted, "no run started for this member: "+member.diagnostic(note)
				}
			} else {
				ran = true
				if err := settleScopeRun(wt, b, s, g.Name, note, member.Result.Run, member.RetriedAfter); err != nil {
					return false, err
				}
			}
			// A usage limit stops admission even when a sibling completed.
			stop = stop || memberStopsBatch(s)
		}
		g.Done = groupSettled(b, g)
		if err := saveBatch(root, b); err != nil {
			return false, err
		}
		if code != 0 && !ran {
			groupFailures[g.Name] = g.Name + " exited " + strconv.Itoa(code) + ": " + note
		} else {
			delete(groupFailures, g.Name)
		}
		return stop, nil
	}
	// The passes are bounded per member, not globally: each further pass
	// follows one that sent a member back, and a member is sent back at most
	// batchUnengagedRetries times, so the loop ends (batch round 24, N2).
	stoppedAny := false
	for {
		retriesBefore := unengagedCount(b)
		stopped := false
		if parallel > 1 {
			// Up to parallel groups are dispatched at once; every group is
			// prepared before the first starts, and settled after the last
			// ends, in group order, so no step of the batch commits in the
			// worktree while a dispatch writes to it (spec
			// pose-review-batch-runs-groups-in-parallel R2, R3).
			var jobs []batchGroupJob
			for gi := range b.Groups {
				g := &b.Groups[gi]
				if g.Done {
					continue
				}
				step, pending, args, err := prepareGroup(g)
				if err != nil {
					return b, err
				}
				if step == groupStepHold {
					return held()
				}
				// A halt keeps the other groups' outstanding dispatch
				// failures (batch round 31, N902; round 32, Halt10).
				if step == groupStepHalt {
					return b, groupFailed()
				}
				if step == groupStepDispatch {
					jobs = append(jobs, batchGroupJob{group: gi, pending: pending, args: args})
				}
			}
			limitReached, err := dispatchGroupsInParallel(root, wt, b, jobs, parallel, progress)
			if err != nil {
				return b, err
			}
			// The groups of a parallel pass are settled before any approval
			// closes: a close needs a clean worktree, which the other
			// groups' records keep dirty until they are committed. The
			// closes then run in group order, each after every record of
			// the pass (batch round 34, N3).
			b.deferCloses(true)
			for _, job := range jobs {
				if !job.started {
					continue
				}
				stop, err := settleGroup(&b.Groups[job.group], job.pending, job.code, job.out, job.errOut)
				if err != nil {
					b.deferCloses(false)
					return b, err
				}
				stopped = stopped || stop
			}
			b.deferCloses(false)
			// What no member's runs name is committed after every group's
			// own records, in one commit.
			if _, err := commitRecordsUnder(wt, "chore(pose): record the batch review pass", b.Trailer); err != nil {
				return b, err
			}
			for _, job := range jobs {
				if !job.started {
					continue
				}
				// Only the members this dispatch reviewed: a scope resealed
				// into a group of its own stays listed in its old group,
				// and closes in its own group's turn (batch round 35, runs
				// Order10).
				for _, member := range job.pending {
					if s := b.scope(member); s != nil && s.State == batchApproved && len(s.undecided()) == 0 {
						settleApproval(wt, s)
					}
				}
			}
			// A limit any group reached keeps the groups not yet started
			// waiting (R4).
			stopped = stopped || limitReached
		} else {
			// Then the groups, one at a time; a usage limit stops the batch
			// (R2). A pass that sent members back for an unengaged run is
			// followed by another, which dispatches them again (spec
			// pose-review-batch-retries-an-unengaged-run R1).
			for gi := range b.Groups {
				g := &b.Groups[gi]
				if g.Done {
					continue
				}
				step, pending, args, err := prepareGroup(g)
				if err != nil {
					return b, err
				}
				switch step {
				case groupStepHold:
					return held()
				case groupStepHalt:
					return b, groupFailed()
				case groupStepSkip:
					continue
				}
				progress.Hint("pose review batch: reviewing group " + g.Name + " (" + strings.Join(pending, ", ") + ")")
				// The record says what runs, as a parallel pass does (batch
				// round 26, F04).
				b.Parallel, b.Running = 1, []string{g.Name}
				if err := saveBatch(root, b); err != nil {
					return b, err
				}
				code, out, errOut := batchStep(wt, args...)
				b.Running = nil
				b.deferCloses(true)
				stop, err := settleGroup(g, pending, code, out, errOut)
				b.deferCloses(false)
				if err != nil {
					return b, err
				}
				if _, err := commitRecordsUnder(wt, "chore(pose): record the batch review of group "+g.Name, b.Trailer); err != nil {
					return b, err
				}
				for _, slug := range pending {
					s := b.scope(slug)
					if s.State == batchApproved && len(s.undecided()) == 0 {
						settleApproval(wt, s)
					}
				}
				if err := saveBatch(root, b); err != nil {
					return b, err
				}
				if stop {
					stopped = true
					break
				}
			}
		}
		if stopped {
			stoppedAny = true
			break
		}
		if unengagedCount(b) == retriesBefore {
			break
		}
	}
	// An approval settled while later members' records were still in the
	// worktree could not close then: once every record of the pass is
	// committed, the approvals left open are closed in the same invocation
	// (batch round 28, Round3Close).
	for i := range b.Scopes {
		if s := &b.Scopes[i]; s.State == batchApproved && len(s.undecided()) == 0 {
			settleApproval(wt, s)
		}
	}
	if err := saveBatch(root, b); err != nil {
		return b, err
	}
	if err := groupFailed(); err != nil {
		return b, err
	}
	// Members waiting for a nudge are resumed in their sessions by another
	// pass; each is nudged once per session, so the passes end (spec
	// pose-review-resumes-an-unengaged-session R2).
	// A pass a usage limit stopped nudges nothing more: the nudges wait for
	// the next run (batch round 26, F02 and resumes N34).
	for i := range b.Scopes {
		if stoppedAny {
			break
		}
		if b.Scopes[i].State == batchInterrupted && b.Scopes[i].Nudge {
			return runReviewBatch(root, asked, stderr)
		}
	}
	return b, nil
}

// groupDispatch is the document `pose delegate review --group --json` writes.
type groupDispatch struct {
	Error   string                `json:"error"`
	Members []groupDispatchMember `json:"members"`
}

type groupDispatchMember struct {
	Scope  string `json:"scope"`
	Exit   int    `json:"exit"`
	Status string `json:"status"`
	Reason string `json:"reason"`
	Error  string `json:"error"`
	Result struct {
		Run    string `json:"run"`
		Bundle string `json:"bundle"`
		Error  string `json:"error"`
	} `json:"result"`
	// RetriedAfter is the member's run whose refused continuation it
	// retried: its records are the member's too (batch round 28,
	// Round3RetryRecords).
	RetriedAfter string `json:"retried_after"`
}

func recoverGroupDispatch(ledger []posemodel.ReviewRun, b *reviewBatch, group string, pending []string) groupDispatch {
	var report groupDispatch
	for _, slug := range pending {
		s := b.scope(slug)
		ref := "spec:" + slug
		run := latestRunOf(ledger, ref, group)
		if run == nil || instantAfter(b.CreatedAt, run.StartedAt) || abandonedRun(run) || s.unengaged(run.RunID) || run.RunID == s.Run || (s.Bundle != "" && s.Bundle != run.BundleID) {
			continue
		}
		m := groupDispatchMember{Scope: ref}
		m.Result.Run, m.Result.Bundle = run.RunID, run.BundleID
		report.Members = append(report.Members, m)
	}
	return report
}

func parseGroupDispatch(out string) groupDispatch {
	var doc groupDispatch
	_ = json.Unmarshal([]byte(out), &doc)
	if len(doc.Members) > 0 {
		return doc
	}
	// A group of one member writes that member's run document.
	var one struct {
		Scope   string `json:"scope"`
		Run     string `json:"run"`
		Bundle  string `json:"bundle"`
		Status  string `json:"status"`
		Failure string `json:"failure"`
		Error   string `json:"error"`
	}
	if json.Unmarshal([]byte(out), &one) == nil && one.Scope != "" {
		m := groupDispatchMember{Scope: one.Scope, Status: one.Status, Error: strings.TrimSpace(one.Failure + " " + one.Error)}
		m.Result.Run, m.Result.Bundle = one.Run, one.Bundle
		doc.Members = []groupDispatchMember{m}
	}
	return doc
}

func (d groupDispatch) member(scope string) *groupDispatchMember {
	for i := range d.Members {
		if d.Members[i].Scope == scope {
			return &d.Members[i]
		}
	}
	return nil
}

// diagnostic is what the dispatch said about a member that did not run, or
// the group's note when it said nothing.
func (m *groupDispatchMember) diagnostic(note string) string {
	if m == nil {
		if note == "" {
			return "the dispatch did not report this member"
		}
		return note
	}
	parts := []string{}
	for _, part := range []string{m.Status, m.Reason, m.Error, m.Result.Error} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if m.Exit != 0 {
		parts = append(parts, "exit "+strconv.Itoa(m.Exit))
	}
	if len(parts) == 0 {
		return note
	}
	return strings.Join(parts, "; ")
}

// settleScope reads where the scope's latest run left it, records a completed
// run's conclusion, commits the records under the batch's trailer and closes
// an approval at once (R3, R4).
func settleScope(wt string, b *reviewBatch, s *reviewBatchScope, group, note string) error {
	return settleScopeRun(wt, b, s, group, note, "")
}

// settleScopeRun is settleScope bound to the run the dispatch reported, when
// it reported one; that run must be of the scope and, when the batch knows
// the member's bundle, of that bundle (batch round 16, DispatchResultBinding).
func settleScopeRun(wt string, b *reviewBatch, s *reviewBatchScope, group, note, runID string, retried ...string) error {
	ref := "spec:" + s.Slug
	store := cliGovernedStore(wt)
	runs, err := posemodel.ReviewRuns(store).ListReviewRuns("")
	if err != nil {
		return err
	}
	run := latestRunOf(runs, ref, group)
	if runID != "" {
		run = nil
		for i := range runs {
			if runs[i].RunID == runID {
				run = &runs[i]
			}
		}
		if run == nil {
			s.State, s.Reason = batchFailed, "the dispatch reported run "+runID+", which the review ledger does not hold"
			return nil
		}
		if run.Scope != ref {
			s.State, s.Reason = batchFailed, "the dispatch reported run "+runID+" of "+run.Scope+" for "+ref
			return nil
		}
	}
	if run != nil && s.Bundle != "" && run.BundleID != s.Bundle && run.Resumes == "" && run.HandsOffFrom == "" {
		s.State, s.Reason = batchFailed, "run "+run.RunID+" reviewed bundle "+run.BundleID+", not the member's "+s.Bundle
		return nil
	}
	if run == nil || (group != "" && s.Run != "" && run.RunID == s.Run) {
		// Nothing ran: a group stopped before this member.
		if s.State != batchInterrupted {
			s.State, s.Reason = batchNotStarted, "no run started for this member"
			if note != "" {
				s.Reason += ": " + note
			}
		}
		return nil
	}
	// A resume is the run that continues s.Run.
	if s.State == batchInterrupted && s.Run != "" {
		for i := range runs {
			if runs[i].Resumes == s.Run || runs[i].HandsOffFrom == s.Run {
				run = &runs[i]
			}
		}
	}
	// Every run the member dispatched is committed with its records: the
	// retried run's too, bound to this member and group.
	recordRuns := []posemodel.ReviewRun{*run}
	for _, id := range retried {
		for i := range runs {
			if id != "" && runs[i].RunID == id && runs[i].Scope == ref {
				recordRuns = append(recordRuns, runs[i])
			}
		}
	}
	s.Run, s.ResetAt, s.Reason, s.UsageLimited = run.RunID, "", "", false
	if run.Status != "completed" {
		// A stopped run's records are the batch's too: the resume reads
		// them, and finish refuses a worktree that still holds them.
		if _, err := commitRecordsUnder(wt, "chore(pose): record the stopped batch review of "+ref, b.Trailer, recordRuns...); err != nil {
			return err
		}
		// An unengaged run is resumed once in its session with a nudge; a
		// resume that did not engage either goes to a new session, a bounded
		// number of times (spec pose-review-resumes-an-unengaged-session R2).
		// A run that ended without a final message is resumed the same way:
		// the nudge asks for the final message (batch round 23).
		if run.Interruption != nil && (run.Interruption.Cause == posemodel.ReviewInterruptionUnengaged || run.Interruption.Cause == posemodel.ReviewInterruptionNoFinal) {
			// Whether this session received the nudge is read from the
			// record, not from having been resumed: a session resumed for a
			// usage limit is still owed its nudge (batch round 24,
			// Nudge-R2-History).
			// The reason names the cause the run recorded, and a nudge
			// still to be sent as pending (batch round 24, Nudge-Diagnostic).
			what := "answered without a tool call"
			if run.Interruption.Cause == posemodel.ReviewInterruptionNoFinal {
				what = "worked and ended without a final message"
			}
			if run.Interruption.Resumable && !delegation.ReviewSessionNudged(runs, *run) {
				s.State, s.ResetAt, s.Nudge = batchInterrupted, "", true
				s.Reason = "run " + run.RunID + " " + what + "; to be resumed in its session with a nudge"
				return nil
			}
			s.Nudge = false
			// Only a resumable session was nudged; one that cannot be
			// resumed was not (batch round 26, N32).
			afterNudge := "after the nudge"
			if !run.Interruption.Resumable {
				afterNudge = "in a session that cannot be resumed"
			}
			if len(s.Unengaged) < batchUnengagedRetries {
				s.Unengaged = append(s.Unengaged, run.RunID)
				s.State, s.Run = batchNotStarted, ""
				s.Reason = fmt.Sprintf("run %s %s %s; dispatched again in a new session (%d of %d)", run.RunID, what, afterNudge, len(s.Unengaged), batchUnengagedRetries)
				return nil
			}
			s.State, s.Reason = batchFailed, "the reviewer did not complete: run "+run.RunID+" "+what+" "+afterNudge+" and "+strconv.Itoa(batchUnengagedRetries)+" new sessions"
			return nil
		}
		if run.Interruption != nil && run.Interruption.Resumable {
			s.State, s.ResetAt = batchInterrupted, run.Interruption.ResetAt
			s.Reason = "stopped: " + run.Interruption.Cause
			return nil
		}
		// A usage limit with no session to resume still stops the batch, and
		// the member is dispatched again after the reset: the limit is the
		// reviewer's, not the member's (batch round 16,
		// NonresumableUsageLimit).
		if run.Interruption != nil && run.Interruption.Cause == batchUsageLimitCause {
			s.State, s.ResetAt, s.UsageLimited = batchNotStarted, run.Interruption.ResetAt, true
			s.Reason = "stopped at a usage limit with no session to resume; dispatched again after the reset"
			if s.ResetAt == "" {
				s.Reason = "stopped at a usage limit with no session to resume and no reset time; run the batch again once the reviewer's limit is lifted"
			}
			return nil
		}
		s.State, s.Reason = batchFailed, "the run ended "+run.Status+": "+run.Failure
		return nil
	}
	code, out, errOut := batchStep(wt, "review", "conclude", run.RunID, "--apply", "--json")
	var concluded struct {
		FollowUps       []reviewFollowUp `json:"follow_ups"`
		FollowUpsUnread string           `json:"follow_ups_unread"`
		Decision        string           `json:"decision"`
	}
	s.FollowUps, s.Triage, s.Blockers, s.Approved = nil, nil, nil, false
	// Follow-ups take a decision only once the conclusion is recorded: a
	// refused draft's findings were never verified (triage F08).
	if code == 0 && json.Unmarshal([]byte(out), &concluded) == nil {
		s.FollowUps = nil
		for _, f := range concluded.FollowUps {
			where := f.File
			if where != "" && f.Line > 0 {
				where += fmt.Sprintf(":%d", f.Line)
			}
			s.FollowUps = append(s.FollowUps, strings.TrimSpace(f.ID+" "+f.Severity+" "+where+" — "+f.Summary))
		}
		s.Triage = triageFollowUps(concluded.FollowUps)
		s.Blockers = draftBlockers(run.Output)
	}
	// A conclusion whose follow-ups could not be read is not settled: the
	// member would otherwise pass with nothing to decide (batch round 20,
	// BT204).
	// A recorded conclusion whose document cannot be read is not settled
	// either: its decision and follow-ups are unknown (batch round 20,
	// BR309).
	if code == 0 && json.Unmarshal([]byte(out), &concluded) != nil {
		if _, err := commitRecordsUnder(wt, "chore(pose): record the batch review of "+ref, b.Trailer, recordRuns...); err != nil {
			return err
		}
		s.State, s.Reason, s.FollowUpsUnknown = batchFailed, "the conclusion was recorded but its document could not be read", true
		return nil
	}
	if code == 0 && concluded.FollowUpsUnread != "" {
		if _, err := commitRecordsUnder(wt, "chore(pose): record the batch review of "+ref, b.Trailer, recordRuns...); err != nil {
			return err
		}
		s.State, s.Reason, s.FollowUpsUnknown = batchFailed, "the conclusion's follow-ups could not be read: "+concluded.FollowUpsUnread, true
		return nil
	}
	if code != 0 {
		// A refused conclusion is a record too: left in the worktree it
		// stops the next close as a change no step produced (round 21).
		if _, err := commitRecordsUnder(wt, "chore(pose): record the refused conclusion of "+ref, b.Trailer, recordRuns...); err != nil {
			return err
		}
		var c posemodel.ReviewConclusion
		reason := lastLine(strings.TrimSpace(errOut))
		refused := false
		if json.Unmarshal([]byte(out), &c) == nil && c.State != "" {
			reason = c.State + ": " + strings.Join(c.Reasons, "; ")
			refused = c.State == posemodel.ReviewConclusionRefused
		}
		// A reviewer that answered from the brief alone, without one tool
		// call, did not review: the member is dispatched again in a new
		// session, a bounded number of times (round 22: 13 of 37 runs ended
		// so, a vendor-side refusal with no reasoning, not a judgment).
		// Only a recorded refusal is retried: a conclude that failed to run
		// (no issuer, a store error) is an operational error to fix, not a
		// reviewer that did not engage (batch round 30, N804).
		if refused && len(s.Unengaged) < batchUnengagedRetries && runMadeNoToolCall(wt, *run) {
			s.Unengaged = append(s.Unengaged, run.RunID)
			s.State, s.Run = batchNotStarted, ""
			s.Reason = fmt.Sprintf("run %s answered without a tool call (%s); dispatched again (%d of %d)", run.RunID, reason, len(s.Unengaged), batchUnengagedRetries)
			return nil
		}
		s.State, s.Reason = batchFailed, "conclusion not recorded: "+reason
		return nil
	}
	if _, err := commitRecordsUnder(wt, "chore(pose): record the batch review of "+ref, b.Trailer, recordRuns...); err != nil {
		return err
	}
	// An approval that cannot be verified is a failure to read, not a
	// request for changes (batch round 14, runs F09).
	verification, verr := posemodel.Verification(store).VerifyReviewBundle(ref)
	if verr != nil {
		s.State, s.Reason = batchFailed, "the approval could not be verified: "+strings.TrimPrefix(verr.Error(), "pose: ")
		return nil
	}
	if !verification.Approved {
		s.State, s.Reason = unapprovedState(concluded.Decision, verification)
		return nil
	}
	s.Approved = true
	settleApproval(wt, s)
	return nil
}

// unapprovedState classifies a conclusion the gate does not approve. The
// recorded decision is the reviewer's and the gate is the verification's: a
// recorded approval the gate does not accept is not a request for changes,
// and says why (batch round 16, RecordedDecision).
func unapprovedState(decision string, v posemodel.ReviewBundleVerification) (string, string) {
	if decision != "approved" {
		return batchChangesRequested, ""
	}
	why := strings.Join(v.Blockers, "; ")
	if why == "" {
		why = v.State
	}
	return batchFailed, "the conclusion approved, but the approval does not hold: " + why
}

// deferCloses holds the closes of the batch's scopes while a pass settles its
// groups (batch round 34, N3).
func (b *reviewBatch) deferCloses(held bool) {
	for i := range b.Scopes {
		b.Scopes[i].closeDeferred = held
	}
}

// closeApproved closes an approved scope and commits the closeout. The scope
// is closed only when the close says it committed (batch round 14, runs F07);
// otherwise it stays approved, and the next run tries again (F08).
func closeApproved(wt string, s *reviewBatchScope) {
	if s.closeDeferred {
		s.Reason = "approved; the close runs once the pass's records are committed"
		return
	}
	// An approved scope closes ahead of its dependencies that are not
	// done: the close records them, and pose check points at them (spec
	// pose-approval-outlives-other-specs-changes R3). A test holds a close
	// here to keep an approval open.
	if batchCloseHeld != nil {
		if why := batchCloseHeld(s.Slug); why != "" {
			s.Reason = "approved; " + why
			return
		}
	}
	// The close owns what the worktree holds only from a marker it leaves,
	// at a clean worktree, before it runs: a stopped close is recovered only
	// while HEAD is still where the marker says (batch round 20, BR307).
	head, err := batchGit(wt, "rev-parse", "HEAD")
	if err != nil {
		s.Reason = "approved; the close was not tried: " + err.Error()
		return
	}
	marker, err := closingMarkerPath(wt, s.Slug)
	if err != nil {
		s.Reason = "approved; the close was not tried: " + err.Error()
		return
	}
	recorded, _ := os.ReadFile(marker)
	if strings.TrimSpace(string(recorded)) != head {
		if err := requireCleanStep(wt, "the close of spec:"+s.Slug); err != nil {
			s.Reason = "approved; " + err.Error()
			return
		}
		if err := os.WriteFile(marker, []byte(head+"\n"), 0o600); err != nil {
			s.Reason = "approved; the close was not tried: " + err.Error()
			return
		}
	}
	code, out, errOut := batchStep(wt, "close", "spec:"+s.Slug, "--apply", "--commit")
	committed := closeCommitted(out)
	// The close itself commits a transition an earlier call left
	// uncommitted (batch round 24, N504): already satisfied and committed
	// is closed too.
	if code == 0 && (strings.Contains(out, "closeout_plan.result=closed") || strings.Contains(out, "closeout_plan.result=already-satisfied")) && committed {
		_ = os.Remove(marker)
		s.State, s.Reason = batchClosed, reindexAfterClose(wt, s.Slug)
		return
	}
	// A close that transitioned the spec and stopped before its commit is
	// already satisfied when it runs again, and commits nothing: the
	// transition left in the worktree is committed here under the spec's own
	// trailer (batch round 16, CloseCommitRecovery).
	if code == 0 && strings.Contains(out, "closeout_plan.result=already-satisfied") {
		if now, err := batchGit(wt, "rev-parse", "HEAD"); err != nil || now != head {
			s.Reason = "approved; the spec is closed but HEAD moved since its close began: nothing was committed; inspect " + wt
			return
		}
		// What the stopped close left is not committed on the strength of
		// its directory: nothing binds it to this close (batch round 27,
		// N601, close-orders N803). It is set aside in a stash, recoverable,
		// and the close runs again from the clean HEAD the marker recorded,
		// committing what it writes itself.
		changed, err := stepChanges(wt)
		if err != nil {
			s.Reason = "approved; the spec is closed but the worktree could not be listed: " + err.Error() + "; nothing was committed"
			return
		}
		outputs := closeoutOutputs(wt)
		foreign := []string{}
		for _, p := range changed {
			if !closeoutOutput(outputs, p) {
				foreign = append(foreign, p)
			}
		}
		if len(foreign) > 0 {
			s.Reason = "approved; the spec is closed but the worktree holds changes no close writes: " + strings.Join(foreign, ", ") + "; nothing was committed; inspect " + wt
			return
		}
		if len(changed) == 0 {
			// Nothing left: closed only when the history already holds the
			// transition.
			if done, derr := posemodel.Specs(cliGovernedStore(wt)).Get(s.Slug); derr != nil || done.Status != "done" {
				s.Reason = "approved; the close reported already satisfied but the spec is not done in the history and nothing is left to commit; `pose review batch run` tries it again"
				return
			}
			_ = os.Remove(marker)
			s.State, s.Reason = batchClosed, reindexAfterClose(wt, s.Slug)
			return
		}
		id, err := stashCloseOutputs(wt, s, changed)
		if err != nil {
			s.Reason = "approved; close recovery stopped: " + err.Error() + "; inspect " + wt
			return
		}
		kept := batchStashNote(wt, id)
		if err := requireCleanStep(wt, "the close of spec:"+s.Slug+" again"); err != nil {
			s.Reason = "approved; " + err.Error() + "; " + kept
			return
		}
		code, out, errOut = batchStep(wt, "close", "spec:"+s.Slug, "--apply", "--commit")
		if code == 0 && strings.Contains(out, "closeout_plan.result=closed") && closeCommitted(out) {
			_ = os.Remove(marker)
			s.State, s.Reason = batchClosed, reindexAfterClose(wt, s.Slug)+"; "+kept
			return
		}
		s.Reason = "approved; the close stopped again: " + lastLine(strings.TrimSpace(out+"\n"+errOut)) + "; " + kept
		if err := restoreCloseOutputs(wt, head, id); err != nil {
			s.Reason += "; not automatically restored: " + err.Error()
		} else {
			s.Reason = "approved; the close stopped again: " + lastLine(strings.TrimSpace(out+"\n"+errOut)) + "; restored from stash " + id
		}
		return
	}
	s.Reason = "approved; the close stopped: " + lastLine(strings.TrimSpace(out+"\n"+errOut)) + "; `pose review batch run` tries it again"
}

// batchRunParallelism is the workers a run of b dispatches. An explicit
// --parallel is validated against the batch's groups, the ceiling prepare
// offered, so repeating it after some groups are done is not refused (batch
// round 31, Fit41); the dispatch is then limited to the groups still to do
// when the ceiling follows the groups, so a resumed run does not split a
// fresh group to fill a worker a done one held (batch round 30, G32).
func batchRunParallelism(root string, b *reviewBatch, started map[string]bool, asked int) (int, string, error) {
	// The groups are counted as the refit sees them, with every fresh split
	// family joined back: a ceiling that follows the groups is not the parts
	// an earlier numeric ceiling split one group into (batch round 31,
	// Fit42).
	kept, pending := freshRefitPlan(b, started)
	groups, undone := len(kept)+len(pending), len(pending)
	for _, g := range kept {
		if !g.Done {
			undone++
		}
	}
	parallel, problem, err := batchParallelismOf(root, max(groups, 1), asked)
	if err != nil {
		return 0, problem, err
	}
	total, _ := posemodel.ReviewBatchParallelGroups(root, max(groups, 1))
	if left, _ := posemodel.ReviewBatchParallelGroups(root, max(undone, 1)); left < total {
		parallel = min(parallel, left)
	}
	return parallel, problem, nil
}

// The stash reflog is shared by all worktrees. Locate this push by a
// unique token, even if another worktree pushes before we read the log.
func stashCloseOutputs(wt string, s *reviewBatchScope, changed []string) (string, error) {
	if len(changed) == 0 {
		return "", errors.New("no close outputs to save")
	}
	token := "pose-close-" + newBatchID()
	args := append([]string{"--literal-pathspecs", "stash", "push", "--include-untracked", "-m", token + " spec:" + s.Slug, "--"}, changed...)
	if _, err := batchGit(wt, args...); err != nil {
		return "", err
	}
	id, err := batchGit(wt, "reflog", "show", "--format=%H", "--grep-reflog="+token, "refs/stash")
	if err != nil || !stashObjectID(id) {
		return "", fmt.Errorf("cannot identify stash %s in the shared reflog", token)
	}
	s.RecoveryStashes = append(s.RecoveryStashes, id)
	return id, nil
}

func stashObjectID(id string) bool {
	_, err := hex.DecodeString(id)
	return err == nil && (len(id) == 40 || len(id) == 64)
}

// A retry may have left its own edits or moved HEAD. Do not overlay them.
// Keep the recovery object even on success so manual recovery stays possible.
func restoreCloseOutputs(wt, head, id string) error {
	if !stashObjectID(id) {
		return errors.New("invalid recovery stash id")
	}
	if current, err := batchGit(wt, "rev-parse", "HEAD"); err != nil || current != head {
		return errors.New("the close moved HEAD or HEAD is unreadable")
	}
	if err := requireCleanStep(wt, "restoring the stopped close"); err != nil {
		return err
	}
	_, err := batchGit(wt, "stash", "apply", "--index", id)
	return err
}

// batchStashNote names the stash a stopped close's leftovers were just put
// in, by its commit, with how to read and restore it.
func batchStashNote(wt, id string) string {
	// The worktree path is one shell operand of each command (batch round
	// 30, N906).
	quoted := shellOperand(wt)
	if !stashObjectID(id) {
		return "what the first attempt left is set aside in the worktree's stash (`git -C " + quoted + " stash list`)"
	}
	return "what the first attempt left is in stash " + id + " (read it with `git -C " + quoted + " stash show -p --include-untracked " + id + "`, restore it with `git -C " + quoted + " stash apply " + id + "`)"
}

// closeCommitted reports a close output that says it committed under the
// spec's trailer.
func closeCommitted(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "closeout_plan.commit="); ok && strings.Contains(v, " under POSE-Spec: ") && !strings.HasPrefix(v, "not committed") {
			return true
		}
	}
	return false
}

// batchAfterIndexStep runs between the reindex and its commit; tests stand
// in for another index publication there.
var batchAfterIndexStep = func(wt string) {}

// reindexAfterClose regenerates and commits the index once a close is
// committed: the transition changed a spec the index reads, and the next
// close in the same worktree would otherwise stop on a stale generation
// (batch round 20, "governance read view is unknown"). It returns "" or what
// was left undone; the scope stays closed either way.
func reindexAfterClose(wt, slug string) string {
	// The index starts from a clean boundary: whatever the close left
	// uncommitted would otherwise be indistinguishable from what the index
	// writes (batch round 27, N801).
	if err := requireCleanStep(wt, "the index after closing spec:"+slug); err != nil {
		return "closed; the index was not regenerated: " + err.Error()
	}
	if code, out, errOut := batchStep(wt, "index"); code != 0 {
		return "closed; the index was not regenerated: " + lastLine(strings.TrimSpace(out+"\n"+errOut)) + "; run `pose index` in " + wt
	}
	batchAfterIndexStep(wt)
	changed, err := stepChanges(wt)
	if err != nil {
		return "closed; the regenerated index could not be listed: " + err.Error()
	}
	if len(changed) == 0 {
		return ""
	}
	// Only the generation this step produced is committed: every changed
	// path must belong to the generation the descriptor names, verified
	// against its digests; a path the close left, or one of another
	// publication, is never swept into the spec's change set (batch round
	// 23, N406; round 28, Close9ReindexLease).
	generation := posemodel.PublishedIndexGeneration(wt)
	if generation == "" {
		return "closed; the regenerated index names no generation; run `pose index` in " + wt + " and commit"
	}
	produced := posemodel.PublishedIndexInventory(wt)
	others := []string{}
	for _, p := range changed {
		if !produced[p] {
			others = append(others, p)
		}
	}
	if len(others) > 0 {
		return "closed; the index was regenerated but not committed: the worktree also holds " + strings.Join(others, ", ") + ", outside the generation the index produced; commit or discard them, then `pose index` and commit"
	}
	if now := posemodel.PublishedIndexGeneration(wt); now != generation {
		return "closed; the regenerated index was not committed: another index publication (" + now + ") replaced " + generation + " before the commit; run `pose index` in " + wt + " and commit"
	}
	commit, err := commitIndexPaths(wt, changed, "chore(pose): index after closing spec:"+slug)
	if err != nil {
		return "closed; the regenerated index was not committed: " + err.Error()
	}
	// The commit is confirmed to hold the generation this step produced.
	if commit != "" && posemodel.PublishedIndexGeneration(wt) != generation {
		return "closed; commit " + commit + " may hold an index generation other than " + generation + "; check it before publishing"
	}
	return ""
}

// finishReviewBatch brings the batch branch into its origin without
// rewriting anything, then removes the worktree and the branch (R4).
func finishReviewBatch(root string, abandon bool) (*reviewBatch, error) {
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		if err == nil {
			err = errors.New("no review batch is open")
		}
		return nil, err
	}
	if b.State == batchPreparing && !abandon {
		return b, errPreparing(b)
	}
	// A child an earlier run left running still owns the worktree: finish,
	// abandon included, changes nothing until it ends (batch round 30,
	// Finish5).
	if live, err := liveBatchChildren(root); err != nil {
		return b, fmt.Errorf("the children an earlier run started cannot be checked, so the batch is left as it is: %w", err)
	} else if len(live) > 0 {
		pids := make([]string, len(live))
		for i, pid := range live {
			pids[i] = strconv.Itoa(pid)
		}
		return b, fmt.Errorf("a child an earlier batch run started is still running (pid %s); the batch is left as it is until it ends", strings.Join(pids, ", "))
	}
	// A preparation that stopped holds nothing worth keeping, whatever its
	// worktree holds: abandoning it removes the worktree, uncommitted seals
	// included, and its branch (batch round 26, a preparation stopped by a
	// refused seal).
	if b.State == batchPreparing && abandon {
		if _, serr := os.Lstat(b.Worktree); serr == nil {
			if _, err := batchGit(root, "worktree", "remove", "--force", b.Worktree); err != nil {
				return b, err
			}
		}
		if err := forgetBatchWorktree(root, b.Worktree); err != nil {
			return b, fmt.Errorf("%w; remove it (git worktree remove %s) and finish again", err, b.Worktree)
		}
		if _, err := batchGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Branch); err == nil {
			if _, err := batchGit(root, "branch", "-D", b.Branch); err != nil {
				return b, err
			}
		}
		b.State = "finished"
		return b, saveBatch(root, b)
	}
	// A finish that merged and removed the worktree, then stopped, is
	// completed here rather than refused for the worktree it removed (batch
	// round 14, prepares F06).
	if _, serr := os.Lstat(b.Worktree); errors.Is(serr, os.ErrNotExist) {
		// A preparation that stopped before or while its worktree was
		// created holds nothing worth keeping: abandoning it removes what
		// it left (batch round 23, N501).
		if b.State == batchPreparing {
			if err := forgetBatchWorktree(root, b.Worktree); err != nil {
				return b, fmt.Errorf("%w; remove it (git worktree remove %s) and finish again", err, b.Worktree)
			}
			if _, err := batchGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Branch); err == nil {
				if _, err := batchGit(root, "branch", "-D", b.Branch); err != nil {
					return b, err
				}
			}
			b.State = "finished"
			return b, saveBatch(root, b)
		}
		// The recovery completes a finish on the origin it started from,
		// over the history the batch prepared (batch round 23, N502).
		if current, err := batchGit(root, "symbolic-ref", "--short", "HEAD"); err != nil || current != b.Origin {
			return b, errors.New("finish runs on " + b.Origin + ", the branch the batch started from")
		}
		// The triage gate holds here too: a recovered batch is not finished
		// over follow-ups that have no decision (batch round 22, L409).
		if undecided := undecidedFollowUps(b); !abandon && len(undecided) > 0 {
			return b, fmt.Errorf("%d follow-up(s) have no decision: %s; decide each, or `pose review batch finish --abandon` leaves them undecided", len(undecided), strings.Join(undecided, ", "))
		}
		if _, err := batchGit(root, "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Branch); err == nil {
			if b.Head != "" {
				if _, err := batchGit(root, "merge-base", "--is-ancestor", b.Head, b.Branch); err != nil {
					return b, fmt.Errorf("%s no longer holds the prepared head %s; nothing is finished", b.Branch, b.Head)
				}
			}
			if _, err := batchGit(root, "merge-base", "--is-ancestor", b.Branch, "HEAD"); err != nil {
				return b, fmt.Errorf("the batch worktree %s is gone and %s is not merged into the current branch; merge it (git merge %s) and finish again, or delete the branch to give the batch up", b.Worktree, b.Branch, b.Branch)
			}
			// A regeneration still owed is settled before the branch is
			// deleted: the batch's record is the only trace of it (batch
			// round 21, finish N32).
			if b.PendingIndex {
				if current, err := batchGit(root, "symbolic-ref", "--short", "HEAD"); err != nil || current != b.Origin {
					return b, errors.New("the batch still owes the regeneration of its indexes; finish runs on " + b.Origin + ", the branch the batch started from")
				}
				// The regeneration writes the origin's generated files: it
				// runs under the preflight of a finish, never during another
				// Git operation or over uncommitted inputs (batch round 23,
				// N501).
				if err := finishOriginPreflight(root, b); err != nil {
					return b, err
				}
				if err := regenerateBatchIndex(root, b); err != nil {
					return b, err
				}
			}
			// The missing checkout's registration is retired first: Git
			// refuses to delete a branch a registration still lists as
			// checked out (batch round 35, reclaims J17).
			if err := forgetBatchWorktree(root, b.Worktree); err != nil {
				return b, fmt.Errorf("%w; remove it (git worktree remove %s) and finish again", err, b.Worktree)
			}
			if _, err := batchGit(root, "branch", "-d", b.Branch); err != nil {
				return b, err
			}
		} else if b.PendingIndex {
			return b, fmt.Errorf("the batch worktree %s and its branch %s are gone while the batch still owes the regeneration of its indexes; run pose index on %s, commit it, then finish again", b.Worktree, b.Branch, b.Origin)
		} else if !abandon {
			// Without its branch, the batch is finished only over an origin
			// that holds the prepared head.
			if b.Head == "" {
				return b, fmt.Errorf("the batch worktree %s and its branch %s are gone and the batch recorded no prepared head; `pose review batch finish --abandon` gives it up", b.Worktree, b.Branch)
			}
			if _, err := batchGit(root, "merge-base", "--is-ancestor", b.Head, "HEAD"); err != nil {
				return b, fmt.Errorf("the batch worktree %s and its branch %s are gone and %s does not hold the prepared head %s; `pose review batch finish --abandon` gives the batch up", b.Worktree, b.Branch, b.Origin, b.Head)
			}
		}
		if err := forgetBatchWorktree(root, b.Worktree); err != nil {
			return b, fmt.Errorf("%w; remove it (git worktree remove %s) and finish again", err, b.Worktree)
		}
		b.State = "finished"
		return b, saveBatch(root, b)
	}
	// The worktree holds the private session of every run it started:
	// removing it while a scope still waits loses the resume, so finish
	// refuses unless told to give those scopes up.
	if !abandon {
		waiting := []string{}
		for _, s := range b.Scopes {
			switch s.State {
			case batchInterrupted, batchSealed, batchNotStarted:
				waiting = append(waiting, s.Slug+" ("+s.State+")")
			case batchApproved:
				// An approval whose close stopped is outstanding work: the
				// worktree holding it is not removed on a plain finish
				// (batch round 16, PendingCloseFinish).
				// Its dependencies do not hold it: it closes ahead of them
				// (spec pose-approval-outlives-other-specs-changes R3).
				if len(s.undecided()) == 0 && (batchCloseHeld == nil || batchCloseHeld(s.Slug) == "") {
					waiting = append(waiting, s.Slug+" (approved, its close pending)")
				}
			}
		}
		undecided := undecidedFollowUps(b)
		if len(undecided) > 0 {
			return b, fmt.Errorf("%d follow-up(s) have no decision: %s; `pose review batch triage <slug> <follow-up> fix|wait --reason <why>` decides each, or `pose review batch finish --abandon` leaves them undecided", len(undecided), strings.Join(undecided, ", "))
		}
		if len(waiting) > 0 {
			return b, fmt.Errorf("%d scope(s) still wait in the batch: %s; `pose review batch run` reviews them (an interrupted run resumes only from the batch worktree), or `pose review batch finish --abandon` gives them up", len(waiting), strings.Join(waiting, ", "))
		}
	}
	// The branch merged is the batch's: checked out in the batch worktree and
	// still holding the prepared head (prepares F14).
	if wtBranch, err := batchGit(b.Worktree, "symbolic-ref", "--short", "HEAD"); err != nil || wtBranch != b.Branch {
		return b, fmt.Errorf("the batch worktree %s is not on %s; check it out there before finishing", b.Worktree, b.Branch)
	}
	if b.Head != "" {
		if _, err := batchGit(root, "merge-base", "--is-ancestor", b.Head, b.Branch); err != nil {
			return b, fmt.Errorf("%s no longer holds the prepared head %s; nothing was merged", b.Branch, b.Head)
		}
	}
	current, err := batchGit(root, "symbolic-ref", "--short", "HEAD")
	if err != nil || current != b.Origin {
		return b, errors.New("finish runs on " + b.Origin + ", the branch the batch started from")
	}
	// The merge starts from a clean origin with no other Git operation under
	// way: a merge already in progress would be concluded under the batch's
	// trailer, and uncommitted edits in generated files would be replaced by
	// the regenerated index (batch round 15, finish F01/F02).
	if err := finishOriginPreflight(root, b); err != nil {
		return b, err
	}
	// A closeout checkpoint a stopped close left is its operational state,
	// not progress: the batch's worktree goes away with it, and the close
	// runs again from the origin (batch round 25, finish over stopped
	// closes). It is discarded only once the branch, the prepared head and
	// the origin were checked: a refused finish changes nothing (batch round
	// 26, FinishCheckpointAdmission5).
	if err := discardCloseCheckpoints(b.Worktree); err != nil {
		return b, err
	}
	if paths, err := worktreeChanges(b.Worktree); err != nil {
		return b, err
	} else if len(paths) > 0 {
		return b, errors.New("the batch worktree has uncommitted changes (" + strings.Join(paths, ", ") + "); commit or discard them in " + b.Worktree + " first")
	}
	// The regeneration is owed before the merge commit exists: a finish
	// that stops between the merge and its record regenerates on its retry
	// (batch round 20, finish-regenerates-indexes N21).
	if !b.PendingIndex {
		b.PendingIndex = true
		if err := saveBatch(root, b); err != nil {
			return b, err
		}
	}
	// A remembered resolution must not settle a conflict for the batch: every
	// conflict is classified as Git reports it (finish F04).
	if _, err := batchGit(root, "-c", "rerere.enabled=false", "merge", "--no-edit", "-m", "chore(pose): bring in review batch "+b.ID, b.Branch); err != nil {
		if rerr := settleIndexConflicts(root, b, err); rerr != nil {
			// Nothing merged: nothing is owed.
			if _, merged := batchGit(root, "merge-base", "--is-ancestor", b.Branch, "HEAD"); merged != nil {
				b.PendingIndex = false
				_ = saveBatch(root, b)
			}
			return b, rerr
		}
	} else if err := regenerateBatchIndex(root, b); err != nil {
		return b, err
	}
	if _, err := batchGit(root, "worktree", "remove", b.Worktree); err != nil {
		return b, err
	}
	if _, err := batchGit(root, "branch", "-d", b.Branch); err != nil {
		return b, err
	}
	b.State = "finished"
	return b, saveBatch(root, b)
}

// settleIndexConflicts finishes a merge that conflicted only in files the
// index generates: the merge is concluded and the index regenerated over the
// merged tree, in a commit under the batch's trailer (spec
// pose-review-batch-finish-regenerates-indexes R1). A conflict in any other
// file aborts the merge, leaving every file as it was, and names the files
// (R2).
func settleIndexConflicts(root string, b *reviewBatch, mergeErr error) error {
	raw, err := batchGit(root, "diff", "--name-only", "--relative", "--diff-filter=U")
	if err != nil || strings.TrimSpace(raw) == "" {
		return mergeErr
	}
	// Only the batch's own merge is settled here (finish F01).
	mergeHead, herr := batchGit(root, "rev-parse", "--verify", "--quiet", "MERGE_HEAD")
	tip, terr := batchGit(root, "rev-parse", "--verify", "--quiet", b.Branch)
	if herr != nil || terr != nil || mergeHead != tip {
		return fmt.Errorf("the merge in progress in %s is not the batch's (%s); %v", root, b.Branch, mergeErr)
	}
	conflicted := strings.Split(raw, "\n")
	others := []string{}
	for _, path := range conflicted {
		if !posemodel.IndexGeneratedPath(root, path) {
			others = append(others, path)
		}
	}
	if len(others) > 0 {
		if _, err := batchGit(root, "merge", "--abort"); err != nil {
			return fmt.Errorf("merging %s conflicts in %s, and aborting the merge failed (%v): the merge is still in progress in %s; resolve or abort it by hand", b.Branch, strings.Join(others, ", "), err, root)
		}
		return fmt.Errorf("merging %s conflicts in %s; the merge was aborted and nothing changed: resolve it with git merge %s, then finish again", b.Branch, strings.Join(others, ", "), b.Branch)
	}
	// The conflicted indexes take any side: they are regenerated next.
	for _, path := range conflicted {
		if _, err := batchGit(root, "checkout", "--theirs", "--", path); err != nil {
			if _, err := batchGit(root, "checkout", "--ours", "--", path); err != nil {
				if _, err := batchGit(root, "rm", "-q", "--", path); err != nil {
					_, _ = batchGit(root, "merge", "--abort")
					return fmt.Errorf("the conflicted index %s could not be taken from either side: %w", path, err)
				}
				continue
			}
		}
		if _, err := batchGit(root, "add", "--", path); err != nil {
			_, _ = batchGit(root, "merge", "--abort")
			return err
		}
	}
	if _, err := batchGit(root, "commit", "-q", "--cleanup=verbatim", "-m", "chore(pose): bring in review batch "+b.ID, "-m", "POSE-Spec: "+b.Trailer); err != nil {
		_, _ = batchGit(root, "merge", "--abort")
		return err
	}
	// The regeneration was recorded as owed before the merge (N21).
	return regenerateBatchIndex(root, b)
}

// regenerateBatchIndex regenerates the index over the merged history, which
// holds both sides' trailers, and commits it under the batch's trailer.
func regenerateBatchIndex(root string, b *reviewBatch) error {
	if code, out, errOut := batchStep(root, "index"); code != 0 {
		return fmt.Errorf("the batch was merged, and regenerating its conflicted indexes failed: %s; run pose index and commit it, then finish again", lastLine(strings.TrimSpace(out+"\n"+errOut)))
	}
	paths, err := worktreeChanges(root)
	if err != nil {
		return err
	}
	stray := []string{}
	for _, path := range paths {
		if !posemodel.IndexGeneratedPath(root, path) {
			stray = append(stray, path)
		}
	}
	if len(stray) > 0 {
		return fmt.Errorf("the batch was merged, and the index left changes it does not generate (%s); commit or discard them, then finish again", strings.Join(stray, ", "))
	}
	if len(paths) > 0 {
		if _, err := commitIndexPaths(root, paths, "chore(pose): regenerate the indexes of review batch "+b.ID); err != nil {
			return err
		}
	}
	b.PendingIndex = false
	return saveBatch(root, b)
}

// pendingIndexAside leaves out the generated files of a regeneration the
// batch still owes: its retry rewrites and commits them.
func pendingIndexAside(root string, b *reviewBatch, paths []string) []string {
	if !b.PendingIndex {
		return paths
	}
	// Only a merge already in the origin owes the regeneration: before
	// it, generated edits are the origin's own and keep the tree unclean
	// (batch round 21, finish N31).
	if _, err := batchGit(root, "merge-base", "--is-ancestor", b.Branch, "HEAD"); err != nil {
		return paths
	}
	kept := []string{}
	for _, p := range paths {
		if !posemodel.IndexGeneratedPath(root, p) {
			kept = append(kept, p)
		}
	}
	return kept
}

// finishOriginPreflight refuses a finish whose origin is under another Git
// operation or holds uncommitted changes other than the batch's own pending
// index outputs.
func finishOriginPreflight(root string, b *reviewBatch) error {
	if op := gitOperationInProgress(root); op != "" {
		return fmt.Errorf("a %s is in progress in %s; conclude or abort it, then finish again", op, root)
	}
	all, err := worktreeChanges(root)
	if err != nil {
		return err
	}
	if paths := pendingIndexAside(root, b, all); len(paths) > 0 {
		shown := paths
		if len(shown) > 5 {
			shown = append(append([]string{}, shown[:5]...), fmt.Sprintf("and %d more", len(paths)-5))
		}
		return fmt.Errorf("%s has uncommitted changes (%s); finish merges into a clean tree: commit or set them aside, then finish again", root, strings.Join(shown, ", "))
	}
	return nil
}

// gitOperationInProgress names a merge, cherry-pick, revert or rebase under
// way in root, or "" when none is.
func gitOperationInProgress(root string) string {
	for _, ref := range []struct{ ref, name string }{{"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"}} {
		if _, err := batchGit(root, "rev-parse", "--verify", "--quiet", ref.ref); err == nil {
			return ref.name
		}
	}
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		path, err := batchGit(root, "rev-parse", "--git-path", dir)
		if err != nil {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if _, err := os.Lstat(path); err == nil {
			return "rebase"
		}
	}
	return ""
}

// failedSteps names what failed in a validation's output, so a refused
// batch says which step stopped it (at most five lines).
func failedSteps(output string) string {
	lines := []string{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		failed := strings.Contains(line, ": failed") || strings.Contains(" "+line+" ", " fail ") || strings.HasPrefix(line, "--- FAIL")
		if failed && len(lines) < 5 {
			if len(line) > 300 {
				line = line[:300] + "…"
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "; " + strings.Join(lines, "; ")
}

// dispatchNote is what a dispatch said when it failed: its error field under
// --json, or its last line.
func dispatchNote(out, errOut string) string {
	var doc struct {
		Error string `json:"error"`
	}
	if json.Unmarshal([]byte(out), &doc) == nil && doc.Error != "" {
		return doc.Error
	}
	return lastLine(strings.TrimSpace(errOut))
}

// canResume is the engine's own answer: the run's plan resumes in store.
func canResume(planner posemodel.DispatchPlanner, run string) bool {
	_, err := planner.PlanReviewResume(run)
	return err == nil
}

// resealScope seals the scope again at the batch head, in a group of its
// own, when its interrupted run can no longer resume.
func resealScope(wt string, b *reviewBatch, s *reviewBatchScope, why string) error {
	ref := "spec:" + s.Slug
	if err := requireCleanStep(wt, "the seal of "+ref); err != nil {
		return err
	}
	code, out, errOut := batchStep(wt, "review", "bundle", ref, "--seal", "--lead", b.Lead)
	if code != 0 {
		s.State, s.Reason = batchFailed, "the interrupted run cannot resume ("+why+") and the seal was refused: "+lastLine(strings.TrimSpace(out+"\n"+errOut))
		return nil
	}
	if _, err := commitStepUnder(wt, "chore(pose): seal "+ref+" again at the batch head", b.Trailer, batchStepOutputs(wt, "review-bundles/")); err != nil {
		return err
	}
	s.State, s.Run, s.ResetAt, s.Reason = batchSealed, "", "", "sealed again: the interrupted run cannot resume ("+why+")"
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "review_bundle.id="); ok {
			s.Bundle = strings.TrimSpace(v)
		}
	}
	s.Group = batchGroupName("resealed", b.ID, s.Slug)
	openGroup(b, s.Group, s.Slug)
	return nil
}

// memberOfGroup: a scope sealed again belongs to its new group only (batch
// round 16).
func memberOfGroup(s *reviewBatchScope, group string) bool {
	return s.Group == "" || s.Group == group
}

// openGroup opens group for slug: an existing one is reused, so a scope
// sealed again twice has one group to do, not one per seal (batch round 16).
func openGroup(b *reviewBatch, group, slug string) {
	for gi := range b.Groups {
		if b.Groups[gi].Name == group {
			b.Groups[gi].Done = false
			return
		}
	}
	b.Groups = append(b.Groups, reviewBatchGroup{Name: group, Members: []string{slug}})
}

// resealMember seals a group member again at the batch head and keeps it in
// its group (batch round 16).
func resealMember(wt string, b *reviewBatch, s *reviewBatchScope) error {
	ref := "spec:" + s.Slug
	if err := requireCleanStep(wt, "the seal of "+ref); err != nil {
		return err
	}
	code, out, errOut := batchStep(wt, "review", "bundle", ref, "--seal", "--lead", b.Lead)
	if code != 0 {
		s.State, s.Reason = batchFailed, "its bundle is no longer current and the seal was refused: "+lastLine(strings.TrimSpace(out+"\n"+errOut))
		return nil
	}
	if _, err := commitStepUnder(wt, "chore(pose): seal "+ref+" again at the batch head", b.Trailer, batchStepOutputs(wt, "review-bundles/")); err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, "review_bundle.id="); ok {
			s.Bundle = strings.TrimSpace(v)
		}
	}
	s.State, s.Reason = batchSealed, "sealed again: its bundle was no longer current"
	return nil
}

// batchGroupName is a group name the native delegate accepts (a slug of at
// most 64 characters): kind, batch and member, the member shortened with a
// digest when the whole would be longer (batch round 14, prepares F09).
func batchGroupName(kind, id, slug string) string {
	name := kind + "-" + id + "-" + slug
	if posemodel.ValidateReviewGroupName(name) == nil {
		return name
	}
	sum := sha256.Sum256([]byte(kind + "\x00" + id + "\x00" + slug))
	tag := hex.EncodeToString(sum[:])[:10]
	short := kind + "-" + tag + "-" + slug
	if len(short) > 64 {
		short = strings.TrimRight(short[:64], "-.")
	}
	return short
}

// boundGroupNames renames a recorded group the delegate would refuse, and
// its members' references, the same way every time: a batch prepared before
// the bound keeps running.
func boundGroupNames(b *reviewBatch) {
	for gi := range b.Groups {
		g := &b.Groups[gi]
		if posemodel.ValidateReviewGroupName(g.Name) == nil || len(g.Members) != 1 {
			continue
		}
		kind, _, _ := strings.Cut(g.Name, "-")
		renamed := batchGroupName(kind, b.ID, g.Members[0])
		for si := range b.Scopes {
			if b.Scopes[si].Group == g.Name {
				b.Scopes[si].Group = renamed
			}
		}
		g.Name = renamed
	}
}

// batchActivityState digests what a batch verb left: each scope's state and
// run, and each group's progress.
func batchActivityState(b *reviewBatch) string {
	h := sha256.New()
	for _, sc := range b.Scopes {
		h.Write([]byte(sc.Slug + "\x00" + sc.State + "\x00" + sc.Run + "\x00"))
	}
	for _, g := range b.Groups {
		h.Write([]byte(g.Name + "\x00" + strconv.FormatBool(g.Done) + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// closingMarkerPath is where a close leaves its marker: in the batch
// worktree's own Git directory, outside the tree.
func closingMarkerPath(wt, slug string) (string, error) {
	dir, err := batchGit(wt, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pose-batch-closing-"+slug), nil
}

// stepChanges are the worktree's changes a batch step answers for: a
// closeout checkpoint is the operational state of a close that stopped, not
// a record, and is never committed or held against another step.
func stepChanges(dir string) ([]string, error) {
	paths, err := worktreeChanges(dir)
	if err != nil {
		return nil, err
	}
	checkpoints := strings.TrimSuffix(posemodel.InstanceRel(dir, "closeout-plans"), "/") + "/"
	out := paths[:0]
	for _, p := range paths {
		if !strings.HasPrefix(p, checkpoints) {
			out = append(out, p)
		}
	}
	return out, nil
}

// discardCloseCheckpoints removes the untracked closeout checkpoints of the
// worktree; a checkpoint the history tracks or the index stages is left for
// the caller to report. The whole inventory is classified first: with any
// other change in the worktree, or a Git read that fails, nothing is
// removed (batch round 27, N602).
func discardCloseCheckpoints(dir string) error {
	// The whole inventory is classified before anything is removed, the
	// checkpoint directory included: every change there must be an
	// untracked checkpoint the engine verifies as its own; a staged or
	// tracked one, any other file there, or any change elsewhere refuses,
	// and nothing is removed (batch round 28, N702).
	paths, err := worktreeChanges(dir)
	if err != nil {
		return err
	}
	checkpoints := strings.TrimSuffix(posemodel.InstanceRel(dir, "closeout-plans"), "/") + "/"
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(dir, "ls-files", "--others", "-z", "--", checkpoints))
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	untracked := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			untracked[p] = true
		}
	}
	// A name the index or HEAD holds is not an untracked checkpoint, even
	// when the working tree holds a new file there: a staged deletion of a
	// tracked checkpoint with a file recreated in its place is a change to
	// report, never content to remove (batch round 30, N901).
	staged, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(dir, "diff", "--cached", "--name-only", "--no-renames", "-z", "HEAD", "--", checkpoints))
	if err != nil {
		return fmt.Errorf("git diff --cached: %w", err)
	}
	inHead, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(dir, "ls-tree", "-r", "--name-only", "-z", "--full-name", "HEAD", "--", checkpoints))
	if err != nil {
		return fmt.Errorf("git ls-tree: %w", err)
	}
	for _, p := range strings.Split(string(staged)+"\x00"+string(inHead), "\x00") {
		if p != "" {
			delete(untracked, p)
		}
	}
	store := cliGovernedStore(dir)
	removable, others := []string{}, []string{}
	for _, p := range paths {
		name, inCheckpoints := strings.CutPrefix(p, checkpoints)
		if inCheckpoints && untracked[p] && ownCloseCheckpoint(posemodel.Checkpoints(store), name) {
			removable = append(removable, p)
			continue
		}
		others = append(others, p)
	}
	if len(others) > 0 {
		return errors.New("the batch worktree has uncommitted changes (" + strings.Join(others, ", ") + "); commit or discard them in " + dir + " first")
	}
	for _, p := range removable {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// ownCloseCheckpoint tells whether name, in the checkpoint directory, is a
// closeout checkpoint the engine reads as valid for the spec its name
// gives: a file name alone is no proof of the engine's ownership.
func ownCloseCheckpoint(checkpoints posemodel.CheckpointService, name string) bool {
	slug, ok := strings.CutPrefix(name, "spec-")
	if !ok || strings.Contains(name, "/") || !strings.HasSuffix(slug, ".json") {
		return false
	}
	ref := "spec:" + strings.TrimSuffix(slug, ".json")
	read := checkpoints.InspectCloseoutCheckpoint(ref)
	return read.State == posemodel.CheckpointValid && read.Checkpoint != nil && read.Checkpoint.Scope == ref
}

// generatedIndexCopies are the generated index directories a distributed
// tree keeps under the worktree (a scaffold copy of .pose/indexes).
func generatedIndexCopies(wt string) []string {
	out, err := batchGit(wt, "ls-files", "--", "*/.pose/indexes/*")
	if err != nil || out == "" {
		return nil
	}
	seen := map[string]bool{}
	dirs := []string{}
	for _, f := range strings.Split(out, "\n") {
		i := strings.LastIndex(f, "/.pose/indexes/")
		if i < 0 {
			continue
		}
		d := f[:i] + "/.pose/indexes/"
		if !seen[d] {
			seen[d] = true
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// batchPreparing is the state of a batch whose prepare has not finished.
const batchPreparing = "preparing"

func errPreparing(b *reviewBatch) error {
	return fmt.Errorf("batch %s stopped while it was being prepared: its scopes and groups are incomplete; `pose review batch finish --abandon` removes it, and a new prepare starts again", b.ID)
}

// unengagedCount is how many unengaged runs the batch's members were sent
// back from.
func unengagedCount(b *reviewBatch) int {
	n := 0
	for i := range b.Scopes {
		n += len(b.Scopes[i].Unengaged)
	}
	return n
}

// undecidedFollowUps lists the follow-ups that still take a decision, and
// the members whose follow-ups could not be read, which are owed one too
// (batch round 22, L410).
func undecidedFollowUps(b *reviewBatch) []string {
	out := []string{}
	for i := range b.Scopes {
		for _, id := range b.Scopes[i].undecided() {
			out = append(out, b.Scopes[i].Slug+" "+id)
		}
		if b.Scopes[i].FollowUpsUnknown {
			out = append(out, b.Scopes[i].Slug+" (follow-ups not read)")
		}
	}
	return out
}

// instantAfter reports whether timestamp a is later than b. Run records
// write RFC3339Nano, which drops trailing zeros, and batches RFC3339: a
// string comparison puts 05:00:00.1Z before 05:00:00Z (batch round 24 of
// pose-review-batch-retries-an-unengaged-run, N1). An unreadable value
// falls back to the string order it had.
func instantAfter(a, b string) bool {
	at, aerr := time.Parse(time.RFC3339Nano, a)
	bt, berr := time.Parse(time.RFC3339Nano, b)
	if aerr != nil || berr != nil {
		return a > b
	}
	return at.After(bt)
}

// cleanForValidation readies the worktree for the batch validation: a
// closeout checkpoint a stopped close left is untracked material, and a
// validation over it binds no spec's material (every scope reads
// "unavailable" and no seal finds evidence: batch round 26). It is removed,
// as finish removes it; the close starts over the next time.
func cleanForValidation(wt string) error {
	if err := discardCloseCheckpoints(wt); err != nil {
		return err
	}
	if err := requireCleanStep(wt, "the batch validation"); err != nil {
		return err
	}
	if paths, err := worktreeChanges(wt); err != nil || len(paths) > 0 {
		if err == nil {
			err = fmt.Errorf("the batch worktree is not clean before the validation: %s", strings.Join(paths, ", "))
		}
		return err
	}
	return nil
}

// boundTraceBlockers renders the trace gate's blockers for a scope reason:
// each one escaped and cut to a line, and at most ten of them, so a
// malformed trace cannot fill the batch record or the terminal (batch round
// 27 of pose-review-batch-seals-only-closable-specs, N1).
func boundTraceBlockers(blockers []string) string {
	const most, width = 10, 200
	shown := make([]string, 0, most)
	for i, b := range blockers {
		if i == most {
			shown = append(shown, fmt.Sprintf("and %d more", len(blockers)-most))
			break
		}
		b = escapeFindingText(b)
		// Cut on a rune boundary (batch round 28, TraceUTF8).
		if len(b) > width {
			cut := width
			for cut > 0 && !utf8.RuneStart(b[cut]) {
				cut--
			}
			b = b[:cut] + "…"
		}
		shown = append(shown, b)
	}
	return strings.Join(shown, "; ")
}

// preparedBatchGroups are the proposed groups restricted to the sealed
// scopes, each other sealed scope alone, fitted to the workers: with more
// workers than groups the largest groups are split so each worker has a
// group (spec pose-review-batch-groups-fit-the-workers R2); with
// review.batch_parallel_groups=groups the parallelism already follows the
// groups (D2).
func preparedBatchGroups(root, id string, proposed []reviewBatchGroup, scopes []reviewBatchScope, sealed map[string]bool) []reviewBatchGroup {
	groups := []reviewBatchGroup{}
	placed := map[string]bool{}
	for _, g := range proposed {
		members := []string{}
		for _, m := range g.Members {
			if sealed[m] && !placed[m] {
				members = append(members, m)
				placed[m] = true
			}
		}
		if len(members) > 0 {
			in := map[string]bool{}
			for _, m := range members {
				in[m] = true
			}
			edges := [][2]string{}
			for _, e := range g.Edges {
				if in[e[0]] && in[e[1]] {
					edges = append(edges, e)
				}
			}
			groups = append(groups, reviewBatchGroup{Name: g.Name, Members: members, Edges: edges})
		}
	}
	for _, s := range scopes {
		if s.State == batchSealed && !placed[s.Slug] {
			groups = append(groups, reviewBatchGroup{Name: batchGroupName("solo", id, s.Slug), Members: []string{s.Slug}})
		}
	}
	return fitBatchGroups(root, groups)
}

// fitBatchGroups splits the groups to the parallelism the run resolves.
func fitBatchGroups(root string, groups []reviewBatchGroup) []reviewBatchGroup {
	workers, _, err := batchParallelismOf(root, len(groups), 0)
	if err != nil {
		return groups
	}
	return splitGroupsToFit(groups, workers)
}

// splitGroupsToFit splits the largest group in two until there are as many
// groups as workers or no group has more than one member (spec
// pose-review-batch-groups-fit-the-workers R2, D1). Each part keeps the
// group's name with a suffix, says why it was split, and keeps the links
// that formed it: the split chosen leaves both parts linked when the group's
// links allow it (batch round 28, F2), else it keeps the members' order.
func splitGroupsToFit(groups []reviewBatchGroup, workers int) []reviewBatchGroup {
	return splitGroupsToFitOf(groups, workers, workers)
}

// splitGroupsToFitOf splits groups until they are target, and names the
// workers the run has in the reason: a target below them leaves room for
// groups already under way (batch round 30, G33).
func splitGroupsToFitOf(groups []reviewBatchGroup, target, workers int) []reviewBatchGroup {
	out := append([]reviewBatchGroup(nil), groups...)
	for len(out) < target {
		largest := -1
		for i, g := range out {
			if len(g.Members) > 1 && (largest < 0 || len(g.Members) > len(out[largest].Members)) {
				largest = i
			}
		}
		if largest < 0 {
			break
		}
		g := out[largest]
		firstMembers, secondMembers := linkedSplit(g)
		reason := fmt.Sprintf("split to fit %d workers", workers)
		from, original, originalEdges := g.SplitFrom, g.Original, g.OriginalEdges
		if from == "" {
			from, original, originalEdges = g.Name, append([]string(nil), g.Members...), g.Edges
		}
		part := func(suffix string, members []string) reviewBatchGroup {
			return reviewBatchGroup{Name: splitGroupName(g.Name, suffix), Members: members, Reason: reason, Edges: edgesWithin(g.Edges, members), SplitFrom: from, Original: original, OriginalEdges: originalEdges}
		}
		out = append(out[:largest], append([]reviewBatchGroup{part("a", firstMembers), part("b", secondMembers)}, out[largest+1:]...)...)
	}
	return out
}

// linkedSplit divides g's members in two parts, each linked by g's edges:
// the largest such part of at most half grown from a member, in members'
// order, whose rest stays linked too. A group whose links allow no such
// split (or that records none) is cut at the middle of its order.
func linkedSplit(g reviewBatchGroup) ([]string, []string) {
	half := (len(g.Members) + 1) / 2
	if len(g.Edges) > 0 {
		adjacent := map[string][]string{}
		for _, e := range g.Edges {
			adjacent[e[0]] = append(adjacent[e[0]], e[1])
			adjacent[e[1]] = append(adjacent[e[1]], e[0])
		}
		for size := half; size >= 1; size-- {
			for _, seed := range g.Members {
				part := map[string]bool{seed: true}
				queue := []string{seed}
				for len(queue) > 0 && len(part) < size {
					m := queue[0]
					queue = queue[1:]
					for _, next := range adjacent[m] {
						if !part[next] && len(part) < size {
							part[next] = true
							queue = append(queue, next)
						}
					}
				}
				if len(part) != size {
					continue
				}
				first, second := []string{}, []string{}
				for _, m := range g.Members {
					if part[m] {
						first = append(first, m)
					} else {
						second = append(second, m)
					}
				}
				if linkedBy(second, g.Edges) {
					return first, second
				}
			}
		}
	}
	return append([]string(nil), g.Members[:half]...), append([]string(nil), g.Members[half:]...)
}

// linkedBy tells whether members form one component under edges.
func linkedBy(members []string, edges [][2]string) bool {
	if len(members) <= 1 {
		return true
	}
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
	}
	adjacent := map[string][]string{}
	for _, e := range edges {
		if in[e[0]] && in[e[1]] {
			adjacent[e[0]] = append(adjacent[e[0]], e[1])
			adjacent[e[1]] = append(adjacent[e[1]], e[0])
		}
	}
	seen := map[string]bool{members[0]: true}
	queue := []string{members[0]}
	for len(queue) > 0 {
		m := queue[0]
		queue = queue[1:]
		for _, next := range adjacent[m] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return len(seen) == len(members)
}

// edgesWithin keeps the edges between members.
func edgesWithin(edges [][2]string, members []string) [][2]string {
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
	}
	out := [][2]string{}
	for _, e := range edges {
		if in[e[0]] && in[e[1]] {
			out = append(out, e)
		}
	}
	return out
}

// refitFreshGroups fits again, to the workers this run resolves, the groups
// no member of which has started: parts of one proposed group that are all
// fresh are joined back, then the fresh groups are split until the groups
// still to do fill the workers. A started group keeps its identity (batch
// round 28, F1).
// freshRefitPlan splits the groups into those kept as they are and the fresh
// ones a refit fits again, with every all-fresh split family joined back.
func freshRefitPlan(b *reviewBatch, started map[string]bool) (kept, pending []reviewBatchGroup) {
	fresh := func(g reviewBatchGroup) bool {
		if g.Done || started[g.Name] {
			return false
		}
		for _, m := range g.Members {
			s := b.scope(m)
			// A member a failed preflight left not started, with no run and
			// no limit it waits for, never started either: its group is
			// fitted again with the sealed ones (batch round 32, Fit51).
			// The ledger and running guards above still keep a group any
			// run reached.
			neverStarted := s != nil && s.State == batchNotStarted && s.ResetAt == "" && !s.UsageLimited
			if s == nil || (s.State != batchSealed && !neverStarted) || s.Run != "" || s.Group != g.Name {
				return false
			}
		}
		return true
	}
	// A family joins back only when its original members are recorded and
	// every one is a scope of the batch: a missing family would rejoin as an
	// empty group, and an unknown member has no scope to dispatch (batch
	// round 33, Fit63). Its parts are fitted again as they are.
	familyKnown := func(g reviewBatchGroup) bool {
		if len(g.Original) == 0 {
			return false
		}
		for _, m := range g.Original {
			if b.scope(m) == nil {
				return false
			}
		}
		return true
	}
	allFresh := map[string]bool{}
	for _, g := range b.Groups {
		if g.SplitFrom == "" {
			continue
		}
		if _, seen := allFresh[g.SplitFrom]; !seen {
			allFresh[g.SplitFrom] = true
		}
		allFresh[g.SplitFrom] = allFresh[g.SplitFrom] && fresh(g) && familyKnown(g)
	}
	kept, pending = []reviewBatchGroup{}, []reviewBatchGroup{}
	joined := map[string]bool{}
	for _, g := range b.Groups {
		switch {
		case g.SplitFrom != "" && allFresh[g.SplitFrom]:
			if !joined[g.SplitFrom] {
				joined[g.SplitFrom] = true
				pending = append(pending, reviewBatchGroup{Name: g.SplitFrom, Members: append([]string(nil), g.Original...), Edges: g.OriginalEdges})
			}
		case fresh(g):
			pending = append(pending, g)
		default:
			kept = append(kept, g)
		}
	}
	return kept, pending
}

func refitFreshGroups(b *reviewBatch, workers int, started map[string]bool) {
	kept, pending := freshRefitPlan(b, started)
	if len(pending) == 0 {
		return
	}
	todo := 0
	for _, g := range kept {
		if !g.Done {
			todo++
		}
	}
	fitted := splitGroupsToFitOf(pending, max(workers-todo, len(pending)), workers)
	b.Groups = append(kept, fitted...)
	for _, g := range fitted {
		for _, m := range g.Members {
			if s := b.scope(m); s != nil {
				s.Group = g.Name
			}
		}
	}
}

// splitGroupName names a part of group: the name with a suffix, shortened
// to stay a valid group name.
func splitGroupName(group, part string) string {
	name := group + "-" + part
	if posemodel.ValidateReviewGroupName(name) == nil {
		return name
	}
	sum := sha256.Sum256([]byte(group))
	return "split-" + hex.EncodeToString(sum[:])[:12] + "-" + part
}

// batchSealJob is one seal of a batch preparation: the scope it fills, the
// ref, and what the seal answered.
type batchSealJob struct {
	scope       int
	ref         string
	code        int
	out, errOut string
}

// sealInBatch seals ref in this process, as `pose review bundle <ref> --seal
// --lead <lead>` does in the worktree, and answers with its exit code and
// output. One process seals every scope of the batch, so what each seal
// reads (the spec catalogue, the integrity index, the review plan) is read
// once and not once per process (spec
// pose-review-batch-prepare-reuses-and-parallelizes R3).
func sealInBatch(sealer posemodel.BundleSealer, ref, lead string) (int, string, string) {
	bundle, err := sealer.SealReviewBundleLead(ref, lead, core.SystemClock().Now())
	var out, errOut strings.Builder
	if err != nil {
		errOut.WriteString("pose review bundle: " + err.Error() + "\n")
		if bundle.BundleID == "" {
			return 1, out.String(), errOut.String()
		}
	}
	out.WriteString("review_bundle.id=" + bundle.BundleID + "\n")
	for _, warning := range bundle.Warnings {
		out.WriteString("[WARN] " + warning + "\n")
	}
	for _, blocker := range bundle.Blockers {
		errOut.WriteString("[ERROR] " + blocker + "\n")
	}
	if err != nil || len(bundle.Blockers) > 0 {
		return 1, out.String(), errOut.String()
	}
	return 0, out.String(), errOut.String()
}

// runBatchSeals runs the seals in order, in this process: the governance
// write guard admits one seal of a project at a time.
func runBatchSeals(sealer posemodel.BundleSealer, lead string, jobs []batchSealJob) []batchSealJob {
	out := append([]batchSealJob(nil), jobs...)
	for i := range out {
		out[i].code, out[i].out, out[i].errOut = batchSeal(sealer, out[i].ref, lead)
		// A fatal result stops the preparation before another scope is
		// sealed (batch round 31, Stop3).
		if batchSealFatal(out[i]) {
			return out[:i+1]
		}
	}
	return out
}

// batchSeal seals one scope; tests replace it.
var batchSeal = sealInBatch

// batchSealFatal reports whether a seal was made without the implementing
// execution, which no approval can follow: the whole preparation stops
// (R5).
func batchSealFatal(job batchSealJob) bool {
	text := job.out + "\n" + job.errOut
	return strings.Contains(text, "names no implementation execution") || strings.Contains(text, "unknown implementation vendor")
}
