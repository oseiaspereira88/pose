package cli

import (
	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// patchDigestReuseDisabled is set by --no-reuse.
var patchDigestReuseDisabled delivery.ReuseBypass

// localPatchDigestCacheOptIn is held by the native pose check, the one entry
// point the local digest cache serves; artifact-check, surface-check and the
// other collectors read every patch (batch review round 3 of
// pose-delivery-contracts-wait-localized, F2).
var localPatchDigestCacheOptIn delivery.ReuseBypass

// deliveryRepository is root read through files, with the reuse this process
// allows.
func deliveryRepository(files posemodel.Files, root string) delivery.Repository {
	repo := posemodel.DeliveryRepository(files, root)
	repo.Host.NoReuse = patchDigestReuseDisabled.Load
	if posemodel.IsNativeFiles(files) && localPatchDigestCacheOptIn.Load() {
		repo.Host.Digests = posemodel.DeliveryDigestStore(root)
	}
	return repo
}

// patchRead is one read of the delivery graph. It owns its warnings: concurrent
// commands, including those reading the same worktree, never share or drain
// another read's list.
type patchRead struct{ delivery.Collector }

// collect reads the declared and observed changes, and the specs they were
// declared in.
func (op *patchRead) collect(files posemodel.Files, root string) ([]posemodel.Spec, delivery.Collection, error) {
	var specs []posemodel.Spec
	op.Repository = deliveryRepository(files, root)
	op.Repository.Host.Catalogue = func() (catalogue delivery.Catalogue, err error) {
		catalogue, specs, err = posemodel.ReadDeliveryCatalogue(files, root)
		return catalogue, err
	}
	collected, err := op.Collect()
	return specs, collected, err
}

func (op *patchRead) buildCurrentDeliveryGraphIn(files posemodel.Files, root string) (posemodel.DeliveryIntegrityGraph, error) {
	_, collected, err := op.collect(files, root)
	if err != nil {
		return posemodel.DeliveryIntegrityGraph{}, err
	}
	graph := posemodel.DeclaredDeliveryGraph(files, root, collected, op.Repository)
	return extendCurrentDeliveryGraphIn(files, root, graph)
}

// buildCurrentDeliveryGraph reads the filesystem directly.
func buildCurrentDeliveryGraph(root string) (posemodel.DeliveryIntegrityGraph, error) {
	var op patchRead
	return op.buildCurrentDeliveryGraphIn(posemodel.NativeFiles(), root)
}
