package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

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
	{Key: SettingFlowPolicy, Kind: SettingKindEnum, Default: "sequential", Allowed: []string{"sequential", "batched", "continuous"}, DescriptionEN: "review scheduling policy", Reference: "Values: sequential, batched or continuous. Sequential and continuous retain full gates. Batched uses deferred gates. Setting either flow.policy or gates.mode replaces the other spelling. Inconsistent overrides are refused. Dispatch stays manual."},
	{Key: SettingFlowAge, Kind: SettingKindInt, Default: "7", Min: 1, DescriptionEN: "oldest batch age warning in days", Reference: "Values: positive integer days. Batched review counts full days from the oldest in-progress creation date. An older batch produces a warning and permits starts."},
	{Key: SettingFlowWIP, Kind: SettingKindInt, Default: "5", Min: 1, DescriptionEN: "continuous review queue warning threshold", Reference: "Values: positive integer. Continuous review warns above this many in-progress specs with all tasks checked. The queue is advisory and does not grant start authorization."},
	{
		Key: SettingCIObservation, Kind: SettingKindEnum, Default: CIObservationWatch, Allowed: []string{CIObservationWatch, CIObservationSkip},
		DescriptionEN: "whether publication watches CI for the pushed commit or finishes immediately after push",
		Reference: `Values: watch or skip.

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

// ProjectSettings is the settings file.
type ProjectSettings struct {
	SchemaVersion int                        `json:"schema_version"`
	Comment       string                     `json:"_comment,omitempty"`
	Values        map[string]json.RawMessage `json:"values,omitempty"`
	// source is the settings file as the project's layout places it.
	source string
}

// SettingsPath is the settings file of root.
func SettingsPath(root string) string {
	return filepath.Join(InstancePath(root, "policy"), SettingsPolicyFile)
}

// LoadProjectSettingsIn reads the settings file; an absent file is empty
// settings, every value its default.
func LoadProjectSettingsIn(files Files, root string) (ProjectSettings, error) {
	raw, exists, err := readSettingsRaw(files, root)
	if err != nil {
		return ProjectSettings{}, err
	}
	source := InstanceRel(root, "policy/"+SettingsPolicyFile)
	if !exists {
		return ProjectSettings{SchemaVersion: 1, source: source}, nil
	}
	settings, err := decodeProjectSettings(raw)
	settings.source = source
	return settings, err
}

// settingsMaxBytes bounds the settings file read.
const settingsMaxBytes = 1 << 20

// readSettingsRaw reads the settings file inside the project: its directory
// stays inside the root, and only a regular file of bounded size is read
// (batch review settings-path-escape, settings-unbounded-read).
func readSettingsRaw(files Files, root string) ([]byte, bool, error) {
	files = FilesOrNative(files)
	// On the disk the policy directory is opened from the project root
	// without following a link, and the file is read through that handle,
	// its type and size from the opened descriptor (spec
	// pose-instance-io-is-bound-to-the-checked-object R1–R3).
	if IsNativeFiles(files) {
		dir, err := OpenInstanceDir(root, InstanceRel(root, "policy"), false)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
		}
		defer dir.Close()
		raw, _, exists, err := ReadRegularIn(dir, filepath.Base(SettingsPath(root)), settingsMaxBytes)
		if !exists {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
		}
		return raw, true, nil
	}
	if err := ValidateArtifactPathIn(files, root, InstanceRel(root, "policy"), true); err != nil {
		if _, statErr := files.Lstat(InstancePath(root, "policy")); errors.Is(statErr, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	path := SettingsPath(root)
	// Through a governance read view over the disk, the value is read once,
	// through the confined descriptor, and those bytes are the view's
	// capture: the capture is of the checked object (batch round 24, N1).
	if c, ok := files.(confinedCapture); ok && IsNativeFiles(c.UnderlyingFiles()) {
		raw, exists, err := readSettingsConfined(root)
		if err != nil || !exists {
			if !exists && err == nil {
				// The absence is observed through the view, as before; an
				// observation that fails for any other reason is an error,
				// never default settings (batch round 26,
				// Round7-settings-error).
				if _, lerr := files.Lstat(path); lerr == nil {
					return nil, false, fmt.Errorf("pose: %s changed while it was read", SettingsPolicyFile)
				} else if !errors.Is(lerr, fs.ErrNotExist) {
					return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, lerr)
				}
			}
			return nil, false, err
		}
		if err := c.CaptureConfined(path, raw.bytes, raw.info); err != nil {
			return nil, false, err
		}
		return raw.bytes, true, nil
	}
	info, err := files.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	if !info.Mode().IsRegular() || info.Size() > settingsMaxBytes {
		return nil, false, fmt.Errorf("pose: %s is not a regular file of at most %d bytes", SettingsPolicyFile, settingsMaxBytes)
	}
	// The limit holds while reading, not only at the preflight: a file that
	// grows after it is never read past the bound (batch review round 6,
	// settings-read-preflight-is-not-an-opening-bound).
	f, err := files.Open(path)
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	raw, err := io.ReadAll(io.LimitReader(f, settingsMaxBytes+1))
	f.Close()
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	if len(raw) > settingsMaxBytes {
		return nil, false, fmt.Errorf("pose: %s exceeds %d bytes", SettingsPolicyFile, settingsMaxBytes)
	}
	return raw, true, nil
}

// confinedCapture is a Files that records bytes read through a confined
// descriptor as its capture (a governance read view).
type confinedCapture interface {
	UnderlyingFiles() Files
	CaptureConfined(name string, raw []byte, info fs.FileInfo) error
}

type confinedRead struct {
	bytes []byte
	info  fs.FileInfo
}

// readSettingsConfined reads the settings through the policy directory
// opened from the project root without following a link.
func readSettingsConfined(root string) (confinedRead, bool, error) {
	dir, err := OpenInstanceDir(root, InstanceRel(root, "policy"), false)
	if errors.Is(err, fs.ErrNotExist) {
		return confinedRead{}, false, nil
	}
	if err != nil {
		return confinedRead{}, false, fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	defer dir.Close()
	raw, info, exists, err := ReadRegularIn(dir, filepath.Base(SettingsPath(root)), settingsMaxBytes)
	if !exists {
		return confinedRead{}, false, nil
	}
	if err != nil {
		return confinedRead{}, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	return confinedRead{bytes: raw, info: info}, true, nil
}

func decodeProjectSettings(raw []byte) (ProjectSettings, error) {
	// A key given twice is refused: the last would silently win (batch
	// review settings-duplicate-key).
	if key, found := findDuplicateJSONKey(raw); found {
		return ProjectSettings{}, fmt.Errorf("pose: %s gives %q more than once", SettingsPolicyFile, key)
	}
	var settings ProjectSettings
	if err := DecodeStrictJSON(raw, &settings); err != nil {
		return ProjectSettings{}, fmt.Errorf("pose: %s is not a settings document: %w", SettingsPolicyFile, err)
	}
	if settings.SchemaVersion != 1 {
		return ProjectSettings{}, fmt.Errorf("pose: %s schema_version %d is not supported (want 1)", SettingsPolicyFile, settings.SchemaVersion)
	}
	return settings, nil
}

// LoadProjectSettings reads the settings file from disk.
func LoadProjectSettings(root string) (ProjectSettings, error) {
	return LoadProjectSettingsIn(nil, root)
}

// ParseSettingValue checks text against the setting's kind and returns the
// JSON value to store.
func ParseSettingValue(def SettingDefinition, text string) (json.RawMessage, error) {
	switch def.Kind {
	case SettingKindEnum:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		return nil, fmt.Errorf("pose: %s must be one of %s, not %q", def.Key, strings.Join(def.Allowed, ", "), boundedSettingText(text))
	case SettingKindInt:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return nil, fmt.Errorf("pose: %s must be an integer, not %q", def.Key, boundedSettingText(text))
		}
		if n < def.Min {
			return nil, fmt.Errorf("pose: %s must be at least %d, not %d", def.Key, def.Min, n)
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	case SettingKindEnumOrInt:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < def.Min {
			return nil, fmt.Errorf("pose: %s must be one of %s or an integer of at least %d, not %q", def.Key, strings.Join(def.Allowed, ", "), def.Min, boundedSettingText(text))
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	case SettingKindEnumOrPrefixed:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		if id, ok := strings.CutPrefix(text, def.Prefix); ok && def.Prefix != "" && settingPrefixedIdentifier.MatchString(id) {
			raw, _ := json.Marshal(text)
			return raw, nil
		}
		return nil, fmt.Errorf("pose: %s must be one of %s or %s<id> (letters, digits, dots, dashes, underscores), not %q", def.Key, strings.Join(def.Allowed, ", "), def.Prefix, boundedSettingText(text))
	case SettingKindGlobs:
		globs, err := ParseSurfaceGlobs(text)
		if err != nil {
			return nil, fmt.Errorf("pose: %s: %w", def.Key, err)
		}
		raw, _ := json.Marshal(globs)
		return raw, nil
	case SettingKindActivitySinks:
		sinks, err := ParseActivitySinks(text)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(activitySinksText(sinks)), nil
	}
	return nil, fmt.Errorf("pose: %s has an unknown kind %q", def.Key, def.Kind)
}

// settingText is the text form of a stored value, validated.
func settingText(def SettingDefinition, raw json.RawMessage) (string, error) {
	var text string
	// JSON null decodes into a Go string without error: it is reported as
	// the null it is, never as an empty string the operator stored (batch
	// round 28, GroupsNullDiagnostic).
	if string(bytes.TrimSpace(raw)) == "null" {
		return "", fmt.Errorf("pose: %s in %s is null, not a value of kind %s", def.Key, SettingsPolicyFile, def.Kind)
	}
	switch def.Kind {
	case SettingKindEnum, SettingKindEnumOrPrefixed:
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a string", def.Key, SettingsPolicyFile)
		}
	case SettingKindActivitySinks, SettingKindGlobs:
		// The stored value is the array itself, never a string holding one.
		if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '[' {
			return "", fmt.Errorf("pose: %s in %s is not a JSON array", def.Key, SettingsPolicyFile)
		}
		text = string(bytes.TrimSpace(raw))
	case SettingKindInt:
		// An integer is a JSON number, never a string holding one (batch
		// review settings-quoted-integer).
		if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] == '"' {
			return "", fmt.Errorf("pose: %s in %s is not a number", def.Key, SettingsPolicyFile)
		}
		var n json.Number
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&n); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a number", def.Key, SettingsPolicyFile)
		}
		text = n.String()
	case SettingKindEnumOrInt:
		if err := json.Unmarshal(raw, &text); err == nil {
			// A string is one of the words; a number is a JSON number, never
			// a string holding one, as for an int setting (batch round 27,
			// F1).
			word := false
			for _, allowed := range def.Allowed {
				word = word || text == allowed
			}
			if _, err := strconv.Atoi(strings.TrimSpace(text)); !word && def.QuotedNumber && err == nil {
				word = true
			}
			if !word {
				return "", fmt.Errorf("pose: %s in %s must be one of %s or a JSON number, not the string %q", def.Key, SettingsPolicyFile, strings.Join(def.Allowed, ", "), boundedSettingText(text))
			}
		} else {
			var n json.Number
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&n); err != nil {
				return "", fmt.Errorf("pose: %s in %s is neither a word nor a number", def.Key, SettingsPolicyFile)
			}
			text = n.String()
		}
	}
	if _, err := ParseSettingValue(def, text); err != nil {
		return "", fmt.Errorf("%w (in %s)", err, SettingsPolicyFile)
	}
	return text, nil
}

// SettingValue is a setting as resolved for a project.
type SettingValue struct {
	SettingDefinition
	Value string `json:"value"`
	// Source is "default" or the settings file.
	Source string `json:"source"`
}

// Resolve returns the value of key: the file's when set and valid, the
// default when unset. An invalid stored value is an error, never the default.
func (settings ProjectSettings) Resolve(key string) (SettingValue, error) {
	if flowAlias(key) != "" {
		return settings.resolveFlow(key)
	}
	return settings.resolveDirect(key)
}
func (settings ProjectSettings) resolveDirect(key string) (SettingValue, error) {
	def, ok := LookupSetting(key)
	if !ok {
		return SettingValue{}, fmt.Errorf("pose: unknown setting %q; settings: %s", key, strings.Join(settingKeys(), ", "))
	}
	raw, set := settings.Values[key]
	if !set {
		return SettingValue{SettingDefinition: def, Value: def.Default, Source: "default"}, nil
	}
	text, err := settingText(def, raw)
	if err != nil {
		return SettingValue{}, err
	}
	// The source is where the layout puts the file (batch round 14, N504).
	source := settings.source
	if source == "" {
		source = ".pose/policy/" + SettingsPolicyFile
	}
	return SettingValue{SettingDefinition: def, Value: text, Source: source}, nil
}

func settingKeys() []string {
	keys := []string{}
	for _, def := range SettingDefinitions() {
		keys = append(keys, def.Key)
	}
	return keys
}

// Problems reports the keys the engine does not know (warnings) and the
// stored values it cannot read (errors).
func (settings ProjectSettings) Problems() (unknown []string, invalid []error) {
	for key := range settings.Values {
		if _, ok := LookupSetting(key); !ok {
			unknown = append(unknown, key)
			continue
		}
		if _, err := settings.Resolve(key); err != nil {
			invalid = append(invalid, err)
		}
	}
	sort.Strings(unknown)
	sort.Slice(invalid, func(i, j int) bool { return invalid[i].Error() < invalid[j].Error() })
	return unknown, invalid
}

// WithValue returns settings with key set to raw, or removed when raw is nil.
func (settings ProjectSettings) WithValue(key string, raw json.RawMessage) ProjectSettings {
	values := map[string]json.RawMessage{}
	for k, v := range settings.Values {
		values[k] = v
	}
	if alias := flowAlias(key); alias != "" {
		delete(values, alias)
	}
	if raw == nil {
		delete(values, key)
	} else {
		values[key] = raw
	}
	settings.Values = values
	if settings.SchemaVersion == 0 {
		settings.SchemaVersion = 1
	}
	return settings
}

// UpdateProjectSettings changes the settings file by change, publishing only
// over the bytes it read and reading again when another writer got there
// first, so concurrent changes of different keys both stand (batch review
// settings-lost-update).
func UpdateProjectSettings(root string, change func(ProjectSettings) ProjectSettings) error {
	// The policy directory's existing ancestors are checked before anything
	// is created (batch review round 6, settings-mkdir-before-confinement).
	if err := ancestorsInsideProject(root, InstanceRel(root, "policy")); err != nil {
		return fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	// One writer at a time: the read, the change and the publication happen
	// under the settings lock (settings-update-has-no-writer-lock).
	release, err := lockInstanceFile(root, "settings.lock")
	if err != nil {
		return err
	}
	defer release()
	for attempt := 0; attempt < 8; attempt++ {
		raw, exists, err := readSettingsRaw(nil, root)
		if err != nil {
			return err
		}
		settings := ProjectSettings{SchemaVersion: 1}
		if exists {
			if settings, err = decodeProjectSettings(raw); err != nil {
				return err
			}
		}
		next := change(settings)
		if next.SchemaVersion == 0 {
			next.SchemaVersion = 1
		}
		data, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return err
		}
		// What is published can be read back (settings-publisher-can-exceed-reader-limit).
		if len(data)+1 > settingsMaxBytes {
			return fmt.Errorf("pose: %s would exceed %d bytes", SettingsPolicyFile, settingsMaxBytes)
		}
		// The publication goes through the directory handle that was
		// checked: the bytes it replaces are read again through it, and the
		// staging file and the rename stay in that directory whatever its
		// path names by then (batch round 28, IO9SettingsPublication).
		dir, err := OpenInstanceDir(root, InstanceRel(root, "policy"), true)
		if err != nil {
			return fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
		}
		name := filepath.Base(SettingsPath(root))
		current, currentInfo, present, rerr := ReadRegularIn(dir, name, settingsMaxBytes)
		if rerr != nil {
			dir.Close()
			return rerr
		}
		if present != exists || !bytes.Equal(current, raw) {
			dir.Close()
			continue
		}
		// A replacement keeps the file's own permissions, taken from the
		// descriptor the bytes were read through, not from a later look at
		// the name: a restrictive settings file is not widened (batch round
		// 14, N511; batch round 30, IO11Mode).
		mode := os.FileMode(0o644)
		if present && currentInfo != nil {
			mode = currentInfo.Mode().Perm()
		}
		// Published only over the bytes read: an edit made while the new
		// bytes were staged is read again, never overwritten (batch round
		// 30, IO11Conflict).
		err = PublishInExpecting(dir, name, append(data, '\n'), mode, ExpectBytes(raw, exists))
		dir.Close()
		if errors.Is(err, ErrPublishConflict) {
			continue
		}
		return err
	}
	return fmt.Errorf("pose: %s kept changing while it was updated; try again", SettingsPolicyFile)
}

// duplicateJSONKey returns a key an object of raw gives twice, or "".
func duplicateJSONKey(raw []byte) string {
	key, _ := findDuplicateJSONKey(raw)
	return key
}

// findDuplicateJSONKey reports whether an object of raw gives a key twice,
// and which: an empty key repeated is a duplicate too, never the "none"
// answer (batch round 15, settings N601).
func findDuplicateJSONKey(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	// The document's own fields are matched by Go's decoder without case,
	// by Unicode simple folding, so two spellings of one field collide;
	// keys below them (the values map) are matched exactly, so only an exact
	// repeat collides there (batch review round 10, N1, N2).
	var walk func(fold bool) (string, bool)
	walk = func(fold bool) (string, bool) {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch d := tok.(type) {
		case json.Delim:
			switch d {
			case '{':
				seen := map[string]bool{}
				for dec.More() {
					keyTok, err := dec.Token()
					if err != nil {
						return "", false
					}
					key, _ := keyTok.(string)
					identity := key
					if fold {
						identity = simpleFoldKey(key)
					}
					if seen[identity] {
						return key, true
					}
					seen[identity] = true
					if dup, found := walk(false); found {
						return dup, true
					}
				}
				_, _ = dec.Token()
			case '[':
				for dec.More() {
					if dup, found := walk(false); found {
						return dup, true
					}
				}
				_, _ = dec.Token()
			}
		}
		return "", false
	}
	return walk(true)
}

// simpleFoldKey maps each rune to the smallest rune of its Unicode simple
// folding orbit, the equivalence encoding/json uses to match field names.
func simpleFoldKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if f < least {
				least = f
			}
		}
		b.WriteRune(least)
	}
	return b.String()
}

// WriteProjectSettings replaces the settings through the bounded, confined
// and serialized update path (batch round 14, N513).
func WriteProjectSettings(root string, settings ProjectSettings) error {
	return UpdateProjectSettings(root, func(ProjectSettings) ProjectSettings { return settings })
}

// DeferredGatesStatus is what the deferred-gates mode reports.
type DeferredGatesStatus struct {
	Mode    string   `json:"mode"`
	Ceiling int      `json:"batch_ceiling"`
	Waiting []string `json:"waiting,omitempty"`
	Due     bool     `json:"batch_due"`
	// Review is how the waiting specs are reviewed (R3, R4).
	Review *DeferredReviewMode `json:"review,omitempty"`
}

// DeferredReviewMode is the review mode of the deferred gates: the setting,
// the mode to use, and whether the person accepts it first.
type DeferredReviewMode struct {
	Setting         string `json:"setting"`
	Mode            string `json:"mode"`
	NeedsAcceptance bool   `json:"needs_acceptance"`
	Reason          string `json:"reason"`
	Grouping        string `json:"grouping"`
	// Groups, under accumulation, are the waiting specs in the order they
	// accumulated, up to the ceiling, in groups of at most
	// review.batch_group_max_members; the caller dispatches them (review
	// round 1, F7; batch round 38, Fit116).
	Groups [][]string `json:"groups,omitempty"`
}

// accumulationGroups cuts the specs, in accumulation order, up to ceiling,
// into groups of at most maxMembers.
func accumulationGroups(ordered []string, ceiling, maxMembers int) [][]string {
	if maxMembers < 1 {
		maxMembers = ReviewGroupMaxMembers
	}
	if ceiling > 0 && len(ordered) > ceiling {
		ordered = ordered[:ceiling]
	}
	groups := [][]string{}
	for len(ordered) > 0 {
		n := min(maxMembers, len(ordered))
		groups = append(groups, append([]string(nil), ordered[:n]...))
		ordered = ordered[n:]
	}
	return groups
}

// proposeDeferredReviewMode resolves review.deferred_mode for the waiting
// specs: auto proposes a batch when two or more specs wait, since they share
// the batch head's validation, and per-spec for one (R3).
func proposeDeferredReviewMode(setting, grouping string, waiting int) *DeferredReviewMode {
	mode := &DeferredReviewMode{Setting: setting, Mode: setting, Grouping: grouping}
	switch setting {
	case ReviewModeBatch:
		mode.Reason = "review.deferred_mode is batch"
	case ReviewModePerSpec:
		mode.Reason = "review.deferred_mode is per-spec"
	default:
		mode.NeedsAcceptance = true
		if waiting >= 2 {
			mode.Mode = ReviewModeBatch
			mode.Reason = fmt.Sprintf("%d specs wait and share the batch head's validation", waiting)
		} else {
			mode.Mode = ReviewModePerSpec
			mode.Reason = "one spec waits"
		}
	}
	return mode
}

// DeferredGates resolves the gate mode and, in deferred mode, the specs that
// wait for their batch review and closeout: the in-progress ones (D2).
func (s Store) DeferredGates(settings ProjectSettings) (DeferredGatesStatus, error) {
	mode, err := settings.Resolve(SettingGatesMode)
	if err != nil {
		return DeferredGatesStatus{}, err
	}
	ceiling, err := settings.Resolve(SettingGatesBatchCeiling)
	if err != nil {
		return DeferredGatesStatus{}, err
	}
	n, _ := strconv.Atoi(ceiling.Value)
	status := DeferredGatesStatus{Mode: mode.Value, Ceiling: n}
	if mode.Value != GateModeDeferred {
		return status, nil
	}
	if _, err := s.fsys().Stat(InstancePath(s.Root, "specs")); errors.Is(err, fs.ErrNotExist) {
		return status, nil
	}
	specs, err := s.ListSpecs("in-progress", "")
	if err != nil {
		return status, err
	}
	// Accumulation order: the oldest spec first, by creation date, then slug.
	sort.SliceStable(specs, func(i, j int) bool {
		if specs[i].CreatedAt != specs[j].CreatedAt {
			return specs[i].CreatedAt < specs[j].CreatedAt
		}
		return specs[i].Slug < specs[j].Slug
	})
	ordered := []string{}
	for _, spec := range specs {
		status.Waiting = append(status.Waiting, spec.Slug)
		ordered = append(ordered, spec.Slug)
	}
	sort.Strings(status.Waiting)
	status.Due = len(status.Waiting) > status.Ceiling
	reviewMode, err := settings.Resolve(SettingReviewDeferredMode)
	if err != nil {
		return status, err
	}
	grouping, err := settings.Resolve(SettingReviewBatchGrouping)
	if err != nil {
		return status, err
	}
	// Nothing waits: there is no review to propose (review round 1, F10).
	if len(status.Waiting) == 0 {
		return status, nil
	}
	status.Review = proposeDeferredReviewMode(reviewMode.Value, grouping.Value, len(status.Waiting))
	if status.Review.Mode == ReviewModeBatch && grouping.Value == BatchGroupingAccumulate {
		status.Review.Groups = accumulationGroups(ordered, status.Ceiling, groupMaxMembers(settings))
	}
	return status, nil
}

// ReviewBatchGroupMaxMembers resolves review.batch_group_max_members for
// root; an unreadable or invalid value is the default (spec
// pose-review-batch-groups-fit-the-workers R1).
func ReviewBatchGroupMaxMembers(root string) int {
	n, _ := ReviewBatchGroupMaxMembersChecked(root)
	return n
}

// ReviewBatchGroupMaxMembersChecked is ReviewBatchGroupMaxMembers with why
// the default was used: settings that cannot be read, or a stored cap the
// resolver rejects or that is not a positive integer (batch round 28, F3).
func ReviewBatchGroupMaxMembersChecked(root string) (int, error) {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return ReviewGroupMaxMembers, fmt.Errorf("the settings cannot be read: %w", err)
	}
	value, err := settings.Resolve(SettingReviewBatchGroupMaxMembers)
	if err != nil {
		return ReviewGroupMaxMembers, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return ReviewGroupMaxMembers, fmt.Errorf("%s is %q, not a positive integer", SettingReviewBatchGroupMaxMembers, value.Value)
	}
	return n, nil
}

func groupMaxMembers(settings ProjectSettings) int {
	value, err := settings.Resolve(SettingReviewBatchGroupMaxMembers)
	if err != nil {
		return ReviewGroupMaxMembers
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return ReviewGroupMaxMembers
	}
	return n
}

// MachineJobs resolves machine.jobs for root: the mode (auto or all) or, when
// a number is set, that number with mode "fixed". An unreadable setting is
// auto, the engine's conservative default, so a parallel command never fails
// over it; pose check reports it.
func MachineJobs(root string) (mode string, n int) {
	choice := MachineJobsIn(nil, root)
	return choice.Mode, choice.N
}

// MachineJobsChoice is machine.jobs as a command applies it: the mode (auto,
// all or fixed), the number when fixed, where it came from, and why a stored
// value was set aside (spec pose-machine-use-settings, batch review F2, F3).
type MachineJobsChoice struct {
	Mode    string
	N       int
	Source  string
	Problem string
	// FileUnreadable is set when the whole settings file, not machine.jobs,
	// was set aside (batch round 14, N105).
	FileUnreadable bool
}

// MachineJobsIn resolves machine.jobs through the operation's files. The
// value validated by Resolve is the one applied, trimmed the same way, so a
// stored value either applies or is reported as set aside.
func MachineJobsIn(files Files, root string) MachineJobsChoice {
	settings, err := LoadProjectSettingsIn(FilesOrNative(files), root)
	if err != nil {
		return MachineJobsChoice{Mode: MachineJobsAuto, Source: "default", Problem: "the settings file cannot be read: " + err.Error(), FileUnreadable: true}
	}
	value, err := settings.Resolve(SettingMachineJobs)
	if err != nil {
		return MachineJobsChoice{Mode: MachineJobsAuto, Source: "default", Problem: err.Error()}
	}
	source := "setting machine.jobs"
	if value.Source == "default" {
		source = "default"
	}
	text := strings.TrimSpace(value.Value)
	if parsed, err := strconv.Atoi(text); err == nil {
		return MachineJobsChoice{Mode: "fixed", N: parsed, Source: source}
	}
	return MachineJobsChoice{Mode: text, Source: source}
}

// ancestorsInsideProject refuses rel when one of its existing components,
// from the project root down, is a link or not a directory: nothing is
// created through it.
func ancestorsInsideProject(root, rel string) error {
	current := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%s is not a directory of the project", current)
		}
	}
	return nil
}

// boundedSettingText is a rejected value as a diagnostic shows it: at most 64
// bytes, so an oversized argument is not echoed whole (batch review round 6,
// settings-validation-echoes-rejected-values).
func boundedSettingText(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
