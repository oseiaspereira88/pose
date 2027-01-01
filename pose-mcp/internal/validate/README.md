# Validation

Project.Run is the use case: it pins HEAD, reads the matrix, selects or carries
modules, runs the checks and binds the result to the commit it ran on. The
caller supplies a Project with its ports and an Observer that shows the run. A
run that cannot start returns a Refusal with the stage it stopped at. In the
CLI, `validate_adapter.go` and `validate_carry.go`
supply the ports and `validate.go` reads flags and
prints.

Checkout inspects the working copy: cleanliness, submodules, links that hide a
change, the modules a range changed and the place of the carry cache.

Parse decodes the validation matrix. Select applies module overrides and
filters. SkipReason checks filesystem conditions when a step is about to
run. Limits applies the declared timeout and output defaults.

Dispatch schedules selected checks with a bounded number of workers,
an exclusive barrier and a second phase for checks derivable from recorded
slices. Its hooks connect cancellation, evidence and completion to the
caller. The scheduler uses a temporary directory for test records. Execute
shares a lock across stdout and stderr for capture and output limits.
The caller configures OS process groups and supplies progress rendering.

Plan produces ordered checks and their step count together. PlanCarry
checks the previous result and requests tree inspection before selecting
unchanged modules. Cache.Keep shares the publication lock across worktrees.
Seed selects the nearest readable ancestor. Tally records results and
invalidates material evidence on cancellation. MarshalJUnit and MarshalSARIF
produce diagnostics for the caller to export.

DuplicateCheckID and CarriedCheckIncomplete guard reuse. PublishResult
rechecks the policy path under the caller's lease, compares the opened and
named directories and passes the held directory to the promotion callback.

See pose-validate-leaves-the-cli and pose-validate-concurrent-steps.
Run `go test -race ./internal/validate` from the module root to check selection,
completion and cancellation.
