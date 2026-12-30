package pose

type releaseCutSelector func(string, []ReleaseFragment, string, ReleasePolicy, map[string]string, bool, string) (ReleasePlan, error)
type releaseMemberTarget func(string) (string, bool, string)

// ReleaseReader inspects recovery using the same filesystem as the tag snapshot.
type ReleaseReader struct {
	root   string
	files  Files
	freeze releaseFreezer
}

func ReleaseHistory[S readInput](input S) ReleaseReader {
	s := projectRead(input)
	return ReleaseReader{root: s.Root, files: FilesOrNative(s.FS), freeze: ReleaseWrites(s).freezeRelease}
}

type ReleasePlanner struct {
	root             string
	files            Files
	selectCut        releaseCutSelector
	freeze           releaseFreezer
	assignmentTarget func() (releaseMemberTarget, error)
	adopted          func() (bool, error)
	restrictions     func(string, []string) ([]Obligation, error)
}

func ReleasePlans[S readInput](input S) ReleasePlanner {
	s := projectRead(input)
	return ReleasePlanner{
		root: s.Root, files: FilesOrNative(s.FS), selectCut: ReleaseCuts(s).selectCut, freeze: ReleaseWrites(s).freezeRelease,
		adopted:      ReviewSettingsFor(s.Root, s.FS).AgencyReadinessAdopted,
		restrictions: EffectsFor(s).GovernedEffectRestrictions,
		assignmentTarget: func() (releaseMemberTarget, error) {
			view := s
			if view.Federation.ProjectID == "" {
				id, err := ProjectFor(view.Root, view.FS).WriteProjectID()
				if err != nil {
					return nil, err
				}
				view.Federation.ProjectID = id
			}
			return AggregateFor(view).CloseoutMemberTarget, nil
		},
	}
}

type ReleaseWriter struct {
	root      string
	files     Files
	guard     func(string, func(ReleaseWriter) error) error
	plan      func(string, bool, string) (ReleasePlan, error)
	selectCut releaseCutSelector
	relocate  func(string, string, string, bool) (RelocationEntry, func() error, error)
}

// ReleaseWrites binds planning and relocation to the guarded operation.
func ReleaseWrites[S readInput](input S) ReleaseWriter {
	s := projectRead(input)
	return ReleaseWriter{
		root: s.Root, files: FilesOrNative(s.FS), selectCut: ReleaseCuts(s).selectCut,
		relocate: Evidence(s).RecordRelocationUndoable,
		plan: func(version string, allow bool, scope string) (ReleasePlan, error) {
			return ReleasePlans(s).PlanReleaseScope(version, allow, scope)
		},
		guard: guardedService(s, ReleaseWrites),
	}
}

// ReleaseSelector resolves the project before selecting members. Evidence
// evaluation pins the index only once the cut needs derived inputs.
type ReleaseSelector struct {
	root         string
	files        Files
	projectID    func() (string, error)
	forProject   func(string) ReleaseSelector
	pin          func() ReleaseSelector
	member       releaseMemberTarget
	acceptance   AcceptanceReader
	roadmap      func(string) (*Roadmap, error)
	listRoadmaps func() ([]Roadmap, error)
	spec         func(string) (*Spec, error)
	listSpecs    func(string, string) ([]Spec, error)
	plans        func() ReleasePlanner
	policy       func() (ReviewPolicy, error)
	state        func(string) (CloseoutState, error)
	approval     func(string, string, string) string
	integrity    func(string) (DeliveryIntegrityGraph, error)
	facts        func(string) (SpecFacts, error)
}

func ReleaseCuts[S readInput](input S) ReleaseSelector {
	s := projectRead(input)
	return ReleaseSelector{
		root: s.Root, files: FilesOrNative(s.FS), projectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		forProject: func(project string) ReleaseSelector { v := s; v.Federation.ProjectID = project; return ReleaseCuts(v) },
		pin:        func() ReleaseSelector { return ReleaseCuts(PinIndexes(s)) },
		member:     AggregateFor(s).CloseoutMemberTarget, acceptance: AcceptanceFor(s),
		roadmap: Roadmaps(s.Root, s.FS).Get, listRoadmaps: Roadmaps(s.Root, s.FS).List,
		spec: Specs(s).Get, listSpecs: Specs(s).List,
		plans:  func() ReleasePlanner { return ReleasePlans(s) },
		policy: ReviewSettingsFor(s.Root, s.FS).GetReviewPolicy, state: Closeouts(s).GetCloseoutState,
		approval:  func(ref, id, path string) string { return releaseRequestsFor(s).releaseApproval(ref, id, path) },
		integrity: DeliveryFor(s).GetDeliveryIntegrity, facts: SpecFactsFor(s).DeriveSpecFacts,
	}
}
