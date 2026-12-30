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

func ActionHistoryFor(s Store) ActionHistory {
	return ActionHistory{
		root: s.Root, files: FilesOrNative(s.FS), materials: actionMaterialsFor(s),
		subject: func(m ActionReviewRequest) string {
			return delegatedReviewSubjectDigest(s.Root, Bundles(s).CurrentReviewBundle, m)
		},
		verifyEvent: func(r ActionRequest, e ActionEvent) error {
			return verifyFulfillmentEvent(Fulfillments(s).verifyFulfillment, r, e)
		},
		verifyRecorded: func(r ActionRequest, f ActionFulfillment) error {
			return fulfillmentHistoryFor(s).verifyRecordedFulfillment(r, f)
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

func Actions(s Store) ActionPreparation {
	return ActionPreparation{
		history: ActionHistoryFor(s), resolution: actionResolutionPolicyFor(s.Root, s.FS, s.Federation), projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		adopted: ReviewSettingsFor(s.Root, s.FS).AgencyReadinessAdopted, currentBundle: Bundles(s).CurrentReviewBundle,
	}
}

type actionInputs struct {
	root    string
	files   Files
	scope   actionWriteScope
	prepare func(ActionRequest, time.Time) (ActionRequest, error)
}

func actionInputsFor(s Store) actionInputs {
	return actionInputs{root: s.Root, files: FilesOrNative(s.FS), scope: actionWriteScopeFor(s), prepare: Actions(s).PrepareActionRequest}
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

func ActionWrites(s Store) ActionWriter {
	return ActionWriter{
		actionInputs: actionInputsFor(s), projectID: actionResolutionPolicyFor(s.Root, s.FS, s.Federation).actionResolutionProjectID,
		guard: func(operation string, projects []string, run func(guardedActions) error) error {
			return WithGovernanceWriteGuardForProjects(s, operation, projects, func(guarded Store) error {
				return run(guardedActions{actionInputs: actionInputsFor(guarded), journal: actionJournalFor(guarded), dispatch: actionDispatchFor(guarded)})
			})
		},
		guardJournal: func(operation string, run func(actionJournal) error) error {
			return withGovernanceWriteGuard(s, operation, func(guarded Store) error { return run(actionJournalFor(guarded)) })
		},
	}
}
