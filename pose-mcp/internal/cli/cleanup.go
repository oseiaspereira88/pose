package cli

// pose cleanup: lists and, with --apply, removes what the engine left under
// TMPDIR, and prunes the worktree registrations of this repository whose
// directory is gone (spec pose-reclaims-its-own-leftovers R2).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cleanupReport is the JSON form of pose cleanup.
type cleanupReport struct {
	Applied bool                          `json:"applied"`
	Scan    posemodel.LeftoverScan        `json:"scan"`
	Removed int                           `json:"removed"`
	Freed   int64                         `json:"freed_bytes"`
	Failed  []string                      `json:"failed,omitempty"`
	Prune   *cleanupWorktreeRegistrations `json:"worktree_registrations,omitempty"`
	Note    string                        `json:"note,omitempty"`
}

// cleanupWorktreeRegistrations are the registrations of this repository whose
// worktree directory is gone.
type cleanupWorktreeRegistrations struct {
	Prunable []string `json:"prunable"`
	Pruned   bool     `json:"pruned"`
	Error    string   `json:"error,omitempty"`
}

func cmdCleanup(args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	text := func(english, portuguese string) string { return cliText(locale, english, portuguese) }
	jsonOut, apply := false, false
	for _, a := range args {
		switch a {
		case "--json":
			jsonOut = true
		case "--apply":
			apply = true
		case "-h", "--help":
			_, _ = io.WriteString(stdout, text(
				"Usage: pose cleanup [--json] [--apply] — list what the engine left under TMPDIR; --apply removes what no live run uses",
				"Uso: pose cleanup [--json] [--apply] — lista o que o motor deixou no TMPDIR; --apply remove o que nenhum run vivo usa")+"\n")
			return 0
		default:
			_, _ = io.WriteString(stderr, fmt.Sprintf(text("Error: invalid argument: %s\n", "Erro: argumento inválido: %s\n"), a))
			return 2
		}
	}
	report := cleanupReport{Applied: apply}
	root, rootErr := projectRoot()
	// Outside Git the project root falls back to the working directory:
	// there is no registration to check, so none is listed or pruned
	// (batch round 33, reclaims N12).
	if rootErr == nil {
		if err := posemodel.RawHistoryGit(root, "rev-parse", "--git-dir").Run(); err != nil {
			rootErr = err
		}
	}
	retention := 72
	if rootErr == nil {
		var err error
		retention, err = posemodel.HousekeepingRetentionHours(root)
		if err != nil {
			report.Note = fmt.Sprintf("the retention is the default %dh: %v", retention, err)
		}
	} else {
		report.Note = fmt.Sprintf("outside a repository the retention is the default %dh and no worktree registration is checked", retention)
	}
	scan, err := posemodel.ScanLeftovers("", retention, time.Now())
	if err != nil {
		_, _ = io.WriteString(stderr, fmt.Sprintf(text("Error: pose cleanup: %v\n", "Erro: pose cleanup: %v\n"), err))
		return 1
	}
	report.Scan = scan
	if apply {
		for _, e := range scan.Entries {
			if e.Decision != posemodel.LeftoverCollect {
				continue
			}
			if err := posemodel.RemoveLeftover(scan.Dir, e); err != nil {
				// One another collector took is not counted, and not a
				// failure (batch round 32, N1).
				if !errors.Is(err, posemodel.ErrLeftoverGone) {
					report.Failed = append(report.Failed, err.Error())
				}
				continue
			}
			report.Removed++
			report.Freed += e.Bytes
		}
	}
	if rootErr == nil {
		report.Prune = cleanupPrunableRegistrations(root, apply)
	}
	code := 0
	// A prune --apply asked for and Git refused is a failure too (batch
	// round 31, Status).
	if len(report.Failed) > 0 || apply && report.Prune != nil && report.Prune.Error != "" {
		code = 1
	}
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return code
	}
	cleanupPrint(stdout, report, locale)
	return code
}

// cleanupPrunableRegistrations lists, and with apply prunes, the registrations of
// root's repository whose worktree is gone: a removed review runtime leaves
// one behind in the repository that dispatched it.
func cleanupPrunableRegistrations(root string, apply bool) *cleanupWorktreeRegistrations {
	out := &cleanupWorktreeRegistrations{Prunable: []string{}}
	prunable, err := listPrunableRegistrations(root)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.Prunable = prunable
	if apply && len(out.Prunable) > 0 {
		failed := []string{}
		for _, registration := range out.Prunable {
			if msg, err := pruneWorktreeRegistration(root, registration); err != nil {
				failed = append(failed, registration+": "+err.Error()+": "+strings.TrimSpace(string(msg)))
			}
		}
		if len(failed) > 0 {
			out.Error = "git worktree remove: " + strings.Join(failed, "; ")
		} else {
			out.Pruned = true
		}
	}
	return out
}

// pruneWorktreeRegistration forgets one registration whose worktree is
// gone, and no other. It removes only the registration's administrative
// directory in the common Git directory, once the worktree is checked absent
// again and the registration unlocked: never the checkout, so a volume
// remounted at that path meanwhile keeps every file (batch round 33, N3).
// git worktree remove --force would delete a remounted checkout's files. A
// test replaces it to make the removal fail.
var pruneWorktreeRegistration = func(root, worktree string) ([]byte, error) {
	out, err := posemodel.RawHistoryGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return nil, fmt.Errorf("the common Git directory cannot be read: %w", err)
	}
	admin := filepath.Join(gitOutputLine(out), "worktrees")
	entries, err := os.ReadDir(admin)
	if err != nil {
		return nil, err
	}
	want := filepath.Join(worktree, ".git")
	for _, e := range entries {
		dir := filepath.Join(admin, e.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "gitdir"))
		if err != nil || filepath.Clean(gitOutputLine(raw)) != want {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, "locked")); err == nil {
			return nil, fmt.Errorf("the registration of %s is locked", worktree)
		}
		if _, err := os.Lstat(worktree); !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s is present again; its registration is kept", worktree)
		}
		return nil, os.RemoveAll(dir)
	}
	return nil, fmt.Errorf("no registration of %s was found", worktree)
}

// poseRegistration reports whether a registered worktree path is one the
// engine creates: a review runtime's checkout, the worktree directory of a
// review-runtime leftover directly in the temporary directory, or a batch
// worktree beside the project. Another ancestor of the engine's family
// name does not qualify a user's worktree (batch round 33, N2).
func poseRegistration(worktree string) bool {
	if poseBatchWorktreeName.MatchString(filepath.Base(worktree)) {
		return true
	}
	runtime := filepath.Dir(worktree)
	if filepath.Base(worktree) != "worktree" || posemodel.LeftoverFamilyOf(filepath.Base(runtime)) != "review-runtime" {
		return false
	}
	return sameDirectory(filepath.Dir(runtime), os.TempDir())
}

// sameDirectory reports whether a and b name one directory, compared
// after resolving links, or lexically when either cannot be resolved.
func sameDirectory(a, b string) bool {
	ra, aerr := filepath.EvalSymlinks(a)
	rb, berr := filepath.EvalSymlinks(b)
	if aerr != nil || berr != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// poseBatchWorktreeName is the name prepare gives a batch worktree.
var poseBatchWorktreeName = regexp.MustCompile(`^\..+\.pose-batch-[0-9]{8}T[0-9]{6}-[0-9a-f]{8}$`)

// listPrunableRegistrations lists the worktrees of root's repository Git
// marks prunable.
func listPrunableRegistrations(root string) ([]string, error) {
	raw, err := posemodel.RawHistoryGit(root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	// Only the engine's own registrations, gone and not locked: a locked
	// registration is one its owner asked Git to keep (batch round 32, N2).
	prunable := []string{}
	current, gone, locked := "", false, false
	flush := func() {
		if current != "" && gone && !locked && poseRegistration(current) {
			prunable = append(prunable, current)
		}
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			current, gone, locked = strings.TrimPrefix(line, "worktree "), false, false
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			gone = true
		case line == "locked" || strings.HasPrefix(line, "locked "):
			locked = true
		}
	}
	flush()
	return prunable, nil
}

func cleanupPrint(w io.Writer, r cleanupReport, locale cliLocale) {
	text := func(english, portuguese string) string { return cliText(locale, english, portuguese) }
	var b strings.Builder
	defer func() { _, _ = io.WriteString(w, b.String()) }()
	count, bytes := r.Scan.Collectable()
	kept := len(r.Scan.Entries) - count
	b.WriteString(fmt.Sprintf("cleanup.dir=%s\n", r.Scan.Dir))
	b.WriteString(fmt.Sprintf("cleanup.retention_hours=%d\n", r.Scan.RetentionHours))
	for _, e := range r.Scan.Entries {
		b.WriteString(fmt.Sprintf("cleanup.entry.%s=%s %s %s — %s\n", e.Family, e.Decision, e.Path, humanBytes(e.Bytes), e.Reason))
	}
	for _, p := range r.Scan.Problems {
		b.WriteString(fmt.Sprintf("cleanup.problem=%s\n", p))
	}
	b.WriteString(fmt.Sprintf("cleanup.collectable=%d (%s)\n", count, humanBytes(bytes)))
	b.WriteString(fmt.Sprintf("cleanup.kept=%d\n", kept))
	if r.Prune != nil {
		b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.prunable=%d\n", len(r.Prune.Prunable)))
		// Each candidate is named, so the registrations --apply forgets
		// can be inspected first (batch round 33, N14).
		for _, registration := range r.Prune.Prunable {
			b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.candidate=%q reason=%q\n", registration, "the engine's checkout is gone and its registration is unlocked"))
		}
		if r.Prune.Error != "" {
			b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.error=%s\n", r.Prune.Error))
		}
	}
	if r.Applied {
		b.WriteString(fmt.Sprintf("cleanup.removed=%d (%s)\n", r.Removed, humanBytes(r.Freed)))
		for _, f := range r.Failed {
			b.WriteString(fmt.Sprintf("cleanup.failed=%s\n", f))
		}
		if r.Prune != nil && r.Prune.Pruned {
			b.WriteString("cleanup.worktree_registrations.pruned=true" + "\n")
		}
	} else if count > 0 || (r.Prune != nil && len(r.Prune.Prunable) > 0) {
		b.WriteString(text("[hint] pose cleanup --apply removes them", "[hint] pose cleanup --apply os remove") + "\n")
	}
	if r.Note != "" {
		b.WriteString(fmt.Sprintf("cleanup.note=%s\n", r.Note))
	}
}

// humanBytes is n in the largest binary unit that keeps it at least 1.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
