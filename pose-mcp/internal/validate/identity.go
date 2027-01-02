package validate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
)

// Build names a version of the engine; a development version names no code.
type Build struct {
	Version     string
	Development bool
}

// Identity names the engine that ran a validation: its version
// plus the sha256 of the running executable. The same bytes are the same
// engine whatever commit or directory built them, and other code never shares
// the identity; a build of the engine's source with -trimpath -buildvcs=false
// gives the same bytes (spec pose-validation-and-review-cost-less R1). Without
// a readable executable, the identity is the version plus the VCS revision the
// binary records, as before (spec pose-validate-carries-unchanged-checks R2).
// The second answer is whether the identity can be compared.
func (b Build) Identity() (string, bool) {
	if digest, ok := executableDigest(); ok {
		return b.Version + "+sha256:" + digest, true
	}
	return b.from(debug.ReadBuildInfo())
}

// engineExecutable names the running image by a handle that stays on it: on
// Linux, /proc/self/exe opens the file the process was started from even after
// another file is put at its path (spec pose-validation-and-review-cost-less
// R1, batch round 46 F1). Elsewhere no file names the running image beyond
// doubt, so none is named, and a development build there is not comparable:
// its validation runs whole (decided by the maintainer, batch round 49, cost
// N1). A test names another.
var engineExecutable = func() (string, error) {
	if runtime.GOOS == "linux" {
		return "/proc/self/exe", nil
	}
	return "", errors.New("no file names the running image beyond doubt outside Linux")
}

var (
	executableDigestOnce  sync.Once
	executableDigestValue string
)

// executableDigest is the hex sha256 of the running executable, read once.
func executableDigest() (string, bool) {
	executableDigestOnce.Do(func() { executableDigestValue = digestExecutable(engineExecutable) })
	return executableDigestValue, executableDigestValue != ""
}

// digestExecutable reads the file exe names and returns its hex sha256, or
// "" when it cannot be read.
func digestExecutable(exe func() (string, error)) string {
	path, err := exe()
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// from builds the identity from build information. A build of a
// modified tree is not verifiable: two such builds at one revision share an
// identity while their code differs (review round 2, N4).
func (b Build) from(info *debug.BuildInfo, ok bool) (string, bool) {
	identity := b.Version
	if !ok || info == nil {
		// No build information names no code either (batch round 46, F2).
		return identity, !b.Development
	}
	revision, modified := "", false
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision != "" {
		identity += "+" + revision
		if modified {
			identity += ".dirty"
		}
		return identity, !modified
	}
	// A development version without a revision names no code: two such
	// builds share it while their code differs (spec
	// pose-validation-and-review-cost-less R1).
	return identity, !b.Development
}
