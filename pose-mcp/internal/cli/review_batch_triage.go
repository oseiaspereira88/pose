package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// The follow-up triage of a review batch (spec
// pose-review-batch-asks-a-disposition-per-follow-up): the convergence rule
// decides what blocks an approval; the implementer decides, on merit, what is
// fixed now. Every follow-up of a conclusion takes a recorded decision — fix
// now, or wait with a reason — before its scope closes or the batch finishes.

const reviewTriageSchema = "pose.review.triage/v1"

const (
	triageFix  = "fix"
	triageWait = "wait"
)

// batchFollowUp is one follow-up of a scope's conclusion and its decision.
type batchFollowUp struct {
	ID          string `json:"id"`
	Severity    string `json:"severity,omitempty"`
	Text        string `json:"text"`
	Disposition string `json:"disposition,omitempty"`
	Reason      string `json:"reason,omitempty"`
	DecidedAt   string `json:"decided_at,omitempty"`
}

// undecided lists the scope's follow-ups that still take a decision.
func (s *reviewBatchScope) undecided() []string {
	ids := []string{}
	// A batch recorded before triage lists follow-ups with no decision to
	// take: they are not settled (batch round 15, triage F02).
	if len(s.Triage) == 0 && len(s.FollowUps) > 0 {
		return []string{"(follow-ups recorded before triage: run `pose review batch run` to read them again from the conclusion)"}
	}
	for _, f := range s.Triage {
		if f.Disposition == "" {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// toFix lists the scope's follow-ups chosen to be fixed now.
func (s *reviewBatchScope) toFix() []string {
	ids := []string{}
	for _, f := range s.Triage {
		if f.Disposition == triageFix {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// triageFollowUps turns a conclusion's follow-ups into the scope's triage,
// each without a decision.
func triageFollowUps(follow []reviewFollowUp) []batchFollowUp {
	out := []batchFollowUp{}
	for _, f := range follow {
		where := f.File
		if where != "" && f.Line > 0 {
			where += fmt.Sprintf(":%d", f.Line)
		}
		text := f.Summary
		if where != "" {
			text = where + " — " + text
		}
		out = append(out, batchFollowUp{ID: f.ID, Severity: f.Severity, Text: text})
	}
	return out
}

// settleApproval decides what an approved scope does next: it waits for its
// triage, goes back for the follow-ups chosen to fix, or closes.
func settleApproval(wt string, s *reviewBatchScope) {
	if open := s.undecided(); len(open) > 0 {
		s.State = batchApproved
		s.Reason = fmt.Sprintf("approved; %d follow-up(s) take a decision before the close: %s", len(open), triageCommand(s.Slug))
		return
	}
	if fix := s.toFix(); len(fix) > 0 {
		s.State = batchChangesRequested
		s.Reason = "approved, with follow-ups chosen to fix now: " + strings.Join(fix, ", ") + "; the fix is reviewed in the next round"
		return
	}
	// Approved before the close is tried: a close that stops leaves the
	// scope approved, for the next run to close, never sealed and reviewed
	// again.
	s.State = batchApproved
	closeApproved(wt, s)
}

// waitClassificationOnly matches a reason that only says why a follow-up
// does not block: the convergence rule decides what blocks, never what is
// implemented, so it is no reason to wait.
var waitClassificationOnly = regexp.MustCompile(`(?i)convergence rule|not a blocker|(does not|doesn't|neither) breaks? (a |any |the )?(stated )?requirement|requirement nor (a )?contract|only a low|it is (a )?low`)

// waitConcreteCause names a cause a wait can rest on: a dependency, a
// scheduled rollout or external event, a precondition or the cost of doing
// it now. A spec slug has at least two words after pose-: `pose-policy` in
// "not a blocker under pose-policy" names no dependency (batch round 30,
// Wait12).
var waitConcreteCause = regexp.MustCompile(`(?i)\b(depends? on|dependency|waits? (for|on)|until|after (the )?(spec|switch|release|rollout|migration)|rollout|precondition|requires?|needs?|blocked by|cost|spec:? ?[a-z0-9-]{6,}|pose(-[a-z0-9]+){2,}|ships?|lands?|scheduled|planned|upstream|(on|by|next) (monday|tuesday|wednesday|thursday|friday|saturday|sunday|week|month|release))\b`)

// waitRestatesOnly reports whether a wait reason only restates why its
// follow-up does not block. The reason is normalized before it is matched,
// so doubled spacing does not hide a restatement (batch round 34, Wait16).
func waitRestatesOnly(reason string) bool {
	spaced := strings.Join(strings.Fields(reason), " ")
	return waitClassificationOnly.MatchString(spaced) && !waitConcreteCause.MatchString(spaced)
}

func normalizedReason(reason string) string {
	return strings.ToLower(strings.Join(strings.Fields(reason), " "))
}

// checkWaitReasons refuses a wait whose reason is shared with another wait
// of the batch, recorded or in the same call, or that only restates the
// follow-up's classification.
func checkWaitReasons(b *reviewBatch, decisions []triageDecision) error {
	seen := map[string]string{}
	for i := range b.Scopes {
		for _, f := range b.Scopes[i].Triage {
			if f.Disposition == triageWait && strings.TrimSpace(f.Reason) != "" {
				seen[normalizedReason(f.Reason)] = b.Scopes[i].Slug + " " + f.ID
			}
		}
	}
	for _, d := range decisions {
		if d.Disposition != triageWait {
			continue
		}
		key := d.Slug + " " + d.ID
		// A reason that also names why it waits (a dependency, a rollout,
		// its cost) is no restatement (batch round 28, Triage10Reason).
		if waitRestatesOnly(d.Reason) {
			return fmt.Errorf("%s: the reason restates why it does not block; a wait says why this follow-up is better done later (its cost, a dependency, a rollout), or it is fixed now", key)
		}
		n := normalizedReason(d.Reason)
		if other, ok := seen[n]; ok && other != key {
			return fmt.Errorf("%s: the reason is the one given to %s; judge each follow-up on its own and say why this one waits", key, other)
		}
		seen[n] = key
	}
	return nil
}

func triageCommand(slug string) string {
	return "`pose review batch triage " + slug + " <follow-up> fix|wait --reason <why>`"
}

// triageRecordRel is the triage record of a conclusion, relative to root.
func triageRecordRel(root, slug, run string) string {
	return posemodel.InstanceRel(root, filepath.ToSlash(filepath.Join("review-triage", slug, run+".json")))
}

// writeTriageRecord writes the scope's decisions as a review record, which
// the batch commits under its own trailer: it never changes the spec, so an
// approval stays bound to the subject it reviewed.
func writeTriageRecord(wt string, b *reviewBatch, s *reviewBatchScope) (string, error) {
	rel := triageRecordRel(wt, s.Slug, s.Run)
	raw, err := triageRecordBytes(b, s)
	if err != nil {
		return "", err
	}
	if err := writeInsideRoot(wt, rel, append(raw, '\n')); err != nil {
		return "", err
	}
	return rel, nil
}

// uniqueTriageDecisions refuses a scope and follow-up decided more than
// once: the later decision would overwrite the first (batch round 28, F09).
func uniqueTriageDecisions(decisions []triageDecision) error {
	keys := map[string]bool{}
	for _, d := range decisions {
		key := d.Slug + "\x00" + d.ID
		if keys[key] {
			return fmt.Errorf("%s %s is decided more than once; give one decision per follow-up", d.Slug, d.ID)
		}
		keys[key] = true
	}
	return nil
}

// triageRecordBytes is the scope's triage record as it is written, refused
// when the reader's bound would not read it back (batch round 28,
// Triage10ReadLimit, F10).
func triageRecordBytes(b *reviewBatch, s *reviewBatchScope) ([]byte, error) {
	doc := map[string]any{
		"schema":     reviewTriageSchema,
		"scope":      "spec:" + s.Slug,
		"run":        s.Run,
		"batch":      b.ID,
		"follow_ups": s.Triage,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(raw)+1 > triageRecordMaxBytes {
		return nil, fmt.Errorf("the triage record of spec:%s would exceed %d bytes; shorten the reasons and triage again", s.Slug, triageRecordMaxBytes)
	}
	return raw, nil
}

// writeInsideRoot writes rel under root without leaving it: every component
// is resolved inside the root, and the record is published by a rename that
// replaces a final link instead of following it (batch round 15, triage F06).
func writeInsideRoot(root, rel string, data []byte) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer r.Close()
	name := filepath.FromSlash(rel)
	if err := r.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	tmp := name + ".tmp-" + strconv.FormatInt(core.SystemClock().Now().UnixNano(), 10)
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		r.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		r.Remove(tmp)
		return err
	}
	if err := r.Rename(tmp, name); err != nil {
		r.Remove(tmp)
		return fmt.Errorf("%s: %w", rel, err)
	}
	return nil
}

// adoptCommittedTriage takes the decisions of the scope's committed triage
// record. The record is read as HEAD holds it: a record written but not
// committed, left by an interrupted triage of another scope, is no
// decision (batch round 34, operator Authority7). A committed decision is
// authoritative over this copy's, which a failed batch save can leave
// older (operator Revision7).
func adoptCommittedTriage(wt, batchID string, s *reviewBatchScope) error {
	rel := triageRecordRel(wt, s.Slug, s.Run)
	raw, err := readCommittedTriageRecord(wt, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot read committed triage %s: %w", rel, err)
	}
	var doc struct {
		Schema    string          `json:"schema"`
		Scope     string          `json:"scope"`
		Run       string          `json:"run"`
		Batch     string          `json:"batch"`
		FollowUps []batchFollowUp `json:"follow_ups"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("cannot decode committed triage %s: %w", rel, err)
	}
	// Only a record of this scope and run, with a decision of the triage's
	// own vocabulary and its reason, settles anything (batch round 20,
	// BT203).
	if doc.Scope != "spec:"+s.Slug || doc.Run != s.Run {
		return nil
	}
	// The record is the triage's own schema, written by this batch, over
	// exactly the follow-ups this copy lists (batch round 21, N303).
	if doc.Schema != reviewTriageSchema || doc.Batch != batchID || len(doc.FollowUps) != len(s.Triage) {
		return nil
	}
	listed := map[string]string{}
	for _, f := range s.Triage {
		listed[f.ID] = f.Text
	}
	for _, f := range doc.FollowUps {
		text, ok := listed[f.ID]
		if !ok || text != f.Text {
			return nil
		}
		delete(listed, f.ID)
	}
	if len(listed) != 0 {
		return nil
	}
	for _, committed := range doc.FollowUps {
		if committed.Disposition != triageFix && committed.Disposition != triageWait || strings.TrimSpace(committed.Reason) == "" {
			continue
		}
		for i := range s.Triage {
			if s.Triage[i].ID == committed.ID {
				s.Triage[i].Disposition, s.Triage[i].Reason, s.Triage[i].DecidedAt = committed.Disposition, committed.Reason, committed.DecidedAt
			}
		}
	}
	return nil
}

// triageReviewBatch records one decision (R2) and moves an approved scope on
// once every follow-up has one (R3).
// triageDecision is one follow-up decision of a triage.
type triageDecision struct {
	Slug, ID, Disposition, Reason string
}

func triageReviewBatch(root, slug, id, disposition, reason string) (*reviewBatch, error) {
	return triageReviewBatchAll(root, []triageDecision{{slug, id, disposition, reason}})
}

// triageReviewBatchAll records decisions in one pass over the batch: every
// decision is checked before any is recorded, each scope's record is
// written and committed once, and the approvals they settle are closed
// after all are recorded (spec pose-operator-scripts-become-verbs R3).
func triageReviewBatchAll(root string, decisions []triageDecision) (*reviewBatch, error) {
	b, err := loadOpenBatch(root)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errors.New("no review batch is open; `pose review batch prepare` opens one")
	}
	if len(decisions) == 0 {
		return b, errors.New("no decision to record")
	}
	type target struct {
		s *reviewBatchScope
		f *batchFollowUp
	}
	targets := make([]target, len(decisions))
	if err := uniqueTriageDecisions(decisions); err != nil {
		return b, err
	}
	for n, d := range decisions {
		s := b.scope(d.Slug)
		if s == nil {
			return b, fmt.Errorf("%s is not a scope of batch %s", d.Slug, b.ID)
		}
		var f *batchFollowUp
		for i := range s.Triage {
			if s.Triage[i].ID == d.ID {
				f = &s.Triage[i]
			}
		}
		if f == nil {
			known := []string{}
			for _, t := range s.Triage {
				known = append(known, t.ID)
			}
			if len(known) == 0 {
				return b, fmt.Errorf("%s has no follow-up to triage", d.Slug)
			}
			return b, fmt.Errorf("%s has no follow-up %s; its follow-ups are %s", d.Slug, d.ID, strings.Join(known, ", "))
		}
		if s.State == batchClosed {
			return b, fmt.Errorf("%s is already closed: a follow-up worth fixing now goes into a spec that remediates it", d.Slug)
		}
		if d.Disposition != triageFix && d.Disposition != triageWait {
			return b, fmt.Errorf("%s %s: the disposition is fix or wait, not %q", d.Slug, d.ID, d.Disposition)
		}
		if strings.TrimSpace(d.Reason) == "" {
			return b, fmt.Errorf("%s %s: a decision says why the follow-up is fixed now or why it waits", d.Slug, d.ID)
		}
		targets[n] = target{s, f}
	}
	// A wait is a judgement of the follow-up itself: one reason given to
	// several follow-ups, or one that only restates why it does not block,
	// is refused (batch round 26: a bulk triage deferred every follow-up
	// with one sentence about the convergence rule).
	// The decisions already committed are adopted before the reasons are
	// checked, so a reason is compared with the authoritative record (F09).
	// Every scope's committed record is adopted, not only the targeted
	// ones: a decision another scope committed before its batch record was
	// saved is a reason already given, and a retry for this scope cannot
	// reuse it (batch round 33, operator N2).
	for i := range b.Scopes {
		if len(b.Scopes[i].Triage) > 0 {
			if err := adoptCommittedTriage(b.Worktree, b.ID, &b.Scopes[i]); err != nil {
				return b, err
			}
		}
	}
	if err := checkWaitReasons(b, decisions); err != nil {
		return b, err
	}
	// The record is written on the batch's own branch, still holding the
	// prepared head (triage F09).
	if branch, err := batchGit(b.Worktree, "symbolic-ref", "--short", "HEAD"); err != nil || branch != b.Branch {
		return b, fmt.Errorf("the batch worktree %s is not on %s; check it out there before triaging", b.Worktree, b.Branch)
	}
	if b.Head != "" {
		if _, err := batchGit(b.Worktree, "merge-base", "--is-ancestor", b.Head, "HEAD"); err != nil {
			return b, fmt.Errorf("%s no longer holds the prepared head %s; nothing was recorded", b.Branch, b.Head)
		}
	}
	order := []*reviewBatchScope{}
	ids := map[*reviewBatchScope][]string{}
	// A refusal after the decisions are applied reports the durable state:
	// the decisions of a scope whose record was not committed are undone
	// (batch round 30, Result12).
	type prior struct {
		f                            *batchFollowUp
		s                            *reviewBatchScope
		disposition, reason, decided string
	}
	priors := []prior{}
	committed := map[*reviewBatchScope]bool{}
	undo := func() {
		for i := len(priors) - 1; i >= 0; i-- {
			if p := priors[i]; !committed[p.s] {
				p.f.Disposition, p.f.Reason, p.f.DecidedAt = p.disposition, p.reason, p.decided
			}
		}
	}
	for _, t := range targets {
		priors = append(priors, prior{t.f, t.s, t.f.Disposition, t.f.Reason, t.f.DecidedAt})
	}
	for n, t := range targets {
		if _, seen := ids[t.s]; !seen {
			// The committed decisions were adopted above (triage F03, F09).
			order = append(order, t.s)
		}
		d := decisions[n]
		t.f.Disposition, t.f.Reason, t.f.DecidedAt = d.Disposition, strings.TrimSpace(d.Reason), core.SystemClock().Now().UTC().Format(time.RFC3339)
		ids[t.s] = append(ids[t.s], d.ID)
	}
	// Every record is measured against the reader's bound before the first
	// is written or committed (F10).
	for _, s := range order {
		if _, err := triageRecordBytes(b, s); err != nil {
			undo()
			return b, err
		}
	}
	// The batch record that will hold every decision is measured too,
	// before any record is committed: reasons that fit one by one can
	// together exceed what the record reads back (batch round 32, N14).
	if _, err := batchRecordBytes(b); err != nil {
		undo()
		return b, err
	}
	// A record with uncommitted changes, staged or not, is refused before
	// any is written: the rollback puts a record back as HEAD holds it, and
	// would otherwise discard that work (batch round 33, N4).
	for _, s := range order {
		if err := triageRecordClean(b.Worktree, triageRecordRel(b.Worktree, s.Slug, s.Run)); err != nil {
			undo()
			return b, err
		}
	}
	for _, s := range order {
		rel, err := writeTriageRecord(b.Worktree, b, s)
		if err != nil {
			undo()
			return b, err
		}
		if _, err := commitPaths(b.Worktree, []string{rel}, "chore(pose): record the triage of spec:"+s.Slug+" follow-up "+strings.Join(ids[s], ", "), b.Trailer); err != nil {
			undo()
			// The rejected record is put back as the last commit holds it,
			// so a retry never reads, and commits, a decision that was
			// refused (batch round 32, N13).
			if rerr := restoreTriageRecord(b.Worktree, rel); rerr != nil {
				return b, fmt.Errorf("%v; the rejected record %s could not be restored: %v", err, rel, rerr)
			}
			return b, err
		}
		committed[s] = true
	}
	if err := saveBatch(root, b); err != nil {
		return b, err
	}
	// An approval sent back by a fix comes back once no fix is chosen
	// (triage F05); its close runs after every decision is recorded.
	// A scope whose committed decisions were adopted from an earlier call
	// whose batch record was not saved is settled too: an approval its
	// last fix sent back comes back now, or run would skip it (batch round
	// 35, operator Recover8).
	inOrder := map[*reviewBatchScope]bool{}
	for _, s := range order {
		inOrder[s] = true
	}
	settle := append([]*reviewBatchScope{}, order...)
	for i := range b.Scopes {
		if s := &b.Scopes[i]; !inOrder[s] && s.Approved && s.State == batchChangesRequested && len(s.Triage) > 0 && len(s.toFix()) == 0 {
			settle = append(settle, s)
		}
	}
	for _, s := range settle {
		if s.State == batchApproved || (s.Approved && s.State == batchChangesRequested) {
			settleApproval(b.Worktree, s)
			if err := saveBatch(root, b); err != nil {
				return b, err
			}
		}
	}
	return b, nil
}

// triageRecordClean refuses a record whose worktree or index copy differs
// from HEAD.
func triageRecordClean(wt, rel string) error {
	out, err := core.SystemProcesses().Output(posemodel.RawGit("-C", wt, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching", "--", rel))
	if err != nil {
		return fmt.Errorf("the triage record %s cannot be checked: %v", rel, err)
	}
	if len(out) > 0 {
		return fmt.Errorf("the triage record %s has uncommitted changes: commit or set them aside, then triage again", rel)
	}
	return nil
}

// restoreTriageRecord puts the record at rel back as HEAD holds it, in the
// index and the worktree, or removes it when HEAD holds none.
func restoreTriageRecord(wt, rel string) error {
	if core.SystemProcesses().Run(posemodel.RawGit("-C", wt, "cat-file", "-e", "HEAD:"+rel)) == nil {
		if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit("-C", wt, "checkout", "HEAD", "--", rel)); err != nil {
			return fmt.Errorf("%v: %s", err, sanitizeGitDiagnostic(string(out)))
		}
		return nil
	}
	if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit("-C", wt, "rm", "-q", "--cached", "--ignore-unmatch", "--", rel)); err != nil {
		return fmt.Errorf("%v: %s", err, sanitizeGitDiagnostic(string(out)))
	}
	if err := os.Remove(filepath.Join(wt, filepath.FromSlash(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// readTriageFile reads decisions from path: one per line, tab-separated
// spec slug, follow-up, fix|wait and reason; blank lines and lines starting
// with # are skipped.
func readTriageFile(path string) ([]triageDecision, error) {
	// The file is admitted bounded, as the records it produces are (batch
	// round 28, F10).
	// Only a regular file is read, opened without blocking: an idle FIFO
	// never stalls the command before its bounded read (batch round 36,
	// operator Pipe9).
	f, err := openRegularNoBlock(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, triageRecordMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > triageRecordMaxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, triageRecordMaxBytes)
	}
	out := []triageDecision{}
	for n, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		// A reason is recorded as written: bytes that are not UTF-8 would
		// be replaced when the record is encoded, changing the
		// justification (batch round 30, N20).
		if !utf8.ValidString(line) {
			return nil, fmt.Errorf("%s:%d: the line is not valid UTF-8", path, n+1)
		}
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			return nil, fmt.Errorf("%s:%d: expected spec slug, follow-up, fix|wait and reason separated by tabs", path, n+1)
		}
		out = append(out, triageDecision{strings.TrimPrefix(strings.TrimSpace(fields[0]), "spec:"), strings.TrimSpace(fields[1]), strings.TrimSpace(fields[2]), fields[3]})
	}
	return out, nil
}

// openRegularNoBlock opens path for reading only when it is a regular file,
// without blocking on a FIFO, and checks the handle is what was named.
func openRegularNoBlock(path string) (*os.File, error) {
	named, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !named.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|manifestOpenFlags, 0)
	if err != nil {
		return nil, err
	}
	if opened, err := f.Stat(); err != nil || !opened.Mode().IsRegular() || !os.SameFile(opened, named) {
		f.Close()
		return nil, fmt.Errorf("%s changed while it was opened", path)
	}
	return f, nil
}

// cmdReviewBatchTriage parses `pose review batch triage <slug> <follow-up>
// fix|wait --reason <why> [--json]`.
func cmdReviewBatchTriage(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose review batch triage <spec slug> <follow-up> fix|wait --reason <why> [--json]\n       pose review batch triage --from <file> [--json]"
	positional := []string{}
	reason, from, asJSON := "", "", slices.Contains(args, "--json")
	// A usage refusal keeps the --json contract wherever --json stands,
	// a missing --reason value included (batch round 36, triage Json18).
	bad := func() int {
		if asJSON {
			reportBatch(stdout, stderr, "triage", nil, errors.New(strings.ReplaceAll(usage, "\n      ", ";")), true)
			return 2
		}
		return usageError(stderr, usage)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--from":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return bad()
			}
			from = args[i+1]
			i++
		case "--reason":
			// An option is not a reason (batch round 15, triage F04).
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return bad()
			}
			reason = args[i+1]
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return bad()
			}
			positional = append(positional, args[i])
		}
	}
	if from != "" {
		if len(positional) > 0 || reason != "" {
			return bad()
		}
		decisions, err := readTriageFile(from)
		if err != nil {
			// The --json contract holds for a file that cannot be read
			// too (batch round 30, N21).
			if asJSON {
				return reportBatch(stdout, stderr, "triage", nil, err, true)
			}
			render(io.Discard, stderr).Failure("pose review batch triage: " + err.Error())
			return 2
		}
		var b *reviewBatch
		release, err := lockBatches(root)
		if err == nil {
			defer release()
			b, err = triageReviewBatchAll(root, decisions)
		}
		return reportBatch(stdout, stderr, "triage", b, err, asJSON)
	}
	if len(positional) != 3 || (positional[2] != triageFix && positional[2] != triageWait) {
		return bad()
	}
	slug := strings.TrimPrefix(positional[0], "spec:")
	// A refused reason keeps the --json contract, as a refused file does
	// (batch round 35, triage Json17).
	refuse := func(msg string) int {
		if asJSON {
			reportBatch(stdout, stderr, "triage", nil, errors.New(msg), true)
			return 2
		}
		render(io.Discard, stderr).Failure("pose review batch triage: " + msg)
		return 2
	}
	if strings.TrimSpace(reason) == "" {
		return refuse("--reason is required: a decision says why the follow-up is fixed now or why it waits")
	}
	if !utf8.ValidString(reason) {
		return refuse("--reason is not valid UTF-8")
	}
	var b *reviewBatch
	release, err := lockBatches(root)
	if err == nil {
		defer release()
		b, err = triageReviewBatch(root, slug, positional[1], positional[2], reason)
	}
	return reportBatch(stdout, stderr, "triage", b, err, asJSON)
}

// triageNextAction names what the follow-ups still ask for, or "".
func triageNextAction(b *reviewBatch) string {
	open := []string{}
	for i := range b.Scopes {
		s := &b.Scopes[i]
		for _, id := range s.undecided() {
			open = append(open, s.Slug+" "+id)
		}
	}
	// A member whose recorded conclusion could not be read has follow-ups
	// nobody knows: finish refuses it, so the next action says so and how
	// to recover (batch round 23, N502).
	unknown := []string{}
	for i := range b.Scopes {
		if b.Scopes[i].FollowUpsUnknown {
			unknown = append(unknown, b.Scopes[i].Slug)
		}
	}
	parts := []string{}
	// The rule is cited only where the project adopted one (batch round
	// 34, convergence NTriage); there, a verdict that named no blocker is
	// said even while the triage is pending (NStatus).
	adopted := batchConvergenceAdopted(b)
	if len(open) > 0 {
		recheck := "recheck the reviewer's dispositions against their severity and impact"
		if adopted {
			recheck = "recheck the reviewer's dispositions against the review policy's convergence rule"
		}
		parts = append(parts, fmt.Sprintf("%s and judge each follow-up on its merit, whatever its severity: `pose review batch triage <slug> <follow-up> fix|wait --reason <why>` for %d without a decision (%s)", recheck, len(open), strings.Join(open, ", ")))
	}
	if len(unknown) > 0 {
		parts = append(parts, fmt.Sprintf("the follow-ups of %s could not be read from its recorded conclusion: repair the conclusion document and review it again in the next batch, or `pose review batch finish --abandon` leaves them undecided", strings.Join(unknown, ", ")))
	}
	// The inconsistency is said whenever triage advice is given, a
	// recovery alone included; a scope whose conclusion is unreadable is
	// not judged by it (batch round 36, convergence Mixed5; D4).
	if len(parts) > 0 {
		if note := convergenceInconsistencyNote(b); note != "" {
			parts = append(parts, note)
		}
	}
	return strings.Join(parts, "; ")
}

// convergenceInconsistencyNote says which reviews asked for changes and
// named no blocker under an adopted convergence rule, or "".
func convergenceInconsistencyNote(b *reviewBatch) string {
	if odd := batchVerdictsWithoutBlocker(b); batchConvergenceAdopted(b) && len(odd) > 0 {
		return "the review of " + strings.Join(odd, ", ") + " asked for changes and named no blocker, against the convergence rule: read its findings, judge each follow-up on its merit, and say the inconsistency in the next round"
	}
	return ""
}

// fixList is every scope's correction list: what blocks it, and the
// follow-ups chosen to fix now (R4).
func fixList(b *reviewBatch) []string {
	out := []string{}
	for i := range b.Scopes {
		s := &b.Scopes[i]
		if s.State != batchChangesRequested {
			continue
		}
		parts := []string{}
		if len(s.Blockers) > 0 {
			parts = append(parts, "blockers "+strings.Join(s.Blockers, "; "))
		} else if !s.Approved {
			// No blocker named: a verdict inconsistent with the
			// convergence rule, not a list of fixes (batch round 32,
			// Flow1).
			// Inconsistent with a rule only where the project adopted one
			// (batch round 33, N4).
			if batchConvergenceAdopted(b) {
				parts = append(parts, "no blocker named, a verdict inconsistent with the review policy's convergence rule: recheck its findings against the rule, fix only what the rule says blocks, and judge the rest on its merit")
			} else {
				parts = append(parts, "no blocker named: read its findings, fix what blocks by its severity and impact, and judge the rest on its merit")
			}
		}
		if fix := s.toFix(); len(fix) > 0 {
			parts = append(parts, "follow-ups chosen to fix "+strings.Join(fix, ", "))
		}
		out = append(out, s.Slug+" ("+strings.Join(parts, "; ")+")")
	}
	return out
}

// triageRecordMaxBytes bounds one triage record: a record holds a scope's
// follow-up decisions, far below this.
const triageRecordMaxBytes = 4 << 20

// readCommittedTriageRecord reads the triage record at rel as wt's HEAD
// holds it, bounded as the worktree copy is.
func readCommittedTriageRecord(wt, rel string) ([]byte, error) {
	obj := "HEAD:./" + filepath.ToSlash(rel)
	size, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(wt, "cat-file", "-s", obj))
	if err != nil {
		// Only a successful lookup with no entry proves absence.
		listing, lerr := core.SystemProcesses().Output(posemodel.RawHistoryGit(wt, "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--", rel))
		if lerr == nil && len(listing) == 0 {
			return nil, fs.ErrNotExist
		}
		return nil, fmt.Errorf("%s: %w", rel, err)
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || n > triageRecordMaxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", rel, triageRecordMaxBytes)
	}
	return core.SystemProcesses().Output(posemodel.RawHistoryGit(wt, "cat-file", "blob", obj))
}

// readTriageRecord reads a committed triage record under wt: a regular file
// within the bound, never through a final link. A record that cannot be read
// or is too large is an error, which callers take as no decision, the
// conservative reading: every follow-up stays undecided (batch round 27,
// N902).
func readTriageRecord(wt, rel string) ([]byte, error) {
	path := filepath.Join(wt, filepath.FromSlash(rel))
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", rel)
	}
	return posemodel.ReadRegularFileBounded(path, info, triageRecordMaxBytes)
}
