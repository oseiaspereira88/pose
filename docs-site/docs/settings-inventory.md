# Settings and policy inventory

**Doc type:** Reference · **Applies to:** POSE development

Compare two runs with the same subject, evidence and gate. A preference
can change scheduling or presentation. A rule that changes the verdict,
the acceptable evidence or who can authorize an action belongs to policy.
Keep one-run targets and computed facts out of the registry.

Use [Settings](settings.md) for values, defaults and validation. Use
`pose settings --json` to see what this checkout resolves.

The list reports `default`, `value`, `source` and `policy_floor` for every key.
The floor is `none` without a policy minimum. For reviewer routing it is
the strongest planned level across governed scopes, or `unknown` if the
policy cannot be read. The configured value remains visible even if a
subsequent policy change raised the floor.

## Registered settings

| Key | Classification | Why the operator chooses it |
| --- | --- | --- |
| `activity.actor` | Setting | Selects a journal label. Review credentials establish authority. |
| `activity.sinks` | Setting | Selects notification destinations within transport and origin restrictions. |
| `delivery.ci_observation` | Setting | Selects whether to observe CI after push. Local gates and CI verdicts stay independent. |
| `gates.batch_ceiling` | Setting | Chooses when a waiting batch merits a warning. |
| `flow.policy` | Setting | Select sequential, batched or continuous scheduling. |
| `flow.dispatch_priority` | Setting | Let an urgent spec trigger a batch dispatch. |
| `flow.batch_max_age_days` | Setting | Warn on aging batches. |
| `flow.review_wip` | Setting | Warn on continuous review queue length. |
| `gates.mode` | Setting | Schedules gates per spec or in a deferred batch. Required evidence still applies at delivery. |
| `housekeeping.auto_cleanup` | Setting | Selects automatic collection among eligible temporary directories. A held lock protects live work. |
| `housekeeping.unowned_retention_hours` | Setting | Sets the waiting time for eligible temporary residue. It cannot expire review evidence. |
| `machine.jobs` | Setting | Budgets workers for checks that have the same acceptance criteria. |
| `review.batch_group_max_members` | Setting | Caps group size to fit review sessions. Each member keeps its own verdict. |
| `review.batch_grouping` | Setting | Chooses how to propose groups within the size cap. |
| `review.batch_parallel_groups` | Setting | Caps concurrent dispatch. A run can request fewer workers with `--parallel`. |
| `review.deferred_mode` | Setting | Selects batch or per-spec dispatch for waiting work. |
| `review.independence_default` | Setting | Chooses the first reviewer level to try above or at the policy floor. |
| `review.self_review` | Setting | Chooses whether the workflows ask the implementer to review its own work first. No gate reads the result. |
| `work.contract_surfaces` | Setting | Adds paths to advisory spec suggestions and warnings. |
| `work.max_parallel_specs` | Setting | Caps the implementation plan. Overlaps and dependencies still exclude a pair. |

## Candidates and decisions

| Source and choice | Classification | Reason and requirement |
| --- | --- | --- |
| Operator habit of skipping the CI wait after push | Setting | Choose observation timing in `pose-delivery-ci-observation-is-a-setting` R1–R3. Skipping observation supplies no CI verdict. |
| Former fixed review group size | Setting | Already covered by `review.batch_group_max_members` in `pose-review-batch-groups-fit-the-workers` R1. |
| Repeated worker overrides | Setting | Use `machine.jobs` or `review.batch_parallel_groups` as the persistent budget under `pose-machine-use-settings` R1–R3 and `pose-review-batch-runs-groups-in-parallel` R1. |
| Batch age, review queue warning and flow mode | Setting | Schedule work and report pressure under `pose-flow-policy-settings` R1–R4. |
| Runtime CPU, affinity, memory and I/O budgets | Setting | Resource ceilings belong to `pose-runtime-resource-limits-per-command` R1–R2. An interrupted check still has to pass. |
| Review independence floor, mandatory local gates, evidence expiry | Policy | Each can reject otherwise identical evidence. Keep the floor in review policy even when the routing preference changes. |
| Separate fix worktree during a review batch | Neither | `pose fixes start` isolates edits and `pose fixes publish` protects the active checkout under `pose-operator-scripts-become-verbs` R6–R8. The lane name selects a worktree for this invocation. |
| Repeated `--spec`, `--json` and `--apply` | Neither | These select a target, a caller's output format and explicit consent for one mutation. Persisting consent would make a preview unsafe. |
| Runtime compatibility and fallback after an environment change | Neither | Compute compatibility on each request. A stale binding cannot be made compatible by preference. |
