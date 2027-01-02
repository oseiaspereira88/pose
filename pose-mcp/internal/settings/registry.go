package settings

import (
	"regexp"
	"sort"
)

const SettingKindGlobs = "globs"
const SettingWorkContractSurfaces = "work.contract_surfaces"
const SettingActivitySinks = "activity.sinks"
const SettingKindActivitySinks = "activity-sinks"
const SettingHousekeepingUnownedRetentionHours = "housekeeping.unowned_retention_hours"
const SettingHousekeepingAutoCleanup = "housekeeping.auto_cleanup"
const AutoCleanupProven = "proven"
const AutoCleanupRetention = "retention"
const AutoCleanupOff = "off"
const ReviewerLevelVendor = "vendor"
const ReviewerLevelModel = "model"
const ReviewerLevelSession = "session"

// SettingsPolicyFile is the project settings file under .pose/policy (spec
// pose-settings-and-deferred-gates-mode).
const SettingsPolicyFile = "settings.json"

const (
	SettingCIObservation = "delivery.ci_observation"
	CIObservationWatch   = "watch"
	CIObservationSkip    = "skip"
)

// Setting kinds.
const (
	SettingKindEnum = "enum"
	SettingKindInt  = "int"
	// SettingKindEnumOrInt is one of the allowed words or an integer not below
	// the minimum (spec pose-machine-use-settings).
	SettingKindEnumOrInt = "enum-or-int"
	// SettingKindEnumOrPrefixed is one of the allowed words or the prefix
	// followed by an identifier of letters, digits, dots, dashes and
	// underscores, at most 64 (spec pose-activity-events-journal R5).
	SettingKindEnumOrPrefixed = "enum-or-prefixed"
)

// settingPrefixedIdentifier is what follows a prefixed setting's prefix.
var settingPrefixedIdentifier = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Machine-use values of machine.jobs.
const (
	MachineJobsAuto = "auto"
	MachineJobsAll  = "all"
	// ReviewBatchParallelPerGroup sets review.batch_parallel_groups to the
	// number of groups the batch was divided into (spec
	// pose-review-batch-parallelism-follows-its-groups).
	ReviewBatchParallelPerGroup = "groups"
)

// Gate modes.
const (
	GateModeFull     = "full"
	GateModeDeferred = "deferred"
)

// Review modes of the deferred gates and how batches are formed (spec
// pose-batch-review-checks-out-the-batch-head R3, R4).
const (
	ReviewModeBatch         = "batch"
	ReviewModePerSpec       = "per-spec"
	ReviewModeAuto          = "auto"
	BatchGroupingAccumulate = "accumulation"
	BatchGroupingAuto       = "auto"
)

// Registered setting keys.
const (
	SettingReviewDeferredMode  = "review.deferred_mode"
	SettingReviewBatchGrouping = "review.batch_grouping"
	SettingGatesMode           = "gates.mode"
	SettingGatesBatchCeiling   = "gates.batch_ceiling"
	SettingMachineJobs         = "machine.jobs"
	SettingMaxParallelSpecs    = "work.max_parallel_specs"
	// SettingReviewBatchParallelGroups bounds how many groups a review
	// batch dispatches at once (spec pose-review-batch-runs-groups-in-parallel R1).
	SettingReviewBatchParallelGroups = "review.batch_parallel_groups"
	// SettingReviewBatchGroupMaxMembers bounds a review group's size (spec
	// pose-review-batch-groups-fit-the-workers R1).
	SettingReviewBatchGroupMaxMembers = "review.batch_group_max_members"
	SettingActivityActor              = "activity.actor"
	// SettingReviewIndependence is the reviewer independence level routing
	// tries first (spec pose-reviewer-independence-levels R2).
	SettingReviewIndependence = "review.independence_default"
	// SettingReviewSelf says whether the flow asks the implementer to review
	// its own work before the separate review (spec
	// pose-implementer-self-review R1).
	SettingReviewSelf = "review.self_review"
)

// Values of review.self_review.
const (
	SelfReviewUntilClean = "until-clean"
	SelfReviewOff        = "off"
)

// Values of activity.actor.
const (
	ActivityActorAgentOrGitName = "agent-or-git-name"
	ActivityActorPseudonym      = "pseudonym:"
)

// SettingDefinition is one registered setting. A later spec adds a setting by
// appending a definition here (D1).
type SettingDefinition struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Default string   `json:"default"`
	Allowed []string `json:"allowed,omitempty"`
	Min     int      `json:"min,omitempty"`
	// PageSummaryEN, when set, is the summary the settings page shows in
	// place of DescriptionEN, which pose settings lists unchanged.
	PageSummaryEN string `json:"-"`
	Prefix        string `json:"prefix,omitempty"`
	DescriptionEN string `json:"description"`
	// Reference is the settings page's text for the key: the values, the
	// limits, the interactions and when to change it (spec
	// pose-settings-reference-page R1).
	Reference string `json:"-"`
	// QuotedNumber keeps an enum-or-int key's earlier contract: a JSON
	// string holding an integer is read as that integer. Only machine.jobs
	// had it before quoted numbers were refused (batch round 28,
	// GroupsMachineJobsCompatibility).
	QuotedNumber bool `json:"-"`
}

var settingDefinitions = []SettingDefinition{
	{Key: SettingFlowPolicy, Kind: SettingKindEnum, Default: "sequential", Allowed: []string{"sequential", "batched", "continuous"}, DescriptionEN: "review scheduling policy", Reference: "Values: `sequential`, `batched` or `continuous`. Sequential and continuous retain full gates. Batched uses deferred gates. Setting either flow.policy or gates.mode replaces the other spelling. Inconsistent overrides are refused. Nothing is dispatched unless `pose review batch dispatch --apply` is run."},
	{Key: SettingFlowAge, Kind: SettingKindInt, Default: "7", Min: 1, DescriptionEN: "oldest batch age warning in days", Reference: "Values: positive integer days. Batched review counts full days from the oldest in-progress creation date. An older batch produces a warning and permits starts."},
	{Key: SettingFlowWIP, Kind: SettingKindInt, Default: "5", Min: 1, DescriptionEN: "continuous review queue warning threshold", Reference: "Values: positive integer. Continuous review warns above this many in-progress specs with all tasks checked. The queue is advisory and does not grant start authorization."},
	{Key: SettingFlowPriority, Kind: SettingKindInt, Default: "0", Min: 0, DescriptionEN: "spec priority at or below which a finished spec makes its batch due", Reference: "Values: integer from 0. Batched review is due for `pose review batch dispatch` as soon as a finished spec has a `priority` at or below this number, whatever the size and age of the batch. Lower means more urgent. A spec without a priority never makes the batch due."},
	{
		Key: SettingCIObservation, Kind: SettingKindEnum, Default: CIObservationWatch, Allowed: []string{CIObservationWatch, CIObservationSkip},
		DescriptionEN: "whether publication watches CI for the pushed commit or finishes immediately after push",
		Reference: "Values: `watch` or `skip`." + `

Watch follows GitHub Actions runs for the exact pushed commit using the authenticated GitHub CLI. A failed run fails publication after the push. Skip makes no CI request.

Interactions: both modes run the same local gates. A successful push alone supplies no CI evidence.

When to change: choose skip when a separate process monitors CI. Include the reported observation in the delivery closeout.`,
	},
	{
		Key: SettingGatesMode, Kind: SettingKindEnum, Default: GateModeFull, Allowed: []string{GateModeFull, GateModeDeferred},
		DescriptionEN: "full runs every gate per spec; deferred lets in-progress specs wait for a batch review and closeout",
		Reference: `Values: ` + "`" + `full` + "`" + ` or ` + "`" + `deferred` + "`" + `.

` + "`" + `full` + "`" + ` runs every gate when each spec closes: its own review, validation and closeout. ` + "`" + `deferred` + "`" + ` lets a spec stay ` + "`" + `in-progress` + "`" + ` after its work is done and wait for a batch review and closeout of several specs together (` + "`" + `pose review batch` + "`" + `). In deferred mode ` + "`" + `pose start` + "`" + ` also accepts a spec whose dependencies are still in progress. In every mode an approved spec closes ahead of its spec dependencies that are not done: the close records them, and ` + "`" + `pose check` + "`" + ` warns about each such dependency, naming the done specs that closed ahead of it, until it is done, and reports an error if it ends abandoned or superseded without being done.

Interactions: ` + "`" + `gates.batch_ceiling` + "`" + `, ` + "`" + `review.deferred_mode` + "`" + ` and ` + "`" + `review.batch_grouping` + "`" + ` apply only in deferred mode. ` + "`" + `pose check` + "`" + ` reports how many specs wait.

When to change: choose ` + "`" + `deferred` + "`" + ` when specs are small and frequent and one review of several is cheaper than one per spec; keep ` + "`" + `full` + "`" + ` when each spec must be closed before the next starts.`,
	},
	{
		Key: SettingGatesBatchCeiling, Kind: SettingKindInt, Default: "5", Min: 1,
		DescriptionEN: "in deferred mode, how many in-progress specs may wait before the batch closeout is due",
		Reference: `Values: an integer, at least 1.

In deferred mode, how many ` + "`" + `in-progress` + "`" + ` specs may wait. ` + "`" + `pose check` + "`" + ` warns with how many wait and this ceiling, and adds, above it, that the batch closeout is due; ` + "`" + `pose settings` + "`" + ` says the same, with the review mode and, in batch mode, how to dispatch the groups. Nothing is refused. With ` + "`" + `review.batch_grouping` + "`" + ` ` + "`" + `accumulation` + "`" + `, the deferred-mode proposal takes at most this many specs, oldest first.

Interactions: ignored in ` + "`" + `full` + "`" + ` mode.

When to change: raise it when batch reviews are run less often than specs are finished; lower it to be told sooner.`,
	},
	{
		Key: SettingMachineJobs, Kind: SettingKindEnumOrInt, Default: MachineJobsAuto, Allowed: []string{MachineJobsAuto, MachineJobsAll}, Min: 1, QuotedNumber: true,
		DescriptionEN: "how much of the machine pose validate uses: auto keeps half the cores (at most 8), all uses every core the memory allows and falls back to at most 4, and never below 1, when no memory budget can be established, a number fixes it (pose check also takes a number); --jobs and POSE_CHECK_WORKERS still win",
		Reference: `Values: ` + "`" + `auto` + "`" + `, ` + "`" + `all` + "`" + `, or an integer of at least 1.

How many parallel workers ` + "`" + `pose validate` + "`" + ` (and ` + "`" + `pose check` + "`" + `, for a number) uses. ` + "`" + `auto` + "`" + ` keeps half the cores, at most 8, and at most one worker per roughly 1.5 GiB of available memory; when the memory budget is unknown or unresolved it stays at 4 or below. ` + "`" + `all` + "`" + ` uses every core the available memory allows, at the same 1.5 GiB per worker; when no memory budget can be read, it falls back to at most 4. A number fixes it. The result is never below 1. For example, 16 CPUs with 3 GiB available give 2 workers under ` + "`" + `auto` + "`" + `, not 8.

Interactions: for ` + "`" + `pose validate` + "`" + `, ` + "`" + `--jobs` + "`" + ` on the command line wins over the setting and ` + "`" + `--verbose` + "`" + ` runs one worker; ` + "`" + `POSE_CHECK_WORKERS` + "`" + ` does not change it. For ` + "`" + `pose check` + "`" + `, the ` + "`" + `POSE_CHECK_WORKERS` + "`" + ` environment variable wins over the setting, and only a number is read from the setting: ` + "`" + `auto` + "`" + ` and ` + "`" + `all` + "`" + ` leave the check at every core the available memory affords, about 2 GiB a worker, never fewer than 8 workers (or the cores, where fewer), and that same floor (8, or the cores where fewer) when the memory budget is unknown. So ` + "`" + `machine.jobs=8` + "`" + ` with ` + "`" + `POSE_CHECK_WORKERS=1` + "`" + ` runs the check on one worker and ` + "`" + `pose validate` + "`" + ` on 8. A number may also be written as a JSON string (` + "`" + `"4"` + "`" + `), which this key alone accepts. An unreadable value is treated as ` + "`" + `auto` + "`" + `, and ` + "`" + `pose check` + "`" + ` reports it.

When to change: ` + "`" + `all` + "`" + ` on a dedicated machine with memory to spare; a small number on a shared machine, or when the validation's own processes compete for memory.`,
	},
	{
		Key: SettingReviewDeferredMode, Kind: SettingKindEnum, Default: ReviewModeAuto, Allowed: []string{ReviewModeAuto, ReviewModeBatch, ReviewModePerSpec},
		DescriptionEN: "in deferred mode, how the waiting specs are reviewed: batch at the batch head (pose delegate review --batch-head), per-spec at each spec's own head, or auto: the engine proposes one and the agent asks the person to accept it before dispatching",
		Reference: `Values: ` + "`" + `auto` + "`" + `, ` + "`" + `batch` + "`" + ` or ` + "`" + `per-spec` + "`" + `.

In deferred mode, how the waiting specs are reviewed. ` + "`" + `batch` + "`" + ` reviews them together at the batch head (` + "`" + `pose delegate review --batch-head` + "`" + `, ` + "`" + `pose review batch` + "`" + `). ` + "`" + `per-spec` + "`" + ` reviews each at its own head. ` + "`" + `auto` + "`" + ` proposes ` + "`" + `batch` + "`" + ` when two or more specs wait (they share the batch head's validation) and ` + "`" + `per-spec` + "`" + ` when one waits; the agent asks the person to accept the proposal before dispatching.

Interactions: ignored in ` + "`" + `full` + "`" + ` mode. With ` + "`" + `batch` + "`" + `, the groups the deferred mode proposes come from ` + "`" + `review.batch_grouping` + "`" + `; ` + "`" + `pose review batch prepare` + "`" + ` forms its own as ` + "`" + `pose review groups` + "`" + ` does, restricted to the specs it sealed.

When to change: set ` + "`" + `batch` + "`" + ` or ` + "`" + `per-spec` + "`" + ` to stop the agent from asking each time.`,
	},
	{
		Key: SettingReviewBatchGrouping, Kind: SettingKindEnum, Default: BatchGroupingAuto, Allowed: []string{BatchGroupingAuto, BatchGroupingAccumulate},
		DescriptionEN: "in a batch review, how the waiting specs are grouped: accumulation reviews what accumulated up to the ceiling, in groups of at most review.batch_group_max_members in order; auto takes the groups of pose review groups, judged by the agent",
		PageSummaryEN: "in deferred mode, how the proposed review groups are formed (pose settings): accumulation takes what accumulated up to the ceiling, in groups of at most review.batch_group_max_members in order; auto takes the groups of pose review groups, judged by the agent; pose review batch prepare always groups as pose review groups does",
		Reference: `Values: ` + "`" + `auto` + "`" + ` or ` + "`" + `accumulation` + "`" + `.

How the review groups the deferred mode proposes (in ` + "`" + `pose settings` + "`" + `; ` + "`" + `pose check` + "`" + ` warns only with the count, the ceiling and whether the closeout is due) are formed. ` + "`" + `accumulation` + "`" + ` takes the specs in accumulation order (oldest first, by creation date), up to ` + "`" + `gates.batch_ceiling` + "`" + `, in groups of at most ` + "`" + `review.batch_group_max_members` + "`" + `. ` + "`" + `auto` + "`" + ` takes the groups ` + "`" + `pose review groups` + "`" + ` proposes, which join two open specs when one depends on the other, or when they share at least a quarter of their declared artifacts (` + "`" + `### Artifacts` + "`" + `; paths changed but not declared do not count). A path more than a third of the open specs declare links nothing and is left out of that count, so with two open specs a path both declare does not link them in this first pass. A second pass then places each spec left alone in the group with room it has most affinity with: one point for each declared artifact in common, such a common path included, and two for each distinct word of the slug in common, counting only words of at least four letters that are not ` + "`" + `pose` + "`" + `, ` + "`" + `spec` + "`" + ` or another common word (with, from, into, read, reads, their, own); a spec with no affinity stays alone, so ` + "`" + `pose-alpha` + "`" + ` and ` + "`" + `pose-beta` + "`" + `, with no path or dependency in common, stay apart. So two open specs that share only one declared path still end up in one group, through that second pass. The agent judges the groups. ` + "`" + `pose review batch prepare` + "`" + ` always forms its groups as ` + "`" + `pose review groups` + "`" + ` does, restricted to the specs it sealed, whatever this setting or the accumulation order says.

Interactions: ` + "`" + `review.batch_group_max_members` + "`" + ` bounds both. When ` + "`" + `review.batch_parallel_groups` + "`" + ` allows more workers than there are groups, ` + "`" + `pose review batch prepare` + "`" + ` splits the largest group in two until the groups fit the workers, and says so.

When to change: ` + "`" + `accumulation` + "`" + ` for a predictable order; ` + "`" + `auto` + "`" + ` when related specs should be reviewed in the same session.`,
	},
	{
		Key: SettingActivityActor, Kind: SettingKindEnumOrPrefixed, Default: ActivityActorAgentOrGitName, Allowed: []string{ActivityActorAgentOrGitName}, Prefix: ActivityActorPseudonym,
		DescriptionEN: "who an activity event names: agent-or-git-name names the executing agent, or else the Git user name, never an email; pseudonym:<id> names that id",
		Reference: `Values: ` + "`" + `agent-or-git-name` + "`" + `, or ` + "`" + `pseudonym:<id>` + "`" + `.

Who an activity event names. ` + "`" + `agent-or-git-name` + "`" + ` names the executing agent when one is detected, or else the Git user name; never an email. ` + "`" + `pseudonym:<id>` + "`" + ` names that id in every event; the id is 1 to 64 ASCII letters, digits, dots, dashes or underscores.

Interactions: the events go to the local journal (` + "`" + `pose activity ls` + "`" + `) and to the consumers in ` + "`" + `activity.sinks` + "`" + `.

An invalid value makes ` + "`" + `pose settings get` + "`" + ` and ` + "`" + `pose settings list` + "`" + ` fail; the activity journal then names the agent or the Git name, as the default does. A Git name that holds an ` + "`" + `@` + "`" + ` is recorded as ` + "`" + `unknown` + "`" + `.

When to change: set a pseudonym when events leave the machine and the Git name should not.`,
	},
	{
		Key: SettingActivitySinks, Kind: SettingKindActivitySinks, Default: "[]",
		DescriptionEN: "the consumers the activity journal is delivered to: a JSON array of {name, url, token_env, kinds}; url is https (http only to localhost), token_env names a variable " + ActivityTokenEnvPrefix + "<NAME>, whose token is sent only to the origin the machine sets in <token_env>" + ActivityTokenOriginSuffix,
		Reference: `Values: a JSON array of ` + "`" + `{name, url, token_env, kinds}` + "`" + `; empty by default.

The consumers the activity journal is delivered to. ` + "`" + `url` + "`" + ` is ` + "`" + `https` + "`" + ` (plain ` + "`" + `http` + "`" + ` only to localhost). ` + "`" + `token_env` + "`" + ` names an environment variable that starts with ` + "`" + `POSE_ACTIVITY_TOKEN_` + "`" + `; its token is sent only to the origin the machine sets in the variable of the same name ending in ` + "`" + `_ORIGIN` + "`" + `, so a settings file cannot send a token elsewhere. ` + "`" + `kinds` + "`" + ` limits the event kinds delivered.

Limits: at most 8 sinks; each ` + "`" + `name` + "`" + ` unique, lower-case letters, digits, dots, dashes or underscores, at most 32, starting with a letter or digit; the variable is ` + "`" + `POSE_ACTIVITY_TOKEN_` + "`" + ` followed by 1 to 48 upper-case letters, digits or underscores; the URL carries no user information, query or fragment, and plain ` + "`" + `http` + "`" + ` is admitted only to ` + "`" + `localhost` + "`" + ` or a loopback address. The kinds are ` + "`" + `spec.started` + "`" + `, ` + "`" + `spec.closed` + "`" + `, ` + "`" + `review.bundle.sealed` + "`" + `, ` + "`" + `review.run.dispatched` + "`" + `, ` + "`" + `review.run.interrupted` + "`" + `, ` + "`" + `review.run.resumed` + "`" + `, ` + "`" + `review.run.concluded` + "`" + `, ` + "`" + `review.decision.recorded` + "`" + `, ` + "`" + `review.batch.prepared` + "`" + `, ` + "`" + `review.batch.ran` + "`" + `, ` + "`" + `review.batch.finished` + "`" + ` and ` + "`" + `housekeeping.leftover.collected` + "`" + `.

Interactions: an invalid value does not fall back: ` + "`" + `pose activity status` + "`" + ` and ` + "`" + `pose activity flush` + "`" + ` fail on it until it is corrected. The events name the actor ` + "`" + `activity.actor` + "`" + ` resolved when each event was recorded. A sink added later is also sent the events already in the journal, with the actor they were recorded with: setting a pseudonym does not rewrite earlier events, so inspect the journal (` + "`" + `pose activity ls` + "`" + `) before adding a sink. An omitted or empty ` + "`" + `kinds` + "`" + ` delivers every kind.

When to change: add a sink to report activity to a board or service; leave it empty to keep the journal local.`,
	},
	{
		Key: SettingWorkContractSurfaces, Kind: SettingKindGlobs, Default: "[]",
		DescriptionEN: "the instance's contract surfaces: a JSON array of path globs (`**` spans directories); pose suggest --changes recommends a spec for a change that touches one, beside the providers the pose assess integrate detectors find, and pose check warns about commits since the last release tag that touch one without a POSE-Spec line",
		Reference: `Values: a JSON array of path globs; ` + "`" + `**` + "`" + ` spans directories. Empty by default. At most 256 globs, each a relative slash path of at most 256 bytes, with no empty, ` + "`" + `.` + "`" + ` or ` + "`" + `..` + "`" + ` segment and no backslash.

The instance's contract surfaces. ` + "`" + `pose suggest --changes` + "`" + ` recommends a spec for a change that touches one, beside the providers the ` + "`" + `pose assess integrate` + "`" + ` detectors find in the file content. ` + "`" + `pose check` + "`" + ` warns about commits since the last release tag that touch one without a ` + "`" + `POSE-Spec:` + "`" + ` line.

Interactions: none with other settings. A value outside these rules, such as ` + "`" + `["../api"]` + "`" + `, is not ignored: ` + "`" + `pose suggest --changes` + "`" + ` stops with exit 1 and names the glob, so correct it to a path relative to the instance root, such as ` + "`" + `api/**` + "`" + `, or remove it.

When to change: list the schemas, public APIs and command catalogs whose change is a contract change in this project.`,
	},
	{
		Key: SettingReviewIndependence, Kind: SettingKindEnum, Default: ReviewerLevelVendor, Allowed: []string{ReviewerLevelVendor, ReviewerLevelModel, ReviewerLevelSession},
		DescriptionEN: "the reviewer independence a delegated review tries first: vendor (another vendor), model (another model of the same vendor) or session (the same model in a session other than the sealing one); routing descends one level at a time to the review.json floor, never below it, and a value below a declared floor is refused; --independence raises it for one dispatch",
		// The page says what happens to a value stored before a stronger
		// floor; the one-line description pose settings list shows does not
		// change (batch round 41, settings Ref132).
		PageSummaryEN: "the reviewer independence a delegated review tries first: vendor (another vendor), model (another model of the same vendor) or session (the same model in a session other than the sealing one); routing descends one level at a time to the review.json floor, never below it, and pose settings set refuses a value below a declared floor, while a value stored before a stronger floor was declared stays, and routing starts at that floor; --independence raises it for one dispatch",
		Reference: `Values: ` + "`" + `vendor` + "`" + `, ` + "`" + `model` + "`" + ` or ` + "`" + `session` + "`" + `.

The reviewer independence a delegated review tries first: another vendor, another model of the same vendor, or the same model in a session other than the sealing one. Routing descends one level at a time, as far as the floor ` + "`" + `review.json` + "`" + ` declares and never below it. ` + "`" + `pose settings set` + "`" + ` refuses a value below a declared floor; a value stored before a stronger floor was declared stays, and routing then starts at that floor.

Interactions: ` + "`" + `--independence` + "`" + ` raises it for one dispatch. The level reached is recorded in each run. An invalid value does not fall back: delegated review routing, ` + "`" + `--independence` + "`" + ` and the handoff stop on it until it is corrected.

When to change: ` + "`" + `model` + "`" + ` when no reviewer of another vendor is available; ` + "`" + `vendor` + "`" + ` to always try one first.`,
	},
	{
		Key: SettingReviewSelf, Kind: SettingKindEnum, Default: SelfReviewUntilClean, Allowed: []string{SelfReviewUntilClean, SelfReviewOff},
		DescriptionEN: "whether the workflows ask the implementer to review its own work, and fix what it finds, before the separate review and again after each correction: until-clean repeats until a whole pass finds nothing worth fixing, off skips it",
		Reference: `Values: ` + "`" + `until-clean` + "`" + ` or ` + "`" + `off` + "`" + `.

Whether the feature, bugfix and refactor workflows ask the implementer to review its own work before the seal, or before leaving a spec to wait for its batch, and again after each correction a separate review asks for. ` + "`" + `until-clean` + "`" + ` repeats review and fix until one pass over the whole spec finds nothing worth fixing; it has no fixed number of passes, and the agent stops and asks the person when the passes stop converging. ` + "`" + `off` + "`" + ` skips the step. ` + "`" + `pose review self <spec>` + "`" + ` shows what a pass covers and ` + "`" + `pose review self --report` + "`" + ` compares the specs that recorded one with the others.

Interactions: none with the gates. A self-review approves nothing, does not lower the reviewer floor of ` + "`" + `review.json` + "`" + `, and no seal or closeout asks for it, so whether it ran depends on the agent and on what it records.

When to change: ` + "`" + `off` + "`" + ` when changes are trivial, or when the comparison shows the passes cost more than the delegated review rounds they save.`,
	},
	{
		Key: SettingReviewBatchParallelGroups, Kind: SettingKindEnumOrInt, Default: "1", Allowed: []string{ReviewBatchParallelPerGroup}, Min: 1,
		DescriptionEN: "how many groups pose review batch run dispatches at once, or groups for one per group of the batch; conclusions, record commits and closes still happen one group at a time, in group order; --parallel lowers it for one run, never above it",
		Reference: `Values: an integer of at least 1, or ` + "`" + `groups` + "`" + `.

How many groups ` + "`" + `pose review batch run` + "`" + ` dispatches at once. ` + "`" + `groups` + "`" + ` dispatches one per group of the batch. A number above the number of groups dispatches every group at once and ends; it is not an error. Conclusions, record commits and closes still happen one group at a time, in group order.

Interactions: ` + "`" + `--parallel` + "`" + ` lowers it for one run, never above it. When it allows more workers than there are groups, ` + "`" + `pose review batch prepare` + "`" + ` splits the largest group until they fit (see ` + "`" + `review.batch_group_max_members` + "`" + `). An unreadable value is 1: ` + "`" + `pose review batch run` + "`" + ` says so in a hint, and a ` + "`" + `--parallel` + "`" + ` above 1 is refused, naming that fallback.

When to change: raise it when the reviewer's usage limits allow several sessions at once; the largest group then sets how long a round takes.`,
	},
	{
		Key: SettingReviewBatchGroupMaxMembers, Kind: SettingKindInt, Default: "6", Min: 1,
		DescriptionEN: "the most specs one review group holds, in pose review groups and in both kinds of review.batch_grouping; a group's members are reviewed one after another in one session, so the largest group sets how long a batch round takes",
		// The page names the sessions a refusal or agent change opens; the
		// one-line description pose settings list shows does not change
		// (batch round 40, settings N126).
		PageSummaryEN: "the most specs one review group holds, in pose review groups and in both kinds of review.batch_grouping; a group's members are reviewed one after another, in one session while each continuation is accepted, so the largest group sets how long a batch round takes",
		Reference: `Values: an integer, at least 1.

The most specs one review group holds, in ` + "`" + `pose review groups` + "`" + ` and in both kinds of ` + "`" + `review.batch_grouping` + "`" + `. A group's members are reviewed one after another, in one session as long as each continuation is accepted; a refused continuation or a changed agent opens another session (see Review groups in POSE.md).

Interactions: with ` + "`" + `review.batch_parallel_groups` + "`" + `, smaller groups finish a round sooner when there are workers to run them. An unreadable value, such as 0, is the default, 6: ` + "`" + `pose review groups` + "`" + ` still proposes the groups, reports the value as a problem and exits 1.

When to change: lower it when one long session is slower than several short ones, or when long sessions are refused; raise it to keep related specs together.`,
	},
	{
		Key: SettingHousekeepingUnownedRetentionHours, Kind: SettingKindInt, Default: "72", Min: 1,
		DescriptionEN: "how many hours a directory the engine left under TMPDIR without an owner file stays before pose cleanup collects it",
		Reference: `Values: an integer number of hours, at least 1; a value above 2,562,047 (the longest a duration holds) is read as 2,562,047; ` + "`" + `pose settings get` + "`" + ` shows the value as stored.

How long ` + "`" + `pose cleanup` + "`" + ` keeps a directory the engine left under TMPDIR when neither its runtime lock nor its owner says whether its run ended: a scratch directory from an older engine, or a review runtime an earlier engine created. The lock comes first, on every platform: a run, a publication's gates and the other scratch producers hold a runtime lock in their directory for their whole life and publish their owner file once they hold it. A held lock keeps the directory; a free lock with that owner published, its process no longer running, proves the run ended, and the directory is collected, as does a free lock whose owner is the collecting process itself once that process released the hold it took, while a free lock whose owner still runs keeps it; a free lock without an owner is judged by this retention, while a free lock beside an owner file that cannot be read, or names another run, keeps the directory until it is removed by hand. On Linux, macOS and Windows the free lock's owner is judged by the process start it recorded, and on Linux also by the boot and PID namespace it recorded; on other platforms such a directory is kept until it is removed by hand. Without a lock, a directory whose owner file names a process is judged by that process on Linux: kept while it runs, collected once it is gone. An owner file from an older engine that does not record the directory it was written for, lock or none, names no run of this directory: the directory is kept until it is removed by hand, even once its process is gone. Outside Linux, where the engine cannot prove a process gone, such a directory is kept until it is removed by hand, however old it is. So only a directory without an owner file, its lock free or absent, ages out, and of those not a review runtime: without an owner naming its project, its project's active runs cannot be checked, so it is kept until it is removed by hand. One more directory ages out by this retention: a review runtime whose owner is gone but whose run was interrupted and can still be resumed is kept while the retention runs, then becomes collectible. Its age counts from the newest modification anywhere in its tree, links not followed; a tree that cannot be read in full is kept.

Interactions: ` + "`" + `pose doctor` + "`" + ` counts what ` + "`" + `pose cleanup` + "`" + ` would collect. An unreadable value is the default for the batch flow; ` + "`" + `pose cleanup` + "`" + ` and ` + "`" + `pose doctor` + "`" + ` then collect, and count, nothing by age.

When to change: lower it on a machine whose TMPDIR fills quickly; raise it when runs from an older engine last longer than the retention.`,
	},
	{
		Key: SettingHousekeepingAutoCleanup, Kind: SettingKindEnum, Default: AutoCleanupProven, Allowed: []string{AutoCleanupProven, AutoCleanupRetention, AutoCleanupOff},
		DescriptionEN: "what pose review batch finish, and a prepare that finds the previous batch finished, collect on their own under TMPDIR: proven only the directories whose recorded owner is gone, retention also those without an owner past housekeeping.unowned_retention_hours, off nothing",
		// The page states the same-process exception; the one-line
		// description pose settings list shows does not change (batch
		// round 40, N120).
		PageSummaryEN: "what pose review batch finish, and a prepare that finds the previous batch finished, collect on their own under TMPDIR: proven only the directories whose recorded owner is gone, or released by the collecting process itself, retention also those without an owner past housekeeping.unowned_retention_hours, off nothing",
		Reference: `Values: ` + "`" + `proven` + "`" + `, ` + "`" + `retention` + "`" + ` or ` + "`" + `off` + "`" + `.

What the batch flow collects on its own under TMPDIR when a batch ends: ` + "`" + `pose review batch finish` + "`" + `, and ` + "`" + `pose review batch prepare` + "`" + ` when it finds the previous batch finished. ` + "`" + `proven` + "`" + ` collects only the directories whose run is proven ended: the runtime lock a run holds for its whole life is free, the owner the run published once it held it is there, and that owner's process is no longer running, or, for a directory from an earlier engine without that lock, its owner file names a process proven gone. ` + "`" + `retention` + "`" + ` also collects the directories without an owner once they are unchanged for ` + "`" + `housekeeping.unowned_retention_hours` + "`" + `, as ` + "`" + `pose cleanup --apply` + "`" + ` does. ` + "`" + `off` + "`" + ` collects nothing. A directory whose run holds its runtime lock is never collected, nor, without a runtime lock, one whose owner file names a running process or one whose state cannot be checked on this platform; with a runtime lock, a free lock with the owner published proves the run ended once the owner's process is no longer running, while a free lock whose owner still runs, as a run whose lock file was replaced, keeps the directory; in ` + "`" + `retention` + "`" + ` mode a scratch directory without an owner file is judged by its age alone, so a run that records no owner and stays quiet longer than the retention can lose its directory. Keep ` + "`" + `proven` + "`" + ` while such runs may be live. The owner is no condition where the producer is the collecting process itself, as a publication's scratch released before the collection in the same process: its free lock proves it ended once that process released the hold it took, which a replaced lock file does not fake. Whatever the mode, a review runtime is kept while its own project's active runs name it, or while that project cannot be established or its runs cannot all be read; one whose run was interrupted and can still be resumed is kept for the retention; and one whose run could not confirm its processes ended is kept until it is removed by hand. An interrupted collection is finished by the next one only on the directory it verified, while no run holds it, and only while this setting still allows what the collection stood on: a removal of a directory without an owner waits for ` + "`" + `retention` + "`" + `. Each deletion is counted once, by the collection that made it. When this setting or the retention cannot be read, the default is used and the batch result says so in its note. The batch result reports what was collected and how much it freed, and the activity journal records each removal.

Interactions: ` + "`" + `pose cleanup` + "`" + ` is unaffected and still lists and collects everything the retention allows. ` + "`" + `pose doctor` + "`" + ` warns when leftovers accumulate whatever the mode. An unreadable value is the default.

When to change: choose ` + "`" + `retention` + "`" + ` on a machine that ran an earlier engine, whose scratch directories record no owner (a review runtime without an owner naming its project is kept until it is removed by hand, whatever the mode); choose ` + "`" + `off` + "`" + ` when another tool manages TMPDIR.`,
	},
	{
		Key: SettingMaxParallelSpecs, Kind: SettingKindInt, Default: "1", Min: 1,
		DescriptionEN: "how many independent specs pose specs parallel-plan puts in one batch to implement at once",
		Reference: `Values: an integer, at least 1.

How many independent specs ` + "`" + `pose specs parallel-plan` + "`" + ` puts in one batch to implement at once. Specs that depend on each other, or declare overlapping paths, never share a batch.

Interactions: ` + "`" + `--max` + "`" + ` overrides it for one plan, above or below it. Without ` + "`" + `--max` + "`" + `, an unreadable value is 1, and the plan names why in its source of the maximum.

When to change: raise it when several agents or worktrees implement at the same time.`,
	},
}

// SettingDefinitions lists the registered settings, sorted by key.
func SettingDefinitions() []SettingDefinition {
	out := append([]SettingDefinition(nil), settingDefinitions...)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// LookupSetting returns the definition of key.
func LookupSetting(key string) (SettingDefinition, bool) {
	for _, def := range settingDefinitions {
		if def.Key == key {
			return def, true
		}
	}
	return SettingDefinition{}, false
}
