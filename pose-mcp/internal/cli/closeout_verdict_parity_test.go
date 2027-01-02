package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-closeout-verdict-reused-by-input-digest R4 (batch review round 3,
// missing-parity-test): through the production gate, a warm run reuses the
// verdicts a cold run recorded and reports what --no-reuse reports; a changed
// input is verified again and matches --no-reuse.
func TestCloseoutVerdictReuseMatchesNoReuseThroughTheGate(t *testing.T) {
	isolateCloseoutVerdictKey(t)
	root := d7CLIApprovedScopes(t)
	run := func(noReuse bool) (int, string, []string) {
		t.Helper()
		var out, errOut bytes.Buffer
		var notes []string
		checker := &nativeChecker{root: root, files: pose.NativeFiles(), mode: "strict", stdout: &out, out: render(&out, &errOut), noReuse: noReuse}
		checker.timings = func(line string) { notes = append(notes, line) }
		checker.checkReviewCloseout()
		return checker.errors, out.String() + errOut.String(), notes
	}
	reused := func(notes []string) string {
		for _, note := range notes {
			if strings.Contains(note, "scope(s) reused") {
				return note
			}
		}
		return ""
	}
	coldErrors, cold, coldNotes := run(false)
	if coldErrors != 0 || !strings.Contains(reused(coldNotes), "0 of 2") {
		t.Fatalf("cold run: %d %s %v", coldErrors, cold, coldNotes)
	}
	warmErrors, warm, warmNotes := run(false)
	if warmErrors != 0 || warm != cold || !strings.Contains(reused(warmNotes), "2 of 2") {
		t.Fatalf("warm run did not reuse both verdicts with the same report: %d %q %v", warmErrors, warm, warmNotes)
	}
	fullErrors, full, _ := run(true)
	if fullErrors != warmErrors || full != warm {
		t.Fatalf("--no-reuse reports otherwise: %d %q, reuse %d %q", fullErrors, full, warmErrors, warm)
	}
	// A changed input is a miss, verified in full.
	records, _ := filepath.Glob(filepath.Join(root, ".pose", "reviews", "*.md"))
	if len(records) == 0 {
		t.Fatal("the fixture has no review record to change")
	}
	if err := os.WriteFile(records[0], []byte("not a review record\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changedErrors, changed, changedNotes := run(false)
	againErrors, again, _ := run(true)
	if changedErrors == 0 || changedErrors != againErrors || changed != again || strings.Contains(reused(changedNotes), "2 of 2") {
		t.Fatalf("a changed input was not verified again: reuse %d %q %v; --no-reuse %d %q", changedErrors, changed, changedNotes, againErrors, again)
	}
}

// isolateCloseoutVerdictKey keeps the authentication key in a test directory
// on every platform: os.UserConfigDir reads XDG_CONFIG_HOME or HOME on Unix
// and AppData on Windows (batch review round 3, windows-test-config).
func isolateCloseoutVerdictKey(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("APPDATA", dir)
}

// Batch review round 3, key-trust-boundary: a key open to others, a link, or
// a key directory inside the project is not used.
func TestCloseoutVerdictKeyIsTrustedOnlyWhenPrivate(t *testing.T) {
	isolateCloseoutVerdictKey(t)
	root := t.TempDir()
	key := closeoutVerdictKey(root)
	if len(key) != 32 {
		t.Fatalf("no key was created: %d bytes", len(key))
	}
	dir, _ := os.UserConfigDir()
	path := filepath.Join(dir, "pose", "closeout-verdict-cache.key")
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := closeoutVerdictKey(root); got != nil && runtime.GOOS != "windows" {
		t.Fatal("a key readable by others was used")
	}
	os.Remove(path)
	target := filepath.Join(t.TempDir(), "planted.key")
	os.WriteFile(target, bytes.Repeat([]byte{7}, 32), 0o600)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if got := closeoutVerdictKey(root); got != nil {
		t.Fatal("a linked key was used")
	}
	os.Remove(path)
	if got := closeoutVerdictKey(dir); got != nil {
		t.Fatal("a key inside the project was used")
	}
}

// Batch review round 6, F1: a catalogue record whose bytes change with its
// size and modification time restored changes the digest; a non-regular
// record disables reuse.
func TestCatalogueDigestReadsRecordBytes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "rvb-a.json")
	os.WriteFile(path, []byte(`{"verdict":"approved"}`), 0o644)
	stamp := time.Unix(1700000000, 0)
	os.Chtimes(path, stamp, stamp)
	digest := func() string {
		h := sha256.New()
		if !writeCatalogueDigest(pose.NativeFiles(), h, dir) {
			return "none"
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	before := digest()
	os.WriteFile(path, []byte(`{"verdict":"rejected"}`), 0o644)
	os.Chtimes(path, stamp, stamp)
	if after := digest(); after == before {
		t.Fatal("a record rewritten with the same size and time kept the digest")
	}
	// Batch round 14, N17: a directory, which fresh discovery skips, is
	// skipped here too.
	withDir := digest()
	if err := os.Mkdir(filepath.Join(dir, "nested.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := digest(); got == "none" || got != withDir {
		t.Fatalf("a directory named like a record changed the digest: %s", got)
	}
	os.Symlink(path, filepath.Join(dir, "rvb-b.json"))
	if digest() != "none" {
		t.Fatal("a linked record allowed reuse")
	}
}

// Batch review round 6, F7: a verdict is reused only before its valid_until,
// and one without it is reused for as long as its reads hold.
func TestCloseoutVerdictIsNotReusedPastItsClockHorizon(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		until   time.Time
		expired bool
	}{{now.Add(-time.Second), true}, {now, true}, {now.Add(time.Second), false}, {time.Time{}, false}} {
		if got := closeoutVerdictExpired(c.until, now); got != c.expired {
			t.Errorf("valid_until %v at %v: expired = %v, want %v", c.until, now, got, c.expired)
		}
	}
	// The scope record keeps the closure's valid_until through save's
	// compaction, so a reloaded verdict carries it.
	cache := &closeoutVerdictCache{Scopes: map[string]closeoutVerdictScope{}, index: map[string]int{}}
	cache.record("spec:a", pose.ReadClosure{ValidUntil: now}, time.Now())
	if !cache.Scopes["spec:a"].ValidUntil.Equal(now) {
		t.Fatal("the scope record lost its valid_until")
	}
}
