package pose

import (
	"github.com/harne8/pose-mcp/internal/delivery"
)

// The delivery graph, its change sets and the trailer log live in
// internal/delivery. These names keep the callers of this package unchanged.
const (
	DeliveryIntegritySchemaVersion      = delivery.DeliveryIntegritySchemaVersion
	DeliveryIntegrityIndexSchemaVersion = delivery.DeliveryIntegrityIndexSchemaVersion
	MaterialDigestUnreadable            = delivery.MaterialDigestUnreadable
)

type (
	ChangeSet                = delivery.ChangeSet
	DeliveryIntegrityGraph   = delivery.DeliveryIntegrityGraph
	ArtifactRemoval          = delivery.ArtifactRemoval
	DeliveryTarget           = delivery.DeliveryTarget
	DeliveryValidationResult = delivery.DeliveryValidationResult
	RoadmapCriterion         = delivery.RoadmapCriterion
	ArchivedFragment         = delivery.ArchivedFragment
	MaterialInputs           = delivery.MaterialInputs
	TreeEntry                = delivery.TreeEntry
)
