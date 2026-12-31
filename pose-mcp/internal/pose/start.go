package pose

// Atomic start (spec pose-abm-atomic-start): `pose start` records, before
// managed execution begins, the R/A/D baseline an amendment is measured
// against, and moves the spec from draft to in-progress as one recoverable
// operation. It records observable precedence — what was written before the
// managed run — and never claims when anyone decided anything.
//
// Preview is always available and read-only. Apply requires the review
// policy's atomic_start_version capability, so adopting it is explicit.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

const (
	StartSchemaVersion       = specapi.StartSchemaVersion
	AtomicStartPolicyVersion = 1
)

type StartPlan = specapi.StartPlan[WaitingRef, Diagnostic, ContractNodesProjection]
type StartRecord = specapi.StartRecord[ContractNodesProjection]

// NodeOrigin classifies one current node against the recorded baseline.
type NodeOrigin struct {
	ID     string `json:"id"`
	Origin string `json:"origin"` // recorded-before-managed-execution | introduced-during-execution | legacy-unbaselined
}

// StartStatus reports a spec's start state without writing anything.
type StartStatus struct {
	SchemaVersion  int          `json:"schema_version"`
	Spec           string       `json:"spec"`
	Status         string       `json:"status"`
	Phase          string       `json:"phase"` // not-started | baseline-recorded | started
	Nodes          []NodeOrigin `json:"nodes"`
	Removed        []string     `json:"removed,omitempty"`
	Obligations    []string     `json:"obligations"`
	Reconciliation []string     `json:"reconciliation,omitempty"`
	// Notes explain a state that needs no action, such as a spec that was
	// already in progress before atomic start was adopted.
	Notes           []string `json:"notes,omitempty"`
	CapabilityAdopt bool     `json:"capability_adopted"`
	// Lock is the start lock another call holds, with its owner's state
	// (spec pose-journal-checkpoint-and-lock-recovery R9).
	Lock *StartLockError `json:"lock,omitempty"`
}

type StartBaselineWriteError = specapi.StartBaselineWriteError
type StartFailureHook = specapi.StartFailureHook

func startError(code string) error { return fmt.Errorf("start: %s", code) }

func startRecordPath(root, slug string) string {
	return filepath.Join(InstancePath(root, "starts"), slug+".json")
}

// AtomicStartAdopted reads the review policy's capability.
func (s ReviewSettings) AtomicStartAdopted() (bool, error) {
	policy, err := s.GetReviewPolicy()
	if err != nil {
		return false, err
	}
	return policy.AtomicStartVersion == AtomicStartPolicyVersion, nil
}

// atomicStartCutoff is the policy's atomic_start_adopted_at, or "".
func atomicStartCutoff(readPolicy func() (ReviewPolicy, error)) string {
	policy, err := readPolicy()
	if err != nil {
		return ""
	}
	return policy.AtomicStartAdoptedAt
}

// PreviewStart builds the plan. It reads the spec, its readiness, the declared
// review plan and the contract-node baseline, and writes nothing.
func (s StartReader) PreviewStart(slug string) (StartPlan, error) {
	plan := StartPlan{SchemaVersion: StartSchemaVersion, Spec: slug, WaitingOn: []WaitingRef{}, Obligations: []string{}}
	spec, err := s.spec(slug)
	if err != nil {
		return plan, err
	}
	raw, err := s.files.ReadFile(spec.Path)
	if err != nil {
		return plan, err
	}
	rel, err := filepath.Rel(s.root, spec.Path)
	if err != nil {
		return plan, err
	}
	plan.SpecPath = filepath.ToSlash(rel)
	plan.SpecDigest = digestHex(raw)
	plan.Revision = gitHeadAtRootIn(s.files, s.root, "start")
	plan.FromStatus = spec.Status
	readiness, readErr := s.readiness(slug)
	if readErr == nil {
		plan.Ready, plan.WaitingOn, plan.Reason = readiness.Ready, readiness.WaitingOn, readiness.Reason
	}
	plan.CheckReadiness(readErr, func(waiting []WaitingRef) ([]string, bool) {
		return deferredStartDependencies(s.loadSettings, waiting)
	}, func() ([]WaitingRef, error) {
		adopted, err := s.settings.AgencyReadinessAdopted()
		if err != nil || !adopted {
			return nil, nil
		}
		restrictions, err := s.restrictions(PhaseStart, []string{slug})
		if err != nil {
			return nil, err
		}
		var actions []WaitingRef
		for _, o := range restrictions {
			actions = append(actions, WaitingRef{Ref: "action:" + o.Source.Detail, Reason: o.Message, Code: "action-request-pending"})
		}
		return actions, nil
	})
	plan.Obligations = s.startObligations(slug)
	for _, criterion := range plan.Obligations {
		plan.ObligationItems = append(plan.ObligationItems, NewDiagnostic("review-criterion-owed", "review criterion "+criterion+" is answered at closeout", "spec:"+slug+"#criterion:"+criterion))
	}
	plan.Baseline = ProjectContractNodesIn(s.files, slug, spec.Body)
	plan.Digest = plan.PlanDigest()
	plan.Warnings = s.warnings(slug)
	return plan, nil
}

// startObligations lists the criteria the declared review plan will ask for.
// It needs no future structural delta; once a subject exists the same call
// recomputes them from what is observed.
func (s StartReader) startObligations(slug string) []string {
	plan, err := s.reviewPlan("spec:" + slug)
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, criterion := range plan.Criteria {
		out = append(out, criterion.ID)
	}
	sort.Strings(out)
	return out
}

func startJournal(s StartReader) startRecords {
	files := s.files
	path := func(rel string) string { return filepath.Join(s.root, filepath.FromSlash(rel)) }
	return startRecords{
		Adopted: s.settings.AtomicStartAdopted, Validate: ValidateSlug, Preview: s.PreviewStart, Clock: engineEffects(),
		Lock: func(slug, op string) (func(), error) { return lockStart(s.root, slug, op) },
		ReadRecord: func(slug string) (StartRecord, bool, error) {
			return readStartRecordIn(files, startRecordPath(s.root, slug))
		},
		WriteRecord: func(slug string, r StartRecord, exclusive bool) error {
			return writeStartRecordIn(files, startRecordPath(s.root, slug), r, exclusive)
		},
		RemoveRecord: func(slug string) error { return files.Remove(startRecordPath(s.root, slug)) },
		ReadSource:   func(rel string) ([]byte, error) { return files.ReadFile(path(rel)) },
		ReadBySlug: func(slug string) ([]byte, error) {
			sp, err := s.spec(slug)
			if err != nil {
				return nil, err
			}
			return files.ReadFile(sp.Path)
		},
		Transition: func(rel string, raw []byte, digest string) error {
			return writeStartTransition(files, path(rel), raw, digest)
		},
	}
}

// ApplyStart records the baseline and moves the spec to in-progress. The
// plan must still describe the repository; the same plan again is a no-op or
// resumes an interrupted run, and any other plan for a started spec fails.
func (s StartWriter) ApplyStart(plan StartPlan, expectedDigest string, failAfter StartFailureHook) (StartRecord, error) {
	return s.startForAgent(plan, expectedDigest, failAfter, "")
}

func (s StartWriter) startForAgent(plan StartPlan, expectedDigest string, failAfter StartFailureHook, agent string) (StartRecord, error) {
	var result StartRecord
	err := s.guard("start.apply", func(journal startRecords) error {
		var err error
		result, err = journal.Apply(plan, expectedDigest, failAfter, agent != "")
		return err
	})
	if err == nil && result.Phase == "started" {
		payload := map[string]string{"status": "in-progress"}
		if agent != "" {
			payload["adapter"] = agent
		}
		emitActivity(s.activity, settingapi.ActivitySpecStarted, result.Spec, payload, result.PlanDigest)
	}
	return result, err
}

// ResumeStart finishes an apply that recorded its baseline for digest and
// already moved the spec, then stopped before the record said started. Once
// the spec moved, a fresh preview has another digest, so the persisted record
// — not a new plan — names what to finish (spec
// pose-cli-mcp-operation-results R6). It refuses with
// transition-not-published when the spec has not moved. failAfter observes
// the phases it reaches, as in ApplyStart.
func (s StartWriter) ResumeStart(slug, digest string, failAfter StartFailureHook) (StartRecord, error) {
	var result StartRecord
	err := s.guard("start.resume", func(journal startRecords) error {
		var err error
		result, err = journal.Resume(slug, digest, failAfter)
		return err
	})
	// A recovered start is a start: it emits the event the interrupted
	// apply did not, under the same identity, so an apply that did emit is
	// not counted twice (batch round 24, AJ6StartRecovery).
	if err == nil && result.Phase == "started" {
		emitActivity(s.activity, settingapi.ActivitySpecStarted, result.Spec, map[string]string{"status": "in-progress"}, result.PlanDigest)
	}
	return result, err
}

const (
	StartRecoveryStarted   = specapi.StartRecoveryStarted
	StartRecoveryPublished = specapi.StartRecoveryPublished
	StartRecoveryRetry     = specapi.StartRecoveryRetry
	StartRecoveryStale     = specapi.StartRecoveryStale
	StartRecoveryConflict  = specapi.StartRecoveryConflict
	StartRecoveryNone      = specapi.StartRecoveryNone
)

// StartRecovery classifies what a start recorded for digest can still do,
// so a failure never promises a retry that cannot finish (spec
// pose-cli-mcp-operation-results R6).
func (s StartReader) StartRecovery(slug, digest string) (string, error) {
	return startJournal(s).Recovery(slug, digest)
}

// CancelStart undoes a start that recorded its baseline but never moved the
// spec, so no half transition is left behind.
func (s StartWriter) CancelStart(slug string) error {
	return s.guard("start.cancel", func(journal startRecords) error {
		return journal.Cancel(slug)
	})
}

// GetStartStatus classifies the current nodes against the recorded baseline
// and lists what needs reconciliation. It never writes.
func (s StartReader) GetStartStatus(slug string) (StartStatus, error) {
	status := StartStatus{SchemaVersion: StartSchemaVersion, Spec: slug, Phase: "not-started", Nodes: []NodeOrigin{}}
	spec, err := s.spec(slug)
	if err != nil {
		return status, err
	}
	status.Status = spec.Status
	status.Obligations = s.startObligations(slug)
	adopted, err := s.settings.AtomicStartAdopted()
	if err != nil {
		return status, err
	}
	status.CapabilityAdopt = adopted
	if lock, err := (StartLocks{Root: s.root}).StartLockState(slug); err != nil {
		status.Reconciliation = append(status.Reconciliation, "start lock is unreadable: "+err.Error())
	} else {
		status.Lock = lock
	}
	current := ProjectContractNodesIn(s.files, slug, spec.Body)
	record, exists, err := readStartRecordIn(s.files, startRecordPath(s.root, slug))
	if err != nil {
		status.Reconciliation = append(status.Reconciliation, "start record is unreadable: "+err.Error())
		exists = false
	}
	if !exists {
		for _, node := range current.Nodes {
			status.Nodes = append(status.Nodes, NodeOrigin{ID: node.ID, Origin: "legacy-unbaselined"})
		}
		if adopted && spec.Status != "draft" && !terminalStatuses[spec.Status] {
			// A spec created before the adoption cutoff predates the
			// capability: it is reported, never blocked (spec
			// pose-atomic-start-adoption-cutoff). Without a cutoff the
			// capability applies to every spec, as before.
			if cutoff := atomicStartCutoff(s.settings.GetReviewPolicy); cutoff != "" && spec.CreatedAt != "" && spec.CreatedAt < cutoff {
				status.Notes = append(status.Notes, fmt.Sprintf("spec was created on %s, before atomic start was adopted on %s; its nodes stay legacy-unbaselined and nothing is required", spec.CreatedAt, cutoff))
			} else {
				status.Reconciliation = append(status.Reconciliation, fmt.Sprintf("spec is %s without a recorded start; its nodes stay legacy-unbaselined until a baseline is recorded explicitly", spec.Status))
			}
		}
		return status, nil
	}
	status.Phase = record.Phase
	baseline := CurrentNodeStates(record.Baseline)
	for _, node := range current.Nodes {
		origin := "introduced-during-execution"
		if recorded, ok := baseline[node.ID]; ok && recorded.Hash == node.Hash && recorded.State == node.State {
			origin = "recorded-before-managed-execution"
		}
		status.Nodes = append(status.Nodes, NodeOrigin{ID: node.ID, Origin: origin})
	}
	present := CurrentNodeStates(current)
	for id := range baseline {
		if _, ok := present[id]; !ok {
			status.Removed = append(status.Removed, id)
		}
	}
	sort.Strings(status.Removed)
	if adopted {
		if contractNodesDigest(record.Baseline) != record.Baseline.Digest {
			status.Reconciliation = append(status.Reconciliation, "the recorded baseline was edited after the start")
		}
		if record.Phase == "started" && spec.Status == "draft" {
			status.Reconciliation = append(status.Reconciliation, "the spec was moved back to draft by hand after the start")
		}
		if record.Phase == "baseline-recorded" {
			status.Reconciliation = append(status.Reconciliation, "a start was interrupted after recording its baseline; rerun apply with the same plan or cancel it")
		}
	}
	return status, nil
}

// GetStartRecord returns the recorded start of a spec, if any.
func (s StartReader) GetStartRecord(slug string) (StartRecord, bool, error) {
	if ValidateSlug(slug) != nil {
		return StartRecord{}, false, startError("invalid-spec")
	}
	return readStartRecordIn(s.files, startRecordPath(s.root, slug))
}

func readStartRecord(path string) (StartRecord, bool, error) {
	return readStartRecordIn(NativeFiles(), path)
}

func readStartRecordIn(files Files, path string) (StartRecord, bool, error) {
	info, err := files.Lstat(path)
	if os.IsNotExist(err) {
		return StartRecord{}, false, nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Size() > 4<<20 {
		return StartRecord{}, false, startError("invalid-start-record")
	}
	raw, err := files.ReadFile(path)
	if err != nil {
		return StartRecord{}, false, err
	}
	var record StartRecord
	if err := strictJSONBytes(raw, &record); err != nil || record.SchemaVersion != StartSchemaVersion {
		return StartRecord{}, false, startError("invalid-start-record")
	}
	return record, true, nil
}

func writeStartRecord(path string, record StartRecord, exclusive bool) error {
	return writeStartRecordIn(NativeFiles(), path, record, exclusive)
}

func writeStartRecordIn(files Files, path string, record StartRecord, exclusive bool) error {
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if exclusive {
		// The baseline is immutable: it is published whole or not at all, and
		// never over another record (spec
		// pose-writer-coordination-and-atomic-publication R1/R2).
		err := files.Publish(path, raw, 0o644, PublishAuthoritative, PublishExpectation{Mode: ExpectAbsent})
		if errors.Is(err, ErrPublishConflict) {
			return startError("start-record-exists")
		}
		return err
	}
	// The update runs under the spec's lifecycle lock; the record is an
	// authoritative artifact, published whole and synced.
	return files.Publish(path, raw, 0o644, PublishAuthoritative, PublishExpectation{Mode: ExpectAny})
}

// writeStartTransition retains the transition's read-before-write CAS while
// keeping publication inside the operation's guarded Files chain.
func writeStartTransition(files Files, path string, raw []byte, expectedCurrentDigest string) error {
	expectedAfterDigest := digestHex(raw)
	if info, err := files.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			return specTransferError("path-escape")
		}
		current, readErr := files.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		currentDigest := digestHex(current)
		if currentDigest == expectedAfterDigest {
			return nil
		}
		if expectedCurrentDigest == "" || currentDigest != expectedCurrentDigest {
			return specTransferError("compare-and-swap-conflict")
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if expectedCurrentDigest != "" {
			return specTransferError("compare-and-swap-conflict")
		}
	} else {
		return err
	}
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	expect := PublishExpectation{Mode: ExpectAbsent}
	if expectedCurrentDigest != "" {
		expect = PublishExpectation{Mode: ExpectDigest, Digest: expectedCurrentDigest}
	}
	return files.Publish(path, raw, 0o644, PublishAuthoritative, expect)
}

// deferredStartDependencies accepts, under deferred gates, a spec whose only
// waits are spec dependencies that are in progress: they are reported as
// pending, never dropped (spec pose-settings-and-deferred-gates-mode R6).
func deferredStartDependencies(load func() (settingapi.ProjectSettings, error), waiting []WaitingRef) ([]string, bool) {
	if len(waiting) == 0 {
		return nil, false
	}
	settings, err := load()
	if err != nil {
		return nil, false
	}
	mode, err := settings.Resolve(settingapi.SettingGatesMode)
	if err != nil || mode.Value != settingapi.GateModeDeferred {
		return nil, false
	}
	pending := []string{}
	for _, w := range waiting {
		if w.Code != "dependency-not-done" || w.Detail != "in-progress" {
			return nil, false
		}
		pending = append(pending, w.Ref)
	}
	return pending, true
}

// StartReader assembles the plan and inspects the durable start record.
// Pin the index only when review obligations are actually requested.
type StartReader struct {
	root         string
	files        Files
	spec         func(string) (*Spec, error)
	settings     ReviewSettings
	loadSettings func() (settingapi.ProjectSettings, error)
	readiness    func(string) (*Readiness, error)
	restrictions func(string, []string) ([]Obligation, error)
	reviewPlan   func(string) (ReviewPlan, error)
	warnings     func(string) []string
}

func Starts[S readInput](input S) StartReader {
	return startsInWalk(projectRead(input), proofWalk{})
}

func startsInWalk(s ProjectRead, walk proofWalk) StartReader {
	return StartReader{
		root: s.Root, files: FilesOrNative(s.FS), spec: Specs(s).Get,
		settings: ReviewSettingsFor(s.Root, s.FS), loadSettings: SettingsReader(s).Load,
		readiness: readinessInWalk(s, walk).SpecReadiness, restrictions: effectsInWalk(s, walk).GovernedEffectRestrictions,
		reviewPlan: func(ref string) (ReviewPlan, error) {
			current := s
			if current.capture.snapshots.index == nil {
				current = PinIndexes(current)
			}
			return reviewPlansInWalk(current, walk).ReviewPlan(ref)
		},
		warnings: progressInWalk(s, walk).StartWarnings,
	}
}

type startRecords = specapi.StartJournal[WaitingRef, Diagnostic, ContractNodesProjection]

// StartWriter binds the journal to the guarded project for every mutation.
type StartWriter struct {
	guard    func(string, func(startRecords) error) error
	activity activityRecorder
}

func StartWrites[S readInput](input S) StartWriter {
	s := projectRead(input)
	return StartWriter{activity: Activities(s.Root, s.Federation.ProjectID).recordActivityAt, guard: guardedService(s, func(guarded ProjectRead) startRecords { return startJournal(Starts(guarded)) })}
}
