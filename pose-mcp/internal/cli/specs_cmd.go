package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/harne8/pose-mcp/internal/pose"
)

// cmdSpecs handles the `pose specs` discovery and listing CLI command.
func cmdSpecs(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "facts" {
		return cmdSpecFacts(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "parallel-plan" {
		return cmdSpecsParallelPlan(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "worktree" {
		return cmdSpecsWorktree(root, args[1:], stdout, stderr)
	}
	locale := cliLocaleValue()
	var query pose.SpecSelection
	jsonOutput, envelope := false, false
	seen := map[string]bool{}

	// Every argument is either understood or refused before the listing: an
	// ignored flag or value would return every spec as if it matched (spec
	// pose-cli-mcp-operation-results R3).
	const specsUsage = "Usage: pose specs [--visibility active|historical|all] [--storage any|tree|archived] [--envelope] [--status <s,...>] [--components|--component <c,...>] [--since <YYYY-MM-DD|<days>d>] [--recent [n]] [--json]"
	refuse := func(reason string) int {
		render(io.Discard, stderr).Failure("pose specs: " + reason)
		return usageError(stderr, specsUsage)
	}
	value := func(i int) (string, bool) {
		if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
			return "", false
		}
		return args[i+1], true
	}
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if flag == "--component" {
			flag = "--components"
		}
		if seen[flag] {
			return refuse("duplicate option " + flag)
		}
		seen[flag] = true
		switch flag {
		case "--json":
			jsonOutput = true
		case "--envelope":
			jsonOutput, envelope = true, true
		case "--visibility", "--storage", "--status", "--components", "--since":
			v, ok := value(i)
			if !ok || strings.TrimSpace(v) == "" {
				return refuse(args[i] + " needs a value")
			}
			switch flag {
			case "--visibility":
				query.Visibility = v
			case "--storage":
				query.Storage = v
			case "--status":
				query.Status = v
			case "--since":
				query.Since = v
			default:
				query.Components = v
			}
			i++
		case "--recent":
			// A bare --recent keeps its documented default of 10.
			v, ok := value(i)
			if !ok {
				query.Recent = 10
				break
			}
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 {
				return refuse("--recent needs a positive number, got " + strconv.Quote(v))
			}
			query.Recent = n
			i++
		case "-h", "--help":
			dispatchCommandHelp("specs", nil, stdout, locale)
			return 0
		default:
			return refuse("unknown argument " + strconv.Quote(args[i]))
		}
	}

	selection, err := query.Resolve()
	if err != nil {
		return refuse(err.Error())
	}
	discovery, err := pose.SpecDiscoveryFor(pose.Store{Root: root}).DiscoverSpecs(selection)
	if err != nil && jsonOutput {
		return writeOperationFailure(stdout, stderr, "specs.list", "", "listing-failed", "pose specs: "+err.Error())
	}
	if err != nil {
		fmt.Fprintf(stderr, cliText(locale, "pose specs: %v\n", "pose specs: %v\n"), err)
		return 1
	}

	specs := discovery.Specs
	totalCount := discovery.Matched
	if jsonOutput {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		var output any = specs
		if envelope {
			output = discovery.Envelope(specs)
		}
		if err := enc.Encode(output); err != nil {
			fmt.Fprintf(stderr, "pose specs: encoding JSON: %v\n", err)
			return 1
		}
		return 0
	}

	text := func(en, pt string) string { return cliText(locale, en, pt) }
	output := render(stdout, stderr)
	output.ContractLine(fmt.Sprintf(text("View %s · storage %s · complete coverage · %d terminal specs excluded by visibility", "Visão %s · armazenamento %s · cobertura completa · %d specs terminais excluídas pela visibilidade"), selection.Visibility, selection.Storage, discovery.ExcludedTerminal))
	if selection.Visibility == "active" {
		output.ContractLine(text("History  pose specs --visibility historical    Open follow-ups  pose followups --open", "Histórico  pose specs --visibility historical    Pendências  pose followups --open"))
	}
	fmt.Fprintf(stdout, text("POSE Specs (%d total, showing %d):\n\n", "Specs POSE (%d total, exibindo %d):\n\n"), totalCount, len(specs))

	if len(specs) == 0 {
		fmt.Fprintln(stdout, text("  No matching specifications found.", "  Nenhuma especificação correspondente encontrada."))
		return 0
	}

	fmt.Fprintf(stdout, "  %-12s  %-12s  %-35s  %s\n",
		text("DATE", "DATA"),
		text("STATUS", "STATUS"),
		text("SLUG", "SLUG"),
		text("TITLE", "TÍTULO"))
	fmt.Fprintf(stdout, "  %-12s  %-12s  %-35s  %s\n",
		"──────────", "────────────", "───────────────────────────────────", "────────────────────────────────────────────")

	for _, sp := range specs {
		date := sp.CreatedAt
		if date == "" {
			date = "—"
		}
		title := sp.Title
		if title == "" {
			title = sp.Slug
		}
		if len(title) > 44 {
			title = title[:41] + "..."
		}
		slug := sp.Slug
		if len(slug) > 35 {
			slug = slug[:32] + "..."
		}
		fmt.Fprintf(stdout, "  %-12s  %-12s  %-35s  %s\n", date, sp.Status, slug, title)
	}
	fmt.Fprintln(stdout)
	return 0
}

func parseSinceDate(val string) (time.Time, error) {
	return pose.ParseSinceDate(val)
}

// cmdSpecFacts prints the factual part of a spec's report, derived from the
// delivery index (spec pose-progressive-spec-surface).
func cmdSpecFacts(root string, args []string, stdout, stderr io.Writer) int {
	// One slug and an optional --json in any position; anything else is
	// refused before the facts are derived (spec pose-cli-mcp-operation-results R3).
	const factsUsage = "Usage: pose specs facts <slug> [--json]"
	slug, jsonOutput := "", false
	for _, arg := range args {
		switch {
		case arg == "--json":
			jsonOutput = true
		case strings.HasPrefix(arg, "-") || slug != "":
			render(io.Discard, stderr).Failure("pose specs facts: unknown argument " + strconv.Quote(arg))
			return usageError(stderr, factsUsage)
		default:
			slug = arg
		}
	}
	if slug == "" {
		return usageError(stderr, factsUsage)
	}
	facts, err := pose.SpecFactsFor(pose.Store{Root: root}).DeriveSpecFacts(slug)
	if err != nil {
		if jsonOutput {
			return writeOperationFailure(stdout, stderr, "specs.facts", slug, "facts-unavailable", "pose specs facts: "+err.Error())
		}
		render(stdout, stderr).Failure("pose specs facts: " + err.Error())
		return 1
	}
	if jsonOutput {
		return writeJSON(stdout, facts)
	}
	out := render(stdout, stderr)
	out.Field("facts.source", facts.Source)
	freshness := facts.Freshness.Status
	if facts.Freshness.Reason != "" {
		freshness += " — " + facts.Freshness.Reason
	}
	out.Field("facts.freshness", safeText(freshness))
	if facts.Freshness.Generation != "" {
		out.Field("facts.generation", facts.Freshness.Generation)
	}
	out.Field("facts.commits", fmt.Sprint(facts.Commits))
	for _, p := range facts.Paths {
		out.Field("facts.path", safeText(p.Action)+": "+observedPathText(p))
	}
	for _, c := range facts.Checks {
		out.Field("facts.check", factLine(c, "associated by "+c.Basis))
	}
	for _, c := range facts.Candidates {
		// Labelled so a copied line is never read as evidence that this spec ran the check.
		out.Field("facts.candidate", factLine(c, "CANDIDATE, not evidence of this spec; basis "+c.Basis))
	}
	for _, l := range facts.Limitations {
		out.Field("facts.limitation", safeText(l))
	}
	return 0
}

// factLine is one result as a copyable line: what it is, what it is bound to and every limit
// it carries, the same facts the JSON holds. Whatever a field holds, it stays on this line: a
// control character is written as an escape, so data cannot start a line of its own.
func factLine(c pose.SpecFactCheck, label string) string {
	line := safeText(c.Module) + " " + safeText(c.Check) + " (" + safeText(c.EvidenceClass) + ") " + safeText(c.Outcome)
	if c.ID != "" {
		line += " id=" + safeText(c.ID)
	}
	if c.Severity != "" {
		line += " severity=" + safeText(c.Severity)
	}
	if c.Source != "" {
		line += " source=" + safeText(c.Source)
	}
	line += " [" + label + "; " + c.Binding.Head
	if c.Binding.GitHead != "" {
		line += " git_head=" + safeText(c.Binding.GitHead)
	}
	if c.Binding.GeneratedAt != "" {
		line += " generated_at=" + safeText(c.Binding.GeneratedAt)
	}
	if c.Binding.ProvenanceDigest != "" {
		line += " provenance=" + safeText(c.Binding.ProvenanceDigest)
	}
	if c.Binding.ScopedDigest != "" {
		line += " scoped=" + safeText(c.Binding.ScopedDigest)
	}
	line += "]"
	if len(c.Limits) > 0 {
		limits := make([]string, 0, len(c.Limits))
		for _, limit := range c.Limits {
			limits = append(limits, safeText(limit))
		}
		line += " limits: " + strings.Join(limits, "; ")
	}
	return line
}

// safeText leaves text that holds no control character as it is and quotes the rest, so a name
// with a newline in it cannot end a line of the output and begin another.
func safeText(s string) string {
	for _, r := range s {
		if unicode.IsControl(r) {
			return strconv.QuoteToASCII(s)
		}
	}
	return s
}

// observedPathText names a path of a change set; a rename names both of its ends.
func observedPathText(p pose.ObservedPath) string {
	if p.OldPath != "" || p.NewPath != "" {
		return safeText(p.OldPath) + " → " + safeText(p.NewPath)
	}
	return safeText(p.Path)
}
