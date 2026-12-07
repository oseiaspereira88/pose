package cli

import (
	"bytes"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// reviewRecordDirs are the layout-1 directories the review ledger writes:
// what a review run, its conclusion and its sealed inputs leave behind (spec
// pose-close-orders-the-batch-records R1).
var reviewRecordDirs = []string{
	"review-runs/", "review-run-ledger/", "review-run-proofs/", "review-attempts/",
	"review-conclusions/", "review-continuations/", "review-attestations/",
	"review-bundles/", "review-attribution-supplements/",
}

// isReviewRecordPath reports whether a project-relative path is a review
// ledger record in root's layout.
func isReviewRecordPath(root, path string) bool {
	for _, dir := range reviewRecordDirs {
		prefix := posemodel.InstanceRel(root, ".pose/"+dir)
		if strings.HasPrefix(path, prefix) && len(path) > len(prefix) {
			return true
		}
	}
	return false
}

// worktreeChanges lists the changed and untracked paths of root's worktree,
// relative to root. A rename or copy is reported by both its paths, so it is
// never mistaken for a record alone.
func worktreeChanges(root string) ([]string, error) {
	prefix, err := exec.Command("git", "-C", root, "rev-parse", "--show-prefix").Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	raw, err := exec.Command("git", "-C", root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames").Output()
	if err != nil {
		return nil, fmt.Errorf("git status: %w", err)
	}
	base := strings.TrimSpace(string(prefix))
	seen := map[string]bool{}
	paths := []string{}
	for _, entry := range bytes.Split(raw, []byte{0}) {
		if len(entry) < 4 {
			continue
		}
		path := string(entry[3:])
		if base != "" {
			if !strings.HasPrefix(path, base) {
				// A change outside root is still a change: it is reported
				// as is and is never a record.
				path = "../" + path
			} else {
				path = strings.TrimPrefix(path, base)
			}
		}
		if !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// splitReviewRecords separates the review ledger records from every other
// change.
func splitReviewRecords(root string, paths []string) (records, others []string) {
	for _, path := range paths {
		if isReviewRecordPath(root, path) {
			records = append(records, path)
		} else {
			others = append(others, path)
		}
	}
	return records, others
}

// commitPaths commits exactly paths, whatever else the index holds, under
// one POSE-Spec trailer.
func commitPaths(root string, paths []string, subject, slug string) (string, error) {
	if len(paths) == 0 {
		return "", nil
	}
	add := append([]string{"-C", root, "add", "-A", "--"}, paths...)
	if out, err := exec.Command("git", add...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add: %v: %s", err, strings.TrimSpace(string(out)))
	}
	commit := append([]string{"-C", root, "commit", "-q", "-m", subject, "-m", "POSE-Spec: " + slug, "--"}, paths...)
	if out, err := exec.Command("git", commit...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("git commit: %v: %s", err, strings.TrimSpace(string(out)))
	}
	head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(string(head)), nil
}

// commitReviewRecords commits the review records of the worktree under the
// batch's trailer before a close, and refuses when anything else outside the
// closeout's own outputs changed (R2): the close must still see a worktree
// that describes a commit. The closeout's outputs (indexes, results) are left
// for the close, which regenerates them.
func commitReviewRecords(store posemodel.Store, root, ref, slug string) (string, []string, error) {
	paths, err := store.CloseoutBlockingChanges(ref)
	if err != nil {
		return "", nil, err
	}
	records, others := splitReviewRecords(root, paths)
	if len(others) > 0 {
		return "", nil, fmt.Errorf("--commit-records commits only review records, and the close is also kept by %s; commit or discard those first", strings.Join(others, ", "))
	}
	commit, err := commitPaths(root, records, "chore(pose): record the review of "+ref, slug)
	return commit, records, err
}

// recordsCommitHint names the command that commits uncommitted review records
// when they are all that keeps a close from planning (R1).
func recordsCommitHint(store posemodel.Store, root, ref string) string {
	paths, err := store.CloseoutBlockingChanges(ref)
	if err != nil || len(paths) == 0 {
		return ""
	}
	records, others := splitReviewRecords(root, paths)
	if len(records) == 0 || len(others) > 0 {
		return ""
	}
	return fmt.Sprintf("the uncommitted changes are %d review record(s): an approval closes a spec only once it is in history; commit them under the batch's trailer with `pose close %s --apply --commit-records <batch spec slug>`", len(records), ref)
}
