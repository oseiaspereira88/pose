# Delegated execution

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
runs probes, verifies signatures and reads review drafts. A plan cannot grant execution authority.

See pose-delegation-package and pose-delegation-routing. From the module root
run `go test ./internal/delegation` for boundary, proof and continuity tests.
