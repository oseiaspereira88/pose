# Delegated execution

ParseDelegationPolicy reads the agents a project declares; Host is what the
machine offers, given by the caller. PlanTask resolves a task into the command
it will run, and RunTask runs it: TaskRuntime names every effect it asks of the
project (where it records itself, its marker, who owns its directory, the live
file). GroupAttempts joins runs, markers and reservations into attempts, and
ResolveDelegationRef finds one by id, label or session prefix. Handoff and
resume budgets, interruption causes and refusal reasons are decided here.

Agent streams become DelegationEvent values, redacted before they are bounded.
The live writer and the recorded events use the same parsers, so their
numbering agrees. The private task history is kept per user, outside the
project, in directories no other user can write.

RouteDelegation selects among eligible agents with observed availability.
Request validates argument boundaries and provides one deadline per operation.
WithoutParentSession removes inherited session markers. SigningBytes and
ProofIdentity define distinct proof projections. DelegationWaitOutcome maps
an observed attempt to the public wait result, including exhausted resumes.

PublishTask creates attachments before the JSON record through the caller's
exclusive writer. A failure leaves the record unpublished until all referenced
attachments are present. ReadHistory orders project and private runs by time and ID while preserving
losses. ClaimContinuation releases an unrecorded marker only if its bytes
still match. FindContinuation resolves an existing successor before another
attempt can spend its budget.

TaskProcess runs the selected command with a separate bounded capture for
each stream. It checks group termination even after a successful leader.
The adapter supplies OS process-group operations, authenticates requests,
runs probes, verifies signatures, reads review drafts and dispatches reviews:
a review run needs the sealed bundle and its checkout, which this package does
not read. A plan cannot grant execution authority.

See pose-delegation-package and pose-delegation-routing. From the module root
run `go test ./internal/delegation` for boundary, proof and continuity tests.
