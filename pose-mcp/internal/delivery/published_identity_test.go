package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Batch round 27, N11RecordSelection: with several matching records, the
// digest reused and the identity adopted come from the same one, the first
// valid; a malformed digest is never taken.
func TestBothConsumersTakeTheSameRecord(t *testing.T) {
	commits := []string{"c1"}
	digest := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	published := []ChangeSet{
		{ID: "bad", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: "sha256:zz"},
		{ID: "first", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("a")},
		{ID: "second", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("b")},
	}
	deriveChangeSetIDs(published)
	reused := recordedTrailerPatches(published, map[string][]string{"x": commits})
	set := ChangeSet{Spec: "x", Selector: "trailers:x", Commits: commits}
	if !adoptPublishedIdentity(&set, published, "x", true) {
		t.Fatal("no identity was adopted")
	}
	r, ok := reused["x"]
	if !ok || set.ID != published[1].ID || "sha256:"+strings.Repeat("a", 64) != set.DiffDigest || string(r.digest) != string(mustHex(t, strings.Repeat("a", 64))) {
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
	published := []ChangeSet{
		{ID: "show3", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingVersion, DiffDigest: digest("3")},
		{ID: "show2", Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: digest("2")},
	}
	deriveChangeSetIDs(published)
	reused := recordedTrailerPatches(published, map[string][]string{"x": commits})
	if r := reused["x"]; r.rendering != patchRenderingLegacy || string(r.digest) != string(mustHex(t, strings.Repeat("2", 64))) {
		t.Fatalf("N1201: the reused record is %s %x, not the show/2 one", r.rendering, r.digest)
	}
	for _, safe := range []bool{true, false} {
		set := ChangeSet{Spec: "x", Selector: "trailers:x", Commits: commits}
		if !adoptPublishedIdentity(&set, published, "x", safe) || set.ID != published[1].ID {
			t.Fatalf("N1201 (safe=%v): the adopted identity is %q, not the show/2 record's", safe, set.ID)
		}
	}
}

// deriveChangeSetIDs gives each synthetic record the id its own spec, range
// and digest derive, as a published index holds it: a record whose id does
// not name its digest is never reused (batch round 29, Tuple13). A digest
// that is not a well-formed sha256 keeps its id.
func deriveChangeSetIDs(sets []ChangeSet) {
	for i := range sets {
		if raw, ok := recordedDiffDigest(sets[i]); ok {
			sum := sha256.Sum256([]byte(sets[i].Spec + "\x00" + sets[i].ResolvedBase + "\x00" + sets[i].ResolvedHead + "\x00" + hex.EncodeToString(raw)))
			sets[i].ID = "cs-" + hex.EncodeToString(sum[:6])
		}
	}
}

// Batch round 29, Tuple13: a record whose digest was changed without its id
// is reused by neither consumer.
func TestARecordWhoseIDDoesNotNameItsDigestIsNotReused(t *testing.T) {
	commits := []string{"c1"}
	published := []ChangeSet{{Spec: "x", Selector: "trailers:x", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: "sha256:" + strings.Repeat("a", 64)}}
	deriveChangeSetIDs(published)
	published[0].DiffDigest = "sha256:" + strings.Repeat("b", 64)
	if got := recordedTrailerPatches(published, map[string][]string{"x": commits}); len(got) != 0 {
		t.Fatalf("Tuple13: the index reused an inconsistent record: %v", got)
	}
	set := ChangeSet{ID: "cs-fresh", Spec: "x", Selector: "trailers:x", Commits: commits}
	if adoptPublishedIdentity(&set, published, "x", true) || set.ID != "cs-fresh" {
		t.Fatalf("Tuple13: artifact-check adopted an inconsistent record: %+v", set)
	}
}

func TestTrailerRangeAndOrigin(t *testing.T) {
	root, _ := batchedFixture(t)
	head := artifactGit(t, root, "rev-parse", "HEAD")
	parent := artifactGit(t, root, "rev-parse", "HEAD^")
	lists := map[string][]string{"x": {head}}
	sets := []ChangeSet{{Spec: "x", Selector: "trailers:x", Commits: lists["x"], ResolvedBase: head, ResolvedHead: head, DiffDigest: "sha256:" + strings.Repeat("ab", 32), DiffRendering: patchRenderingVersion}}
	deriveChangeSetIDs(sets)
	fresh := sets[0]
	fresh.ResolvedBase = parent
	if len(at(root).boundTrailerRecords(sets, lists)) != 0 || adoptPublishedIdentity(&fresh, sets, "x", true) {
		t.Fatal("accepted self-consistent false range")
	}
	sets[0].ResolvedBase = parent
	deriveChangeSetIDs(sets)
	for _, origin := range []string{"", guardedPatchOrigin} {
		sets[0].DiffOrigin = origin
		chosen := recordedTrailerPatches(at(root).boundTrailerRecords(sets, lists), lists)
		d, _, pending := (&Collector{Repository: at(root)}).recordedPatchDecisions(nil, chosen, map[string]bool{"x": true}, true, false)
		if (d["x"] != nil) != (origin != "") || (pending["x"].digest != nil) != (origin == "") {
			t.Fatal("origin", origin, d, pending)
		}
	}
}

// Batch round 23, R7Parity and R7Tuple: artifact-check takes the published
// identity as the index does, with the digest it was made of.
func TestArtifactCheckAdoptsThePublishedIdentityAsTheIndexDoes(t *testing.T) {
	commits := []string{"a1", "b2"}
	legacy := ChangeSet{ID: "cs-legacy", Spec: "alpha", Selector: "trailer", Commits: commits, DiffRendering: patchRenderingLegacy, DiffDigest: "sha256:" + strings.Repeat("1", 64)}
	current := legacy
	current.ID, current.DiffRendering, current.DiffDigest = "cs-current", patchRenderingVersion, "sha256:"+strings.Repeat("3", 64)
	pair := []ChangeSet{legacy, current}
	deriveChangeSetIDs(pair)
	legacy, current = pair[0], pair[1]
	fresh := func() ChangeSet {
		return ChangeSet{ID: "cs-fresh", Spec: "alpha", Selector: "trailer", Commits: commits, DiffRendering: patchRenderingVersion, DiffDigest: "sha256:" + strings.Repeat("f", 64)}
	}
	// The guard refuses reuse: a show/2 set keeps its identity and digest.
	set := fresh()
	if !adoptPublishedIdentity(&set, []ChangeSet{legacy}, "alpha", false) || set.ID != legacy.ID || set.DiffDigest != legacy.DiffDigest || set.DiffRendering != patchRenderingLegacy {
		t.Fatalf("R7Parity/R7Tuple: a show/2 set under a refusing guard: %+v", set)
	}
	// The guard refuses reuse: a show/3 set is read fresh, as the index reads it.
	set = fresh()
	if adoptPublishedIdentity(&set, []ChangeSet{current}, "alpha", false) || set.ID != "cs-fresh" {
		t.Fatalf("R7Parity: a show/3 set was adopted under a refusing guard: %+v", set)
	}
	// Reuse is safe: the show/3 identity comes with its recorded digest.
	set = fresh()
	if !adoptPublishedIdentity(&set, []ChangeSet{current}, "alpha", true) || set.ID != current.ID || set.DiffDigest != current.DiffDigest {
		t.Fatalf("R7Tuple: the identity came without its digest: %+v", set)
	}
}
