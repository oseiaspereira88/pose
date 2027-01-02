package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 14, N6: a verdict is judged at a clock, recorded with it, and
// not reused by a run whose clock reads earlier.
func TestAVerdictFromALaterClockIsVerifiedAgain(t *testing.T) {
	t.Parallel()
	c := &closeoutVerdictCache{Scopes: map[string]closeoutVerdictScope{}, index: map[string]int{}}
	c.record("spec:a", pose.ReadClosure{}, time.Now())
	if c.Scopes["spec:a"].JudgedAt.IsZero() {
		t.Fatal("the verdict was recorded without the clock it was judged at")
	}
	// One read that replays: only the clock can set the verdict aside.
	root := t.TempDir()
	path := filepath.Join(root, "read.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("x"))
	c.Items = []pose.ReadClosureItem{{Kind: "file", Path: path, Digest: hex.EncodeToString(sum[:])}}
	replayer := pose.NewReadClosureReplayer(root)
	c.Scopes["spec:a"] = closeoutVerdictScope{Items: []int{0}, JudgedAt: time.Now().Add(-time.Minute)}
	if !c.holds("spec:a", replayer) {
		t.Fatal("the fixture's verdict does not replay")
	}
	c.Scopes["spec:a"] = closeoutVerdictScope{Items: []int{0}, JudgedAt: time.Now().Add(time.Hour)}
	if c.holds("spec:a", replayer) {
		t.Fatal("a verdict judged an hour ahead of this clock was reused")
	}
	c.Scopes["spec:a"] = closeoutVerdictScope{Items: []int{0}}
	if c.holds("spec:a", replayer) {
		t.Fatal("a verdict without the clock it was judged at was reused")
	}
}

// Batch round 14, N13, N19 and N24: --timings can say why nothing was
// reused and why no record was kept.
func TestTheVerdictCacheSaysWhyItReusedOrKeptNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if c := loadCloseoutVerdictCache(root, ""); c.miss == "" {
		t.Fatal("N19: an empty context gave no reason")
	}
	c := &closeoutVerdictCache{Scopes: map[string]closeoutVerdictScope{"spec:a": {Items: []int{}, JudgedAt: time.Now().Add(time.Hour)}}, index: map[string]int{}}
	c.holds("spec:a", nil)
	if got := c.missSummary(); got != "0 set aside by a read that changed, 1 by the clock" {
		t.Fatalf("N24: the misses are summarised as %q", got)
	}
	if why := c.save(root); why == "" {
		t.Fatal("N13: a record that was not kept gave no reason")
	}
}

// Batch round 15, ClockInterval: the verdict carries the clock its
// verification began at, not one read after it.
func TestAVerdictKeepsTheClockItsVerificationBeganAt(t *testing.T) {
	t.Parallel()
	c := &closeoutVerdictCache{Scopes: map[string]closeoutVerdictScope{}, index: map[string]int{}}
	began := time.Now().Add(-time.Minute).UTC()
	c.record("spec:a", pose.ReadClosure{}, began)
	if got := c.Scopes["spec:a"].JudgedAt; !got.Equal(began) {
		t.Fatalf("judged at %v, want the start of the verification %v", got, began)
	}
}

// Batch round 19, N1001: a verification whose pinned clock is later than the
// clock it ended at records no verdict.
func TestAVerdictIsNotRecordedBeforeAClockItPinned(t *testing.T) {
	t.Parallel()
	if !verdictRecordable(time.Unix(100, 0), time.Unix(200, 0), pose.ReadClosure{JudgedAt: time.Unix(150, 0)}) {
		t.Fatal("an ordinary verification was not recordable")
	}
	if verdictRecordable(time.Unix(100, 0), time.Unix(140, 0), pose.ReadClosure{JudgedAt: time.Unix(150, 0)}) {
		t.Fatal("a verdict was recorded at a clock earlier than one its verification pinned")
	}
	if verdictRecordable(time.Unix(100, 0), time.Unix(90, 0), pose.ReadClosure{}) {
		t.Fatal("a verdict was recorded after the clock went back during its verification")
	}
}
