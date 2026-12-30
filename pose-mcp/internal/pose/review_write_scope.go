package pose

import (
	"errors"
	"time"
)

// WithCloseoutWriteGuard runs a lifecycle close under the exact roots consumed
// by its current closeout state and review bundle. The guarded callback gets a
// freshly rebound Store and must use it for the final gates and publication.
func WithCloseoutWriteGuard(s Store, operation, scope string, callback func(Store) error) error {
	return reviewWritesFor(s).withCloseoutWriteGuard(operation, scope, callback)
}

func (s reviewWrites) closeoutWriteProjectSet(scope string) (map[string]bool, error) {
	localID, err := s.localID()
	if err != nil {
		return nil, err
	}
	projects := map[string]bool{localID: true}
	state, err := s.getCloseoutState(scope)
	if err != nil {
		return nil, err
	}
	if state.ReadView != nil {
		for _, binding := range state.ReadView.Bindings {
			if binding.ProjectID != "" {
				projects[binding.ProjectID] = true
			}
		}
	}
	if state.FederatedAcceptance != nil {
		projects = mergeGovernanceProjectSets(projects, governanceProjectSetFromManifest(&state.FederatedAcceptance.Manifest))
	}
	_, bundleProjects, err := s.reviewBundleProjectSet(scope)
	if err != nil {
		return nil, err
	}
	return mergeGovernanceProjectSets(projects, bundleProjects), nil
}

func (s reviewWrites) withCloseoutWriteGuard(operation, scope string, callback func(Store) error) error {
	if callback == nil {
		return governanceGuardError(ErrGovernanceWriteGuardInvalid, operation, "", errors.New("callback is required"))
	}
	return s.withStableProjects(operation, func(read reviewWrites) (map[string]bool, error) {
		return read.closeoutWriteProjectSet(scope)
	}, callback)
}

func (s reviewWrites) reviewBundleProjectSet(scope string) (ReviewBundle, map[string]bool, error) {
	bundle, err := s.prepareReviewBundle(scope)
	if err != nil {
		return ReviewBundle{}, nil, err
	}
	projects := governanceProjectSetFromManifest(bundle.Payload.FederatedManifest)
	localID, err := s.localID()
	if err != nil {
		return ReviewBundle{}, nil, err
	}
	projects[localID] = true
	return bundle, projects, nil
}

func (s reviewWrites) withReviewBundleWriteGuard(operation, scope string, callback func(Store, ReviewBundle) error) error {
	if callback == nil {
		return governanceGuardError(ErrGovernanceWriteGuardInvalid, operation, "", errors.New("callback is required"))
	}
	_, lockedProjects, err := s.reviewBundleProjectSet(scope)
	if err != nil {
		return err
	}
	return s.guard(operation, governanceProjectIDs(lockedProjects), func(guarded Store) error {
		fresh, observedProjects, err := reviewWritesFor(guarded).reviewBundleProjectSet(scope)
		if err != nil {
			return err
		}
		if err := requireSameGovernanceProjectSet(operation, lockedProjects, observedProjects); err != nil {
			return err
		}
		return callback(guarded, fresh)
	})
}

func (s reviewWrites) reviewAttestationProjectSet(att ReviewAttestation) (map[string]bool, error) {
	bundle, err := s.loadBundle(att.BundleID)
	if err != nil {
		return nil, err
	}
	localID, err := s.localID()
	if err != nil {
		return nil, err
	}
	projects := map[string]bool{localID: true}
	if reviewDecisionApproves(att.Decision) {
		_, current, err := s.reviewBundleProjectSet(bundle.Payload.Scope.Ref)
		if err != nil {
			return nil, err
		}
		projects = mergeGovernanceProjectSets(projects, current)
	}
	return projects, nil
}

func (s reviewWrites) withReviewAttestationWriteGuard(operation string, att ReviewAttestation, callback func(Store) error) error {
	if callback == nil {
		return governanceGuardError(ErrGovernanceWriteGuardInvalid, operation, "", errors.New("callback is required"))
	}
	return s.withStableProjects(operation, func(read reviewWrites) (map[string]bool, error) {
		return read.reviewAttestationProjectSet(att)
	}, callback)
}

func (s reviewWrites) reviewRunProjectSet(runID string) (map[string]bool, error) {
	localID, err := s.localID()
	if err != nil {
		return nil, err
	}
	local := map[string]bool{localID: true}
	run, err := s.loadProvenanceReviewRun(runID)
	if err != nil || run.BundleID == "" {
		// A refusal for an unreadable run writes no positive review decision.
		return local, nil
	}
	bundle, err := s.loadBundle(run.BundleID)
	if err != nil {
		return local, nil
	}
	_, projects, err := s.reviewBundleProjectSet(bundle.Payload.Scope.Ref)
	if err != nil {
		// The conclusion path will record this as a refusal. If a later guarded
		// read can establish a wider set, the caller's set comparison stops it.
		return local, nil
	}
	return projects, nil
}

func (s reviewWrites) withReviewRunWriteGuard(operation, runID string, callback func(Store) error) error {
	return s.withStableProjects(operation, func(read reviewWrites) (map[string]bool, error) {
		return read.reviewRunProjectSet(runID)
	}, callback)
}

func (s reviewWrites) withReviewRunWriteGuardRetry(operation, runID string, callback func(Store) error) error {
	deadline := engineEffects().Now().Add(500 * time.Millisecond)
	for {
		err := s.withReviewRunWriteGuard(operation, runID, callback)
		if !errors.Is(err, ErrGovernanceWriteGuardBusy) || !engineEffects().Now().Before(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Rebind the readers inside the guard. The initial project set is only a
// lock request, never evidence that the guarded operation still has that scope.
type reviewWrites struct {
	project                 string
	writeProjectID          func() (string, error)
	getCloseoutState        func(string) (CloseoutState, error)
	loadProvenanceReviewRun func(string) (ReviewRun, error)
	prepareReviewBundle     func(string) (ReviewBundle, error)
	loadBundle              func(string) (ReviewBundle, error)
	guard                   func(string, []string, func(Store) error) error
}

func reviewWritesFor(s Store) reviewWrites {
	return reviewWrites{
		project: s.Federation.ProjectID, writeProjectID: ProjectFor(s.Root, s.FS).WriteProjectID,
		getCloseoutState: Closeouts(s).GetCloseoutState, loadProvenanceReviewRun: ReviewRuns(s).LoadProvenanceReviewRun,
		prepareReviewBundle: Bundles(s).PrepareReviewBundle, loadBundle: Evidence(s).LoadReviewBundle,
		guard: func(op string, projects []string, run func(Store) error) error {
			return WithGovernanceWriteGuardForProjects(s, op, projects, run)
		},
	}
}
func (s reviewWrites) localID() (string, error) {
	if s.project != "" {
		return s.project, nil
	}
	return s.writeProjectID()
}

// Run the same discovery before and after acquiring the locks. Never
// authorize a write from a stale set, even if the new set is smaller.
func (s reviewWrites) withStableProjects(operation string, discover func(reviewWrites) (map[string]bool, error), callback func(Store) error) error {
	locked, err := discover(s)
	if err != nil {
		return err
	}
	return s.guard(operation, governanceProjectIDs(locked), func(guarded Store) error {
		observed, err := discover(reviewWritesFor(guarded))
		if err != nil {
			return err
		}
		if err := requireSameGovernanceProjectSet(operation, locked, observed); err != nil {
			return err
		}
		return callback(guarded)
	})
}
