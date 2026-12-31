package cli

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// publishRunner runs one step's program in dir and returns its exit code and
// combined output; tests replace it.
var publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
	// An interrupt or a termination sent to this process alone reaches the
	// step too, so a child validation never outlives the scratch its parent
	// removes; the child gets SIGTERM to run its own cancellation, and is
	// killed only if it does not end (spec
	// pose-operator-flow-gaps-of-2026-12-15 R3).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := core.SystemProcesses().NewProcessContext(ctx, name, args...)
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = publishStepGrace
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	// Only a bounded tail of the output is kept, so a step that prints a
	// great deal cannot exhaust memory (batch round 28, F11).
	out := &publishTail{limit: publishTailBytes}
	cmd.Stdout, cmd.Stderr = out, out
	if publishStepKeep != nil {
		w := io.MultiWriter(out, publishStepKeep)
		cmd.Stdout, cmd.Stderr = w, w
	}
	err := core.SystemProcesses().Run(cmd)
	if err == nil {
		return 0, out.String()
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), out.String()
	}
	return -1, out.String() + err.Error()
}

// publishStepKeep, when set, receives the whole output of the step that
// runs, past the bounded tail: the publication sets it around its validation
// only, which writes no more than its plan and the failures' excerpts (spec
// pose-operator-flow-gaps-of-2026-12-15 R6). Steps run one at a time.
var publishStepKeep io.Writer

// publishStepGrace is how long a step may take to end after it is told to,
// before it is killed.
var publishStepGrace = 30 * time.Second

// publishTailBytes bounds the output a step keeps.
const publishTailBytes = 64 << 10

// publishTail keeps the last limit bytes written to it.
type publishTail struct {
	limit     int
	buf       []byte
	truncated bool
}

func (t *publishTail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.limit; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
		t.truncated = true
	}
	return len(p), nil
}

// String is the kept tail with control characters other than newline and
// tab replaced, so a step's output cannot rewrite the terminal.
func (t *publishTail) String() string {
	clean := bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f) {
			return r
		}
		return '?'
	}, t.buf)
	if t.truncated {
		// The cut can split a token: a URL whose scheme was cut would keep
		// its credentials past the redaction that looks for the scheme, so
		// the incomplete leading token is dropped (batch round 36,
		// operator Tail9; as tailBuffer does).
		if i := bytes.IndexAny(clean, " \t\r\n"); i >= 0 {
			clean = clean[i:]
		} else {
			clean = nil
		}
		return "(earlier output not kept)\n" + string(clean)
	}
	return string(clean)
}

// cmdPublish runs, in order, the build, pose validate --strict, pose
// lint-spec of the spec, the commit of the regenerated index, pose check
// --strict and the push, and stops at the first step that fails, naming it
// (spec pose-operator-scripts-become-verbs R1).
func cmdPublish(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose publish [--spec <slug>] [--remote <name>] [--dry-run]"
	slug, remote, dryRun := "", "origin", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			dryRun = true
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
	// Only a remote the repository configures is named: a URL, which may
	// carry credentials, never reaches a plan or a diagnostic (batch round
	// 30, N10).
	if err := requireConfiguredRemote(root, remote); err != nil {
		return usageError(stderr, "pose publish: "+err.Error())
	}
	r := render(stdout, stderr)
	if dryRun {
		return publishPlan(root, slug, remote, r)
	}
	return publishSteps(root, slug, remote, r)
}

// publishTarget is what a publication sends: the clean HEAD, its branch and
// the remote ref. A dirty tree or a detached HEAD has none.
func publishTarget(root, remote string) (head, branch string, err error) {
	git := func(args ...string) (string, error) {
		out, err := core.SystemProcesses().Output(posemodel.RawGit(append([]string{"-C", root}, args...)...))
		return strings.TrimSpace(string(out)), err
	}
	// The full ref, not its short form: a tag of the same name makes Git
	// shorten the branch to heads/<name> (batch round 30, N9).
	full, err := git("symbolic-ref", "-q", "HEAD")
	branch, isBranch := strings.CutPrefix(full, "refs/heads/")
	if err != nil || !isBranch || branch == "" {
		return "", "", fmt.Errorf("HEAD is detached: check out the branch to publish")
	}
	head, err = git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", fmt.Errorf("HEAD cannot be read: %v", err)
	}
	if dirty, err := git("status", "--porcelain", "--untracked-files=normal"); err != nil {
		return "", "", fmt.Errorf("the working tree cannot be read: %v", err)
	} else if dirty != "" {
		return "", "", fmt.Errorf("the working tree has uncommitted changes; the publication validates and sends one commit: commit or set them aside first")
	}
	return head, branch, nil
}

// publishPlan says what a publication would do, and changes nothing (batch
// round 28, F01).
func publishPlan(root, slug, remote string, r publishReporter) int {
	head, branch, err := publishTarget(root, remote)
	if err != nil {
		r.Failure("pose publish: " + err.Error())
		return 1
	}
	r.ContractLine("publish.plan=" + publishPlanText(slug, remote, branch, head))
	return 0
}

func publishPlanText(slug, remote, branch, head string) string {
	steps := []string{"build", "validate --strict"}
	if slug != "" {
		steps = append(steps, "lint-spec "+slug)
	}
	steps = append(steps, "index", "index-commit ("+posemodel.IndexTrailerKey+")")
	steps = append(steps, "check --strict", "push "+head[:min(12, len(head))]+" (and its index commit) to "+remote+" refs/heads/"+branch)
	return strings.Join(steps, ", ")
}

type publishReporter interface {
	ContractLine(string)
	Failure(string)
}

// publishFailureText says which step failed and its last lines. Every
// step's diagnostics, a build's or validation's included, lose URL
// credentials and terminal controls before they show (batch round 34,
// operator Output7).
func publishFailureText(step string, code int, out string) string {
	return fmt.Sprintf("pose publish: step %s failed (exit %d); nothing after it ran\n%s", step, code, scrubbedOutputTail(out))
}

// scrubbedOutputTail is the last lines of a step's output, bounded, without
// URL credentials or terminal controls; the batch prepare's engine build
// shows its failure through it too (batch round 48, cost N7).
func scrubbedOutputTail(out string) string {
	// The last lines are chosen before the diagnostic's size cut: a long
	// log keeps its final error (batch round 35, operator Last8).
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	// The size cut keeps the end too: a long progress line before a short
	// fatal one would otherwise push the error past the bound (batch round
	// 36, operator Last9).
	tail := scrubGitDiagnostic(strings.Join(lines, "\n"))
	if over := len(tail) - gitDiagnosticMaxBytes; over > 0 {
		tail = fmt.Sprintf("(%d earlier bytes not shown) … ", over) + strings.ToValidUTF8(tail[over:], "")
	}
	return strings.TrimRight(tail, "\n")
}

func publishSteps(root, slug, remote string, r publishReporter) int {
	fail := func(step string, code int, out string) int {
		r.Failure(publishFailureText(step, code, out))
		return 1
	}
	ok := func(step string) { r.ContractLine("publish.step." + step + "=ok") }

	// The publication binds one clean commit: build, validation and check
	// run over it, and the push sends it (with the index commit made on top
	// of it), never a HEAD that moved meanwhile (batch round 28, F03). The
	// plan is said before the first step (F01).
	start, branch, err := publishTarget(root, remote)
	if err != nil {
		return fail("snapshot", 1, err.Error())
	}
	r.ContractLine("publish.plan=" + publishPlanText(slug, remote, branch, start))
	// The gates run in a checkout of their own, detached at the pinned
	// commit: an edit made in the live checkout while they run, even one
	// reverted before the next check, is not what they judged (batch round
	// 32, operator N2). Only the index is generated in the live checkout,
	// where it is committed.
	scratch, err := os.MkdirTemp("", "pose-publish-")
	if err != nil {
		return fail("build", -1, err.Error())
	}
	defer os.RemoveAll(scratch)
	// The gates are the scratch's live producer, holding its lock while
	// they run, released before its removal (batch round 34, reclaims C11).
	releaseScratch, err := posemodel.HoldScratchOwner(scratch, root, posemodel.ScratchOwnerPublishOperation)
	if err != nil {
		return fail("build", -1, "the publication's scratch owner is not recorded: "+err.Error())
	}
	defer releaseScratch()
	prefixOut, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "--show-prefix"))
	if err != nil {
		return fail("snapshot", 1, "the project's place in its repository cannot be read: "+err.Error())
	}
	prefix := filepath.FromSlash(strings.TrimSuffix(strings.TrimSpace(string(prefixOut)), "/"))
	checkouts := 0
	isolated := func(commit string) (string, error) {
		checkouts++
		dir := filepath.Join(scratch, "checkout-"+strconv.Itoa(checkouts))
		if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit("-C", root, "worktree", "add", "-q", "--detach", dir, commit)); err != nil {
			return "", fmt.Errorf("a checkout of %s for the gates could not be made: %v: %s", commit[:min(12, len(commit))], err, sanitizeGitDiagnostic(string(out)))
		}
		return filepath.Join(dir, prefix), nil
	}
	defer func() {
		for i := 1; i <= checkouts; i++ {
			_ = core.SystemProcesses().Run(posemodel.RawGit("-C", root, "worktree", "remove", "--force", filepath.Join(scratch, "checkout-"+strconv.Itoa(i))))
		}
	}()
	gates, err := isolated(start)
	if err != nil {
		return fail("snapshot", 1, err.Error())
	}
	// Read the preference from the same pinned checkout as the gates.
	settings, err := posemodel.SettingsReader(posemodel.Store{Root: gates}).Load()
	if err != nil {
		return fail("settings", 1, err.Error())
	}
	observation, err := settings.Resolve(settingapi.SettingCIObservation)
	if err != nil {
		return fail("settings", 1, err.Error())
	}
	// The build: in a repository that holds the engine, the binary is built
	// from the pinned commit's source and every later step runs that
	// binary; elsewhere the running engine is the one.
	bin, err := os.Executable()
	if err != nil {
		return fail("build", -1, err.Error())
	}
	module := filepath.Join(gates, "pose-mcp")
	// Only a confirmed absence skips the build: a source that cannot be
	// inspected is a build failure, never the installed binary (F13).
	if _, err := os.Stat(filepath.Join(module, "cmd", "pose")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fail("build", -1, "the engine source cannot be inspected: "+err.Error())
	} else if err == nil {
		if bin, err = engineBinaryPath(scratch); err != nil {
			return fail("build", -1, "the engine's scratch cannot be named: "+err.Error())
		}
		if code, out := publishRunner(module, nil, "go", engineBuildArgs(bin)...); code != 0 {
			return fail("build", code, out)
		}
		ok("build")
	} else {
		r.ContractLine("publish.step.build=skipped (no engine source in this repository)")
	}
	poseIn := func(dir, step string, args ...string) bool {
		code, out := publishRunner(dir, nil, bin, args...)
		if code != 0 {
			fail(step, code, out)
			return false
		}
		ok(step)
		return true
	}
	pose := func(step string, args ...string) bool { return poseIn(gates, step, args...) }
	// A closed spec takes no later trailer, the index commit's included:
	// that is refused before anything is regenerated (F14).
	if slug != "" {
		if spec, err := posemodel.Specs((posemodel.Store{Root: root})).Get(slug); err != nil || spec == nil {
			return fail("lint-spec", 1, "spec "+slug+" cannot be read")
		} else if spec.Status == "done" {
			return fail("index-commit", 1, "spec "+slug+" is closed: its trailer goes on no later commit, the index commit's included; name an open spec")
		}
	}
	// The validation runs in the scratch, which goes when the publication
	// ends, and its result path is a tracked file there: its whole output,
	// the excerpt of each failed check included, is kept in the live
	// checkout's git directory instead, so a failure is read there and not
	// run again (spec pose-operator-flow-gaps-of-2026-12-15 R6).
	record := publishValidationRecord(root)
	if record != nil {
		publishStepKeep = record
	}
	code, out := publishRunner(gates, nil, bin, "validate", "--strict")
	kept := ""
	if record != nil {
		publishStepKeep = nil
		kept = record.finish(code != 0)
	}
	if code != 0 {
		if kept != "" {
			out = strings.TrimRight(out, "\n") + "\nthe whole validation output is kept in " + kept
		}
		return fail("validate", code, out)
	}
	ok("validate")
	if slug != "" && !pose("lint-spec", "lint-spec", slug) {
		return 1
	}
	// The index generation published before the step is what a removal is
	// checked against: only a file of that generation, which the new one no
	// longer lists, may go (batch round 34, operator Inventory7).
	before := posemodel.PublishedIndexInventory(root)
	if !poseIn(root, "index", "index") {
		return 1
	}
	git := func(args ...string) (int, string) {
		out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit(append([]string{"-C", root}, args...)...))
		// What Git and its hooks print is bounded, stripped of terminal
		// controls and of URL credentials before anything shows it (batch
		// round 30, N6 and N25).
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				return exit.ExitCode(), sanitizeGitDiagnostic(string(out))
			}
			return -1, sanitizeGitDiagnostic(string(out) + err.Error())
		}
		return 0, string(out)
	}
	indexDir := filepath.ToSlash(posemodel.InstanceRel(root, "indexes"))
	indexCommitted, pinned := false, ""
	if code, out := git("status", "--porcelain", "--", indexDir); code != 0 {
		return fail("index-commit", code, out)
	} else if strings.TrimSpace(out) != "" {
		// Only the index the step produced is committed: every changed path
		// must belong to the published index generation (F16).
		changed, err := worktreeChanges(root)
		if err != nil {
			return fail("index-commit", 1, err.Error())
		}
		// The generation the step published must be read and verified: a
		// descriptor lost or unreadable is not an index without one, whose
		// files would be bound to the bytes read now (batch round 36,
		// operator Digest9).
		digests, err := posemodel.PublishedIndexDigestsVerified(root)
		if errors.Is(err, posemodel.ErrNoIndexGeneration) && len(before) == 0 {
			// An index that never published a generation binds its files
			// to the bytes read now.
			digests, err = map[string]string{}, nil
		} else if errors.Is(err, posemodel.ErrNoIndexGeneration) {
			err = errors.New("the index generation published before is gone and the step published none")
		}
		if err != nil {
			return fail("index-commit", 1, err.Error()+"; nothing was committed")
		}
		published := map[string]bool{}
		for p := range digests {
			published[p] = true
		}
		paths := []string{}
		// Each written file's content is bound before it is staged: the
		// generation's recorded digest, or, with no generation published,
		// the bytes read now; the staged blob must carry it (batch round
		// 35, operator Blob8).
		want := map[string]string{}
		for _, p := range changed {
			_, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
			var belongs bool
			switch {
			case errors.Is(statErr, fs.ErrNotExist):
				// A removal is a file of the generation published before,
				// or, with none published, a name the index generates.
				belongs = !published[p] && (before[p] || len(before) == 0 && posemodel.IndexGeneratedPath(root, p))
			case len(published) > 0:
				// A written file is one the new generation lists with its
				// digest: a generated name alone is not enough (Inventory7).
				belongs = published[p]
				want[p] = digests[p]
			default:
				belongs = posemodel.IndexGeneratedPath(root, p)
				if belongs {
					raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
					if err != nil {
						return fail("index-commit", 1, p+" cannot be read: "+err.Error()+"; nothing was committed")
					}
					sum := sha256.Sum256(raw)
					want[p] = "sha256:" + hex.EncodeToString(sum[:])
				}
			}
			if !belongs {
				return fail("index-commit", 1, p+" changed during the publication and is not part of the index it produced; nothing was committed")
			}
			paths = append(paths, p)
		}
		if betweenIndexInventoryAndAdd != nil {
			betweenIndexInventoryAndAdd(root)
		}
		if code, out := git(append([]string{"--literal-pathspecs", "add", "-A", "--"}, paths...)...); code != 0 {
			return fail("index-commit", code, out)
		}
		// A removal is absent from the staged tree: a file recreated at its
		// name before the add would otherwise enter the commit (batch round
		// 36, operator Index9).
		for _, p := range paths {
			if _, ok := want[p]; ok {
				continue
			}
			if err := core.SystemProcesses().Run(posemodel.RawGit("-C", root, "--literal-pathspecs", "cat-file", "-e", ":./"+p)); err == nil {
				core.SystemProcesses().Run(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "reset", "-q", "--"}, paths...)...))
				return fail("index-commit", 1, p+" was recreated after the index removed it; it was unstaged and nothing was committed")
			}
		}
		for p, digest := range want {
			raw, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "--literal-pathspecs", "cat-file", "blob", ":./"+p))
			sum := sha256.Sum256(raw)
			if err != nil || "sha256:"+hex.EncodeToString(sum[:]) != digest {
				core.SystemProcesses().Run(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "reset", "-q", "--"}, paths...)...))
				return fail("index-commit", 1, p+" was edited after the index produced it; it was unstaged and nothing was committed")
			}
		}
		// The commit is bound to the planned branch and its start: HEAD is
		// checked on both just before it, and the branch ref after it, so a
		// switch to a sibling branch at the same tip never takes the index
		// commit (batch round 32, N16). The tree it must hold is the staged
		// one (N15).
		if code, out := git("symbolic-ref", "-q", "HEAD"); code != 0 || strings.TrimSpace(out) != "refs/heads/"+branch {
			return fail("index-commit", 1, "HEAD is no longer on "+branch+"; nothing was committed")
		}
		if _, now := git("rev-parse", "--verify", "HEAD^{commit}"); strings.TrimSpace(now) != start {
			return fail("index-commit", 1, "HEAD moved from "+start[:12]+"; nothing was committed")
		}
		code, staged := git("write-tree")
		if code != 0 {
			return fail("index-commit", code, staged)
		}
		staged = strings.TrimSpace(staged)
		// The index commit carries POSE-Index, the generation the step
		// published, and no spec: it is derived data and no change of one
		// (ADR 2026-12-15-an-index-commit-carries-pose-index-not-a-spec).
		// An index that never published a generation has no id to name: it
		// is committed under the spec named with --spec, as before the
		// generations existed.
		subject, indexTrailer := "chore(pose): index", ""
		if generation, gerr := posemodel.CurrentIndexGenerationID(root); gerr == nil {
			indexTrailer = posemodel.IndexTrailerKey + ": " + generation
		} else if len(published) == 0 && slug != "" {
			subject, indexTrailer = "chore(pose): index "+slug, "POSE-Spec: "+slug
		} else if len(published) == 0 {
			return fail("index-commit", 1, "the index changed and publishes no generation to name in "+posemodel.IndexTrailerKey+": name the spec it belongs to with --spec, so its commit carries the trailer")
		} else {
			return fail("index-commit", 1, gerr.Error()+"; nothing was committed")
		}
		if code, out := git(append([]string{"--literal-pathspecs", "commit", "-q", "--cleanup=verbatim", "-m", subject, "-m", indexTrailer, "--"}, paths...)...); code != 0 {
			return fail("index-commit", code, out)
		}
		indexCommitted = true
		// The index commit is pinned: its exact id, a child of the start
		// holding only the index paths, is what check runs on and what is
		// pushed (batch round 30, N2).
		_, pinnedOut := git("rev-parse", "--verify", "refs/heads/"+branch+"^{commit}")
		pinned = strings.TrimSpace(pinnedOut)
		// Its only parent is the start and its tree the staged one: a
		// replacement merge with the same tree and another parent, or an
		// amended tree, is not the commit made (N15).
		if _, parents := git("rev-list", "--parents", "-n", "1", pinned); strings.Join(strings.Fields(parents), " ") != pinned+" "+start {
			return fail("index-commit", 1, "the index commit on "+branch+" is not the sole child of "+start[:12]+"; nothing was pushed")
		}
		// Its message keeps the attribution: a commit-msg hook that
		// removed it is caught before check and push (batch round 37,
		// operator Message10).
		if err := commitCarriesTrailers(root, pinned, indexTrailer+"\n"); err != nil {
			return fail("index-commit", 1, err.Error()+"; nothing was pushed")
		}
		// A hook that added a spec's trailer would make it no index commit.
		if !strings.HasPrefix(indexTrailer, posemodel.IndexTrailerKey+":") {
			// The legacy commit under --spec carries the spec by design.
		} else if msg, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "show", "-s", "--format=%B", pinned)); err != nil {
			return fail("index-commit", 1, "the index commit's message cannot be read: "+err.Error()+"; nothing was pushed")
		} else if _, specToo := posemodel.IndexCommitTrailers(string(msg)); specToo {
			return fail("index-commit", 1, "a hook added a POSE-Spec line to the index commit, which makes it no index commit; nothing was pushed")
		}
		if _, tree := git("rev-parse", "--verify", pinned+"^{tree}"); strings.TrimSpace(tree) != staged {
			return fail("index-commit", 1, "the index commit does not hold the tree staged for it; nothing was pushed")
		}
		allowed := map[string]bool{}
		for _, p := range paths {
			allowed[p] = true
		}
		// Git names the changes from the repository's top; the allowed
		// paths are the project's, below its prefix there (batch round 34,
		// operator Prefix7). A change outside the project is refused.
		// --no-relative: with diff.relative=true Git would name the changes
		// from the working directory, dropping the prefix checked below and
		// hiding changes outside the project (batch round 35, operator
		// Relative8).
		code, diff := git("-c", "diff.relative=false", "diff", "--no-relative", "--name-only", "-z", "--no-renames", start, pinned)
		if code != 0 {
			return fail("index-commit", code, diff)
		}
		top := filepath.ToSlash(prefix)
		if top != "" {
			top += "/"
		}
		for _, p := range strings.Split(diff, "\x00") {
			if p == "" {
				continue
			}
			rel, inside := strings.CutPrefix(p, top)
			if !inside || !allowed[rel] {
				return fail("index-commit", 1, "the index commit also changes "+sanitizeGitDiagnostic(p)+", which the index did not produce; nothing was pushed")
			}
		}
		ok("index-commit")
	} else {
		r.ContractLine("publish.step.index-commit=skipped (the index did not change)")
	}
	// The check judges the commit that is pushed, in a fresh checkout of
	// its own: what validation may have edited in its checkout is not what
	// check judges, whether or not the index changed (batch round 34,
	// operator Checkout7).
	tip := start
	if indexCommitted {
		tip = pinned
	}
	if gates, err = isolated(tip); err != nil {
		return fail("check", 1, err.Error())
	}
	if !pose("check", "check", "--strict") {
		return 1
	}
	// What is sent is the checked commit: the start, or the index commit
	// whose only parent is the start; a HEAD or a tree that changed while
	// the steps ran is refused.
	head, nowBranch, err := publishTarget(root, remote)
	if err != nil {
		return fail("push", 1, err.Error())
	}
	if nowBranch != branch {
		return fail("push", 1, "the branch changed from "+branch+" to "+nowBranch+" while the publication ran")
	}
	// The tip pushed is the one checked: the start, or the pinned index
	// commit; an amended child or a reset back to the start is a move
	// (batch round 30, N2).
	want := start
	if indexCommitted {
		want = pinned
	}
	if head != want {
		return fail("push", 1, "HEAD moved from "+want[:12]+" to "+head[:12]+" while the publication ran; nothing was pushed")
	}
	// Only the planned branch is sent: push.followTags would also send
	// reachable annotated tags the plan never named (batch round 30, N24),
	// and push.recurseSubmodules could push other repositories, or with
	// only, none of the planned branch (batch round 39, operator Push12).
	if code, out := git("push", "-q", "--no-follow-tags", "--recurse-submodules=no", remote, head+":refs/heads/"+branch); code != 0 {
		return fail("push", code, out)
	}
	ok("push")
	summary, err := observePublication(root, remote, head, observation.Value)
	reportPublicationCI(r, head, summary)
	if err != nil {
		return fail("ci", 1, err.Error())
	}
	return 0
}

// requireConfiguredRemote refuses a remote the repository does not
// configure by that name.
func requireConfiguredRemote(root, remote string) error {
	out, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "remote"))
	if err != nil {
		return fmt.Errorf("the configured remotes cannot be listed: %v", err)
	}
	// An empty name is no remote: the listing's trailing newline is not
	// one (batch round 38, operator Remote11).
	for _, name := range strings.Split(string(out), "\n") {
		if remote != "" && strings.TrimSpace(name) == remote {
			return nil
		}
	}
	return fmt.Errorf("%q is not a remote this repository configures; name one `git remote` lists", sanitizeGitDiagnostic(remote))
}

// gitDiagnosticMaxBytes bounds what a Git failure contributes to a
// diagnostic.
const gitDiagnosticMaxBytes = 4 << 10

var gitURLCredentials = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/@\s]+@`)

// sanitizeGitDiagnostic is Git or hook output made safe to show: URL
// credentials redacted, terminal controls other than newline and tab
// removed, and the text cut to its bound with the cut said.
func sanitizeGitDiagnostic(s string) string {
	s = scrubGitDiagnostic(s)
	if len(s) > gitDiagnosticMaxBytes {
		s = strings.ToValidUTF8(s[:gitDiagnosticMaxBytes], "") + fmt.Sprintf(" … (%d more bytes not shown)", len(s)-gitDiagnosticMaxBytes)
	}
	return s
}

// scrubGitDiagnostic redacts URL credentials and removes terminal controls
// other than newline and tab, keeping the text's length.
func scrubGitDiagnostic(s string) string {
	s = gitURLCredentials.ReplaceAllString(s, "${1}***@")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || (r >= 0x20 && r != 0x7f && !(r >= 0x80 && r < 0xa0)) {
			return r
		}
		return -1
	}, strings.ToValidUTF8(s, "?"))
}

// betweenIndexInventoryAndAdd is a test seam run after the index commit's
// paths are inventoried and before they are staged.
var betweenIndexInventoryAndAdd func(root string)

// validationScratch is local to one publish attempt. Its name never enters
// the index. A successful owner removes only its own staging file and the
// prior diagnostic it observed. A failed attempt keeps a diagnostic.
type validationScratch struct {
	output   posemodel.ProducerOutput
	dir      *os.Root
	file     *os.File
	previous os.FileInfo
	name     string
	folder   string
	parts    []os.FileInfo
	broken   bool
	finished bool
	kept     string
}

func publishValidationRecord(root string) *validationScratch {
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--absolute-git-dir"))
	if err != nil {
		return nil
	}
	gitDir := strings.TrimSpace(string(out))
	if !filepath.IsAbs(gitDir) {
		return nil
	}
	folder := filepath.Join(gitDir, "pose-publish")
	if err := os.Mkdir(folder, 0700); err != nil && !os.IsExist(err) {
		return nil
	}
	d, err := posemodel.OpenInstanceDir(gitDir, "pose-publish", false)
	if err != nil {
		return nil
	}
	if st, err := d.Stat("."); err != nil || st.Mode().Perm()&0022 != 0 {
		d.Close()
		return nil
	}
	prev, err := d.Lstat("validation.log")
	if (err != nil && !os.IsNotExist(err)) || (prev != nil && !prev.Mode().IsRegular()) {
		d.Close()
		return nil
	}
	name := "validation-" + rand.Text() + ".tmp"
	f, err := d.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		d.Close()
		return nil
	}
	return &validationScratch{output: posemodel.ProducerOutput{Class: "ephemeral", Owner: "publish-validation", Recovery: "inspect-local-segments"}, dir: d, file: f, previous: prev, name: name, folder: folder}
}

// Rotate by segment instead of dropping the middle of a failed check.
// Only the creating invocation can remove its completed segments.
const validationSegmentBytes = 1 << 20

func (v *validationScratch) segment(i int) string {
	if i == 0 {
		return v.name
	}
	return fmt.Sprintf("%s.part-%06d", v.name, i)
}

func (v *validationScratch) sealSegment() error {
	info, err := v.file.Stat()
	if err == nil && (info.Mode().Perm()&0077 != 0 || !posemodel.ExclusiveResidueFile(v.file)) {
		err = os.ErrPermission
	}
	err = errors.Join(err, v.file.Sync(), v.file.Close())
	v.file = nil
	if err != nil {
		return err
	}
	staged, err := v.dir.Lstat(v.segment(len(v.parts)))
	if err != nil || !os.SameFile(staged, info) || !staged.Mode().IsRegular() {
		return os.ErrPermission
	}
	v.parts = append(v.parts, info)

	return nil
}

func (v *validationScratch) Write(data []byte) (n int, err error) {
	defer func() {
		if err != nil {
			v.broken = true
		}
	}()
	for len(data) > 0 {
		if v.file == nil || v.broken {
			return n, io.ErrClosedPipe
		}
		st, err := v.file.Stat()
		named, nameErr := v.dir.Lstat(v.segment(len(v.parts)))
		if err != nil || nameErr != nil || !named.Mode().IsRegular() || named.Mode().Perm()&0077 != 0 || !os.SameFile(st, named) || !posemodel.ExclusiveResidueFile(v.file) || st.Size() > validationSegmentBytes {
			return n, os.ErrPermission
		}
		if st.Size() == validationSegmentBytes {
			if err := v.sealSegment(); err != nil {
				return n, err
			}
			v.file, err = v.dir.OpenFile(v.segment(len(v.parts)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return n, err
			}
			continue
		}
		want := min(len(data), validationSegmentBytes-int(st.Size()))
		wrote, err := v.file.Write(data[:want])
		n += wrote
		v.output.Size += int64(wrote)
		if err != nil {
			return n, err
		}
		if wrote != want {
			return n, io.ErrShortWrite
		}
		data = data[wrote:]
	}
	return n, nil
}

func (v *validationScratch) ownedPart(name string, expected os.FileInfo) bool {
	f, current, exists, err := posemodel.OpenRegularIn(v.dir, name, validationSegmentBytes)
	if err != nil || !exists {
		return false
	}
	defer f.Close()
	return current.Mode().Perm()&0077 == 0 && os.SameFile(current, expected) && current.Size() == expected.Size() && current.ModTime() == expected.ModTime() && posemodel.ExclusiveResidueFile(f)
}

func (v *validationScratch) finish(failed bool) (kept string) {
	if v.finished {
		return v.kept
	}
	defer func() { v.finished = true; v.kept = kept }()
	defer v.dir.Close()
	if v.file == nil || v.sealSegment() != nil || v.broken {
		v.broken = true
		return ""
	}
	var total int64
	for i, info := range v.parts {
		total += info.Size()
		if !v.ownedPart(v.segment(i), info) {
			return ""
		}
	}
	// A step may also write to the owned file descriptor directly.
	// The sealed lengths are authoritative for the completed output.
	v.output.Size = total
	v.output.Complete = true
	if failed {
		v.output.Class = "diagnostic"
		v.output.Recovery = "inspect-before-retry"
	}
	if len(v.parts) > 1 && failed {
		return fmt.Sprintf("%s and .part-000001 through .part-%06d", filepath.Join(v.folder, v.name), len(v.parts)-1)
	}
	prior, err := v.dir.Lstat("validation.log")
	unchanged := v.previous == nil && os.IsNotExist(err) || err == nil && v.previous != nil && os.SameFile(prior, v.previous)
	if !failed {
		for i, info := range v.parts {
			name := v.segment(i)
			if v.ownedPart(name, info) {
				_ = v.dir.Remove(name)
			}
		}
		if unchanged && v.previous != nil && v.ownedPart("validation.log", v.previous) {
			_ = v.dir.Remove("validation.log")
		}
		return ""
	}
	// Never replace a diagnostic published by another attempt. A conflict
	// leaves this invocation's complete diagnostic under its unique name.
	if unchanged && v.previous == nil && v.dir.Link(v.name, "validation.log") == nil {
		_ = v.dir.Remove(v.name)
		v.name = "validation.log"
	}
	return filepath.Join(v.folder, v.name)
}
