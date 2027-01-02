package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// A fix lane is a worktree on a branch of its own, beside the publishing
// checkout, where corrections are made while a batch reviews or closes in
// another checkout (spec pose-operator-scripts-become-verbs R6 to R8).
const fixesBranchPrefix = "pose-fixes/"

var fixesLaneName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func (inv Invocation) cmdFixes(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose fixes start [--name <lane>] [--remote <name>] | pose fixes commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>... | pose fixes publish [--spec <slug>] [--remote <name>]"
	if len(args) == 0 {
		return usageError(stderr, usage)
	}
	r := render(stdout, stderr)
	switch args[0] {
	case "start":
		name, remote := "fixes", "origin"
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--name", "--remote":
				if i+1 >= len(args) {
					return usageError(stderr, usage)
				}
				i++
				if args[i-1] == "--name" {
					name = args[i]
				} else {
					remote = args[i]
				}
			default:
				return usageError(stderr, usage)
			}
		}
		if !fixesLaneName.MatchString(name) || strings.HasPrefix(remote, "-") {
			return usageError(stderr, "pose fixes start: the lane name is a lowercase slug")
		}
		return fixesStart(root, name, remote, r)
	case "commit":
		return fixesCommit(inv.Dir, root, args[1:], r, stderr)
	case "publish":
		slug, remote := "", "origin"
		for i := 1; i < len(args); i++ {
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
		if (slug != "" && posemodel.ValidateSlug(slug) != nil) || strings.HasPrefix(remote, "-") {
			return usageError(stderr, usage)
		}
		if err := requireConfiguredRemote(root, remote); err != nil {
			return usageError(stderr, "pose fixes publish: "+err.Error())
		}
		return fixesPublish(root, slug, remote, r)
	}
	return usageError(stderr, usage)
}

func fixesGit(dir string, args ...string) (string, error) {
	out, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit(append([]string{"-C", dir}, args...)...))
	if err != nil {
		// The command and its output are shown bounded and sanitized, URL
		// credentials redacted (batch round 30, N10 and N25).
		shown := sanitizeGitDiagnostic(strings.TrimSpace(string(out)))
		return shown, errors.New(sanitizeGitDiagnostic("git "+strings.Join(args, " ")) + ": " + shown)
	}
	return strings.TrimSpace(string(out)), nil
}

// fetchRemoteMain fetches remote's main by its full ref into a ref of this
// operation alone and returns the object id it pinned: another fetch in the
// same worktree rewrites FETCH_HEAD, never this ref (batch round 33, N12).
// The ref is removed once read.
func fetchRemoteMain(dir, remote string) (string, error) {
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	ref := "refs/pose/fetch/main-" + hex.EncodeToString(suffix[:])
	defer func() { _, _ = fixesGit(dir, "update-ref", "-d", ref) }()
	if _, err := fixesGit(dir, "fetch", "-q", "--no-tags", "--no-write-fetch-head", remote, "+refs/heads/main:"+ref); err != nil {
		return "", err
	}
	return fixesGit(dir, "rev-parse", "--verify", ref+"^{commit}")
}

// publishingCheckout is the repository's main worktree: the checkout a fix
// lane is published through.
func publishingCheckout(root string) (string, error) {
	out, err := fixesGit(root, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			return p, nil
		}
	}
	return "", errors.New("git lists no worktree")
}

// publishingProject is the project root in the publishing checkout main:
// the same place below the repository's top that root has in its own.
func publishingProject(root, main string) (string, error) {
	prefix, err := fixesGit(root, "rev-parse", "--show-prefix")
	if err != nil {
		return "", err
	}
	return filepath.Join(main, filepath.FromSlash(strings.TrimSuffix(prefix, "/"))), nil
}

// fixesLanePath is where a lane lives: beside the publishing checkout, as a
// batch's worktree does, never inside it.
func fixesLanePath(main, name string) string {
	return filepath.Join(filepath.Dir(main), "."+filepath.Base(main)+".pose-fixes-"+name)
}

// fixesRemoteName is a Git remote name: no URL, path or option.
var fixesRemoteName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// fixesStart opens the lane, or resumes it, and brings it up to date with
// the remote's main before any edit (R6).
func fixesStart(root, name, remote string, r interface {
	ContractLine(string)
	Failure(string)
}) int {
	fail := func(text string) int { r.Failure("pose fixes start: " + text); return 1 }
	main, err := publishingCheckout(root)
	if err != nil {
		return fail(err.Error())
	}
	// The lane's branch must be a ref Git accepts, checked before anything
	// is fetched (batch round 28, F17).
	if _, err := fixesGit(main, "check-ref-format", "refs/heads/"+fixesBranchPrefix+name); err != nil {
		return fail("the lane name " + name + " does not make a valid Git branch (" + fixesBranchPrefix + name + "); choose another")
	}
	// The remote is a configured name, never a URL: an input with
	// credentials is neither fetched nor echoed (batch round 32, N11).
	if !fixesRemoteName.MatchString(remote) {
		return fail("the remote must be the name of a configured Git remote")
	}
	if _, err := fixesGit(main, "config", "--get", "remote."+remote+".url"); err != nil {
		return fail("no Git remote named " + remote + " is configured")
	}
	// The remote's main is fetched by its full ref and used by the object
	// id fetched, so a local ref shaped like the remote-tracking shorthand
	// cannot stand in for it (batch round 32, N10).
	remoteMain, err := fetchRemoteMain(main, remote)
	if err != nil {
		return fail(err.Error())
	}
	lane, branch := fixesLanePath(main, name), fixesBranchPrefix+name
	if _, err := os.Stat(lane); err != nil {
		if _, berr := fixesGit(main, "rev-parse", "--verify", "-q", "refs/heads/"+branch); berr == nil {
			if _, err := fixesGit(main, "worktree", "add", "-q", lane, branch); err != nil {
				return fail(err.Error())
			}
		} else if _, err := fixesGit(main, "worktree", "add", "-q", "-b", branch, lane, remoteMain); err != nil {
			return fail(err.Error())
		}
	}
	// An existing path is the lane only when Git registers it as a
	// worktree of this repository on the lane's branch; nothing is changed
	// in anything else (batch round 28, F07).
	if err := verifyFixesLane(main, lane, branch); err != nil {
		return fail(err.Error())
	}
	if dirty, err := fixesDirty(lane); err != nil {
		return fail(err.Error())
	} else if dirty == "" {
		if _, err := fixesGit(lane, "merge", "-q", "--no-edit", remoteMain); err != nil {
			_, _ = fixesGit(lane, "merge", "--abort")
			return fail("the lane does not take " + remote + "/main cleanly: " + err.Error())
		}
	} else {
		// A dirty lane that lacks upstream commits is not up to date: that
		// is a failure, not a success (F07).
		behind, err := fixesGit(lane, "rev-list", "--count", "HEAD.."+remoteMain)
		if err != nil {
			return fail(err.Error())
		}
		if strings.TrimSpace(behind) != "0" {
			return fail("the lane has uncommitted changes and lacks " + strings.TrimSpace(behind) + " commit(s) of " + remote + "/main: commit or set the changes aside, then start again")
		}
		r.ContractLine("fixes.update=skipped (the lane has uncommitted changes and is up to date)")
	}
	r.ContractLine("fixes.worktree=" + lane)
	r.ContractLine("fixes.branch=" + branch)
	return 0
}

// verifyFixesLane checks that lane is a worktree Git registers for main's
// repository, checked out on branch.
func verifyFixesLane(main, lane, branch string) error {
	list, err := fixesGit(main, "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	// The lane is its own directory: a link at the lane path could name
	// the publishing checkout, whose merge would run outside the batch lock
	// (batch round 33, N11).
	if info, err := os.Lstat(lane); err != nil {
		return err
	} else if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a link, not the lane: move it aside, then start again", lane)
	}
	want, err := filepath.EvalSymlinks(lane)
	if err != nil {
		return err
	}
	if self, err := filepath.EvalSymlinks(main); err != nil {
		return err
	} else if self == want {
		return fmt.Errorf("%s is the publishing checkout, not a lane", lane)
	}
	current := ""
	for _, line := range strings.Split(list, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			current = p
			if resolved, err := filepath.EvalSymlinks(p); err == nil {
				current = resolved
			}
			continue
		}
		if b, ok := strings.CutPrefix(line, "branch "); ok && current == want {
			if b != "refs/heads/"+branch {
				return fmt.Errorf("%s is a worktree on %s, not the lane branch %s", lane, strings.TrimPrefix(b, "refs/heads/"), branch)
			}
			return nil
		}
	}
	return fmt.Errorf("%s exists but is not a registered worktree on %s: move it aside, then start again", lane, branch)
}

// registeredLane is the lane root is when it is a worktree Git registers,
// other than the publishing checkout, on its lane branch; "" with why
// otherwise. It is checked before anything changes: a publishing checkout
// switched to a lane-named branch is no lane (batch round 32, N9).
func registeredLane(root string) (string, string) {
	lane := laneOf(root)
	if lane == "" {
		return "", "this checkout is not a fix lane; open one with `pose fixes start`"
	}
	main, err := publishingCheckout(root)
	if err != nil {
		return "", err.Error()
	}
	if sameCLIProjectRoot(main, root) {
		return "", "this is the publishing checkout, not a fix lane worktree; open one with `pose fixes start`"
	}
	top, err := fixesGit(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err.Error()
	}
	if err := verifyFixesLane(main, top, fixesBranchPrefix+lane); err != nil {
		return "", err.Error()
	}
	return lane, ""
}

// laneOf says which lane root is, "" when it is not one.
func laneOf(root string) string {
	// The full ref is read: --short abbreviates to heads/<name> when a tag
	// shares the name, and a lane would not be recognized (batch round 35,
	// operator Tag8).
	branch, err := fixesGit(root, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return ""
	}
	name, ok := strings.CutPrefix(branch, "refs/heads/"+fixesBranchPrefix)
	if !ok {
		return ""
	}
	return name
}

// fixesCommit is pose commit inside the lane: paths relative to the working
// directory (the module) or to the repository, and a closed spec takes the
// commit with none of its trailer (R7).
func fixesCommit(dir, root string, args []string, r interface {
	ContractLine(string)
	Failure(string)
	Hint(string)
}, stderr io.Writer) int {
	const usage = "Usage: pose fixes commit --spec <slug> -m <message> [--log <text>] [--trailer <Key: value>]... <path>..."
	if lane, why := registeredLane(root); lane == "" {
		r.Failure("pose fixes commit: " + why)
		return 1
	}
	slug, message, logText, trailers, paths, ok := parseCommitArgs(args)
	if !ok {
		return usageError(stderr, usage)
	}
	if slug == "" || strings.TrimSpace(message) == "" || len(paths) == 0 {
		return usageError(stderr, usage)
	}
	rels := []string{}
	for _, p := range paths {
		rel, err := lanePath(dir, root, p)
		if err != nil {
			r.Failure("pose fixes commit: " + err.Error())
			return 1
		}
		rels = append(rels, rel)
	}
	return commitUnderSpec(root, slug, message, logText, trailers, rels, true, r, "pose fixes commit")
}

// lanePath resolves p relative to dir when it names
// something there (or in HEAD), else relative to the repository.
func lanePath(dir, root, p string) (string, error) {
	if rel, err := repoRelative(dir, root, p); err == nil {
		if _, serr := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); serr == nil {
			return rel, nil
		}
		// rel is relative to root, which may sit below the Git top in a
		// nested project: HEAD:./rel reads it from root, as commitClaim
		// does (batch round 35, operator Path8).
		if core.SystemProcesses().Run(posemodel.RawGit("-C", root, "cat-file", "-e", "HEAD:./"+rel)) == nil {
			return rel, nil
		}
	}
	if filepath.IsAbs(p) {
		return "", errors.New(p + " is not in the lane")
	}
	rel := filepath.ToSlash(filepath.Clean(p))
	if rel == "." || strings.HasPrefix(rel, "../") || rel == ".." {
		return "", errors.New(p + " is outside the lane")
	}
	return rel, nil
}

// batchRunningIn names a batch whose command is under way in the checkout:
// one holding the batch lock, preparing, or with groups running. "" when
// none.
func batchRunningIn(checkout string) string {
	release, err := lockBatches(checkout)
	if err != nil {
		return "a `pose review batch` command holds the batch lock"
	}
	defer release()
	return batchStateRunning(checkout)
}

// batchStateRunning names a batch preparing or running groups in the
// checkout from its records; the caller holds the batch lock.
func batchStateRunning(checkout string) string {
	b, err := loadOpenBatch(checkout)
	if err != nil {
		return "the batch records cannot be read: " + err.Error()
	}
	if b != nil && (b.State == batchPreparing || len(b.Running) > 0) {
		return "batch " + b.ID + " is " + map[bool]string{true: "preparing", false: "running groups " + strings.Join(b.Running, ", ")}[b.State == batchPreparing]
	}
	return ""
}

// fixesPublish merges the remote's main into the lane, fast-forwards the
// publishing checkout to it when no batch is running there, and runs pose
// publish from the rebuilt binary there (R8).
// fixesDirty is what dir's checkout holds beyond its HEAD, untracked files
// included whatever status.showUntrackedFiles says, as the publication
// itself judges a checkout (batch round 40, operator Dirty13).
func fixesDirty(dir string) (string, error) {
	return fixesGit(dir, "status", "--porcelain", "--untracked-files=normal")
}

func fixesPublish(root, slug, remote string, r interface {
	ContractLine(string)
	Failure(string)
}) int {
	fail := func(text string) int { r.Failure("pose fixes publish: " + text); return 1 }
	lane, why := registeredLane(root)
	if lane == "" {
		return fail(why)
	}
	if dirty, err := fixesDirty(root); err != nil {
		return fail(err.Error())
	} else if dirty != "" {
		return fail("the lane has uncommitted changes: commit them with `pose fixes commit` first")
	}
	// The remote's main is fetched by its full ref and merged by the
	// object id fetched, so no local branch named like the remote-tracking
	// shorthand can stand in for it (batch round 30, N18).
	remoteMain, err := fetchRemoteMain(root, remote)
	if err != nil {
		return fail(err.Error())
	}
	if _, err := fixesGit(root, "merge", "-q", "--no-edit", remoteMain); err != nil {
		_, _ = fixesGit(root, "merge", "--abort")
		return fail("the lane does not take " + remote + "'s main cleanly: " + err.Error())
	}
	main, err := publishingCheckout(root)
	if err != nil {
		return fail(err.Error())
	}
	// A lane is a registered worktree of its own: the publishing checkout
	// on a lane-named branch is not one (batch round 30, N17).
	if sameCLIProjectRoot(main, root) {
		return fail("this is the publishing checkout, not a fix lane worktree; open one with `pose fixes start`")
	}
	// The lane's tip is pinned before the publishing checkout moves: it is
	// what the checkout must equal after the fast-forward, so commits the
	// checkout already had beyond it are never pushed with it (batch round
	// 30, N8).
	laneTip, err := fixesGit(root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return fail(err.Error())
	}
	// The batch lock is held from the state check through the push: a batch
	// command waits for the publication instead of starting between the
	// check and the fast-forward (batch round 28, F02).
	release, err := lockBatches(main)
	if err != nil {
		return fail("the publishing checkout " + main + " was not advanced: a `pose review batch` command holds the batch lock; publish when it ends")
	}
	defer release()
	if running := batchStateRunning(main); running != "" {
		return fail("the publishing checkout " + main + " was not advanced: " + running + "; publish when it ends")
	}
	// The publishing checkout is checked under the lock before it moves:
	// attached to a branch and clean, so the fast-forward never advances a
	// detached HEAD or carries unrelated edits (batch round 32, N17).
	if _, err := fixesGit(main, "symbolic-ref", "-q", "HEAD"); err != nil {
		return fail("the publishing checkout " + main + " is not on a branch; nothing was advanced")
	}
	if dirty, err := fixesDirty(main); err != nil {
		return fail(err.Error())
	} else if dirty != "" {
		return fail("the publishing checkout " + main + " has uncommitted changes; nothing was advanced")
	}
	if _, err := fixesGit(main, "merge", "-q", "--ff-only", laneTip); err != nil {
		return fail("the publishing checkout does not fast-forward to the lane: " + err.Error())
	}
	if now, err := fixesGit(main, "rev-parse", "--verify", "HEAD^{commit}"); err != nil || now != laneTip {
		return fail("the publishing checkout is not at the lane's tip " + laneTip[:min(12, len(laneTip))] + " after the fast-forward (it holds commits the lane does not); nothing was published")
	}
	r.ContractLine("fixes.advanced=" + main)
	// The project is published where it lives in the publishing checkout:
	// below the repository's top as it is in the lane (batch round 34,
	// operator Lane7).
	project, err := publishingProject(root, main)
	if err != nil {
		return fail("the project's place in its repository cannot be read: " + err.Error())
	}
	return publishSteps(project, slug, remote, r)
}
