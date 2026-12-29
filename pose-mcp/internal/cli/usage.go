package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/harne8/pose-mcp/internal/cli/cliout"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	usagepkg "github.com/harne8/pose-mcp/internal/usage"
)

type commandUsageResult struct {
	// ExecutionOutcome, when set, is the execution the command reported
	// (e.g. waiting) and replaces the one derived from its exit code.
	ExecutionOutcome   string
	SemanticOutcome    string
	Findings           []usagepkg.Finding
	FindingCount       int
	FindingsBySeverity map[string]int
	FindingSetComplete bool
	Signals            []string
}

type usageFinding struct {
	ID       string
	Severity string
}

type usageOutput struct {
	io.Writer
	result *commandUsageResult
	// noRecord belongs to this invocation; write-free commands set it after
	// their own option parser selects preview, rather than setting global flags.
	noRecord bool
}

// UnwrapWriter exposes the stream underneath, so capability detection sees the
// terminal rather than this wrapper (spec pose-cli-output-rendering-system R1).
func (w *usageOutput) UnwrapWriter() io.Writer { return w.Writer }

func (w *usageOutput) note(result commandUsageResult) {
	copy := result
	w.result = &copy
}

func suppressCommandUsage(stdout io.Writer) {
	if output, ok := stdout.(*usageOutput); ok {
		output.noRecord = true
	}
}

func noteCommandUsage(stdout io.Writer, result commandUsageResult) {
	if output, ok := stdout.(*usageOutput); ok {
		output.note(result)
	}
}

func noteUsageSignals(stdout io.Writer, signals ...string) {
	output, ok := stdout.(*usageOutput)
	if !ok {
		return
	}
	if output.result == nil {
		output.result = &commandUsageResult{SemanticOutcome: "unknown"}
	}
	output.result.Signals = append(output.result.Signals, signals...)
}

func mainWithUsage(args []string, stdout, stderr io.Writer) int {
	return processInvocation().mainWithUsage(args, stdout, stderr)
}

func (inv Invocation) mainWithUsage(args []string, stdout, stderr io.Writer) int {
	started := core.SystemClock().Now()
	root, rootErr := inv.projectRoot()
	var standalone bool
	if len(args) > 0 && hostedCommands[args[0]] {
		args, standalone = inv.checkRoutingOptions(args)
	}
	original := append([]string(nil), args...)
	tool := "help"
	if len(original) > 0 {
		tool = commandUsageTool(original)
	}
	wrapped := &usageOutput{Writer: stdout}
	var code int
	if !standalone && rootErr == nil && len(args) > 0 && hostedCommands[args[0]] {
		code = inv.runCheckWithFallback(root, args, wrapped, stderr, false, 0)
	} else {
		code = inv.mainCommandWithMemoHits(args, wrapped, stderr, nil)
	}
	// An operation that recorded activity delivers it to the declared sinks,
	// under a short deadline; the outcome of the command does not change
	// (spec pose-activity-sink-delivery R2, R4).
	// Each repository the operation recorded in is delivered, the caller's
	// or a federated authority's (batch round 19, S05).
	if roots := posemodel.TakeActivityRecorded(); rootErr == nil && len(roots) > 0 {
		deliverActivityAfter(roots, stderr)
	}
	if wrapped.noRecord || rootErr != nil || !inv.shouldRecordCLIUsage(tool, code) {
		return code
	}
	result := defaultCommandUsage(tool, code)
	if wrapped.result != nil {
		result = *wrapped.result
	}
	execution := "completed"
	if code == 2 {
		execution = "invalid"
	} else if code != 0 && !isGateCommand(tool) {
		execution = "failed"
	}
	if result.ExecutionOutcome != "" && code != 2 {
		execution = result.ExecutionOutcome
	}
	scopeArgs := original[1:]
	observation := usagepkg.Observation{
		At: core.SystemClock().Now().UTC(), Tool: tool, Surface: "cli",
		DurationMS:       float64(time.Since(started).Microseconds()) / 1000,
		ExecutionOutcome: execution, SemanticOutcome: result.SemanticOutcome,
		Findings: result.Findings, FindingCount: result.FindingCount,
		FindingsBySeverity: result.FindingsBySeverity,
		FindingSetComplete: result.FindingSetComplete,
		Scope:              strings.Join(scopeArgs, "\x00"), Version: Version,
	}
	_ = usagepkg.Record(root, observation)
	for _, signal := range compactUsageSignals(result.Signals) {
		observation.Tool = "review.signal." + signal
		// A derived signal has no interval of its own; recording 0 ms would
		// average a time nobody measured (spec pose-cli-mcp-operation-results R8).
		observation.DurationMS = 0
		observation.DurationUnknown = true
		observation.Findings = nil
		observation.FindingCount = 0
		observation.FindingsBySeverity = nil
		observation.FindingSetComplete = false
		_ = usagepkg.Record(root, observation)
	}
	return code
}

func commandUsageTool(args []string) string {
	if len(args) < 2 || args[0] != "review" {
		return args[0]
	}
	switch args[1] {
	case "bundle":
		for _, arg := range args[2:] {
			if arg == "--seal" {
				return "review.bundle.seal"
			}
		}
		return "review.bundle.prepare"
	case "attest":
		return "review.attest"
	case "verify":
		return "review.bundle.verify"
	case "record":
		return "review.record"
	default:
		return "review"
	}
}

func compactUsageSignals(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		switch value {
		case "false-staleness-avoided", "supersession", "criterion-reuse":
		default:
			continue
		}
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func shouldRecordCLIUsage(tool string, code int) bool {
	return processInvocation().shouldRecordCLIUsage(tool, code)
}

func (inv Invocation) shouldRecordCLIUsage(tool string, code int) bool {
	if inv.Getenv("POSE_USAGE_SUPPRESS_CLI") == "1" || strings.EqualFold(inv.Getenv("POSE_USAGE_SUPPRESS_CLI"), "true") {
		return false
	}
	switch tool {
	case "storage", "usage", "help", "-h", "--help", "version", "--version", "-v", "telemetry", "serve-mcp":
		return false
	}
	// A free-form first token is not part of the bounded command catalog. A
	// recognized command with invalid arguments is still useful operational
	// evidence and is recorded with execution_outcome=invalid.
	return code != 2 || isKnownCLICommand(tool)
}

func isKnownCLICommand(tool string) bool {
	switch tool {
	case "init", "new-spec", "new-roadmap", "new-adr", "new-knowledge", "followups", "settings", "amend", "adopt", "activity", "assess", "state",
		"docs-init", "docs-check", "docs-review", "docs-sync", "public-claims", "report-limitation", "feedback", "report", "validate", "check",
		"review", "review-check", "closeout-check", "close", "continuous-closeout", "artifact-check", "artifact-backfill", "surface-check", "roadmap-check",
		"update", "index", "knowledge-check", "knowledge-housekeeping", "knowledge-usage", "knowledge-suggest", "reports-housekeeping",
		"recurrence-check", "recurrence-effect", "hooks", "suggest", "stats", "stacks", "skills-check", "record-deployment",
		"record-incident", "dora-metrics", "adoption-metrics", "events-housekeeping", "semantic-suggest", "suggest-feedback",
		"portfolio-projection", "reconcile-evidence", "changelog-fill", "release-notes", "release", "release-package-manifests", "install", "doctor", "cleanup",
		"import", "extension", "lint-spec", "history-check", "review.bundle.prepare", "review.bundle.seal", "review.bundle.verify", "review.attest", "review.record":
		return true
	default:
		return false
	}
}

func defaultCommandUsage(tool string, code int) commandUsageResult {
	result := commandUsageResult{SemanticOutcome: "unknown"}
	if code == 2 {
		return result
	}
	if !isGateCommand(tool) {
		return result
	}
	if code == 0 {
		result.SemanticOutcome = "pass"
		return result
	}
	result.SemanticOutcome = "fail"
	result.FindingCount = 1
	result.FindingsBySeverity = map[string]int{"error": 1}
	return result
}

func isGateCommand(tool string) bool {
	switch tool {
	case "check", "validate", "knowledge-check", "recurrence-check", "lint-spec", "history-check", "skills-check", "review-check", "review.bundle.verify", "closeout-check", "artifact-check", "surface-check", "roadmap-check", "public-claims":
		return true
	default:
		return false
	}
}

func countedUsageResult(semantic string, errors, warnings int, complete bool) commandUsageResult {
	bySeverity := map[string]int{}
	if errors > 0 {
		bySeverity["error"] = errors
	}
	if warnings > 0 {
		bySeverity["warning"] = warnings
	}
	result := commandUsageResult{SemanticOutcome: semantic, FindingCount: errors + warnings, FindingsBySeverity: bySeverity, FindingSetComplete: complete}
	return result
}

func noteUsageFindings(stdout io.Writer, semantic string, findings []usageFinding, complete bool) {
	converted := make([]usagepkg.Finding, 0, len(findings))
	for _, finding := range findings {
		converted = append(converted, usagepkg.Finding{ID: finding.ID, Severity: finding.Severity})
	}
	noteCommandUsage(stdout, commandUsageResult{SemanticOutcome: semantic, Findings: converted, FindingCount: len(converted), FindingSetComplete: complete})
}

func cmdUsage(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "adjudicate" {
		return cmdUsageAdjudicate(root, args[1:], stdout, stderr)
	}
	query := usagepkg.Query{SinceDays: 30}
	jsonOut := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--since-days":
			if i+1 >= len(args) {
				return usageError(stderr, "Usage: pose usage [--since-days N] [--tool NAME] [--surface cli|mcp] [--json]")
			}
			i++
			value, err := strconv.Atoi(args[i])
			if err != nil || value < 0 {
				return usageError(stderr, "pose usage: --since-days must be an integer >= 0")
			}
			query.SinceDays = value
		case "--tool":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return usageError(stderr, "pose usage: --tool requires a value")
			}
			i++
			query.Tool = args[i]
		case "--surface":
			if i+1 >= len(args) {
				return usageError(stderr, "pose usage: --surface requires cli|mcp")
			}
			i++
			query.Surface = args[i]
		default:
			return usageError(stderr, "Usage: pose usage [--since-days N] [--tool NAME] [--surface cli|mcp] [--json]")
		}
	}
	report, err := usagepkg.Aggregate(root, query)
	if err != nil {
		fmt.Fprintf(stderr, "pose usage: %v\n", err)
		return 2
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(report)
		return 0
	}
	window := fmt.Sprintf("last %d days", report.SinceDays)
	if report.SinceDays == 0 {
		window = "all history"
	}
	fmt.Fprintf(stdout, "# POSE usage (%s)\n\n", window)
	if !report.Available {
		fmt.Fprintf(stdout, "unavailable: %s\n", report.Reason)
	} else {
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "TOOL\tSURFACE\tCALLS\tPASS\tFAIL\tEXEC ERR\tWAITING\tFINDINGS\tERROR F\tWARN F\tUNIQUE\tNEW\tRESOLVED\tREOPENED\tP95 MS")
		for _, row := range report.Rows {
			executionErrors := row.Failed + row.Invalid + row.Denied + row.Errors
			// No measured interval is shown as unknown, never as 0 ms.
			p95 := "-"
			if row.DurationSamples > 0 {
				p95 = strconv.FormatFloat(row.P95DurationMS, 'f', 2, 64)
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%s\n",
				row.Tool, row.Surface, row.Calls, row.Pass, row.Fail, executionErrors, row.Waiting,
				row.FindingsObserved, row.FindingsBySeverity["error"], row.FindingsBySeverity["warning"],
				row.UniqueFindings, row.NewFindings,
				row.ResolvedFindings, row.ReopenedFindings, p95)
		}
		_ = tw.Flush()
	}
	if len(report.Adjudications) > 0 {
		cliout.NewPlain(stdout, stderr).Section("\n# Human verdicts")
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = tw.Write([]byte("TOOL\tVALID\tWONT FIX\tFALSE POSITIVE\tUNMATCHED\tFALSE POSITIVE RATE\n"))
		for _, row := range report.Adjudications {
			_, _ = tw.Write([]byte(fmt.Sprintf("%s\t%d\t%d\t%d\t%d\t%.1f%%\n", row.Tool, row.Valid, row.WontFix, row.FalsePositive, row.Unmatched, row.FalsePositiveRate*100)))
		}
		_ = tw.Flush()
	}
	fmt.Fprintf(stdout, "\nrecords.scanned=%d\nrecords.matched=%d\nrecords.invalid=%d\n", report.RecordsScanned, report.RecordsMatched, report.InvalidRecords)
	return 0
}

func cmdUsageAdjudicate(root string, args []string, stdout, stderr io.Writer) int {
	input := usagepkg.VerdictInput{}
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			return usageError(stderr, "Usage: pose usage adjudicate --tool NAME --finding ID --verdict valid|wont-fix|false-positive --reason TEXT --by ALIAS")
		}
		flag := args[i]
		value := args[i+1]
		if strings.HasPrefix(value, "--") {
			return usageError(stderr, "pose usage adjudicate: "+flag+" requires a value")
		}
		i++
		switch flag {
		case "--tool":
			input.Tool = value
		case "--finding":
			input.FindingID = value
		case "--verdict":
			input.Disposition = value
		case "--reason":
			input.Reason = value
		case "--by":
			input.By = value
		default:
			return usageError(stderr, "Usage: pose usage adjudicate --tool NAME --finding ID --verdict valid|wont-fix|false-positive --reason TEXT --by ALIAS")
		}
	}
	if err := usagepkg.RecordVerdict(root, input); err != nil {
		cliout.NewPlain(stdout, stderr).Failure("pose usage adjudicate: " + err.Error())
		return 2
	}
	cliout.NewPlain(stdout, stderr).ContractLine(fmt.Sprintf("recorded %s verdict for %s/%s", input.Disposition, input.Tool, input.FindingID))
	return 0
}
