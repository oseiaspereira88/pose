package cli

import (
	"github.com/harne8/pose-mcp/internal/core"

	"bufio"
	"encoding/json"
	"fmt"
	"github.com/harne8/pose-mcp/internal/cli/cliout"
	"html"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

type historyRecord struct {
	GeneratedAt string `json:"generated_at"`
	Outcome     string `json:"outcome"`
	Workflow    string `json:"workflow"`
	TaskSlug    string `json:"task_slug"`
	Context     string `json:"context"`
	ReportType  string `json:"report_type"`
	StableHash  string `json:"stable_hash"`
	// Optional telemetry (spec pose-recurrence-effectiveness): absent fields
	// yield partial metrics, never fabricated ones.
	DurationSeconds *float64 `json:"duration_seconds,omitempty"`
	CostUSD         *float64 `json:"cost_usd,omitempty"`
}

func readHistory(root string, stderr io.Writer) ([]historyRecord, int) {
	dir := posepkg.InstancePath(root, "reports/history")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0
	}
	var records []historyRecord
	invalid := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			fmt.Fprintf(stderr, "[WARN] %v\n", err)
			continue
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			var r historyRecord
			if strings.TrimSpace(s.Text()) == "" {
				continue
			}
			if json.Unmarshal([]byte(s.Text()), &r) != nil {
				invalid++
				continue
			}
			records = append(records, r)
		}
		_ = f.Close()
	}
	return records, invalid
}

func parseHistoryTime(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func cmdRecurrenceCheck(root string, args []string, stdout, stderr io.Writer) int {
	mode, days, threshold, includePass, flapThreshold := "strict", 14, 3, false, 4
	args, flags, flagErr := splitOutputFlags(args)
	if flagErr != "" {
		return usageError(stderr, "pose recurrence-check: "+flagErr)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--strict":
			mode = "strict"
		case "--tolerant":
			mode = "tolerant"
		case "--include-pass":
			includePass = true
		case "--window-days", "--threshold", "--flap-threshold":
			if i+1 >= len(args) {
				return usageError(stderr, "pose recurrence-check: value required")
			}
			n, e := strconv.Atoi(args[i+1])
			if e != nil || n < 1 {
				return usageError(stderr, "pose recurrence-check: expected integer > 0")
			}
			switch args[i] {
			case "--window-days":
				days = n
			case "--threshold":
				threshold = n
			default:
				flapThreshold = n
			}
			i++
		default:
			return usageError(stderr, "Usage: pose recurrence-check [--strict|--tolerant] [--window-days N] [--threshold N] [--flap-threshold N] [--include-pass] [--json] [--quiet] [--color auto|always|never]")
		}
	}
	gate := newGateOutput("recurrence-check", flags, stdout, stderr)
	gate.root = root
	defer gate.Close()
	records, _ := readHistory(root, stderr)
	cutoff := core.SystemClock().Now().UTC().AddDate(0, 0, -days)
	groups, resolved := recurrenceGroups(records, cutoff, includePass)
	flagged := 0
	for _, g := range groups {
		if len(g.records) < threshold {
			continue
		}
		flagged++
		counts := map[string]int{}
		latest := ""
		workflow := ""
		for _, r := range g.records {
			o := r.Outcome
			if o == "" {
				o = "unknown"
			}
			counts[o]++
			if r.GeneratedAt > latest {
				latest = r.GeneratedAt
			}
			if r.Workflow != "" {
				workflow = r.Workflow
			}
		}
		names := make([]string, 0, len(counts))
		for n := range counts {
			names = append(names, n)
		}
		sort.Strings(names)
		summary := []string{}
		for _, n := range names {
			summary = append(summary, fmt.Sprintf("%s=%d", n, counts[n]))
		}
		message := fmt.Sprintf("%d runs in %dd; outcomes=%s; latest=%s", len(g.records), days, strings.Join(summary, ", "), latest)
		if workflow != "" {
			message += "; workflow=" + workflow
		}
		state := cliout.StateWarning
		if mode == "strict" {
			state = cliout.StateError
		}
		gate.r.Finding(cliout.Finding{State: state, Code: "recurrent", Path: g.task + " (" + g.reportType + ")", Message: message})
	}
	// A cluster that a later pass resolved is not an incident, and it is not
	// hidden either (spec pose-recurrence-check-resolved-clusters).
	for _, c := range resolved {
		gate.r.Finding(cliout.Finding{State: cliout.StateInfo, Code: "resolved", Path: c.task + " (" + c.reportType + ")",
			Message: fmt.Sprintf("%s: %d failed run(s) in %dd, resolved by a pass at %s", c.hashLabel(), c.failures, days, c.passAt)})
	}
	// A task that keeps alternating is unstable even when its latest run
	// passed and every failure cluster resolved. It is reported, never gated
	// (spec pose-recurrence-flapping-signal).
	flapping := flappingTasks(records, cutoff, flapThreshold)
	for _, f := range flapping {
		gate.r.Finding(cliout.Finding{State: cliout.StateWarning, Code: "flapping", Path: f.task + " (" + f.reportType + ")",
			Message: fmt.Sprintf("%d transitions between failing and passing in %d runs over %dd; the outcome is unstable even where it now passes", f.transitions, f.runs, days)})
	}
	gate.Field("recurrence.flapping_keys", strconv.Itoa(len(flapping)))
	gate.Field("recurrence.resolved_clusters", strconv.Itoa(len(resolved)))
	gate.Field("recurrence.window_days", strconv.Itoa(days))
	gate.Field("recurrence.threshold", strconv.Itoa(threshold))
	gate.Field("recurrence.records_scanned", strconv.Itoa(len(records)))
	gate.Field("recurrence.flagged_keys", strconv.Itoa(flagged))
	// This gate has no pinned human verdict line; the machine document still
	// records the decision.
	state, text := cliout.StatePass, "no recurrent failure"
	if flagged > 0 {
		state, text = cliout.StateWarning, fmt.Sprintf("%d recurrent key(s)", flagged)
		if mode == "strict" {
			state = cliout.StateFail
		}
	}
	word := ""
	if state == cliout.StateWarning {
		word = "RECURRENT"
	}
	gate.r.RecordVerdict(cliout.Verdict{State: state, Word: word, Text: text})
	if flagged > 0 && mode == "strict" {
		return 1
	}
	return 0
}

// recurrenceGroup is the unresolved failure records of one task and report
// type, summed over its stable_hash clusters.
type recurrenceGroup struct {
	task, reportType string
	records          []historyRecord
}

// resolvedCluster is a stable_hash cluster whose failures a later pass settled.
type resolvedCluster struct {
	task, reportType, hash string
	failures               int
	passAt                 string
}

func (c resolvedCluster) hashLabel() string {
	if c.hash == "" {
		return "no stable_hash"
	}
	if len(c.hash) > 8 {
		return "stable_hash " + c.hash[:8]
	}
	return "stable_hash " + c.hash
}

// recurrenceGroups groups the window's history by task, report type and
// stable_hash. A pass settles the failures of its own cluster that precede it;
// what a cluster failed after its latest pass, or without any pass, is
// unresolved and counts toward the task. A pass never settles another hash.
// With includePass the checker keeps its earlier meaning and counts every
// record of the task.
func recurrenceGroups(records []historyRecord, cutoff time.Time, includePass bool) ([]recurrenceGroup, []resolvedCluster) {
	type clusterKey struct{ task, typ, hash string }
	clusters := map[clusterKey][]historyRecord{}
	for _, r := range records {
		t, ok := parseHistoryTime(r.GeneratedAt)
		if !ok || t.Before(cutoff) {
			continue
		}
		task := r.TaskSlug
		if task == "" {
			task = "<unknown>"
		}
		typ := r.ReportType
		if typ == "" {
			typ = "standard"
		}
		k := clusterKey{task, typ, r.StableHash}
		if includePass {
			k.hash = ""
		}
		clusters[k] = append(clusters[k], r)
	}
	byTask := map[[2]string]*recurrenceGroup{}
	var resolved []resolvedCluster
	for k, rs := range clusters {
		sort.SliceStable(rs, func(i, j int) bool {
			ti, _ := parseHistoryTime(rs[i].GeneratedAt)
			tj, _ := parseHistoryTime(rs[j].GeneratedAt)
			return ti.Before(tj)
		})
		var failed []historyRecord
		failures, passAt := 0, ""
		for _, r := range rs {
			if r.Outcome == "pass" && !includePass {
				if len(failed) > 0 {
					failures, passAt = failures+len(failed), r.GeneratedAt
				}
				failed = nil
				continue
			}
			failed = append(failed, r)
		}
		if len(failed) == 0 && failures == 0 {
			continue
		}
		if failures > 0 && len(failed) == 0 {
			resolved = append(resolved, resolvedCluster{task: k.task, reportType: k.typ, hash: k.hash, failures: failures, passAt: passAt})
		}
		if len(failed) == 0 {
			continue
		}
		gk := [2]string{k.task, k.typ}
		if byTask[gk] == nil {
			byTask[gk] = &recurrenceGroup{task: k.task, reportType: k.typ}
		}
		byTask[gk].records = append(byTask[gk].records, failed...)
	}
	groups := make([]recurrenceGroup, 0, len(byTask))
	for _, g := range byTask {
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].task+"\x00"+groups[i].reportType < groups[j].task+"\x00"+groups[j].reportType
	})
	sort.Slice(resolved, func(i, j int) bool {
		a, b := resolved[i], resolved[j]
		return a.task+"\x00"+a.reportType+"\x00"+a.hash < b.task+"\x00"+b.reportType+"\x00"+b.hash
	})
	return groups, resolved
}

// flappingTask is a task whose outcome alternated at least the threshold
// number of times in the window.
type flappingTask struct {
	task, reportType  string
	transitions, runs int
}

// flappingTasks counts, per task and report type across every stable_hash,
// how often consecutive runs switch between passing and not passing.
func flappingTasks(records []historyRecord, cutoff time.Time, threshold int) []flappingTask {
	byTask := map[[2]string][]historyRecord{}
	for _, r := range records {
		t, ok := parseHistoryTime(r.GeneratedAt)
		if !ok || t.Before(cutoff) {
			continue
		}
		task, typ := r.TaskSlug, r.ReportType
		if task == "" {
			task = "<unknown>"
		}
		if typ == "" {
			typ = "standard"
		}
		k := [2]string{task, typ}
		byTask[k] = append(byTask[k], r)
	}
	out := []flappingTask{}
	for k, rs := range byTask {
		sort.SliceStable(rs, func(i, j int) bool {
			ti, _ := parseHistoryTime(rs[i].GeneratedAt)
			tj, _ := parseHistoryTime(rs[j].GeneratedAt)
			return ti.Before(tj)
		})
		transitions := 0
		for i := 1; i < len(rs); i++ {
			if (rs[i].Outcome == "pass") != (rs[i-1].Outcome == "pass") {
				transitions++
			}
		}
		if transitions >= threshold {
			out = append(out, flappingTask{task: k[0], reportType: k[1], transitions: transitions, runs: len(rs)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].task+"\x00"+out[i].reportType < out[j].task+"\x00"+out[j].reportType
	})
	return out
}

type statRow = posepkg.InsightRow

func cmdStats(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "phases" {
		return cmdPhaseStats(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "replay" {
		return cmdGovernanceReplay(root, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "governance" {
		return cmdGovernanceStats(root, args[1:], stdout, stderr)
	}
	by, since, jsonOut, htmlOut, out := "workflow", 0, false, false, ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "workflows":
			by = "workflow"
		case "tasks":
			by = "task"
		case "contexts":
			by = "context"
		case "outcomes":
		default:
			return usageError(stderr, "Usage: pose stats [workflows|tasks|contexts] [--since-days N] [--json|--html [--out file]]")
		}
		args = args[1:]
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--by":
			if i+1 >= len(args) {
				return 2
			}
			i++
			by = args[i]
		case "--since-days":
			if i+1 >= len(args) {
				return 2
			}
			i++
			n, e := strconv.Atoi(args[i])
			if e != nil || n < 0 {
				return 2
			}
			since = n
		case "--json":
			jsonOut = true
		case "--html":
			htmlOut = true
		case "--out":
			if i+1 >= len(args) {
				return 2
			}
			i++
			out = args[i]
		default:
			return usageError(stderr, "pose stats: invalid argument: "+args[i])
		}
	}
	if by != "workflow" && by != "task" && by != "context" {
		return usageError(stderr, "pose stats: invalid grouping")
	}
	result, err := posepkg.FlowFor(posepkg.Store{Root: root}).Insights(by, since)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if result.DelegatedReview != nil && !jsonOut && !htmlOut {
		for _, row := range result.DelegatedReview.ByBundle {
			render(stdout, stderr).Field("stats.delegated.bundle."+row.Key, fmt.Sprintf("runs=%d attempts=%d resumes=%d reruns=%d reruns_without_reason=%d", row.Runs, row.Attempts, row.Resumes, row.Reruns, row.RerunsWithoutReason))
		}
		// Convergence per scope (spec pose-delegated-review-round-protocol R7, R10).
		for _, m := range result.DelegatedReview.Rounds {
			render(stdout, stderr).Field("stats.delegated.rounds."+m.Scope, roundsSummary(m))
		}
		for _, row := range result.DelegatedReview.ByAdapter {
			rate := "unknown"
			if row.ApprovalRate != nil {
				rate = fmt.Sprintf("%.4f", *row.ApprovalRate)
			}
			render(stdout, stderr).Field("stats.delegated.adapter."+row.Key, "declared_draft_approval_rate="+rate)
		}
		render(stdout, stderr).Field("stats.delegated.coverage_complete", strconv.FormatBool(result.DelegatedReview.CoverageComplete))
		for i, loss := range result.DelegatedReview.Losses {
			render(stdout, stderr).Field("stats.delegated.loss."+strconv.Itoa(i+1), loss)
		}
	}
	rows := result.Rows
	if htmlOut {
		if out == "" {
			out = posepkg.InstancePath(root, "reports/pose-stats.html")
		}
		if !confinedOutput(root, out) {
			return usageError(stderr, "pose stats: --out must remain inside project")
		}
		workflows, err := posepkg.FlowFor(posepkg.Store{Root: root}).Insights("workflow", since)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		tasks, err := posepkg.FlowFor(posepkg.Store{Root: root}).Insights("task", since)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		content := renderStatsHTML(workflows.Rows, tasks.Rows, result.RecordsScanned, result.RecordsSkippedInvalid, collectSpecInsights(root))
		if result.DelegatedReview != nil {
			content = strings.Replace(content, "</body>", renderDelegatedReviewHTML(result.DelegatedReview)+"</body>", 1)
		}
		if err := posepkg.StatsResult.Write(root, out, []byte(content)); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "stats.html=%s\n", out)
		return 0
	}
	if jsonOut {
		_ = json.NewEncoder(stdout).Encode(result)
		return 0
	}
	fmt.Fprintf(stdout, "# Stats by %s\n\n", by)
	if len(rows) == 0 {
		fmt.Fprintf(stdout, "_No records grouped by %s._\n", by)
	} else {
		fmt.Fprintln(stdout, "KEY | PASS | FAIL | PART | SKIP | UNK | TOT | RATE")
		for _, r := range rows {
			rate := "n/a"
			if r.PassRate != nil {
				rate = fmt.Sprintf("%.0f%%", *r.PassRate*100)
			}
			fmt.Fprintf(stdout, "%s | %d | %d | %d | %d | %d | %d | %s\n", r.Key, r.Pass, r.Fail, r.Partial, r.Skipped, r.Unknown, r.Total, rate)
		}
	}
	fmt.Fprintf(stdout, "\nstats.records_scanned=%d\nstats.records_skipped_by_window=%d\nstats.records_skipped_invalid=%d\nstats.groups=%d\n", result.RecordsScanned, result.RecordsSkippedByWindow, result.RecordsSkippedInvalid, len(rows))
	return 0
}

func confinedOutput(root, path string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type specInsights struct {
	Completed       int
	AverageLeadDays *float64
	OpenFollowups   int
	OldestOpenDays  *int
}

func collectSpecInsights(root string) specInsights {
	result := specInsights{}
	var leadTotal float64
	base := posepkg.InstancePath(root, "specs")
	_ = filepath.WalkDir(base, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || e.Name() != "spec.md" {
			return nil
		}
		raw, er := os.ReadFile(path)
		if er != nil {
			return nil
		}
		fm, er := readFlatFrontmatter(path)
		if er != nil {
			return nil
		}
		created, cerr := time.Parse("2006-01-02", fm["created_at"])
		completed, derr := time.Parse("2006-01-02", fm["completed_at"])
		if cerr == nil && derr == nil && !completed.Before(created) {
			result.Completed++
			leadTotal += completed.Sub(created).Hours() / 24
		}
		opens := strings.Count(string(raw), "- [open]")
		result.OpenFollowups += opens
		if opens > 0 && cerr == nil {
			days := int(time.Since(created).Hours() / 24)
			if result.OldestOpenDays == nil || days > *result.OldestOpenDays {
				result.OldestOpenDays = &days
			}
		}
		return nil
	})
	if result.Completed > 0 {
		avg := leadTotal / float64(result.Completed)
		result.AverageLeadDays = &avg
	}
	return result
}

func renderStatsHTML(workflows, tasks []statRow, scanned, invalid int, specs specInsights) string {
	var workflowRows, taskRows, recurrenceRows strings.Builder
	for _, r := range workflows {
		fmt.Fprintf(&workflowRows, "<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>", html.EscapeString(r.Key), r.Pass, r.Fail, r.Partial, r.Total)
	}
	for _, r := range tasks {
		fmt.Fprintf(&taskRows, "<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>", html.EscapeString(r.Key), r.Pass, r.Fail, r.Partial, r.Total)
		if r.Total >= 2 {
			fmt.Fprintf(&recurrenceRows, "<tr><td>%s</td><td>%d</td><td>%d</td></tr>", html.EscapeString(r.Key), r.Total, r.Fail+r.Partial)
		}
	}
	lead := "unavailable"
	if specs.AverageLeadDays != nil {
		lead = fmt.Sprintf("%.1f days", *specs.AverageLeadDays)
	}
	oldest := "unavailable"
	if specs.OldestOpenDays != nil {
		oldest = fmt.Sprintf("%d days", *specs.OldestOpenDays)
	}
	return fmt.Sprintf("<!doctype html><html><head><meta charset=\"utf-8\"><meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'\"><title>POSE local insights</title><style>body{font-family:system-ui;margin:2rem}table{border-collapse:collapse}td,th{border:1px solid #ccc;padding:.4rem}.cards{display:flex;gap:1rem;flex-wrap:wrap}.card{border:1px solid #ccc;padding:1rem}</style></head><body><h1>POSE local insights</h1><div class=\"cards\"><div class=\"card\">History records: %d</div><div class=\"card\">Invalid skipped: %d</div><div class=\"card\">Open follow-ups: %d</div><div class=\"card\">Oldest open follow-up: %s</div><div class=\"card\">Completed specs: %d</div><div class=\"card\">Average lead time: %s</div></div><h2>Outcomes by workflow</h2><table>%s</table><h2>Outcomes by task</h2><table>%s</table><h2>Recurrence candidates</h2><table>%s</table></body></html>", scanned, invalid, specs.OpenFollowups, oldest, specs.Completed, lead, workflowRows.String(), taskRows.String(), recurrenceRows.String())
}
func usageError(w io.Writer, msg string) int { fmt.Fprintln(w, msg); return 2 }

// roundsSummary renders one scope's round figures for a person.
func roundsSummary(m posepkg.ReviewRoundMetric) string {
	approval := "none"
	if m.RoundsToApproval != nil {
		approval = strconv.Itoa(*m.RoundsToApproval)
	}
	findings := make([]string, len(m.FindingsPerRound))
	for i, n := range m.FindingsPerRound {
		findings[i] = strconv.Itoa(n)
	}
	ratio := func(v *float64) string {
		if v == nil {
			return "unknown"
		}
		return fmt.Sprintf("%.2f", *v)
	}
	mode := func(c posepkg.ReviewRoundConvergence) string {
		trajectory := make([]string, 0, len(c.Trajectory))
		for _, p := range c.Trajectory {
			point := fmt.Sprintf("r%d:%d", p.Round, p.Findings)
			if p.Invalid {
				point += "(invalid)"
			} else if p.Approved {
				point += "(approved)"
			}
			trajectory = append(trajectory, point)
		}
		approved := "none"
		if c.RoundsToApproval != nil {
			approved = strconv.Itoa(*c.RoundsToApproval)
		}
		return fmt.Sprintf("rounds=%d invalid=%d trajectory=%s rounds_to_approval=%s accounted=%d fixed=%d partial=%d not_fixed=%d superseded=%d fixed_share=%s partial_share=%s not_fixed_share=%s superseded_share=%s",
			c.Rounds, c.InvalidRounds, strings.Join(trajectory, ","), approved, c.Accounted, c.Fixed, c.Partial, c.NotFixed, c.Superseded, ratio(c.FixedShare), ratio(c.PartialShare), ratio(c.NotFixedShare), ratio(c.SupersededShare))
	}
	return fmt.Sprintf("rounds=%d findings_per_round=%s invalid=%d rounds_to_approval=%s; continued: %s; cold: %s", m.Rounds, strings.Join(findings, ","), m.InvalidRounds, approval, mode(m.Continued), mode(m.Cold))
}

func renderDelegatedReviewHTML(metrics *posepkg.DelegatedReviewInsights) string {
	var b strings.Builder
	b.WriteString("<section><h2>Delegated review drafts</h2><p>Declared draft outcomes, not verified approvals. Coverage complete: " + strconv.FormatBool(metrics.CoverageComplete) + "</p>")
	if len(metrics.Rounds) > 0 {
		b.WriteString("<h3>Review rounds</h3><table><tr><th>Scope</th><th>Rounds and convergence</th></tr>")
		for _, m := range metrics.Rounds {
			b.WriteString("<tr><td>" + html.EscapeString(m.Scope) + "</td><td>" + html.EscapeString(roundsSummary(m)) + "</td></tr>")
		}
		b.WriteString("</table>")
	}
	for _, group := range []struct {
		name string
		rows []posepkg.DelegatedReviewMetric
	}{{"Bundles", metrics.ByBundle}, {"Adapters", metrics.ByAdapter}} {
		b.WriteString("<h3>" + group.name + "</h3><table><tr><th>Key</th><th>Runs</th><th>Attempts</th><th>Resumes</th><th>Reruns</th><th>Without reason</th><th>Draft approval rate</th></tr>")
		for _, row := range group.rows {
			rate := "unknown"
			if row.ApprovalRate != nil {
				rate = fmt.Sprintf("%.4f", *row.ApprovalRate)
			}
			b.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%s</td></tr>", html.EscapeString(row.Key), row.Runs, row.Attempts, row.Resumes, row.Reruns, row.RerunsWithoutReason, rate))
		}
		b.WriteString("</table>")
	}
	for _, loss := range metrics.Losses {
		b.WriteString("<p>History loss: " + html.EscapeString(loss) + "</p>")
	}
	b.WriteString("</section>")
	return b.String()
}
