package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"fmt"
	"io"
	"os"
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
	plan, err := posemodel.WorkFor(posemodel.Store{Root: root}).ParallelSpecPlan(slugs, max)
	if err != nil {
		out.Failure("pose specs parallel-plan: " + err.Error())
		return 1
	}
	plan.MaxSource = boundedSource(source)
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
// From a linked worktree the project is the main worktree, so every checkout
// of one repository puts spec worktrees in the same place (batch review round
// 6, F4).
func specWorktreeDir(root, slug string) string {
	// The main worktree is the first record Git lists, whatever its Git
	// directory is called (batch review round 8, N43).
	if out, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "worktree", "list", "--porcelain", "-z")); err == nil {
		if first, _, _ := strings.Cut(string(out), "\x00"); strings.HasPrefix(first, "worktree ") {
			root = filepath.Clean(strings.TrimPrefix(first, "worktree "))
			// A Git directory kept apart without core.worktree leaves Git
			// naming that directory as the main worktree: every checkout
			// shares it, so the family is anchored there, beside it.
			if strings.HasSuffix(root, ".git") {
				root = strings.TrimSuffix(root, ".git")
			}
		}
	}
	return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-wt", slug)
}

// boundedSource is a limit's source as one bounded line.
func boundedSource(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 240 {
		s = s[:240] + "…"
	}
	return s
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
		// NUL-delimited records: a path holding a newline is one field
		// (batch review round 6, F6).
		cmd := posemodel.RawGit("-C", root, "worktree", "list", "--porcelain", "-z")
		var stderrBuf strings.Builder
		cmd.Stderr = &stderrBuf
		raw, err := core.SystemProcesses().Output(cmd)
		if err != nil {
			out.Failure("pose specs worktree: git worktree list: " + err.Error() + gitDiagnostic(stderrBuf.String()))
			return 1
		}
		// Whole records: a prunable worktree whose directory is gone is
		// labelled, never shown as existing (batch review F9).
		// A per-spec worktree is identified by its location, the sibling
		// directory pose specs worktree creates, not by its branch alone; a
		// prunable record keeps Git's reason (batch review F8).
		home := filepath.Dir(specWorktreeDir(root, "x"))
		// Every worktree in that directory is listed under the slug its
		// directory names, whatever its branch: one detached or switched
		// away says so instead of disappearing (batch review round 7, N2).
		for _, record := range strings.Split(string(raw), "\x00\x00") {
			path, branch, detached, prunable, reason := "", "", false, false, ""
			for _, line := range strings.Split(record, "\x00") {
				switch {
				case strings.HasPrefix(line, "worktree "):
					path = strings.TrimPrefix(line, "worktree ")
				case strings.HasPrefix(line, "branch "):
					branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
				case line == "detached":
					detached = true
				case line == "prunable" || strings.HasPrefix(line, "prunable "):
					prunable = true
					reason = strings.TrimSpace(strings.TrimPrefix(line, "prunable"))
				}
			}
			if path == "" || filepath.Clean(filepath.Dir(filepath.FromSlash(path))) != filepath.Clean(home) {
				continue
			}
			name := filepath.Base(filepath.FromSlash(path))
			// Fields are compared raw and shown with control characters
			// quoted (batch review round 7, N5).
			line := displayField(name) + "\t" + displayField(path)
			switch {
			case prunable:
				if reason == "" {
					reason = "Git gave no reason"
				}
				line += "\t(prunable: " + gitDiagnostic(reason)[2:] + "; git worktree prune removes it)"
			case detached:
				line += "\t(detached HEAD)"
			case branch != "spec/"+name:
				line += "\t(on branch " + displayField(branch) + ", not spec/" + displayField(name) + ")"
			}
			out.ContractLine(line)
		}
		return 0
	}
	if slug == "" {
		out.Usage(specsParallelUsage)
		return 2
	}
	spec, err := posemodel.Specs((posemodel.Store{Root: root})).Get(slug)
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
	resolved, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "--verify", "--quiet", "--end-of-options", base+"^{commit}"))
	if err != nil {
		out.Failure("pose specs worktree: --base " + base + " is not a commit of this repository")
		return 1
	}
	commit := strings.TrimSpace(string(resolved))
	rel, err := filepath.Rel(root, spec.Path)
	if err != nil || !commitHoldsSpec(root, commit, filepath.ToSlash(rel), slug) {
		out.Failure(fmt.Sprintf("pose specs worktree: %s does not hold the spec %s (%s); commit the spec first, or pass a --base that holds it", base, slug, filepath.ToSlash(rel)))
		return 1
	}
	dir := specWorktreeDir(root, slug)
	// The destination is the sibling directory itself: neither it nor its
	// parent may be a link that leads elsewhere, and it must not exist yet
	// (batch review F4).
	// A lookup that fails for any reason but absence refuses (batch review
	// round 6, F7).
	if _, err := os.Lstat(dir); err == nil {
		out.Failure("pose specs worktree: " + dir + " already exists")
		return 1
	} else if !os.IsNotExist(err) {
		out.Failure("pose specs worktree: " + dir + " cannot be inspected: " + err.Error())
		return 1
	}
	parent, err := os.Lstat(filepath.Dir(dir))
	if info := parent; err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		out.Failure("pose specs worktree: " + filepath.Dir(dir) + " is not a plain directory")
		return 1
	} else if err != nil && !os.IsNotExist(err) {
		out.Failure("pose specs worktree: " + filepath.Dir(dir) + " cannot be inspected: " + err.Error())
		return 1
	}
	branch := "spec/" + slug
	// The branch name is checked by Git's own rule in preview and apply
	// alike (batch review round 6, F8).
	if err := core.SystemProcesses().Run(posemodel.RawGit("check-ref-format", "--branch", branch)); err != nil {
		out.Failure("pose specs worktree: " + branch + " is not a valid branch name")
		return 1
	}
	// A branch already there, or a ref named like its namespace, makes the
	// add fail: preview and apply both say so first (batch review round 7,
	// N4).
	for _, ref := range []string{"refs/heads/" + branch, "refs/heads/spec"} {
		if core.SystemProcesses().Run(posemodel.RawGit("-C", root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref)) == nil {
			out.Failure("pose specs worktree: " + strings.TrimPrefix(ref, "refs/heads/") + " already exists as a branch; remove or rename it, or pick the existing worktree")
			return 1
		}
	}
	command := []string{"-C", root, "worktree", "add", "-b", branch, "--", dir, commit}
	out.ContractLine(fmt.Sprintf("%s -> %s (branch %s from %s)", slug, dir, branch, base))
	if !apply {
		// Each argument quoted as a shell would need it (batch review F9).
		quoted := make([]string, len(command))
		for i, arg := range command {
			quoted[i] = shellWord(arg)
		}
		out.ContractLine("preview only; rerun with --apply to run: git " + strings.Join(quoted, " "))
		return 0
	}
	// A parent that did not exist at the preflight is made now, as a plain
	// directory, so its identity is recorded before Git runs and checked
	// after: verification is never skipped for want of a "before" (batch
	// round 20, IO-N5).
	if parent == nil {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			out.Failure("pose specs worktree: " + filepath.Dir(dir) + " cannot be created: " + err.Error())
			return 1
		}
		made, err := os.Lstat(filepath.Dir(dir))
		if err != nil || made.Mode()&os.ModeSymlink != 0 || !made.IsDir() {
			out.Failure("pose specs worktree: " + filepath.Dir(dir) + " is not a plain directory")
			return 1
		}
		parent = made
	}
	// Git's output is kept for the diagnostic only up to a bound (batch
	// review round 7, N6).
	add := posemodel.RawGit(command...)
	captured := &boundedText{limit: 64 << 10}
	add.Stdout, add.Stderr = captured, captured
	if err := core.SystemProcesses().Run(add); err != nil {
		// The execution error is kept beside Git's own output, which can
		// be empty when Git did not start (batch review F13).
		out.Failure("pose specs worktree: git worktree add: " + err.Error() + gitDiagnostic(captured.String()))
		return 1
	}
	// Git takes the destination by path, so no handle can bind it: the
	// parent checked above must still be the same directory, and the
	// worktree a plain directory in it, once Git is done (spec
	// pose-instance-io-is-bound-to-the-checked-object R3, D2).
	if problem := specWorktreeLandedWhereChecked(dir, parent); problem != "" {
		out.Failure("pose specs worktree: " + problem + "; inspect it with git worktree list before using it")
		return 1
	}
	out.Hint("merging the branch back stays with you")
	return 0
}

// betweenSpecWorktreeAddAndCheck lets a test change the parent while Git runs.
var betweenSpecWorktreeAddAndCheck func(dir string)

// specWorktreeLandedWhereChecked reports, or "", whether dir is a plain
// directory inside the parent that was checked before git worktree add.
// Without a recorded parent nothing can be verified, and that is a failure.
func specWorktreeLandedWhereChecked(dir string, before os.FileInfo) string {
	if betweenSpecWorktreeAddAndCheck != nil {
		betweenSpecWorktreeAddAndCheck(dir)
	}
	after, err := os.Lstat(filepath.Dir(dir))
	if before == nil || err != nil || after.Mode()&os.ModeSymlink != 0 || !after.IsDir() || !os.SameFile(before, after) {
		return filepath.Dir(dir) + " changed while the worktree was added"
	}
	info, err := os.Lstat(dir)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return dir + " is not the plain directory Git was asked to create"
	}
	return ""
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

// commitHoldsSpec reports whether commit holds the spec slug, at rel or at
// its other instance-layout spelling, with that slug in its frontmatter: a
// different file at the same path is not the spec (batch review F3).
func commitHoldsSpec(root, commit, rel, slug string) bool {
	candidates := []string{rel}
	if other := posemodel.OtherLayoutSpelling(rel); other != "" && other != rel {
		candidates = append(candidates, other)
	}
	for _, candidate := range candidates {
		for _, file := range []string{candidate, strings.TrimSuffix(candidate, "/") + "/spec.md"} {
			// The tree entry must be a regular file: a tracked symlink's
			// target bytes are not a spec (batch review round 7, N3).
			entry, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "ls-tree", "-z", "--end-of-options", commit, "--", file))
			if err != nil {
				continue
			}
			if fields := strings.Fields(strings.SplitN(string(entry), "\t", 2)[0]); len(fields) != 3 || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
				continue
			}
			// The size is checked before the object is read (batch review
			// round 6, F9).
			size, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "cat-file", "-s", "--end-of-options", commit+":"+file))
			if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); err != nil || perr != nil || n > 4<<20 {
				continue
			}
			raw, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "cat-file", "-p", "--end-of-options", commit+":"+file))
			if err != nil || len(raw) > 4<<20 {
				continue
			}
			// The slug a frontmatter names, or the one its path gives when it
			// names none, as the live catalogue reads it (batch review round
			// 8, N44).
			fm, _ := posemodel.SplitFrontmatter(string(raw))
			if fm["slug"] == slug || fm["slug"] == "" && posemodel.SpecSlugForPath(file) == slug {
				return true
			}
		}
	}
	return false
}

// shellWord is s as a POSIX shell word, quoted only when it needs it.
func shellWord(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@^+", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// displayField is s for one tab-separated listing field: quoted when it holds
// a control character, so a name cannot break the line or the terminal.
func displayField(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

// boundedText keeps at most limit bytes of what is written and drops the
// rest, never failing the writer.
type boundedText struct {
	limit int
	buf   strings.Builder
}

func (b *boundedText) Write(p []byte) (int, error) {
	if room := b.limit - b.buf.Len(); room > 0 {
		if len(p) > room {
			b.buf.Write(p[:room])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *boundedText) String() string { return b.buf.String() }
