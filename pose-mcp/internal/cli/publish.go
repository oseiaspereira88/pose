package cli

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// publishRunner runs one step's program in dir and returns its exit code and
// combined output; tests replace it.
var publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil {
		return 0, out.String()
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), out.String()
	}
	return -1, out.String() + err.Error()
}

// cmdPublish runs, in order, the build, pose validate --strict, pose
// lint-spec of the spec, the commit of the regenerated index, pose check
// --strict and the push, and stops at the first step that fails, naming it
// (spec pose-operator-scripts-become-verbs R1).
func cmdPublish(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose publish [--spec <slug>] [--remote <name>]"
	slug, remote := "", "origin"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--spec", "--remote":
			if i+1 >= len(args) {
				return usageError(stderr, usage)
			}
			i++
			if args[i-1] == "--spec" {
				slug = args[i]
			} else {
				remote = args[i]
			}
		default:
			return usageError(stderr, usage)
		}
	}
	if slug != "" && posemodel.ValidateSlug(slug) != nil {
		return usageError(stderr, "pose publish: invalid spec slug")
	}
	if strings.HasPrefix(remote, "-") || remote == "" {
		return usageError(stderr, "pose publish: invalid remote")
	}
	r := render(stdout, stderr)
	return publishSteps(root, slug, remote, r)
}

type publishReporter interface {
	ContractLine(string)
	Failure(string)
}

func publishSteps(root, slug, remote string, r publishReporter) int {
	fail := func(step string, code int, out string) int {
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) > 12 {
			lines = lines[len(lines)-12:]
		}
		r.Failure(fmt.Sprintf("pose publish: step %s failed (exit %d); nothing after it ran\n%s", step, code, strings.Join(lines, "\n")))
		return 1
	}
	ok := func(step string) { r.ContractLine("publish.step." + step + "=ok") }

	// The build: in a repository that holds the engine, the binary is built
	// from it and every later step runs that binary; elsewhere the running
	// engine is the one.
	bin, err := os.Executable()
	if err != nil {
		return fail("build", -1, err.Error())
	}
	module := filepath.Join(root, "pose-mcp")
	if _, err := os.Stat(filepath.Join(module, "cmd", "pose")); err == nil {
		dir, err := os.MkdirTemp("", "pose-publish-")
		if err != nil {
			return fail("build", -1, err.Error())
		}
		defer os.RemoveAll(dir)
		bin = filepath.Join(dir, "pose")
		if code, out := publishRunner(module, nil, "go", "build", "-o", bin, "./cmd/pose"); code != 0 {
			return fail("build", code, out)
		}
		ok("build")
	} else {
		r.ContractLine("publish.step.build=skipped (no engine source in this repository)")
	}
	pose := func(step string, args ...string) bool {
		code, out := publishRunner(root, nil, bin, args...)
		if code != 0 {
			fail(step, code, out)
			return false
		}
		ok(step)
		return true
	}
	if !pose("validate", "validate", "--strict") {
		return 1
	}
	if slug != "" && !pose("lint-spec", "lint-spec", slug) {
		return 1
	}
	if !pose("index", "index") {
		return 1
	}
	git := func(args ...string) (int, string) {
		out, err := posemodel.RawGit(append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				return exit.ExitCode(), string(out)
			}
			return -1, string(out) + err.Error()
		}
		return 0, string(out)
	}
	indexDir := filepath.ToSlash(posemodel.InstanceRel(root, "indexes"))
	if code, out := git("status", "--porcelain", "--", indexDir); code != 0 {
		return fail("index-commit", code, out)
	} else if strings.TrimSpace(out) != "" {
		if slug == "" {
			return fail("index-commit", 1, "the index changed: name the spec it belongs to with --spec, so its commit carries the trailer")
		}
		if code, out := git("add", "-A", "--", indexDir); code != 0 {
			return fail("index-commit", code, out)
		}
		if code, out := git("commit", "-q", "-m", "chore(pose): index "+slug, "-m", "POSE-Spec: "+slug, "--", indexDir); code != 0 {
			return fail("index-commit", code, out)
		}
		ok("index-commit")
	} else {
		r.ContractLine("publish.step.index-commit=skipped (the index did not change)")
	}
	if !pose("check", "check", "--strict") {
		return 1
	}
	code, branch := git("symbolic-ref", "--short", "-q", "HEAD")
	branch = strings.TrimSpace(branch)
	if code != 0 || branch == "" {
		return fail("push", code, "HEAD is detached: check out the branch to publish")
	}
	if code, out := git("push", "-q", remote, "HEAD:refs/heads/"+branch); code != 0 {
		return fail("push", code, out)
	}
	ok("push")
	return 0
}
