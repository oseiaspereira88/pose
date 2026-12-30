package pose

import (
	fedcap "github.com/harne8/pose-mcp/internal/federation"

	"errors"
	"fmt"

	"path/filepath"

	"strings"
)

func lockSpecTransferRoots(stores map[string]Store) (func(), error) {
	var sharedLease *GovernanceWriteLease
	guardedCount := 0
	for _, store := range stores {
		lease, present := governanceWriteGuardInFiles(FilesOrNative(store.FS))
		if !present {
			continue
		}
		if lease == nil || !lease.Active() {
			return nil, ErrGovernanceWriteGuardReleased
		}
		if !lease.Covers(store.Root, store.Federation.ProjectID) {
			return nil, ErrGovernanceWriteGuardRootBinding
		}
		if sharedLease != nil && sharedLease != lease {
			return nil, ErrGovernanceWriteGuardRootBinding
		}
		sharedLease = lease
		guardedCount++
	}
	if guardedCount != 0 {
		if guardedCount != len(stores) {
			return nil, ErrGovernanceWriteGuardRootBinding
		}
		return func() {}, nil
	}

	paths := make([]string, 0, len(stores))
	for _, store := range stores {
		paths = append(paths, store.Root)
	}
	return fedcap.LockRoots(paths, func(root, path string) bool { return artifactPathWithin(NativeFiles(), root, path) }, lockSpecTransferFile)
}

func (r *Roots) withGovernanceStores(stores map[string]Store) *Roots {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	clone := &Roots{
		cfg:              r.cfg,
		byProject:        make(map[string]string, len(r.byProject)),
		conflicts:        make(map[string]bool, len(r.conflicts)),
		governanceStores: make(map[string]Store, len(stores)),
		lastScan:         r.lastScan,
		rescanWindow:     r.rescanWindow,
		fs:               r.fs,
	}
	for id, root := range r.byProject {
		clone.byProject[id] = root
	}
	for id, conflict := range r.conflicts {
		clone.conflicts[id] = conflict
	}
	r.mu.RUnlock()
	for id, store := range stores {
		clone.governanceStores[id] = store
	}
	return clone
}

func withSpecTransferWriteGuard(resolver ArtifactResolver, plan SpecTransferPlan, authorizedProjects map[string]bool, operation string, callback func(ArtifactResolver) error) error {
	if resolver.Roots == nil {
		return specTransferError("unavailable-project")
	}
	if callback == nil {
		return governanceGuardError(ErrGovernanceWriteGuardInvalid, operation, "", errors.New("callback is required"))
	}
	stores := make([]Store, 0, len(plan.AffectedProjects))
	for _, id := range plan.AffectedProjects {
		if !authorizedProjects[id] {
			return specTransferError("write-authorization-required")
		}
		if resolver.Authorize != nil && !resolver.Authorize(id) {
			return specTransferError("unauthorized-project")
		}
		store, err := resolver.Roots.StoreFor(id)
		if err != nil {
			return specTransferError("unavailable-project")
		}
		store.Federation.ProjectID = id
		if FilesOrNative(store.FS).Preview() != nil {
			return governanceGuardError(ErrGovernanceWriteGuardUnsupported, operation, id, errors.New("spec transfer writes require native Files"))
		}
		stores = append(stores, store)
	}
	return WithGovernanceWriteGuard(operation, stores, func(guarded []Store) error {
		guardedByProject := make(map[string]Store, len(plan.AffectedProjects))
		for i, id := range plan.AffectedProjects {
			guardedByProject[id] = guarded[i]
		}
		guardedResolver := resolver
		guardedResolver.Roots = resolver.Roots.withGovernanceStores(guardedByProject)
		guardedResolver.FS = nil
		guardedResolver.snapshots = nil
		return callback(guardedResolver)
	})
}

func cleanTransferRelative(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// lockTransferSpecs takes the lifecycle lock of the transferred spec in the
// source and the destination project, in canonical order (root path, then
// slug), after the root locks. Lifecycle locks never wait, so a held lock is
// refused as concurrent-lifecycle-writer instead of interleaving with a start
// or a close of the same spec.
func lockTransferSpecs(stores map[string]Store, plan SpecTransferPlan) (func(), error) {
	var targets []fedcap.Target
	for _, ref := range []ArtifactRef{plan.Source, plan.Destination} {
		if store, ok := stores[ref.Project]; ok && ref.Slug != "" {
			targets = append(targets, fedcap.Target{Root: store.Root, Slug: ref.Slug})
		}
	}
	return fedcap.LockSpecs(targets, func(root, slug string) (func(), error) {
		unlock, err := LockSpecLifecycle(root, slug, "transfer.apply")
		var held *StartLockError
		if errors.As(err, &held) {
			return nil, fmt.Errorf("%w: %s %s", specTransferError("concurrent-lifecycle-writer"), held.State, held.Reason)
		}
		return unlock, err
	})
}

// errFileLockUnsupported is the lock of a platform that has none: waiting
// cannot help, so a caller fails at once with this cause.
var errFileLockUnsupported = errors.New("transfer locking unsupported on this platform")
