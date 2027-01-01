package delivery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// patchReuseIsSafe reports that a digest recorded for a commit list still
// equals a fresh patch read: no promisor configuration (a historical blob
// could be missing), no shallow boundary, and no attributes outside the
// commit — git show reads the worktree's .gitattributes (ignored ones too),
// info/attributes, core.attributesFile or its default user file, and the
// system file for every commit it renders. False when that cannot be
// established (batch review rounds 8 and 9).
func (r Repository) patchReuseIsSafe() bool {
	_, safe := r.patchReuseState()
	return safe
}

// patchReuseState is patchReuseIsSafe with a fingerprint of the state it
// read: the matching configuration and, for every attribute file it
// consulted and the directory holding it, whether it exists, its size, mode
// and modification time. A directory's time moves when an entry is created
// or removed in it, so two equal fingerprints taken at an operation's start
// and end bind the guard to the operation, not to one instant (batch round 24
// of pose-patch-rendering-full-index, N1).
func (r Repository) patchReuseState() (string, bool) {
	var print strings.Builder
	// Any Git variable of the environment outside a short list that cannot
	// change what git show renders turns reuse off: rounds 10 to 14 found
	// one such variable after another (GIT_ATTR_SOURCE, GIT_CONFIG,
	// GIT_DIFF_OPTS, GIT_LITERAL_PATHSPECS, a malformed GIT_ATTR_NOSYSTEM),
	// so the class is closed instead of the instances (batch round 14).
	if _, set := renderingGitEnv(); set {
		return print.String(), false
	}
	// An attribute source chosen by the environment replaces the worktree's
	// for every rendering (batch review round 10, N5).
	if os.Getenv("GIT_ATTR_SOURCE") != "" {
		return print.String(), false
	}
	// GIT_CONFIG makes git config read another file than every other Git
	// command reads (batch review round 11, config-selector-mismatch).
	// Set at all, even empty, it selects a file (round 12, N2); and
	// GIT_DIFF_OPTS changes the context lines git show prints (round 12, N3).
	if _, set := os.LookupEnv("GIT_CONFIG"); set {
		return print.String(), false
	}
	if _, set := os.LookupEnv("GIT_DIFF_OPTS"); set {
		return print.String(), false
	}
	// A diff driver's own settings (diff.<driver>.binary, .xfuncname,
	// .wordregex, …) apply even without an attribute for the driver named
	// default, and --no-ext-diff and --no-textconv do not reach them: any
	// three-part diff key turns reuse off (batch round 15: diff.default.binary
	// changed a show/3 digest the guard did not see).
	cfg, err := r.output(1<<20, "config", "--get-regexp", `^(extensions\.partialclone|remote\..*\.partialclonefilter|remote\..*\.promisor|core\.attributesfile|diff\..+\..+)$`)
	print.WriteString("config\x00")
	print.Write(cfg)
	// git config exits 1 when no key matches: that is the answer "none".
	if err != nil && !gitExitedOne(err) {
		return print.String(), false
	}
	for _, line := range strings.Split(string(cfg), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 1 {
			continue
		}
		// A promisor set to any value but a false one is a promisor (Git
		// reads yes, on, 1 and true alike).
		if strings.HasSuffix(fields[0], ".promisor") && len(fields) == 2 {
			switch strings.ToLower(fields[1]) {
			case "false", "no", "off", "0":
				continue
			}
		}
		return print.String(), false
	}
	// The depth is read through the operation, as the rest of the
	// collection reads it (batch review round 11, shallow-memo-mismatch).
	if depth, err := r.output(4096, "rev-parse", "--is-shallow-repository"); err != nil || strings.TrimSpace(string(depth)) != "false" {
		return print.String(), false
	}
	// An external attribute source already rules out reuse. Avoid listing
	// the worktree and resolving the repository and system sources in that case.
	var global string
	// The user file Git reads when core.attributesFile is unset, and the
	// system file (unless GIT_ATTR_NOSYSTEM).
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		global = filepath.Join(xdg, "git", "attributes")
	} else if home, err := os.UserHomeDir(); err == nil {
		global = filepath.Join(home, ".config", "git", "attributes")
	} else {
		return print.String(), false
	}
	if rel, err := filepath.Rel(r.Root, global); err != nil || !filepath.IsLocal(rel) || rel == "." {
		return print.String(), false
	}
	// Every .gitattributes in the worktree, tracked, untracked or ignored.
	out, err := r.output(1<<20, "ls-files", "-z", "--cached", "--others", "--", ":(glob)**/.gitattributes")
	if err != nil || len(out) != 0 {
		return print.String(), false
	}
	path, err := r.output(4096, "rev-parse", "--path-format=absolute", "--git-path", "info/attributes")
	if err != nil {
		return print.String(), false
	}
	candidates := []string{strings.TrimSpace(string(path)), global}
	// Read as Git reads a boolean variable: 0, false, no and off are false
	// (batch review round 11, system-attribute-boolean).
	if !gitEnvTrue(os.Getenv("GIT_ATTR_NOSYSTEM")) {
		if sys, err := r.output(4096, "var", "GIT_ATTR_SYSTEM"); err == nil && strings.TrimSpace(string(sys)) != "" {
			candidates = append(candidates, strings.TrimSpace(string(sys)))
		} else {
			candidates = append(candidates, "/etc/gitattributes")
		}
	}
	for _, candidate := range candidates {
		// A linked worktree's common info directory may be outside
		// this operation. Two negative host stats never bind that source.
		rel, err := filepath.Rel(r.Root, candidate)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return print.String(), false
		}
		// Walk from the root without following a link into an unobserved
		// directory. Fingerprint the nearest existing ancestor of a missing file.
		path := r.Root
		parts := strings.Split(rel, string(filepath.Separator))
		for i, part := range parts {
			path = filepath.Join(path, part)
			info, err := r.reads().Lstat(path)
			if errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(&print, "\x00%s absent", path)
				break
			}
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				return print.String(), false
			}
			if i == len(parts)-1 {
				if !info.Mode().IsRegular() || info.Size() != 0 {
					return print.String(), false
				}
			} else if !info.IsDir() {
				return print.String(), false
			}
			fmt.Fprintf(&print, "\x00%s %d %v %d", path, info.Size(), info.Mode(), info.ModTime().UnixNano())
		}
	}
	return print.String(), true
}

// gitExitedOne reports a Git command that exited with status 1.
func gitExitedOne(err error) bool {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode() == 1
	}
	return strings.Contains(err.Error(), "exit status 1")
}

// gitEnvTrue reads a boolean environment variable as Git does: unset, empty,
// 0, false, no and off are false; any other value is true.
func gitEnvTrue(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "", "false", "no", "off":
		return false
	case "true", "yes", "on":
		return true
	}
	// Git reads any other value as an integer, with an optional k, m or g
	// unit: zero in any spelling (00, +0, 0x0, 0k) is false (round 12, N1).
	digits := strings.TrimRight(v, "kmg")
	if n, err := strconv.ParseInt(digits, 0, 64); err == nil {
		return n != 0
	}
	return true
}

// harmlessGitEnv are Git variables that cannot change what the engine's
// git show and git log print: prompts, credentials, transport, editors,
// pagers and identities.
var harmlessGitEnv = map[string]bool{
	"GIT_TERMINAL_PROMPT": true, "GIT_ASKPASS": true, "GIT_SSH": true, "GIT_SSH_COMMAND": true,
	"GIT_SSH_VARIANT": true, "GIT_EDITOR": true, "GIT_SEQUENCE_EDITOR": true, "GIT_PAGER": true,
	"GIT_AUTHOR_NAME": true, "GIT_AUTHOR_EMAIL": true, "GIT_AUTHOR_DATE": true,
	"GIT_COMMITTER_NAME": true, "GIT_COMMITTER_EMAIL": true, "GIT_COMMITTER_DATE": true,
	// TLS of the HTTPS transport: a machine behind a proxy exports its CA.
	"GIT_SSL_CAINFO": true, "GIT_SSL_CAPATH": true, "GIT_SSL_CERT": true, "GIT_SSL_KEY": true,
	"GIT_SSL_NO_VERIFY": true, "GIT_SSL_VERSION": true, "GIT_SSL_CIPHER_LIST": true,
	"GIT_HTTP_USER_AGENT": true, "GIT_PROTOCOL_FROM_USER": true, "GIT_PROGRESS_DELAY": true,
	// Repository discovery bounds, and the selectors of the global and
	// system configuration files: every git command reads those the same
	// way, including the configuration reads this guard makes (unlike
	// GIT_CONFIG, which only git config honours).
	"GIT_CEILING_DIRECTORIES": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
	// Whether git status may refresh the index: it never changes what git
	// show renders (batch round 15, patch-rendering N3).
	"GIT_OPTIONAL_LOCKS": true,
}

// renderingGitEnv names the first Git variable of the environment that is
// not known to leave the engine's renderings unchanged.
func renderingGitEnv() (string, bool) {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if kv == "GIT_ATTR_NOSYSTEM=1" {
			continue
		}
		if strings.HasPrefix(name, "GIT_") && !harmlessGitEnv[name] {
			return name, true
		}
	}
	return "", false
}

// Every external source disallows reuse. A fresh render must also reject
// transient changes: even a vanished parent leaves its nearest existing
// ancestor changed. Read host metadata independently of a memoized view.
func (r Repository) patchAttributeWitness() (string, error) {
	var paths []string
	for _, args := range [][]string{{"rev-parse", "--path-format=absolute", "--git-path", "info/attributes"}, {"var", "GIT_ATTR_GLOBAL"}, {"var", "GIT_ATTR_SYSTEM"}, {"config", "--path", "--get", "core.attributesfile"}} {
		if args[1] == "GIT_ATTR_SYSTEM" && gitEnvTrue(os.Getenv("GIT_ATTR_NOSYSTEM")) {
			continue
		}
		out, err := r.direct().Output(Observed, 16384, args...)
		if err == nil && len(out) > 0 {
			paths = append(paths, strings.TrimSuffix(string(out), "\n"))
			continue
		}
		if args[1] == "GIT_ATTR_GLOBAL" {
			xdg := os.Getenv("XDG_CONFIG_HOME")
			if xdg == "" {
				home, e := os.UserHomeDir()
				if e != nil {
					return "", e
				}
				xdg = filepath.Join(home, ".config")
			}
			paths = append(paths, filepath.Join(xdg, "git", "attributes"))
		} else if args[1] == "GIT_ATTR_SYSTEM" {
			paths = append(paths, "/etc/gitattributes")
		}
	}
	var b []byte
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.Root, p)
		}
		b = fmt.Appendf(b, "%q ", p)
		for {
			info, err := os.Lstat(p)
			if errors.Is(err, fs.ErrNotExist) && filepath.Dir(p) != p {
				p = filepath.Dir(p)
				continue
			}
			if err != nil {
				return "", err
			}
			b = fmt.Appendf(b, "%q %v %d %d\n", p, info.Mode(), info.Size(), info.ModTime().UnixNano())
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, e := filepath.EvalSymlinks(p)
				if e != nil {
					return "", e
				}
				info, e = os.Stat(resolved)
				if e != nil {
					return "", e
				}
				b = fmt.Appendf(b, "%q %d %d\n", resolved, info.Size(), info.ModTime().UnixNano())
			}
			break
		}
	}
	return string(b), nil
}

func (r Repository) capturePatchWitness() func() error {
	before, err := r.patchAttributeWitness()
	return func() error {
		if err != nil {
			return err
		}
		after, e := r.patchAttributeWitness()
		if e != nil {
			return e
		}
		if before != after {
			return fmt.Errorf("Git inputs changed during artifact collection: attribute source or its parent changed; retry")
		}
		return nil
	}
}
