package pose

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

const reviewAttemptDir = ".pose/review-attempts"
const reviewRunLedgerDir = ".pose/review-run-ledger"
const reviewLedgerMaxRecords = 10000
const reviewLedgerMaxBytes = 1 << 20

// DelegatedReviewAttempt is an immutable reservation, published before any adapter starts.
// Its ordinal path coordinates contenders; its ID binds its complete content.
type DelegatedReviewAttempt struct {
	SchemaVersion int    `json:"schema_version"`
	AttemptID     string `json:"attempt_id"`
	BundleID      string `json:"bundle_id"`
	BundleDigest  string `json:"bundle_digest"`
	Scope         string `json:"scope"`
	Adapter       string `json:"adapter"`
	Reason        string `json:"reason,omitempty"`
	Ordinal       int    `json:"ordinal"`
	ReservedAt    string `json:"reserved_at"`
	Nonce         string `json:"nonce"`
}
type reviewAttemptReceipt struct {
	SchemaVersion int    `json:"schema_version"`
	AttemptID     string `json:"attempt_id"`
	RunID         string `json:"run_id"`
	RunDigest     string `json:"run_digest"`
}
type reviewRunWitness struct {
	SchemaVersion    int    `json:"schema_version"`
	RunID            string `json:"run_id"`
	BundleID         string `json:"bundle_id"`
	Scope            string `json:"scope"`
	RecordDigest     string `json:"record_digest"`
	TranscriptDigest string `json:"transcript_digest"`
}

func reviewAttemptKey(bundle string) string {
	return strings.TrimPrefix(digestBytes([]byte(bundle)), "sha256:")[:24]
}
func reviewAttemptPath(root string, a DelegatedReviewAttempt) string {
	return filepath.Join(InstancePath(root, reviewAttemptDir), reviewAttemptKey(a.BundleID), fmt.Sprintf("%06d.json", a.Ordinal))
}
func attemptReceiptPath(root string, a DelegatedReviewAttempt) string {
	return strings.TrimSuffix(reviewAttemptPath(root, a), ".json") + ".result.json"
}
func attemptIdentity(a DelegatedReviewAttempt) string {
	a.AttemptID = ""
	raw, _ := json.Marshal(a)
	return "rat-" + strings.TrimPrefix(digestBytes(raw), "sha256:")
}

func readLedgerRaw(path string) ([]byte, error) {
	return readBoundedRegular(path, reviewLedgerMaxBytes)
}

// readBoundedRegular reads a regular file of at most limit bytes, refusing a
// link or a file replaced while it was opened.
func readBoundedRegular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("ledger record is not a bounded regular file: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, statErr := f.Stat()
	if statErr != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		f.Close()
		return nil, fmt.Errorf("ledger file changed while opening %s", path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("ledger record exceeds bound")
	}
	return raw, nil
}

// readBoundedRegularIn is the operation-Files form of readBoundedRegular. It
// keeps the same regular-file and replacement checks while making the bytes
// part of an active governance read view.
func readBoundedRegularIn(files Files, path string, limit int64) ([]byte, error) {
	files = FilesOrNative(files)
	info, err := files.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || limit < 0 || info.Size() < 0 || info.Size() > limit {
		return nil, fmt.Errorf("ledger record is not a bounded regular file: %s", path)
	}
	f, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	opened, statErr := f.Stat()
	if statErr != nil || !opened.Mode().IsRegular() || !sameObservedFile(info, opened) {
		_ = f.Close()
		return nil, fmt.Errorf("ledger file changed while opening %s", path)
	}
	raw, readErr := readLimited(f, limit)
	closeErr := f.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return raw, nil
}

// reviewLedgerReadBudget bounds one read of the review ledger's inventory:
// run records, attempts and receipts together. The ledger grows with every
// round; 32 MiB was passed by pose-dist's own history after eleven batch
// rounds (spec pose-review-ledger-read-budget-scales), so the bound is set
// well above it and still inside the operation's 512 MiB read view.
const reviewLedgerReadBudget = 256 << 20

// errReviewLedgerBudget names the effective allowance: the one counter an
// operation's ledger records, transcripts and replays share (batch round 24
// of pose-inventory-reads-share-one-allowance, N504).
var errReviewLedgerBudget = fmt.Errorf("review inventory exceeds the %d MiB read budget its operation shares between ledger records, transcripts and replays", reviewInventoryAllowance>>20)

func readLedgerRawBudget(path string, budget *reviewInventoryBudget) ([]byte, error) {
	return budget.read(NativeFiles(), path, func() ([]byte, error) { return readLedgerRaw(path) })
}

func readLedgerRawBudgetIn(files Files, path string, budget *reviewInventoryBudget) ([]byte, error) {
	return budget.read(files, path, func() ([]byte, error) { return readBoundedRegularIn(FilesOrNative(files), path, reviewLedgerMaxBytes) })
}
func readLedgerJSONBudget(path string, v any, budget *reviewInventoryBudget) error {
	raw, err := readLedgerRawBudget(path, budget)
	if err != nil {
		return err
	}
	return strictJSONBytes(raw, v)
}

func readLedgerJSONBudgetIn(files Files, path string, v any, budget *reviewInventoryBudget) error {
	raw, err := readLedgerRawBudgetIn(files, path, budget)
	if err != nil {
		return err
	}
	return strictJSONBytes(raw, v)
}

func readLedgerJSON(path string, v any) error {
	raw, err := readLedgerRaw(path)
	if err != nil {
		return err
	}
	if err := strictJSONBytes(raw, v); err != nil {
		return fmt.Errorf("ledger record %s: %w", path, err)
	}
	return nil
}

func readLedgerJSONIn(files Files, path string, v any) error {
	raw, err := readBoundedRegularIn(files, path, reviewLedgerMaxBytes)
	if err != nil {
		return err
	}
	if err := strictJSONBytes(raw, v); err != nil {
		return fmt.Errorf("ledger record %s: %w", path, err)
	}
	return nil
}

func ledgerEntries(root, rel string) ([]os.DirEntry, error) {
	rel = ResolveInstanceRef(root, rel) // spec pose-instance-path-resolver
	path, err := ensureReviewArtifactDir(root, rel, false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	entries, err := f.ReadDir(reviewLedgerMaxRecords + 1)
	closeErr := f.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(entries) > reviewLedgerMaxRecords {
		return nil, fmt.Errorf("ledger inventory exceeds %d records", reviewLedgerMaxRecords)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

func ledgerEntriesIn(files Files, root, rel string) ([]fs.DirEntry, error) {
	rel = ResolveInstanceRef(root, rel) // spec pose-instance-path-resolver
	files = FilesOrNative(files)
	path, err := ensureReviewArtifactDirIn(files, root, rel, false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	reader, ok := f.(interface {
		ReadDir(int) ([]fs.DirEntry, error)
	})
	if !ok {
		_ = f.Close()
		return nil, fmt.Errorf("ledger directory does not support bounded reads")
	}
	entries, err := reader.ReadDir(reviewLedgerMaxRecords + 1)
	closeErr := f.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if len(entries) > reviewLedgerMaxRecords {
		return nil, fmt.Errorf("ledger inventory exceeds %d records", reviewLedgerMaxRecords)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}
func publishLedgerJSON(root, rel string, v any, checks ...func() error) error {
	rel = ResolveInstanceRef(root, rel) // spec pose-instance-path-resolver
	dir, err := ensureReviewArtifactDir(root, filepath.ToSlash(filepath.Dir(rel)), true)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > reviewLedgerMaxBytes {
		return fmt.Errorf("ledger record exceeds bound")
	}
	_, err = publishProof(NativeFiles(), "review-ledger", filepath.Join(dir, filepath.Base(rel)), append(raw, '\n'), proofInputs(checks).bind(PublishExpectation{Mode: ExpectAbsent}))
	return err
}

func readDelegatedReviewAttempts(projectRoot string, sourceFS Files, inventory *reviewInventoryBudget, bundle string, budgets ...*reviewInventoryBudget) ([]DelegatedReviewAttempt, error) {
	budget := reviewReadBudget(sourceFS, inventory, budgets)
	rel := filepath.ToSlash(filepath.Join(reviewAttemptDir, reviewAttemptKey(bundle)))
	entries, err := ledgerEntriesIn(sourceFS, projectRoot, rel)
	if err != nil {
		return nil, err
	}
	out := []DelegatedReviewAttempt{}
	for _, e := range entries {
		if IsPublisherStaging(e.Name()) {
			continue
		}
		if strings.HasSuffix(e.Name(), ".result.json") {
			continue
		}
		if !strings.HasSuffix(e.Name(), ".json") {
			return nil, fmt.Errorf("unknown attempt artifact %s", e.Name())
		}
		var a DelegatedReviewAttempt
		if err := readLedgerJSONBudgetIn(sourceFS, filepath.Join(projectRoot, rel, e.Name()), &a, budget); err != nil {
			return nil, err
		}
		if a.SchemaVersion != 1 || a.BundleID != bundle || a.Ordinal != len(out)+1 || a.AttemptID != attemptIdentity(a) || e.Name() != fmt.Sprintf("%06d.json", a.Ordinal) {
			return nil, fmt.Errorf("invalid attempt reservation %s", e.Name())
		}
		if _, err := time.Parse(time.RFC3339Nano, a.ReservedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	// Orphan receipts are an unknown history, never ignored.
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".result.json") {
			found := false
			for _, a := range out {
				if filepath.Base(attemptReceiptPath(projectRoot, a)) == e.Name() {
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("attempt receipt has no reservation: %s", e.Name())
			}
		}
	}
	return out, nil
}
func (s ReviewRunReader) readAttemptReceipt(a DelegatedReviewAttempt, budgets ...*reviewInventoryBudget) (reviewAttemptReceipt, error) {
	budget := reviewReadBudget(s.files, s.transcripts.inventory, budgets)
	var r reviewAttemptReceipt
	if err := readLedgerJSONBudgetIn(s.files, attemptReceiptPath(s.root, a), &r, budget); err != nil {
		return r, fmt.Errorf("attempt %s incomplete or unreadable; inspect explicitly (an attempt `pose delegate ls` shows stalled is released by `pose delegate cancel %s`): %w", a.AttemptID, a.AttemptID, err)
	}
	if r.SchemaVersion != 1 || r.AttemptID != a.AttemptID || !strings.HasPrefix(r.RunID, "rrn-") || strings.ContainsAny(r.RunID, "/\\") {
		return r, fmt.Errorf("invalid attempt receipt %s", a.AttemptID)
	}
	var run ReviewRun
	place, err := s.evidence.reviewRunPlaceFor(a.BundleID, r.RunID)
	if err != nil {
		return r, err
	}
	if err := readLedgerJSONBudgetIn(s.files, InstancePath(s.root, place.Record), &run, budget); err != nil {
		return r, err
	}
	raw, _ := json.Marshal(run)
	if run.AttemptID != a.AttemptID || run.BundleID != a.BundleID || run.BundleDigest != a.BundleDigest || run.Adapter != a.Adapter || digestBytes(raw) != r.RunDigest {
		return r, fmt.Errorf("attempt receipt does not bind its final run")
	}
	return r, nil
}
func (s reviewAttemptLedger) reviewAttemptAdmission(plan DispatchPlan) ([]DelegatedReviewAttempt, int, error) {
	if len(plan.Reason) > 2048 || strings.ContainsAny(plan.Reason, "\x00\r\n") {
		return nil, 0, fmt.Errorf("rerun reason must be one line of at most 2048 bytes")
	}
	runs, lost, err := s.readRuns(plan.Bundle.BundleID)
	if err != nil {
		return nil, 0, err
	}
	if len(lost) > 0 {
		return nil, 0, fmt.Errorf("review run coverage is unknown: %v", lost)
	}
	attempts, err := readDelegatedReviewAttempts(s.root, s.files, s.inventory, plan.Bundle.BundleID)
	if err != nil {
		return nil, 0, err
	}
	knownAttempts := map[string]bool{}
	count := 0
	receiptBudget := reviewInventory(s.files, s.inventory)
	for _, a := range attempts {
		knownAttempts[a.AttemptID] = true
		if _, err := s.readReceipt(a, receiptBudget); err != nil {
			return nil, 0, err
		}
		if a.Adapter == plan.Adapter {
			count++
		}
	}
	completed := false
	for _, run := range runs {
		if run.AttemptID != "" && !knownAttempts[run.AttemptID] {
			return nil, 0, fmt.Errorf("missing attempt reservation %s", run.AttemptID)
		}
		if run.Status == ReviewRunCompleted {
			completed = true
		}
		if run.AttemptID == "" && run.Adapter == plan.Adapter {
			count++
		}
	}
	if count >= delegation.EffectiveReviewMaxRuns(plan.Config) {
		return nil, count, delegation.Refusal(DelegationReasonBudgetExhausted, fmt.Errorf("budget exhausted: %d attempt(s) of %s on this bundle, at most %d", count, plan.Adapter, delegation.EffectiveReviewMaxRuns(plan.Config)))
	}
	if completed && strings.TrimSpace(plan.Reason) == "" {
		return nil, count, delegation.Refusal(DelegationReasonRerunWithoutReason, fmt.Errorf("completed run exists on unchanged bundle; an explicit --reason is required"))
	}
	return attempts, count, nil
}

type reviewAdmission func(DispatchPlan) ([]DelegatedReviewAttempt, int, error)

// prepareDelegatedReviewAttempt admits and builds the next reservation of
// the bundle without publishing it.
func prepareDelegatedReviewAttempt(admit reviewAdmission, plan DispatchPlan, at time.Time) (DelegatedReviewAttempt, error) {
	attempts, _, err := admit(plan)
	if err != nil {
		return DelegatedReviewAttempt{}, err
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return DelegatedReviewAttempt{}, err
	}
	a := DelegatedReviewAttempt{SchemaVersion: 1, BundleID: plan.Bundle.BundleID, BundleDigest: plan.Bundle.BundleDigest, Scope: plan.Brief.Scope, Adapter: plan.Adapter, Reason: strings.TrimSpace(plan.Reason), Ordinal: len(attempts) + 1, ReservedAt: at.UTC().Format(time.RFC3339Nano), Nonce: hex.EncodeToString(nonce)}
	a.AttemptID = attemptIdentity(a)
	return a, nil
}

// publishDelegatedReviewAttempt publishes a prepared reservation. The dispatch
// marks the attempt active first, so a dispatch that ends after this point
// always leaves a marker that turns stalled and that `pose delegate cancel`
// can release (spec pose-review-run-reaps-lingering-reviewer-processes,
// review round 1, N1).
func publishDelegatedReviewAttempt(projectRoot string, a DelegatedReviewAttempt) error {
	rel, _ := filepath.Rel(projectRoot, reviewAttemptPath(projectRoot, a))
	if err := publishLedgerJSON(projectRoot, filepath.ToSlash(rel), a); err != nil {
		return fmt.Errorf("attempt reservation refused; another dispatch may hold the slot: %w", err)
	}
	return nil
}
func finishDelegatedReviewAttempt(projectRoot string, a DelegatedReviewAttempt, run ReviewRun) error {
	raw, _ := json.Marshal(run)
	r := reviewAttemptReceipt{SchemaVersion: 1, AttemptID: a.AttemptID, RunID: run.RunID, RunDigest: digestBytes(raw)}
	rel, _ := filepath.Rel(projectRoot, attemptReceiptPath(projectRoot, a))
	var inputs proofInputs
	if err := inputs.pinRun(Evidence(ProjectRead{Root: projectRoot}), run, ""); err != nil {
		return err
	}
	return publishLedgerJSON(projectRoot, filepath.ToSlash(rel), r, inputs...)
}

// ReviewRunLedgerFindings detects loss using immutable witnesses. No witness
// exists for legacy records; their content identity remains independently checked.
func (s ReviewRunReader) ReviewRunLedgerFindings(bundle string) ([]string, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	s = s.withInventory()
	return reviewRunLedgerFindings(s.transcripts.reviewRunLedgerFindingsMatching, bundle, reviewInventory(s.files, s.transcripts.inventory))
}

type ledgerFindingsReader func(match func(ReviewRun) bool, transcripts bool, budget *reviewInventoryBudget, witnessed *[]ReviewRun) ([]string, error)

func reviewRunLedgerFindings(findings ledgerFindingsReader, bundle string, budget *reviewInventoryBudget) ([]string, error) {
	return findings(func(run ReviewRun) bool { return bundle == "" || run.BundleID == bundle }, true, budget, nil)
}

// reviewRunLedgerFindingsMatching checks every witness and record, and the
// transcripts of the runs match selects when transcripts is true. A scope's
// read checks its own runs' transcripts; the whole ledger's transcripts are
// checked by a read of every run and once per pose check (spec
// pose-review-scope-reads-its-own-transcripts, which split the transcripts
// out of each scope's read).
func (s runTranscripts) reviewRunLedgerFindingsMatching(match func(ReviewRun) bool, transcripts bool, budget *reviewInventoryBudget, witnessed *[]ReviewRun) ([]string, error) {
	if budget == nil {
		budget = reviewInventory(s.files, s.inventory)
	}
	findings := []string{}
	entries, err := ledgerEntriesIn(s.files, s.root, reviewRunLedgerDir)
	if err != nil {
		// The sweep of every transcript keeps going from the run records
		// when the witnesses cannot be listed; the failure is a finding of
		// its own (batch review round 9,
		// witness-list-error-prevents-record-recovery). A scope read still
		// stops on it.
		if !transcripts {
			return nil, err
		}
		if !errors.Is(err, fs.ErrNotExist) {
			findings = append(findings, "the review run witnesses cannot be listed: "+err.Error())
		}
		entries = nil
	}
	unverified := []string{}
	transcriptsBudget, transcriptsErr := operationTranscriptBudget(s.files, s.inventory)
	if transcriptsErr != nil {
		findings = append(findings, "the operation's transcript budget is unavailable: "+transcriptsErr.Error())
	}
	// checkTranscript checks one run's transcript under the per-file bound
	// and the sweep's content budget, the same for every run the sweep
	// reaches (batch review round 8, N2).
	reached := map[string]bool{}
	checkTranscript := func(run ReviewRun) {
		reached[run.RunID] = true
		target := run.TranscriptPath
		if moved, err := s.resolve(run.TranscriptPath); err == nil {
			target = moved
		}
		info, statErr := s.files.Lstat(filepath.Join(s.root, filepath.FromSlash(target)))
		// A transcript past the per-file bound is a finding of its run, and
		// the sweep goes on (batch review F4).
		if statErr == nil && info.Size() > reviewTranscriptMaxBytes {
			findings = append(findings, fmt.Sprintf("%s: the transcript is %d bytes, more than the %d a verification reads", run.RunID, info.Size(), int64(reviewTranscriptMaxBytes)))
			return
		}
		// Past the content budget, what needs no content (a missing or
		// irregular transcript) is still found, and the runs left
		// unverified are counted (batch review round 3, F4).
		// The operation's transcript budget, the one the scope reads charge
		// too; a transcript is charged once in the operation (spec
		// pose-inventory-reads-share-one-allowance R1, R2).
		if statErr == nil && transcriptsBudget != nil && transcriptsBudget.charge(s.files, run.RunID, filepath.Join(s.root, filepath.FromSlash(target))) == transcriptBudgetSpent {
			if !info.Mode().IsRegular() {
				findings = append(findings, run.RunID+": the transcript of the run is not a regular file")
			}
			unverified = append(unverified, run.RunID)
			return
		}
		if why := s.reviewRunTranscriptIntact(run); why != "" {
			findings = append(findings, run.RunID+": "+why)
		}
	}
	for _, e := range entries {
		if IsPublisherStaging(e.Name()) {
			continue
		}
		var w reviewRunWitness
		if err := readLedgerJSONBudgetIn(s.files, filepath.Join(InstancePath(s.root, reviewRunLedgerDir), e.Name()), &w, budget); err != nil {
			findings = append(findings, err.Error())
			if errors.Is(err, errReviewLedgerBudget) {
				break
			}
			continue
		}
		if w.SchemaVersion != 1 || e.Name() != w.RunID+".json" || strings.ContainsAny(w.RunID, "/\\") {
			findings = append(findings, "invalid run witness "+e.Name())
			continue
		}
		raw, readErr := readLedgerRawBudgetIn(s.files, filepath.Join(InstancePath(s.root, reviewRunsDir), w.RunID+".json"), budget)
		if readErr != nil {
			findings = append(findings, "witnessed run "+w.RunID+": "+readErr.Error())
			if errors.Is(readErr, errReviewLedgerBudget) {
				break
			}
			continue
		}
		// Decoded once per process for the same bytes (spec
		// pose-review-runs-are-decoded-once-per-process R1).
		recordDigest := digestBytes(raw)
		decoded := decodeReviewRunRecord(w.RunID+".json", raw, recordDigest)
		run, strictErr := decoded.strictRun(raw)
		if strictErr != nil {
			findings = append(findings, "unreadable witnessed run "+w.RunID)
			continue
		}
		if decoded.validateErr != nil || recordDigest != w.RecordDigest || run.TranscriptDigest != w.TranscriptDigest || run.BundleID != w.BundleID || run.Scope != w.Scope {
			findings = append(findings, "rewritten witnessed run "+w.RunID)
			continue
		}
		if witnessed != nil {
			*witnessed = append(*witnessed, run)
		}
		if !transcripts || !match(run) {
			continue
		}
		checkTranscript(run)
	}
	// Each run left unverified is named, so a rewritten transcript past the
	// budget is never silent (batch review round 4, F3).
	// A version-1 run whose witness is missing is found from its record, and
	// its transcript is still checked (batch review round 6,
	// check-sweep-omits-runs-with-lost-witnesses).
	// Runs the witnesses do not reach are found from their records: a
	// version-1 run whose witness is gone, and a version-0 run, which has
	// none by design; every loss the inventory reports is a finding, and an
	// inventory that cannot be read is one too (batch review round 8, N1,
	// N3).
	if transcripts {
		runs, lost, err := s.readWitnessed("", nil)
		if err != nil {
			findings = append(findings, "the review run records cannot be listed: "+err.Error())
		}
		findings = append(findings, lost...)
		for _, run := range runs {
			if !match(run) {
				continue
			}
			// Every run whose transcript the witness pass did not reach —
			// a version-0 run, a lost witness, a present but invalid one —
			// is checked once (batch review round 9,
			// present-invalid-witness-skips-transcript).
			if reached[run.RunID] {
				continue
			}
			checkTranscript(run)
		}
	}
	if len(unverified) > 0 {
		shown := unverified
		if len(shown) > 50 {
			shown = shown[:50]
		}
		findings = append(findings, fmt.Sprintf("%d run transcript(s) were not verified, the operation's review inventory allowance being spent: %s", len(unverified), strings.Join(shown, ", ")))
	}
	return findings, nil
}

type reviewHistoryBuffer struct{ bytes.Buffer }

func (b *reviewHistoryBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 8<<20 {
		return 0, fmt.Errorf("review history Git output exceeds 8 MiB")
	}
	return b.Buffer.Write(p)
}
func reviewHistoryGit(root string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base := gitCommand(append([]string{"-C", root}, args...)...)
	cmd := engineEffects().NewProcessContext(ctx, "git", base.Args[1:]...)
	cmd.Env = base.Env
	if len(args) > 0 && args[0] == "diff" {
		// A diff against the work tree reads the index without writing it
		// (spec pose-validate-reads-leave-the-index-alone R1).
		done, err := ReadOnlyIndexContext(ctx, cmd, root)
		defer done()
		if err != nil {
			return nil, fmt.Errorf("review history Git observation unavailable: %w", err)
		}
	}
	var out reviewHistoryBuffer
	cmd.Stdout = &out
	if err := engineEffects().Run(cmd); err != nil {
		return nil, fmt.Errorf("review history Git observation unavailable: %w", err)
	}
	return out.Bytes(), nil
}

// ReviewRunHistoryFindings adds the Git anchor: edits and deletions of tracked
// immutable evidence are violations even when staged or committed.
func (s ReviewRunReader) ReviewRunHistoryFindings() ([]string, error) {
	// One allowance for the whole operation (batch round 20, ledger-read-budget N1/N2).
	s = s.historyScan()
	runs, losses, err := s.ReadReviewRuns("")
	findings := append(losses, s.reviewContinuationFindings(runs, "")...)
	if err != nil {
		return nil, err
	}
	// Every spelling the ledgers have had, and the runs kept with their
	// bundle: an edit under the layout-2 spelling or in a keyed run is as
	// much a rewrite as one under the layout-1 spelling (spec
	// pose-evidence-ledgers-keyed-by-scope R5).
	roots := []string{}
	for _, v1 := range []string{reviewRunsDir, reviewRunLedgerDir, reviewAttemptDir, reviewContinuationsDir, reviewRunProofDir} {
		roots = append(roots, InstanceSpellings(v1)...)
	}
	roots = append(roots, keyedRunsPathspec)
	if _, headErr := snapshotGit(s.root, "rev-parse", "--verify", "HEAD"); headErr != nil {
		// An unborn repository without delegated data has no delegated history
		// contract to verify. Preserve the report-history gate's existing behavior.
		present := false
		for _, root := range roots {
			if root == keyedRunsPathspec {
				continue
			}
			if _, err := os.Lstat(InstancePath(s.root, root)); !os.IsNotExist(err) {
				present = true
				break
			}
		}
		tracked, trackedErr := reviewHistoryGit(s.root, append([]string{"ls-files", "--"}, roots...)...)
		if !present && trackedErr == nil && len(bytes.TrimSpace(tracked)) == 0 {
			return uniqueSorted(findings), nil
		}
		return findings, fmt.Errorf("delegated history Git anchor unavailable: %w", headErr)
	}

	args := append([]string{"diff", "HEAD", "--name-status", "--no-renames", "--diff-filter=MDT", "--"}, roots...)
	pending, err := reviewHistoryGit(s.root, args...)
	if err != nil {
		return nil, err
	}
	args = append([]string{"log", "--format=", "--name-status", "--no-renames", "--diff-filter=MDT", "--"}, roots...)
	committed, err := reviewHistoryGit(s.root, args...)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(append(pending, committed...)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// A deletion the relocation journal records as a move, whose
		// destination is there, is the move of a migration, not a loss
		// (spec pose-evidence-ledgers-keyed-by-scope R5).
		if status, deleted, ok := strings.Cut(line, "\t"); ok && status == "D" && s.evidence.recordedEvidenceMove(deleted) {
			continue
		}
		findings = append(findings, "immutable review evidence changed: "+line)
	}
	runs, lost, err := s.ReadReviewRuns("")
	if err != nil {
		return nil, err
	}
	_ = runs
	findings = append(findings, lost...)
	attempts, losses := allDelegatedReviewAttempts(s.root, s.files, s.transcripts.inventory)
	findings = append(findings, losses...)
	receiptBudget := reviewInventory(s.files, s.transcripts.inventory)
	for _, a := range attempts {
		if _, err := s.readAttemptReceipt(a, receiptBudget); err != nil {
			findings = append(findings, err.Error())
		}
	}
	return uniqueSorted(findings), nil
}

// legacyReviewDecision reads the decision line of a final message; a
// pose-draft block, when present, decides instead (draftReviewDecision).
// DraftDecision is telemetry about an adapter's text, not verified authority.
func legacyReviewDecision(output string) string {
	decision := ""
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok || key != "decision" {
			continue
		}
		value = strings.TrimSpace(value)
		if value != "approved" && value != "changes-requested" && value != "rejected" {
			return "unknown"
		}
		if decision != "" {
			return "unknown"
		}
		decision = value
	}
	if decision == "" {
		return "unknown"
	}
	return decision
}

type ReviewRunSummary struct {
	Safety        *ReviewExecutionSafety `json:"safety,omitempty"`
	ResumedBy     string                 `json:"resumed_by,omitempty"`
	Resumes       string                 `json:"resumes,omitempty"`
	LimitOf       string                 `json:"limit_of,omitempty"`
	Partial       bool                   `json:"partial,omitempty"`
	Interruption  *ReviewInterruption    `json:"interruption,omitempty"`
	SupersededBy  string                 `json:"superseded_by,omitempty"`
	RunID         string                 `json:"run_id"`
	AttemptID     string                 `json:"attempt_id,omitempty"`
	BundleID      string                 `json:"bundle_id"`
	Adapter       string                 `json:"adapter"`
	Status        string                 `json:"status"`
	DraftDecision string                 `json:"draft_decision"`
	Reason        string                 `json:"reason,omitempty"`
	Assurance     string                 `json:"assurance"`
	// Round, Thread and DraftProblems disclose the round protocol (spec
	// pose-delegated-review-round-protocol R1, R4, R6).
	Round         int           `json:"round,omitempty"`
	Thread        *ReviewThread `json:"thread,omitempty"`
	DraftProblems []string      `json:"draft_problems,omitempty"`
}

func (s reviewAttemptLedger) reviewRunSummaries(scope string) ([]ReviewRunSummary, []string) {
	runs, lost, err := s.readScope(scope)
	if err != nil {
		lost = append(lost, err.Error())
	}
	out := []ReviewRunSummary{}
	for _, run := range runs {
		if run.Scope == scope {
			decision := "unknown"
			if run.Status == ReviewRunCompleted && reviewSafetyConflict(run) == "" {
				decision = draftReviewDecision(run.Output)
			}
			if len(run.DraftProblems) > 0 && decision != "unknown" {
				decision = "invalid"
			}
			out = append(out, ReviewRunSummary{Safety: run.Safety, Resumes: run.Resumes, LimitOf: run.LimitOf, Partial: run.Status == ReviewRunInterrupted, Interruption: run.Interruption, SupersededBy: run.SupersededBy, RunID: run.RunID, AttemptID: run.AttemptID, BundleID: run.BundleID, Adapter: run.Adapter, Status: run.Status, DraftDecision: decision, Reason: run.Reason, Assurance: "declared-draft-not-attestation", Round: run.Round, Thread: run.Thread, DraftProblems: run.DraftProblems})
		}
	}
	attempts, losses := allDelegatedReviewAttempts(s.root, s.files, s.inventory)
	lost = append(lost, losses...)
	receiptBudget := reviewInventory(s.files, s.inventory)
	for _, a := range attempts {
		if a.Scope == scope {
			if _, err := s.readReceipt(a, receiptBudget); err != nil {
				lost = append(lost, err.Error())
			}
		}
	}
	return out, uniqueSorted(lost)
}

type DelegatedReviewMetric struct {
	Resumes         int    `json:"resumes"`
	Key             string `json:"key"`
	Runs            int    `json:"runs"`
	Attempts        int    `json:"attempts"`
	ApprovedDrafts  int    `json:"approved_drafts"`
	RejectingDrafts int    `json:"rejecting_drafts"`
	UnknownDrafts   int    `json:"unknown_drafts"`
	// InvalidDrafts are drafts that do not account for their round (spec
	// pose-delegated-review-round-protocol R4): never approvals.
	InvalidDrafts       int      `json:"invalid_drafts"`
	Reruns              int      `json:"reruns_without_bundle_change"`
	RerunsWithoutReason int      `json:"reruns_without_reason"`
	ApprovalRate        *float64 `json:"approval_rate"`
}
type DelegatedReviewInsights struct {
	ByBundle         []DelegatedReviewMetric `json:"by_bundle"`
	ByAdapter        []DelegatedReviewMetric `json:"by_adapter"`
	CoverageComplete bool                    `json:"coverage_complete"`
	Losses           []string                `json:"losses,omitempty"`
	Assurance        string                  `json:"assurance"`
	// Rounds measures convergence per scope (spec
	// pose-delegated-review-round-protocol R7, R10).
	Rounds []ReviewRoundMetric `json:"rounds,omitempty"`
}

// allDelegatedReviewAttempts bounds the whole inventory, not just each bundle.
func allDelegatedReviewAttempts(projectRoot string, sourceFS Files, inventory *reviewInventoryBudget) ([]DelegatedReviewAttempt, []string) {
	dirs, err := ledgerEntries(projectRoot, reviewAttemptDir)
	if err != nil {
		return nil, []string{err.Error()}
	}
	out := []DelegatedReviewAttempt{}
	losses := []string{}
	visited := 0
	budget := reviewInventory(sourceFS, inventory)
	for _, dir := range dirs {
		if IsPublisherStaging(dir.Name()) {
			continue
		}
		if !dir.IsDir() || len(dir.Name()) != 24 {
			losses = append(losses, "invalid attempt directory "+dir.Name())
			continue
		}
		entries, err := ledgerEntries(projectRoot, filepath.ToSlash(filepath.Join(reviewAttemptDir, dir.Name())))
		if err != nil {
			losses = append(losses, err.Error())
			continue
		}
		visited += len(entries)
		if visited > reviewLedgerMaxRecords {
			return out, append(losses, "global attempt inventory exceeds bound")
		}
		bundle := ""
		for _, e := range entries {
			if IsPublisherStaging(e.Name()) || strings.HasSuffix(e.Name(), ".result.json") {
				continue
			}
			var a DelegatedReviewAttempt
			if err := readLedgerJSONBudget(filepath.Join(InstancePath(projectRoot, reviewAttemptDir), dir.Name(), e.Name()), &a, budget); err != nil {
				losses = append(losses, err.Error())
				continue
			}
			bundle = a.BundleID
			break
		}
		if bundle == "" {
			if len(entries) > 0 {
				losses = append(losses, "attempt receipts without reservation in "+dir.Name())
			}
			continue
		}
		if reviewAttemptKey(bundle) != dir.Name() {
			losses = append(losses, "attempt bundle directory identity mismatch")
			continue
		}
		attempts, err := readDelegatedReviewAttempts(projectRoot, sourceFS, inventory, bundle, budget)
		if err != nil {
			losses = append(losses, err.Error())
			continue
		}
		out = append(out, attempts...)
	}
	return out, losses
}

func (s reviewAttemptLedger) delegatedReviewInsights(sinceDays int) *DelegatedReviewInsights {
	runs, lost, err := s.readRuns("")
	if err != nil {
		lost = append(lost, err.Error())
	}
	attempts, attemptLoss := allDelegatedReviewAttempts(s.root, s.files, s.inventory)
	lost = append(lost, attemptLoss...)
	receiptBudget := reviewInventory(s.files, s.inventory)
	for _, a := range attempts {
		if _, err := s.readReceipt(a, receiptBudget); err != nil {
			lost = append(lost, err.Error())
		}
	}
	if len(runs) == 0 && len(attempts) == 0 && len(lost) == 0 {
		return nil
	}
	result := &DelegatedReviewInsights{CoverageComplete: len(lost) == 0, Losses: uniqueSorted(lost), Assurance: "declared-draft-outcomes-not-verified-approvals", Rounds: reviewRoundMetrics(runs)}
	bundles, adapters := map[string]*DelegatedReviewMetric{}, map[string]*DelegatedReviewMetric{}
	row := func(group map[string]*DelegatedReviewMetric, key string) *DelegatedReviewMetric {
		r := group[key]
		if r == nil {
			r = &DelegatedReviewMetric{Key: key}
			group[key] = r
		}
		return r
	}
	inWindow := func(at string) bool {
		t, _ := time.Parse(time.RFC3339Nano, at)
		return sinceDays == 0 || !t.Before(engineEffects().Now().AddDate(0, 0, -sinceDays))
	}
	type event struct{ id, bundle, adapter, reason, at string }
	events := []event{}
	known := map[string]bool{}
	for _, a := range attempts {
		known[a.AttemptID] = true
		events = append(events, event{a.AttemptID, a.BundleID, a.Adapter, a.Reason, a.ReservedAt})
	}
	for _, run := range runs {
		if run.AttemptID == "" {
			events = append(events, event{run.RunID, run.BundleID, run.Adapter, run.Reason, run.StartedAt})
		} else if !known[run.AttemptID] {
			known[run.AttemptID] = true
			events = append(events, event{run.AttemptID, run.BundleID, run.Adapter, run.Reason, run.StartedAt})
			result.CoverageComplete = false
			result.Losses = append(result.Losses, "missing attempt reservation "+run.AttemptID)
		}
		if !inWindow(run.StartedAt) {
			continue
		}
		for _, r := range []*DelegatedReviewMetric{row(bundles, run.BundleID), row(adapters, run.Adapter)} {
			r.Runs++
			if run.Continues() != "" && run.SupersededBy == "" {
				r.Resumes++
			}
			decision := "unknown"
			if run.Status == ReviewRunCompleted && run.SupersededBy == "" && reviewSafetyConflict(run) == "" {
				decision = draftReviewDecision(run.Output)
				if len(run.DraftProblems) > 0 {
					decision = "invalid"
				}
			}
			switch decision {
			case "invalid":
				r.InvalidDrafts++
			case "approved":
				r.ApprovedDrafts++
			case "changes-requested", "rejected":
				r.RejectingDrafts++
			default:
				r.UnknownDrafts++
			}
		}
	}
	sort.Slice(events, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339Nano, events[i].at)
		b, _ := time.Parse(time.RFC3339Nano, events[j].at)
		if !a.Equal(b) {
			return a.Before(b)
		}
		return events[i].id < events[j].id
	})
	seenBundle := map[string]bool{}
	for _, e := range events {
		if inWindow(e.at) {
			for _, r := range []*DelegatedReviewMetric{row(bundles, e.bundle), row(adapters, e.adapter)} {
				r.Attempts++
				if seenBundle[e.bundle] {
					r.Reruns++
					if e.reason == "" {
						r.RerunsWithoutReason++
					}
				}
			}
		}
		seenBundle[e.bundle] = true
	}
	finish := func(group map[string]*DelegatedReviewMetric) []DelegatedReviewMetric {
		out := []DelegatedReviewMetric{}
		for _, r := range group {
			n := r.ApprovedDrafts + r.RejectingDrafts
			if n > 0 {
				rate := float64(r.ApprovedDrafts) / float64(n)
				r.ApprovalRate = &rate
			}
			out = append(out, *r)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
		return out
	}
	result.ByBundle = finish(bundles)
	result.ByAdapter = finish(adapters)
	return result
}

// reserveDelegatedReviewAttempt prepares and publishes a reservation at once,
// for callers that hold no active marker.
func reserveDelegatedReviewAttempt(projectRoot string, admit reviewAdmission, plan DispatchPlan, at time.Time) (DelegatedReviewAttempt, error) {
	a, err := prepareDelegatedReviewAttempt(admit, plan, at)
	if err != nil {
		return DelegatedReviewAttempt{}, err
	}
	return a, publishDelegatedReviewAttempt(projectRoot, a)
}

// reviewAttemptLedger uses one inventory allowance across admission,
// lineage checks and reporting. Scope reads retain their own loss filtering.
type reviewAttemptLedger struct {
	root        string
	files       Files
	inventory   *reviewInventoryBudget
	readRuns    reviewRunsReader
	readScope   func(scope string) ([]ReviewRun, []string, error)
	readReceipt func(DelegatedReviewAttempt, ...*reviewInventoryBudget) (reviewAttemptReceipt, error)
}

func attemptLedgerFor(s ProjectRead) reviewAttemptLedger { return historySource(s).attempts() }

func (s runHistorySource) attempts() reviewAttemptLedger {
	runs := reviewRunsForScan(s, nil)
	return reviewAttemptLedger{
		root: s.ledger.root, files: s.ledger.files, inventory: s.inventory,
		readRuns: runs.ReadReviewRuns, readScope: runs.ReadReviewRunsOfScope,
		readReceipt: runs.readAttemptReceipt,
	}
}
