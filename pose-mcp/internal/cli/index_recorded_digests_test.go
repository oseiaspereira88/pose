package cli

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-index-streamed-budget-follows-history: a batched read that fails
// is read again as halves, down to one commit; the commits it cannot read are
// left to the caller.
func TestBatchedPatchesSplitInHalves(t *testing.T) {
	shas := []string{}
	for i := 0; i < 5; i++ {
		shas = append(shas, fmt.Sprintf("%040d", i+1))
	}
	commitsOf := func(args []string) []string {
		commits := []string{}
		for _, a := range args {
			if len(a) == 40 && strings.Trim(a, "0123456789") == "" {
				commits = append(commits, a)
			}
		}
		return commits
	}
	for _, mode := range []string{"limit", "unsplittable", "terminal"} {
		reads := 0
		stream := func(limit int, sink io.Writer, args ...string) error {
			reads++
			commits := commitsOf(args)
			// More than two commits, or any read holding the large fifth
			// one, fails the way the mode says.
			if len(commits) > 2 || slices.Contains(commits, shas[4]) {
				switch mode {
				case "limit":
					return fmt.Errorf("git show failed: %w", posemodel.ErrStreamReadLimit)
				case "unsplittable":
					fmt.Fprint(sink, "not a batched show")
					return nil
				default:
					return errors.New("the shared budget is exhausted")
				}
			}
			for _, c := range commits {
				fmt.Fprintf(sink, "\x00POSE-COMMIT %s\x00\n\npatch-%s", c, c)
			}
			return nil
		}
		patches := batchedCommitPatches(stream, shas)
		switch mode {
		case "terminal":
			// Batch review F4: a failure a smaller read cannot avoid stops
			// the chunk; the caller reads each commit alone.
			if len(patches) != 0 || reads != 1 {
				t.Fatalf("a terminal failure was split: %d patches, %d reads", len(patches), reads)
			}
		default:
			// A read past its limit, or one whose output does not split
			// (batch review F5), is read again as halves.
			if len(patches) != 4 || patches[shas[4]] != nil || !bytes.Equal(patches[shas[0]], []byte("patch-"+shas[0])) {
				t.Fatalf("%s: patches: %d %v (reads %d)", mode, len(patches), patches, reads)
			}
		}
	}
}

// Batch round 29, History132: 64 patches of 15 MiB, each read stopped
// short of the cap: the whole patches before the cut are kept and the read
// goes on from the cut commit, so the waste is the cut tails. What the
// batches hold still counts against the allowance (WasteAdmissionR5), so
// they hold all the patches 512 MiB admits, 32 here, where halving held 12.
func TestABatchStoppedAtItsLimitKeepsTheWholePatchesBeforeTheCut(t *testing.T) {
	const size = 15 << 20
	shas := []string{}
	body := map[string][]byte{}
	for i := 0; i < 64; i++ {
		sha := fmt.Sprintf("%040x", i+1)
		shas = append(shas, sha)
		body[sha] = bytes.Repeat([]byte{byte('a' + i%26)}, size)
	}
	reads := 0
	stream := func(limit int, sink io.Writer, args ...string) error {
		reads++
		written := 0
		for _, a := range args {
			if body[a] == nil {
				continue
			}
			piece := append([]byte("\x00POSE-COMMIT "+a+"\x00\n\n"), body[a]...)
			if written+len(piece) > limit-32<<10 {
				sink.Write(piece[:limit-32<<10-written])
				return fmt.Errorf("git show: %w", posemodel.ErrStreamReadLimit)
			}
			sink.Write(piece)
			written += len(piece)
		}
		return nil
	}
	patches := batchedCommitPatches(stream, shas)
	if len(patches) < 32 {
		t.Fatalf("History132: %d of 64 patches were read in batches, want the 32 the allowance admits (%d reads)", len(patches), reads)
	}
	for sha, patch := range patches {
		if !bytes.Equal(patch, body[sha]) {
			t.Fatalf("History132: the patch of %s was not kept whole", sha)
		}
	}
}

// R3: a spec keeps the published patch digest only when its ordered trailer
// commits are exactly those of its recorded change set, and never under
// --no-reuse.
func TestRecordedTrailerPatchDigestsReuseOnlyTheSameList(t *testing.T) {
	digest := "sha256:" + hex.EncodeToString(bytes.Repeat([]byte{7}, 32))
	recorded := []posemodel.ChangeSet{
		{Spec: "alpha", Selector: "trailers:alpha", Commits: []string{"a1", "a2"}, DiffDigest: digest, DiffRendering: patchRenderingVersion, DiffOrigin: guardedPatchOrigin},
		{Spec: "beta", Selector: "trailers:beta", Commits: []string{"b1"}, DiffDigest: digest, DiffRendering: patchRenderingVersion},
		{Spec: "gamma", Selector: "range:x..y", Commits: []string{"g1"}, DiffDigest: digest, DiffRendering: patchRenderingVersion},
		// Batch review round 3, ISB-2: a digest that does not say how it was
		// rendered, or was rendered another way, is computed again.
		{Spec: "delta", Selector: "trailers:delta", Commits: []string{"d1"}, DiffDigest: digest},
		{Spec: "eps", Selector: "trailers:eps", Commits: []string{"e1"}, DiffDigest: digest, DiffRendering: "show/1"},
	}
	deriveChangeSetIDs(recorded)
	trailers := map[string][]string{"alpha": {"a1", "a2"}, "beta": {"b1", "b2"}, "gamma": {"g1"}, "delta": {"d1"}, "eps": {"e1"}}
	// The production readers: the list match, then the reuse decision the
	// collector takes with the bypass it read (batch round 27, ISB11Trace).
	got := recordedTrailerPatches(recorded, trailers)
	if len(got) != 1 || got["alpha"].digest == nil {
		t.Fatalf("reused: %v", got)
	}
	if digests, _, _ := recordedPatchDecisions(nil, t.TempDir(), nil, got, map[string]bool{}, true, false); digests["alpha"] == nil {
		t.Fatalf("a safe, unbypassed decision did not reuse: %v", digests)
	}
	if digests, _, _ := recordedPatchDecisions(nil, t.TempDir(), nil, got, map[string]bool{}, true, true); len(digests) != 0 {
		t.Fatalf("--no-reuse reused: %v", digests)
	}
	// The flags reach the bypass the collector reads.
	saved := indexAfterFlags
	t.Cleanup(func() { indexAfterFlags = saved })
	for _, flags := range [][]string{{"--no-reuse"}, {"--verify"}, nil} {
		held := false
		indexAfterFlags = func() { held = patchDigestReuseDisabled.Load() }
		var out, errOut bytes.Buffer
		cmdIndex(t.TempDir(), flags, &out, &errOut)
		if held != (flags != nil) {
			t.Fatalf("pose index %v: bypass=%v", flags, held)
		}
	}
}

// Batch review round 3, ISB-1: the settings a configuration could still use
// to change git show's patch leave the rendered patch as Git's default.
func TestPatchRenderingIgnoresTheRemainingSettings(t *testing.T) {
	root, commits := batchedFixture(t)
	render := func() []byte {
		t.Helper()
		var all []byte
		for _, sha := range commits {
			out, err := gitOutputBounded(root, 1<<20, patchShowArgs("--format=", sha, "--")...)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, out...)
		}
		return all
	}
	want := render()
	order := filepath.Join(t.TempDir(), "order")
	os.WriteFile(order, []byte("side.txt\n"), 0o644)
	for _, kv := range [][2]string{{"log.showRoot", "false"}, {"core.abbrev", "20"}, {"diff.orderFile", order}, {"diff.ignoreSubmodules", "all"}, {"diff.submodule", "log"}} {
		if out, err := exec.Command("git", "-C", root, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if got := render(); !bytes.Equal(got, want) {
		t.Fatal("a configuration changed the rendered patch")
	}
}

// ADR patch-rendering-full-index: a published show/2 set whose commits are
// unchanged is reused with its rendering, so its identity stands; an unknown
// rendering is computed again; show/2 still renders as it did (abbreviated
// index lines), and show/3 writes full object names.
func TestPublishedShow2SetsKeepTheirRendering(t *testing.T) {
	root, commits := batchedFixture(t)
	trailers := map[string][]string{"alpha": commits[:2]}
	digest := "sha256:" + strings.Repeat("ab", 32)
	recorded := []posemodel.ChangeSet{
		{Spec: "alpha", Selector: "trailers:alpha", Commits: commits[:2], DiffDigest: digest, DiffRendering: patchRenderingLegacy},
	}
	deriveChangeSetIDs(recorded)
	got := recordedTrailerPatches(recorded, trailers)
	if got["alpha"].rendering != patchRenderingLegacy || len(got["alpha"].digest) != 32 {
		t.Fatalf("a show/2 set was not reused with its rendering: %+v", got)
	}
	recorded[0].DiffRendering = "show/1"
	if len(recordedTrailerPatches(recorded, trailers)) != 0 {
		t.Fatal("an unknown rendering was reused")
	}
	legacy, err := gitOutputBounded(root, 1<<20, patchShowArgsFor(patchRenderingLegacy, "--format=", commits[1], "--")...)
	if err != nil {
		t.Fatal(err)
	}
	current, err := gitOutputBounded(root, 1<<20, patchShowArgsFor(patchRenderingCompressed, "--format=", commits[1], "--")...)
	if err != nil {
		t.Fatal(err)
	}
	// A binary patch names full objects either way; a text one is
	// abbreviated by show/2 alone.
	abbreviated := regexp.MustCompile(`(?m)^index [0-9a-f]{7,39}\.\.[0-9a-f]{7,39}(\s|$)`)
	if !abbreviated.Match(legacy) || abbreviated.Match(current) {
		t.Fatalf("show/2 must abbreviate and show/3 must not:\nshow/2: %q\nshow/3: %q", legacy, current)
	}
}

// Batch round 15 of pose-patch-rendering-full-index, N3: where the guard
// refuses reuse, a show/2 set still keeps its identity (it is rendered again
// as show/2 and any drift reported), and a show/3 set is read fresh.
func TestARefusedGuardNeverReidentifiesAShow2Set(t *testing.T) {
	root, _ := batchedFixture(t)
	legacy, current := []byte(strings.Repeat("a", 32)), []byte(strings.Repeat("b", 32))
	recorded := map[string]recordedPatch{
		"alpha": {digest: legacy, rendering: patchRenderingLegacy},
		"beta":  {digest: current, rendering: patchRenderingVersion},
	}
	wanted := map[string]bool{"alpha": true, "beta": true}
	var op patchRead
	digests, rendering, pending := op.recordedPatchDecisions(nil, root, nil, recorded, wanted, false, false)
	if string(digests["alpha"]) != string(legacy) || rendering["alpha"] != patchRenderingLegacy {
		t.Fatalf("a show/2 set lost its identity when the guard refused reuse: %v %v", digests, rendering)
	}
	if digests["beta"] != nil || pending["beta"].digest == nil {
		t.Fatal("a show/3 set the guard refused was reused instead of read fresh and settled")
	}
	if len(op.warnings()) == 0 {
		t.Fatal("the show/2 set was kept without being rendered again")
	}
	digests, _, _ = recordedPatchDecisions(nil, root, nil, recorded, wanted, true, false)
	if len(digests) != 2 {
		t.Fatalf("safe reuse kept %d sets, want 2", len(digests))
	}
	if _, set := renderingGitEnv(); set {
		t.Skip("the test environment sets a Git variable")
	}
	t.Setenv("GIT_OPTIONAL_LOCKS", "0")
	if name, set := renderingGitEnv(); set {
		t.Fatalf("%s turned reuse off", name)
	}
}

// Batch round 24, R8Comparison: a show/2 set whose comparison failed is
// reported as an unverified warning of the result, not only as a hint.
func TestAnUnverifiedLegacyDigestIsAWarningOfTheResult(t *testing.T) {
	var hints []string
	warnings := map[string]string{}
	reportPatchRenderingDrift([]string{"alpha\x00object missing", "beta"}, func(h string) { hints = append(hints, h) }, func(f cliout.Finding) { warnings[f.Code] = f.Message })
	if len(hints) != 2 || !strings.Contains(warnings["patch-rendering-unverified"], "alpha") || !strings.Contains(warnings["patch-rendering-drift"], "beta") {
		t.Fatalf("R8Comparison: hints %v, warnings %v", hints, warnings)
	}
}
