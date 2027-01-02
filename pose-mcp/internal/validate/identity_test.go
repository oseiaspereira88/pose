package validate

import (
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

var build = Build{Version: "1.2.3-dev", Development: true}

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
		{"clean", info(debug.BuildSetting{Key: "vcs.revision", Value: "abc"}, debug.BuildSetting{Key: "vcs.modified", Value: "false"}), build.Version + "+abc", true},
		{"modified", info(debug.BuildSetting{Key: "vcs.revision", Value: "abc"}, debug.BuildSetting{Key: "vcs.modified", Value: "true"}), build.Version + "+abc.dirty", false},
		{"unstamped", info(), build.Version, !build.Development},
	}
	for _, tc := range cases {
		got, verifiable := build.from(tc.info, true)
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
	// Linux names the running image at /proc/self/exe; where that cannot be
	// read, R1 falls back to the version alone (batch round 55, N9).
	if _, err := os.Stat("/proc/self/exe"); runtime.GOOS == "linux" && err == nil {
		identity, ok := build.Identity()
		if !ok || !strings.HasPrefix(identity, build.Version+"+sha256:") {
			t.Fatalf("R1: the running engine's identity is %q (%v)", identity, ok)
		}
	}
	// Without build information, a development version names no code
	// (batch round 46, F2).
	if _, ok := build.from(nil, false); ok == build.Development {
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
		if _, ok := executableDigest(); ok {
			t.Fatal("N1: a digest was taken outside Linux")
		}
		return
	}
	path, err := engineExecutable()
	if err != nil || path != "/proc/self/exe" {
		t.Fatalf("F1: the running image is named %q (%v)", path, err)
	}
}
