package pose

import "time"

// ActionHistory reconstructs requests from journal events. Review evidence
// is checked on demand because its own readers can consult action history.
type ActionHistory struct {
	root           string
	files          Files
	materials      actionMaterials
	subject        func(ActionReviewRequest) string
	verifyEvent    func(ActionRequest, ActionEvent) error
	verifyRecorded func(ActionRequest, ActionFulfillment) error
}

func ActionHistoryFor[S readInput](input S) ActionHistory {
	return actionHistoryInWalk(projectRead(input), proofWalk{})
}

func actionHistoryInWalk(s ProjectRead, walk proofWalk) ActionHistory {
	return ActionHistory{
		root: s.Root, files: FilesOrNative(s.FS), materials: actionMaterialsFor(s),
		subject: func(m ActionReviewRequest) string {
			return delegatedReviewSubjectDigest(s.Root, bundlesInWalk(s, walk).CurrentReviewBundle, m)
		},
		verifyEvent: func(r ActionRequest, e ActionEvent) error {
			return verifyFulfillmentEvent(fulfillmentsInWalk(s, walk).verifyFulfillment, r, e)
		},
		verifyRecorded: func(r ActionRequest, f ActionFulfillment) error {
			return fulfillmentHistoryFor(s, walk).verifyRecordedFulfillment(r, f)
		},
	}
}

// ActionPreparation checks candidates without opening the journal for writing.
type ActionPreparation struct {
	history       ActionHistory
	resolution    actionResolutionPolicy
	projectID     func() (string, error)
	adopted       func() (bool, error)
	currentBundle func(string) (*ReviewBundle, error)
}

func Actions[S readInput](input S) ActionPreparation {
	return actionsInWalk(projectRead(input), proofWalk{})
}

func actionsInWalk(s ProjectRead, walk proofWalk) ActionPreparation {
	return ActionPreparation{
		history: actionHistoryInWalk(s, walk), resolution: actionResolutionPolicyFor(s.Root, s.FS, s.Federation), projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		adopted: ReviewSettingsFor(s.Root, s.FS).AgencyReadinessAdopted, currentBundle: bundlesInWalk(s, walk).CurrentReviewBundle,
	}
}

type actionInputs struct {
	root    string
	files   Files
	scope   actionWriteScope
	prepare func(ActionRequest, time.Time) (ActionRequest, error)
}

func actionInputsFor(s ProjectRead) actionInputs { return actionInputsInWalk(s, proofWalk{}) }

func actionInputsInWalk(s ProjectRead, walk proofWalk) actionInputs {
	return actionInputs{root: s.Root, files: FilesOrNative(s.FS), scope: actionWriteScopeFor(s, walk), prepare: actionsInWalk(s, walk).PrepareActionRequest}
}

// Only the guarded view can publish a request or dispatch a resolution.
type guardedActions struct {
	actionInputs
	journal  actionJournal
	dispatch actionDispatch
}

// ActionWriter rechecks the material and project set after acquiring locks.
type ActionWriter struct {
	actionInputs
	projectID    func() (string, error)
	guard        func(string, []string, func(guardedActions) error) error
	guardJournal func(string, func(actionJournal) error) error
}

func ActionWrites[S readInput](input S) ActionWriter {
	return actionWritesInWalk(projectRead(input), proofWalk{})
}

func actionWritesInWalk(s ProjectRead, walk proofWalk) ActionWriter {
	return ActionWriter{
		actionInputs: actionInputsInWalk(s, walk), projectID: actionResolutionPolicyFor(s.Root, s.FS, s.Federation).actionResolutionProjectID,
		guard: func(operation string, projects []string, run func(guardedActions) error) error {
			return WithGovernanceWriteGuardForProjects(s, operation, projects, func(guarded ProjectRead) error {
				return run(guardedActions{actionInputs: actionInputsFor(guarded), journal: actionJournalFor(guarded), dispatch: actionDispatchFor(guarded)})
			})
		},
		guardJournal: guardedService(s, actionJournalFor),
	}
}
