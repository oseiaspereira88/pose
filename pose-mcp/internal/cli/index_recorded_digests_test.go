package cli

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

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

// R3: a spec keeps the published patch digest only when its ordered trailer
// commits are exactly those of its recorded change set, and never under
// --no-reuse.
func TestRecordedTrailerPatchDigestsReuseOnlyTheSameList(t *testing.T) {
	digest := "sha256:" + hex.EncodeToString(bytes.Repeat([]byte{7}, 32))
	recorded := []posemodel.ChangeSet{
		{Spec: "alpha", Selector: "trailers:alpha", Commits: []string{"a1", "a2"}, DiffDigest: digest},
		{Spec: "beta", Selector: "trailers:beta", Commits: []string{"b1"}, DiffDigest: digest},
		{Spec: "gamma", Selector: "range:x..y", Commits: []string{"g1"}, DiffDigest: digest},
	}
	trailers := map[string][]string{"alpha": {"a1", "a2"}, "beta": {"b1", "b2"}, "gamma": {"g1"}}
	got := recordedTrailerPatchDigests(recorded, trailers)
	if len(got) != 1 || got["alpha"] == nil {
		t.Fatalf("reused: %v", got)
	}
	defer patchDigestReuseDisabled.Hold()()
	if got := recordedTrailerPatchDigests(recorded, trailers); len(got) != 0 {
		t.Fatalf("--no-reuse reused: %v", got)
	}
}
