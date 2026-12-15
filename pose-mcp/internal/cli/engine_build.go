package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// engineBuildArgs are the go arguments that build the engine's command at
// bin from its module. Without the build directory's paths and VCS stamp in
// it, the same source gives the same bytes wherever it is checked out, so the
// engine identity a validation records is the same for two builds of one
// source (spec pose-validation-and-review-cost-less R1 and R2).
// engineBinaryName is the file the engine is built to in a scratch
// directory: os/exec starts a program on Windows only with an extension of
// PATHEXT, so there it is pose.exe (batch round 48, cost N1).
func engineBinaryName(goos string) string {
	if goos == "windows" {
		return "pose.exe"
	}
	return "pose"
}

func engineBuildArgs(bin string) []string {
	return []string{"build", "-trimpath", "-buildvcs=false", "-o", bin, "./cmd/pose"}
}

// buildEngineAt builds the engine of the repository at root into scratch,
// when root holds its source, and returns the binary. A root without the
// engine's source returns "" and no failure; a source that cannot be
// inspected, or a build that fails, is a failure with its output.
func buildEngineAt(root, scratch string) (string, int, string) {
	module := filepath.Join(root, "pose-mcp")
	if _, err := os.Stat(filepath.Join(module, "cmd", "pose")); errors.Is(err, fs.ErrNotExist) {
		return "", 0, ""
	} else if err != nil {
		return "", -1, "the engine source cannot be inspected: " + err.Error()
	}
	// Absolute, so the build that runs in the module and the step that runs
	// in the repository name one file when TMPDIR is relative (batch round
	// 54, cost N8).
	bin, err := filepath.Abs(filepath.Join(scratch, engineBinaryName(runtime.GOOS)))
	if err != nil {
		return "", -1, "the engine's scratch cannot be named: " + err.Error()
	}
	if code, out := publishRunner(module, nil, "go", engineBuildArgs(bin)...); code != 0 {
		return "", code, out
	}
	return bin, 0, ""
}
