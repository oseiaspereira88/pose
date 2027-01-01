package pose

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The queue ledger lives beside the writer locks, in the common Git directory.
// Every worktree of a repository reads the same reservations, and deleting the
// disposable cache releases none. Outside Git it stays in the project.
const nextQueueLock = "next-work.lock"

// queueLedgerName tells apart the projects of one repository by where each
// sits in its work tree, which is the same in every worktree.
func queueLedgerName(prefix string) string {
	if prefix == "" {
		return "next-work-v1.json"
	}
	return "next-work-v1-" + strings.TrimPrefix(storageDigest(prefix), "sha256:")[:16] + ".json"
}

func queueProjectPrefix(root string) (string, error) {
	out, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--show-prefix"))
	if err != nil {
		if enclosingGitEntry(root) != "" {
			return "", fmt.Errorf("pose: Git could not say where the project sits in its work tree: %w", err)
		}
		return "", nil
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// openQueueDir opens the ledger directory. A read makes nothing: with no
// directory yet it answers os.ErrNotExist, and no reservation exists.
func openQueueDir(root string, create bool) (*os.Root, string, error) {
	prefix, err := queueProjectPrefix(root)
	if err != nil {
		return nil, "", err
	}
	name := queueLedgerName(prefix)
	if create {
		dir, err := instanceLockRoot(root)
		return dir, name, err
	}
	out, err := probeLockCommonDir(root)
	if err == nil {
		common := filepath.Clean(strings.TrimSpace(string(out)))
		dir, err := OpenInstanceDir(filepath.Dir(common), filepath.Base(common)+"/pose-locks", false)
		return dir, name, err
	}
	if inside := enclosingGitEntry(root); inside != "" {
		return nil, "", fmt.Errorf("pose: %s is in a Git work tree (%s) but Git could not resolve its common directory", root, inside)
	}
	instance, err := filepath.Rel(root, filepath.Dir(InstancePath(root, "project.json")))
	if err != nil {
		return nil, "", err
	}
	dir, err := OpenInstanceDir(root, filepath.ToSlash(filepath.Join(instance, ".locks")), false)
	return dir, name, err
}

// withQueueLock serializes the writers of the ledger over every worktree: the
// governance guard covers one checkout only.
func withQueueLock(root string, run func() error) error {
	release, err := lockInstanceFile(root, nextQueueLock)
	if err != nil {
		return fmt.Errorf("work reservation lock: %w", err)
	}
	defer release()
	return run()
}

func invalidQueueLedger(dir *os.Root, name string) error {
	return errors.New("invalid work reservation ledger " + filepath.Join(dir.Name(), name) + ": once no agent holds a reservation, remove it to start an empty one")
}

// siblingWorktree is another worktree of the repository that is still there.
type siblingWorktree struct{ path, branch string }

func otherWorktrees(files Files, root string) ([]siblingWorktree, error) {
	if enclosingGitEntry(root) == "" {
		return nil, nil
	}
	here, err := captureGovernanceGit(files, root, governanceProducerFromFiles(files, "next"), "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	raw, err := captureGovernanceGit(files, root, governanceProducerFromFiles(files, "next"), "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	var out []siblingWorktree
	for _, record := range strings.Split(string(raw), "\x00\x00") {
		var w siblingWorktree
		gone := false
		for _, line := range strings.Split(record, "\x00") {
			if p, ok := strings.CutPrefix(line, "worktree "); ok {
				w.path = p
			}
			if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
				w.branch = b
			}
			gone = gone || line == "bare" || line == "prunable" || strings.HasPrefix(line, "prunable ")
		}
		if w.path != "" && !gone && filepath.Clean(w.path) != filepath.Clean(strings.TrimRight(string(here), "\r\n")) {
			out = append(out, w)
		}
	}
	return out, nil
}

// specsInOtherWorktrees are the specs another worktree of the repository is
// implementing, by the branch `pose specs worktree` makes for each. Their
// status here is the one of before that work, so it cannot say they are taken.
func specsInOtherWorktrees(files Files, root string) (map[string]bool, error) {
	taken := map[string]bool{}
	siblings, err := otherWorktrees(files, root)
	for _, w := range siblings {
		if slug, ok := strings.CutPrefix(w.branch, "spec/"); ok {
			taken[slug] = true
		}
	}
	return taken, err
}

// reviewsInOtherWorktrees marks as busy the reviews running from another
// worktree: each keeps its own run markers, and a review outlasts the
// reservation that came before it. An unreadable marker refuses the answer, as
// one of this checkout does.
func reviewsInOtherWorktrees(files Files, root string, busy map[string]bool) error {
	siblings, err := otherWorktrees(files, root)
	if err != nil || len(siblings) == 0 {
		return err
	}
	prefix, err := queueProjectPrefix(root)
	if err != nil {
		return err
	}
	for _, w := range siblings {
		runs, lost, err := (DelegationActivity{Root: filepath.Join(w.path, filepath.FromSlash(prefix))}).ListDelegationActive()
		if err == nil && len(lost) > 0 {
			err = errors.New(lost[0])
		}
		if err != nil {
			return fmt.Errorf("pose: reading the runs of worktree %s: %w", w.path, err)
		}
		for _, r := range runs {
			if r.Purpose == ReviewBriefKindReview && r.Liveness != LockOwnerDead {
				busy[r.Scope] = true
			}
		}
	}
	return nil
}
