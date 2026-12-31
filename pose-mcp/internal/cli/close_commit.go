package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// reviewRecordDirs are the layout-1 directories the review ledger writes:
// what a review run, its conclusion and its sealed inputs leave behind (spec
// pose-close-orders-the-batch-records R1).
var reviewRecordDirs = []string{
	"review-runs/", "review-run-ledger/", "review-run-proofs/", "review-attempts/",
	"review-conclusions/", "review-continuations/", "review-attestations/",
	"review-bundles/", "review-attribution-supplements/", "review-triage/",
}

// reviewRecordNames are the names each review ledger's producer writes,
// relative to its directory: a path under a ledger that no producer names
// is not a record (batch round 27, N805).
var reviewRecordNames = map[string]*regexp.Regexp{
	// The identifier lengths are the ones the producers emit: 16 hex digits
	// of a digest, a proof's full 64 (batch round 28,
	// Close9RecordAdmission).
	"review-runs/":                    regexp.MustCompile(`^rrn-[0-9a-f]{16}\.(json|events\.ndjson|transcript)$`),
	"review-run-ledger/":              regexp.MustCompile(`^rrn-[0-9a-f]{16}\.json$`),
	"review-run-proofs/":              regexp.MustCompile(`^rrn-[0-9a-f]{16}/rrp-[0-9a-f]{64}\.json$`),
	"review-attempts/":                regexp.MustCompile(`^[0-9a-f]{24}/[0-9]{6}(\.result)?\.json$`),
	"review-conclusions/":             regexp.MustCompile(`^rrn-[0-9a-f]{16}\.json$`),
	"review-continuations/":           regexp.MustCompile(`^rrn-[0-9a-f]{16}(\.result)?\.json$`),
	"review-attestations/":            regexp.MustCompile(`^rva-[0-9a-f]{16}\.json$`),
	"review-bundles/":                 regexp.MustCompile(`^rvb-[0-9a-f]{16}\.json$`),
	"review-attribution-supplements/": regexp.MustCompile(`^ras-[0-9a-f]{16}\.json$`),
	"review-triage/":                  regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/rrn-[0-9a-f]{16}\.json$`),
}

// reviewCaptureMaxBytes is the bound the dispatch publishes a transcript
// under (review_dispatch.go, reviewTranscriptMaxBytes).
const reviewCaptureMaxBytes = 256 << 20

// reviewRecordIDFields names, for the records whose file name is their
// identifier, the field that must hold it.
var reviewRecordIDFields = map[string]string{
	"rva-": "attestation_id", "rvb-": "bundle_id", "ras-": "supplement_id",
}

// isReviewRecordFile reports whether the file at a project-relative path
// meets a review record's contract: a regular file, never a link, within
// the read bound and not empty; a JSON record decodes as one object, and a
// record named by its identifier holds that identifier (batch round 28,
// Close9RecordAdmission).
func isReviewRecordFile(root, path string) bool {
	return isReviewRecordFileWithin(root, path, 64<<20)
}

// reviewRecordDecoded is told each record read whole to be decoded; tests
// watch it.
var reviewRecordDecoded = func(string) {}

// isReviewRecordFileWithin is isReviewRecordFile with a bound on the JSON
// record it decodes.
func isReviewRecordFileWithin(root, path string, limit int64) bool {
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	// A run's transcript and event stream are the bytes the run produced:
	// empty when it printed nothing, and up to the dispatch's own transcript
	// bound (batch round 30, C11Capture).
	if isReviewCapture(path) {
		return info.Size() <= reviewCaptureMaxBytes
	}
	if info.Size() == 0 {
		return false
	}
	if info.Size() > limit {
		// Past the caller's bound the record is not decoded: below the
		// 64 MiB ceiling it stays a candidate the caller judges by name.
		return limit < 64<<20 && info.Size() <= 64<<20
	}
	reviewRecordDecoded(path)
	// Read as the object judged, opened without blocking: a FIFO swapped in
	// after the Lstat never stalls settlement under the batch lock (batch
	// round 42, runs N175).
	raw, err := posemodel.ReadRegularFileBounded(full, info, limit)
	if err != nil {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || len(doc) == 0 {
		return false
	}
	stem := reviewRecordStem(path)
	for prefix, field := range reviewRecordIDFields {
		if strings.HasPrefix(stem, prefix) {
			id, _ := doc[field].(string)
			return id == stem
		}
	}
	return true
}

// isReviewCapture: the path holds a run's transcript or event stream, in a
// ledger of before or in its bundle's directory.
func isReviewCapture(path string) bool {
	if rec, ok := posemodel.EvidenceRecordOf(path); ok {
		return rec.Kind == posemodel.EvidenceTranscript || rec.Kind == posemodel.EvidenceEvents
	}
	return strings.HasSuffix(path, ".transcript") || strings.HasSuffix(path, ".events.ndjson")
}

// reviewRecordStem is the identifier a record's name gives: its file name,
// or, for a bundle kept in its own directory, the directory's (spec
// pose-evidence-ledgers-keyed-by-scope R1).
func reviewRecordStem(path string) string {
	if rec, ok := posemodel.EvidenceRecordOf(path); ok && rec.Keyed && rec.Kind == posemodel.EvidenceBundle {
		return rec.ID
	}
	return strings.TrimSuffix(filepath.Base(path), ".json")
}

// oversizedReviewRecordValid reports whether a JSON record larger than
// limit, kept by its name, decodes, read in a stream up to the 64 MiB
// ceiling, as one object whose identifier field, where its name prefix has
// one, is its name. A record within limit, or not JSON, was judged when it
// was split.
func oversizedReviewRecordValid(root, path string, limit int64) bool {
	if !strings.HasSuffix(path, ".json") {
		return true
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if info.Size() <= limit {
		return true
	}
	if info.Size() > 64<<20 {
		return false
	}
	f, err := openRegularNoBlock(full)
	if err != nil {
		return false
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(opened, info) {
		return false
	}
	dec := json.NewDecoder(io.LimitReader(f, 64<<20))
	var doc map[string]json.RawMessage
	if dec.Decode(&doc) != nil || len(doc) == 0 {
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
		return false
	}
	stem := reviewRecordStem(path)
	for prefix, field := range reviewRecordIDFields {
		if strings.HasPrefix(stem, prefix) {
			var id string
			return json.Unmarshal(doc[field], &id) == nil && id == stem
		}
	}
	return true
}

// isReviewRecordPath reports whether a project-relative path is a review
// ledger record in root's layout: under a ledger, with a name its producer
// writes.
func isReviewRecordPath(root, path string) bool {
	// A record kept in its bundle's directory is named by the keyed layout
	// (spec pose-evidence-ledgers-keyed-by-scope R1).
	if rec, ok := posemodel.EvidenceRecordOf(path); ok && rec.Keyed {
		return true
	}
	for _, dir := range reviewRecordDirs {
		prefix := posemodel.InstanceRel(root, dir)
		if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
			return reviewRecordNames[dir].MatchString(strings.TrimPrefix(path, prefix))
		}
	}
	return false
}

// worktreeChanges lists the changed and untracked paths of root's worktree,
// relative to root. A rename or copy is reported by both its paths, so it is
// never mistaken for a record alone.
func worktreeChanges(root string) ([]string, error) {
	prefix, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	raw, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames"))
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	base := strings.TrimSpace(string(prefix))
	seen := map[string]bool{}
	paths := []string{}
	for _, entry := range bytes.Split(raw, []byte{0}) {
		if len(entry) < 4 {
			continue
		}
		path := string(entry[3:])
		if base != "" {
			if !strings.HasPrefix(path, base) {
				// A change outside root is still a change: it is reported
				// as is and is never a record.
				path = "../" + path
			} else {
				path = strings.TrimPrefix(path, base)
			}
		}
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// splitReviewRecords separates the review ledger records from every other
// change. A record is a new file under a ledger directory: an edit or a
// deletion of a record already in history is not one, and keeps the close
// like any other change (batch round 14, close-orders F09).
func splitReviewRecords(root string, paths []string) (records, others []string) {
	return splitReviewRecordsWithin(root, paths, 64<<20)
}

// splitReviewRecordsWithin is splitReviewRecords decoding no JSON record
// past limit.
func splitReviewRecordsWithin(root string, paths []string, limit int64) (records, others []string) {
	candidates := []string{}
	for _, path := range paths {
		if isReviewRecordPath(root, path) && isReviewRecordFileWithin(root, path, limit) {
			candidates = append(candidates, path)
		} else {
			others = append(others, path)
		}
	}
	if len(candidates) == 0 {
		return nil, others
	}
	tracked := trackedPaths(root, candidates)
	for _, path := range candidates {
		if tracked == nil || tracked[path] {
			others = append(others, path)
		} else {
			records = append(records, path)
		}
	}
	sort.Strings(others)
	return records, others
}

// trackedPaths reports which of paths HEAD holds, or nil when Git cannot
// say (then no path counts as a new record).
func trackedPaths(root string, paths []string) map[string]bool {
	args := append([]string{"ls-tree", "-r", "-z", "--name-only", "--full-tree", "HEAD", "--"}, paths...)
	prefix, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil
	}
	base := strings.TrimSpace(string(prefix))
	full := make([]string, len(paths))
	for i, p := range paths {
		full[i] = base + p
	}
	args = append(args[:len(args)-len(paths)], full...)
	raw, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, args...))
	if err != nil {
		// A repository without a commit holds nothing yet.
		if _, herr := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--verify", "--quiet", "HEAD")); herr != nil {
			return map[string]bool{}
		}
		return nil
	}
	out := map[string]bool{}
	for _, name := range bytes.Split(raw, []byte{0}) {
		if len(name) > 0 {
			out[strings.TrimPrefix(string(name), base)] = true
		}
	}
	return out
}

// closeoutCommitAction is the next action of a completed close whose
// outputs are all still to commit.
const closeoutCommitAction = "commit the closeout (spec, index, results, bundle, attestation) in one commit with its POSE-Spec trailer"

// closeGitDiagnosticBytes bounds the Git output a close keeps for its
// diagnostic: a noisy hook cannot make the close retain or repeat more
// (batch round 28, Close9GitDiagnostics).
const closeGitDiagnosticBytes = 8 << 10

// closeGitOutput runs cmd keeping only the tail of its combined output.
func closeGitOutput(cmd *exec.Cmd) (string, error) {
	tail := &valcap.TailBuffer{Capacity: closeGitDiagnosticBytes}
	cmd.Stdout, cmd.Stderr = tail, tail
	err := core.SystemProcesses().Run(cmd)
	// What Git and its hooks print loses URL credentials and terminal
	// controls before any caller reports it (batch round 34, operator Hook7).
	return strings.TrimSpace(scrubGitDiagnostic(tail.String())), err
}

// commitPaths commits exactly paths, whatever else the index holds, under
// one POSE-Spec trailer.
func commitPaths(root string, paths []string, subject, slug string) (string, error) {
	return commitPathsWithTrailer(root, paths, subject, "POSE-Spec: "+slug)
}

// commitIndexPaths commits the regenerated index set under POSE-Index, the
// generation its descriptor publishes, and under no spec (ADR
// 2026-12-15-an-index-commit-carries-pose-index-not-a-spec): every path must
// be a file of the index set.
func commitIndexPaths(root string, paths []string, subject string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	for _, p := range paths {
		if !posemodel.IsIndexCommitPath(root, p) {
			return "", fmt.Errorf("%s is not a file of the index set, so it cannot go in an index commit", p)
		}
	}
	generation, err := posemodel.CurrentIndexGenerationID(root)
	if err != nil {
		return "", err
	}
	return commitPathsWithTrailer(root, paths, subject, posemodel.IndexTrailerKey+": "+generation)
}

func commitPathsWithTrailer(root string, paths []string, subject, trailer string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	// Every inventoried name is a literal path, never a pattern that could
	// select a sibling (batch round 15, close-orders N15).
	git := func(args ...string) *exec.Cmd {
		return posemodel.RawHistoryGit(root, append([]string{"--literal-pathspecs"}, args...)...)
	}
	// What was staged before the call stays staged if the call fails
	// (close-orders N10).
	// The staged state is observed before anything is added or reset: an
	// observation that fails stops the call with the index untouched (batch
	// round 28, Close9StagedObservation).
	stagedBefore := map[string]bool{}
	out, err := core.SystemProcesses().Output(git(append([]string{"diff", "--cached", "--name-only", "-z", "--relative", "--"}, paths...)...))
	if err != nil {
		return "", fmt.Errorf("the staged paths cannot be read, and nothing was staged: git diff --cached: %w", err)
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			stagedBefore[p] = true
		}
	}
	// A record Git ignores cannot be added: the call says which and how to
	// resolve it before touching the index (batch round 31, Ignore12).
	if ignored, err := gitIgnoredPaths(root, paths); err != nil {
		return "", fmt.Errorf("the ignored paths cannot be read, and nothing was staged: %w", err)
	} else if len(ignored) > 0 {
		return "", errors.New(ignoredRecordsAdvice(ignored))
	}
	// A path staged with content other than the working tree's would lose
	// that staged content to the add: the call refuses before touching the
	// index (batch round 27, N806).
	if len(stagedBefore) > 0 {
		out, err := core.SystemProcesses().Output(git(append([]string{"diff", "--name-only", "-z", "--relative", "--"}, paths...)...))
		if err != nil {
			return "", fmt.Errorf("git diff: %w", err)
		}
		for _, p := range strings.Split(string(out), "\x00") {
			if p != "" && stagedBefore[p] {
				return "", fmt.Errorf("%s is staged with content other than the working tree's; commit or unstage it first", p)
			}
		}
	}
	// unstage restores what the call staged, and says when it could not.
	unstage := func() string {
		fresh := []string{}
		for _, p := range paths {
			if !stagedBefore[p] {
				fresh = append(fresh, p)
			}
		}
		if len(fresh) > 0 {
			if out, err := closeGitOutput(git(append([]string{"reset", "-q", "--"}, fresh...)...)); err != nil {
				return fmt.Sprintf("; the paths it staged could not be unstaged (%v: %s): check `git status`", err, out)
			}
		}
		return ""
	}
	add := append([]string{"add", "-A", "--"}, paths...)
	if out, err := closeGitOutput(git(add...)); err != nil {
		cleanup := unstage()
		return "", fmt.Errorf("git add: %v: %s%s", err, out, cleanup)
	}
	commit := append([]string{"commit", "-q", "--cleanup=verbatim", "-m", subject, "-m", trailer, "--"}, paths...)
	if out, err := closeGitOutput(git(commit...)); err != nil {
		cleanup := unstage()
		return "", fmt.Errorf("git commit: %v: %s%s", err, out, cleanup)
	}
	head, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "HEAD"))
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(string(head)), nil
}

// commitReviewRecords commits the review records of the worktree under the
// batch's trailer before a close, and refuses when anything else outside the
// closeout's own outputs changed (R2): the close must still see a worktree
// that describes a commit. The closeout's outputs (indexes, results) are left
// for the close, which regenerates them.
func commitReviewRecords(spec func(string) (*posemodel.Spec, error), planner posemodel.CloseoutPlanner, root, ref, slug string) (string, []string, error) {
	// The closed spec is resolved before anything is published for it
	// (batch round 15, close-orders N13).
	if _, err := spec(strings.TrimPrefix(ref, "spec:")); err != nil {
		return "", nil, fmt.Errorf("%s cannot be resolved, and no record is committed for it: %w", ref, err)
	}
	paths, err := planner.CloseoutBlockingChanges(ref)
	if err != nil {
		return "", nil, err
	}
	records, others := splitReviewRecords(root, paths)
	// A new bundle or attestation is exempt from what keeps the close, as
	// its own output, yet it is a review record the batch publishes: the
	// records are inventoried from the worktree as well (batch round 27,
	// N804).
	changes, err := worktreeChanges(root)
	if err != nil {
		return "", nil, err
	}
	seen := map[string]bool{}
	for _, p := range records {
		seen[p] = true
	}
	for _, p := range changes {
		if !seen[p] && isReviewRecordPath(root, p) && isReviewRecordFile(root, p) {
			seen[p] = true
			records = append(records, p)
		}
	}
	sort.Strings(records)
	// The engine's blocking list leaves out what a close may generate
	// (validation results, flat indexes) whether or not this close produced
	// it. The whole worktree is inventoried: such an evidence output is
	// admitted only as one this close owns, recorded with its content by an
	// earlier invocation, or as part of the verified index generation; the
	// engine's operational state (locks, this scope's checkpoint) stays
	// exempt (batch round 28, Close9OtherDirty).
	blocking := map[string]bool{}
	for _, p := range paths {
		blocking[p] = true
	}
	marker, _, _ := loadCloseCommitMarker(root, ref)
	// The evidence outputs an earlier invocation of this close wrote and
	// recorded in its checkpoint, before any commit marker (a close stopped
	// for its reviewer), are its own.
	ownOutputs := map[string]string{}
	if read := posemodel.Checkpoints(cliGovernedStore(root)).InspectCloseoutCheckpoint(ref); read.State == posemodel.CheckpointValid && read.Checkpoint != nil {
		ownOutputs = read.Checkpoint.OutputDigests
	}
	// The index generation the descriptor names, verified against its
	// digests, is the engine's derived read state, regenerated by the close
	// as by any read: it does not keep the records commit.
	published := posemodel.PublishedIndexInventory(root)
	checkpoint := posemodel.InstanceRel(root, "closeout-plans/") + strings.ReplaceAll(ref, ":", "-") + ".json"
	for _, p := range changes {
		if seen[p] || blocking[p] {
			continue
		}
		if p == checkpoint || published[p] || !closeEvidenceOutput(root, p) {
			continue
		}
		if d, ok := marker.Outputs[p]; ok && d == closeoutFileDigest(root, p) {
			continue
		}
		if d, ok := ownOutputs[p]; ok && d == closeoutFileDigest(root, p) {
			continue
		}
		others = append(others, p)
	}
	sort.Strings(others)
	if len(others) > 0 {
		return "", nil, fmt.Errorf("--commit-records commits only review records, and the close is also kept by %s; commit or discard those first", strings.Join(others, ", "))
	}
	commit, err := commitPaths(root, records, "chore(pose): record the review of "+ref, slug)
	return commit, records, err
}

// closeEvidenceOutput is a path a close writes as evidence: the configured
// validation results, or a generated index outside the generation
// directories.
func closeEvidenceOutput(root, p string) bool {
	if policy, err := posemodel.LoadDeliveryPolicy(root); err == nil && policy.ResultsPath != "" && p == filepath.ToSlash(filepath.Clean(policy.ResultsPath)) {
		return true
	}
	indexes := posemodel.InstanceRel(root, "indexes/")
	if rest, ok := strings.CutPrefix(p, indexes); ok && !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".json") && ownsStepOutput(strings.TrimSuffix(indexes, "/")+"/", p) {
		return true
	}
	for _, c := range generatedIndexCopies(root) {
		if p == c {
			return true
		}
	}
	return false
}

// gitIgnoredPaths are the paths of paths Git ignores.
func gitIgnoredPaths(root string, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	// Names go on standard input, NUL-separated: -z takes no arguments,
	// and check-ignore reads them as paths, never as patterns.
	cmd := posemodel.RawHistoryGit(root, "check-ignore", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	out, err := core.SystemProcesses().Output(cmd)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, nil // none is ignored
		}
		return nil, fmt.Errorf("git check-ignore: %w", err)
	}
	var ignored []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			ignored = append(ignored, p)
		}
	}
	return ignored, nil
}

// ignoredRecordsAdvice says which review records Git ignores and how to
// commit them.
func ignoredRecordsAdvice(ignored []string) string {
	shown := ignored
	if len(shown) > 5 {
		shown = append(append([]string{}, shown[:5]...), fmt.Sprintf("and %d more", len(ignored)-5))
	}
	return fmt.Sprintf("%d review record(s) are ignored by Git (%s): an approval closes a spec only once it is in history, and --commit-records does not add ignored files; remove the rule that ignores them (`git check-ignore -v <path>` names it), then commit the records and resume", len(ignored), strings.Join(shown, ", "))
}

// recordsCommitHint names the command that commits uncommitted review records
// when they are all that keeps a close from planning (R1).
func recordsCommitHint(reader posemodel.CloseoutPlanner, root, ref string) string {
	paths, err := reader.CloseoutBlockingChanges(ref)
	if err != nil || len(paths) == 0 {
		return ""
	}
	records, others := splitReviewRecords(root, paths)
	if len(records) == 0 {
		return ""
	}
	// Records beside other changes are still named, with what to do first
	// (batch round 14, close-orders F10).
	guidance := ""
	if len(others) > 0 {
		shown := others
		if len(shown) > 5 {
			shown = append(append([]string{}, shown[:5]...), fmt.Sprintf("and %d more", len(others)-5))
		}
		guidance = fmt.Sprintf("the uncommitted changes are %d review record(s) and other changes (%s): commit or discard the other changes, then commit the records under the batch's trailer with `pose close %s --apply --commit-records <batch spec slug>`", len(records), strings.Join(shown, ", "), ref)
	} else {
		// Outside a batch there is no other trailer to name: the records are
		// committed under the spec's own (batch round 15, a single-spec
		// project). Never under the closed spec's own trailer: that commit
		// would join the change set its delivery evidence names (batch round
		// 24, N503).
		guidance = fmt.Sprintf("the uncommitted changes are %d review record(s): an approval closes a spec only once it is in history; commit them under another spec's trailer, the batch's or the one tracking the review, with `pose close %s --apply --commit-records <batch spec slug>` (never under POSE-Spec: %s, whose change set the delivery evidence names), then resume", len(records), ref, strings.TrimPrefix(ref, "spec:"))
	}
	// An ignored record is not committed by --commit-records: the advice is
	// to stop ignoring it first (batch round 31, Ignore12), and then still
	// names the batch command and what to do with the other changes (batch
	// round 32, Advice13).
	if ignored, err := gitIgnoredPaths(root, records); err == nil && len(ignored) > 0 {
		return ignoredRecordsAdvice(ignored) + "; once Git no longer ignores them, " + guidance
	}
	return guidance
}
