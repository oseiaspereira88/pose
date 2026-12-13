package cli

// pose cleanup: lists and, with --apply, removes what the engine left under
// TMPDIR, and prunes the worktree registrations of this repository whose
// directory is gone (spec pose-reclaims-its-own-leftovers R2).

import (
	"encoding/json"
	"fmt"
	"io"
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
				report.Failed = append(report.Failed, err.Error())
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
		if msg, err := pruneWorktreeRegistrations(root); err != nil {
			out.Error = "git worktree prune: " + err.Error() + ": " + strings.TrimSpace(string(msg))
		} else {
			out.Pruned = true
		}
	}
	return out
}

// pruneWorktreeRegistrations runs git worktree prune in root; a test
// replaces it to make the prune fail.
var pruneWorktreeRegistrations = func(root string) ([]byte, error) {
	return posemodel.RawHistoryGit(root, "worktree", "prune").CombinedOutput()
}

// listPrunableRegistrations lists the worktrees of root's repository Git
// marks prunable.
func listPrunableRegistrations(root string) ([]string, error) {
	raw, err := posemodel.RawHistoryGit(root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	prunable := []string{}
	current := ""
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			current = strings.TrimPrefix(line, "worktree ")
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			prunable = append(prunable, current)
		}
	}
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
