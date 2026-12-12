package cli

import (
	"encoding/hex"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 27, N11RecordSelection: with several matching records, the
// digest reused and the identity adopted come from the same one, the first
// valid; a malformed digest is never taken.
func TestBothConsumersTakeTheSameRecord(t *testing.T) {
	commits := []string{"c1"}
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	published := []posemodel.ChangeSet{
		{ID: "bad", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: "sha256:zz"},
		{ID: "first", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("a")},
		{ID: "second", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("b")},
	}
	reused := recordedTrailerPatches(published, map[string][]string{"x": commits})
	set := posemodel.ChangeSet{Spec: "x", Selector: "trailers:x", Commits: commits}
	if !adoptPublishedIdentity(&set, published, "x", true) {
		t.Fatal("no identity was adopted")
	}
	r, ok := reused["x"]
	if !ok || set.ID != "first" || "sha256:"+strings.Repeat("a", 64) != set.DiffDigest || string(r.digest) != string(mustHex(t, strings.Repeat("a", 64))) {
		t.Fatalf("N11RecordSelection: reused %x, adopted %s %s", r.digest, set.ID, set.DiffDigest)
	}
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Batch round 28, N1201: a show/3 record before a show/2 record of the same
// commits does not hide it: both consumers take the show/2 record, with and
// without reuse, so --no-reuse still replays it as show/2.
func TestAShow3RecordDoesNotHideALaterShow2Record(t *testing.T) {
	commits := []string{"c1", "c2"}
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	published := []posemodel.ChangeSet{
		{ID: "show3", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingVersion, DiffDigest: digest("3")},
		{ID: "show2", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("2")},
	}
	reused := recordedTrailerPatches(published, map[string][]string{"x": commits})
	if r := reused["x"]; r.rendering != patchRenderingLegacy || string(r.digest) != string(mustHex(t, strings.Repeat("2", 64))) {
		t.Fatalf("N1201: the reused record is %s %x, not the show/2 one", r.rendering, r.digest)
	}
	for _, safe := range []bool{true, false} {
		set := posemodel.ChangeSet{Spec: "x", Selector: "trailers:x", Commits: commits}
		if !adoptPublishedIdentity(&set, published, "x", safe) || set.ID != "show2" {
			t.Fatalf("N1201 (safe=%v): the adopted identity is %q, not the show/2 record's", safe, set.ID)
		}
	}
}
