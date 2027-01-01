package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

type followup struct {
	Dimensions *posemodel.ResidualDimensions `json:"dimensions,omitempty"`
	Route      *core.FollowupRoute           `json:"route,omitempty"`
	posemodel.ResidualIdentity
	Ordinal        int    `json:"ordinal,omitempty"`
	Spec           string `json:"spec"`
	SpecStatus     string `json:"spec_status"`
	RawDisposition string `json:"raw_disposition"`
	Target         string `json:"target"`
	Text           string `json:"text"`
	// Ownership metadata (spec pose-followup-ownership-sla): parsed from a
	// trailing "(owner:@x crit:high review:YYYY-MM-DD by:@y)" group. Owner is
	// "unowned" when the group is absent (legacy follow-ups).
	Owner       string `json:"owner"`
	Criticality string `json:"criticality,omitempty"`
	Review      string `json:"review,omitempty"`
	By          string `json:"by,omitempty"`
	MetaErr     string `json:"meta_error,omitempty"`
	// DispositionErr: the bullet carries a [disposition] this engine does not know. It is
	// read as unresolved (it is not a resolution) and says why.
	DispositionErr string `json:"disposition_error,omitempty"`
}

var followupBullet = regexp.MustCompile(`^\s*-\s+(.*\S)\s*$`)
var followupDisposition = regexp.MustCompile(`^\[\s*([a-z-]+)(?:\s*:\s*([^\]]+))?\s*\]\s*(.*)$`)
var followupHTMLComment = regexp.MustCompile(`(?s)<!--.*?-->`)
var followupMetaField = regexp.MustCompile(`\b(?:owner|crit|review):\S`)

// followupMetaMisplaced reports whether a follow-up carries ownership fields
// that are not in its trailing parenthesized group — after a dash, mid-sentence,
// or in parentheses that are not last. parseFollowupMeta reads only that group,
// so such fields are ignored and the item reads as unowned, with no crit and no
// review date, and never becomes overdue (spec pose-one-follow-up-format).
func followupMetaMisplaced(text string) bool {
	return !posemodel.FollowupMetaGroupRE.MatchString(text) && followupMetaField.MatchString(text)
}

var followupCriticality = map[string]bool{"low": true, "medium": true, "high": true}

// parseFollowupMeta extracts the trailing ownership group from a follow-up
// text. Returns the stripped text and the parsed fields; metaErr describes a
// malformed group ("" when valid or absent).
func parseFollowupMeta(text string) (stripped, owner, crit, review, by, metaErr string) {
	return posemodel.ParseFollowupMeta(text)
}

func cmdFollowups(root string, args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	for _, arg := range args {
		if arg != "--triage" {
			continue
		}
		if len(args) != 3 || args[0] != "--triage" || args[2] != "--json" {
			return usageError(stderr, "Usage: pose followups --triage <result.json> --json")
		}
		preview, err := posemodel.TriageFor(cliGovernedStore(root)).PreviewResidualTriage(args[1])
		if err != nil {
			render(stdout, stderr).Failure("pose followups --triage: " + err.Error())
			return 1
		}
		return writeJSON(stdout, preview)
	}
	all, jsonOut, scopeSet, threshold := false, false, false, 60
	overdueOnly, failOverdue, ownerFilter := false, false, ""
	candidatesOnly := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--candidates":
			candidatesOnly = true
		case "--overdue":
			overdueOnly = true
		case "--fail-overdue":
			failOverdue = true
		case "--owner":
			if i+1 >= len(args) {
				writeContractLine(stderr, cliText(locale, "Error: --owner requires an alias.", "Erro: --owner exige um alias."))
				return 2
			}
			i++
			ownerFilter = args[i]
		case "--open":
			if scopeSet && all {
				writeContractLine(stderr, cliText(locale, "Error: --open and --all are mutually exclusive.", "Erro: --open e --all são mutuamente exclusivos."))
				return 2
			}
			scopeSet = true
		case "--all":
			if scopeSet && !all {
				writeContractLine(stderr, cliText(locale, "Error: --open and --all are mutually exclusive.", "Erro: --open e --all são mutuamente exclusivos."))
				return 2
			}
			all, scopeSet = true, true
		case "--json":
			jsonOut = true
		case "--similarity":
			if i+1 >= len(args) {
				writeContractLine(stderr, cliText(locale, "Error: --similarity requires an integer from 0 to 100.", "Erro: --similarity exige inteiro 0..100."))
				return 2
			}
			i++
			value, err := strconv.Atoi(args[i])
			if err != nil || value < 0 || value > 100 {
				writeContractLine(stderr, cliText(locale, "Error: --similarity requires an integer from 0 to 100.", "Erro: --similarity exige inteiro 0..100."))
				return 2
			}
			threshold = value
		default:
			fmt.Fprintf(stderr, cliText(locale, "Error: unknown option: %s\n", "Erro: opção desconhecida: %s\n"), args[i])
			return 2
		}
	}
	if candidatesOnly {
		if failOverdue {
			// The gate belongs to the backlog; ignoring it here would let a caller believe
			// the candidates were checked against it.
			render(stdout, stderr).Failure(cliText(locale, "Error: --fail-overdue applies to the backlog, not to --candidates.", "Erro: --fail-overdue vale para o backlog, não para --candidates."))
			return 2
		}
		return cmdFollowupCandidates(root, jsonOut, threshold, stdout, stderr)
	}
	allEntries, coverage := collectFollowupsRead(root)
	today := followupToday()
	openEntries := make([]followup, 0, len(allEntries))
	overdueEntries := make([]followup, 0)
	links := []followup{}
	routes := []followup{}
	unowned := 0
	for _, entry := range allEntries {
		if entry.Route != nil && !entry.Route.Candidate && entry.Dimensions != nil && entry.Dimensions.Requirement != "" {
			links = append(links, entry)
		}
		if entry.Route != nil && entry.Route.Candidate {
			routes = append(routes, entry)
		}
		if followupUnresolved(entry) {
			openEntries = append(openEntries, entry)
			if entry.Owner == "unowned" {
				unowned++
			}
			if posemodel.ReviewOverdue(entry.Review, today) {
				overdueEntries = append(overdueEntries, entry)
			}
		}
	}
	selected := openEntries
	if all {
		selected = allEntries
	}
	if overdueOnly {
		selected = overdueEntries
	}
	if ownerFilter != "" {
		filtered := make([]followup, 0, len(selected))
		for _, entry := range selected {
			if entry.Owner == ownerFilter {
				filtered = append(filtered, entry)
			}
		}
		selected = filtered
	}
	candidates := clusterFollowups(allEntries, float64(threshold)/100)
	if jsonOut {
		specs := map[string]bool{}
		for _, entry := range allEntries {
			specs[entry.Spec] = true
		}
		payload := map[string]any{
			"routed_commitments": links, "routing_candidates": routes, "metadata_version": 2, "review_as_of_utc": today, "total": len(allEntries), "open": len(openEntries), "specs": len(specs),
			"overdue": len(overdueEntries), "unowned": unowned,
			"similarity_threshold": threshold, "items": selected,
			"near_duplicate_candidates": candidates,
			// What the read could not see: an empty list with losses is not "nothing is
			// owed" (spec pose-source-coverage-integrity).
			"coverage_complete": coverage.Complete(), "coverage": coverage,
		}
		if err := json.NewEncoder(stdout).Encode(payload); err != nil {
			fmt.Fprintf(stderr, cliText(locale, "Error: serializing follow-ups: %v\n", "Erro: serializar follow-ups: %v\n"), err)
			return 1
		}
		if failOverdue && (len(overdueEntries) > 0 || !coverage.Complete()) {
			return 1
		}
		return 0
	}
	label := "open follow-ups"
	if all {
		label = "all follow-ups"
	}
	if overdueOnly {
		label = "overdue follow-ups"
	}
	header := fmt.Sprintf("# POSE follow-ups — %s\n# total=%d open=%d overdue=%d unowned=%d specs=%d\n", label, len(allEntries), len(openEntries), len(overdueEntries), unowned, uniqueFollowupSpecs(allEntries))
	if !coverage.Complete() {
		// What the read could not see is part of the result, not a footnote: the
		// counts above are what could be read.
		header += "# coverage=INCOMPLETE — " + coverage.Describe("") + "; the counts above are what could be read\n"
		for _, loss := range coverage.Losses {
			header += "#   unread " + loss.Kind + " " + loss.Artifact + "\n"
		}
	}
	fmt.Fprint(stdout, header+"\n")
	if len(selected) == 0 {
		fmt.Fprintln(stdout, "(none)")
	}
	for _, entry := range selected {
		disposition := entry.RawDisposition
		if disposition == "" {
			disposition = "open"
		}
		tag := "[" + disposition + "]"
		if entry.Target != "" {
			tag = "[" + disposition + ": " + entry.Target + "]"
		}
		meta := "owner:" + entry.Owner
		if entry.Criticality != "" {
			meta += " crit:" + entry.Criticality
		}
		if entry.Review != "" {
			meta += " review:" + entry.Review
			if posemodel.ReviewOverdue(entry.Review, today) && (entry.RawDisposition == "" || entry.RawDisposition == "open") {
				meta += " OVERDUE"
			}
		}
		fmt.Fprintf(stdout, "- %s %s (%s)\n    %s\n", entry.Spec, tag, meta, entry.Text)
		if entry.Dimensions != nil && entry.Dimensions.Source != "" {
			fmt.Fprintln(stdout, "    "+entry.Dimensions.Description())
		}
		if entry.Route != nil {
			fmt.Fprintln(stdout, "    "+entry.Route.Reason)
		}
		if entry.TrackedID != "" {
			fmt.Fprintln(stdout, "    "+entry.TrackedID)
		}
		if entry.FormerID != "" {
			fmt.Fprintln(stdout, "    from "+entry.FormerID)
		}
		if entry.IdentityLimit != "" {
			fmt.Fprintln(stdout, "    "+entry.IdentityLimit)
		}
		if entry.MetaErr != "" {
			render(stdout, stderr).Field("followups.meta_error."+entry.Spec, entry.MetaErr)
		}
		if entry.DispositionErr != "" {
			render(stdout, stderr).Field("followups.disposition_error."+entry.Spec, entry.DispositionErr)
		}
	}
	if failOverdue && len(overdueEntries) > 0 {
		fmt.Fprintf(stdout, "\nResultado: FALHA (%d follow-up(s) com review vencido)\n", len(overdueEntries))
		return 1
	}
	if failOverdue && !coverage.Complete() {
		render(stdout, stderr).Field("followups.result", "FALHA (cobertura incompleta: não é possível afirmar que nenhum review está vencido — "+coverage.Describe("")+")")
		return 1
	}
	if len(candidates) > 0 {
		fmt.Fprintf(stdout, "\n## Near-duplicate candidates (%d) — lexical similarity >= %d/100\n", len(candidates), threshold)
		for index, candidate := range candidates {
			fmt.Fprintf(stdout, "\n[%d] specs: %s\n", index+1, strings.Join(candidate.Specs, ", "))
			for _, member := range candidate.Members {
				fmt.Fprintf(stdout, "    - (%s [%s]) %s\n", member.Spec, member.Disposition, member.Text)
			}
		}
	}
	return 0
}

func collectFollowups(root string) []followup {
	entries, _ := collectFollowupsRead(root)
	return entries
}

// followupUnresolved is the one definition of "still owes a disposition" the backlog,
// the candidates, the project state and the obligation projection share.
func followupUnresolved(f followup) bool {
	return posemodel.FollowupUnresolved(f.RawDisposition)
}

// collectFollowupsRead is collectFollowups and what the read of the specs could not see.
func collectFollowupsRead(root string) ([]followup, posemodel.SourceCoverage) {
	// The spec-body parser is shared with the obligation projection (spec
	// pose-obligation-projection), so the backlog and Attention cannot read
	// the same bullet two ways.
	entries := []followup{}
	read := posemodel.ReadSpecFollowups(root)
	for _, item := range read.Items {
		entries = append(entries, followup{
			Dimensions: &item.Dimensions, Route: item.Route, ResidualIdentity: item.ResidualIdentity, Ordinal: item.Ordinal, Spec: item.Spec, SpecStatus: item.SpecStatus,
			RawDisposition: item.RawDisposition, Target: item.Target, Text: item.Text,
			Owner: item.Owner, Criticality: item.Criticality, Review: item.Review, By: item.By, MetaErr: item.MetaErr, DispositionErr: item.DispositionErr,
		})
	}
	entries = append(entries, collectCapabilityStaleFollowups(root)...)
	entries = append(entries, collectDocsReviewFollowups(root)...)
	return entries, read.Coverage
}

// followupToday returns today's UTC date (YYYY-MM-DD) for overdue math.
// Test override: POSE_FOLLOWUP_TODAY (dogfood determinism, never documented
// as a user surface).
func followupToday() string {
	if v := os.Getenv("POSE_FOLLOWUP_TODAY"); posemodel.ValidReviewDate(v) {
		return v
	}
	return core.SystemClock().Now().UTC().Format("2006-01-02")
}

func frontmatterStatus(text string) string {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "unset"
	}
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, "status:") {
			return strings.TrimSpace(strings.SplitN(strings.TrimPrefix(line, "status:"), "#", 2)[0])
		}
	}
	return "unset"
}

func clusterFollowups(entries []followup, threshold float64) []specapi.NearDuplicate {
	members := make([]specapi.NearDuplicateMember, len(entries))
	for i, entry := range entries {
		members[i] = specapi.NearDuplicateMember{Spec: entry.Spec, Text: entry.Text, Disposition: entry.RawDisposition}
	}
	return specapi.NearDuplicates(members, threshold)
}

func uniqueFollowupSpecs(entries []followup) int {
	specs := map[string]bool{}
	for _, entry := range entries {
		specs[entry.Spec] = true
	}
	return len(specs)
}

// cmdFollowupCandidates lists reconciliation candidates (spec
// pose-followup-reconciliation-candidates): a done target, a test the
// follow-up names that now exists, a passed review date, or a lexical
// near-duplicate. Nothing is dispositioned; the reason and its limits are shown.
func cmdFollowupCandidates(root string, jsonOut bool, threshold int, stdout, stderr io.Writer) int {
	result, err := posemodel.Followups(posemodel.Store{Root: root}).ReadFollowupCandidates(followupToday())
	candidates := result.Candidates
	if err != nil {
		render(stdout, stderr).Failure("pose followups --candidates: " + err.Error())
		return 1
	}
	duplicates := clusterFollowups(collectFollowups(root), float64(threshold)/100)
	if jsonOut {
		return writeJSON(stdout, map[string]any{"candidates": candidates, "possible_duplicates": duplicates, "limits": "candidates are prompts for judgment; no disposition was written", "coverage_complete": result.Coverage.Complete(), "coverage": result.Coverage})
	}
	out := render(stdout, stderr)
	out.Field("followups.candidates", fmt.Sprintf("%d open follow-up(s) with a reconciliation reason; none was dispositioned", len(candidates)))
	for _, c := range candidates {
		out.Field(fmt.Sprintf("  %s#%d", c.Spec, c.Ordinal), strings.Join(c.Kinds, ",")+" — "+strings.Join(c.Evidence, "; ")+" — "+c.Text)
	}
	out.Field("followups.possible_duplicates", fmt.Sprintf("%d lexical cluster(s); similarity is not equivalence", len(duplicates)))
	if !result.Coverage.Complete() {
		out.Field("followups.coverage", "incomplete — "+result.Coverage.Describe("")+"; a candidate that depends on what was not read may be missing")
	}
	return 0
}
