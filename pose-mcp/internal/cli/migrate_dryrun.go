package cli

import (
	"fmt"
	"io"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// cmdMigrate is `pose migrate v7 --dry-run [--json]` (spec
// pose-v7-legacy-cleanup-plan): the inventory a future major would convert,
// keep or refuse, measured on this repository. No apply is implemented, and none is promised
// here: a later apply would be announced when it exists.
func cmdMigrate(root string, args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: pose migrate v7 --dry-run [--json] | pose migrate layout --dry-run [--json] | pose migrate layout --apply --plan-digest <digest> | pose migrate evidence --dry-run [--json] | pose migrate evidence --apply --plan-digest <digest>"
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
	inv, err := (posemodel.Store{Root: root}).InventoryLegacy()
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
	store := posemodel.Store{Root: root}
	if apply {
		if dryRun || digest == "" {
			return usageError(stderr, usage)
		}
		plan, err := store.ApplyLayoutMigration(digest)
		if err != nil {
			out.Failure("pose migrate layout: " + err.Error())
			return 1
		}
		out.ContractLine(fmt.Sprintf("migrated to layout %d: %d move(s); run pose index and pose check --strict", plan.ToVersion, len(plan.Moves)))
		reportLayoutStaging(root, plan.Moves, stdout, stderr, func(en, _ string) string { return en })
		return 0
	}
	if !dryRun {
		return usageError(stderr, usage)
	}
	plan, err := store.PlanLayoutMigration()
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
			if i+1 >= len(args) || digestGiven || strings.TrimSpace(args[i+1]) == "" || strings.HasPrefix(args[i+1], "-") {
				return usageError(stderr, usage)
			}
			digest, digestGiven = args[i+1], true
			i++
		default:
			return usageError(stderr, usage)
		}
	}
	if (digest != "" && !apply) || (apply && asJSON) || (apply && dryRun) || (!apply && !dryRun) || (apply && digest == "") {
		return usageError(stderr, usage)
	}
	store := posemodel.Store{Root: root}
	if apply {
		plan, err := store.ApplyEvidenceMigration(digest)
		if err != nil {
			out.Failure("pose migrate evidence: " + err.Error())
			return 1
		}
		out.ContractLine(fmt.Sprintf("review evidence kept by bundle: %d record(s) moved, %d left where they are; run pose index and pose check --strict", len(plan.Moves), len(plan.Unplaced)))
		moves := make([]posemodel.LayoutMove, 0, len(plan.Moves))
		for _, move := range plan.Moves {
			moves = append(moves, posemodel.LayoutMove{From: move.From, To: move.To})
		}
		reportLayoutStaging(root, moves, stdout, stderr, func(en, _ string) string { return en })
		return 0
	}
	if pending, err := store.PendingEvidenceMigration(); err != nil {
		out.Failure("pose migrate evidence: " + err.Error())
		return 1
	} else if pending != "" && !asJSON {
		out.ContractLine("an interrupted migration is pending: resume it with pose migrate evidence --apply --plan-digest " + pending)
		return 0
	}
	plan, err := store.PlanEvidenceMigration()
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
