package pose

import "github.com/harne8/pose-mcp/internal/core"

type (
	OperationEffect    = core.OperationEffect
	OperationError     = core.OperationError
	OperationPending   = core.OperationPending
	OperationResult    = core.OperationResult
	OperationStep      = core.OperationStep
	OperationUncertain = core.OperationUncertain
	StartLockOwner     = core.StartLockOwner
)

const (
	OperationResultSchemaVersion = core.OperationResultSchemaVersion
	OutcomeAlreadySatisfied      = core.OutcomeAlreadySatisfied
	OutcomeBlocked               = core.OutcomeBlocked
	OutcomeCompleted             = core.OutcomeCompleted
	OutcomeConflict              = core.OutcomeConflict
	OutcomeFailed                = core.OutcomeFailed
	OutcomeInconclusive          = core.OutcomeInconclusive
	OutcomeWaiting               = core.OutcomeWaiting
)
