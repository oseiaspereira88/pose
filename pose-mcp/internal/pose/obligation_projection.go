package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// ObligationQuery filters the projection. Every field is optional; an empty
// Scope reads every non-terminal spec.
type ObligationQuery struct {
	Holder       string `json:"holder,omitempty"`
	Scope        string `json:"scope,omitempty"`
	Actor        string `json:"actor,omitempty"`
	Category     string `json:"category,omitempty"`
	Phase        string `json:"phase,omitempty"`
	Satisfaction string `json:"satisfaction,omitempty"`
}

// ObligationReport is one read of everything still owed (spec
// pose-obligation-projection). It is bound to a snapshot and says, per
// producer, whether that producer was read: an empty list with incomplete
// coverage is not "nothing is owed".
type ObligationReport struct {
	ReviewAssurance map[string]ReviewAssurance `json:"review_assurance,omitempty"`
	SchemaVersion   int                        `json:"schema_version"`
	Query           ObligationQuery            `json:"query"`
	Snapshot        ObligationSnapshot         `json:"snapshot"`
	Coverage        []ProducerCoverage         `json:"coverage"`
	Complete        bool                       `json:"complete"`
	Obligations     []Obligation               `json:"obligations"`
	Counts          map[string]int             `json:"counts"`
	Limitations     []string                   `json:"limitations,omitempty"`
	Durations       map[string]float64         `json:"producer_seconds,omitempty"`
	scopeSpecs      []Spec                     `json:"-"`
	producerState   map[string]*Coverage       `json:"-"`
}

// ObligationSnapshot says which state an answer describes. It reuses the
// digests the engine already computes; it is not a second policy.
type ObligationSnapshot struct {
	ReadView       *ReadViewMetadata        `json:"read_view,omitempty"`
	readViewProof  *governanceReadViewProof `json:"-"`
	readViewFiles  Files                    `json:"-"`
	Project        string                   `json:"project_id"`
	SourceRevision string                   `json:"source_revision"`
	WorktreeDirty  bool                     `json:"worktree_dirty"`
	PolicyDigest   string                   `json:"policy_digest"`
	ContractDigest string                   `json:"contract_digest"`
	// AuthorityContextRevision is the context_revision `pose context` returns
	// for this project: the authority binding the answer was computed under.
	AuthorityContextRevision string   `json:"authority_context_revision,omitempty"`
	IndexDigest              string   `json:"index_digest,omitempty"`
	GeneratedAt              string   `json:"generated_at"`
	Coherent                 bool     `json:"coherent"`
	Limitations              []string `json:"limitations,omitempty"`
	Digest                   string   `json:"digest"`
}

// ProducerCoverage is one producer's state for this read.
type ProducerCoverage struct {
	Producer string `json:"producer"`
	State    string `json:"state"`
	Detail   string `json:"detail,omitempty"`
	// NotUsed marks a producer the engine does not project yet for a source
	// this project does not have at all (no docs manifest, no adopted
	// release, ...): nothing can be owed there, so the read is not
	// incomplete because of it (spec pose-fresh-install-doctor-is-clean).
	NotUsed bool `json:"not_used,omitempty"`
}

// Coverage is the mutable form used while producers run.
type Coverage = ProducerCoverage

// Producer coverage states.
const (
	CoverageStateCurrent     = "current"
	CoverageStateStale       = "stale"
	CoverageStateUnavailable = "unavailable"
	CoverageStateUnsupported = "unsupported"
	// CoverageStateIncomplete: the producer ran and returned what it read, but
	// something it should have read was lost (an unreadable file, a record refused by
	// validation). Its list is not the whole of what is owed.
	CoverageStateIncomplete = "incomplete"
)

// Producers the projection integrates, and the ones it does not yet. The
// second list is part of every answer so absence is never silent.
var (
	obligationProducers        = []string{"readiness", "closeout", "review", "start", "followups", "action-requests", "assessments", "premises", "falsifiers", "docs-review", "capability-trigger", "release", "findings"}
	obligationProducersPending = map[string]string{}
)

// pendingSourceUsed reports whether this project has the source a pending
// producer would read. It only checks that the source exists: a project that
// has it keeps incomplete coverage until the producer is projected.
func pendingSourceUsed(files Files, root, producer string) bool {
	files = FilesOrNative(files)
	exists := func(rel string) bool {
		_, err := files.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		return err == nil
	}
	any := func(pattern string) bool {
		matches, _ := GlobIn(files, filepath.Join(root, filepath.FromSlash(pattern)))
		return len(matches) > 0
	}
	switch producer {
	case "release":
		policy, err := LoadReleasePolicyIn(files, root)
		return err == nil && policy.AdoptedAt != "" || any(".pose/releases/*")
	case "docs-review":
		return exists(InstanceRel(root, "docs.json"))
	case "capability-trigger":
		return exists(InstanceRel(root, "capabilities/assessment.md"))
	case "findings":
		return any(".pose/reviews/*.md") || any(".pose/investigations/*")
	}
	return true
}

// Only queries request timing and a handoff. Transition gates use the zero value.
type actionObservation struct {
	holder string
	at     time.Time
}

// The producer seam also permits coverage fault injection in contract tests.
var actionRequestObligationSource func(Store, string, []Spec, bool, *Coverage, actionObservation) ([]Obligation, error)

// A delegated fulfillment can consult governance, which reads this same
// source. Bind the producer after package variables have been initialized.
func init() {
	actionRequestObligationSource = projectActionObligations
}

func projectActionObligations(s Store, project string, specs []Spec, global bool, coverage *Coverage, observation actionObservation) ([]Obligation, error) {
	return actionProjectionFor(s).scopedActionObligations(project, specs, global, coverage, observation)
}

const ObligationReportSchemaVersion = 1

// ProjectObligations aggregates obligations read-only. It changes no file.
func (s ObligationReader) ProjectObligations(q ObligationQuery) (ObligationReport, error) {
	if q.Holder != "" && (!validReviewPrincipal(q.Holder) || strings.ContainsAny(q.Holder, "* \t") || q.Actor != "") {
		return ObligationReport{}, fmt.Errorf("holder requires one concrete principal and excludes actor")
	}
	return s.projectObligationsAttempt(q, 0)
}

func (s ObligationReader) projectObligationsAttempt(q ObligationQuery, attempt int) (ObligationReport, error) {
	base, view := s.begin()
	s = base.projection(view)
	report := ObligationReport{SchemaVersion: ObligationReportSchemaVersion, Query: q, Counts: map[string]int{}, Durations: map[string]float64{}, producerState: map[string]*Coverage{}}
	for _, producer := range obligationProducers {
		report.producerState[producer] = &Coverage{Producer: producer, State: CoverageStateCurrent}
	}
	report.Snapshot = s.CurrentObligationSnapshot()
	project := report.Snapshot.Project
	indexGeneration := "legacy"
	if s.indexPin != nil {
		switch s.indexPin.Status {
		case IndexGenerationCurrent:
			indexGeneration = s.indexPin.Descriptor.GenerationID
		case IndexGenerationUnavailable:
			indexGeneration = "unknown"
			view.markUnknown("projection", "index generation could not be pinned: "+s.indexPin.Reason)
		}
	}

	var catalogue SourceCoverage
	specs, err := s.obligationScopeSpecs(q.Scope, &catalogue)
	if err != nil {
		audit := view.audit()
		readView, proof := view.metadata(project, report.Snapshot.SourceRevision, indexGeneration, audit)
		readView.Scope = q.Scope
		report.Snapshot.ReadView = &readView
		report.Snapshot.readViewProof = proof
		report.Snapshot.readViewFiles = view.base
		report.Snapshot.Digest = snapshotDigest(report.Snapshot)
		return report, err
	}
	report.scopeSpecs = specs
	if !catalogue.Complete() {
		detail := catalogue.Describe("")
		for _, name := range []string{"readiness", "closeout", "start", "assessments", "premises", "falsifiers", "findings", "action-requests"} {
			markCoverageIncomplete(report.producerState[name], detail)
		}
		// Follow-ups have their own path-scoped coverage. A loss attributed to
		// a different spec must not hide a readable answer about this one.
		for _, loss := range catalogue.Losses {
			if loss.Scope == "" || q.Scope == "" || q.Scope == "spec:"+loss.Scope {
				markCoverageIncomplete(report.producerState["followups"], loss.Detail)
			}
		}
	}

	// Producers run side by side; each writes only its own result slot and
	// its own coverage entry, and results are joined in a fixed order.
	type produced struct {
		items    []Obligation
		err      error
		duration float64
	}
	assurance := map[string]ReviewAssurance{}
	producers := []struct {
		name string
		fn   func(Store) ([]Obligation, error)
	}{
		{"readiness", func(store Store) ([]Obligation, error) {
			return readinessObligations(store.Root, FilesOrNative(store.FS), store.Federation.Resolver, ReadinessFor(store).SpecReadinessWithResolver, project, specs)
		}},
		{"closeout", func(store Store) ([]Obligation, error) {
			// Share the bounded review catalogue without opening another Git
			// view. Only the projection owner may audit the underlying snapshot.
			v := &reviewOperationView{checkout: &checkoutObservation{}, root: filepath.Clean(store.Root), files: FilesOrNative(store.FS), project: store.Federation.ProjectID, resolver: store.Federation.Resolver, maxRecords: catalogueRecords, maxInputBytes: catalogueInput, maxRetainedText: catalogueMetadata}
			var items []Obligation
			var err error
			auditErr := withReviewOperationView(store, v, func(shared Store) {
				// Both checks read through this producer's audited view. Join
				// before validation, and preserve spec-first result order.
				var reached []Obligation
				var milestoneErr error
				milestoneCoverage := *report.producerState["closeout"]
				var checks sync.WaitGroup
				checks.Go(func() {
					withDoctorCloseoutMemo(shared, func(query Store) {
						reached, milestoneErr = ObligationsFor(query).milestoneReachedObligations(project, q.Scope, &milestoneCoverage)
					})
				})
				items, err = closeoutProjectionFor(shared).closeoutObligations(project, specs, report.producerState, assurance)
				checks.Wait()
				if err == nil {
					*report.producerState["closeout"] = milestoneCoverage
					items, err = append(items, reached...), milestoneErr
				}
			})
			return items, errors.Join(err, auditErr)
		}},
		{"start", func(store Store) ([]Obligation, error) {
			return startObligationItems(ReviewSettingsFor(store.Root, store.FS).AtomicStartAdopted, Starts(store).GetStartStatus, project, specs, report.producerState["start"])
		}},
		{"followups", func(store Store) ([]Obligation, error) {
			return followupObligations(store.Root, FilesOrNative(store.FS), Followups(store).ReadFollowupCandidates, project, specs, q.Scope, report.producerState["followups"])
		}},
		{"assessments", func(store Store) ([]Obligation, error) {
			return assessmentObligations(store.Root, FilesOrNative(store.FS), Assessments(store).ComponentAssessmentFreshness, project, specs), nil
		}},
		{"premises", obligationFiles(func(root string, files Files) ([]Obligation, error) {
			return premiseObligations(root, FilesOrNative(files), project, specs)
		})},
		{"falsifiers", func(store Store) ([]Obligation, error) {
			return falsifierObligations(FilesOrNative(store.FS), DeliveryFor(store).GetDeliveryIntegrity, project, specs)
		}},
		{"docs-review", func(store Store) ([]Obligation, error) {
			return docsProjectionFor(store).docsReviewObligations(project)
		}},
		{"capability-trigger", func(store Store) ([]Obligation, error) {
			return capabilityTriggerObligations(Capabilities(store), project)
		}},
		{"release", func(store Store) ([]Obligation, error) {
			return releaseQueueObligations(ReleaseHistory(store).GetReleaseStatus, project)
		}},
		{"findings", obligationFiles(func(root string, files Files) ([]Obligation, error) {
			return findingObligations(ReviewRecordsFor(root, files).ReadReviewAttempts, project, engineEffects().Now(), report.producerState["findings"], q.Scope, specs)
		})},
		{"action-requests", func(store Store) ([]Obligation, error) {
			if actionRequestObligationSource == nil {
				cov := report.producerState["action-requests"]
				cov.State, cov.Detail = CoverageStateUnsupported, "action requests are not available in this engine"
				return nil, nil
			}
			observedAt, _ := time.Parse(time.RFC3339, report.Snapshot.GeneratedAt)
			return actionRequestObligationSource(store, project, specs, q.Scope == "", report.producerState["action-requests"], actionObservation{holder: q.Holder, at: observedAt})
		}},
	}
	producerStores := make([]Store, len(producers))
	for i, producer := range producers {
		producerStores[i] = s.producer(view, producer.name)
		// Bind each federated catalogue to this producer and its audited read view.
		producerStores[i].Federation = producerStores[i].Federation.withSpecSnapshots()
	}
	results := make([]produced, len(producers))
	var wg sync.WaitGroup
	for i := range producers {
		wg.Add(1)
		go func(i int, store Store) {
			defer wg.Done()
			started := engineEffects().Now()
			items, err := producers[i].fn(store)
			results[i] = produced{items: items, err: err, duration: time.Since(started).Seconds()}
		}(i, producerStores[i])
	}
	wg.Wait()
	if len(assurance) > 0 {
		report.ReviewAssurance = assurance
	}
	pendingUsed := make(map[string]bool, len(obligationProducersPending))
	for producer := range obligationProducersPending {
		pendingUsed[producer] = pendingSourceUsed(s.files, s.root, producer)
	}
	finalSnapshot := s.CurrentObligationSnapshot()
	snapshotChanged := snapshotDigest(finalSnapshot) != snapshotDigest(report.Snapshot)
	if snapshotChanged {
		view.markUnknown("projection", "source snapshot binding changed during the read")
	}
	audit := view.audit()
	if (len(audit.ChangedPaths) > 0 || snapshotChanged) && attempt == 0 {
		return base.projectObligationsAttempt(q, 1)
	}
	changed := snapshotChanged || len(audit.ChangedPaths) > 0 || len(audit.ChangedProducers) > 0
	if changed {
		report.Snapshot.Coherent = false
		if snapshotChanged {
			report.Snapshot.Limitations = append(report.Snapshot.Limitations, "source snapshot bindings changed while obligations were projected")
		} else {
			report.Snapshot.Limitations = append(report.Snapshot.Limitations, "observed inputs changed while obligations were projected")
		}
	}
	for producer, reasons := range audit.UnknownProducers {
		detail := "read view could not prove this producer's input closure: " + strings.Join(reasons, "; ")
		if producer == "projection" {
			for _, reason := range reasons {
				if !governanceReadViewProjectionReasonAffectsCoverage(reason) {
					continue
				}
				for _, cov := range report.producerState {
					markCoverageIncomplete(cov, detail)
				}
				break
			}
			continue
		}
		if cov := report.producerState[producer]; cov != nil {
			markCoverageIncomplete(cov, detail)
		}
	}
	for producer := range audit.ChangedProducers {
		if cov := report.producerState[producer]; cov != nil {
			markCoverageIncomplete(cov, "input closure changed during the operation and the single retry did not stabilize")
		} else {
			for _, cov := range report.producerState {
				markCoverageIncomplete(cov, "shared projection inputs changed during the operation and the single retry did not stabilize")
			}
		}
	}
	if changed && len(audit.ChangedProducers) == 0 {
		for _, cov := range report.producerState {
			markCoverageIncomplete(cov, "input closure changed but could not be localized to a producer")
		}
	}
	readView, proof := view.metadata(project, report.Snapshot.SourceRevision, indexGeneration, audit)
	readView.Scope = q.Scope
	report.Snapshot.ReadView = &readView
	report.Snapshot.readViewProof = proof
	report.Snapshot.readViewFiles = view.base
	report.Snapshot.Digest = snapshotDigest(report.Snapshot)
	report.Limitations = append(report.Limitations, readView.Limitations...)
	var all []Obligation
	for i, producer := range producers {
		report.Durations[producer.name] = results[i].duration
		if results[i].err != nil {
			cov := report.producerState[producer.name]
			cov.State, cov.Detail = CoverageStateUnavailable, results[i].err.Error()
			continue
		}
		for _, o := range results[i].items {
			// Where the element came from is known by the slot that produced it, not by
			// a field the producer filled in: an element refused because that field is
			// empty must still be a loss of its producer.
			o.producerSlot = producer.name
			all = append(all, o)
		}
	}

	all = correlateObligations(all)
	for _, o := range all {
		if err := ValidateObligation(o); err != nil {
			report.Limitations = append(report.Limitations, "dropped an invalid projected obligation: "+err.Error())
			// A dropped element is a loss of its producer: the set it returned is not the
			// set it found, so the read is not complete and the producer says why.
			slot := o.producerSlot
			if slot == "" {
				slot = o.Source.Producer
			}
			if cov := report.producerState[slot]; cov != nil {
				markCoverageIncomplete(cov, "dropped an invalid projected obligation: "+err.Error())
			}
			continue
		}
		if !q.matches(o) {
			continue
		}
		report.Obligations = append(report.Obligations, o)
		report.Counts[o.Category]++
	}
	sort.Slice(report.Obligations, func(i, j int) bool { return report.Obligations[i].ID < report.Obligations[j].ID })
	if report.Obligations == nil {
		report.Obligations = []Obligation{}
	}

	report.Complete = report.Snapshot.Coherent
	for _, producer := range obligationProducers {
		cov := *report.producerState[producer]
		report.Coverage = append(report.Coverage, cov)
		if cov.State != CoverageStateCurrent {
			report.Complete = false
		}
	}
	pending := make([]string, 0, len(obligationProducersPending))
	for producer := range obligationProducersPending {
		pending = append(pending, producer)
	}
	sort.Strings(pending)
	for _, producer := range pending {
		report.Coverage = append(report.Coverage, ProducerCoverage{Producer: producer, State: CoverageStateUnsupported, Detail: obligationProducersPending[producer], NotUsed: !pendingUsed[producer]})
	}
	report.Limitations = append(report.Limitations, report.Snapshot.Limitations...)
	return report, nil
}

func (q ObligationQuery) matches(o Obligation) bool {
	if q.Category != "" && o.Category != q.Category {
		return false
	}
	if q.Satisfaction != "" && o.Satisfaction != q.Satisfaction {
		return false
	}
	if q.Phase != "" {
		found := false
		for _, effect := range o.Effects {
			found = found || effect.Phase == q.Phase
		}
		if !found {
			return false
		}
	}
	if q.Actor != "" && o.Recipient.Principal != q.Actor && o.Recipient.Role != q.Actor && !(q.Actor == "unassigned" && o.Recipient.Unassigned) {
		return false
	}
	return true
}

// obligationScopeSpecs resolves the specs a scope covers. A milestone or
// roadmap expands to its local members.
func (s ObligationReader) obligationScopeSpecs(scope string, catalogue *SourceCoverage) ([]Spec, error) {
	specs, err := s.discover(catalogue)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		out := []Spec{}
		for _, sp := range specs {
			if !terminalStatuses[sp.Status] {
				out = append(out, sp)
			}
		}
		return out, nil
	}
	ref, err := ParseScopeRef(scope)
	if err != nil {
		return nil, err
	}
	members := map[string]bool{}
	switch ref.Kind {
	case "spec":
		members[ref.Slug] = true
	case "milestone", "roadmap":
		slug := ref.Slug
		if ref.Kind == "milestone" {
			slug = ref.Roadmap
		}
		rm, err := s.roadmap(slug)
		if err != nil {
			return nil, err
		}
		found := ref.Kind == "roadmap"
		for _, milestone := range rm.Milestones {
			if ref.Kind == "milestone" && milestone.ID != ref.Milestone {
				continue
			}
			found = true
			for _, member := range milestone.Specs {
				if local, external := s.members.canonicalMember(member); !external {
					members[local] = true
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("pose: milestone %q not found", ref.Milestone)
		}
	}
	out := []Spec{}
	for _, sp := range specs {
		if members[sp.Slug] {
			out = append(out, sp)
		}
	}
	if ref.Kind == "spec" && len(out) == 0 {
		if !catalogue.Complete() {
			return nil, fmt.Errorf("pose: catalogue-incomplete: cannot resolve spec %q: %s", ref.Slug, catalogue.Describe(""))
		}
		return nil, fmt.Errorf("pose: spec %q not found", ref.Slug)
	}
	return out, nil
}

func specNode(project, slug string) NodeRef {
	return QualifyNodeRef(project, ArtifactRef{Kind: "spec", Slug: slug}, "", "")
}

func newObligation(project, producer string, source NodeRef, rule, discriminator string) Obligation {
	return Obligation{
		SchemaVersion: ObligationSchemaVersion,
		ID:            ObligationID(project, producer, source, rule, discriminator),
		Project:       project,
		Source:        ObligationSource{Producer: producer, Ref: source, Detail: discriminator},
		Rule:          rule,
		Recipient:     ObligationActor{Unassigned: true},
		Targets:       []NodeRef{source},
		Satisfaction:  SatisfactionPending,
		Knowledge:     KnowledgeKnown,
		Observation:   ObligationObservation{Freshness: FreshnessCurrent, Coverage: CoverageComplete},
	}
}

// readinessObligations projects unmet prerequisites. They restrict start and
// execution of the whole spec: depends_on is a spec-level precondition.
func readinessObligations(projectRoot string, sourceFS Files, federated *ArtifactResolver, readinessOf func(string, string, ArtifactResolver) (*Readiness, error), project string, specs []Spec) ([]Obligation, error) {
	var resolver ArtifactResolver
	if federated != nil {
		resolver = *federated
	} else {
		var err error
		resolver, _, err = EnvironmentArtifactResolverIn(sourceFS, projectRoot, "")
		if err != nil {
			return nil, err
		}
	}
	resolver = resolver.WithSpecSnapshots()
	return projectEach(specs, func(sp Spec) ([]Obligation, error) {
		if terminalStatuses[sp.Status] {
			return nil, nil
		}
		var out []Obligation
		readiness, err := readinessOf(sp.Slug, project, resolver)
		if err != nil {
			return nil, err
		}
		source := specNode(project, sp.Slug)
		for _, waiting := range readiness.WaitingOn {
			o := newObligation(project, "readiness", source, "depends_on", waiting.Ref)
			o.Category = ObligationDependency
			o.ReasonCode = firstNonempty(waiting.Code, "dependency-unresolved")
			o.Condition = DiagnosticCatalog[o.ReasonCode].Condition
			o.Effects = []ObligationEffect{{Phase: PhaseStart, Mode: EffectBlock}, {Phase: PhaseExecution, Mode: EffectBlock}}
			o.Waiting = WaitingArtifact
			if o.ReasonCode == "dor-acceptance-criteria-missing" {
				o.Rule = "definition-of-ready"
				o.Waiting = WaitingExecution
				o.Effects = []ObligationEffect{{Phase: PhaseStart, Mode: EffectBlock}}
			}
			if o.ReasonCode == "dependency-unresolved" && waiting.Detail != "" {
				// The engine could not observe the reference at all.
				o.Knowledge = KnowledgeUnknown
				o.Waiting = WaitingUnknownDep
			}
			o.Message = sp.Slug + " waits on " + waiting.Ref + ": " + waiting.Reason
			out = append(out, o)
		}
		if readiness.Cause == ReadinessCauseUnknown {
			o := newObligation(project, "readiness", source, "lifecycle", "blocked")
			o.Category = ObligationReconciliation
			o.ReasonCode = "blocked-cause-unknown"
			o.Condition = DiagnosticCatalog[o.ReasonCode].Condition
			o.Effects = []ObligationEffect{{Phase: PhaseStart, Mode: EffectBlock}, {Phase: PhaseExecution, Mode: EffectBlock}}
			o.Waiting = WaitingUnknownDep
			o.Message = sp.Slug + " is blocked and no recorded cause explains it"
			out = append(out, o)
		}
		return out, nil
	})
}

// projectEach runs fn per source on a bounded pool and returns the results in
// source order, so the projection stays deterministic while producers that
// spawn Git or parse the project in turn run side by side.
func projectEach[T any](sources []T, fn func(T) ([]Obligation, error)) ([]Obligation, error) {
	results := make([][]Obligation, len(sources))
	errs := make([]error, len(sources))
	workers := runtime.GOMAXPROCS(0)
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i], errs[i] = fn(sources[i])
			}
		}()
	}
	for i := range sources {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var out []Obligation
	for i := range sources {
		if errs[i] != nil {
			return nil, errs[i]
		}
		out = append(out, results[i]...)
	}
	return out, nil
}

// closeoutObligations projects what stands between an in-progress spec and a
// terminal closeout, and the judgment its current bundle still owes. Draft
// specs owe nothing at closeout yet.
func (s closeoutProjection) closeoutObligations(project string, specs []Spec, coverage map[string]*Coverage, assurance ...map[string]ReviewAssurance) ([]Obligation, error) {
	review := coverage["review"]
	var reviewMu sync.Mutex
	return projectEach(specs, func(sp Spec) ([]Obligation, error) {
		if sp.Status != "in-progress" {
			return nil, nil
		}
		var out []Obligation
		ref := "spec:" + sp.Slug
		state, err := s.getCloseoutState(ref)
		if err != nil {
			return nil, err
		}
		if len(assurance) > 0 && state.Review.Assurance != nil {
			policy, _, policyErr := loadReviewPolicy(s.root, s.files)
			if state.Review.Assurance.RunReference != nil || policyErr == nil && policy.DelegatedReview {
				reviewMu.Lock()
				assurance[0][ref] = *state.Review.Assurance
				reviewMu.Unlock()
			}
		}
		source := specNode(project, sp.Slug)
		for _, d := range state.Diagnostics {
			var o Obligation
			switch d.Code {
			case "lifecycle-not-done":
				// The closeout transition itself, not an obligation on it.
				continue
			case "review-not-approved":
				o = newObligation(project, "closeout", source, "review-policy", d.Code)
				o.Category = ObligationJudgment
				o.Recipient = ObligationActor{Role: "reviewer"}
				o.Waiting = WaitingActor
			case "child-scope-open", "external-member-unaccepted":
				o = newObligation(project, "closeout", source, "closeout", d.Code+":"+strings.Join(d.Refs, ","))
				o.Category = ObligationDependency
				o.Waiting = WaitingArtifact
			case "review-blocker", "federated-acceptance-blocker":
				// An opaque text blocker has no identity but its text.
				o = newObligation(project, "closeout", source, "closeout", d.Code+":"+d.Message)
				o.Category = ObligationReconciliation
				o.Targets = nil
				o.Observation.Coverage = CoverageLegacyOpaque
				o.Observation.Limitations = []string{"reported as text by the producer; actor, target and unblock condition are not known"}
				o.Waiting = WaitingUnknownDep
			default:
				continue
			}
			o.ReasonCode = d.Code
			o.Condition = firstNonempty(d.Condition, DiagnosticCatalog[d.Code].Condition)
			o.Effects = []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}}
			o.Message = sp.Slug + ": " + d.Message
			out = append(out, o)
		}
		// Judgment the current sealed bundle still owes: one obligation per
		// criterion, so a reviewer sees which conclusion is missing.
		if state.Review.BundleID != "" && state.Review.AttestationID == "" {
			prepared, prepErr := s.prepareReviewAttestation(state.Review.BundleID, "agent:obligation-projection", engineEffects().Now())
			if prepErr != nil {
				reviewMu.Lock()
				review.State, review.Detail = CoverageStateUnavailable, "pending judgment of "+state.Review.BundleID+" could not be read: "+prepErr.Error()
				reviewMu.Unlock()
				return out, nil
			}
			for _, p := range prepared.Pending {
				node := QualifyNodeRef(project, ArtifactRef{Kind: "spec", Slug: sp.Slug}, "criterion", p.Criterion)
				o := newObligation(project, "review", node, "review-plan", state.Review.BundleID)
				o.Category = ObligationJudgment
				o.ReasonCode = firstNonempty(p.Code, "judgment-unanswered")
				o.Condition = firstNonempty(p.Condition, DiagnosticCatalog["judgment-unanswered"].Condition)
				o.Recipient = ObligationActor{Role: "reviewer"}
				o.Effects = []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}}
				o.Waiting = WaitingActor
				o.Message = sp.Slug + ": criterion " + p.Criterion + " needs a reviewer's conclusion (" + p.Reason + ")"
				out = append(out, o)
			}
		}
		return out, nil
	})
}

// milestoneReachedObligations projects the milestones that can be closed. The
// rule restricts nothing: a reached milestone waits for an operator to close it,
// and the roadmap's own close refuses it anyway. What cannot be read leaves the
// producer's coverage incomplete and never reads as reached.
func (s ObligationReader) milestoneReachedObligations(project, scope string, coverage *Coverage) ([]Obligation, error) {
	lost := func(err error) ([]Obligation, error) {
		markCoverageIncomplete(coverage, "reached milestones could not be read: "+err.Error())
		return nil, nil
	}
	spec, within := "", scope
	if ref, err := ParseScopeRef(scope); scope != "" && err == nil && ref.Kind == "spec" {
		spec, within = ref.Slug, ""
	}
	candidates, err := s.milestones(spec, within)
	if err != nil {
		return lost(err)
	}
	recorded, refused, err := s.history.milestonesWithRecordedApproval(append(candidates, soleMemberRefs(s.members.soleMemberOf, candidates)...))
	if err != nil {
		return lost(err)
	}
	policy, _, err := loadReviewPolicy(s.root, s.files)
	if err != nil {
		return lost(err)
	}
	// Workers return losses to the coordinator so only the first failure
	// in candidate order controls coverage, even if another finishes first.
	type milestoneLoss struct{ error }
	out, err := projectEach(candidates, func(ref string) ([]Obligation, error) {
		parsed, err := ParseScopeRef(ref)
		if err != nil {
			return nil, err
		}
		required, err := s.members.reviewRequiredForScope(parsed, policy)
		if err != nil {
			return nil, milestoneLoss{err}
		}
		if policy.CloseoutReviewAdopted() {
			// Under an adopted closeout review policy a reached milestone is
			// closed only by its explicit close, which publishes a receipt,
			// approved review or not (spec pose-closeout-review-policy-by-cost-benefit).
			closed, err := s.closed(ref)
			if err != nil {
				return nil, milestoneLoss{err}
			}
			if closed {
				return nil, nil
			}
		} else {
			member, sole := s.members.soleMemberOf(parsed)
			owed := !recorded[ref] && !(sole && recorded["spec:"+member]) && s.unreviewed(parsed) == ""
			if !required || !owed && !refused[ref] {
				return nil, nil
			}
		}
		source := QualifyNodeRef(project, ArtifactRef{Kind: "milestone", Slug: parsed.Roadmap, Milestone: parsed.Milestone}, "", "")
		o := newObligation(project, "closeout", source, "milestone-reached", ref)
		o.Category = ObligationReconciliation
		o.ReasonCode = "milestone-reached"
		o.Condition = DiagnosticCatalog["milestone-reached"].Condition
		o.Effects = []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectAdvisory}}
		o.Waiting = WaitingActor
		o.Message = ref + " is reached: pose close " + ref
		return []Obligation{o}, nil
	})
	if loss, ok := err.(milestoneLoss); ok {
		return lost(loss.error)
	}
	return out, err
}

// soleMemberRefs names the specs of the milestones among refs that have one member.
func soleMemberRefs(soleMember func(ScopeRef) (string, bool), refs []string) []string {
	out := []string{}
	for _, ref := range refs {
		parsed, err := ParseScopeRef(ref)
		if err != nil {
			continue
		}
		if member, ok := soleMember(parsed); ok {
			out = append(out, "spec:"+member)
		}
	}
	return out
}

// startObligationItems projects start reconciliation needs, which exist only
// when atomic start is adopted.
func startObligationItems(adoption func() (bool, error), statusOf func(string) (StartStatus, error), project string, specs []Spec, coverage *Coverage) ([]Obligation, error) {
	adopted, err := adoption()
	if err != nil {
		return nil, err
	}
	if !adopted {
		coverage.State, coverage.Detail = CoverageStateUnsupported, "atomic start is not adopted, so no start record is reconciled"
		return nil, nil
	}
	var out []Obligation
	for _, sp := range specs {
		if sp.Status == "draft" {
			continue
		}
		status, err := statusOf(sp.Slug)
		if err != nil {
			return nil, err
		}
		for _, need := range status.Reconciliation {
			o := newObligation(project, "start", specNode(project, sp.Slug), "atomic-start", need)
			o.Category = ObligationReconciliation
			o.ReasonCode = "start-reconciliation"
			o.Condition = "the start record and the spec agree again, or the start is cancelled explicitly"
			o.Effects = []ObligationEffect{{Phase: PhaseCloseout, Mode: EffectBlock}}
			o.Waiting = WaitingExecution
			o.Message = sp.Slug + ": " + need
			out = append(out, o)
		}
	}
	return out, nil
}

// Follow-up effects are advisory and local to execution. The preview and
// obligation producer use the same decision for the same parsed item.
func (f SpecFollowup) residualEffects() []ObligationEffect {
	if !f.Unresolved() && (f.Route == nil || (!f.Route.Candidate && f.Dimensions.Requirement == "")) {
		return nil
	}
	return []ObligationEffect{{Phase: PhaseExecution, Mode: EffectAdvisory}}
}

// followupObligations projects open follow-ups as residual debt: advisory,
// never a delivery gate by default. Done specs keep their debt visible.
func followupObligations(projectRoot string, sourceFS Files, readCandidates func(string) (FollowupCandidatesResult, error), project string, specs []Spec, scope string, coverage *Coverage) ([]Obligation, error) {
	inScope := map[string]bool{}
	for _, sp := range specs {
		inScope[sp.Slug] = true
	}
	candidates := map[string]FollowupCandidate{}
	if result, err := readCandidates(""); err == nil {
		for _, c := range result.Candidates {
			candidates[fmt.Sprintf("%s#%d", c.Spec, c.Ordinal)] = c
		}
	}
	read := ReadSpecFollowupsIn(sourceFS, projectRoot)
	// A spec this read could not open may hold follow-ups: an answer about its scope,
	// or about the whole project, does not claim there are none. A loss attributed to
	// another spec does not touch an answer about this one.
	losses := []SourceLoss{}
	for _, loss := range read.Coverage.Losses {
		if scope == "" || loss.Scope == "" || inScope[loss.Scope] {
			losses = append(losses, loss)
		}
	}
	if len(losses) > 0 && coverage != nil {
		markCoverageIncomplete(coverage, (SourceCoverage{Losses: losses}).Describe(""))
	}
	var out []Obligation
	for _, item := range read.Items {
		effects := item.residualEffects()
		if len(effects) == 0 {
			continue
		}
		if scope != "" && !inScope[item.Spec] {
			continue
		}
		key, disc := fmt.Sprintf("f%d", item.Ordinal), normalizeObligationText(item.Text)
		if item.TrackedID != "" {
			_, local, _ := strings.Cut(item.TrackedID, "#")
			key, disc = "tracked-"+local, item.TrackedID
		}
		node := QualifyNodeRef(project, ArtifactRef{Kind: "spec", Slug: item.Spec}, "followup", key)
		o := newObligation(project, "followups", node, "followup-ownership", disc)
		o.Category = ObligationResidualDebt
		o.ReasonCode = "followup-open"
		if item.RawDisposition == "" {
			// The legacy format: a bullet with no [disposition] still owes one, and the
			// backlog counts it. It is projected the same way, with its own reason.
			o.ReasonCode = "followup-undisposed"
		} else if item.DispositionErr != "" {
			o.ReasonCode = "followup-invalid-disposition"
		}
		o.Condition = "the follow-up receives a disposition in its spec"
		if item.Route != nil {
			o.ReasonCode = "followup-routing"
			o.Condition = "verify the recorded " + item.RawDisposition + " destination " + item.Target + " without changing the disposition"
			if !item.Route.Candidate {
				o.ReasonCode = "followup-routed-commitment"
				o.Condition = "verify the outstanding portion of " + item.Dimensions.Requirement + " at " + item.Target
			}
		}
		o.Effects = effects
		o.Waiting = WaitingNone
		o.Observation.Residual = &item.ResidualIdentity
		o.Observation.Dimensions = &item.Dimensions
		if item.IdentityLimit != "" {
			o.Observation.Limitations = []string{item.IdentityLimit}
		}
		// What the parser could not make of the bullet travels with it: the backlog shows
		// the same diagnostics, and neither rewrites the spec.
		if item.MetaErr != "" {
			o.Observation.Limitations = append(o.Observation.Limitations, "ownership metadata is malformed: "+item.MetaErr)
		}
		if item.DispositionErr != "" {
			o.Observation.Limitations = append(o.Observation.Limitations, item.DispositionErr)
		}
		if item.Owner != "" && item.Owner != "unowned" {
			o.Recipient = ObligationActor{Principal: item.Owner}
		}
		o.Message = item.Spec + ": " + item.Text
		if item.Route != nil && !item.Route.Candidate {
			o.Message += " [linked to " + item.Dimensions.Requirement + "]"
		} else if item.Route != nil {
			o.Message += " [reconciliation candidate: " + item.Route.Reason + "]"
			o.Observation.Limitations = append(o.Observation.Limitations, followupCandidateLimits)
		} else if c, ok := candidates[fmt.Sprintf("%s#%d", item.Spec, item.Ordinal)]; ok {
			// A reconciliation reason is shown, never acted on.
			o.Message += " [reconciliation candidate: " + strings.Join(c.Evidence, "; ") + "]"
			o.Observation.Limitations = append(o.Observation.Limitations, c.Limits)
		}
		out = append(out, o)
	}
	return out, nil
}

// markCoverageIncomplete records that a producer lost part of what it should have read.
// A producer that failed outright (unavailable) or is not supported keeps that state.
func markCoverageIncomplete(cov *Coverage, detail string) {
	if cov.State == CoverageStateCurrent {
		cov.State = CoverageStateIncomplete
	}
	if cov.State != CoverageStateIncomplete {
		return
	}
	if cov.Detail == "" {
		cov.Detail = detail
	} else if !strings.Contains(cov.Detail, detail) {
		cov.Detail += "; " + detail
	}
}

// Some operation-wide read-view limitations do not mean that a producer's
// filesystem inputs were unread. In particular, an engine build without a
// Git checkout cannot bind HEAD, but its bounded file observations can still
// be complete. Keep that distinction in coverage while ReadView freshness
// continues to disclose the missing binding.
func governanceReadViewProjectionReasonAffectsCoverage(reason string) bool {
	switch reason {
	case "engine version is unavailable",
		"source revision could not be read from Git",
		"source revision for the primary root is unavailable",
		"source revision binding is unavailable":
		return false
	default:
		return true
	}
}

// normalizeObligationText makes a follow-up's identity survive rewrapping.
func normalizeObligationText(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(text)), " ")
}

// correlateObligations merges obligations with the same logical id, keeping
// every distinct effect and naming the other producers.
func correlateObligations(items []Obligation) []Obligation {
	index := map[string]int{}
	var out []Obligation
	for _, o := range items {
		if at, seen := index[o.ID]; seen {
			merged := &out[at]
			if merged.Source.Producer != o.Source.Producer {
				merged.CorrelatedWith = uniqueSorted(append(merged.CorrelatedWith, o.Source.Producer))
			}
			for _, effect := range o.Effects {
				present := false
				for _, existing := range merged.Effects {
					present = present || (existing.Phase == effect.Phase && existing.Mode == effect.Mode)
				}
				if !present {
					merged.Effects = append(merged.Effects, effect)
				}
			}
			continue
		}
		index[o.ID] = len(out)
		out = append(out, o)
	}
	return out
}

// CurrentObligationSnapshot binds an answer to the repository state it read.
func (s ObligationReader) CurrentObligationSnapshot() ObligationSnapshot {
	snap := ObligationSnapshot{GeneratedAt: engineEffects().Now().UTC().Format(time.RFC3339), Coherent: true}
	resolver := ArtifactResolver{}
	project := strings.TrimSpace(s.project)
	var err error
	if s.resolver != nil {
		resolver = *s.resolver
		if project == "" {
			project = DefaultProjectIDIn(s.files, s.root)
		}
	} else {
		resolver, project, err = EnvironmentArtifactResolverIn(s.files, s.root, "")
	}
	if err == nil && project != "" {
		if ctx, ctxErr := ResolveAgentProjectContextIn(s.files, resolver, project, ""); ctxErr == nil {
			snap.AuthorityContextRevision = ctx.ContextRevision
		} else {
			snap.Limitations = append(snap.Limitations, "authority context unavailable: "+ctxErr.Error())
		}
	}
	if err != nil || project == "" {
		project = DefaultProjectIDIn(s.files, s.root)
		reason := "project identity fell back to the directory name"
		if err != nil {
			reason += " (" + err.Error() + ")"
		}
		snap.Limitations = append(snap.Limitations, reason)
	} else if !ProjectIdentityDeclaredIn(s.files, s.root) {
		// The resolver derives the id from the directory name without an
		// error; say so, because a checkout under another name reads (and
		// records references under) another project.
		snap.Limitations = append(snap.Limitations, "project identity fell back to the directory name; declare it in .pose/project.json")
	}
	snap.Project = project
	if head, err := captureGovernanceGit(s.files, s.root, "projection", "rev-parse", "--verify", "HEAD"); err == nil {
		snap.SourceRevision = strings.TrimSpace(string(head))
	} else {
		snap.SourceRevision = "unknown"
		snap.Coherent = false
		snap.Limitations = append(snap.Limitations, "no Git revision: the answer describes the working tree only")
	}
	status, statusErr := captureGovernanceGit(s.files, s.root, "projection", "status", "--porcelain", "--untracked-files=no", "--", ".pose")
	if statusErr != nil && snap.SourceRevision != "unknown" {
		// HEAD is readable and the status is not: the working tree is unknown, not clean.
		snap.Coherent = false
		snap.Limitations = append(snap.Limitations, "git status could not be read: whether governed files differ from the commit is unknown")
	}
	if statusErr == nil && len(strings.TrimSpace(string(status))) > 0 {
		snap.WorktreeDirty = true
		snap.Limitations = append(snap.Limitations, "governed files under .pose differ from "+shortRevision(snap.SourceRevision)+"; the answer describes the working tree, not the commit")
	}
	snap.PolicyDigest = directoryDigestIn(s.files, InstancePath(s.root, "policy"))
	if snap.PolicyDigest == directoryUnavailable {
		snap.Coherent = false
		snap.Limitations = append(snap.Limitations, "the policy could not be read whole: whether it changed is unknown")
	}
	snap.ContractDigest = projectContractDigest(s.files, s.root)
	if raw, _, err := s.readIndex("delivery-integrity.json"); err == nil {
		sum := sha256.Sum256(raw)
		snap.IndexDigest = "sha256:" + hex.EncodeToString(sum[:])
	} else if errors.Is(err, ErrIndexGenerationUnavailable) {
		// Bound as such: the answer no longer claims the index it was given.
		snap.IndexDigest = "unavailable"
		snap.Limitations = append(snap.Limitations, "the index set is unavailable: "+err.Error())
	}
	snap.Digest = snapshotDigest(snap)
	return snap
}

func snapshotDigest(snap ObligationSnapshot) string {
	parts := []string{snap.Project, snap.SourceRevision, fmt.Sprint(snap.WorktreeDirty), fmt.Sprint(snap.Coherent), snap.PolicyDigest, snap.ContractDigest, snap.AuthorityContextRevision, snap.IndexDigest}
	if snap.ReadView != nil {
		parts = append(parts, snap.ReadView.ID)
	}
	digest, _ := digestJSON(parts)
	return digest
}

// ObligationSnapshotChanges compares an advisory snapshot with the current
// repository state. A missing private read-view proof cannot certify current
// inputs, and an empty result is not authorization to write. Effectful callers
// must recompute under their governance write guard.
func (s ObligationReader) ObligationSnapshotChanges(snap ObligationSnapshot) []string {
	now := s.CurrentObligationSnapshot()
	currentFiles := s.currentFiles()
	var changed []string
	// A state that could not be read is not a state that did not change.
	// A baseline that was not read whole is not one to compare with: a later, coherent read is
	// a different answer, not a confirmation.
	if !snap.Coherent {
		changed = append(changed, "baseline")
	}
	if !now.Coherent {
		changed = append(changed, "coherence")
	}

	if now.Project != snap.Project {
		changed = append(changed, "project")
	}
	if now.SourceRevision != snap.SourceRevision {
		changed = append(changed, "source-revision")
	}
	if now.PolicyDigest != snap.PolicyDigest || now.PolicyDigest == directoryUnavailable {
		changed = append(changed, "policy")
	}
	if now.ContractDigest != snap.ContractDigest {
		changed = append(changed, "authority-contract")
	}
	if now.AuthorityContextRevision != snap.AuthorityContextRevision {
		changed = append(changed, "authority-context")
	}
	if now.IndexDigest != snap.IndexDigest {
		changed = append(changed, "delivery-index")
	}
	// A clean tree that became dirty (or the reverse) is a change of what the answer describes.
	if now.WorktreeDirty != snap.WorktreeDirty {
		changed = append(changed, "worktree")
	}
	if snap.ReadView != nil && (snap.ReadView.Freshness != ReadViewFreshnessCurrent || snap.readViewProof == nil || snap.readViewFiles == nil) {
		changed = append(changed, "read-view-unverified")
	} else if snap.ReadView != nil {
		for _, path := range snap.readViewProof.changes(currentFiles) {
			changed = append(changed, "read-view:"+path)
		}
	}
	return changed
}

func shortRevision(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

// Digests of a directory that has none to give: "absent" is a directory that is not
// there, "unavailable" one that could not be read whole. Neither is a hash, and the second
// is never equal to anything: a loss of reading is not an equal reading.
const (
	directoryAbsent      = "absent"
	directoryUnavailable = "unavailable"
)

// directoryDigest hashes the files below one directory, path and content, in path order.
// A link, a special file or a file that cannot be read makes the whole digest
// "unavailable": it would otherwise leave out exactly what it could not see.
func directoryDigestIn(files Files, dir string) string {
	info, err := files.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return directoryAbsent
	}
	if err != nil || !info.IsDir() {
		return directoryUnavailable
	}
	names := []string{}
	walkErr := WalkDirIn(files, dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case p == dir || d.IsDir():
			return nil
		case d.Type().IsRegular():
			rel, rerr := filepath.Rel(dir, p)
			names = append(names, filepath.ToSlash(rel))
			return rerr
		}
		return errors.New("not a regular file: " + p)
	})
	if walkErr != nil {
		return directoryUnavailable
	}
	contents := map[string][]byte{}
	for _, name := range names {
		raw, err := files.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return directoryUnavailable
		}
		contents[name] = raw
	}
	return digestDirectoryContents(contents)
}

func digestDirectoryContents(contents map[string][]byte) string {
	names := make([]string, 0, len(contents))
	for name := range contents {
		names = append(names, name)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		raw := contents[name]
		// Length-prefixed: a name and a content cannot be read as other names and contents.
		fmt.Fprintf(h, "%d:%s%d:", len(name), name, len(raw))
		h.Write(raw)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// directoryDigestReplacing is directoryDigestIn of dir with the regular file
// drop taken out and a file add holding raw put in, as the directory read
// before a conversion replaced one by the other.
func directoryDigestReplacing(files Files, dir, drop, add string, raw []byte) string {
	contents := map[string][]byte{}
	walkErr := WalkDirIn(files, dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case p == dir || d.IsDir():
			return nil
		case d.Type().IsRegular():
			rel, rerr := filepath.Rel(dir, p)
			if rerr != nil {
				return rerr
			}
			data, rerr := files.ReadFile(p)
			contents[filepath.ToSlash(rel)] = data
			return rerr
		}
		return errors.New("not a regular file: " + p)
	})
	if walkErr != nil {
		return directoryUnavailable
	}
	if _, ok := contents[drop]; !ok {
		return directoryUnavailable
	}
	if _, ok := contents[add]; ok {
		return directoryUnavailable
	}
	delete(contents, drop)
	contents[add] = raw
	return digestDirectoryContents(contents)
}

// directoryDigest reads the filesystem directly; directoryDigestIn reads the operation's files.
func directoryDigest(dir string) string {
	return directoryDigestIn(NativeFiles(), dir)
}

// directoryDigestKnown reports that digest is a hash of a directory that was read whole.
func directoryDigestKnown(digest string) bool { return strings.HasPrefix(digest, "sha256:") }

type closeoutProjection struct {
	getCloseoutState         func(ref string) (CloseoutState, error)
	prepareReviewAttestation func(bundleID, reviewer string, now time.Time) (ReviewAttestationPreparation, error)
	root                     string
	files                    Files
}

func closeoutProjectionFor(s Store) closeoutProjection {
	return closeoutProjection{
		getCloseoutState:         Closeouts(s).GetCloseoutState,
		prepareReviewAttestation: Attestations(s).PrepareReviewAttestation,
		root:                     s.Root,
		files:                    FilesOrNative(s.FS),
	}
}

// Keep file-only producers on their own audited view, without passing
// federation authority or the other producers' caches to the reader.
func obligationFiles(read func(string, Files) ([]Obligation, error)) func(Store) ([]Obligation, error) {
	return func(s Store) ([]Obligation, error) { return read(s.Root, s.FS) }
}
