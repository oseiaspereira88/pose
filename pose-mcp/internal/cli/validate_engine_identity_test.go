package cli

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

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
	identity, ok := engineIdentity()
	if !ok || !strings.HasPrefix(identity, version.Version+"+sha256:") {
		t.Fatalf("R1: the running engine's identity is %q (%v)", identity, ok)
	}
}
