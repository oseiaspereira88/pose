package pose

type releaseCutSelector func(string, []ReleaseFragment, string, ReleasePolicy, map[string]string, bool, string) (ReleasePlan, error)
type releaseMemberTarget func(string) (string, bool, string)

// ReleaseReader inspects recovery using the same filesystem as the tag snapshot.
type ReleaseReader struct {
	root   string
	files  Files
	freeze releaseFreezer
}

func ReleaseHistory(s Store) ReleaseReader {
	return ReleaseReader{root: s.Root, files: s.fsys(), freeze: ReleaseWrites(s).freezeRelease}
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

func ReleasePlans(s Store) ReleasePlanner {
	return ReleasePlanner{
		root: s.Root, files: s.fsys(), selectCut: s.selectCut, freeze: ReleaseWrites(s).freezeRelease,
		adopted:      ReviewSettingsFor(s).AgencyReadinessAdopted,
		restrictions: s.GovernedEffectRestrictions,
		assignmentTarget: func() (releaseMemberTarget, error) {
			view := s
			if view.FederatedProjectID == "" {
				id, err := view.WriteProjectID()
				if err != nil {
					return nil, err
				}
				view.FederatedProjectID = id
			}
			return view.CloseoutMemberTarget, nil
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
func ReleaseWrites(s Store) ReleaseWriter {
	return ReleaseWriter{
		root: s.Root, files: s.fsys(), selectCut: s.selectCut,
		relocate: Evidence(s).RecordRelocationUndoable,
		plan: func(version string, allow bool, scope string) (ReleasePlan, error) {
			return ReleasePlans(s).PlanReleaseScope(version, allow, scope)
		},
		guard: func(op string, run func(ReleaseWriter) error) error {
			return s.withGovernanceWriteGuard(op, func(g Store) error { return run(ReleaseWrites(g)) })
		},
	}
}
