package cli

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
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
	reads := 0
	stream := func(limit int, sink io.Writer, args ...string) error {
		reads++
		commits := []string{}
		for _, a := range args[4:] {
			if a != "--" {
				commits = append(commits, a)
			}
		}
		// More than two commits, or any read holding the large fifth one,
		// passes its own limit.
		if len(commits) > 2 {
			return errors.New("past its own limit")
		}
		for _, c := range commits {
			if c == shas[4] {
				return errors.New("past its own limit")
			}
		}
		for _, c := range commits {
			fmt.Fprintf(sink, "\x00POSE-COMMIT %s\x00\n\npatch-%s", c, c)
		}
		return nil
	}
	patches := batchedCommitPatches(stream, shas)
	if len(patches) != 4 || patches[shas[4]] != nil || !bytes.Equal(patches[shas[0]], []byte("patch-"+shas[0])) {
		t.Fatalf("patches: %d %v (reads %d)", len(patches), patches, reads)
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
	patchDigestReuseDisabled.Store(true)
	defer patchDigestReuseDisabled.Store(false)
	if got := recordedTrailerPatchDigests(recorded, trailers); len(got) != 0 {
		t.Fatalf("--no-reuse reused: %v", got)
	}
}
