package cli

import (
	"encoding/json"
	"fmt"
	"io"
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
	// --max wins over work.max_parallel_specs; a setting set aside says why
	// (batch review F10).
	source := "--max"
	if max == 0 {
		var problem string
		max, source, problem = posemodel.MaxParallelSpecsChoice(root)
		if problem != "" {
			source = "default 1: " + problem
		}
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
	for _, fp := range plan.Footprints {
		if deps := plan.Blocked[fp.Slug]; len(deps) > 0 {
			out.ContractLine(fmt.Sprintf("blocked: %s waits for %s", fp.Slug, strings.Join(deps, ", ")))
		}
		if fp.Unreadable != "" {
			out.Hint(fmt.Sprintf("%s: the declared artifacts cannot be read (%s), so it runs alone", fp.Slug, fp.Unreadable))
		}
	}
	if len(plan.Cycles) > 0 {
		out.Hint("a dependency cycle was broken by placing alone: " + strings.Join(plan.Cycles, ", "))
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
	apply, list, baseGiven := false, false, false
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
			base, baseGiven = args[i+1], true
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
		// The list form takes nothing else (batch review F8).
		if apply || slug != "" || baseGiven {
			out.Usage(specsParallelUsage)
			return 2
		}
		cmd := posemodel.RawGit("-C", root, "worktree", "list", "--porcelain")
		var stderrBuf strings.Builder
		cmd.Stderr = &stderrBuf
		raw, err := cmd.Output()
		if err != nil {
			out.Failure("pose specs worktree: git worktree list: " + err.Error() + gitDiagnostic(stderrBuf.String()))
			return 1
		}
		// Whole records: a prunable worktree whose directory is gone is
		// labelled, never shown as existing (batch review F9).
		for _, record := range strings.Split(string(raw), "\n\n") {
			path, branch, prunable := "", "", false
			for _, line := range strings.Split(record, "\n") {
				switch {
				case strings.HasPrefix(line, "worktree "):
					path = strings.TrimPrefix(line, "worktree ")
				case strings.HasPrefix(line, "branch refs/heads/spec/"):
					branch = strings.TrimPrefix(line, "branch refs/heads/spec/")
				case line == "prunable" || strings.HasPrefix(line, "prunable "):
					prunable = true
				}
			}
			if branch == "" {
				continue
			}
			if prunable {
				out.ContractLine(branch + "\t" + path + "\t(prunable: the directory is gone; git worktree prune removes it)")
				continue
			}
			out.ContractLine(branch + "\t" + path)
		}
		return 0
	}
	if slug == "" {
		out.Usage(specsParallelUsage)
		return 2
	}
	spec, err := (posemodel.Store{Root: root}).GetSpec(slug)
	if err != nil {
		out.Failure("pose specs worktree: " + err.Error())
		return 1
	}
	// The base is resolved to a commit before it reaches git worktree add:
	// a value that looks like an option is refused (batch review F6), and the
	// commit must hold the spec (F7).
	if strings.HasPrefix(base, "-") {
		out.Failure("pose specs worktree: --base must name a commit, not an option")
		return 2
	}
	resolved, err := posemodel.RawGit("-C", root, "rev-parse", "--verify", "--quiet", "--end-of-options", base+"^{commit}").Output()
	if err != nil {
		out.Failure("pose specs worktree: --base " + base + " is not a commit of this repository")
		return 1
	}
	commit := strings.TrimSpace(string(resolved))
	rel, err := filepath.Rel(root, spec.Path)
	if err != nil || posemodel.RawGit("-C", root, "cat-file", "-e", commit+":"+filepath.ToSlash(rel)).Run() != nil {
		out.Failure(fmt.Sprintf("pose specs worktree: %s does not hold the spec %s (%s); commit the spec first, or pass a --base that holds it", base, slug, filepath.ToSlash(rel)))
		return 1
	}
	dir := specWorktreeDir(root, slug)
	branch := "spec/" + slug
	command := []string{"-C", root, "worktree", "add", "-b", branch, "--", dir, commit}
	out.ContractLine(fmt.Sprintf("%s -> %s (branch %s from %s)", slug, dir, branch, base))
	if !apply {
		out.ContractLine("preview only; rerun with --apply to run: git " + strings.Join(command, " "))
		return 0
	}
	if raw, err := posemodel.RawGit(command...).CombinedOutput(); err != nil {
		// The execution error is kept beside Git's own output, which can
		// be empty when Git did not start (batch review F13).
		out.Failure("pose specs worktree: git worktree add: " + err.Error() + gitDiagnostic(string(raw)))
		return 1
	}
	out.Hint("merging the branch back stays with you")
	return 0
}

// gitDiagnostic is Git's own message, bounded, after a colon, or "".
func gitDiagnostic(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 512 {
		text = text[:512]
	}
	if text == "" {
		return ""
	}
	return ": " + text
}
