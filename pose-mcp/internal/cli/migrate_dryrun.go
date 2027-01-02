package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"fmt"
	"io"
	"os"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdMigrate is `pose migrate v7 --dry-run [--json]` (spec
// pose-v7-legacy-cleanup-plan): the inventory a future major would convert,
// keep or refuse, measured on this repository. No apply is implemented, and none is promised
// here: a later apply would be announced when it exists.
func cmdMigrate(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose migrate v7 --dry-run [--json] | pose migrate layout --dry-run [--json] | pose migrate layout --apply --plan-digest <digest> | pose migrate evidence --dry-run [--json] | pose migrate evidence --apply --plan-digest <digest> [--commit --spec <slug> [--trailer <Key: value>]...]"
	if len(args) > 0 && args[0] == "layout" {
		return cmdMigrateLayout(root, args[1:], stdout, stderr, usage)
	}
	if len(args) > 0 && args[0] == "evidence" {
		return cmdMigrateEvidence(root, args[1:], stdout, stderr, usage)
	}
	if len(args) == 0 || args[0] != "v7" {
		return usageError(stderr, usage)
	}
	dryRun, jsonOutput := false, false
	for _, arg := range args[1:] {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--json":
			jsonOutput = true
		case "--apply":
			render(stdout, stderr).Failure("pose migrate: no apply is available in this engine; the only mode is `pose migrate v7 --dry-run`, which reads the repository, writes nothing and reports what a migration would convert, keep or refuse")
			return 2
		default:
			return usageError(stderr, usage)
		}
	}
	if !dryRun {
		return usageError(stderr, usage)
	}
	inv, err := posemodel.LegacyFor(posemodel.ProjectRead{Root: root}).InventoryLegacy()
	if err != nil {
		render(stdout, stderr).Failure("pose migrate: " + err.Error())
		return 1
	}
	if jsonOutput {
		return writeJSON(stdout, inv)
	}
	out := render(stdout, stderr)
	out.Field("migrate.revision", inv.Revision)
	out.Field("migrate.writes", "none (dry-run)")
	for _, class := range inv.Classes {
		out.Field("migrate."+class.ID, fmt.Sprintf("%d — %s; removal: %s", class.Count, class.Action, class.Removal))
		if details := inv.Details[class.ID]; len(details) > 0 {
			shown := details
			if len(shown) > 10 {
				shown = append(append([]string{}, details[:10]...), fmt.Sprintf("… %d more", len(details)-10))
			}
			out.Field("  "+class.ID, strings.Join(shown, ", "))
		}
	}
	for _, risk := range inv.Risks {
		out.Field("migrate.risk", risk)
	}
	for _, l := range inv.Limitations {
		out.Field("migrate.limitation", l)
	}
	return 0
}

// cmdMigrateLayout previews or applies the move to layout 2 (spec
// pose-instance-layout-migrator).
func cmdMigrateLayout(root string, args []string, stdout, stderr io.Writer, usage string) int {
	out := render(stdout, stderr)
	dryRun, apply, asJSON := false, false, false
	digest, digestGiven := "", false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			dryRun = true
		case "--apply":
			apply = true
		case "--json":
			asJSON = true
		case "--plan-digest":
			// One digest, and only for an apply (batch round 16 of
			// pose-instance-layout-migrator, N10).
			// An empty digest is a digest given: repeated or on a preview it
			// is refused like any other (batch round 26, N9Args).
			// An option token is no digest (batch round 28, N11DigestFlagValue).
			if i+1 >= len(args) || digestGiven || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				return usageError(stderr, usage)
			}
			digest, digestGiven = args[i+1], true
			i++
		default:
			return usageError(stderr, usage)
		}
	}
	// A digest names the plan an apply takes; a preview takes none, and an
	// apply writes no JSON document (N10).
	if (digest != "" && !apply) || (apply && asJSON) {
		return usageError(stderr, usage)
	}
	store := posemodel.ProjectRead{Root: root}
	if apply {
		if dryRun || digest == "" {
			return usageError(stderr, usage)
		}
		plan, err := posemodel.LayoutFor(store).ApplyLayoutMigration(digest)
		if err != nil {
			out.Failure("pose migrate layout: " + err.Error())
			return 1
		}
		out.ContractLine(fmt.Sprintf("migrated to layout %d: %d move(s); run pose index and pose check --strict", plan.ToVersion, len(plan.Moves)))
		reportLayoutStaging(root, plan.Moves, stdout, stderr, func(en, _ string) string { return en })
		// The records of review evidence move in a second step, with their
		// own plan: they move by the bundle each names, which only the new
		// layout keeps (spec pose-evidence-ledgers-keyed-by-scope R4).
		if evidence, err := posemodel.Evidence(store).PlanEvidenceMigration(); err == nil && len(evidence.Moves) > 0 {
			out.ContractLine(fmt.Sprintf("next: %d review record(s) move into the directory of their bundle: pose migrate evidence --dry-run", len(evidence.Moves)))
		}
		return 0
	}
	if !dryRun {
		return usageError(stderr, usage)
	}
	plan, err := posemodel.LayoutFor(store).PlanLayoutMigration()
	if err != nil {
		out.Failure("pose migrate layout: " + err.Error())
		return 1
	}
	if asJSON {
		return writeJSON(stdout, plan)
	}
	for _, move := range plan.Moves {
		// Each move shows the digest of the input the plan approves (batch
		// round 14, F2).
		out.ContractLine(fmt.Sprintf("move %s -> %s (input %s)", move.From, move.To, move.Input))
	}
	for _, entry := range plan.Unknown {
		out.ContractLine("unknown " + entry + " (the migrator does not move it; rename or remove it, then preview again)")
	}
	for _, conflict := range plan.Conflicts {
		out.ContractLine("conflict " + conflict)
	}
	next := layoutPreviewNext(plan)
	out.ContractLine(fmt.Sprintf("plan %s: %d move(s), %d unknown, %d conflict(s); %s", plan.Digest, len(plan.Moves), len(plan.Unknown), len(plan.Conflicts), next))
	return 0
}

// layoutPreviewNext is what a preview's footer says to do: a pending
// checkpoint resumes with its own digest, and a plan with conflicts or
// unknown entries is not applied at all (batch round 27,
// N10-PreviewResumeAdvice).
func layoutPreviewNext(plan posemodel.LayoutPlan) string {
	switch {
	case plan.PendingCheckpoint != "":
		return "an interrupted migration is pending: resume it with pose migrate layout --apply --plan-digest " + plan.PendingCheckpoint
	case len(plan.Conflicts) > 0 || len(plan.Unknown) > 0:
		return "resolve them, then preview again"
	case !posemodel.LayoutV2ReadersReady():
		// This build refuses the apply; advising it would send the
		// operator to a refusal (batch round 30, M13Footer).
		return "this build does not apply the layout migration yet: its readers of layout 2 are not ready"
	}
	return "apply with pose migrate layout --apply --plan-digest " + plan.Digest
}

// cmdMigrateEvidence is `pose migrate evidence --dry-run [--json]` and
// `pose migrate evidence --apply --plan-digest <digest>` (spec
// pose-evidence-ledgers-keyed-by-scope R4): the review records of a layout-2
// instance move into the directory of their bundle.
func cmdMigrateEvidence(root string, args []string, stdout, stderr io.Writer, usage string) int {
	out := render(stdout, stderr)
	dryRun, apply, asJSON, commit := false, false, false, false
	digest, digestGiven, slug := "", false, ""
	trailers := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--dry-run":
			dryRun = true
		case "--apply":
			apply = true
		case "--json":
			asJSON = true
		case "--commit":
			commit = true
		case "--plan-digest", "--spec", "--trailer":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				return usageError(stderr, usage)
			}
			switch args[i] {
			case "--plan-digest":
				if digestGiven {
					return usageError(stderr, usage)
				}
				digest, digestGiven = args[i+1], true
			case "--spec":
				if slug != "" {
					return usageError(stderr, usage)
				}
				slug = args[i+1]
			default:
				trailers = append(trailers, args[i+1])
			}
			i++
		default:
			return usageError(stderr, usage)
		}
	}
	if (digest != "" && !apply) || (apply && asJSON) || (apply && dryRun) || (!apply && !dryRun) || (apply && digest == "") {
		return usageError(stderr, usage)
	}
	// The structural commit is the apply's, and it names the spec whose
	// execution log records it (spec pose-evidence-ledgers-keyed-by-scope).
	if commit != (slug != "") || (commit && !apply) || (len(trailers) > 0 && !commit) {
		return usageError(stderr, usage)
	}
	store := posemodel.ProjectRead{Root: root}
	if apply {
		if commit {
			if err := structuralCommitReady(root, slug, trailers); err != nil {
				out.Failure("pose migrate evidence: " + err.Error() + "; nothing was moved")
				return 1
			}
		}
		plan, err := posemodel.Evidence(store).ApplyEvidenceMigration(digest)
		if err != nil {
			out.Failure("pose migrate evidence: " + err.Error())
			return 1
		}
		out.ContractLine(fmt.Sprintf("review evidence kept by bundle: %d record(s) moved, %d left where they are; run pose index and pose check --strict", len(plan.Moves), len(plan.Unplaced)))
		moves := make([]posemodel.LayoutMove, 0, len(plan.Moves))
		for _, move := range plan.Moves {
			moves = append(moves, posemodel.LayoutMove{From: move.From, To: move.To})
		}
		if !commit {
			reportLayoutStaging(root, moves, stdout, stderr, func(en, _ string) string { return en })
			return 0
		}
		return commitEvidenceMigration(store.Root, posemodel.Evidence(store), posemodel.Specs(store).Get, plan, moves, slug, trailers, out)
	}
	if pending, err := posemodel.Evidence(store).PendingEvidenceMigration(); err != nil {
		out.Failure("pose migrate evidence: " + err.Error())
		return 1
	} else if pending != "" && !asJSON {
		out.ContractLine("an interrupted migration is pending: resume it with pose migrate evidence --apply --plan-digest " + pending)
		return 0
	}
	plan, err := posemodel.Evidence(store).PlanEvidenceMigration()
	if err != nil {
		out.Failure("pose migrate evidence: " + err.Error())
		return 1
	}
	if asJSON {
		return writeJSON(stdout, plan)
	}
	for _, rel := range plan.Unplaced {
		out.ContractLine("unplaced " + rel + " (its bundle is not known: it stays where it is and is read as before)")
	}
	for _, rel := range plan.Conflicts {
		out.ContractLine("conflict " + rel)
	}
	next := "apply with pose migrate evidence --apply --plan-digest " + plan.Digest
	switch {
	case len(plan.Conflicts) > 0:
		next = "resolve them, then preview again"
	case len(plan.Moves) == 0:
		next = "nothing to move"
	}
	out.ContractLine(fmt.Sprintf("plan %s: %d move(s), %d unplaced, %d conflict(s), %d ledger(s) journaled; %s", plan.Digest, len(plan.Moves), len(plan.Unplaced), len(plan.Conflicts), len(plan.Ledgers), next))
	return 0
}

// structuralCommitReady refuses, before anything moves, a structural commit
// that could not be made or logged: a spec that is not open, a trailer that
// is not a trailer line, or paths already staged that the commit would not
// carry.
func structuralCommitReady(root, slug string, trailers []string) error {
	if posemodel.ValidateSlug(slug) != nil {
		return fmt.Errorf("%q is not a spec slug", slug)
	}
	spec, err := posemodel.Specs(posemodel.ProjectRead{Root: root}).Get(slug)
	if err != nil || spec == nil {
		return fmt.Errorf("spec %s not found: %v", slug, err)
	}
	if spec.Status == "done" {
		return fmt.Errorf("spec %s is closed: its execution log takes no later entry", slug)
	}
	for _, t := range trailers {
		key, value, ok := strings.Cut(t, ":")
		if !ok || strings.TrimSpace(value) == "" || strings.ContainsAny(t, "\r\n") || !commitTrailerKey.MatchString(key) || strings.EqualFold(key, "POSE-Spec") {
			return fmt.Errorf("%q is not a trailer line (Key: value, not POSE-Spec)", t)
		}
	}
	if staged, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "diff", "--cached", "--name-only")); err != nil {
		return fmt.Errorf("the index cannot be read: %v", err)
	} else if len(strings.TrimSpace(string(staged))) > 0 {
		return fmt.Errorf("the index already holds staged changes; commit or unstage them first, so the structural commit carries only the migration")
	}
	return nil
}

// commitEvidenceMigration stages the moves with their committed content and
// the keyed journal entries, commits them in one structural commit with no
// POSE-Spec trailer (the change set of the spec does not list thousands of
// moved records; precedent 07ebcf7d8), and records that commit in the
// spec's execution log under its trailer.
func commitEvidenceMigration(root string, ledger posemodel.EvidenceLedger, get func(string) (*posemodel.Spec, error), plan posemodel.EvidencePlan, moves []posemodel.LayoutMove, slug string, trailers []string, out interface {
	ContractLine(string)
	Failure(string)
	Hint(string)
}) int {

	fail := func(text string) int {
		out.Failure("pose migrate evidence: " + text)
		return 1
	}
	if _, err := posemodel.StageLayoutMoves(root, moves); err != nil {
		return fail("the moves were applied but not staged: " + err.Error() + "; stage and commit them by hand")
	}
	journal, err := ledger.EvidenceMigrationJournalFiles(plan)
	if err != nil {
		return fail("the journal entries cannot be listed: " + err.Error())
	}
	if len(journal) > 0 {
		if msg, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit(append([]string{"-C", root, "--literal-pathspecs", "add", "--"}, journal...)...)); err != nil {
			return fail("git add: " + sanitizeGitDiagnostic(strings.TrimSpace(string(msg))))
		}
	}
	if core.SystemProcesses().Run(posemodel.RawGit("-C", root, "diff", "--cached", "--quiet")) == nil {
		out.ContractLine("structural commit: nothing to commit")
		return 0
	}
	body := fmt.Sprintf("chore(pose): review evidence is kept with each bundle\n\nStructural commit of `pose migrate evidence --apply` (plan\n%s):\n%d review record(s) moved into the directory of their bundle, staged\nwith their committed content, and %d keyed relocation journal entr(ies),\none per ledger directory; seals untouched. %d record(s) whose bundle is\nnot known stay where they are. It carries no POSE-Spec trailer, so the\nchange set of %s does not list the moved paths; its execution log\nnames this commit.\n", plan.Digest, len(plan.Moves), len(journal), len(plan.Unplaced), slug)
	if len(trailers) > 0 {
		body += "\n"
		for _, t := range trailers {
			body += strings.TrimSpace(t) + "\n"
		}
	}
	msgFile, err := os.CreateTemp("", "pose-structural-commit-*.txt")
	if err != nil {
		return fail(err.Error())
	}
	defer os.Remove(msgFile.Name())
	if _, err := msgFile.WriteString(body); err != nil {
		msgFile.Close()
		return fail(err.Error())
	}
	msgFile.Close()
	// The index holds the migration alone: it was empty before the apply
	// (structuralCommitReady), and the apply staged only its moves and
	// journal entries.
	if msg, err := core.SystemProcesses().CombinedOutput(posemodel.RawGit("-C", root, "commit", "-q", "--cleanup=verbatim", "-F", msgFile.Name())); err != nil {
		return fail("git commit: " + sanitizeGitDiagnostic(strings.TrimSpace(string(msg))) + "; the moves stay applied and staged")
	}
	head, err := core.SystemProcesses().Output(posemodel.RawGit("-C", root, "rev-parse", "HEAD"))
	if err != nil {
		return fail("git rev-parse: " + err.Error() + "; the structural commit was made, check it with `git show -s HEAD`")
	}
	sha := strings.TrimSpace(string(head))
	out.ContractLine("structural-commit=" + sha)
	spec, err := get(slug)
	if err != nil || spec == nil {
		return fail(fmt.Sprintf("spec %s not found after the structural commit %s: %v; log it by hand", slug, sha, err))
	}
	specRel, err := repoRelative(".", root, spec.Path)
	if err != nil {
		return fail(err.Error())
	}
	logText := fmt.Sprintf("pose migrate evidence committed %s (plan %s): %d record(s) moved, %d left where they are, %d journal entr(ies)", sha[:12], plan.Digest, len(plan.Moves), len(plan.Unplaced), len(journal))
	return commitUnderSpec(root, slug, "docs(pose): record the evidence migration commit", logText, trailers, []string{specRel}, false, out, "pose migrate evidence")
}
