package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/version"
)

// A modified build is not a comparable engine identity (spec
// pose-validate-carries-unchanged-checks, review round 2, N4).
func TestEngineIdentityRefusesModifiedBuilds(t *testing.T) {
	info := func(settings ...debug.BuildSetting) *debug.BuildInfo { return &debug.BuildInfo{Settings: settings} }
	cases := []struct {
		name       string
		info       *debug.BuildInfo
		want       string
		verifiable bool
	}{
		{"clean", info(debug.BuildSetting{Key: "vcs.revision", Value: "abc"}, debug.BuildSetting{Key: "vcs.modified", Value: "false"}), version.Version + "+abc", true},
		{"modified", info(debug.BuildSetting{Key: "vcs.revision", Value: "abc"}, debug.BuildSetting{Key: "vcs.modified", Value: "true"}), version.Version + "+abc.dirty", false},
		{"unstamped", info(), version.Version, !version.IsDevelopment()},
	}
	for _, tc := range cases {
		got, verifiable := engineIdentityFrom(tc.info, true)
		if got != tc.want || verifiable != tc.verifiable {
			t.Fatalf("%s: identity %q verifiable %v, want %q %v", tc.name, got, verifiable, tc.want, tc.verifiable)
		}
	}
}

// TestTheEngineIdentityIsTheExecutablesDigest covers spec
// pose-validation-and-review-cost-less R1: the same bytes are one identity
// wherever they live, other bytes another, and an unreadable executable
// falls back to the build information.
func TestTheEngineIdentityIsTheExecutablesDigest(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) func() (string, error) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return func() (string, error) { return path, nil }
	}
	a, copyOfA, b := digestExecutable(write("a", "engine one")), digestExecutable(write("sub-a", "engine one")), digestExecutable(write("b", "engine two"))
	if a == "" || a != copyOfA {
		t.Fatalf("R1: the same bytes in two places are two identities: %q %q", a, copyOfA)
	}
	if a == b {
		t.Fatal("R1: other bytes share the identity")
	}
	if got := digestExecutable(func() (string, error) { return filepath.Join(dir, "missing"), nil }); got != "" {
		t.Fatalf("R1: an unreadable executable has a digest: %q", got)
	}
	if runtime.GOOS == "linux" {
		identity, ok := engineIdentity()
		if !ok || !strings.HasPrefix(identity, version.Version+"+sha256:") {
			t.Fatalf("R1: the running engine's identity is %q (%v)", identity, ok)
		}
	}
	// Without build information, a development version names no code
	// (batch round 46, F2).
	if _, ok := engineIdentityFrom(nil, false); ok == version.IsDevelopment() {
		t.Fatal("F2: a version without build information was taken as comparable")
	}
}

// TestTheDigestIsOfTheRunningImage covers batch round 46, F1: on Linux the
// digest is read through /proc/self/exe, which stays on the running image
// when another file is put at the executable's path.
func TestTheDigestIsOfTheRunningImage(t *testing.T) {
	if runtime.GOOS != "linux" {
		if path, err := engineExecutable(); err == nil {
			t.Fatalf("F1: %s names the running image by its path", path)
		}
		if heldEngineExecutable == nil {
			t.Fatal("N1: no executable was held from the start")
		}
		if _, ok := executableDigest(); !ok {
			t.Fatal("N1: the held executable was not digested")
		}
		return
	}
	path, err := engineExecutable()
	if err != nil || path != "/proc/self/exe" {
		t.Fatalf("F1: the running image is named %q (%v)", path, err)
	}
}

// TestTheHeldExecutableIsDigestedFromItsHandle covers batch round 47, cost
// N1: outside Linux the digest is read through the handle opened at the
// start, so a file put at the path later is not what is hashed, and the
// same bytes give the same digest.
func TestTheHeldExecutableIsDigestedFromItsHandle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pose")
	if err := os.WriteFile(path, []byte("engine one"), 0o755); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	orig := heldImageMayNotBeTheRunningOne
	t.Cleanup(func() { heldImageMayNotBeTheRunningOne = orig })
	heldImageMayNotBeTheRunningOne = func(os.FileInfo) bool { return false }
	held.Seek(3, io.SeekStart)
	want := sha256.Sum256([]byte("engine one"))
	if got := digestHeldExecutable(held); got != hex.EncodeToString(want[:]) {
		t.Fatalf("N1: the held file's digest is %q", got)
	}
	// Windows refuses to rename a file held open without delete sharing,
	// which is the guarantee there (batch round 48, cost N3).
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("engine two"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := digestHeldExecutable(held); got != hex.EncodeToString(want[:]) {
		t.Fatalf("N1: a file put at the path later was hashed: %q", got)
	}
	if digestHeldExecutable(nil) != "" {
		t.Fatal("N1: no held file gave a digest")
	}
}

// TestAHeldImageChangedAfterTheStartIsNotCompared covers batch round 48,
// cost N2: a held file that changed at or after the process started may be
// a replacement, and gives no digest; one older than the start does.
func TestAHeldImageChangedAfterTheStartIsNotCompared(t *testing.T) {
	start := time.Date(2026, 12, 15, 10, 0, 0, 500_000_000, time.UTC)
	if replacedAtOrAfter(start.Add(-2*time.Second), start) {
		t.Fatal("N2: a file older than the start was taken as a replacement")
	}
	if replacedAtOrAfter(start.Add(-time.Millisecond), start) {
		t.Fatal("N2: an engine built a moment before it started was taken as a replacement")
	}
	if !replacedAtOrAfter(start.Add(time.Second), start) || !replacedAtOrAfter(start, start) {
		t.Fatal("N2: a file changed at or after the start was compared")
	}
	path := filepath.Join(t.TempDir(), "pose")
	if err := os.WriteFile(path, []byte("engine"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	orig := heldImageMayNotBeTheRunningOne
	t.Cleanup(func() { heldImageMayNotBeTheRunningOne = orig })
	heldImageMayNotBeTheRunningOne = func(os.FileInfo) bool { return true }
	if digestHeldExecutable(f) != "" {
		t.Fatal("N2: an uncertain held image was digested")
	}
}
