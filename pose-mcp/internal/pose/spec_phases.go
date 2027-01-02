package pose

import (
	"fmt"
	"github.com/harne8/pose-mcp/internal/delivery"
	"slices"
	"sort"
	"strings"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

const implementationReady = "spec.implementation.ready"

type PhasePoint struct {
	Phase  string    `json:"phase"`
	At     time.Time `json:"at"`
	Run    string    `json:"run,omitempty"`
	Source string    `json:"source"`
	// Inferred says a commit dates the phase, and no recorded event does.
	Inferred bool `json:"inferred,omitempty"`
	// day is the calendar day of the commit where it was made.
	day string
}
type PhaseRow struct {
	Spec    string             `json:"spec"`
	Events  []PhasePoint       `json:"events"`
	Seconds map[string]float64 `json:"seconds"`
	Rounds  int                `json:"rounds"`
	Partial bool               `json:"partial"`
	// undated says the requirement trace is settled and no event dates it.
	undated bool
}
type ExternalParticipation struct {
	Member   string `json:"member"`
	Revision string `json:"source_revision"`
	Scope    string `json:"scope"`
	Bundle   string `json:"bundle"`
	Run      string `json:"run"`
}

type PhaseReport struct {
	External []ExternalParticipation `json:"external_participation,omitempty"`
	Scope    string                  `json:"scope"`
	Specs    []PhaseRow              `json:"specs"`
	Rounds   int                     `json:"rounds"`
	Partial  int                     `json:"partial_specs"`
	Seconds  map[string]float64      `json:"observed_spec_seconds"`
	Samples  map[string]int          `json:"samples"`
	// reviews are the completed review runs that name a local spec, by run.
	reviews map[string]timeSpan
}

// MarkImplementationReady corrects a metric only. It changes no lifecycle gate.
func (s PhaseWriter) MarkImplementationReady(slug string, at time.Time) error {
	if at.IsZero() || at.After(engineEffects().Now()) {
		return fmt.Errorf("invalid readiness time")
	}
	if _, err := s.spec(slug); err != nil {
		return err
	}
	dir, err := activityJournalDir(s.root)
	if err != nil || dir == "" {
		return fmt.Errorf("activity journal unavailable")
	}
	stamp := at.UTC().Format(time.RFC3339Nano)
	return s.record(implementationReady, slug, map[string]string{"from": stamp}, stamp, engineEffects().Now().UTC().Format(time.RFC3339Nano))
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
func phaseCommits(projectRoot string, sourceFS Files) map[string][]PhasePoint {
	out := map[string][]PhasePoint{}
	args := append([]string{}, delivery.SpecTrailerLogArgs...)
	args[len(args)-1] = "--format=%H %cI%x00%B%x00"
	raw, err := CaptureGovernanceRawHistoryGitIn(sourceFS, projectRoot, "phase-history", 32<<20, args...)
	if err != nil {
		return out
	}
	for _, e := range delivery.ParseSpecTrailerLogOrdered(raw) {
		sha, stamp, ok := strings.Cut(e.SHA, " ")
		at, err := time.Parse(time.RFC3339, stamp)
		if !ok || err != nil {
			continue
		}
		for _, slug := range e.Specs {
			out[slug] = append(out[slug], PhasePoint{At: at.UTC(), Source: sha, Inferred: true, day: at.Format(time.DateOnly)})
		}
	}
	return out
}

// inferredReady is the last commit of the spec before its review began. Later
// ones correct findings or close the spec. Without a commit that early, the
// last one stands, and its order shows the interval is unknown.
func inferredReady(events, commits []PhasePoint) PhasePoint {
	if len(commits) == 0 {
		return PhasePoint{}
	}
	var began time.Time
	for _, e := range events {
		if (e.Phase == "round" || e.Phase == "accepted") && (began.IsZero() || e.At.Before(began)) {
			began = e.At
		}
	}
	ready := commits[len(commits)-1]
	if !began.IsZero() {
		for _, c := range slices.Backward(commits) {
			if !c.At.After(began) {
				ready = c
				break
			}
		}
	}
	ready.Phase = "ready"
	return ready
}

// inferredClose is the last commit of a done spec on the day it declares it
// was completed, if nothing recorded the close and the order holds.
func inferredClose(sp Spec, events, commits []PhasePoint) PhasePoint {
	var accepted time.Time
	for _, e := range events {
		if e.Phase == "closed" {
			return PhasePoint{}
		}
		if e.Phase == "accepted" && e.At.After(accepted) {
			accepted = e.At
		}
	}
	if sp.Status != "done" || sp.CompletedAt == "" {
		return PhasePoint{}
	}
	for _, c := range slices.Backward(commits) {
		if c.day == sp.CompletedAt && !c.At.Before(accepted) {
			c.Phase = "closed"
			return c
		}
	}
	return PhasePoint{}
}

func phaseRow(sp Spec, events []ActivityEvent, commits ...PhasePoint) PhaseRow {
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
		case settingapi.ActivitySpecStarted:
			p.Phase = "start"
		case settingapi.ActivityRunConcluded:
			if e.Payload["status"] != ReviewRunCompleted || p.Run == "" || seen[p.Run] {
				continue
			}
			seen[p.Run] = true
			p.Phase = "round"
			row.Rounds++
		case settingapi.ActivityReviewDecided:
			if !phaseAcceptance(e.Payload["decision"]) {
				continue
			}
			p.Phase = "accepted"
		case settingapi.ActivitySpecClosed:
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
		ready = inferredReady(row.Events, commits)
	}
	closed := inferredClose(sp, row.Events, commits)
	for _, p := range []PhasePoint{ready, closed} {
		if !p.At.IsZero() {
			row.Events = append(row.Events, p)
		}
	}
	row.undated = ready.At.IsZero() && workProgressOf(sp.Body).Done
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

func (s PhaseReader) SpecPhases(scope string) (PhaseReport, error) {
	report := PhaseReport{Scope: scope, Specs: []PhaseRow{}, Seconds: map[string]float64{}, Samples: map[string]int{}, reviews: map[string]timeSpan{}}
	var ref ScopeRef
	var err error
	if scope != "project" {
		ref, err = ParseScopeRef(scope)
		if err != nil {
			return report, err
		}
	}
	dir, err := activityJournalDir(s.root)
	if err != nil {
		return report, err
	}
	events, err := ReadActivity(s.root, ActivityFilter{})
	if err != nil {
		return report, err
	}
	project := activityProjectID(s.root, s.projectID, dir)
	bySpec := map[string][]ActivityEvent{}
	for _, e := range events {
		if e.ProjectID == project && e.Spec != "" {
			bySpec[e.Spec] = append(bySpec[e.Spec], e)
		}
	}
	// Use recorded scope only. Current membership cannot prove participation
	// in an earlier group review. These records are metrics, never verdicts.
	view := s.begin()
	var records reviewRunsRead
	if ref.Kind == "spec" {
		// The legacy ledger also contains collective runs. Do not scan
		// unrelated keyed directories or transcripts to fill historical gaps.
		records, err = view.transcripts.readReviewRunsOfScopeMemo(scope)
	} else {
		records, err = readReviewRunsMemo(s.root, view.files, view.runs.readReviewRunsWitnessed)
	}
	missing := err != nil || len(records.lost) > 0
	if ref.Kind == "spec" && err == nil {
		losses, readErr := view.transcripts.reviewRunTranscriptLosses(records, func(r ReviewRun) bool { return r.Scope == scope })
		missing = missing || readErr != nil || len(losses) > 0
	}
	runs := records.runs
	external := map[string][]ExternalParticipation{}
	participation, incomplete := phaseParticipants(project, runs, func(id string) (ReviewBundle, error) {
		b, err := view.bundle(id)
		if err == nil && b.BundleID == id && b.Payload.FederatedManifest != nil && (scope == "project" || b.Payload.Scope.Ref == scope) {
			external[id+"@"+b.BundleDigest] = sealedExternalParticipants(project, b)
		}
		return b, err
	})
	report.External = externalPhaseRuns(runs, external)
	missing = missing || incomplete
	for _, run := range runs {
		if run.Status != ReviewRunCompleted {
			continue
		}
		began, beganErr := time.Parse(time.RFC3339Nano, run.StartedAt)
		ended, endedErr := time.Parse(time.RFC3339Nano, run.EndedAt)
		timed := beganErr == nil && endedErr == nil && !ended.Before(began)
		for _, slug := range participation[phaseRunKey{run.BundleID, run.BundleDigest, run.RunID}] {
			if ref.Kind == "spec" && slug != ref.Slug {
				continue
			}
			if timed {
				report.reviews[run.RunID] = timeSpan{began, ended}
			}
			bySpec[slug] = append(bySpec[slug], ActivityEvent{Kind: settingapi.ActivityRunConcluded, OccurredAt: run.EndedAt, EventID: run.RunID, Payload: map[string]string{"run": run.RunID, "status": run.Status}})
		}
	}
	if len(runs) > 0 {
		decisions, derr := view.decisions("")
		missing = missing || derr != nil || !decisions.Coverage.Complete()
		if derr == nil {
			addRecordedDecisions(bySpec, participation, decisions.Attestations)
		}
	}
	commits := phaseCommits(s.root, view.files)
	visit := func(sp Spec) error {
		local := bySpec[sp.Slug]
		hasStart := false
		for _, e := range local {
			if e.Kind == settingapi.ActivitySpecStarted {
				hasStart = true
			}
		}
		if !hasStart {
			if record, ok, err := view.start(sp.Slug); err == nil && ok && record.Spec == sp.Slug && record.Phase == "started" {
				local = append(local, ActivityEvent{Kind: settingapi.ActivitySpecStarted, OccurredAt: record.RecordedAt, EventID: record.PlanDigest})
			}
		}
		row := phaseRow(sp, local, commits[sp.Slug]...)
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
		_, err = view.visit(visit)
		return report, err
	}
	specs, err := view.members(ref)
	if err != nil {
		return report, err
	}
	for _, sp := range specs {
		visit(sp)
	}
	return report, nil
}

func phaseAcceptance(decision string) bool {
	return decision == "approved" || decision == "approved-with-reservations"
}

type phaseRunKey struct{ bundle, digest, run string }

// Sealed children name only local members, including on federated bundles.
// Do not project an external dependency onto a local spec with the same slug.
// Missing or exempt children may have no bundle, so coverage remains partial.
func sealedLocalBasis(b ReviewBundle, budget *int) []string {
	basis := b.Payload.Basis
	if b.Payload.FederatedManifest != nil || len(basis) == 0 || len(basis) > *budget {
		return nil
	}
	*budget -= len(basis)
	members := make([]string, 0, len(basis))
	for slug, digest := range basis {
		if ValidateSlug(slug) != nil || digest == "" {
			return nil
		}
		members = append(members, slug)
	}
	sort.Strings(members)
	return members
}

func sealedPhaseChildren(b ReviewBundle, load func(string) (ReviewBundle, error), budget *int) []string {
	parent, err := ParseScopeRef(b.Payload.Scope.Ref)
	if err != nil || len(b.Payload.Children) > *budget {
		return nil
	}
	*budget -= len(b.Payload.Children)
	var members []string
	for _, child := range b.Payload.Children {
		ref, err := ParseScopeRef(child.Scope)
		if err != nil || child.BundleID == "" || child.BundleDigest == "" {
			return nil
		}
		switch parent.Kind {
		case "roadmap":
			if ref.Kind != "milestone" || ref.Roadmap != parent.Slug {
				return nil
			}
		case "milestone":
			if ref.Kind != "spec" || ValidateSlug(ref.Slug) != nil {
				return nil
			}
		default:
			return nil
		}
		sealed, err := load(child.BundleID)
		if err != nil || sealed.BundleID != child.BundleID || sealed.BundleDigest != child.BundleDigest {
			return nil
		}
		if sealed.Payload.Scope.Ref != child.Scope {
			// A milestone of one member is reviewed as that member (ADR
			// a-milestone-of-one-member-is-that-member): its bundle is the spec's.
			member, err := ParseScopeRef(sealed.Payload.Scope.Ref)
			if err != nil || ref.Kind != "milestone" || member.Kind != "spec" || ValidateSlug(member.Slug) != nil || b.Payload.Basis[member.Slug] == "" {
				return nil
			}
			members = append(members, member.Slug)
			continue
		}
		if ref.Kind == "spec" {
			members = append(members, ref.Slug)
		} else {
			// Older local milestones can seal their membership in Basis
			// alone. Never substitute it for a broken child chain.
			var nested []string
			if len(sealed.Payload.Children) == 0 {
				nested = sealedLocalBasis(sealed, budget)
			} else {
				nested = sealedPhaseChildren(sealed, load, budget)
			}
			if len(nested) == 0 {
				return nil
			}
			members = append(members, nested...)
		}
	}
	sort.Strings(members)
	return slices.Compact(members)
}

// coversBasis says the members found are every local one the bundle sealed. A
// missing or exempt child leaves a member of the basis out.
func coversBasis(b ReviewBundle, members []string) bool {
	if len(b.Payload.Basis) == 0 {
		return false
	}
	for slug := range b.Payload.Basis {
		if !slices.Contains(members, slug) {
			return false
		}
	}
	return true
}

// Only a verified local bundle can attest past membership. A batch checkout
// can contain unrelated commits, and today's roadmap may have changed.
func phaseParticipants(project string, runs []ReviewRun, load func(string) (ReviewBundle, error)) (map[phaseRunKey][]string, bool) {
	owners := map[phaseRunKey][]string{}
	type groupKey struct{ id, digest, scope string }
	groups := map[groupKey][]string{}
	partial := false
	remaining := 100000
	childBudget := 10000
	for _, r := range runs {
		if r.Status != ReviewRunCompleted || r.RunID == "" {
			continue
		}
		k := phaseRunKey{r.BundleID, r.BundleDigest, r.RunID}
		members := []string{activitySpecOf(r.Scope)}
		if members[0] == "" {
			ref, err := ParseScopeRef(r.Scope)
			if err != nil || (ref.Kind != "roadmap" && ref.Kind != "milestone") {
				continue
			}
			key := groupKey{r.BundleID, r.BundleDigest, r.Scope}
			var known bool
			members, known = groups[key]
			if !known {
				b, err := load(r.BundleID)
				if err == nil && b.BundleID == r.BundleID && b.BundleDigest == r.BundleDigest && b.Payload.Scope.Ref == r.Scope && r.BundleID != "" && r.BundleDigest != "" {
					if b.Payload.FederatedManifest != nil || len(b.Payload.Basis) == 0 {
						if b.Payload.FederatedManifest != nil && len(b.Payload.Children) == 0 {
							members = sealedLocalOwnership(project, b, &childBudget)
						} else {
							members = sealedPhaseChildren(b, load, &childBudget)
						}
						partial = partial || !coversBasis(b, members)
					} else {
						limit := remaining
						members = sealedLocalBasis(b, &limit)
					}
				}
				groups[key] = members
			}
			if len(members) == 0 {
				partial = true
				continue
			}
		}
		if old, ok := owners[k]; ok {
			if !slices.Equal(old, members) {
				owners[k] = nil
				partial = true
			}
			continue
		}
		if len(members) > remaining {
			return owners, true
		}
		remaining -= len(members)
		owners[k] = members
	}
	return owners, partial
}

// A journal entry for one member cannot hide another member's decision.
func addRecordedDecisions(bySpec map[string][]ActivityEvent, owners map[phaseRunKey][]string, decisions []ReviewAttestation) {
	type observed struct{ slug, bundle, run, decision string }
	seen := map[observed]bool{}
	for slug, events := range bySpec {
		for _, e := range events {
			if e.Kind == settingapi.ActivityReviewDecided {
				seen[observed{slug, e.Payload["bundle"], e.Payload["run"], e.Payload["decision"]}] = true
			}
		}
	}
	for _, a := range decisions {
		if a.Run == nil || a.BundleID == "" || !phaseAcceptance(a.Decision) {
			continue
		}
		for _, slug := range owners[phaseRunKey{a.BundleID, a.BundleDigest, a.Run.RunID}] {
			k := observed{slug, a.BundleID, a.Run.RunID, a.Decision}
			if seen[k] {
				continue
			}
			seen[k] = true
			bySpec[slug] = append(bySpec[slug], ActivityEvent{Kind: settingapi.ActivityReviewDecided, EventID: a.AttestationID, OccurredAt: a.AttestedAt, Payload: map[string]string{"decision": a.Decision, "run": a.Run.RunID, "bundle": a.BundleID}})
		}
	}
}

// A sealed manifest attests the name used at the time, including after a
// transfer. Never collapse a qualified external name to a local slug.
func sealedMembershipManifest(project string, b ReviewBundle) *FederatedRoadmapManifest {
	m := b.Payload.FederatedManifest
	if m == nil || m.SchemaVersion != 1 || !m.Ready || len(m.Blockers) != 0 || len(m.Dependencies) > 256 || project == "" || m.Coordinator.Project != project {
		return nil
	}
	coordinator := m.Coordinator
	coordinator.Project = ""
	if coordinator.String() != b.Payload.Scope.Ref || (coordinator.Kind != "roadmap" && coordinator.Kind != "milestone") {
		return nil
	}
	unsigned := *m
	unsigned.Digest = ""
	if canonicalFederatedDigest(unsigned) != m.Digest {
		return nil
	}
	return m
}

// A manifest without a child chain can still prove qualified local ownership.
// A prerequisite, a foreign namesake or an unqualified Basis never suffices.
func sealedLocalOwnership(project string, b ReviewBundle, budget *int) []string {
	m := sealedMembershipManifest(project, b)
	if m == nil || len(m.Dependencies) > *budget {
		return nil
	}
	*budget -= len(m.Dependencies)
	var members []string
	seen := map[string]bool{}
	for _, d := range m.Dependencies {
		if d.Identity.Project != project || d.Identity.Kind != "spec" || d.Relationship != "ownership" && !slices.Contains(d.Relationships, "ownership") {
			continue
		}
		ref, err := ParseArtifactRef(d.Ref)
		if err != nil || ref != d.Identity || ref.String() != d.Ref || !isGitRevision(d.SourceRevision) || !isSHA256(d.SourceDigest) || seen[d.Ref] {
			return nil
		}
		seen[d.Ref] = true
		members = append(members, ref.Slug)
	}
	sort.Strings(members)
	return members
}

func sealedExternalParticipants(project string, b ReviewBundle) []ExternalParticipation {
	m := sealedMembershipManifest(project, b)
	if m == nil {
		return nil
	}
	seen := map[string]bool{}
	var members []ExternalParticipation
	for _, d := range m.Dependencies {
		if d.Relationship != "ownership" && !slices.Contains(d.Relationships, "ownership") {
			continue
		}
		if d.Identity.Project == project {
			continue
		}
		ref, err := ParseArtifactRef(d.Ref)
		if err != nil || ref.Kind != "spec" || ref.Project == "" || ref != d.Identity || ref.String() != d.Ref || !isGitRevision(d.SourceRevision) || !isSHA256(d.SourceDigest) || seen[d.Ref] {
			return nil
		}
		seen[d.Ref] = true
		members = append(members, ExternalParticipation{Member: d.Ref, Revision: d.SourceRevision, Scope: b.Payload.Scope.Ref, Bundle: b.BundleID})
	}
	return members
}

func externalPhaseRuns(runs []ReviewRun, external map[string][]ExternalParticipation) []ExternalParticipation {
	var result []ExternalParticipation
	seen := map[phaseRunKey]bool{}
	for _, r := range runs {
		k := phaseRunKey{r.BundleID, r.BundleDigest, r.RunID}
		if r.Status != ReviewRunCompleted || r.RunID == "" || seen[k] {
			continue
		}
		members := external[r.BundleID+"@"+r.BundleDigest]
		if len(members) == 0 || members[0].Scope != r.Scope {
			continue
		}
		seen[k] = true
		if len(members) > 100000-len(result) {
			return nil
		}
		for _, m := range members {
			m.Run = r.RunID
			result = append(result, m)
		}
	}
	return result
}

type PhaseWriter struct {
	root   string
	spec   func(string) (*Spec, error)
	record func(string, string, map[string]string, ...string) error
}

func PhaseWrites[S readInput](input S) PhaseWriter {
	s := projectRead(input)
	return PhaseWriter{root: s.Root, spec: Specs(s).Get, record: Activities(s.Root, s.Federation.ProjectID).RecordActivity}
}

type PhaseReader struct {
	root      string
	projectID string
	begin     func() phaseInventory
}

type phaseInventory struct {
	files       Files
	transcripts runTranscripts
	runs        ReviewRunReader
	bundle      func(string) (ReviewBundle, error)
	decisions   func(string) (ReviewAttestationsRead, error)
	start       func(string) (StartRecord, bool, error)
	visit       func(func(Spec) error) ([]Spec, error)
	members     func(ScopeRef) ([]Spec, error)
}

// Phases shares a single review inventory within each report.
func Phases[S readInput](input S) PhaseReader {
	s := projectRead(input)
	return PhaseReader{root: s.Root, projectID: s.Federation.ProjectID,
		begin: func() phaseInventory {
			v := WithReviewInventory(s)
			return phaseInventory{files: FilesOrNative(v.FS), transcripts: runTranscriptsFor(v), runs: ReviewRuns(v),
				bundle: Evidence(v).LoadReviewBundle, decisions: ReviewArchiveFor(v).ReadReviewAttestations,
				start: Starts(v).GetStartRecord, visit: Specs(v).Visit, members: closeoutMembersFor(v).reviewScopeSpecs}
		}}
}
