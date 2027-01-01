package cli

import (
	"bytes"
	"fmt"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// batchedFixture builds a history with a root commit, a binary file, a
// rename, a deletion, a merge and a file whose content looks like a commit
// header, and returns its commits oldest first.
func batchedFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("a.txt", []byte("one\n"))
	git("add", "-A")
	git("commit", "-qm", "root")
	write("bin.dat", []byte{0, 1, 2, 0, 255, 0, 'x'})
	write("look.txt", []byte("POSE-COMMIT 0123456789abcdef0123456789abcdef01234567\n"))
	git("add", "-A")
	git("commit", "-qm", "binary")
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	git("mv", "a.txt", "dir/b.txt")
	git("commit", "-qm", "rename")
	git("checkout", "-qb", "side")
	write("side.txt", []byte("side\n"))
	git("add", "-A")
	git("commit", "-qm", "side")
	git("checkout", "-q", "main")
	git("rm", "-q", "look.txt")
	git("commit", "-qm", "delete")
	git("merge", "-q", "--no-ff", "-m", "merge", "side")
	return root, strings.Fields(git("rev-list", "--reverse", "HEAD"))
}

// Spec pose-index-batches-trailer-commit-reads R1: each commit's batched
// patch and name-status equal its own read.
func TestBatchedCommitReadsEqualTheReadsOneAtATime(t *testing.T) {
	root, commits := batchedFixture(t)
	stream := func(limit int, sink io.Writer, args ...string) error {
		out, err := gitOutputBounded(root, limit, args...)
		if err != nil {
			return err
		}
		_, err = sink.Write(out)
		return err
	}
	patches := batchedCommitPatches(func(limit int, sink io.Writer, args ...string) error { return stream(limit, sink, args...) }, commits)
	lists := batchedCommitNameStatus(batchedGitOutputFor(nil, root), commits)
	if len(patches) != len(commits) || len(lists) != len(commits) {
		t.Fatalf("batched %d patches and %d lists for %d commits", len(patches), len(lists), len(commits))
	}
	for _, sha := range commits {
		// show/4 writes full object names in index lines, and a binary
		// change as its two blob names.
		one, err := gitOutputBounded(root, 1<<20, "show", "--no-ext-diff", "--full-index", "--format=", sha, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(patches[sha], one) {
			t.Fatalf("patch of %s differs:\n%q\n%q", sha, patches[sha], one)
		}
		ns, err := gitOutputBounded(root, 1<<20, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(lists[sha], ns) {
			t.Fatalf("name-status of %s differs:\n%q\n%q", sha, lists[sha], ns)
		}
	}
}

// A chunk that does not split into the requested commits in order is refused,
// so the caller reads those commits one at a time.
func TestBatchedSplitsRefuseAnythingButTheRequestedOrder(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	raw := []byte("\x00POSE-COMMIT " + a + "\x00\n\nx\n\x00POSE-COMMIT " + b + "\x00\n\ny\n")
	if _, err := splitBatchedPatches(raw, []string{a, b}); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range [][]string{{b, a}, {a}, {a, b, b}} {
		if _, err := splitBatchedPatches(raw, chunk); err == nil {
			t.Fatalf("chunk %v accepted", chunk)
		}
	}
	if _, err := splitBatchedPatches([]byte("\x00POSE-COMMIT "+a+"\x00x"), []string{a}); err == nil {
		t.Fatal("a body without the separator was accepted")
	}
	ns := []byte("POSE-COMMIT " + a + "\x00\nM\x00f\x00POSE-COMMIT " + b + "\x00\nR100\x00old\x00new\x00")
	split, err := splitBatchedNameStatus(ns, []string{a, b})
	if err != nil || string(split[a]) != "M\x00f\x00" || string(split[b]) != "R100\x00old\x00new\x00" {
		t.Fatalf("%q %v", split, err)
	}
	if _, err := splitBatchedNameStatus([]byte("POSE-COMMIT "+a+"\x00\nZ\x00f\x00"), []string{a}); err == nil {
		t.Fatal("an unknown status was accepted")
	}
}

// Batch review F1: a repository that sets log.showRoot=false still gets the
// root commit's paths from the batched read, as diff-tree --root gives them.
func TestBatchedNameStatusListsTheRootUnderLogShowRootFalse(t *testing.T) {
	root, commits := batchedFixture(t)
	if out, err := exec.Command("git", "-C", root, "config", "log.showRoot", "false").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	lists := batchedCommitNameStatus(batchedGitOutputFor(nil, root), commits)
	ns, err := gitOutputBounded(root, 1<<20, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", commits[0], "--")
	if err != nil {
		t.Fatal(err)
	}
	if len(ns) == 0 || !bytes.Equal(lists[commits[0]], ns) {
		t.Fatalf("the root commit's name-status differs: %q %q", lists[commits[0]], ns)
	}
}

// Batch review F4: an unterminated path, an empty path or a status a commit
// cannot hold refuses the chunk, which is then read one commit at a time.
func TestBatchedNameStatusRefusesIncompleteFraming(t *testing.T) {
	sha := strings.Repeat("a", 40)
	for name, raw := range map[string]string{
		"unterminated": "POSE-COMMIT " + sha + "\x00\x00M\x00file.txt",
		"empty path":   "POSE-COMMIT " + sha + "\x00\x00M\x00\x00",
		"unmerged":     "POSE-COMMIT " + sha + "\x00\x00U\x00file.txt\x00",
		"unknown":      "POSE-COMMIT " + sha + "\x00\x00X\x00file.txt\x00",
	} {
		if _, err := splitBatchedNameStatus([]byte(raw), []string{sha}); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	if got, err := splitBatchedNameStatus([]byte("POSE-COMMIT "+sha+"\x00\x00M\x00file.txt\x00"), []string{sha}); err != nil || string(got[sha]) != "M\x00file.txt\x00" {
		t.Fatalf("a complete record was refused: %q %v", got[sha], err)
	}
}

// Batch review round 3, IBR-2: settings porcelain log honors and diff-tree
// ignores (ignored submodules, relative paths, merge diffs) leave each
// batched name-status equal to its own diff-tree, gitlinks included.
func TestBatchedNameStatusIgnoresPorcelainSettings(t *testing.T) {
	root, _ := batchedFixture(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	head := git("rev-parse", "HEAD")
	git("update-index", "--add", "--cacheinfo", "160000,"+head+",mod")
	git("commit", "-qm", "add a gitlink")
	order := filepath.Join(t.TempDir(), "order")
	os.WriteFile(order, []byte("side.txt\nmod\nbin.dat\n"), 0o644)
	for _, kv := range [][2]string{{"diff.ignoreSubmodules", "all"}, {"diff.relative", "true"}, {"log.diffMerges", "first-parent"}, {"diff.orderFile", order}} {
		git("config", kv[0], kv[1])
	}
	commits := strings.Fields(git("rev-list", "--reverse", "HEAD"))
	lists := batchedCommitNameStatus(batchedGitOutputFor(nil, root), commits)
	for _, sha := range commits {
		want, err := gitOutputBounded(root, 1<<20, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(lists[sha], want) {
			t.Fatalf("commit %s: batched %q, diff-tree %q", sha[:8], lists[sha], want)
		}
	}
}

// Batch review round 6: a header cut off before its NUL is refused, while a
// terminated header of a commit that changes nothing is an empty list
// (header-terminator); a patch frame with a stray NUL is refused
// (late-nul-coverage).
func TestBatchedFramingRefusesCutHeadersAndStrayNULs(t *testing.T) {
	a := strings.Repeat("a", 40)
	b := strings.Repeat("b", 40)
	if _, err := splitBatchedNameStatus([]byte("POSE-COMMIT "+a+"\x00M\x00f\x00\nPOSE-COMMIT "+b), []string{a, b}); err == nil {
		t.Fatal("a header cut before its NUL was accepted")
	}
	got, err := splitBatchedNameStatus([]byte("POSE-COMMIT "+a+"\x00\nPOSE-COMMIT "+b+"\x00M\x00f\x00"), []string{a, b})
	if err != nil || len(got[a]) != 0 || string(got[b]) != "M\x00f\x00" {
		t.Fatalf("an empty commit was not framed: %q %v", got, err)
	}
	if _, err := splitBatchedPatches([]byte("\x00POSE-COMMIT "+a+"\x00diff\x00late"), []string{a}); err == nil {
		t.Fatal("a patch frame with a stray NUL was accepted")
	}
}

// Batch review round 7, N1: once refused batches have streamed the waste
// allowance, neither their halves nor any other batch is read; every commit is
// then left to its own read.
func TestOversizedBatchesSpendABoundedAllowance(t *testing.T) {
	var shas []string
	for i := 0; i < 5*batchedReadChunk; i++ {
		shas = append(shas, fmt.Sprintf("%040x", i+1))
	}
	calls := 0
	// Each refused read streams its whole limit before it is cut.
	stream := func(limit int, sink io.Writer, args ...string) error {
		calls++
		sink.Write(make([]byte, limit))
		return posemodel.ErrStreamReadLimit
	}
	patches := batchedCommitPatches(stream, shas)
	if len(patches) != 0 {
		t.Fatalf("an oversized batch gave patches: %d", len(patches))
	}
	if want := int(batchedReadWasteAllowance / batchedReadMaxBytes); calls != want {
		t.Fatalf("%d batched reads, want %d: the waste allowance was not kept", calls, want)
	}
}

// Batch round 23, AllowanceR4Cap: the patches a batch read and no spec
// consumed spend the waste allowance like a refused batch, and the map is
// empty for the next chunk.
func TestDiscardedBatchedPatchesSpendTheWasteAllowance(t *testing.T) {
	patches := map[string][]byte{"a": make([]byte, 10), "b": make([]byte, 5)}
	wasted := int64(3)
	discardBatchedPatches(patches, &wasted)
	if wasted != 18 || len(patches) != 0 {
		t.Fatalf("wasted %d, %d patch(es) left; want 18 and none", wasted, len(patches))
	}
}

// Batch round 24, WasteAdmissionR5: a read is admitted only for what the
// allowance still covers, held bytes included, so near the threshold a
// refused read cannot carry the waste past the allowance.
func TestABatchedReadIsAdmittedOnlyForTheRemainingAllowance(t *testing.T) {
	limits := []int{}
	stream := func(limit int, sink io.Writer, args ...string) error {
		limits = append(limits, limit)
		sink.Write(make([]byte, limit))
		return posemodel.ErrStreamReadLimit
	}
	patches := map[string][]byte{"held": make([]byte, 1000)}
	wasted := int64(batchedReadWasteAllowance - 3000)
	readBatchedPatches(stream, []string{fmt.Sprintf("%040x", 1), fmt.Sprintf("%040x", 2)}, patches, &wasted)
	if len(limits) == 0 || limits[0] != 2000 {
		t.Fatalf("the first read was admitted for %v bytes, want 2000", limits)
	}
	if held := int64(len(patches["held"])); wasted+held > batchedReadWasteAllowance {
		t.Fatalf("waste %d plus held %d passed the allowance %d", wasted, held, int64(batchedReadWasteAllowance))
	}
}

// Batch round 27, StalePatchAdmissionR8: a batched patch the individual read
// would accept is used, not read again.
func TestABatchedPatchWithinTheIndividualBoundIsUsed(t *testing.T) {
	if !batchedPatchUsable(17<<20) || !batchedPatchUsable(trailerPatchStreamLimit) {
		t.Fatal("StalePatchAdmissionR8: a patch within the individual bound is read again")
	}
	if batchedPatchUsable(trailerPatchStreamLimit + 1) {
		t.Fatal("a patch past the individual bound is used")
	}
}

// Batch round 27, CaptureMarginUnboundedR8: the name-status chunks of one
// operation share one batch ceiling; past it the rest is left to the
// per-commit reads.
func TestBatchedNameStatusSharesOneCeiling(t *testing.T) {
	shas := []string{}
	for i := 0; i < 4*batchedReadChunk+1; i++ {
		shas = append(shas, fmt.Sprintf("%040x", i+1))
	}
	total, calls := 0, 0
	output := func(limit int, args ...string) ([]byte, error) {
		calls++
		n := batchedReadMaxBytes / 2
		if n > limit {
			return nil, posemodel.ErrStreamReadLimit
		}
		total += n
		return make([]byte, n), nil
	}
	_ = batchedCommitNameStatus(output, shas)
	if total > batchedReadMaxBytes || calls > 3 {
		t.Fatalf("CaptureMarginUnboundedR8: %d chunk read(s) captured %d bytes past one ceiling of %d", calls, total, batchedReadMaxBytes)
	}
}
