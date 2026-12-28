package pose

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const implementationReady = "spec.implementation.ready"

type PhasePoint struct {
	Phase  string    `json:"phase"`
	At     time.Time `json:"at"`
	Run    string    `json:"run,omitempty"`
	Source string    `json:"source"`
}
type PhaseRow struct {
	Spec    string             `json:"spec"`
	Events  []PhasePoint       `json:"events"`
	Seconds map[string]float64 `json:"seconds"`
	Rounds  int                `json:"rounds"`
	Partial bool               `json:"partial"`
}
type PhaseReport struct {
	Scope   string             `json:"scope"`
	Specs   []PhaseRow         `json:"specs"`
	Rounds  int                `json:"rounds"`
	Partial int                `json:"partial_specs"`
	Seconds map[string]float64 `json:"observed_spec_seconds"`
	Samples map[string]int     `json:"samples"`
}

// MarkImplementationReady corrects a metric only. It changes no lifecycle gate.
func (s Store) MarkImplementationReady(slug string, at time.Time) error {
	if at.IsZero() || at.After(time.Now()) {
		return fmt.Errorf("invalid readiness time")
	}
	if _, err := s.GetSpec(slug); err != nil {
		return err
	}
	dir, err := activityJournalDir(s.Root)
	if err != nil || dir == "" {
		return fmt.Errorf("activity journal unavailable")
	}
	stamp := at.UTC().Format(time.RFC3339Nano)
	return s.RecordActivity(implementationReady, slug, map[string]string{"from": stamp}, stamp, time.Now().UTC().Format(time.RFC3339Nano))
}

func phaseTasksDone(body string) bool {
	seen := false
	for _, line := range strings.Split(markdownLevelTwoSections(body)["tasks"], "\n") {
		line = strings.TrimSpace(strings.ToLower(line))
		if strings.HasPrefix(line, "- [ ]") || strings.HasPrefix(line, "* [ ]") {
			return false
		}
		if strings.HasPrefix(line, "- [x]") || strings.HasPrefix(line, "* [x]") {
			seen = true
		}
	}
	return seen
}

// Reuse the canonical trailer parser. The date travels alongside the hash
// so even a large catalogue requires just one history read.
func (s Store) phaseCommits() map[string]PhasePoint {
	out := map[string]PhasePoint{}
	args := append([]string{}, SpecTrailerLogArgs...)
	args[len(args)-1] = "--format=%H %cI%x00%B%x00"
	raw, err := CaptureGovernanceRawHistoryGitIn(s.fsys(), s.Root, "phase-history", 32<<20, args...)
	if err != nil {
		return out
	}
	for _, e := range ParseSpecTrailerLogOrdered(raw) {
		sha, stamp, ok := strings.Cut(e.SHA, " ")
		at, err := time.Parse(time.RFC3339, stamp)
		if !ok || err != nil {
			continue
		}
		for _, slug := range e.Specs {
			out[slug] = PhasePoint{Phase: "ready", At: at.UTC(), Source: sha}
		}
	}
	return out
}

func phaseRow(sp Spec, events []ActivityEvent, inferred PhasePoint) PhaseRow {
	row := PhaseRow{Spec: sp.Slug, Seconds: map[string]float64{}, Events: []PhasePoint{}}
	var ready PhasePoint
	var correction time.Time
	seen := map[string]bool{}
	for _, e := range events {
		at := activityInstant(e)
		if at.IsZero() {
			continue
		}
		p := PhasePoint{At: at, Source: e.EventID, Run: e.Payload["run"]}
		switch e.Kind {
		case ActivitySpecStarted:
			p.Phase = "start"
		case ActivityRunConcluded:
			if e.Payload["status"] != ReviewRunCompleted || p.Run == "" || seen[p.Run] {
				continue
			}
			seen[p.Run] = true
			p.Phase = "round"
			row.Rounds++
		case ActivityReviewDecided:
			if e.Payload["decision"] != "approved" {
				continue
			}
			p.Phase = "accepted"
		case ActivitySpecClosed:
			p.Phase = "closed"
		case implementationReady:
			stamp, err := time.Parse(time.RFC3339Nano, e.Payload["from"])
			if err == nil && stamp.After(time.Time{}) && !stamp.After(at) && at.After(correction) {
				correction = at
				ready = PhasePoint{Phase: "ready", At: stamp, Source: e.EventID}
			}
			continue
		default:
			continue
		}
		row.Events = append(row.Events, p)
	}
	if ready.At.IsZero() && phaseTasksDone(sp.Body) {
		ready = inferred
	}
	if !ready.At.IsZero() {
		row.Events = append(row.Events, ready)
	}
	sort.SliceStable(row.Events, func(i, j int) bool { return row.Events[i].At.Before(row.Events[j].At) })
	times := map[string]time.Time{}
	for _, p := range row.Events {
		times[p.Phase] = p.At
	}
	for _, interval := range [][3]string{{"implementation", "start", "ready"}, {"review", "ready", "accepted"}, {"closeout", "accepted", "closed"}} {
		a, b := times[interval[1]], times[interval[2]]
		if a.IsZero() || b.Before(a) {
			row.Partial = true
			continue
		}
		row.Seconds[interval[0]] = b.Sub(a).Seconds()
	}
	if row.Rounds == 0 {
		row.Partial = true
	}
	return row
}

func (s Store) SpecPhases(scope string) (PhaseReport, error) {
	report := PhaseReport{Scope: scope, Specs: []PhaseRow{}, Seconds: map[string]float64{}, Samples: map[string]int{}}
	var ref ScopeRef
	var err error
	if scope != "project" {
		ref, err = ParseScopeRef(scope)
		if err != nil {
			return report, err
		}
	}
	dir, err := activityJournalDir(s.Root)
	if err != nil {
		return report, err
	}
	events, err := ReadActivity(s.Root, ActivityFilter{})
	if err != nil {
		return report, err
	}
	project := activityProjectID(s, dir)
	bySpec := map[string][]ActivityEvent{}
	for _, e := range events {
		if e.ProjectID == project && e.Spec != "" {
			bySpec[e.Spec] = append(bySpec[e.Spec], e)
		}
	}
	// Use recorded scope only. Current membership cannot prove participation
	// in an earlier group review. These records are metrics, never verdicts.
	var runs []ReviewRun
	var lost []string
	if ref.Kind == "spec" {
		runs, lost, err = s.ReadReviewRunsOfScope(scope)
	} else {
		runs, lost, err = s.reviewRunRecords()
	}
	missing := err != nil || len(lost) > 0
	for _, run := range runs {
		slug := activitySpecOf(run.Scope)
		if slug == "" || run.Status != ReviewRunCompleted {
			continue
		}
		bySpec[slug] = append(bySpec[slug], ActivityEvent{Kind: ActivityRunConcluded, OccurredAt: run.EndedAt, EventID: run.RunID, Payload: map[string]string{"run": run.RunID, "status": run.Status}})
	}
	if len(runs) > 0 {
		decisions, derr := s.ReadReviewAttestations("")
		missing = missing || derr != nil || !decisions.Coverage.Complete()
		if derr == nil {
			addRecordedDecisions(bySpec, runs, decisions.Attestations)
		}
	}
	commits := s.phaseCommits()
	visit := func(sp Spec) error {
		local := bySpec[sp.Slug]
		hasStart := false
		for _, e := range local {
			if e.Kind == ActivitySpecStarted {
				hasStart = true
			}
		}
		if !hasStart {
			if record, ok, err := s.GetStartRecord(sp.Slug); err == nil && ok && record.Spec == sp.Slug && record.Phase == "started" {
				local = append(local, ActivityEvent{Kind: ActivitySpecStarted, OccurredAt: record.RecordedAt, EventID: record.PlanDigest})
			}
		}
		row := phaseRow(sp, local, commits[sp.Slug])
		row.Partial = row.Partial || missing
		report.Specs = append(report.Specs, row)
		report.Rounds += row.Rounds
		if row.Partial {
			report.Partial++
		}
		for key, value := range row.Seconds {
			report.Seconds[key] += value
			report.Samples[key]++
		}
		return nil
	}
	if scope == "project" {
		_, err = s.VisitSpecs(visit)
		return report, err
	}
	specs, err := s.reviewScopeSpecs(ref)
	if err != nil {
		return report, err
	}
	for _, sp := range specs {
		visit(sp)
	}
	return report, nil
}

// addRecordedDecisions joins historical observations by both immutable
// references. It never infers acceptance from a completed process.
func addRecordedDecisions(bySpec map[string][]ActivityEvent, runs []ReviewRun, decisions []ReviewAttestation) {
	type key struct{ bundle, run string }
	owners := map[key]string{}
	for _, r := range runs {
		if r.Status != ReviewRunCompleted || r.BundleID == "" || r.RunID == "" {
			continue
		}
		k := key{r.BundleID, r.RunID}
		slug := activitySpecOf(r.Scope)
		if old, ok := owners[k]; ok && old != slug {
			slug = ""
		}
		owners[k] = slug
	}
	seen := map[string]bool{}
	for _, events := range bySpec {
		for _, e := range events {
			if e.Kind == ActivityReviewDecided {
				seen[e.Payload["bundle"]+"\x00"+e.Payload["run"]+"\x00"+e.Payload["decision"]] = true
			}
		}
	}
	for _, a := range decisions {
		if a.Run == nil || a.Decision != "approved" || seen[a.BundleID+"\x00"+a.Run.RunID+"\x00"+a.Decision] {
			continue
		}
		slug := owners[key{a.BundleID, a.Run.RunID}]
		if slug == "" {
			continue
		}
		bySpec[slug] = append(bySpec[slug], ActivityEvent{Kind: ActivityReviewDecided, EventID: a.AttestationID, OccurredAt: a.AttestedAt, Payload: map[string]string{"decision": a.Decision, "run": a.Run.RunID}})
	}
}
