package delivery

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/harne8/pose-mcp/internal/core"
)

func (r Repository) resolveRevision(revision string) (string, error) {
	if err := validateGitRevision(revision); err != nil {
		return "", err
	}
	out, err := r.output(1024, "rev-parse", "--verify", revision+"^{commit}")
	if err != nil {
		return "", err
	}
	resolved := strings.TrimSpace(string(out))
	if !regexp.MustCompile(`^[0-9a-f]{40,64}$`).MatchString(resolved) {
		return "", fmt.Errorf("Git revision %q did not resolve to an immutable commit", revision)
	}
	return resolved, nil
}

func (r Repository) commitHasNoParent(commit string) (bool, error) {
	raw, err := r.output(32*1024*1024, "cat-file", "commit", commit)
	if err != nil {
		return false, err
	}
	return commitHasNoParentBytes(commit, raw)
}

func commitHasNoParentBytes(commit string, raw []byte) (bool, error) {
	end := bytes.Index(raw, []byte("\n\n"))
	if end < 0 {
		return false, fmt.Errorf("the object of %s has no complete header", commit)
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw[:end]))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if bytes.HasPrefix(line, []byte("parent ")) {
			return false, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("reading the header of %s: %w", commit, err)
	}
	return true, nil
}

// ResolveChangeSet resolves the change set of an explicit range, or of the
// commits that carry the spec's trailer when base and head are empty.
func (r Repository) ResolveChangeSet(spec, base, head string) (ChangeSet, error) {
	if spec == "" || core.ValidateSlug(spec) != nil {
		return ChangeSet{}, fmt.Errorf("a valid spec slug is required")
	}
	var captured []string
	if base == "" && head == "" {
		trailers, _, err := r.TrailerCommits()
		if err != nil {
			return ChangeSet{}, err
		}
		captured = trailers[spec]
	}
	return r.resolveChangeSet(spec, base, head, captured, nil, nil, nil)
}

// resolveGitChangeSetWithPatchDigest resolves a change set; a non-nil
// patchDigest is the digest trailerPatchDigests already streamed for the
// trailer commits of captured, which this resolution then does not read again.
// trailerPatchStreamLimit bounds one attributed commit's patch streamed
// into a digest. The bytes go to the hash, not to memory; a generated index
// rewritten whole (delivery-integrity.json passed 17 MB in 2026-12) must
// stay readable, or the spec's change set is lost (batch round 26).
const trailerPatchStreamLimit = 128 << 20

// batchedPatchUsable reports whether a patch a batched read gave back whole
// is hashed as it is: up to the individual read's own bound, so a patch the
// individual read would accept is never read a second time (batch round 27,
// StalePatchAdmissionR8; the bound was 16 MiB after the individual one rose
// to 128 MiB).
func batchedPatchUsable(n int) bool { return n <= trailerPatchStreamLimit }

// trailerPathListLimit bounds one commit's path list; tests lower it.
var trailerPathListLimit = 4 * 1024 * 1024

// trailerPatchesRequested sees which specs the collector streams patches
// for; tests observe it.
var trailerPatchesRequested = func(map[string]bool) {}

// pathListViable reads a commit's path list as the resolver will,
// when the batched read did not give it, so the resolver's own read finds
// the same observation.
//
// The read is speculative: one the budget cannot hold gives back what it
// took, leaves no observation and is no failure, so lists read ahead never
// spend the budget the sequential reads need; that spec's list is read in
// order by the resolver (batch round 30, Lookahead11).
func (r Repository) pathListViable(sha string, nameStatusOf map[string][]byte) error {
	nameStatus, prefetched := nameStatusOf[sha]
	if !prefetched || len(nameStatus) > trailerPathListLimit {
		var err error
		nameStatus, err = r.reads().Output(Ahead, trailerPathListLimit, pathListArgs(sha)...)
		if r.Reads != nil {
			if errors.Is(err, core.ErrSpeculativeBudget) {
				return nil
			}
			// Any other failure of the speculative read left no observation
			// and gave its bytes back, stderr included: it is not final. The
			// resolver reads the list again, observed, and only that read
			// excludes the spec, so a Git that recovered keeps it and no
			// refunded stderr reaches a gap (batch round 31, AuditGap12). A
			// list past its own limit stays past it on every read.
			// The failure is confirmed by an observed read before any patch
			// is admitted, as the sequential resolver would: a list that
			// still fails excludes the spec before its patches spend the
			// allowance (batch round 32, F1301).
			if err != nil && !errors.Is(err, core.ErrStreamReadLimit) {
				nameStatus, err = r.output(trailerPathListLimit, pathListArgs(sha)...)
			}
		}
		if err != nil {
			return err
		}
	}
	_, err := ParseGitNameStatusNUL(nameStatus)
	return err
}

// resolveChangeSet resolves a change set from the trailer commits captured
// holds, or from the range. The slice is copied because the returned set
// belongs to its caller. A non-nil patchDigest is the digest already streamed
// for those commits, which are then not read again. nameStatusOf holds the path
// lists already read in chunks and batch the revisions; what they lack is read
// on its own (spec pose-index-batches-trailer-commit-reads).
func (r Repository) resolveChangeSet(spec, base, head string, captured []string, patchDigest []byte, nameStatusOf map[string][]byte, batch *indexRevisionBatch) (ChangeSet, error) {
	resolveRevision := func(revision string) (string, error) {
		if batch != nil && batch.resolved[revision] != "" {
			return batch.resolved[revision], nil
		}
		return r.resolveRevision(revision)
	}
	if spec == "" || core.ValidateSlug(spec) != nil {
		return ChangeSet{}, fmt.Errorf("a valid spec slug is required")
	}
	selector := "range:" + base + ".." + head
	var trailerCommits []string
	if base == "" && head == "" {
		commits := append([]string(nil), captured...)
		if len(commits) == 0 {
			return ChangeSet{}, fmt.Errorf("no commits carry POSE-Spec: %s", spec)
		}
		trailerCommits = commits
		head = commits[len(commits)-1]
		base = commits[0] + "^"
		selector = "trailers:" + spec
	} else if base == "" || head == "" {
		return ChangeSet{}, fmt.Errorf("--from and --to must be supplied together")
	}
	resolvedBase := base
	if !IsGitEmptyTree(base) {
		var err error
		if resolvedBase, err = resolveRevision(base); err != nil && len(trailerCommits) > 0 {
			isRoot, headerErr := r.commitHasNoParent(trailerCommits[0])
			if headerErr != nil {
				return ChangeSet{}, fmt.Errorf("%w; %v", err, headerErr)
			}
			if isRoot {
				base, resolvedBase, err = GitEmptyTree(trailerCommits[0]), GitEmptyTree(trailerCommits[0]), nil
			}
		}
		if err != nil {
			return ChangeSet{}, err
		}
	}
	resolvedHead, err := resolveRevision(head)
	if err != nil {
		return ChangeSet{}, err
	}
	// A trailer set names its own commits; only an explicit range lists the
	// range (spec pose-delivery-contracts-wait-localized: the listing of a
	// trailer set was read and discarded, one Git process per spec).
	var commits []string
	if len(trailerCommits) == 0 {
		commitsRaw, err := r.output(4*1024*1024, "rev-list", "--reverse", ChangeSetRange(resolvedBase, resolvedHead), "--")
		if err != nil {
			return ChangeSet{}, err
		}
		commits = nonEmptyLines(string(commitsRaw))
	}

	var paths []ObservedPath
	var preBaseline []string
	// observed keeps every commit's own path records, unmerged: folding a create
	// and a later rename into one creation would hide that the file moved into an
	// administrative class.
	var observed []ObservedPath
	diffHash := sha256.New()
	if len(trailerCommits) > 0 {
		commits = trailerCommits
		commitPathLists := make([][]ObservedPath, 0, len(commits))
		for _, sha := range commits {
			nameStatus, prefetched := nameStatusOf[sha]
			if !prefetched || len(nameStatus) > trailerPathListLimit {
				var err error
				nameStatus, err = r.output(trailerPathListLimit, pathListArgs(sha)...)
				if err != nil {
					return ChangeSet{}, err
				}
			}
			parsed, err := ParseGitNameStatusNUL(nameStatus)
			if err != nil {
				return ChangeSet{}, err
			}
			commitPathLists = append(commitPathLists, parsed)
			observed = append(observed, parsed...)
			// The commit's patch only feeds the digest: it is streamed into
			// it, the same bytes in the same order, and the read view keeps
			// its digest, not its bytes (spec pose-read-view-streamed-object-digests).
			if patchDigest != nil {
				continue
			}
			if err := r.stream(trailerPatchStreamLimit, diffHash, patchShowArgs("--format=", sha, "--")...); err != nil {
				return ChangeSet{}, err
			}
		}
		paths = mergeObservedPaths(commitPathLists)
		preBaseline = r.preBaselinePaths(r.output, commits, commitPathLists, paths)
	} else {
		nameStatus, err := r.output(8*1024*1024, "diff", "--name-status", "-z", "-M", "--no-ext-diff", resolvedBase, resolvedHead, "--")
		if err != nil {
			return ChangeSet{}, err
		}
		paths, err = ParseGitNameStatusNUL(nameStatus)
		if err != nil {
			return ChangeSet{}, err
		}
		diff, err := r.output(32*1024*1024, "diff", "--binary", "--no-ext-diff", resolvedBase, resolvedHead, "--")
		if err != nil {
			return ChangeSet{}, err
		}
		_, _ = diffHash.Write(diff)
		// The net diff folds a create and a later rename into one creation; the
		// material inputs need each commit's own records.
		for _, sha := range commits {
			perCommit, err := r.output(trailerPathListLimit, pathListArgs(sha)...)
			if err != nil {
				return ChangeSet{}, err
			}
			parsed, err := ParseGitNameStatusNUL(perCommit)
			if err != nil {
				return ChangeSet{}, err
			}
			observed = append(observed, parsed...)
		}
	}
	digest := diffHash.Sum(nil)
	if patchDigest != nil && len(trailerCommits) > 0 {
		digest = patchDigest
	}
	idSum := sha256.Sum256([]byte(spec + "\x00" + resolvedBase + "\x00" + resolvedHead + "\x00" + hex.EncodeToString(digest[:])))
	// A trailer set is judged against the checkout's own tree: a later commit
	// without the trailer that changes an observed path or the matrix must move
	// the digest. An explicit range is a historical query and reads its end.
	materialHead := resolvedHead
	if len(trailerCommits) > 0 {
		materialHead = "HEAD"
	}
	if len(observed) == 0 {
		observed = paths
	}
	materialInputs := MaterialInputsOf(observed)
	materialDigest := r.materialSetDigestFromBatch(r.output, materialHead, materialInputs, batch)
	return ChangeSet{ID: "cs-" + hex.EncodeToString(idSum[:6]), Spec: spec, Selector: selector, Base: base, Head: head, ResolvedBase: resolvedBase, ResolvedHead: resolvedHead, Commits: commits, Paths: paths, DiffDigest: "sha256:" + hex.EncodeToString(digest[:]), DiffRendering: diffRenderingOf(trailerCommits), PreBaselinePaths: preBaseline, MaterialDigest: materialDigest, MaterialInputs: &materialInputs}, nil
}

// TrailerCommits reads the trailer log once and returns
// it both per spec and in log order.
func (r Repository) TrailerCommits() (map[string][]string, []SpecTrailerLogEntry, error) {
	out, err := specTrailerLog(func(limit int, args ...string) ([]byte, error) {
		return r.output(limit, args...)
	})
	if err != nil {
		return nil, nil, err
	}
	return ParseSpecTrailerLog(out), ParseSpecTrailerLogOrdered(out), nil
}

// specTrailerLog reads the trailer log of HEAD's history through read. An
// unborn HEAD has no history, and attributes nothing, as the log of all refs
// did.
func specTrailerLog(read func(limit int, args ...string) ([]byte, error)) ([]byte, error) {
	out, err := read(32*1024*1024, SpecTrailerLogArgs...)
	// Only a confirmed unborn HEAD is an empty history; any other failure
	// keeps its diagnostic (batch round 20, attribution-follows-head F1).
	if err != nil && HeadIsUnborn(func(args ...string) ([]byte, error) { return read(4096, args...) }) {
		return nil, nil
	}
	return out, err
}

func mergeObservedPaths(commitPathLists [][]ObservedPath) []ObservedPath {
	type pathState struct {
		action  string
		oldPath string
		newPath string
	}
	stateByPath := map[string]pathState{}
	for _, paths := range commitPathLists {
		for _, p := range paths {
			switch p.Action {
			case "created":
				if prev, ok := stateByPath[p.Path]; ok && prev.action == "removed" {
					stateByPath[p.Path] = pathState{action: "modified", newPath: p.Path}
				} else {
					stateByPath[p.Path] = pathState{action: "created", newPath: p.Path}
				}
			case "modified":
				if _, ok := stateByPath[p.Path]; !ok {
					stateByPath[p.Path] = pathState{action: "modified", newPath: p.Path}
				}
			case "removed":
				if prev, ok := stateByPath[p.Path]; ok && prev.action == "created" {
					delete(stateByPath, p.Path)
				} else {
					stateByPath[p.Path] = pathState{action: "removed", newPath: p.Path}
				}
			case "renamed":
				if prev, ok := stateByPath[p.OldPath]; ok && prev.action == "created" {
					delete(stateByPath, p.OldPath)
					stateByPath[p.NewPath] = pathState{action: "created", newPath: p.NewPath}
				} else {
					initialOld := p.OldPath
					if prev, ok := stateByPath[p.OldPath]; ok && prev.action == "renamed" {
						initialOld = prev.oldPath
						delete(stateByPath, p.OldPath)
					}
					stateByPath[p.NewPath] = pathState{action: "renamed", oldPath: initialOld, newPath: p.NewPath}
				}
			}
		}
	}
	result := make([]ObservedPath, 0, len(stateByPath))
	for path, st := range stateByPath {
		switch st.action {
		case "created":
			result = append(result, ObservedPath{Action: "created", Path: path})
		case "modified":
			result = append(result, ObservedPath{Action: "modified", Path: path})
		case "removed":
			result = append(result, ObservedPath{Action: "removed", Path: path})
		case "renamed":
			result = append(result, ObservedPath{Action: "renamed", OldPath: st.oldPath, NewPath: st.newPath})
		}
	}
	sort.Slice(result, func(i, j int) bool { return ObservedSortKey(result[i]) < ObservedSortKey(result[j]) })
	return result
}

// preBaselinePaths returns the observed paths that only commits at or
// before the artifact policy's history baseline changed; nil without a
// baseline (ADR history-attribution-baseline, R1).
func (r Repository) preBaselinePaths(gitOutput func(int, ...string) ([]byte, error), commits []string, perCommit [][]ObservedPath, merged []ObservedPath) []string {
	policy, err := r.Host.Policy()
	if err != nil || policy.HistoryBaseline == "" {
		return nil
	}
	after := map[string]bool{}
	ancestors := r.baselineAncestorsOf(policy.HistoryBaseline, gitOutput)
	for i, sha := range commits {
		if ancestors != nil && fullCommitID.MatchString(sha) {
			if ancestors[sha] {
				continue
			}
		} else if _, err := gitOutput(4096, "merge-base", "--is-ancestor", sha, policy.HistoryBaseline); err == nil {
			continue
		}
		for _, p := range perCommit[i] {
			for _, value := range []string{p.Path, p.OldPath, p.NewPath} {
				if value != "" {
					after[value] = true
				}
			}
		}
	}
	out := []string{}
	for _, p := range merged {
		value := p.Path
		if p.Action == "renamed" {
			value = p.NewPath
		}
		if value != "" && !after[value] {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

// baselineAncestorsMaxBytes bounds the listing of a baseline's ancestors.
const baselineAncestorsMaxBytes = 64 << 20

var baselineAncestors = struct {
	sync.Mutex
	sets map[string]map[string]bool
}{sets: map[string]map[string]bool{}}

// baselineAncestorsOf is the set of commits at or before baseline, listed
// once per process: the ancestors of a commit named by its full id never
// change, so one git rev-list answers what a merge-base per commit answered
// (spec pose-delivery-graph-asks-git-once). Nil when the baseline is not a
// full id or cannot be listed: the caller then asks per commit.
func (r Repository) baselineAncestorsOf(baseline string, gitOutput func(int, ...string) ([]byte, error)) map[string]bool {
	if !fullCommitID.MatchString(baseline) {
		return nil
	}
	key := filepath.Clean(r.Root) + "\x00" + baseline
	baselineAncestors.Lock()
	defer baselineAncestors.Unlock()
	if set, ok := baselineAncestors.sets[key]; ok {
		return set
	}
	raw, err := gitOutput(baselineAncestorsMaxBytes, "rev-list", baseline, "--")
	if err != nil {
		return nil
	}
	set := map[string]bool{}
	for _, sha := range nonEmptyLines(string(raw)) {
		set[sha] = true
	}
	if !set[baseline] {
		return nil
	}
	baselineAncestors.sets[key] = set
	return set
}

func (r Repository) TrackedPaths() ([]string, error) {
	trackedRaw, err := r.output(32*1024*1024, "ls-files", "-z", "--")
	if err != nil {
		return nil, err
	}
	return ParseGitTrackedPaths(trackedRaw)
}

// pathListArgs is the read of one commit's path list.
func pathListArgs(sha string) []string {
	return []string{"diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--"}
}
