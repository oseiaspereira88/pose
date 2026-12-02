package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

const specsParallelUsage = "Usage: pose specs parallel-plan [<slug>...] [--max <n>] [--json] | pose specs worktree <slug> [--base <ref>] [--apply] | pose specs worktree --list"

// cmdSpecsParallelPlan prints which specs can be implemented at once (spec
// pose-parallel-spec-execution R2, R4).
func cmdSpecsParallelPlan(root string, args []string, stdout, stderr io.Writer) int {
	out := render(stdout, stderr)
	asJSON := false
	max := 0
	slugs := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--max":
			if i+1 >= len(args) {
				out.Usage(specsParallelUsage)
				return 2
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 1 {
				out.Failure("pose specs parallel-plan: --max must be a positive integer")
				return 2
			}
			max = n
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				out.UnknownToken("flag", args[i], []string{"--max", "--json"})
				out.Usage(specsParallelUsage)
				return 2
			}
			slugs = append(slugs, args[i])
		}
	}
	source := "--max"
	if max == 0 {
		max, source = posemodel.MaxParallelSpecs(root), "setting work.max_parallel_specs"
	}
	plan, err := posemodel.Store{Root: root}.ParallelSpecPlan(slugs, max)
	if err != nil {
		out.Failure("pose specs parallel-plan: " + err.Error())
		return 1
	}
	if asJSON {
		raw, err := json.MarshalIndent(plan, "", "  ")
		if err != nil {
			out.Failure("pose specs parallel-plan: " + err.Error())
			return 1
		}
		out.ContractLine(string(raw))
		return 0
	}
	out.ContractLine(fmt.Sprintf("%d spec(s) in %d batch(es), at most %d at once (%s)", len(plan.Footprints), len(plan.Batches), plan.Max, source))
	byComponent := 0
	for _, fp := range plan.Footprints {
		if !fp.ByArtifacts {
			byComponent++
		}
	}
	for i, batch := range plan.Batches {
		out.ContractLine(fmt.Sprintf("batch %d: %s", i+1, strings.Join(batch, ", ")))
	}
	if byComponent > 0 {
		out.Hint(fmt.Sprintf("%d spec(s) declare no artifacts and were judged by their components; declaring artifacts lets more of them run together", byComponent))
	}
	return 0
}

// specWorktreeDir is where a spec's worktree goes: beside the project, in
// <project>-wt/<slug>.
func specWorktreeDir(root, slug string) string {
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-wt", slug)
}

// cmdSpecsWorktree creates or lists the per-spec worktrees (R3).
func cmdSpecsWorktree(root string, args []string, stdout, stderr io.Writer) int {
	out := render(stdout, stderr)
	apply, list := false, false
	base := "HEAD"
	slug := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--apply":
			apply = true
		case "--list":
			list = true
		case "--base":
			if i+1 >= len(args) {
				out.Usage(specsParallelUsage)
				return 2
			}
			base = args[i+1]
			i++
		default:
			if strings.HasPrefix(args[i], "-") || slug != "" {
				out.Usage(specsParallelUsage)
				return 2
			}
			slug = args[i]
		}
	}
	if list {
		raw, err := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output()
		if err != nil {
			out.Failure("pose specs worktree: git worktree list: " + err.Error())
			return 1
		}
		path := ""
		for _, line := range strings.Split(string(raw), "\n") {
			switch {
			case strings.HasPrefix(line, "worktree "):
				path = strings.TrimPrefix(line, "worktree ")
			case strings.HasPrefix(line, "branch refs/heads/spec/"):
				out.ContractLine(strings.TrimPrefix(line, "branch refs/heads/spec/") + "\t" + path)
			}
		}
		return 0
	}
	if slug == "" {
		out.Usage(specsParallelUsage)
		return 2
	}
	if _, err := (posemodel.Store{Root: root}).GetSpec(slug); err != nil {
		out.Failure("pose specs worktree: " + err.Error())
		return 1
	}
	dir := specWorktreeDir(root, slug)
	branch := "spec/" + slug
	command := []string{"git", "-C", root, "worktree", "add", "-b", branch, dir, base}
	out.ContractLine(fmt.Sprintf("%s -> %s (branch %s from %s)", slug, dir, branch, base))
	if !apply {
		out.ContractLine("preview only; rerun with --apply to run: " + strings.Join(command, " "))
		return 0
	}
	if raw, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
		out.Failure("pose specs worktree: " + strings.TrimSpace(string(raw)))
		return 1
	}
	out.Hint("merging the branch back stays with you")
	return 0
}
