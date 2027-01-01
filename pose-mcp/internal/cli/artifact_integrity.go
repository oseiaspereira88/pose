package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"github.com/harne8/pose-mcp/internal/core"
	delivery "github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

var safeGitRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/~^+-]{0,127}$`)

func validateGitRevision(value string) error {
	if !safeGitRevision.MatchString(value) || strings.Contains(value, "..") || strings.Contains(value, "@{") || strings.HasPrefix(value, "-") {
		return fmt.Errorf("unsafe Git revision %q", value)
	}
	return nil
}

// gitOutputBounded reads raw object history (posemodel.RawHistoryGit), so the
// change sets a later removal is judged on are the ones it judges (review
// round 3 of spec pose-delivery-later-removal, LR-R3-01).
func gitOutputBounded(root string, limit int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return gitOutputBoundedContext(ctx, root, limit, args...)
}

func gitOutputBoundedContext(ctx context.Context, root string, limit int, args ...string) ([]byte, error) {
	cmd := posemodel.RawHistoryGitContext(ctx, root, args...)
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &stdout, limit: limit}
	cmd.Stderr = &limitedBuffer{buf: &stderr, limit: 64 * 1024}
	if err := core.SystemProcesses().Run(cmd); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s failed: %w", args[0], ctx.Err())
		}
		return nil, fmt.Errorf("git %s failed: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// gitStreamBounded streams a raw-history read into sink, bounded like
// gitOutputBounded, without retaining the output.
func gitStreamBounded(root string, limit int, sink io.Writer, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := posemodel.RawHistoryGitContext(ctx, root, args...)
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	through := &streamThrough{limit: limit, sink: sink}
	cmd.Stdout = through
	cmd.Stderr = &limitedBuffer{buf: &stderr, limit: 64 * 1024}
	if err := core.SystemProcesses().Run(cmd); err != nil {
		if through.over {
			return fmt.Errorf("git %s failed: %w", args[0], posemodel.ErrStreamReadLimit)
		}
		if ctx.Err() != nil {
			return fmt.Errorf("git %s failed: %w", args[0], ctx.Err())
		}
		return fmt.Errorf("git %s failed: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// streamThrough counts the bytes against the limit, keeping none, and
// forwards them to sink.
type streamThrough struct {
	limit   int
	sink    io.Writer
	written int
	over    bool
}

func (w *streamThrough) Write(data []byte) (int, error) {
	if w.written+len(data) > w.limit {
		w.over = true
		return 0, fmt.Errorf("bounded Git output exceeded %d bytes", w.limit)
	}
	w.written += len(data)
	return w.sink.Write(data)
}

// gitOutputBoundedIn preserves the raw-history command policy while routing
// the exact output through an operation read view when Files carries one.
func gitOutputBoundedIn(files posemodel.Files, root string, limit int, args ...string) ([]byte, error) {
	return gitOutputBoundedInContext(files, context.Background(), root, limit, args...)
}

func gitOutputBoundedInContext(files posemodel.Files, parent context.Context, root string, limit int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	out, err := posemodel.CaptureGovernanceRawHistoryGitContextIn(files, ctx, root, "index.delivery-integrity", int64(limit), args...)
	// The capture retains bounded stderr on ExitError. Keep that forensic cause
	// in collection gaps as well as the typed unknown error; never retry outside
	// the view or use partial stdout after a failed history read.
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if detail := strings.TrimSpace(string(exit.Stderr)); detail != "" {
			return nil, fmt.Errorf("%w: %s", err, detail)
		}
	}
	return out, err
}

type limitedBuffer struct {
	buf   *bytes.Buffer
	limit int
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.limit {
		return 0, fmt.Errorf("bounded Git output exceeded %d bytes", w.limit)
	}
	return w.buf.Write(p)
}

func resolveGitRevision(root, revision string) (string, error) {
	return resolveGitRevisionWithFiles(nil, root, revision)
}

func resolveGitRevisionWithFiles(files posemodel.Files, root, revision string) (string, error) {
	if err := validateGitRevision(revision); err != nil {
		return "", err
	}
	var out []byte
	var err error
	if files == nil {
		out, err = gitOutputBounded(root, 1024, "rev-parse", "--verify", revision+"^{commit}")
	} else {
		out, err = gitOutputBoundedIn(files, root, 1024, "rev-parse", "--verify", revision+"^{commit}")
	}
	if err != nil {
		return "", err
	}
	resolved := strings.TrimSpace(string(out))
	if !regexp.MustCompile(`^[0-9a-f]{40,64}$`).MatchString(resolved) {
		return "", fmt.Errorf("Git revision %q did not resolve to an immutable commit", revision)
	}
	return resolved, nil
}

// commitHasNoParent reads the commit object itself: a shallow boundary also
// has no parent to walk to, and only the object says it is not the root. It
// validates successful process exit before using the header. Output shares
// the 32 MiB bound already imposed on the full matching trailer log.
func commitHasNoParent(root, commit string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return commitHasNoParentContext(ctx, root, commit)
}

func commitHasNoParentContext(ctx context.Context, root, commit string) (bool, error) {
	raw, err := gitOutputBoundedContext(ctx, root, 32*1024*1024, "cat-file", "commit", commit)
	if err != nil {
		return false, err
	}
	return commitHasNoParentBytes(commit, raw)
}

func commitHasNoParentIn(files posemodel.Files, root, commit string) (bool, error) {
	raw, err := gitOutputBoundedIn(files, root, 32*1024*1024, "cat-file", "commit", commit)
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

func resolveGitChangeSet(root, spec, base, head string) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetWithFiles(nil, root, spec, base, head)
}

func resolveGitChangeSetIn(files posemodel.Files, root, spec, base, head string) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetWithFiles(files, root, spec, base, head)
}

func resolveGitChangeSetWithFiles(files posemodel.Files, root, spec, base, head string) (posemodel.ChangeSet, error) {
	if spec == "" || posemodel.ValidateSlug(spec) != nil {
		return posemodel.ChangeSet{}, fmt.Errorf("a valid spec slug is required")
	}
	var captured []string
	if base == "" && head == "" {
		var err error
		if files == nil {
			captured, err = commitsWithSpecTrailer(root, spec)
		} else {
			captured, err = commitsWithSpecTrailerIn(files, root, spec)
		}
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
	}
	return resolveGitChangeSetWithTrailersAndFiles(files, root, spec, base, head, captured)
}

// resolveGitChangeSetWithTrailers uses the operation's complete, bounded trailer
// capture. Commit objects remain immutable inputs; no capture survives this
// operation. Copy the slice because the returned change set belongs to its caller.
func resolveGitChangeSetWithTrailers(root, spec, base, head string, captured []string) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetWithTrailersAndFiles(nil, root, spec, base, head, captured)
}

func resolveGitChangeSetWithTrailersIn(files posemodel.Files, root, spec, base, head string, captured []string) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetWithTrailersAndFiles(files, root, spec, base, head, captured)
}

// changeSetGitStream streams a raw-history read of root into a sink, through
// the operation's read view when files carries one.
func changeSetGitStream(files posemodel.Files, root string) func(limit int, sink io.Writer, args ...string) error {
	return changeSetGitStreamIn(files, root, false)
}

// changeSetGitStreamIn streams like changeSetGitStream; speculative marks the
// reads as batches a per-commit read replaces, which give back their budget
// when cut (spec pose-index-batched-reads-keep-the-individual-allowance).
func changeSetGitStreamIn(files posemodel.Files, root string, speculative bool) func(limit int, sink io.Writer, args ...string) error {
	return func(limit int, sink io.Writer, args ...string) error {
		if files == nil {
			return gitStreamBounded(root, limit, sink, args...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if speculative {
			ctx = posemodel.WithSpeculativeFallback(ctx, trailerPatchStreamLimit)
		}
		err := posemodel.StreamGovernanceRawHistoryGitIn(files, ctx, root, "index.delivery-integrity", int64(limit), sink, args...)
		// As gitOutputBoundedIn does: keep the bounded stderr as the
		// forensic cause of a failed history read.
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if detail := strings.TrimSpace(string(exit.Stderr)); detail != "" {
				return fmt.Errorf("%w: %s", err, detail)
			}
		}
		return err
	}
}

func resolveGitChangeSetWithTrailersAndFiles(files posemodel.Files, root, spec, base, head string, captured []string) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetWithPatchDigest(files, root, spec, base, head, captured, nil)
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

func resolveGitChangeSetWithPatchDigest(files posemodel.Files, root, spec, base, head string, captured []string, patchDigest []byte) (posemodel.ChangeSet, error) {
	return resolveGitChangeSetPrefetched(files, root, spec, base, head, captured, patchDigest, nil, nil)
}

// resolveGitChangeSetPrefetched also takes the name-status lists the index
// already read in chunks for the trailer commits; a commit missing from them
// is read on its own (spec pose-index-batches-trailer-commit-reads).
// trailerPathListLimit bounds one commit's path list; tests lower it.
var trailerPathListLimit = 4 * 1024 * 1024

// trailerPatchesRequested sees which specs the collector streams patches
// for; tests observe it.
var trailerPatchesRequested = func(map[string]bool) {}

// trailerPathListViable reads a commit's path list as the resolver will,
// when the batched read did not give it, so the resolver's own read finds
// the same observation.
//
// The read is speculative: one the budget cannot hold gives back what it
// took, leaves no observation and is no failure, so lists read ahead never
// spend the budget the sequential reads need; that spec's list is read in
// order by the resolver (batch round 30, Lookahead11).
func trailerPathListViable(files posemodel.Files, root, sha string, nameStatusOf map[string][]byte) error {
	nameStatus, prefetched := nameStatusOf[sha]
	if !prefetched || len(nameStatus) > trailerPathListLimit {
		var err error
		if files == nil {
			nameStatus, err = gitOutputBounded(root, trailerPathListLimit, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
		} else {
			nameStatus, err = gitOutputBoundedInContext(files, posemodel.WithSpeculativeRead(context.Background()), root, trailerPathListLimit, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
			if errors.Is(err, posemodel.ErrSpeculativeBudget) {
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
			if err != nil && !errors.Is(err, posemodel.ErrStreamReadLimit) {
				nameStatus, err = gitOutputBoundedIn(files, root, trailerPathListLimit, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
			}
		}
		if err != nil {
			return err
		}
	}
	_, err := parseGitNameStatusNUL(nameStatus)
	return err
}

func resolveGitChangeSetPrefetched(files posemodel.Files, root, spec, base, head string, captured []string, patchDigest []byte, nameStatusOf map[string][]byte, batch *indexRevisionBatch) (posemodel.ChangeSet, error) {
	gitOutput := func(limit int, args ...string) ([]byte, error) {
		if files == nil {
			return gitOutputBounded(root, limit, args...)
		}
		return gitOutputBoundedIn(files, root, limit, args...)
	}
	gitStream := changeSetGitStream(files, root)
	resolveRevision := func(revision string) (string, error) {
		if batch != nil && batch.resolved[revision] != "" {
			return batch.resolved[revision], nil
		}
		return resolveGitRevisionWithFiles(files, root, revision)
	}
	if spec == "" || posemodel.ValidateSlug(spec) != nil {
		return posemodel.ChangeSet{}, fmt.Errorf("a valid spec slug is required")
	}
	selector := "range:" + base + ".." + head
	var trailerCommits []string
	if base == "" && head == "" {
		commits := append([]string(nil), captured...)
		if len(commits) == 0 {
			return posemodel.ChangeSet{}, fmt.Errorf("no commits carry POSE-Spec: %s", spec)
		}
		trailerCommits = commits
		head = commits[len(commits)-1]
		base = commits[0] + "^"
		selector = "trailers:" + spec
	} else if base == "" || head == "" {
		return posemodel.ChangeSet{}, fmt.Errorf("--from and --to must be supplied together")
	}
	resolvedBase := base
	if !posemodel.IsGitEmptyTree(base) {
		var err error
		if resolvedBase, err = resolveRevision(base); err != nil && len(trailerCommits) > 0 {
			var isRoot bool
			var headerErr error
			if files == nil {
				isRoot, headerErr = commitHasNoParent(root, trailerCommits[0])
			} else {
				isRoot, headerErr = commitHasNoParentIn(files, root, trailerCommits[0])
			}
			if headerErr != nil {
				return posemodel.ChangeSet{}, fmt.Errorf("%w; %v", err, headerErr)
			}
			if isRoot {
				base, resolvedBase, err = posemodel.GitEmptyTree(trailerCommits[0]), posemodel.GitEmptyTree(trailerCommits[0]), nil
			}
		}
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
	}
	resolvedHead, err := resolveRevision(head)
	if err != nil {
		return posemodel.ChangeSet{}, err
	}
	// A trailer set names its own commits; only an explicit range lists the
	// range (spec pose-delivery-contracts-wait-localized: the listing of a
	// trailer set was read and discarded, one Git process per spec).
	var commits []string
	if len(trailerCommits) == 0 {
		commitsRaw, err := gitOutput(4*1024*1024, "rev-list", "--reverse", posemodel.ChangeSetRange(resolvedBase, resolvedHead), "--")
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
		commits = splitNonEmpty(string(commitsRaw), "\n")
	}

	var paths []posemodel.ObservedPath
	var preBaseline []string
	// observed keeps every commit's own path records, unmerged: folding a create
	// and a later rename into one creation would hide that the file moved into an
	// administrative class.
	var observed []posemodel.ObservedPath
	diffHash := sha256.New()
	if len(trailerCommits) > 0 {
		commits = trailerCommits
		commitPathLists := make([][]posemodel.ObservedPath, 0, len(commits))
		for _, sha := range commits {
			nameStatus, prefetched := nameStatusOf[sha]
			if !prefetched || len(nameStatus) > trailerPathListLimit {
				var err error
				nameStatus, err = gitOutput(trailerPathListLimit, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
				if err != nil {
					return posemodel.ChangeSet{}, err
				}
			}
			parsed, err := parseGitNameStatusNUL(nameStatus)
			if err != nil {
				return posemodel.ChangeSet{}, err
			}
			commitPathLists = append(commitPathLists, parsed)
			observed = append(observed, parsed...)
			// The commit's patch only feeds the digest: it is streamed into
			// it, the same bytes in the same order, and the read view keeps
			// its digest, not its bytes (spec pose-read-view-streamed-object-digests).
			if patchDigest != nil {
				continue
			}
			if err := gitStream(trailerPatchStreamLimit, diffHash, patchShowArgs("--format=", sha, "--")...); err != nil {
				return posemodel.ChangeSet{}, err
			}
		}
		paths = mergeObservedPaths(commitPathLists)
		preBaseline = preBaselinePathsOf(files, root, gitOutput, commits, commitPathLists, paths)
	} else {
		nameStatus, err := gitOutput(8*1024*1024, "diff", "--name-status", "-z", "-M", "--no-ext-diff", resolvedBase, resolvedHead, "--")
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
		paths, err = parseGitNameStatusNUL(nameStatus)
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
		diff, err := gitOutput(32*1024*1024, "diff", "--binary", "--no-ext-diff", resolvedBase, resolvedHead, "--")
		if err != nil {
			return posemodel.ChangeSet{}, err
		}
		_, _ = diffHash.Write(diff)
		// The net diff folds a create and a later rename into one creation; the
		// material inputs need each commit's own records.
		for _, sha := range commits {
			perCommit, err := gitOutput(trailerPathListLimit, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
			if err != nil {
				return posemodel.ChangeSet{}, err
			}
			parsed, err := parseGitNameStatusNUL(perCommit)
			if err != nil {
				return posemodel.ChangeSet{}, err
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
	materialInputs := posemodel.MaterialInputsOf(observed)
	materialDigest := materialSetDigestFromBatch(gitOutput, root, materialHead, materialInputs, batch)
	return posemodel.ChangeSet{ID: "cs-" + hex.EncodeToString(idSum[:6]), Spec: spec, Selector: selector, Base: base, Head: head, ResolvedBase: resolvedBase, ResolvedHead: resolvedHead, Commits: commits, Paths: paths, DiffDigest: "sha256:" + hex.EncodeToString(digest[:]), DiffRendering: diffRenderingOf(trailerCommits), PreBaselinePaths: preBaseline, MaterialDigest: materialDigest, MaterialInputs: &materialInputs}, nil
}

func allCommitsWithSpecTrailers(root string) (map[string][]string, error) {
	// A rolling commit limit changes historical attribution whenever an unrelated
	// commit pushes a tagged commit out of the window. Filter in Git and scan the
	// full matching history; the output bound still fails closed for huge inputs.
	out, err := specTrailerLog(func(limit int, args ...string) ([]byte, error) { return gitOutputBounded(root, limit, args...) })
	if err != nil {
		return nil, err
	}
	specCommits := posemodel.ParseSpecTrailerLog(out)
	return specCommits, nil
}

func allCommitsWithSpecTrailersIn(files posemodel.Files, root string) (map[string][]string, error) {
	specs, _, err := allCommitsWithSpecTrailersOrderedIn(files, root)
	return specs, err
}

// allCommitsWithSpecTrailersOrderedIn reads the trailer log once and returns
// it both per spec and in log order.
func allCommitsWithSpecTrailersOrderedIn(files posemodel.Files, root string) (map[string][]string, []posemodel.SpecTrailerLogEntry, error) {
	out, err := specTrailerLog(func(limit int, args ...string) ([]byte, error) {
		return gitOutputBoundedIn(files, root, limit, args...)
	})
	if err != nil {
		return nil, nil, err
	}
	return posemodel.ParseSpecTrailerLog(out), posemodel.ParseSpecTrailerLogOrdered(out), nil
}

// trailerPatchDigests streams the patch of each attributed commit once, in
// log order, into the digest of every spec that holds it, so a commit carrying
// several specs' trailers is read once instead of once per spec (spec
// pose-index-streams-each-commit-once). Each spec's digest is the SHA-256 of
// its commits' patches concatenated in its own order, exactly as resolving
// its change set alone computes it. A spec naming the same commit twice is
// left to that per-spec path, since one stream cannot feed it twice in order.
// A failed read fails every spec that holds the commit.
func trailerPatchDigests(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, wanted map[string]bool) (map[string][]byte, map[string]error) {
	repeated := map[string]bool{}
	for _, entry := range order {
		seen := map[string]bool{}
		for _, spec := range entry.Specs {
			if seen[spec] {
				repeated[spec] = true
			}
			seen[spec] = true
		}
	}
	// A spec whose ordered commit list was digested before is taken from the
	// local cache (trailer_patch_digest_cache.go); only the others are read.
	digests := map[string][]byte{}
	// In a partial clone a historical blob can be missing while the commit
	// and tree reads still succeed; only the fresh patch read finds that
	// gap, so nothing is reused there (batch review round 7, N1).
	// Nor in a shallow repository, whose boundary changes how a commit
	// renders, nor where attributes outside the commit can change the
	// rendering (batch review round 8, N1, N2).
	reuse := posemodel.IsNativeFiles(files) && localPatchDigestCacheOptIn.Load() && patchReuseIsSafe(files, root)
	var cache trailerPatchDigestCache
	listOf := map[string][]string{}
	if reuse {
		cache = loadTrailerPatchDigestCache(root, trailerPatchDigestContext(files, root))
		for _, entry := range order {
			seen := map[string]bool{}
			for _, spec := range entry.Specs {
				if !seen[spec] && wanted[spec] && !repeated[spec] {
					seen[spec] = true
					listOf[spec] = append(listOf[spec], entry.SHA)
				}
			}
		}
		for spec, commits := range listOf {
			if cached, ok := cache.Digests[trailerPatchDigestKey(commits)]; ok {
				if raw, err := hex.DecodeString(cached); err == nil && len(raw) == sha256.Size {
					digests[spec] = raw
				}
			}
		}
		if len(digests) > 0 {
			narrowed := map[string]bool{}
			for spec, want := range wanted {
				narrowed[spec] = want && digests[spec] == nil
			}
			wanted = narrowed
		}
	}
	hashes, failed := map[string]hash.Hash{}, map[string]error{}
	stream := changeSetGitStream(files, root)
	batchStream := changeSetGitStreamIn(files, root, true)
	// Read the patches a chunk of commits at a time; a commit the chunk did
	// not give back is streamed on its own below, as before (spec
	// pose-index-batches-trailer-commit-reads).
	needed := []string{}
	for _, entry := range order {
		for _, spec := range entry.Specs {
			if wanted[spec] && !repeated[spec] {
				needed = append(needed, entry.SHA)
				break
			}
		}
	}
	// One chunk's patches are held at a time: the commits are read in log
	// order, each chunk is hashed as it is used and released before the
	// next is read (batch review F6).
	chunks := batchedChunks(uniqueStrings(needed))
	patches := map[string][]byte{}
	wasted := int64(0)
	specsOf := map[string][]string{}
	for _, entry := range order {
		specsOf[entry.SHA] = append(specsOf[entry.SHA], entry.Specs...)
	}
	// A commit is prefetched only while one of its specs still needs it: a
	// spec whose patch already failed is not read further (batch review
	// round 9, N1).
	live := func(sha string) bool {
		for _, spec := range specsOf[sha] {
			if wanted[spec] && !repeated[spec] && failed[spec] == nil {
				return true
			}
		}
		return false
	}
	consume := func(batch []string) {
		for _, sha := range batch {
			writers, specs := []io.Writer{}, []string{}
			seen := map[string]bool{}
			for _, spec := range specsOf[sha] {
				if seen[spec] || !wanted[spec] || repeated[spec] || failed[spec] != nil {
					continue
				}
				seen[spec] = true
				if hashes[spec] == nil {
					hashes[spec] = sha256.New()
				}
				writers, specs = append(writers, hashes[spec]), append(specs, spec)
			}
			if len(writers) == 0 {
				continue
			}
			if patch, ok := patches[sha]; ok {
				delete(patches, sha)
				if batchedPatchUsable(len(patch)) {
					_, _ = io.MultiWriter(writers...).Write(patch)
					continue
				}
				// A patch past the per-commit bound is read again on its own;
				// the batched copy was streamed for nothing.
				wasted += int64(len(patch))
			}
			if err := stream(trailerPatchStreamLimit, io.MultiWriter(writers...), patchShowArgs("--format=", sha, "--")...); err != nil {
				for _, spec := range specs {
					failed[spec] = err
				}
			}
		}

		discardBatchedPatches(patches, &wasted)
	}
	for _, chunk := range chunks {
		walkPatchBatches(batchStream, chunk, patches, &wasted, live, consume)
	}
	added := false
	for spec, h := range hashes {
		if failed[spec] == nil {
			digests[spec] = h.Sum(nil)
			if reuse && len(listOf[spec]) > 0 {
				added = true
			}
		}
	}
	if added {
		// Only the current lists are kept: an older list of a spec is never
		// asked again, so the cache holds one entry per spec (batch review
		// F4).
		kept := map[string]string{}
		for spec, commits := range listOf {
			if digest := digests[spec]; digest != nil {
				kept[trailerPatchDigestKey(commits)] = hex.EncodeToString(digest)
			}
		}
		cache.Digests = kept
		saveTrailerPatchDigestCache(root, cache)
	}
	return digests, failed
}

func commitsWithSpecTrailer(root, spec string) ([]string, error) {
	specCommits, err := allCommitsWithSpecTrailers(root)
	if err != nil {
		return nil, err
	}
	return specCommits[spec], nil
}

func commitsWithSpecTrailerIn(files posemodel.Files, root, spec string) ([]string, error) {
	specCommits, err := allCommitsWithSpecTrailersIn(files, root)
	if err != nil {
		return nil, err
	}
	return specCommits[spec], nil
}

func mergeObservedPaths(commitPathLists [][]posemodel.ObservedPath) []posemodel.ObservedPath {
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
	result := make([]posemodel.ObservedPath, 0, len(stateByPath))
	for path, st := range stateByPath {
		switch st.action {
		case "created":
			result = append(result, posemodel.ObservedPath{Action: "created", Path: path})
		case "modified":
			result = append(result, posemodel.ObservedPath{Action: "modified", Path: path})
		case "removed":
			result = append(result, posemodel.ObservedPath{Action: "removed", Path: path})
		case "renamed":
			result = append(result, posemodel.ObservedPath{Action: "renamed", OldPath: st.oldPath, NewPath: st.newPath})
		}
	}
	sort.Slice(result, func(i, j int) bool { return observedSortKey(result[i]) < observedSortKey(result[j]) })
	return result
}

// NUL framing preserves Git path bytes, including whitespace and quotePath's
// escaped Unicode/control characters. An incomplete record is never accepted.
func parseGitNameStatusNUL(raw []byte) ([]posemodel.ObservedPath, error) {
	return delivery.ParseGitNameStatusNUL(raw)
}

func observedSortKey(path posemodel.ObservedPath) string { return delivery.ObservedSortKey(path) }

// collectArtifactGraphInputsWithGapsIn also returns, by spec, why a part of
// its history could not be read; the empty key is every spec.
func collectArtifactGraphInputsWithGapsIn(files posemodel.Files, root string) ([]posemodel.Spec, []posemodel.ArtifactClaim, []posemodel.ChangeSet, []string, posemodel.ArtifactPolicy, map[string]string, error) {
	var op patchRead
	return op.collectArtifactGraphInputsWithGapsIn(files, root)
}

func (op *patchRead) collectArtifactGraphInputsWithGapsIn(files posemodel.Files, root string) ([]posemodel.Spec, []posemodel.ArtifactClaim, []posemodel.ChangeSet, []string, posemodel.ArtifactPolicy, map[string]string, error) {
	store := posemodel.Store{Root: root, FS: files}
	policy, err := posemodel.LoadArtifactPolicyIn(files, root)
	if err != nil {
		return nil, nil, nil, nil, policy, nil, err
	}
	claims := []posemodel.ArtifactClaim{}
	_, initialSpecsErr := files.Stat(posemodel.InstancePath(root, "specs"))
	specs, err := posemodel.Specs(store).Visit(func(full posemodel.Spec) error {
		parsed, _, err := posemodel.ParseArtifactClaims(full, policy)
		if err != nil {
			return err
		}
		claims = append(claims, parsed...)
		return nil
	})
	if err != nil {
		_, currentSpecsErr := files.Stat(posemodel.InstancePath(root, "specs"))
		// Only an initially absent catalogue is an empty input. A disappearing
		// directory after callbacks is a failed capture, never partial success.
		if !errors.Is(initialSpecsErr, os.ErrNotExist) || !errors.Is(currentSpecsErr, os.ErrNotExist) || !errors.Is(err, os.ErrNotExist) || len(claims) != 0 {
			return nil, nil, nil, nil, policy, nil, err
		}
		specs = []posemodel.Spec{}
	}
	// No object is read where this Git would fetch it into a partial clone
	// (batch review round 5, partial-origin-guard-coverage).
	if err := posemodel.RequireIndexNoLazyFetch(root, claims); err != nil {
		return nil, nil, nil, nil, posemodel.ArtifactPolicy{}, nil, err
	}
	gaps := map[string]string{}
	refsBefore, refsErr := gitOutputBoundedIn(files, root, 8*1024*1024, "show-ref", "--head", "--dereference")
	tracked, err := gitTrackedPathsIn(files, root)
	if err != nil {
		tracked = []string{}
		gaps[""] = "the tracked paths could not be read: " + err.Error()
	}
	changeSetsMap := map[string]posemodel.ChangeSet{}
	recordedSets, recordedGap := loadRecordedChangeSetsWithGapIn(files, root)
	if recordedGap != "" && gaps[""] == "" {
		gaps[""] = recordedGap
	}
	for _, recorded := range recordedSets {
		changeSetsMap[recorded.ID] = recorded
	}
	specTrailers, trailerOrder, err := allCommitsWithSpecTrailersOrderedIn(files, root)
	if err != nil && gaps[""] == "" {
		gaps[""] = "the commits carrying POSE-Spec trailers could not be read: " + err.Error()
	}
	// A shallow repository may hide commits carrying a trailer, and nothing
	// read from it can show which (LR-R3-02).
	if out, err := gitOutputBoundedIn(files, root, 4096, "rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(string(out)) != "false" {
		if gaps[""] == "" {
			gaps[""] = "the repository's history is shallow or its depth could not be read"
		}
	}
	wanted := map[string]bool{}
	for _, spec := range specs {
		wanted[spec.Slug] = len(specTrailers[spec.Slug]) > 0
	}
	// A spec whose ordered trailer commits are those of its change set in the
	// published index keeps that set's patch digest: commits are immutable, so
	// nothing of it is streamed again. Only specs with new commits are read
	// (spec pose-index-streamed-budget-follows-history; pose index and pose
	// check --no-reuse read every patch).
	// The reuse bypass is read once: a holder that starts or ends during
	// this collection cannot separate a digest from its rendering (batch
	// review round 10, N4).
	bypass := patchDigestReuseDisabled.Load()
	published, publishedErr := publishedChangeSetsChecked(files, root)
	if publishedErr != nil {
		return nil, nil, nil, nil, policy, nil, fmt.Errorf("pose: %w", publishedErr)
	}
	recorded := recordedTrailerPatches(boundTrailerRecords(files, root, published, specTrailers), specTrailers)
	// The guard is read wherever a trailer set is published: a recorded
	// digest is reused only where it is safe, and a fresh digest read where
	// it is not is published without a rendering, so no later run reuses
	// bytes a local configuration shaped (batch round 30, Origin14).
	var guardState string
	safe := false
	if len(recorded) > 0 || len(trailerOrder) > 0 {
		op.verifySources = capturePatchWitness(root)
		guardState, safe = patchReuseState(files, root)
	}
	// A published set keeps its digest and the rendering it was recorded
	// with; a show/2 set is never re-identified under a later one (ADR
	// patch-rendering-full-index). Where a fresh read could differ — a
	// promisor, attributes outside the commit — nothing is reused.
	recordedDigests, renderingOf, pendingSets := op.recordedPatchDecisions(files, root, trailerOrder, recorded, wanted, safe, bypass)
	// The path lists come first, as the sequential resolver reads them: a
	// spec whose list cannot be read fails before any of its patches is
	// streamed, so its patches never spend the allowance a later spec needs
	// (batch round 28, Round9PathFailurePatchCharge).
	trailerCommits := []string{}
	for _, spec := range specs {
		if wanted[spec.Slug] {
			trailerCommits = append(trailerCommits, specTrailers[spec.Slug]...)
		}
	}
	nameStatusOf := batchedCommitNameStatus(batchedGitOutputFor(files, root), trailerCommits)
	pathFailures := map[string]error{}
	for _, spec := range specs {
		if !wanted[spec.Slug] {
			continue
		}
		for _, sha := range specTrailers[spec.Slug] {
			if err := trailerPathListViable(files, root, sha, nameStatusOf); err != nil {
				pathFailures[spec.Slug] = err
				break
			}
		}
	}
	toRead := map[string]bool{}
	for spec, want := range wanted {
		toRead[spec] = want && recordedDigests[spec] == nil && pathFailures[spec] == nil
	}
	trailerPatchesRequested(toRead)
	patchDigests, patchFailures := trailerPatchDigests(files, root, trailerOrder, toRead)
	for spec, err := range pathFailures {
		patchFailures[spec] = err
	}
	// A pending set the shared pass leaves to the per-spec path, one
	// whose trailer a commit repeats, is rendered here on its own so its
	// origin is still settled before it resolves (batch round 35,
	// Identity19).
	for spec := range pendingSets {
		if !toRead[spec] || patchDigests[spec] != nil || patchFailures[spec] != nil {
			continue
		}
		if digest, err := trailerPatchDigestWith(files, root, trailerOrder, spec, patchShowArgs); err != nil {
			patchFailures[spec] = err
		} else {
			patchDigests[spec] = digest
		}
	}
	for spec := range pendingSets {
		if err := patchFailures[spec]; err != nil && pathFailures[spec] == nil {
			return nil, nil, nil, nil, policy, nil, fmt.Errorf("spec %s: %s patch stream failed: %w", spec, patchRenderingVersion, err)
		}
	}
	settled, unverified, mismatched := settlePendingSets(files, root, trailerOrder, pendingSets, patchDigests)
	for spec, record := range settled {
		recordedDigests[spec], renderingOf[spec] = record.digest, record.rendering
	}
	for spec, paths := range unverified {
		op.drift = append(op.drift, unverifiedBinaryEntry(spec, paths))
	}
	// A set no rendering verifies, and that holds no binary file to explain
	// it, stops the collection: it is never published under a fresh
	// identity, dropped as a gap, nor kept unverified, and the published
	// index is left as it was (batch round 34, Proof18).
	if len(mismatched) > 0 {
		var lines []string
		for spec, why := range mismatched {
			lines = append(lines, "spec "+spec+": "+why)
		}
		sort.Strings(lines)
		return nil, nil, nil, nil, policy, nil, fmt.Errorf("a published change set cannot be verified: %s; remove the attribute or configuration outside the commit that changes how Git renders it, then run again", strings.Join(lines, "; "))
	}
	for spec, digest := range recordedDigests {
		if wanted[spec] {
			patchDigests[spec] = digest
		}
	}
	revisionBatch := readIndexRevisions(batchedGitOutputFor(files, root), specTrailers)
	for _, spec := range specs {
		if len(specTrailers[spec.Slug]) > 0 {
			if err := patchFailures[spec.Slug]; err != nil {
				gaps[spec.Slug] = "its trailer change set could not be read: " + err.Error()
				continue
			}
			if set, err := resolveGitChangeSetPrefetched(files, root, spec.Slug, "", "", specTrailers[spec.Slug], patchDigests[spec.Slug], nameStatusOf, revisionBatch); err == nil {
				if version, ok := renderingOf[spec.Slug]; ok && recordedDigests[spec.Slug] != nil {
					set.DiffRendering = version
				} else if !safe {
					set.DiffRendering = ""
				}
				// A set kept unverified is never marked as read under a
				// safe guard, so every later run compares and warns again.
				if safe && knownPatchRendering(set.DiffRendering) && set.DiffRendering != patchRenderingLegacy && unverified[spec.Slug] == nil {
					set.DiffOrigin = guardedPatchOrigin
				}
				changeSetsMap[set.ID] = set
			} else {
				gaps[spec.Slug] = "its trailer change set could not be read: " + err.Error()
			}
		}
	}
	// The engine never fetches a missing object (GIT_NO_LAZY_FETCH): in a
	// partial clone, history the clone left out makes change sets unreadable,
	// and that is a stop with its remedy, not a silent gap (batch review
	// round 3 of pose-review-dispatch-materializes-sealed-gitlinks, F2).
	unread := 0
	for slug := range gaps {
		if slug != "" {
			unread++
		}
	}
	if unread > 0 && isPartialClone(files, root) {
		return nil, nil, nil, nil, policy, nil, fmt.Errorf("the repository is a partial clone and POSE never fetches a missing object: %d spec change set(s) could not be read; fetch the full history without the clone's filter (for example `git -c remote.origin.partialclonefilter= fetch --refetch origin`), or use a clone made without --filter, and run again", unread)
	}
	// Only root-bound sources can authorize a hit. Recheck their
	// fingerprint before publishing, including directory changes.
	if op.verifySources != nil {
		if e := op.verifySources(); e != nil {
			return nil, nil, nil, nil, policy, nil, e
		}
	}
	if safe {
		if after, afterSafe := patchReuseState(files, root); !afterSafe || after != guardState {
			return nil, nil, nil, nil, policy, nil, fmt.Errorf("Git inputs changed during artifact collection: the attribute sources the patch reuse relied on changed; retry the operation")
		}
	}
	refsAfter, afterErr := gitOutputBoundedIn(files, root, 8*1024*1024, "show-ref", "--head", "--dereference")
	if refsErr == nil && afterErr == nil && !bytes.Equal(refsBefore, refsAfter) {
		return nil, nil, nil, nil, policy, nil, fmt.Errorf("Git inputs changed during artifact collection: refs or HEAD moved; retry the operation")
	}
	if (refsErr != nil || afterErr != nil) && gaps[""] == "" {
		gaps[""] = "the repository refs or HEAD could not be bound to this artifact collection"
	}
	changeSets := make([]posemodel.ChangeSet, 0, len(changeSetsMap))
	for _, set := range changeSetsMap {
		changeSets = append(changeSets, set)
	}
	sort.Slice(changeSets, func(i, j int) bool { return changeSets[i].ID < changeSets[j].ID })
	return specs, claims, changeSets, tracked, policy, gaps, nil
}

// collectArtifactGraphInputs reads and writes the filesystem directly; collectArtifactGraphInputsIn takes the
// operation's files.
func collectArtifactGraphInputs(root string) ([]posemodel.Spec, []posemodel.ArtifactClaim, []posemodel.ChangeSet, []string, posemodel.ArtifactPolicy, error) {
	return collectArtifactGraphInputsIn(posemodel.NativeFiles(), root)
}

// collectArtifactGraphInputsIn drops what it could not read; a later removal,
// which must judge every change of a spec, reads the gaps instead
// (collectArtifactGraphInputsWithGapsIn, review round 2 LR-R2-03).
func collectArtifactGraphInputsIn(files posemodel.Files, root string) ([]posemodel.Spec, []posemodel.ArtifactClaim, []posemodel.ChangeSet, []string, posemodel.ArtifactPolicy, error) {
	specs, claims, sets, tracked, policy, _, err := collectArtifactGraphInputsWithGapsIn(files, root)
	return specs, claims, sets, tracked, policy, err
}

func gitTrackedPaths(root string) ([]string, error) {
	trackedRaw, err := gitOutputBounded(root, 32*1024*1024, "ls-files", "-z", "--")
	if err != nil {
		return nil, err
	}
	return parseGitTrackedPaths(trackedRaw)
}

func gitTrackedPathsIn(files posemodel.Files, root string) ([]string, error) {
	trackedRaw, err := gitOutputBoundedIn(files, root, 32*1024*1024, "ls-files", "-z", "--")
	if err != nil {
		return nil, err
	}
	return parseGitTrackedPaths(trackedRaw)
}

func parseGitTrackedPaths(trackedRaw []byte) ([]string, error) {
	return delivery.ParseGitTrackedPaths(trackedRaw)
}

func loadRecordedChangeSetsIn(files posemodel.Files, root string) []posemodel.ChangeSet {
	sets, _ := loadRecordedChangeSetsWithGapIn(files, root)
	return sets
}

func loadRecordedChangeSetsWithGapIn(files posemodel.Files, root string) ([]posemodel.ChangeSet, string) {
	return posemodel.LoadRecordedChangeSetsIn(files, root)
}

// loadRecordedChangeSets reads and writes the filesystem directly; loadRecordedChangeSetsIn takes the
// operation's files.
func loadRecordedChangeSets(root string) []posemodel.ChangeSet {
	return loadRecordedChangeSetsIn(posemodel.NativeFiles(), root)
}

func buildCurrentDeliveryGraphIn(files posemodel.Files, root string) (posemodel.DeliveryIntegrityGraph, error) {
	var op patchRead
	return op.buildCurrentDeliveryGraphIn(files, root)
}

func (op *patchRead) buildCurrentDeliveryGraphIn(files posemodel.Files, root string) (posemodel.DeliveryIntegrityGraph, error) {
	specs, claims, sets, tracked, policy, gaps, err := op.collectArtifactGraphInputsWithGapsIn(files, root)
	if err != nil {
		return posemodel.DeliveryIntegrityGraph{}, err
	}
	graph := posemodel.BuildDeliveryIntegrityWithJournalIn(files, specs, claims, sets, tracked, policy, posemodel.LoadArchivedFragmentsIn(files, root), artifactRemovalsIn(files, root, claims, sets, tracked, gaps), posemodel.LoadRelocationsIn(files, root))
	return extendCurrentDeliveryGraphIn(files, root, graph)
}

// buildCurrentDeliveryGraph reads and writes the filesystem directly; buildCurrentDeliveryGraphIn takes the
// operation's files.
func buildCurrentDeliveryGraph(root string) (posemodel.DeliveryIntegrityGraph, error) {
	return buildCurrentDeliveryGraphIn(posemodel.NativeFiles(), root)
}

func cmdArtifactCheck(root string, args []string, stdout, stderr io.Writer) int {
	var spec, from, to string
	strict, jsonOutput := true, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--spec", "--from", "--to":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose artifact-check --spec <slug> [--from rev --to rev] [--strict|--tolerant] [--json]")
			}
			i++
			switch args[i-1] {
			case "--spec":
				spec = args[i]
			case "--from":
				from = args[i]
			case "--to":
				to = args[i]
			}
		case "--strict":
			strict = true
		case "--tolerant":
			strict = false
		case "--json":
			jsonOutput = true
		default:
			return usageError(stderr, "Usage: pose artifact-check --spec <slug> [--from rev --to rev] [--strict|--tolerant] [--json]")
		}
	}
	store := posemodel.Store{Root: root}
	full, err := posemodel.Specs(store).Get(spec)
	if err != nil {
		writeContractLine(stderr, fmt.Sprintf("pose artifact-check: %v", err))
		return 1
	}
	policy, err := posemodel.LoadArtifactPolicy(root)
	if err != nil {
		writeContractLine(stderr, fmt.Sprintf("pose artifact-check: %v", err))
		return 1
	}
	claims, found, err := posemodel.ParseArtifactClaims(*full, policy)
	if err != nil || !found || len(claims) == 0 {
		fmt.Fprintf(stderr, "pose artifact-check: spec %s has no valid artifact declaration: %v\n", spec, err)
		return 1
	}
	var sets []posemodel.ChangeSet
	if from != "" || to != "" {
		set, err := resolveGitChangeSet(root, spec, from, to)
		if err != nil {
			fmt.Fprintf(stderr, "pose artifact-check: %v\n", err)
			return 1
		}
		sets = append(sets, set)
	} else {
		for _, recorded := range loadRecordedChangeSets(root) {
			if recorded.Spec == spec {
				sets = append(sets, recorded)
			}
		}
		// The published digest of the same ordered commits is resolved
		// before any patch is streamed, as the index resolves it: a set
		// whose patch cannot be read now keeps its published identity, and
		// a read that fails for any other set is reported, not skipped
		// (batch round 24 of pose-patch-rendering-full-index, N2).
		specTrailers, trailerOrder, terr := allCommitsWithSpecTrailersOrderedIn(nil, root)
		if terr != nil {
			render(stdout, stderr).Failure("pose artifact-check: the commits carrying POSE-Spec trailers could not be read: " + terr.Error())
			return 1
		}
		var recordedDigest []byte
		recordedRendering := ""
		// The guard is read once, and again before the report: a reuse its
		// state no longer backs is not reported (batch round 24, N1).
		verifySources := capturePatchWitness(root)
		guardState, guardSafe := patchReuseState(nil, root)
		// The publication is read once: the digest, its rendering and the
		// identity adopted below come from the same capture, so a
		// publication that changes between reads cannot pair a show/2
		// digest with a show/3 label (batch round 26,
		// Patch10PublicationReadParity).
		publishedSets, perr := publishedChangeSetsChecked(nil, root)
		if perr != nil {
			render(stdout, stderr).Failure("pose artifact-check: " + perr.Error())
			return 1
		}
		if len(specTrailers[spec]) > 0 {
			own := map[string][]string{spec: specTrailers[spec]}
			publishedSets = boundTrailerRecords(nil, root, publishedSets, own)
			recorded := recordedTrailerPatches(publishedSets, own)
			reuse := len(recorded) > 0 && guardSafe
			digests, renderingOf, pending := recordedPatchDecisions(nil, root, trailerOrder, recorded, map[string]bool{spec: true}, reuse, patchDigestReuseDisabled.Load())
			if len(pending) > 0 {
				fresh := map[string][]byte{}
				digest, err := trailerPatchDigestWith(nil, root, trailerOrder, spec, patchShowArgs)
				if err != nil {
					render(stdout, stderr).Failure("pose artifact-check: spec " + spec + ": its change set could not be read to verify its recorded digest: " + err.Error())
					return 1
				}
				fresh[spec] = digest
				settled, unverified, mismatched := settlePendingSets(nil, root, trailerOrder, pending, fresh)
				for s, record := range settled {
					digests[s], renderingOf[s] = record.digest, record.rendering
				}
				if paths := unverified[spec]; paths != nil {
					warnUnverifiedPatch(stderr, []string{unverifiedBinaryEntry(spec, paths)}, spec)
				}
				// The mismatch is the command's failure, not a warning no
				// one drains (batch round 34, Silent18).
				if why := mismatched[spec]; why != "" {
					render(stdout, stderr).Failure("pose artifact-check: the trailer change set of " + spec + ": " + why)
					return 1
				}
			}
			recordedDigest, recordedRendering = digests[spec], renderingOf[spec]
		}
		set, err := resolveGitChangeSetWithPatchDigest(nil, root, spec, "", "", specTrailers[spec], recordedDigest)
		if err == nil && recordedDigest != nil && recordedRendering != "" {
			set.DiffRendering = recordedRendering
		}
		if err != nil && len(specTrailers[spec]) > 0 {
			render(stdout, stderr).Failure("pose artifact-check: the trailer change set of " + spec + " could not be read: " + err.Error())
			return 1
		}
		if err == nil {
			// A recorded set with the same ordered commits, in a rendering
			// this engine knows, is that change set: its recorded identity
			// stands, as it does for index and check (batch review round 10,
			// patch-rendering N2).
			safe := guardSafe
			// The published index's trailer set of the same commits is the
			// same change set too: its identity is the one index and check
			// report, whatever the current rendering.
			// Only its identity is taken: the material digest and the rest
			// stay the ones read now from HEAD (batch round 14, N3), and it
			// is the set reported, ahead of a report-history entry of the
			// same commits (N2).
			matchedPublished := false
			// The same decision as the index's (recordedPatchDecisions): a
			// show/2 set keeps its identity and digest even where the guard
			// refuses reuse; a show/3 set the guard refuses is read fresh once and settled against its recorded digest (batch round 33, Origin17)
			// (batch round 23, R7Parity).
			// A publication that cannot be read stopped the check above, as it
			// stops index (batch round 15, patch-rendering N6).
			matchedPublished = adoptPublishedIdentity(&set, publishedSets, spec, safe)
			if matchedPublished {
				kept := []posemodel.ChangeSet{set}
				for _, existing := range sets {
					if existing.ID != set.ID && !(knownPatchRendering(existing.DiffRendering) && slices.Equal(existing.Commits, set.Commits)) {
						kept = append(kept, existing)
					}
				}
				sets = kept
			} else {
				alreadyPresent := false
				for _, existing := range sets {
					if existing.ID == set.ID || safe && knownPatchRendering(existing.DiffRendering) && slices.Equal(existing.Commits, set.Commits) {
						alreadyPresent = true
						break
					}
				}
				if !alreadyPresent {
					sets = append(sets, set)
				}
			}
		}
		if e := verifySources(); e != nil {
			render(stdout, stderr).Failure(e.Error())
			return 1
		}
		if after, afterSafe := patchReuseState(nil, root); guardSafe && (!afterSafe || after != guardState) {
			render(stdout, stderr).Failure("pose artifact-check: Git inputs changed during artifact collection: the attribute sources the patch reuse relied on changed; retry the operation")
			return 1
		}
		if len(sets) == 0 {
			fmt.Fprintf(stderr, "pose artifact-check: no commits carry POSE-Spec: %s\n", spec)
			return 1
		}
	}
	set := sets[0]
	tracked, err := gitTrackedPaths(root)
	if err != nil {
		fmt.Fprintf(stderr, "pose artifact-check: %v\n", err)
		return 1
	}
	// A later removal by another spec is read from every spec's claims and
	// change sets (spec pose-delivery-later-removal R4).
	var removals []posemodel.ArtifactRemoval
	_, allClaims, allSets, _, _, gaps, err := collectArtifactGraphInputsWithGapsIn(posemodel.NativeFiles(), root)
	if err != nil {
		render(stdout, stderr).Failure("pose artifact-check: " + err.Error())
		return 1
	}
	removals = artifactRemovals(root, allClaims, allSets, tracked, gaps, sets...)
	graph := posemodel.BuildDeliveryIntegrityWithJournalIn(posemodel.NativeFiles(), []posemodel.Spec{*full}, claims, sets, tracked, policy, posemodel.LoadArchivedFragments(root), removals, posemodel.LoadRelocationsIn(posemodel.NativeFiles(), root))
	for _, claim := range claims {
		if claim.Action == "none" {
			continue
		}
		paths := []string{claim.Path}
		if claim.Action == "renamed" {
			paths = []string{claim.OldPath, claim.NewPath}
		}
		for _, path := range paths {
			if err := posemodel.ValidateArtifactPath(root, path, false); err != nil {
				severity := policy.Severities["resolvability"]
				if severity == "" {
					severity = "warning"
				}
				graph.Findings = append(graph.Findings, posemodel.NewDeliveryIntegrityFinding("resolvability", severity, spec, path, set.ID, err.Error(), "declare an exact confined tracked file path"))
			}
		}
	}
	sort.Slice(graph.Findings, func(i, j int) bool { return graph.Findings[i].ID < graph.Findings[j].ID })
	if jsonOutput {
		_ = writeJSON(stdout, graph)
	} else {
		// The change set's provenance is what an operator needs first when
		// `observed` exceeds `claims`: which revisions were attributed, and how
		// many commits they span. Hiding it behind --json leaves the default
		// output advising "narrow the attributed change set" without saying what
		// the change set is (spec pose-diagnose-invisible-governance-failures).
		fmt.Fprintf(stdout, "artifact.spec=%s\nartifact.change_set=%s\nartifact.change_set.base=%s\nartifact.change_set.head=%s\nartifact.change_set.commits=%d\nartifact.diff_digest=%s\nartifact.claims=%d\nartifact.observed=%d\nartifact.findings=%d\n",
			spec, set.ID, set.ResolvedBase, set.ResolvedHead, len(set.Commits), set.DiffDigest, len(claims), len(set.Paths), len(graph.Findings))
		// A claim resolved through a release names a path that is no longer
		// there; say where it went, or the pass reads as magic (spec
		// pose-release-archival-attested-by-the-ledger).
		for _, a := range graph.Archivals {
			fmt.Fprintf(stdout, "artifact.archived=%s -> %s (release %s)\n", a.Pending, a.Archived, a.Version)
		}
		for _, finding := range graph.Findings {
			render(stdout, stderr).Finding(cliout.Finding{
				State: cliout.StateFromKey(finding.Severity), Code: finding.Code, Path: finding.Path,
				Message: finding.Message, Remediation: finding.Remediation,
			})
		}
	}
	if strict {
		for _, finding := range graph.Findings {
			if finding.Severity == "error" || finding.Severity == "critical" {
				if !jsonOutput {
					PrintContributorFailureHint(root, stderr, cliLocaleValue())
				}
				return 1
			}
		}
	}
	if deliveryGraph, err := buildCurrentDeliveryGraph(root); err == nil {
		if raw, err := deliveryGraph.IndexJSON(); err == nil {
			refreshDeliveryIndex(root, append(raw, '\n'), stderr)
		}
	}
	return 0
}

type artifactBackfillProposal struct {
	SchemaVersion int                                 `json:"schema_version"`
	DryRun        bool                                `json:"dry_run"`
	Specs         map[string][]posemodel.ObservedPath `json:"specs"`
	Confidence    map[string]string                   `json:"confidence"`
	Conflicts     map[string][]string                 `json:"conflicts"`
}

func cmdArtifactBackfill(root string, args []string, stdout, stderr io.Writer) int {
	apply, confirm, fromGit := false, false, false
	for _, arg := range args {
		switch arg {
		case "--from-git":
			fromGit = true
		case "--apply":
			apply = true
		case "--confirm-spec-edits":
			confirm = true
		default:
			return usageError(stderr, "Usage: pose artifact-backfill --from-git [--apply --confirm-spec-edits]")
		}
	}
	if !fromGit {
		return usageError(stderr, "Usage: pose artifact-backfill --from-git [--apply --confirm-spec-edits]")
	}
	if apply && !confirm {
		fmt.Fprintln(stderr, "pose artifact-backfill: --apply requires --confirm-spec-edits")
		return 2
	}
	store := posemodel.Store{Root: root}
	specs, err := posemodel.Specs(store).List("", "")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	proposal := artifactBackfillProposal{SchemaVersion: 1, DryRun: !apply, Specs: map[string][]posemodel.ObservedPath{}, Confidence: map[string]string{}, Conflicts: map[string][]string{}}
	pathOwners := map[string][]string{}
	for _, spec := range specs {
		set, err := resolveGitChangeSet(root, spec.Slug, "", "")
		if err != nil {
			continue
		}
		proposal.Specs[spec.Slug] = set.Paths
		for _, path := range set.Paths {
			value := path.Path
			if path.Action == "renamed" {
				value = path.NewPath
			}
			pathOwners[value] = appendUniqueArtifactString(pathOwners[value], spec.Slug)
		}
	}
	for path, owners := range pathOwners {
		if len(owners) > 1 {
			sort.Strings(owners)
			proposal.Conflicts[path] = owners
		}
	}
	for slug, paths := range proposal.Specs {
		proposal.Confidence[slug] = "high"
		for _, observed := range paths {
			if len(proposal.Conflicts[firstObservedCLIPath(observed)]) > 0 {
				proposal.Confidence[slug] = "ambiguous"
				break
			}
		}
	}
	if !apply {
		return writeJSON(stdout, proposal)
	}
	for slug, paths := range proposal.Specs {
		full, err := posemodel.Specs(store).Get(slug)
		if err != nil {
			return 1
		}
		_, found, parseErr := posemodel.ParseArtifactClaims(*full, posemodel.ArtifactPolicy{})
		if parseErr != nil || found {
			continue
		}
		lines := []string{"\n### Artifacts"}
		for _, observed := range paths {
			value := observed.Path
			if observed.Action == "renamed" {
				value = observed.OldPath + " -> " + observed.NewPath
			}
			if len(proposal.Conflicts[firstObservedCLIPath(observed)]) == 0 {
				lines = append(lines, "- "+observed.Action+": "+value)
			}
		}
		if len(lines) == 1 {
			continue
		}
		// A spec is the lifecycle record: the backfill takes its lifecycle
		// lock and publishes over the bytes it read, so it never reverts a
		// transition or an edit made meanwhile (spec
		// pose-writer-coordination-and-atomic-publication R2/R3).
		unlock, err := posemodel.LockSpecLifecycle(root, slug, "artifact-backfill")
		if err != nil {
			render(io.Discard, stderr).Failure("pose artifact-backfill: " + err.Error())
			return 1
		}
		raw, err := os.ReadFile(full.Path)
		if err != nil {
			unlock()
			return 1
		}
		text := string(raw)
		marker := "\n## 4. Tasks"
		if !strings.Contains(text, marker) {
			unlock()
			continue
		}
		text = strings.Replace(text, marker, strings.Join(lines, "\n")+"\n"+marker, 1)
		err = posemodel.PublishFile(full.Path, []byte(text), 0o644, posemodel.PublishAuthoritative, posemodel.ExpectBytes(raw, true))
		unlock()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	proposal.DryRun = false
	return writeJSON(stdout, proposal)
}

func firstObservedCLIPath(path posemodel.ObservedPath) string {
	if path.Action == "renamed" {
		return path.NewPath
	}
	return path.Path
}

func appendUniqueArtifactString(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// removalCommitRE is a commit as change sets must name it: a full object
// name, never a revision expression or anything Git could read as an option
// (review round 1, LR-R1-11).
// diffStatusRE is a status of git diff-tree --name-status: a letter, and a
// score for a rename or a copy (LR-R3-04).
var diffStatusRE = regexp.MustCompile(`^([ADMTUX]|[RC][0-9]{1,3})$`)

var removalCommitRE = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// removalHistory reads the Git facts a later removal is judged on, with every
// path literal (never a pathspec, LR-R1-08) and every commit an immutable
// object name; each answer is kept, and an error is an error, never a
// negative answer (LR-R1-04, LR-R1-09).
type removalHistory struct {
	root    string
	files   posemodel.Files
	shallow map[string]bool
	entries map[string]string
	parents map[string][]string
	renames map[string]map[string]bool
	ancest  map[string]bool
}

// command runs Git on raw object history: replace refs and grafts do not
// change what a removal is judged on (LR-R2-06).
func (h *removalHistory) command(args ...string) *exec.Cmd {
	return posemodel.RawHistoryGit(h.root, append([]string{"--literal-pathspecs"}, args...)...)
}

func (h *removalHistory) git(limit int, args ...string) ([]byte, error) {
	if h.files != nil {
		return gitOutputBoundedIn(h.files, h.root, limit, append([]string{"--literal-pathspecs"}, args...)...)
	}
	cmd := h.command(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &stdout, limit: limit}
	cmd.Stderr = &limitedBuffer{buf: &stderr, limit: 64 * 1024}
	if err := core.SystemProcesses().Run(cmd); err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// entry is the tree entry of path at commit — mode, type and object — or ""
// when the path is absent there.
func (h *removalHistory) entry(commit, path string) (string, error) {
	key := commit + "\x00" + path
	if v, ok := h.entries[key]; ok {
		return v, nil
	}
	out, err := h.git(64*1024, "ls-tree", "-z", "--full-tree", commit, "--", path)
	if err != nil {
		return "", err
	}
	v := ""
	for _, rec := range strings.Split(string(out), "\x00") {
		if meta, name, ok := strings.Cut(rec, "\t"); ok && name == path {
			v = meta
		}
	}
	h.entries[key] = v
	return v, nil
}

// parentsOf reads a commit's parents from the commit object itself; a commit
// at a shallow boundary, whose parents the repository does not hold, is an
// error, never a root (LR-R2-02).
func (h *removalHistory) parentsOf(commit string) ([]string, error) {
	if v, ok := h.parents[commit]; ok {
		return v, nil
	}
	if h.shallow == nil {
		h.shallow = map[string]bool{}
		out, err := h.git(4*1024, "rev-parse", "--git-path", "shallow")
		if err != nil {
			return nil, err
		}
		path := strings.TrimSpace(string(out))
		if !filepath.IsAbs(path) {
			path = filepath.Join(h.root, path)
		}
		raw, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		for _, line := range strings.Fields(string(raw)) {
			h.shallow[line] = true
		}
	}
	if h.shallow[commit] {
		return nil, fmt.Errorf("the history is shallow at %s", commit)
	}
	kind, err := h.git(64, "cat-file", "-t", commit)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(kind)) != "commit" {
		return nil, fmt.Errorf("%s is a %s, not a commit", commit, strings.TrimSpace(string(kind)))
	}
	out, err := h.git(1024*1024, "cat-file", "commit", commit)
	if err != nil {
		return nil, err
	}
	header, _, _ := strings.Cut(string(out), "\n\n")
	parents := []string{}
	for _, line := range strings.Split(header, "\n") {
		if parent, ok := strings.CutPrefix(line, "parent "); ok {
			parents = append(parents, parent)
		}
	}
	h.parents[commit] = parents
	return parents, nil
}

// renamedAway reports whether commit, against parent, renames path away.
func (h *removalHistory) renamedAway(parent, commit, path string) (bool, error) {
	key := parent + "\x00" + commit
	if set, ok := h.renames[key]; ok {
		return set[path], nil
	}
	out, err := h.git(8*1024*1024, "diff-tree", "-r", "-M", "-z", "--name-status", "--no-commit-id", parent, commit)
	if err != nil {
		return false, err
	}
	set, err := renamedAwayPaths(out)
	if err != nil {
		return false, err
	}
	h.renames[key] = set
	return set[path], nil
}

// renamedAwayPaths reads the sources of the renames in a git diff-tree -z
// --name-status stream.
func renamedAwayPaths(out []byte) (map[string]bool, error) {
	// Records are a status and its paths: two for a rename or a copy, one
	// otherwise; a path is never read as a status (LR-R2-01).
	set := map[string]bool{}
	if len(out) > 0 && out[len(out)-1] != 0 {
		return nil, errors.New("git diff-tree: unterminated output")
	}
	fields := strings.Split(string(out), "\x00")
	fields = fields[:len(fields)-1]
	for i := 0; i < len(fields); {
		status := fields[i]
		arity := 1
		if diffStatusRE.MatchString(status) && (status[0] == 'R' || status[0] == 'C') {
			arity = 2
		}
		if !diffStatusRE.MatchString(status) || i+arity >= len(fields) {
			return nil, fmt.Errorf("git diff-tree: malformed record %q", status)
		}
		for _, path := range fields[i+1 : i+1+arity] {
			if path == "" {
				return nil, fmt.Errorf("git diff-tree: record %q without a path", status)
			}
		}
		if status[0] == 'R' {
			set[fields[i+1]] = true
		}
		i += 1 + arity
	}
	return set, nil
}

// ancestor reports whether a is an ancestor of b; Git's exit 1 is "no", any
// other failure an error (LR-R1-04).
func (h *removalHistory) ancestor(a, b string) (bool, error) {
	key := a + "\x00" + b
	if v, ok := h.ancest[key]; ok {
		return v, nil
	}
	cmd := h.command("merge-base", "--is-ancestor", a, b)
	var stderr bytes.Buffer
	cmd.Stderr = &limitedBuffer{buf: &stderr, limit: 64 * 1024}
	err := core.SystemProcesses().Run(cmd)
	var exit *exec.ExitError
	switch {
	case err == nil:
		h.ancest[key] = true
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		h.ancest[key] = false
	default:
		return false, fmt.Errorf("git merge-base --is-ancestor: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	return h.ancest[key], nil
}

// touches reports whether commit changes path's entry against any of its
// parents — a root commit against nothing — so a creation, a modification, a
// type change, a deletion, a rename and a merge that changes it all count
// (LR-R1-02, LR-R1-03).
func (h *removalHistory) touches(commit, path string) (bool, error) {
	here, err := h.entry(commit, path)
	if err != nil {
		return false, err
	}
	parents, err := h.parentsOf(commit)
	if err != nil {
		return false, err
	}
	if len(parents) == 0 {
		return here != "", nil
	}
	for _, parent := range parents {
		there, err := h.entry(parent, path)
		if err != nil {
			return false, err
		}
		if there != here {
			return true, nil
		}
	}
	return false, nil
}

// deletes reports whether commit removes path: absent there, present in a
// parent that does not rename it away (a rename is not a removal, LR-R1-07).
func (h *removalHistory) deletes(commit, path string) (bool, error) {
	here, err := h.entry(commit, path)
	if err != nil || here != "" {
		return false, err
	}
	parents, err := h.parentsOf(commit)
	if err != nil {
		return false, err
	}
	for _, parent := range parents {
		there, err := h.entry(parent, path)
		if err != nil {
			return false, err
		}
		if there == "" {
			continue
		}
		renamed, err := h.renamedAway(parent, commit, path)
		if err != nil {
			return false, err
		}
		if !renamed {
			return true, nil
		}
	}
	return false, nil
}

// artifactRemovals reads from Git what a later removal needs to satisfy the
// existence of a declared artifact (spec pose-delivery-later-removal R1–R4).
// For each path a spec declares removed that is absent at the head: the
// commits of that spec's change sets that delete it, and, for each other spec
// that declares the path created or modified, a deletion that every commit of
// that spec touching the path is an ancestor of. Commits are gathered from all
// of a spec's change sets and judged by ancestry, never by the order the sets
// come in (LR-R1-01, LR-R1-06); a commit that is not an immutable object name,
// or history Git cannot read, refuses with its cause. overrides replaces the
// change sets of a spec, as an explicit artifact-check range does (LR-R1-05,
// LR-R2-04); gaps says, by spec (the empty key for every spec), which history
// the collection could not read, and refuses those specs (LR-R2-03).
func artifactRemovals(root string, claims []posemodel.ArtifactClaim, sets []posemodel.ChangeSet, tracked []string, gaps map[string]string, overrides ...posemodel.ChangeSet) []posemodel.ArtifactRemoval {
	return artifactRemovalsIn(nil, root, claims, sets, tracked, gaps, overrides...)
}

func artifactRemovalsIn(files posemodel.Files, root string, claims []posemodel.ArtifactClaim, sets []posemodel.ChangeSet, tracked []string, gaps map[string]string, overrides ...posemodel.ChangeSet) []posemodel.ArtifactRemoval {
	present := map[string]bool{}
	for _, path := range tracked {
		present[filepath.ToSlash(path)] = true
	}
	replaced := map[string]bool{}
	for _, set := range overrides {
		replaced[set.Spec] = true
	}
	commitsOf := map[string][]string{}
	invalid := map[string]string{}
	seen := map[string]bool{}
	judged := append([]posemodel.ChangeSet{}, overrides...)
	for _, set := range sets {
		if !replaced[set.Spec] {
			judged = append(judged, set)
		}
	}
	for spec, why := range gaps {
		if spec != "" && !replaced[spec] {
			invalid[spec] = why
		}
	}
	for _, set := range judged {
		for _, commit := range set.Commits {
			if !removalCommitRE.MatchString(commit) {
				invalid[set.Spec] = "its change set names " + strconv.Quote(commit) + ", which is not an immutable commit"
				continue
			}
			if !seen[set.Spec+"\x00"+commit] {
				seen[set.Spec+"\x00"+commit] = true
				commitsOf[set.Spec] = append(commitsOf[set.Spec], commit)
			}
		}
	}
	for spec := range commitsOf {
		sort.Strings(commitsOf[spec])
	}
	h := &removalHistory{root: root, files: files, entries: map[string]string{}, parents: map[string][]string{}, renames: map[string]map[string]bool{}, ancest: map[string]bool{}}
	var removals []posemodel.ArtifactRemoval
	for _, removed := range claims {
		if removed.Action != "removed" || present[removed.Path] {
			continue
		}
		r := posemodel.ArtifactRemoval{Spec: removed.Spec, Path: removed.Path, Supersedes: map[string]string{}, Refusals: map[string]string{}}
		var deletions []string
		var unreadable error
		if why := gaps[""]; why != "" {
			unreadable = errors.New(why)
		} else if why := invalid[removed.Spec]; why != "" {
			unreadable = errors.New("spec " + removed.Spec + ": " + why)
		}
		for _, commit := range commitsOf[removed.Spec] {
			if unreadable != nil {
				break
			}
			deleted, err := h.deletes(commit, removed.Path)
			if err != nil {
				unreadable = err
			} else if deleted {
				deletions = append(deletions, commit)
			}
		}
		if len(deletions) > 0 {
			r.Commit = deletions[0]
		}
		for _, declared := range claims {
			if declared.Path != removed.Path || declared.Spec == removed.Spec || (declared.Action != "created" && declared.Action != "modified") {
				continue
			}
			if unreadable != nil {
				r.Refusals[declared.Spec] = "the history could not be read: " + unreadable.Error()
				continue
			}
			if len(deletions) == 0 {
				continue
			}
			if why := invalid[declared.Spec]; why != "" {
				r.Refusals[declared.Spec] = why
				continue
			}
			via, why := precedingDeletion(h, commitsOf[declared.Spec], declared.Path, deletions)
			if via != "" {
				r.Supersedes[declared.Spec] = via
			} else {
				r.Refusals[declared.Spec] = why
			}
		}
		if len(r.Supersedes) == 0 {
			r.Supersedes = nil
		}
		if len(r.Refusals) == 0 {
			r.Refusals = nil
		}
		removals = append(removals, r)
	}
	return removals
}

// precedingDeletion is the first of deletions that every commit of commits
// touching path is an ancestor of, or why none is.
func precedingDeletion(h *removalHistory, commits []string, path string, deletions []string) (string, string) {
	var touched []string
	for _, commit := range commits {
		ok, err := h.touches(commit, path)
		if err != nil {
			return "", "the history could not be read: " + err.Error()
		}
		if ok {
			touched = append(touched, commit)
		}
	}
	if len(touched) == 0 {
		return "", "this spec's change to it is not in its attributed change set"
	}
	for _, deletion := range deletions {
		all := true
		for _, commit := range touched {
			if commit == deletion {
				all = false
				break
			}
			ok, err := h.ancestor(commit, deletion)
			if err != nil {
				return "", "the history could not be read: " + err.Error()
			}
			if !ok {
				all = false
				break
			}
		}
		if all {
			return deletion, ""
		}
	}
	return "", "this spec's change to it does not precede the removal"
}

// materialSetDigestAt reads the head tree entries of every path a change set
// names, and the validation matrix, and digests them (ADR
// validation-evidence-binds-to-validated-material). Empty when the tree cannot
// be read or the checkout is shallow: the set then carries the unreadable
// marker and evidence is refused for it.
func materialSetDigestAt(gitOutput func(int, ...string) ([]byte, error), root, head string, in posemodel.MaterialInputs) string {
	return materialSetDigestFromBatch(gitOutput, root, head, in, nil)
}
func materialSetDigestFromBatch(gitOutput func(int, ...string) ([]byte, error), root, head string, in posemodel.MaterialInputs, batch *indexRevisionBatch) string {
	unreadable := posemodel.MaterialDigestUnreadable
	if shallow, err := repositoryIsShallow(gitOutput, root); err != nil || shallow {
		return unreadable
	}
	names := in.Names
	if batch != nil && batch.tree != nil && head == "HEAD" {
		for _, name := range names {
			if strings.ContainsAny(name, "\n\x00") {
				return unreadable
			}
		}
		return posemodel.MaterialSetDigestIn(posemodel.InstanceLayoutVersion(root), in, batch.tree)
	}
	tree := map[string]posemodel.TreeEntry{}
	for start := 0; start < len(names); start += 256 {
		end := min(start+256, len(names))
		args := []string{"ls-tree", "-z", head, "--"}
		for _, name := range names[start:end] {
			if strings.ContainsAny(name, "\n\x00") {
				return unreadable
			}
			args = append(args, ":(literal)"+name)
		}
		out, err := gitOutput(8*1024*1024, args...)
		if err != nil {
			return unreadable
		}
		for _, record := range strings.Split(string(out), "\x00") {
			if record == "" {
				continue
			}
			meta, name, ok := strings.Cut(record, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 {
				return unreadable
			}
			tree[name] = posemodel.TreeEntry{Mode: fields[0], Blob: fields[2]}
		}
	}
	return posemodel.MaterialSetDigestIn(posemodel.InstanceLayoutVersion(root), in, tree)
}

var (
	shallowMu    sync.Mutex
	shallowCache = map[string]shallowEntry{}
)

type shallowEntry struct {
	shallow bool
	marker  string
}

// shallowMarker identifies the state of the shallow file of a plain checkout, so
// a cached answer is dropped when the checkout is unshallowed or becomes shallow.
// It is empty for a checkout whose .git is not a directory (a linked worktree):
// that one is asked every time.
func shallowMarker(root string) string {
	dir := filepath.Join(root, ".git")
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	info, err := os.Stat(filepath.Join(dir, "shallow"))
	if err != nil {
		return "none"
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
}

// repositoryIsShallow reports whether the checkout lacks history. A shallow
// checkout cannot establish that the head tree and the attributed commits
// describe the same material, so it never binds evidence. The answer is reused
// per root only while the checkout's shallow file is unchanged.
func repositoryIsShallow(gitOutput func(int, ...string) ([]byte, error), root string) (bool, error) {
	marker := shallowMarker(root)
	shallowMu.Lock()
	defer shallowMu.Unlock()
	if entry, ok := shallowCache[root]; ok && marker != "" && entry.marker == marker {
		return entry.shallow, nil
	}
	out, err := gitOutput(64, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	value := strings.TrimSpace(string(out)) != "false"
	if marker != "" {
		shallowCache[root] = shallowEntry{shallow: value, marker: marker}
	}
	return value, nil
}

// recordedPatch is a published trailer set's digest and its rendering.
type recordedPatch struct {
	unproven  bool
	digest    []byte
	rendering string
}

// recordedTrailerPatches returns, per spec, the digest and rendering of its
// trailer change set in the published index when that set names exactly the
// spec's current ordered trailer commits and was rendered a known way,
// whatever the reuse bypass says.
func recordedTrailerPatches(recorded []posemodel.ChangeSet, specTrailers map[string][]string) map[string]recordedPatch {
	out := map[string]recordedPatch{}
	for _, set := range recorded {
		commits := specTrailers[set.Spec]
		if set.Selector != "trailers:"+set.Spec || len(commits) == 0 || len(set.Commits) != len(commits) {
			continue
		}
		same := true
		for i := range commits {
			if commits[i] != set.Commits[i] {
				same = false
				break
			}
		}
		// A digest rendered an unknown way, or by an engine that did not say
		// how, is computed again (ISB-2).
		if !knownPatchRendering(set.DiffRendering) {
			continue
		}
		// Both this and adoptPublishedIdentity take the same record:
		// the first valid show/2 one, else the first valid one (batch round
		// 27, N11RecordSelection; round 28, N1201).
		raw, ok := recordedDiffDigest(set)
		if !same || !ok || !changeSetIdentityHolds(set, raw) {
			continue
		}
		if prior, taken := out[set.Spec]; taken && !(prior.rendering != patchRenderingLegacy && set.DiffRendering == patchRenderingLegacy) {
			continue
		}
		out[set.Spec] = recordedPatch{digest: raw, rendering: set.DiffRendering, unproven: set.DiffRendering != patchRenderingLegacy && set.DiffOrigin != guardedPatchOrigin}
	}
	return out
}

// publishedChangeSetsIn reads the change sets of the published delivery graph
// through the operation's files, so the reuse is one of the operation's
// recorded inputs; an absent or unreadable graph reuses nothing.
func publishedChangeSetsIn(files posemodel.Files, root string) []posemodel.ChangeSet {
	if patchDigestReuseDisabled.Load() {
		return nil
	}
	return publishedChangeSetsUnconditionalIn(files, root)
}

// publishedChangeSetsUnconditionalIn is publishedChangeSetsIn whatever the
// reuse bypass says: --no-reuse still keeps the identity of show/2 sets.
func publishedChangeSetsUnconditionalIn(files posemodel.Files, root string) []posemodel.ChangeSet {
	sets, _ := publishedChangeSetsChecked(files, root)
	return sets
}

// publishedChangeSetsChecked reads the published change sets, and tells a
// legacy index without a descriptor (no publication: nothing to keep) from a
// publication that exists and cannot be read. The second is an error: taken
// for an empty publication, it re-identified every show/2 set under show/3
// (batch round 14 of pose-patch-rendering-full-index, N1).
func publishedChangeSetsChecked(files posemodel.Files, root string) ([]posemodel.ChangeSet, error) {
	// Read through the generation-checked index API: an edited alias or one
	// an interrupted publication left is never a source of digests (batch
	// review F1).
	raw, err := posemodel.ReadPublishedIndexFileIn(files, root, "delivery-integrity.json")
	if errors.Is(err, posemodel.ErrIndexGenerationUnavailable) {
		// A descriptor HEAD tracks was published: missing from the worktree,
		// it is a publication that cannot be read, not none (batch round 15
		// of pose-patch-rendering-full-index, N2).
		// Named in root's layout, not the working directory's.
		descriptor := posemodel.InstanceRel(root, "indexes/generation.json")
		// Absence is established, not inferred from a failed probe: a read
		// budget or Git I/O failure is not evidence that nothing was
		// published (batch round 24, N3).
		tracked, perr := descriptorTrackedAtHead(files, root, descriptor)
		if perr != nil {
			return nil, fmt.Errorf("whether the index descriptor %s was published cannot be established (%v), so the identity of the change sets is unknown; run again", descriptor, perr)
		}
		if tracked {
			return nil, fmt.Errorf("the published index descriptor %s is tracked at HEAD and cannot be read (%v); restore it from Git (git restore -- %s) and run again", descriptor, err, posemodel.InstanceRel(root, "indexes"))
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the published index cannot be read, so the identity of its change sets is unknown (%v); restore the published index from Git (git restore -- %s) and run again", err, posemodel.InstanceRel(root, "indexes"))
	}
	var graph posemodel.DeliveryIntegrityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		return nil, fmt.Errorf("the published delivery index is not valid JSON (%v); restore the published index from Git and run again", err)
	}
	return graph.ChangeSets, nil
}

// descriptorTrackedAtHead reports whether HEAD tracks path. It answers false
// only on confirmed absence: ls-tree listed nothing, the root is in no
// repository, or HEAD is unborn (its branch names no commit); any other
// failure is returned.
func descriptorTrackedAtHead(files posemodel.Files, root, path string) (bool, error) {
	out, err := gitOutputBoundedIn(files, root, 64*1024, "ls-tree", "--name-only", "HEAD", "--", path)
	if err == nil {
		return strings.TrimSpace(string(out)) != "", nil
	}
	// Outside a repository nothing was published through Git.
	if strings.Contains(err.Error(), "not a git repository") {
		return false, nil
	}
	ref, rerr := gitOutputBoundedIn(files, root, 4096, "symbolic-ref", "-q", "HEAD")
	if rerr != nil {
		return false, err
	}
	name := strings.TrimSpace(string(ref))
	refs, ferr := gitOutputBoundedIn(files, root, 4096, "for-each-ref", "--format=%(objectname)", name)
	if ferr == nil && name != "" && strings.TrimSpace(string(refs)) == "" {
		return false, nil // unborn HEAD: nothing was published
	}
	return false, err
}

// patchRenderingConfig pins every option that changes how git show renders a
// patch to Git's default, so a patch digest depends on the commits alone and
// a digest recorded under one configuration can be reused under another
// (spec pose-index-streamed-budget-follows-history, batch review F2).
var patchRenderingConfig = []string{
	"-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false", "-c", "diff.relative=false",
	"-c", "diff.srcPrefix=a/", "-c", "diff.dstPrefix=b/", "-c", "diff.algorithm=myers",
	"-c", "diff.indentHeuristic=true", "-c", "diff.suppressBlankEmpty=false", "-c", "diff.context=3",
	"-c", "diff.interHunkContext=0", "-c", "core.quotePath=true",
	"-c", "diff.renames=true", "-c", "diff.renameLimit=1000", "-c", "color.diff=false", "-c", "diff.colorMoved=no",
	"-c", "diff.statNameWidth=0",
	// Git's defaults again, for what a configuration can still change: the
	// root commit's patch, the abbreviation of index lines, the path order
	// and how gitlinks render (batch review round 3, ISB-1).
	"-c", "log.showRoot=true", "-c", "diff.orderFile=" + os.DevNull,
	"-c", "diff.ignoreSubmodules=none", "-c", "diff.submodule=short",
	// A binary patch is deflated at the level core.compression or
	// core.loosecompression sets; Git's default is the fastest level, which
	// a command-line core.loosecompression restores over either (batch
	// round 31, Compression15).
	"-c", "core.loosecompression=1",
}

// patchRenderingVersion names patchShowArgs: a published digest is reused
// only when it was rendered a known way, and a change to the arguments takes
// a new version (batch review round 3, ISB-2). show/3 writes full object
// names in index lines (--full-index): show/2's core.abbrev=auto grows the
// abbreviation with the repository, so the same commit rendered differently
// over time (ADR patch-rendering-full-index). show/4 leaves out --binary: a
// binary change is its two full blob names, not its compressed content, whose
// bytes depend on the machine's compression library (ADR
// binary-patches-named-by-blob). A patch of text alone has the same bytes in
// show/3 and show/4.
const patchRenderingVersion = "show/4"

// patchRenderingCompressed is the rendering of digests published before
// show/4; a set recorded with it keeps it, and is never re-identified.
const patchRenderingCompressed = "show/3"

// patchRenderingLegacy is the rendering of digests published before show/3;
// they are kept as recorded, never rendered again by ordinary reuse.
const patchRenderingLegacy = "show/2"

// patchShowArgs is git show of a patch under the current rendering.
func patchShowArgs(rest ...string) []string {
	return patchShowArgsFor(patchRenderingVersion, rest...)
}

// patchShowArgsFor is git show of a patch under rendering version.
func patchShowArgsFor(version string, rest ...string) []string {
	args := append([]string{}, patchRenderingConfig...)
	show := []string{"show"}
	if version != patchRenderingVersion {
		show = append(show, "--binary")
	} else {
		show = append(show, "--patch")
	}
	show = append(show, "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--submodule=short")
	if version == patchRenderingLegacy {
		args = append(args, "-c", "core.abbrev=auto")
	} else {
		show = append(show, "--full-index")
	}
	args = append(args, show...)
	return append(args, rest...)
}

// knownPatchRendering reports a rendering this engine can reuse and verify.
func knownPatchRendering(version string) bool {
	return version == patchRenderingVersion || version == patchRenderingCompressed || version == patchRenderingLegacy
}

// isPartialClone reports a clone with a promisor remote, whose objects may be
// missing until fetched.
func isPartialClone(_ posemodel.Files, root string) bool {
	return posemodel.RepositoryIsPartialClone(root)
}

// diffRenderingOf is the rendering a change set's digest was computed with:
// a trailer set's digest is the patch stream of patchShowArgs.
func diffRenderingOf(trailerCommits []string) string {
	if len(trailerCommits) > 0 {
		return patchRenderingVersion
	}
	return ""
}

// preBaselinePathsOf returns the observed paths that only commits at or
// before the artifact policy's history baseline changed; nil without a
// baseline (ADR history-attribution-baseline, R1).
func preBaselinePathsOf(files posemodel.Files, root string, gitOutput func(int, ...string) ([]byte, error), commits []string, perCommit [][]posemodel.ObservedPath, merged []posemodel.ObservedPath) []string {
	policy, err := posemodel.LoadArtifactPolicyIn(posemodel.FilesOrNative(files), root)
	if err != nil || policy.HistoryBaseline == "" {
		return nil
	}
	after := map[string]bool{}
	ancestors := baselineAncestorsOf(root, policy.HistoryBaseline, gitOutput)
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

// fullCommitID is a commit named by its full object id.
var fullCommitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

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
func baselineAncestorsOf(root, baseline string, gitOutput func(int, ...string) ([]byte, error)) map[string]bool {
	if !fullCommitID.MatchString(baseline) {
		return nil
	}
	key := filepath.Clean(root) + "\x00" + baseline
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
	for _, sha := range splitNonEmpty(string(raw), "\n") {
		set[sha] = true
	}
	if !set[baseline] {
		return nil
	}
	baselineAncestors.sets[key] = set
	return set
}

// patchReuseIsSafe reports that a digest recorded for a commit list still
// equals a fresh patch read: no promisor configuration (a historical blob
// could be missing), no shallow boundary, and no attributes outside the
// commit — git show reads the worktree's .gitattributes (ignored ones too),
// info/attributes, core.attributesFile or its default user file, and the
// system file for every commit it renders. False when that cannot be
// established (batch review rounds 8 and 9).
func patchReuseIsSafe(files posemodel.Files, root string) bool {
	_, safe := patchReuseState(files, root)
	return safe
}

// patchReuseState is patchReuseIsSafe with a fingerprint of the state it
// read: the matching configuration and, for every attribute file it
// consulted and the directory holding it, whether it exists, its size, mode
// and modification time. A directory's time moves when an entry is created
// or removed in it, so two equal fingerprints taken at an operation's start
// and end bind the guard to the operation, not to one instant (batch round 24
// of pose-patch-rendering-full-index, N1).
func patchReuseState(files posemodel.Files, root string) (string, bool) {
	files = posemodel.FilesOrNative(files)
	var print strings.Builder
	// Any Git variable of the environment outside a short list that cannot
	// change what git show renders turns reuse off: rounds 10 to 14 found
	// one such variable after another (GIT_ATTR_SOURCE, GIT_CONFIG,
	// GIT_DIFF_OPTS, GIT_LITERAL_PATHSPECS, a malformed GIT_ATTR_NOSYSTEM),
	// so the class is closed instead of the instances (batch round 14).
	if _, set := renderingGitEnv(); set {
		return print.String(), false
	}
	// An attribute source chosen by the environment replaces the worktree's
	// for every rendering (batch review round 10, N5).
	if os.Getenv("GIT_ATTR_SOURCE") != "" {
		return print.String(), false
	}
	// GIT_CONFIG makes git config read another file than every other Git
	// command reads (batch review round 11, config-selector-mismatch).
	// Set at all, even empty, it selects a file (round 12, N2); and
	// GIT_DIFF_OPTS changes the context lines git show prints (round 12, N3).
	if _, set := os.LookupEnv("GIT_CONFIG"); set {
		return print.String(), false
	}
	if _, set := os.LookupEnv("GIT_DIFF_OPTS"); set {
		return print.String(), false
	}
	// A diff driver's own settings (diff.<driver>.binary, .xfuncname,
	// .wordregex, …) apply even without an attribute for the driver named
	// default, and --no-ext-diff and --no-textconv do not reach them: any
	// three-part diff key turns reuse off (batch round 15: diff.default.binary
	// changed a show/3 digest the guard did not see).
	cfg, err := gitOutputBoundedIn(files, root, 1<<20, "config", "--get-regexp", `^(extensions\.partialclone|remote\..*\.partialclonefilter|remote\..*\.promisor|core\.attributesfile|diff\..+\..+)$`)
	print.WriteString("config\x00")
	print.Write(cfg)
	// git config exits 1 when no key matches: that is the answer "none".
	if err != nil && !gitExitedOne(err) {
		return print.String(), false
	}
	for _, line := range strings.Split(string(cfg), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 1 {
			continue
		}
		// A promisor set to any value but a false one is a promisor (Git
		// reads yes, on, 1 and true alike).
		if strings.HasSuffix(fields[0], ".promisor") && len(fields) == 2 {
			switch strings.ToLower(fields[1]) {
			case "false", "no", "off", "0":
				continue
			}
		}
		return print.String(), false
	}
	// The depth is read through the operation, as the rest of the
	// collection reads it (batch review round 11, shallow-memo-mismatch).
	if depth, err := gitOutputBoundedIn(files, root, 4096, "rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(string(depth)) != "false" {
		return print.String(), false
	}
	// An external attribute source already rules out reuse. Avoid listing
	// the worktree and resolving the repository and system sources in that case.
	var global string
	// The user file Git reads when core.attributesFile is unset, and the
	// system file (unless GIT_ATTR_NOSYSTEM).
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		global = filepath.Join(xdg, "git", "attributes")
	} else if home, err := os.UserHomeDir(); err == nil {
		global = filepath.Join(home, ".config", "git", "attributes")
	} else {
		return print.String(), false
	}
	if rel, err := filepath.Rel(root, global); err != nil || !filepath.IsLocal(rel) || rel == "." {
		return print.String(), false
	}
	// Every .gitattributes in the worktree, tracked, untracked or ignored.
	out, err := gitOutputBoundedIn(files, root, 1<<20, "ls-files", "-z", "--cached", "--others", "--", ":(glob)**/.gitattributes")
	if err != nil || len(out) != 0 {
		return print.String(), false
	}
	path, err := gitOutputBoundedIn(files, root, 4096, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		return print.String(), false
	}
	candidates := []string{strings.TrimSpace(string(path)), global}
	// Read as Git reads a boolean variable: 0, false, no and off are false
	// (batch review round 11, system-attribute-boolean).
	if !gitEnvTrue(os.Getenv("GIT_ATTR_NOSYSTEM")) {
		if sys, err := gitOutputBoundedIn(files, root, 4096, "var", "GIT_ATTR_SYSTEM"); err == nil && strings.TrimSpace(string(sys)) != "" {
			candidates = append(candidates, strings.TrimSpace(string(sys)))
		} else {
			candidates = append(candidates, "/etc/gitattributes")
		}
	}
	for _, candidate := range candidates {
		// A linked worktree's common info directory may be outside
		// this operation. Two negative host stats never bind that source.
		rel, err := filepath.Rel(root, candidate)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return print.String(), false
		}
		// Walk from the root without following a link into an unobserved
		// directory. Fingerprint the nearest existing ancestor of a missing file.
		path := root
		parts := strings.Split(rel, string(filepath.Separator))
		for i, part := range parts {
			path = filepath.Join(path, part)
			info, err := files.Lstat(path)
			if errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(&print, "\x00%s absent", path)
				break
			}
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return print.String(), false
			}
			if i == len(parts)-1 {
				if !info.Mode().IsRegular() || info.Size() != 0 {
					return print.String(), false
				}
			} else if !info.IsDir() {
				return print.String(), false
			}
			fmt.Fprintf(&print, "\x00%s %d %v %d", path, info.Size(), info.Mode(), info.ModTime().UnixNano())
		}
	}
	return print.String(), true
}

// localRepositoryShallow is repositoryIsShallow through files; a depth that
// cannot be read counts as shallow.
func localRepositoryShallow(files posemodel.Files, root string) bool {
	shallow, err := repositoryIsShallow(func(limit int, args ...string) ([]byte, error) {
		return gitOutputBoundedIn(files, root, limit, args...)
	}, root)
	return err != nil || shallow
}

// gitExitedOne reports a Git command that exited with status 1.
func gitExitedOne(err error) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode() == 1
	}
	return strings.Contains(err.Error(), "exit status 1")
}

// adoptPublishedIdentity gives set the identity of the published trailer set
// of the same spec, selector and commits, as the index decides it
// (recordedPatchDecisions): a show/2 set keeps its identity even where the
// guard refuses reuse, a show/3 set only where reuse is safe (batch round
// 23, R7Parity). The identity comes with the patch digest it was made of,
// never with the digest rendered now (R7Tuple).
func adoptPublishedIdentity(set *posemodel.ChangeSet, published []posemodel.ChangeSet, spec string, safe bool) bool {
	// The record taken is the one recordedTrailerPatches takes: the first
	// valid show/2 record, which a show/3 record before it never hides
	// (ADR patch-rendering-full-index: a show/2 set is never re-identified),
	// else the first valid one (batch round 27, N11RecordSelection; round
	// 28, N1201).
	var chosen *posemodel.ChangeSet
	for i := range published {
		p := &published[i]
		if p.Spec != spec || p.Selector != set.Selector || p.ResolvedBase != set.ResolvedBase || p.ResolvedHead != set.ResolvedHead || !knownPatchRendering(p.DiffRendering) || !slices.Equal(p.Commits, set.Commits) {
			continue
		}
		if raw, ok := recordedDiffDigest(*p); !ok || !changeSetIdentityHolds(*p, raw) {
			continue
		}
		if chosen == nil || (chosen.DiffRendering != patchRenderingLegacy && p.DiffRendering == patchRenderingLegacy) {
			chosen = p
		}
	}
	if chosen == nil || (!safe && chosen.DiffRendering != patchRenderingLegacy) {
		return false
	}
	set.ID, set.DiffRendering, set.DiffDigest = chosen.ID, chosen.DiffRendering, chosen.DiffDigest
	return true
}

// changeSetIdentityHolds reports whether a recorded set's ID is the one its
// own spec, resolved range and patch digest derive: a set whose digest was
// changed without its ID, or the reverse, is not reused, so the index and
// artifact-check never copy an identity that no longer names its digest
// (batch round 29, Tuple13).
func changeSetIdentityHolds(set posemodel.ChangeSet, digest []byte) bool {
	sum := sha256.Sum256([]byte(set.Spec + "\x00" + set.ResolvedBase + "\x00" + set.ResolvedHead + "\x00" + hex.EncodeToString(digest)))
	return set.ID == "cs-"+hex.EncodeToString(sum[:6])
}

// recordedDiffDigest is a recorded set's patch digest, when it is a
// well-formed sha256 digest.
func recordedDiffDigest(set posemodel.ChangeSet) ([]byte, bool) {
	if !strings.HasPrefix(set.DiffDigest, "sha256:") {
		return nil, false
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(set.DiffDigest, "sha256:"))
	return raw, err == nil && len(raw) == sha256.Size
}

// recordedPatchDecisions chooses the published digests a collection keeps.
// Where reuse is safe and not bypassed, every recorded digest is kept with its
// rendering. A show/2 set is never re-identified under show/3 (ADR
// patch-rendering-full-index): under --no-reuse, and also where the guard
// refuses reuse, it is rendered again as show/2 — equal, it is confirmed;
// different or unreadable, its digest and identity stand and the drift is
// reported (batch round 15 of pose-patch-rendering-full-index, N3). Any other
// set the guard refuses, or --no-reuse bypasses, is pending: it is read
// fresh with the other specs, through the shared collector and after the
// path checks, and settlePendingSets decides with that fresh digest (batch
// round 33, Repeat17).
func recordedPatchDecisions(files posemodel.Files, root string, trailerOrder []posemodel.SpecTrailerLogEntry, recorded map[string]recordedPatch, wanted map[string]bool, safe, bypass bool) (map[string][]byte, map[string]string, map[string]recordedPatch) {
	var op patchRead
	return op.recordedPatchDecisions(files, root, trailerOrder, recorded, wanted, safe, bypass)
}

func (op *patchRead) recordedPatchDecisions(files posemodel.Files, root string, trailerOrder []posemodel.SpecTrailerLogEntry, recorded map[string]recordedPatch, wanted map[string]bool, safe, bypass bool) (map[string][]byte, map[string]string, map[string]recordedPatch) {
	digests, renderingOf, pending := map[string][]byte{}, map[string]string{}, map[string]recordedPatch{}
	legacy := map[string]bool{}
	if !safe || bypass {
		for spec, r := range recorded {
			if r.rendering == patchRenderingLegacy && wanted[spec] {
				legacy[spec] = true
			}
		}
	}
	var freshLegacy map[string][]byte
	var failedLegacy map[string]error
	if len(legacy) > 0 {
		freshLegacy, failedLegacy = compareTrailerPatches(files, root, trailerOrder, legacy, func(rest ...string) []string {
			return patchShowArgsFor(patchRenderingLegacy, rest...)
		}, func(spec, sha string, err error) {
			op.drift = append(op.drift, spec+"\x00"+sha+": "+err.Error())
		})
	}
	for spec, r := range recorded {
		switch {
		case safe && !bypass && !r.unproven:
			digests[spec], renderingOf[spec] = r.digest, r.rendering
		case legacy[spec]:
			fresh, err := freshLegacy[spec], failedLegacy[spec]
			if err == nil && !bytes.Equal(fresh, r.digest) {
				op.drift = append(op.drift, spec)
			}
			digests[spec], renderingOf[spec] = r.digest, patchRenderingLegacy
		case r.rendering != patchRenderingLegacy && wanted[spec]:
			pending[spec] = r
		}
	}
	return digests, renderingOf, pending
}

// settlePendingSets decides each pending set with the digest just read fresh
// under the current rendering, which is kept, never read again. A match keeps
// the recorded digest, rendering and identity; a show/3 set of text alone
// matches here too, since both renderings write it the same way.
//
// A show/3 set that misses holds a binary file, or is not what was published.
// It is rendered as show/3, and then as show/3 ran before the compression
// pin, at the repository's own compression, which no setting records. Each
// rendering is one pass shared by all such sets, so a commit several of them
// share is streamed once (batch round 34, Repeat18). Where neither derives
// the digest, a set that changes a binary file stands unverified, with those
// files returned for the warning: its compressed bytes depend on the library
// of the machine that published it (ADR binary-patches-named-by-blob).
//
// Every other set is a mismatch, returned with the renderings tried: its
// caller fails the verification and the published identity is left as it was
// (batch round 34, Proof18, Label18 and Silent18). A spec whose fresh read
// failed is left to that failure.
func settlePendingSets(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, pending map[string]recordedPatch, fresh map[string][]byte) (kept map[string]recordedPatch, unverified map[string][]string, mismatched map[string]string) {
	kept, unverified, mismatched = map[string]recordedPatch{}, map[string][]string{}, map[string]string{}
	retry := map[string]bool{}
	for spec, record := range pending {
		now := fresh[spec]
		switch {
		case now == nil:
		case bytes.Equal(now, record.digest):
			kept[spec] = record
		case record.rendering == patchRenderingCompressed:
			retry[spec] = true
		default:
			mismatched[spec] = "its " + record.rendering + " change set renders to another digest; its recorded digest cannot be verified"
		}
	}
	for _, args := range []func(...string) []string{patchShowArgsCompressed, patchShowArgsBeforeThePin} {
		if len(retry) == 0 {
			break
		}
		digests, failed := trailerPatchDigestsSharedWith(files, root, order, retry, args)
		for spec := range retry {
			if err := failed[spec]; err != nil {
				mismatched[spec] = "its show/3 change set renders to another digest, and could not be rendered again as it was published (" + err.Error() + "); its recorded digest cannot be verified"
				delete(retry, spec)
			} else if bytes.Equal(digests[spec], pending[spec].digest) {
				kept[spec] = pending[spec]
				delete(retry, spec)
			}
		}
	}
	for spec := range retry {
		paths, err := binaryFilesOfTrailerSet(files, root, order, spec)
		switch {
		case err != nil:
			mismatched[spec] = "its show/3 change set renders to another digest, and its binary files could not be read (" + err.Error() + "); its recorded digest cannot be verified"
		case len(paths) > 0:
			kept[spec], unverified[spec] = pending[spec], paths
		default:
			mismatched[spec] = "its show/3 change set renders to another digest under the pinned compression and under the repository's own, and changes no binary file; its recorded digest cannot be verified"
		}
	}
	return kept, unverified, mismatched
}

// sharedRenderingStreamed is a test seam called for each commit the shared
// pass streams.
var sharedRenderingStreamed func(sha string)

// Render each commit once. A repeated trailer needs another whole copy
// of the patch in the digest (ABAB, never AABB), even for multi-write patches.
func trailerPatchDigestsSharedWith(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, wanted map[string]bool, args func(rest ...string) []string) (map[string][]byte, map[string]error) {
	return compareTrailerPatches(files, root, order, wanted, args, nil)
}

// Legacy comparisons keep the published identity even after a failed
// stream. Visit all subsequent commits so the operator sees every gap.
func compareTrailerPatches(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, wanted map[string]bool, args func(rest ...string) []string, onFailure func(spec, sha string, err error)) (map[string][]byte, map[string]error) {
	stream := changeSetGitStream(files, root)
	hashes, failed := map[string]hash.Hash{}, map[string]error{}
	for _, entry := range order {
		counts := map[string]int{}
		var writers []io.Writer
		var repeated bool
		for _, spec := range entry.Specs {
			if !wanted[spec] || (onFailure == nil && failed[spec] != nil) {
				continue
			}
			counts[spec]++
			if counts[spec] > 1 {
				repeated = true
				continue
			}
			if hashes[spec] == nil {
				hashes[spec] = sha256.New()
			}
			writers = append(writers, hashes[spec])
		}
		if len(writers) == 0 {
			continue
		}
		if sharedRenderingStreamed != nil {
			sharedRenderingStreamed(entry.SHA)
		}
		show := args("--format=", entry.SHA, "--")
		var err error
		if repeated {
			err = streamRepeatedPatch(stream, show, writers, counts, hashes)
		} else {
			err = stream(trailerPatchStreamLimit, io.MultiWriter(writers...), show...)
		}
		if err != nil {
			for spec := range counts {
				failed[spec] = err
				if onFailure != nil {
					onFailure(spec, entry.SHA, err)
				}
			}
		}
	}
	digests := map[string][]byte{}
	for spec, h := range hashes {
		if failed[spec] == nil {
			digests[spec] = h.Sum(nil)
		}
	}
	return digests, failed
}

// Only duplicate trailers need scratch space. Keep at most one bounded
// patch in a private temporary file and replay it without another Git read.
func streamRepeatedPatch(stream batchedGitStream, show []string, writers []io.Writer, counts map[string]int, hashes map[string]hash.Hash) (err error) {
	f, err := os.CreateTemp("", "pose-patch-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close(), os.Remove(f.Name())) }()
	if err := stream(trailerPatchStreamLimit, io.MultiWriter(append(writers, f)...), show...); err != nil {
		return err
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	for spec, count := range counts {
		for i := 1; i < count; i++ {
			if _, err := io.CopyN(hashes[spec], io.NewSectionReader(f, 0, size), size); err != nil {
				return err
			}
		}
	}
	return nil
}

// patchShowArgsCompressed is git show of a patch under show/3.
func patchShowArgsCompressed(rest ...string) []string {
	return patchShowArgsFor(patchRenderingCompressed, rest...)
}

// patchShowArgsBeforeThePin is show/3 as it ran before the compression pin
// (batch round 31, Compression15): at the repository's own compression.
func patchShowArgsBeforeThePin(rest ...string) []string {
	args := patchShowArgsFor(patchRenderingCompressed, rest...)
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" && i+1 < len(args) && args[i+1] == "core.loosecompression=1" {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// legacyTrailerPatchDigest renders spec's trailer commits again under show/2,
// one commit at a time in log order, as the digest was first computed.
func legacyTrailerPatchDigest(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, spec string) ([]byte, error) {
	return trailerPatchDigestWith(files, root, order, spec, func(rest ...string) []string {
		return patchShowArgsFor(patchRenderingLegacy, rest...)
	})
}

// trailerPatchDigestWith renders spec's trailer commits with args, one
// commit at a time in log order.
func trailerPatchDigestWith(files posemodel.Files, root string, order []posemodel.SpecTrailerLogEntry, spec string, args func(rest ...string) []string) ([]byte, error) {
	stream := changeSetGitStream(files, root)
	h := sha256.New()
	// A commit whose message repeats the spec's trailer is streamed once per
	// repetition, as resolving the change set alone streams each element of
	// its list (batch round 27, N11DuplicateTrailers).
	for _, entry := range order {
		for _, s := range entry.Specs {
			if s == spec {
				if err := stream(trailerPatchStreamLimit, h, args("--format=", entry.SHA, "--")...); err != nil {
					return nil, err
				}
			}
		}
	}
	return h.Sum(nil), nil
}

// A single graph read owns its warnings. Concurrent commands, including
// those reading the same worktree, never share or drain another read's list.
type patchRead struct {
	verifySources func() error
	drift         []string
}

func (op *patchRead) warnings() []string {
	out := uniqueStrings(op.drift)
	sort.Strings(out)
	return out
}

// patchRenderingDriftMessage is the warning for one collected entry, in
// English and Portuguese: a show/2 set that renders differently now, or one
// that could not be rendered again, or a show/3 set that stands unverified
// because it changes binary files (unverifiedBinaryEntry).
func patchRenderingDriftMessage(entry string) (string, string) {
	spec, reason, unreadable := strings.Cut(entry, "\x00")
	if paths, binary := strings.CutPrefix(reason, "\x00"); binary {
		return "spec " + spec + ": its show/3 change set changes binary files (" + paths + ") and its recorded digest was not reproduced here: it depends on the compression library of the machine that published it; its recorded digest and identity stand, unverified",
			"spec " + spec + ": o change set show/3 dela altera arquivos binários (" + paths + ") e o digest gravado não foi reproduzido aqui: ele depende da biblioteca de compressão da máquina que o publicou; o digest e a identidade gravados ficam, sem verificação"
	}
	if unreadable {
		return "spec " + spec + ": its show/2 change set could not be rendered again (" + reason + "); its recorded digest and identity stand, unverified",
			"spec " + spec + ": o change set show/2 dela não pôde ser renderizado de novo (" + reason + "); o digest e a identidade gravados ficam, sem verificação"
	}
	return "spec " + spec + ": its show/2 change set renders differently now (Git's abbreviation grew with the repository); its recorded digest and identity stand",
		"spec " + spec + ": o change set show/2 dela renderiza diferente agora (a abreviação do Git cresceu com o repositório); o digest e a identidade gravados ficam"
}

// gitEnvTrue reads a boolean environment variable as Git does: unset, empty,
// 0, false, no and off are false; any other value is true.
func gitEnvTrue(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "", "false", "no", "off":
		return false
	case "true", "yes", "on":
		return true
	}
	// Git reads any other value as an integer, with an optional k, m or g
	// unit: zero in any spelling (00, +0, 0x0, 0k) is false (round 12, N1).
	digits := strings.TrimRight(v, "kmg")
	if n, err := strconv.ParseInt(digits, 0, 64); err == nil {
		return n != 0
	}
	return true
}

// specTrailerLog reads the trailer log of HEAD's history through read. An
// unborn HEAD has no history, and attributes nothing, as the log of all refs
// did.
func specTrailerLog(read func(limit int, args ...string) ([]byte, error)) ([]byte, error) {
	out, err := read(32*1024*1024, posemodel.SpecTrailerLogArgs...)
	// Only a confirmed unborn HEAD is an empty history; any other failure
	// keeps its diagnostic (batch round 20, attribution-follows-head F1).
	if err != nil && posemodel.HeadIsUnborn(func(args ...string) ([]byte, error) { return read(4096, args...) }) {
		return nil, nil
	}
	return out, err
}

// harmlessGitEnv are Git variables that cannot change what the engine's
// git show and git log print: prompts, credentials, transport, editors,
// pagers and identities.
var harmlessGitEnv = map[string]bool{
	"GIT_TERMINAL_PROMPT": true, "GIT_ASKPASS": true, "GIT_SSH": true, "GIT_SSH_COMMAND": true,
	"GIT_SSH_VARIANT": true, "GIT_EDITOR": true, "GIT_SEQUENCE_EDITOR": true, "GIT_PAGER": true,
	"GIT_AUTHOR_NAME": true, "GIT_AUTHOR_EMAIL": true, "GIT_AUTHOR_DATE": true,
	"GIT_COMMITTER_NAME": true, "GIT_COMMITTER_EMAIL": true, "GIT_COMMITTER_DATE": true,
	// TLS of the HTTPS transport: a machine behind a proxy exports its CA.
	"GIT_SSL_CAINFO": true, "GIT_SSL_CAPATH": true, "GIT_SSL_CERT": true, "GIT_SSL_KEY": true,
	"GIT_SSL_NO_VERIFY": true, "GIT_SSL_VERSION": true, "GIT_SSL_CIPHER_LIST": true,
	"GIT_HTTP_USER_AGENT": true, "GIT_PROTOCOL_FROM_USER": true, "GIT_PROGRESS_DELAY": true,
	// Repository discovery bounds, and the selectors of the global and
	// system configuration files: every git command reads those the same
	// way, including the configuration reads this guard makes (unlike
	// GIT_CONFIG, which only git config honours).
	"GIT_CEILING_DIRECTORIES": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
	// Whether git status may refresh the index: it never changes what git
	// show renders (batch round 15, patch-rendering N3).
	"GIT_OPTIONAL_LOCKS": true,
}

// renderingGitEnv names the first Git variable of the environment that is
// not known to leave the engine's renderings unchanged.
func renderingGitEnv() (string, bool) {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if kv == "GIT_ATTR_NOSYSTEM=1" {
			continue
		}
		if strings.HasPrefix(name, "GIT_") && !harmlessGitEnv[name] {
			return name, true
		}
	}
	return "", false
}
