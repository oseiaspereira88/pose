package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"strings"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/release"
)

func cmdRelease(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "Usage: pose release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw> [options]")
	}
	action := args[0]
	args = args[1:]
	switch action {
	case "plan":
		return cmdReleasePlan(root, args, stdout, stderr)
	case "prepare":
		return cmdReleasePrepare(root, args, stdout, stderr)
	case "check":
		return cmdReleaseCheck(root, args, stdout, stderr)
	case "notes":
		return cmdReleaseNotesSnapshot(root, args, stdout, stderr)
	case "record":
		return cmdReleaseRecord(root, args, stdout, stderr)
	case "status":
		return cmdReleaseStatus(root, args, stdout, stderr)
	case "open-next":
		return cmdReleaseOpenNext(root, args, stdout, stderr)
	case "backfill":
		return cmdReleaseBackfill(root, args, stdout, stderr)
	case "withdraw":
		return cmdReleaseWithdraw(root, args, stdout, stderr)
	default:
		return usageError(stderr, "Usage: pose release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw> [options]")
	}
}

func releaseArg(args []string, name string) (string, bool, error) {
	value := ""
	found := false
	for i := 0; i < len(args); i++ {
		if args[i] == name {
			if found || i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return "", false, fmt.Errorf("%s requires one value", name)
			}
			value = args[i+1]
			found = true
			i++
		}
	}
	return value, found, nil
}

func releaseFlag(args []string, name string) bool {
	for _, arg := range args {
		if arg == name {
			return true
		}
	}
	return false
}

func rejectReleaseArgs(args []string, allowedValues, allowedFlags map[string]bool) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if allowedFlags[arg] {
			continue
		}
		if allowedValues[arg] {
			i++
			if i >= len(args) {
				return fmt.Errorf("%s requires a value", arg)
			}
			continue
		}
		return fmt.Errorf("unexpected argument %s", arg)
	}
	return nil
}

func cmdReleasePlan(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true, "--scope": true}, map[string]bool{"--json": true, "--allow-moved-claims": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	scope, set, e := releaseArg(args, "--scope")
	if e != nil || set && scope == "" {
		return usageError(stderr, "invalid --scope")
	}
	target, ok, err := releaseArg(args, "--version")
	if err != nil || !ok {
		return usageError(stderr, "pose release plan: --version is required")
	}
	result, err := posemodel.ReleasePlans(posemodel.Store{Root: root}).PlanReleaseScope(target, releaseFlag(args, "--allow-moved-claims"), scope)
	if err != nil {
		fmt.Fprintln(stderr, "pose release plan:", err)
		return 1
	}
	if releaseFlag(args, "--json") {
		raw, _ := json.MarshalIndent(result, "", "  ")
		fmt.Fprintln(stdout, string(raw))
	} else {
		fmt.Fprintf(stdout, "Release plan %s scope=%s: %d fragments, recommendation=%s, digest=%s (dry-run)\n", target, result.Scope, result.Count, result.Recommendation, result.Binding)
		for _, blocker := range result.Blockers {
			render(stdout, stderr).Field("release.blocker", blocker)
		}
	}
	return 0
}

func cmdReleasePrepare(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true, "--expect-plan": true, "--scope": true}, map[string]bool{"--apply": true, "--json": true, "--allow-moved-claims": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	scope, set, e := releaseArg(args, "--scope")
	if e != nil || set && scope == "" {
		return usageError(stderr, "invalid --scope")
	}
	target, ok, _ := releaseArg(args, "--version")
	if !ok {
		return usageError(stderr, "pose release prepare: --version is required")
	}
	store := posemodel.Store{Root: root}
	allow := releaseFlag(args, "--allow-moved-claims")
	expected, has, err := releaseArg(args, "--expect-plan")
	if err != nil || has && expected == "" {
		return usageError(stderr, "invalid --expect-plan")
	}
	asJSON := releaseFlag(args, "--json")
	if !releaseFlag(args, "--apply") || allow && !asJSON {
		p, err := posemodel.ReleasePlans(store).PlanReleaseScope(target, allow, scope)
		if err == nil && !asJSON {
			for _, c := range p.Conditions {
				if c.State == "waived" {
					render(stdout, stderr).Field("release.allowed.moved-claim", c.Condition)
				}
			}
		}
		if !releaseFlag(args, "--apply") {
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if has && p.Binding != expected {
				fmt.Fprintln(stderr, "stale release plan")
				return 1
			}
			if asJSON {
				_ = writeJSON(stdout, p)
			} else if len(p.Blockers) > 0 {
				fmt.Fprintln(stderr, strings.Join(p.Blockers, "; "))
			} else {
				fmt.Fprintf(stdout, "Would prepare %s with %d fragments (dry-run); rerun with --apply.\n", target, p.Count)
			}
			if len(p.Blockers) > 0 {
				return 1
			}
			return 0
		}
	}
	return releaseOperationOutput(posemodel.ReleaseWrites(store).PrepareReleaseScope(target, allow, expected, scope), asJSON, stdout, stderr)
}

func releaseOperationOutput(r posemodel.OperationResult, asJSON bool, stdout, stderr io.Writer) int {
	if asJSON {
		_ = writeJSON(stdout, r)
	} else if r.Error != nil {
		fmt.Fprintln(stderr, r.Step, r.Error.Message, r.NextAction)
	} else if r.Outcome == posemodel.OutcomeAlreadySatisfied {
		fmt.Fprintln(stdout, "Release already prepared or recorded (idempotent).")
	} else {
		fmt.Fprintln(stdout, r.Operation, r.Scope, "completed")
	}
	if r.Error != nil {
		return 1
	}
	return 0
}

func cmdReleaseCheck(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true}, map[string]bool{"--strict": true, "--json": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	target, ok, _ := releaseArg(args, "--version")
	if !ok {
		return usageError(stderr, "pose release check: --version is required")
	}
	verdict := posemodel.ReleaseChecks(posemodel.Store{Root: root}).Verdict(target)
	if releaseFlag(args, "--json") {
		raw, _ := json.MarshalIndent(map[string]any{"version": target, "valid": verdict.Valid, "tagged": verdict.Tagged, "tag_commit": verdict.TagCommit, "gaps": verdict.Gaps, "snapshot_limits": verdict.Limits}, "", "  ")
		fmt.Fprintln(stdout, string(raw))
	} else if verdict.Valid {
		fmt.Fprintf(stdout, "Release %s: valid prepared snapshot; tagged=%t.\n", target, verdict.Tagged)
		for _, limit := range verdict.Limits {
			render(stdout, stderr).Field("release.not_reverified", limit)
		}
	} else {
		for _, gap := range verdict.Gaps {
			fmt.Fprintln(stderr, "release:", gap)
		}
	}
	if !verdict.Valid && releaseFlag(args, "--strict") {
		return 1
	}
	return 0
}

func cmdReleaseNotesSnapshot(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true}, nil); err != nil {
		return usageError(stderr, err.Error())
	}
	target, ok, _ := releaseArg(args, "--version")
	if !ok {
		return usageError(stderr, "pose release notes: --version is required")
	}
	if err := posemodel.ValidateReleaseVersion(target); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	raw, err := posemodel.ReleaseChecks(posemodel.Store{Root: root}).Notes(target)
	if err != nil {
		fmt.Fprintln(stderr, "pose release notes:", err)
		return 1
	}
	_, _ = stdout.Write(raw)
	return 0
}

func cmdReleaseRecord(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true, "--event": true, "--evidence": true}, map[string]bool{"--json": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	target, ok, _ := releaseArg(args, "--version")
	if !ok {
		return usageError(stderr, "pose release record: --version required")
	}
	state, ok, _ := releaseArg(args, "--event")
	if !ok || !map[string]bool{"tagged": true, "published": true, "verified": true, "failed": true, "yanked": true}[state] {
		return usageError(stderr, "pose release record: legal --event required")
	}
	evidencePath, ok, _ := releaseArg(args, "--evidence")
	if !ok {
		return usageError(stderr, "pose release record: --evidence required")
	}
	if _, err := confinedProjectPath(root, evidencePath); err != nil {
		return usageError(stderr, "pose release record: evidence path must remain inside project")
	}
	return releaseOperationOutput(posemodel.ReleaseWrites(posemodel.Store{Root: root}).RecordReleaseEvent(target, state, evidencePath), releaseFlag(args, "--json"), stdout, stderr)
}

func confinedProjectPath(root, path string) (string, error) {
	return posemodel.ConfinedProjectPath(root, path)
}

func cmdReleaseStatus(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true}, map[string]bool{"--json": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	target, _, _ := releaseArg(args, "--version")
	if target != "" && posemodel.ValidateReleaseVersion(target) != nil {
		return usageError(stderr, "invalid release version")
	}
	status, err := posemodel.ReleaseHistory(posemodel.Store{Root: root}).GetReleaseStatus(target)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if releaseFlag(args, "--json") {
		raw, _ := json.MarshalIndent(status, "", "  ")
		fmt.Fprintln(stdout, string(raw))
		return 0
	}
	fmt.Fprintf(stdout, "Pending fragments: %d\n", len(status.Pending))
	for _, op := range status.Recovery {
		fmt.Fprintln(stdout, op.Scope, op.Outcome, op.NextAction)
	}
	for _, release := range status.Releases {
		fmt.Fprintf(stdout, "%s\t%s", release.Version, release.State)
		fmt.Fprintf(stdout, " mode=%s trust=%s assets_complete=%t publisher=%s verifier=%s", release.Assurance.Mode, release.Assurance.Trust, release.Assurance.Complete, release.Assurance.Publisher, release.Assurance.Verifier)
		if len(release.Gaps) > 0 {
			fmt.Fprintf(stdout, "\tgaps=%s", strings.Join(release.Gaps, "; "))
		}
		fmt.Fprintln(stdout)
	}
	return 0
}

func cmdReleaseOpenNext(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, map[string]bool{"--version": true}, nil); err != nil {
		return usageError(stderr, err.Error())
	}
	next, ok, _ := releaseArg(args, "--version")
	if !ok || posemodel.ValidateReleaseVersion(next) != nil {
		return usageError(stderr, "pose release open-next: valid --version required")
	}
	latest, err := posemodel.ReleaseHistory(posemodel.Store{Root: root}).OpenNext(next)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Next-cycle plan: %s after verified %s (no mutation). Update project version evidence in reviewed work.\n", next, latest)
	return 0
}

func cmdReleaseBackfill(root string, args []string, stdout, stderr io.Writer) int {
	if err := rejectReleaseArgs(args, nil, map[string]bool{"--from-git": true, "--json": true, "--apply": true}); err != nil {
		return usageError(stderr, err.Error())
	}
	if !releaseFlag(args, "--from-git") {
		return usageError(stderr, "pose release backfill: --from-git required")
	}
	checks := posemodel.ReleaseChecks(posemodel.Store{Root: root})
	rows, err := checks.Backfill()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if releaseFlag(args, "--apply") {
		path, err := checks.RecordBackfill(rows)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Recorded reviewed backfill inventory at %s; no release facts were fabricated.\n", path)
		return 0
	}
	if releaseFlag(args, "--json") {
		out, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Fprintln(stdout, string(out))
	} else {
		for _, r := range rows {
			fmt.Fprintf(stdout, "%s confidence=%s archive=%t manifest=%t gaps=%s\n", r.Version, r.Confidence, r.Archive, r.Manifest, strings.Join(r.Gaps, "; "))
		}
	}
	return 0
}

func appendReleasePolicyChecks(checker *nativeChecker) {
	for _, finding := range posemodel.ReleaseChecks(posemodel.Store{Root: checker.root, FS: checker.fsys()}).Audit() {
		switch finding.Level {
		case release.Passed:
			checker.issue(cliout.StateWarning, finding.Message)
		case release.Unsound:
			checker.issue(cliout.StateError, finding.Message)
		default:
			checker.failOrWarn(finding.Message)
		}
	}
}
