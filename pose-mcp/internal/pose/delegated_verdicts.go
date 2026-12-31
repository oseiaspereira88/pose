package pose

// Destinations of delegated verdicts (spec
// pose-delegated-verdict-destinations).
//
// An adjudication run's verdict is recorded as an adjudication record of the
// adjudicated spec, under .pose/adjudications, which lint-spec reads (R1). A
// smoke run's observations are recorded as validation results of class
// smoke, one per delivery target it exercised, under .pose/results/smoke,
// which the surface check reads (R2). Both are written by the conclusion of
// the run, under the same checks, lock and refusals as a review conclusion
// (R3), and both are verified on read: the run's proof must verify and the
// record must be what the run's draft concludes.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// AdjudicationsDir holds one adjudication record per run (R1).
const AdjudicationsDir = ".pose/adjudications"

// SmokeResultsDir holds one smoke result document per run (R2).
const SmokeResultsDir = ".pose/results/smoke"

// SmokeEvidenceClass is the evidence class of a smoke observation.
const SmokeEvidenceClass = "smoke"

// AdjudicationDoesNotHoldCode is the closeout diagnostic of a question the
// current bundle's adjudication says does not hold.
const AdjudicationDoesNotHoldCode = "adjudication-does-not-hold"

// adjudicationBlockers are the questions of slug the current bundle's
// verified adjudications say do not hold.
func adjudicationBlockers(adjudicationsOf func(string) ([]VerifiedAdjudication, error), slug string) []string {
	adjudications, err := adjudicationsOf(slug)
	if err != nil {
		return []string{"the adjudications of " + slug + " cannot be read: " + err.Error()}
	}
	var out []string
	for _, a := range adjudications {
		if !a.Verified || !a.Current {
			continue
		}
		for _, q := range a.Record.Questions {
			if q.Verdict == AdjudicationDoesNotHold {
				out = append(out, q.ID+" does not hold, adjudicated by "+a.Record.RunID+": "+q.Rationale)
			}
		}
	}
	return out
}

// verdictIndependenceReason is why a run's assurance does not meet the
// independence its bundle's plan requires, or "": an adjudication or a smoke
// verdict meets the same bar as a review (review round 1, B01).
func verdictIndependenceReason(bundle ReviewBundle, assurance ReviewRunAssurance, run ReviewRun) string {
	runID := run.RunID
	switch bundle.Payload.Plan.Independence {
	case "mandatory-human":
		return "a machine-attested run cannot satisfy mandatory-human"
	case "different-actor":
		if !assurance.VendorDifference && !assurance.ModelDifference {
			return "the run's vendor and model both match the implementation"
		}
	}
	if assurance.Implementation.Execution != "" && assurance.Implementation.Execution == runID {
		return "the implementation and the run are the same execution"
	}
	return reviewerLevelShortfall(bundle, run, assurance)
}

// AdjudicationQuestion is one question an adjudication answers: a decision
// or a requirement the scope's spec records.
type AdjudicationQuestion struct {
	ID   string
	Text string
}

var (
	adjudicationDecisionHeading = regexp.MustCompile(`^###\s+Decision\s+(D[0-9]{1,4})\s*$`)
	adjudicationRequirementLine = regexp.MustCompile(`^-\s+(R[0-9]{1,4}):\s*(.*)$`)
)

// AdjudicationQuestions are the decisions and the requirements of the
// scope's spec, decisions first, each once.
func (s VerdictReader) AdjudicationQuestions(scope ReviewBundleScope) ([]AdjudicationQuestion, error) {
	if scope.Slug == "" {
		return nil, nil
	}
	spec, err := s.spec(scope.Slug)
	if err != nil {
		return nil, err
	}
	var decisions, requirements []AdjudicationQuestion
	seen := map[string]bool{}
	section := ""
	for _, raw := range strings.Split(strings.ReplaceAll(spec.Body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "## ") {
			section = strings.ToLower(line)
			continue
		}
		if m := adjudicationDecisionHeading.FindStringSubmatch(line); m != nil && strings.Contains(section, "decisions") && !seen[m[1]] {
			decisions = append(decisions, AdjudicationQuestion{ID: m[1], Text: "decision " + m[1] + " holds as recorded"})
			seen[m[1]] = true
		}
		if m := adjudicationRequirementLine.FindStringSubmatch(line); m != nil && strings.Contains(section, "requirements") && !seen[m[1]] {
			requirements = append(requirements, AdjudicationQuestion{ID: m[1], Text: strings.TrimSpace(m[2])})
			seen[m[1]] = true
		}
	}
	return append(decisions, requirements...), nil
}

// AdjudicationRecord is the verdict of an adjudication run on its scope's
// spec (R1).
type AdjudicationRecord struct {
	SchemaVersion int                   `json:"schema_version"`
	RunID         string                `json:"run_id"`
	ProofID       string                `json:"proof_id"`
	Issuer        string                `json:"issuer"`
	BundleID      string                `json:"bundle_id"`
	BundleDigest  string                `json:"bundle_digest"`
	Scope         string                `json:"scope"`
	Spec          string                `json:"spec"`
	Decision      string                `json:"decision"`
	Questions     []ReviewDraftQuestion `json:"questions"`
	RecordedAt    string                `json:"recorded_at"`
}

// SmokeObservation is the part of a smoke result document that says which
// run observed it and what it ran (R2).
type SmokeObservation struct {
	RunID    string               `json:"run_id"`
	ProofID  string               `json:"proof_id"`
	Issuer   string               `json:"issuer"`
	BundleID string               `json:"bundle_id"`
	Scope    string               `json:"scope"`
	Surfaces []ReviewDraftSurface `json:"surfaces"`
}

// smokeResultDocument is a validation result document — the format
// `pose validate` writes and the surface check reads — with the observation
// that produced it.
type smokeResultDocument struct {
	SchemaVersion   int                `json:"schema_version"`
	GeneratedAt     string             `json:"generated_at"`
	GitHead         string             `json:"git_head,omitempty"`
	ScopeProvenance map[string]string  `json:"scope_provenance,omitempty"`
	Checks          []smokeResultCheck `json:"checks"`
	Smoke           SmokeObservation   `json:"smoke"`
}

type smokeResultCheck struct {
	ID            string `json:"id"`
	Module        string `json:"module"`
	Name          string `json:"name"`
	Severity      string `json:"severity"`
	EvidenceClass string `json:"evidence_class"`
	Outcome       string `json:"outcome"`
	Target        string `json:"target"`
}

// verdictCoverageReasons are why a draft's typed verdict does not answer
// exactly what the run was asked: every question of an adjudication, every
// delivery target of a smoke run, nothing else.
func (s scopeEvidence) verdictCoverageReasons(run ReviewRun, bundle ReviewBundle, draft *ReviewDraft) []string {
	if draft == nil {
		return nil
	}
	var asked, answered []string
	switch run.Kind {
	case ReviewBriefKindAdjudication:
		questions, err := s.questions(bundle.Payload.Scope)
		if err != nil {
			return []string{"the adjudicated questions cannot be read: " + err.Error()}
		}
		for _, q := range questions {
			asked = append(asked, q.ID)
		}
		for _, q := range draft.Questions {
			answered = append(answered, q.ID)
		}
	case ReviewBriefKindSmoke:
		targets, err := smokeTargets(s.smokeScriptFor, bundle.Payload.Scope)
		if err != nil {
			return []string{"the delivery targets cannot be read: " + err.Error()}
		}
		for _, t := range targets {
			asked = append(asked, t.Ref)
		}
		for _, sf := range draft.Surfaces {
			answered = append(answered, sf.Ref)
		}
	default:
		return nil
	}
	if len(asked) == 0 {
		return []string{"the scope records nothing for a " + run.Kind + " run to answer"}
	}
	var reasons []string
	have := map[string]bool{}
	for _, id := range answered {
		have[id] = true
	}
	want := map[string]bool{}
	for _, id := range asked {
		want[id] = true
		if !have[id] {
			reasons = append(reasons, id+" is not answered")
		}
	}
	for _, id := range answered {
		if !want[id] {
			reasons = append(reasons, id+" was not asked")
		}
	}
	if len(reasons) > 0 {
		return []string{"the draft's verdict does not answer what the run was asked: " + strings.Join(reasons, "; ")}
	}
	return nil
}

func smokeTargets(readScript func(ReviewBundleScope) (smokeScript, error), scope ReviewBundleScope) ([]DeliveryTarget, error) {
	script, err := readScript(scope)
	return script.Surfaces, err
}

// adjudicationRecordFor is the record an adjudication run's draft concludes.
func adjudicationRecordFor(run ReviewRun, bundle ReviewBundle, draft ReviewDraft, proofID, issuer string, at time.Time) AdjudicationRecord {
	questions := append([]ReviewDraftQuestion(nil), draft.Questions...)
	sort.Slice(questions, func(i, j int) bool { return questions[i].ID < questions[j].ID })
	return AdjudicationRecord{SchemaVersion: 1, RunID: run.RunID, ProofID: proofID, Issuer: issuer, BundleID: bundle.BundleID, BundleDigest: bundle.BundleDigest,
		Scope: bundle.Payload.Scope.Ref, Spec: bundle.Payload.Scope.Slug, Decision: draft.Decision, Questions: questions, RecordedAt: at.UTC().Format(time.RFC3339Nano)}
}

// smokeDocumentFor is the result document a smoke run's draft concludes:
// one required check of class smoke per surface, passing when the surface
// was observed.
func smokeDocumentFor(run ReviewRun, bundle ReviewBundle, draft ReviewDraft, targets []DeliveryTarget, proofID, issuer, scoped string, at time.Time) smokeResultDocument {
	byRef := map[string]DeliveryTarget{}
	for _, t := range targets {
		byRef[t.Ref] = t
	}
	surfaces := append([]ReviewDraftSurface(nil), draft.Surfaces...)
	sort.Slice(surfaces, func(i, j int) bool { return surfaces[i].Ref < surfaces[j].Ref })
	doc := smokeResultDocument{SchemaVersion: DeliveryValidationResultSchema, GeneratedAt: at.UTC().Format(time.RFC3339Nano), GitHead: run.SealedCommit,
		Smoke: SmokeObservation{RunID: run.RunID, ProofID: proofID, Issuer: issuer, BundleID: bundle.BundleID, Scope: bundle.Payload.Scope.Ref, Surfaces: surfaces}}
	if scoped != "" {
		doc.ScopeProvenance = map[string]string{bundle.Payload.Scope.Slug: scoped}
	}
	for _, sf := range surfaces {
		outcome := "fail"
		if sf.Outcome == SmokeObserved {
			outcome = "pass"
		}
		target, ok := byRef[sf.Ref]
		if !ok {
			continue
		}
		doc.Checks = append(doc.Checks, smokeResultCheck{ID: "smoke-" + strings.TrimPrefix(run.RunID, "rrn-") + "-" + target.ID, Module: target.Module, Name: "delegated smoke of " + sf.Ref,
			Severity: "required", EvidenceClass: SmokeEvidenceClass, Outcome: outcome, Target: sf.Ref})
	}
	return doc
}

// recordDelegatedVerdict writes the verdict of an adjudication or a smoke
// run where its origin reads it, once, and returns where and the proof it
// names. A record an interrupted conclusion wrote is kept when it verifies as
// this run's verdict.
func (s verdictEvidence) recordDelegatedVerdict(run ReviewRun, bundle ReviewBundle, draft ReviewDraft, proofID, issuer string, now time.Time) (string, string, error) {
	var rel string
	var raw []byte
	switch run.Kind {
	case ReviewBriefKindAdjudication:
		// An adjudication is published under the spec's lifecycle lock, the
		// one close holds while it judges and publishes: a verdict lands
		// either before close's locked re-check, which then refuses, or after
		// the transition (review round 2, R2-B01).
		unlock, err := lockSpecLifecycleWaiting(s.root, bundle.Payload.Scope.Slug, "adjudication.record")
		if err != nil {
			return "", "", err
		}
		defer unlock()
		rel = AdjudicationsDir + "/" + run.RunID + ".json"
		raw, _ = json.MarshalIndent(adjudicationRecordFor(run, bundle, draft, proofID, issuer, now), "", "  ")
	case ReviewBriefKindSmoke:
		targets, err := smokeTargets(s.smokeScriptFor, bundle.Payload.Scope)
		if err != nil {
			return "", "", err
		}
		scoped := ""
		// Read-only: only the scoped digest is taken, so the graph is viewed, not copied.
		_ = s.viewDeliveryIntegrity(func(graph DeliveryIntegrityGraph) {
			scoped = ScopedDeliveryProvenanceDigest(graph, bundle.Payload.Scope.Slug)
		})
		rel = SmokeResultsDir + "/" + run.RunID + ".json"
		raw, _ = json.MarshalIndent(smokeDocumentFor(run, bundle, draft, targets, proofID, issuer, scoped, now), "", "  ")
	default:
		return "", "", fmt.Errorf("pose: a %s run has no verdict destination", run.Kind)
	}
	if _, err := ensureReviewArtifactDir(s.root, filepath.ToSlash(filepath.Dir(rel)), true); err != nil {
		return "", "", err
	}
	var inputs proofInputs
	if err := inputs.pinRun(Evidence(ProjectRead{Root: s.root}), run, proofID); err != nil {
		return "", "", err
	}
	_, err := publishProof(NativeFiles(), "delegated-"+run.Kind, filepath.Join(s.root, filepath.FromSlash(rel)), append(raw, '\n'), inputs.bind(PublishExpectation{Mode: ExpectAbsent}))
	var conflict *PublishConflictError
	if errors.As(err, &conflict) {
		existing, why := s.verifiedVerdictProof(run.Kind, run.RunID)
		if existing == "" {
			return "", "", fmt.Errorf("pose: %s holds a record that is not this run's verdict: %s", rel, why)
		}
		return rel, existing, nil
	}
	if err != nil {
		return "", "", err
	}
	return rel, proofID, nil
}

// verifiedVerdict is what a verified verdict record of a run says about
// itself, for a conclusion completed from it.
type verifiedVerdict struct {
	ProofID, Issuer, BundleID, Scope, Decision string
}

// verifiedVerdictOf is the verified verdict record of run, if any.
func (s verdictEvidence) verifiedVerdictOf(kind, runID string) (*verifiedVerdict, string) {
	proof, why := s.verifiedVerdictProof(kind, runID)
	if proof == "" {
		return nil, why
	}
	run, err := s.loadProvenanceReviewRun(runID)
	if err != nil {
		return nil, err.Error()
	}
	draft, _ := ParseReviewDraft(run.Output)
	if draft == nil {
		return nil, "the run's draft cannot be read"
	}
	issuer := ""
	if assurance, err := s.verifyReviewRunProofForReading(runID, proof); err == nil {
		issuer = assurance.Issuer
	}
	return &verifiedVerdict{ProofID: proof, Issuer: issuer, BundleID: run.BundleID, Scope: run.Scope, Decision: draft.Decision}, ""
}

// errVerdictDestinationBusy is a verdict that could not be published because
// the spec's lifecycle lock is held: the conclusion stays reserved, never
// refused, and a later conclusion of the run publishes it (review round 3,
// R3-B01).
var errVerdictDestinationBusy = errors.New("the spec's lifecycle lock is held")

// lockSpecLifecycleWaiting holds slug's lifecycle lock, waiting while a
// running operation holds it. A lock whose owner is dead or unknown is not
// waited for: it names how to recover it.
func lockSpecLifecycleWaiting(root, slug, operation string) (func(), error) {
	deadline := engineEffects().Now().Add(reviewConclusionLockWait)
	for {
		unlock, err := LockSpecLifecycle(root, slug, operation)
		var held *StartLockError
		if err == nil || !errors.As(err, &held) {
			return unlock, err
		}
		if held.State != LockOwnerActive {
			return nil, fmt.Errorf("%w by an owner that is %s; recover it with pose start spec:%s --recover-lock %s, then conclude the run again", errVerdictDestinationBusy, held.State, slug, held.OwnerDigest)
		}
		if engineEffects().Now().After(deadline) {
			return nil, fmt.Errorf("%w by a running operation; conclude the run again when it ends", errVerdictDestinationBusy)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// verifiedVerdictProof is the proof the verdict record of run names, when
// that record verifies as the run's verdict; otherwise "" and why.
func (s verdictEvidence) verifiedVerdictProof(kind, runID string) (string, string) {
	switch kind {
	case ReviewBriefKindAdjudication:
		raw, err := readBoundedRegularIn(s.files, filepath.Join(InstancePath(s.root, AdjudicationsDir), runID+".json"), 1<<20)
		var rec AdjudicationRecord
		if err != nil || json.Unmarshal(raw, &rec) != nil {
			return "", "the record cannot be read"
		}
		adjudications, err := s.specAdjudications(rec.Spec)
		if err != nil {
			return "", err.Error()
		}
		for _, a := range adjudications {
			if a.Record.RunID == runID {
				if a.Verified {
					return rec.ProofID, ""
				}
				return "", a.Why
			}
		}
		return "", "the record names no spec"
	case ReviewBriefKindSmoke:
		results, err := s.smokeResults()
		if err != nil {
			return "", err.Error()
		}
		for _, r := range results {
			if r.Path == SmokeResultsDir+"/"+runID+".json" {
				if !r.Verified {
					return "", r.Why
				}
				raw, _ := readBoundedRegularIn(s.files, filepath.Join(s.root, filepath.FromSlash(r.Path)), 1<<20)
				var doc smokeResultDocument
				_ = json.Unmarshal(raw, &doc)
				return doc.Smoke.ProofID, ""
			}
		}
		return "", "no record"
	}
	return "", "no destination"
}

// verifiedVerdictRun is the run behind a verdict record, with its parsed
// draft, when everything a conclusion requires holds of it: its proof, signed
// by issuer, verifies and establishes a complete run of kind; the run meets
// the independence its plan requires; its verdict answers exactly what it
// was asked (review round 1, B01, B04; F02).
func (s VerdictReader) verifiedVerdictRun(runID, proofID, issuer, kind string) (ReviewRun, ReviewBundle, ReviewDraft, error) {
	assurance, err := s.verify(runID, proofID)
	if err != nil {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, err
	}
	if !assurance.CompleteReview {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, fmt.Errorf("the run's proof does not establish a complete run")
	}
	if assurance.Issuer != issuer {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, fmt.Errorf("the record names issuer %s, the run's proof was signed by %s", issuer, assurance.Issuer)
	}
	run, err := s.run(runID)
	if err != nil {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, err
	}
	if run.Kind != kind {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, fmt.Errorf("the run is a %s run, not %s", run.Kind, kind)
	}
	draft, err := ParseReviewDraft(run.Output)
	if err != nil || draft == nil {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, fmt.Errorf("the run's draft cannot be read")
	}
	bundle, err := s.evidence.LoadReviewBundle(run.BundleID)
	if err != nil {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, err
	}
	if why := verdictIndependenceReason(bundle, assurance, run); why != "" {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, errors.New(why)
	}
	if reasons := s.scope().verdictCoverageReasons(run, bundle, draft); len(reasons) > 0 {
		return ReviewRun{}, ReviewBundle{}, ReviewDraft{}, errors.New(strings.Join(reasons, "; "))
	}
	return run, bundle, *draft, nil
}

// VerifiedAdjudication is an adjudication record and whether it is the
// verified verdict of its run, and of the spec's current bundle.
type VerifiedAdjudication struct {
	Record   AdjudicationRecord
	Path     string
	Verified bool
	Why      string
	Current  bool
}

// SpecAdjudications are the adjudication records of slug, each verified:
// its run's proof verifies and the record is what the run's draft
// concludes (R1).
func (s VerdictReader) SpecAdjudications(slug string) ([]VerifiedAdjudication, error) {
	dir := filepath.Join(InstancePath(s.root, AdjudicationsDir))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []VerifiedAdjudication
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		rel := AdjudicationsDir + "/" + e.Name()
		raw, err := readBoundedRegular(filepath.Join(dir, e.Name()), 1<<20)
		var rec AdjudicationRecord
		if err != nil || json.Unmarshal(raw, &rec) != nil {
			out = append(out, VerifiedAdjudication{Path: rel, Why: "the record cannot be read"})
			continue
		}
		if rec.Spec != slug {
			continue
		}
		v := VerifiedAdjudication{Record: rec, Path: rel}
		run, bundle, draft, err := s.verifiedVerdictRun(rec.RunID, rec.ProofID, rec.Issuer, ReviewBriefKindAdjudication)
		if err != nil {
			v.Why = err.Error()
		} else if want := adjudicationRecordFor(run, bundle, draft, rec.ProofID, rec.Issuer, time.Time{}); !sameAdjudication(want, rec) || e.Name() != rec.RunID+".json" {
			v.Why = "the record is not what the run's draft concludes"
		} else {
			v.Verified = true
			if current, err := s.bundles.CurrentReviewBundle(rec.Scope); err == nil && current != nil && current.BundleID == rec.BundleID {
				v.Current = true
			}
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func sameAdjudication(a, b AdjudicationRecord) bool {
	a.RecordedAt, b.RecordedAt = "", ""
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// SmokeResult is one smoke result document, verified or why not.
type SmokeResult struct {
	Path     string
	Results  []DeliveryValidationResult
	Verified bool
	Why      string
}

// SmokeResults are the smoke result documents, each verified: its run's
// proof verifies and its checks are what the run's draft concludes (R2).
// Only verified documents yield results.
func (s VerdictReader) SmokeResults() ([]SmokeResult, error) {
	return loadSmokeResultsIn(s, s.root, true)
}

// LoadSmokeResultsIn reads the smoke result documents of root.
func LoadSmokeResultsIn[S readInput](input S, root string) ([]SmokeResult, error) {
	s := projectRead(input)
	return loadSmokeResultsIn(Verdicts(s), root, true)
}

// loadSmokeResultsInputIn computes the source projection used to pin the
// smoke-result inputs of a derived index. ScopeProvenance is supplied from
// the current delivery index and must not feed back into that index's own
// input binding.
func loadSmokeResultsInputIn(s VerdictReader, root string) ([]SmokeResult, error) {
	return loadSmokeResultsIn(s, root, false)
}

func loadSmokeResultsIn(s VerdictReader, root string, includeCurrentScopeProvenance bool) ([]SmokeResult, error) {
	files := s.files
	dir, err := ensureReviewArtifactDirIn(files, root, SmokeResultsDir, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := files.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []SmokeResult
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		rel := SmokeResultsDir + "/" + e.Name()
		r := SmokeResult{Path: rel}
		raw, err := readBoundedRegularIn(files, filepath.Join(dir, e.Name()), 1<<20)
		var doc smokeResultDocument
		if err != nil || json.Unmarshal(raw, &doc) != nil || doc.SchemaVersion != DeliveryValidationResultSchema {
			// A version this engine does not write yields nothing (review
			// round 2, R2-B02).
			r.Why = "the document cannot be read as a smoke result of this engine"
			out = append(out, r)
			continue
		}
		run, bundle, draft, err := s.verifiedVerdictRun(doc.Smoke.RunID, doc.Smoke.ProofID, doc.Smoke.Issuer, ReviewBriefKindSmoke)
		if err != nil {
			r.Why = err.Error()
			out = append(out, r)
			continue
		}
		targets, err := smokeTargets(s.scope().smokeScriptFor, bundle.Payload.Scope)
		if err != nil {
			r.Why = err.Error()
			out = append(out, r)
			continue
		}
		want := smokeDocumentFor(run, bundle, draft, targets, doc.Smoke.ProofID, doc.Smoke.Issuer, "", time.Time{})
		if !sameSmokeChecks(want, doc) || e.Name() != doc.Smoke.RunID+".json" {
			r.Why = "the document is not what the run's draft concludes"
			out = append(out, r)
			continue
		}
		if includeCurrentScopeProvenance {
			r.Results = smokeResultsOf(s.bundles, s.viewIntegrity, want, run, bundle, rel)
		} else {
			r.Results = smokeResultsInputOf(want, run, bundle, rel)
		}
		r.Verified = true
		out = append(out, r)
	}
	return out, nil
}

// smokeResultsOf are the validation results a verified smoke document
// yields, every field from the run, its bundle and the current index, none
// from the document's bytes: the head is the commit the run's bundle sealed,
// the time the run's end, and the scope provenance the current one only
// while the run's bundle still governs its scope (review round 1, B02).
func smokeResultsOf(s BundlePreparation, view func(func(DeliveryIntegrityGraph)) error, doc smokeResultDocument, run ReviewRun, bundle ReviewBundle, rel string) []DeliveryValidationResult {
	var scoped map[string]string
	if current, err := s.CurrentReviewBundle(bundle.Payload.Scope.Ref); err == nil && current != nil && current.BundleID == bundle.BundleID {
		_ = view(func(graph DeliveryIntegrityGraph) {
			if digest := ScopedDeliveryProvenanceDigest(graph, bundle.Payload.Scope.Slug); digest != "" {
				scoped = map[string]string{bundle.Payload.Scope.Slug: digest}
			}
		})
	}
	return smokeResultsWithProvenance(doc, run, bundle, rel, scoped)
}

func smokeResultsInputOf(doc smokeResultDocument, run ReviewRun, bundle ReviewBundle, rel string) []DeliveryValidationResult {
	return smokeResultsWithProvenance(doc, run, bundle, rel, nil)
}

func smokeResultsWithProvenance(doc smokeResultDocument, run ReviewRun, bundle ReviewBundle, rel string, scoped map[string]string) []DeliveryValidationResult {
	var out []DeliveryValidationResult
	for _, c := range doc.Checks {
		out = append(out, DeliveryValidationResult{ID: c.ID, Module: c.Module, Check: c.Name, EvidenceClass: c.EvidenceClass, Severity: c.Severity, Outcome: c.Outcome,
			GitHead: run.SealedCommit, GeneratedAt: run.EndedAt, Report: rel, ScopeProvenance: scoped, Target: c.Target, TargetSpec: bundle.Payload.Scope.Slug})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sameSmokeChecks(want, got smokeResultDocument) bool {
	x, _ := json.Marshal(struct {
		Checks []smokeResultCheck
		Smoke  SmokeObservation
		Head   string
	}{want.Checks, want.Smoke, want.GitHead})
	y, _ := json.Marshal(struct {
		Checks []smokeResultCheck
		Smoke  SmokeObservation
		Head   string
	}{got.Checks, got.Smoke, got.GitHead})
	return string(x) == string(y)
}

type verdictEvidence struct {
	loadProvenanceReviewRun        func(id string) (ReviewRun, error)
	root                           string
	smokeResults                   func() ([]SmokeResult, error)
	specAdjudications              func(slug string) ([]VerifiedAdjudication, error)
	verifyReviewRunProofForReading func(id, proofID string) (ReviewRunAssurance, error)
	viewDeliveryIntegrity          func(fn func(DeliveryIntegrityGraph)) error
	files                          Files
	smokeScriptFor                 func(scope ReviewBundleScope) (smokeScript, error)
}

func verdictEvidenceFor(s ProjectRead, walk proofWalk) verdictEvidence {
	return verdictEvidence{
		loadProvenanceReviewRun:        ReviewRuns(s).LoadProvenanceReviewRun,
		root:                           s.Root,
		smokeResults:                   verdictsInWalk(s, walk).SmokeResults,
		specAdjudications:              verdictsInWalk(s, walk).SpecAdjudications,
		verifyReviewRunProofForReading: provenanceInWalk(s, walk).VerifyReviewRunProofForReading,
		viewDeliveryIntegrity:          DeliveryFor(s).ViewDeliveryIntegrity,
		files:                          FilesOrNative(s.FS),
		smokeScriptFor:                 scopeEvidenceInWalk(s, walk).smokeScriptFor,
	}
}
