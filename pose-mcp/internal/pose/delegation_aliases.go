package pose

import "github.com/harne8/pose-mcp/internal/delegation"

type (
	AttemptSources             = delegation.AttemptSources
	DelegationActiveRun        = delegation.DelegationActiveRun
	DelegationAgent            = delegation.DelegationAgent
	DelegationAttempt          = delegation.DelegationAttempt
	DelegationConclusions      = delegation.DelegationConclusions
	DelegationEvent            = delegation.DelegationEvent
	DelegationMigration        = delegation.DelegationMigration
	DelegationPolicy           = delegation.DelegationPolicy
	DelegationProbe            = delegation.DelegationProbe
	DelegationRefusal          = delegation.DelegationRefusal
	DelegationRouting          = delegation.DelegationRouting
	DelegationTaskPlan         = delegation.DelegationTaskPlan
	DelegationTaskRequest      = delegation.DelegationTaskRequest
	DelegationTaskUsageError   = delegation.DelegationTaskUsageError
	ErrDelegationRefAmbiguous  = delegation.ErrDelegationRefAmbiguous
	ErrDelegationRefUnknown    = delegation.ErrDelegationRefUnknown
	Host                       = delegation.Host
	InterruptionInput          = delegation.InterruptionInput
	ModelIdentity              = delegation.ModelIdentity
	Orphan                     = delegation.Orphan
	ReviewBatchCommit          = delegation.ReviewBatchCommit
	ReviewBriefRound           = delegation.ReviewBriefRound
	ReviewBundleImplementation = delegation.ReviewBundleImplementation
	ReviewExecutionSafety      = delegation.ReviewExecutionSafety
	ReviewInterruption         = delegation.ReviewInterruption
	ReviewOpenFinding          = delegation.ReviewOpenFinding
	ReviewRun                  = delegation.ReviewRun
	ReviewRunProvenance        = delegation.ReviewRunProvenance
	ReviewRunProvenancePolicy  = delegation.ReviewRunProvenancePolicy
	ReviewThread               = delegation.ReviewThread
	ReviewerAdapter            = delegation.ReviewerAdapter
	ReviewerContainment        = delegation.ReviewerContainment
	ReviewerEffort             = delegation.ReviewerEffort
	ReviewerLimit              = delegation.ReviewerLimit
	ReviewerResume             = delegation.ReviewerResume
	ReviewerSession            = delegation.ReviewerSession
	ReviewersPolicy            = delegation.ReviewersPolicy
	TaskRuntime                = delegation.TaskRuntime
)

const (
	DelegationAbandonedCause         = delegation.DelegationAbandonedCause
	DelegationAccessFull             = delegation.DelegationAccessFull
	DelegationAccessRead             = delegation.DelegationAccessRead
	DelegationAccessSandboxed        = delegation.DelegationAccessSandboxed
	DelegationAccessWrite            = delegation.DelegationAccessWrite
	DelegationEventError             = delegation.DelegationEventError
	DelegationEventFinal             = delegation.DelegationEventFinal
	DelegationEventMessage           = delegation.DelegationEventMessage
	DelegationEventSchemaVersion     = delegation.DelegationEventSchemaVersion
	DelegationEventToolCall          = delegation.DelegationEventToolCall
	DelegationEventToolOutput        = delegation.DelegationEventToolOutput
	DelegationEventTurn              = delegation.DelegationEventTurn
	DelegationEventUsageLimit        = delegation.DelegationEventUsageLimit
	DelegationEventsClaudeStreamJSON = delegation.DelegationEventsClaudeStreamJSON
	DelegationEventsCodexJSONL       = delegation.DelegationEventsCodexJSONL
	DelegationEventsPlain            = delegation.DelegationEventsPlain
	DelegationPurposeAdjudicate      = delegation.DelegationPurposeAdjudicate
	DelegationPurposeReview          = delegation.DelegationPurposeReview
	DelegationPurposeSmoke           = delegation.DelegationPurposeSmoke
	DelegationPurposeTask            = delegation.DelegationPurposeTask
	DelegationRunning                = delegation.DelegationRunning
	DelegationStalled                = delegation.DelegationStalled
	DelegationStepOtherModel         = delegation.DelegationStepOtherModel
	DelegationStepSameModel          = delegation.DelegationStepSameModel
	DelegationStepWait               = delegation.DelegationStepWait
	ImplementationDeclared           = delegation.ImplementationDeclared
	ImplementationDetected           = delegation.ImplementationDetected
	ImplementationUnknown            = delegation.ImplementationUnknown
	ReviewInterruptionNoFinal        = delegation.ReviewInterruptionNoFinal
	ReviewInterruptionUnengaged      = delegation.ReviewInterruptionUnengaged
	ReviewRunCompleted               = delegation.ReviewRunCompleted
	ReviewRunFailed                  = delegation.ReviewRunFailed
	ReviewRunInterrupted             = delegation.ReviewRunInterrupted
	ReviewThreadContinued            = delegation.ReviewThreadContinued
)
