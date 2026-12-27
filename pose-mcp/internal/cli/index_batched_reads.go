package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// The index reads every commit carrying a POSE-Spec trailer twice: its
// name-status for the observed paths and its patch for the change set's
// digest. Read one at a time that was two Git processes per commit, about
// 16,000 on pose-dist. These read a chunk of commits per process and give each
// commit exactly the bytes its own read gives; a chunk whose output does not
// split cleanly is left to the per-commit reads (spec
// pose-index-batches-trailer-commit-reads).

const (
	batchedReadChunk    = 128
	batchedReadMaxBytes = 64 * 1024 * 1024
	// batchedCommitMarker cannot occur in a patch or a name-status list: Git
	// prints a file holding NUL as a binary patch, and paths hold no NUL. A
	// frame that is ambiguous anyway — a NUL anywhere but in a marker, a
	// marker out of order — is refused, and the chunk falls back to the
	// per-commit reads (batch review round 6, late-nul-coverage).
	batchedCommitMarker = "\x00POSE-COMMIT "
)

var batchedPatchMarker = regexp.MustCompile("\x00POSE-COMMIT ([0-9a-f]{40}|[0-9a-f]{64})\x00")

type batchedGitOutput func(limit int, args ...string) ([]byte, error)

// batchedGitOutputFor captures a batch as a speculative read: one cut by its
// own limit or by the shared budget gives back what it took and leaves its
// commits to the per-commit reads, which see the budget a sequential run
// would (spec pose-index-batched-reads-keep-the-individual-allowance R2, R3).
func batchedGitOutputFor(files posemodel.Files, root string) batchedGitOutput {
	return func(limit int, args ...string) ([]byte, error) {
		if files == nil {
			return gitOutputBounded(root, limit, args...)
		}
		return gitOutputBoundedInContext(files, posemodel.WithSpeculativeFallback(context.Background(), batchedReadMaxBytes), root, limit, args...)
	}
}

func batchedChunks(shas []string) [][]string {
	chunks := [][]string{}
	for start := 0; start < len(shas); start += batchedReadChunk {
		end := start + batchedReadChunk
		if end > len(shas) {
			end = len(shas)
		}
		chunks = append(chunks, shas[start:end])
	}
	return chunks
}

// batchedGitStream streams a read into a sink; the governance read view
// keeps a streamed read's digest, not its bytes, so patches go through it
// rather than through a capture, whose bytes count against the view's budget.
type batchedGitStream func(limit int, sink io.Writer, args ...string) error

// batchedCommitPatches returns, for each commit it could read in a chunk, the
// bytes `git show --binary --no-ext-diff --format= <sha> --` prints. A commit
// missing from the result is read on its own by the caller.
func batchedCommitPatches(stream batchedGitStream, shas []string) map[string][]byte {
	patches := map[string][]byte{}
	wasted := int64(0)
	for _, chunk := range batchedChunks(uniqueStrings(shas)) {
		// Once refused batches have spent the waste allowance, every other
		// commit is read on its own (batch review round 7, N1).
		if wasted >= batchedReadWasteAllowance {
			break
		}
		window := map[string][]byte{}
		walkPatchBatches(stream, chunk, window, &wasted, nil, func(batch []string) {
			for _, sha := range batch {
				if patch, ok := window[sha]; ok {
					patches[sha] = patch
					delete(window, sha)
				}
			}
		})
	}
	return patches
}

// batchedReadWasteAllowance bounds the bytes streamed by batched patch reads
// that passed their own limit and were thrown away: those bytes count against
// the read view's shared budget, which the per-commit reads still need.
// 512 MiB, a sixteenth of the shared 8 GiB budget: enough for the halving to
// recover the small batches beside a few large patches (batch review round
// 10, index-streamed N4), never enough to starve the per-commit reads.
const batchedReadWasteAllowance = 512 << 20

// readBatchedPatches reads chunk in one show. A chunk that passed its own
// byte limit, or whose output does not split, is read again as two halves,
// down to one commit, while the bytes streamed by refused reads — charged to
// wasted — stay under the allowance; past it, the chunk's commits are left to
// their own reads (batch review round 7, N1). Any other failure (the shared
// budget, a deadline) stops the reads of the chunk, and the caller reads each
// missing commit alone (spec pose-index-streamed-budget-follows-history;
// batch review F4, F5).
func readBatchedPatches(stream batchedGitStream, chunk []string, patches map[string][]byte, wasted *int64) {
	walkPatchBatches(stream, chunk, patches, wasted, nil, nil)
}

// Consume a complete child (or its individual fallback) before admitting
// its sibling. Retained bytes then belong to one window, not the whole
// recursive tree. Recheck liveness after a failed individual read.
func walkPatchBatches(stream batchedGitStream, chunk []string, patches map[string][]byte, wasted *int64, live func(string) bool, consume func([]string)) {
	if live != nil {
		active := chunk[:0]
		for _, sha := range chunk {
			if live(sha) {
				active = append(active, sha)
			}
		}
		chunk = active
	}
	if len(chunk) == 0 {
		return
	}
	finish := func() {
		if consume != nil {
			consume(chunk)
		}
	}
	divide := func(n int) {
		walkPatchBatches(stream, chunk[:n], patches, wasted, live, consume)
		walkPatchBatches(stream, chunk[n:], patches, wasted, live, consume)
	}
	// Admission, not hindsight: a read may stream at most what the
	// allowance still covers, counting the bytes already held and not yet
	// consumed, so the bytes refused or discarded never pass the allowance
	// (batch round 24 of pose-index-batched-reads-keep-the-individual-allowance,
	// WasteAdmissionR5).
	held := int64(0)
	for _, patch := range patches {
		held += int64(len(patch))
	}
	// Collecting callers may still hold data from a previous child.
	// They share one chunk ceiling, independently of speculative waste.
	limit := min(batchedReadWasteAllowance-*wasted, int64(batchedReadMaxBytes)) - held
	if limit <= 0 {
		finish()
		return
	}
	args := append(patchShowArgs("--format=%x00POSE-COMMIT %H%x00"), chunk...)
	var buf bytes.Buffer
	err := stream(int(limit), &buf, append(args, "--")...)
	// Splitting a shared-budget refusal into smaller successes would
	// spend the fallback reserve on framing and an unusable prefix.
	if errors.Is(err, posemodel.ErrSpeculativeBudget) {
		*wasted += int64(buf.Len())
		finish()
		return
	}
	var split map[string][]byte
	if err == nil {
		split, err = splitBatchedPatches(buf.Bytes(), chunk)
		if err != nil {
			err = fmt.Errorf("%w: %v", errBatchedSplit, err)
		}
	}
	streamed := int64(buf.Len())
	// A read stopped at its limit still printed whole patches before the
	// one it cut: those are kept, only the cut tail is waste, and the read
	// goes on from the cut commit. Halving blindly threw the whole prefix
	// away and spent the allowance on patches near the cap (batch round 29,
	// History132).
	//
	// The cut read was speculative: the read view gave its bytes back and
	// kept no observation of it, so none of its bytes may reach a digest.
	// The prefix it proved whole is read again on its own, charged and
	// audited like any read, and only the cut tail counts as waste (batch
	// round 30, Refund11 and Audit14).
	if err != nil && len(chunk) > 1 && errors.Is(err, posemodel.ErrStreamReadLimit) {
		if kept, keptBytes := countBatchedPrefix(buf.Bytes(), chunk); kept > 0 {
			buf = bytes.Buffer{}
			*wasted += streamed - keptBytes
			divide(kept)
			return
		}
	}
	buf = bytes.Buffer{}
	if err != nil {
		*wasted += streamed
		if len(chunk) > 1 && (errors.Is(err, posemodel.ErrStreamReadLimit) || errors.Is(err, errBatchedSplit)) {
			half := len(chunk) / 2
			divide(half)
			return
		}
		finish()
		return
	}
	for sha, patch := range split {
		patches[sha] = patch
	}
	finish()
}

// countBatchedPrefix counts, in the output of a read stopped at its limit,
// the requested commits whose patch the next requested commit's marker
// closes, in the requested order; the last patch printed may be cut and is
// never counted. It returns how many commits are whole and the bytes their
// segments took. Nothing of the output is kept.
func countBatchedPrefix(raw []byte, chunk []string) (int, int64) {
	marks := batchedPatchMarker.FindAllSubmatchIndex(raw, -1)
	if len(marks) < 2 || marks[0][0] != 0 {
		return 0, 0
	}
	kept := 0
	for i := 0; i+1 < len(marks) && i+1 < len(chunk); i++ {
		if string(raw[marks[i][2]:marks[i][3]]) != chunk[i] || string(raw[marks[i+1][2]:marks[i+1][3]]) != chunk[i+1] {
			break
		}
		body := raw[marks[i][1]:marks[i+1][0]]
		if !bytes.HasPrefix(body, []byte("\n\n")) {
			break
		}
		kept = i + 1
	}
	if kept == 0 {
		return 0, 0
	}
	return kept, int64(marks[kept][0])
}

// discardBatchedPatches charges the patches a batch read and no spec consumed
// to the waste allowance, and empties the map for the next chunk.
func discardBatchedPatches(patches map[string][]byte, wasted *int64) {
	for sha, patch := range patches {
		*wasted += int64(len(patch))
		delete(patches, sha)
	}
}

// errBatchedSplit is a batched read whose output did not split.
var errBatchedSplit = errors.New("batched show did not split")

// splitBatchedPatches splits a batched show, refusing anything but the
// requested commits in the requested order, each after the blank line Git
// prints between a commit's format and its patch.
func splitBatchedPatches(raw []byte, chunk []string) (map[string][]byte, error) {
	marks := batchedPatchMarker.FindAllSubmatchIndex(raw, -1)
	if len(marks) != len(chunk) || (len(marks) > 0 && marks[0][0] != 0) {
		return nil, fmt.Errorf("batched show: %d commit(s) for %d", len(marks), len(chunk))
	}
	out := map[string][]byte{}
	for i, mark := range marks {
		sha := string(raw[mark[2]:mark[3]])
		if sha != chunk[i] {
			return nil, fmt.Errorf("batched show: commit %d is %s, want %s", i, sha, chunk[i])
		}
		end := len(raw)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		body := raw[mark[1]:end]
		if !bytes.HasPrefix(body, []byte("\n\n")) {
			return nil, fmt.Errorf("batched show: commit %s lacks the separator", sha)
		}
		out[sha] = make([]byte, len(body)-2)
		copy(out[sha], body[2:])
	}
	return out, nil
}

// batchedCommitNameStatus returns, for each commit it could read in a chunk,
// the bytes `git diff-tree --root --no-commit-id --name-status -z -M -r <sha>
// --` prints.
func batchedCommitNameStatus(output batchedGitOutput, shas []string) map[string][]byte {
	lists := map[string][]byte{}
	// Every chunk's capture counts against one ceiling for the whole
	// operation: lists the resolver ends up not using can then cost at most
	// one batch ceiling over the sequential reads, and past it the rest is
	// read commit by commit, as before (batch round 27,
	// CaptureMarginUnboundedR8).
	remaining := int64(batchedReadMaxBytes)
	for _, chunk := range batchedChunks(uniqueStrings(shas)) {
		if remaining <= 0 {
			break
		}
		// log.showRoot is pinned: a root commit lists its paths, as the
		// per-commit diff-tree --root does (batch review F1).
		// So is every setting porcelain log honors and plumbing diff-tree
		// does not: relative paths, ignored submodules and merge diffs
		// (batch review round 3, IBR-2).
		args := append([]string{"-c", "log.showRoot=true", "-c", "diff.relative=false", "-c", "diff.ignoreSubmodules=none", "-c", "log.diffMerges=off", "-c", "diff.orderFile=" + os.DevNull, "log", "--no-walk=unsorted", "--format=POSE-COMMIT %H", "--name-status", "-z", "-M", "--no-relative", "--ignore-submodules=none", "--diff-merges=off"}, chunk...)
		raw, err := output(int(remaining), append(args, "--")...)
		remaining -= int64(len(raw))
		if err != nil {
			// A refused read streamed up to its limit.
			if errors.Is(err, posemodel.ErrStreamReadLimit) {
				remaining = 0
			}
			continue
		}
		split, err := splitBatchedNameStatus(raw, chunk)
		if err != nil {
			continue
		}
		for sha, list := range split {
			lists[sha] = list
		}
	}
	return lists
}

var batchedNameStatusHeader = regexp.MustCompile(`^\n?POSE-COMMIT ([0-9a-f]{40}|[0-9a-f]{64})$`)

// batchedNameStatusToken is a status a commit's name-status holds; anything
// else (unmerged, unknown) leaves the chunk to the per-commit reads (batch
// review F4).
var batchedNameStatusToken = regexp.MustCompile(`^(A|D|M|T|R[0-9]{1,3}|C[0-9]{1,3})$`)

// splitBatchedNameStatus rebuilds each commit's NUL-separated list from a
// batched log, refusing anything but the requested commits in order and any
// token that is not a status followed by its path(s).
func splitBatchedNameStatus(raw []byte, chunk []string) (map[string][]byte, error) {
	tokens := bytes.Split(raw, []byte{0})
	out := map[string][]byte{}
	cur, seen := "", 0
	for i := 0; i < len(tokens); {
		token := tokens[i]
		if m := batchedNameStatusHeader.FindSubmatch(token); m != nil {
			// A header is terminated by its NUL: one in the last token was
			// cut off, and its commit's list is unknown, not empty (batch
			// review round 6, header-terminator).
			if i == len(tokens)-1 {
				return nil, fmt.Errorf("batched name-status: the header of %s is not terminated", m[1])
			}
			if seen >= len(chunk) || string(m[1]) != chunk[seen] {
				return nil, fmt.Errorf("batched name-status: unexpected commit %s", m[1])
			}
			cur = chunk[seen]
			seen++
			out[cur] = []byte{}
			i++
			continue
		}
		if len(token) == 0 || (len(token) == 1 && token[0] == '\n') {
			i++
			continue
		}
		status := bytes.TrimPrefix(token, []byte("\n"))
		if cur == "" || !batchedNameStatusToken.Match(status) {
			return nil, fmt.Errorf("batched name-status: unexpected token %q", token)
		}
		paths := 1
		if status[0] == 'R' || status[0] == 'C' {
			paths = 2
		}
		// Every path is terminated by its NUL: the last token, after the
		// final NUL, is never a path (batch review F4).
		if i+paths >= len(tokens)-1 {
			return nil, fmt.Errorf("batched name-status: truncated entry")
		}
		for p := 1; p <= paths; p++ {
			if len(tokens[i+p]) == 0 {
				return nil, fmt.Errorf("batched name-status: empty path")
			}
		}
		entry := append([]byte{}, status...)
		entry = append(entry, 0)
		for p := 1; p <= paths; p++ {
			entry = append(entry, tokens[i+p]...)
			entry = append(entry, 0)
		}
		out[cur] = append(out[cur], entry...)
		i += 1 + paths
	}
	if seen != len(chunk) {
		return nil, fmt.Errorf("batched name-status: %d commit(s) for %d", seen, len(chunk))
	}
	return out, nil
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
