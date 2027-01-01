package pose

import (
	"context"
	"github.com/harne8/pose-mcp/internal/delivery"
	"os/exec"
	"path/filepath"
	"strings"
)

// Spec pose-spec-facts-evidence-binding: the facts and the attribution of change sets read the
// trailers of the history in one way.

// RawHistoryGit is a git command on root's raw object history: replace refs
// (--no-replace-objects) and grafts (GIT_GRAFT_FILE at the always-empty null
// device, which overrides both the repository's graft file and one the
// environment names) never change which commits carry a trailer, what a change
// set holds, or what a later removal is judged on (spec
// pose-delivery-later-removal R3, review round 4 LR-R4-01).
func RawHistoryGit(root string, args ...string) *exec.Cmd {
	return gitCommand(append([]string{"--no-replace-objects", "-C", root}, args...)...)
}

// RawHistoryGitContext is RawHistoryGit under ctx.
func RawHistoryGitContext(ctx context.Context, root string, args ...string) *exec.Cmd {
	return gitCommandContext(ctx, append([]string{"--no-replace-objects", "-C", root}, args...)...)
}

// GitHooksDir is the directory git runs the hooks of root from: a linked worktree shares the
// one of its common directory, and core.hooksPath moves it. Where git cannot answer it is
// `.git/hooks`, which is where a repository would keep them.
func GitHooksDir(root string) string {
	out, err := engineEffects().Output(RawHistoryGit(root, "rev-parse", "--git-path", "hooks"))
	if err != nil {
		return filepath.Join(root, ".git", "hooks")
	}
	dir := strings.TrimSuffix(string(out), "\n")
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(root, dir)
}

// RawGit is RawHistoryGit for a caller whose arguments already say where to read.
func RawGit(args ...string) *exec.Cmd {
	return gitCommand(append([]string{"--no-replace-objects"}, args...)...)
}

// SpecTrailerCommits reads the history of root and returns the commits that carry the trailer of
// slug, the way the attribution of change sets does. An error is a history that could not be
// read, which is not a history without commits.
func SpecTrailerCommits(root, slug string) ([]string, error) {
	out, err := engineEffects().Output(RawHistoryGit(root, delivery.SpecTrailerLogArgs...))
	if err != nil {
		// A confirmed unborn HEAD has no history and attributes nothing,
		// as the CLI's attribution reads it (batch round 20,
		// attribution-follows-head F2).
		if delivery.HeadIsUnborn(func(args ...string) ([]byte, error) { return engineEffects().Output(RawHistoryGit(root, args...)) }) {
			return nil, nil
		}
		return nil, err
	}
	return delivery.ParseSpecTrailerLog(out)[slug], nil
}
