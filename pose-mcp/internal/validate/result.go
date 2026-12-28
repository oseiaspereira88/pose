package validate

// checkOutcome vocabulary keeps POSE semantics distinguishable (R3):
// "fail" = the tool ran and failed; "error" = infrastructure failure (the
// tool could not run); "skipped" = deterministic selection with a reason.
type CheckResult struct {
	ID              string            `json:"id"` // <module>/<stack>/<name> — stable
	Module          string            `json:"module"`
	Stack           string            `json:"stack"`
	Name            string            `json:"name"`
	Program         string            `json:"program"`
	Args            []string          `json:"args,omitempty"`
	Env             map[string]string `json:"env,omitempty"` // configured only, secret values redacted
	Severity        string            `json:"severity"`      // required | optional
	EvidenceClass   string            `json:"evidence_class,omitempty"`
	Outcome         string            `json:"outcome"` // pass | fail | error | skipped
	SkipReason      string            `json:"skip_reason,omitempty"`
	ExitCode        *int              `json:"exit_code,omitempty"`
	DurationSeconds float64           `json:"duration_seconds"`
	Output          string            `json:"output,omitempty"` // bounded tail, redacted
	// Runtime guardrails (spec pose-validation-runtime-guardrails), additive:
	LimitState string `json:"limit_state,omitempty"` // timeout | output-limit | cancelled | no-tests
	Isolation  string `json:"isolation,omitempty"`   // required = delegated to Harness
	// A carried result is the base's, run at CarriedFrom (spec
	// pose-validate-carries-unchanged-checks R4).
	CarriedFrom        string `json:"carried_from,omitempty"`
	CarriedGeneratedAt string `json:"carried_generated_at,omitempty"`
	// A derived result is the slices' of the same run, named here: they ran
	// and passed every test the check selects (spec
	// pose-validate-derives-integration-checks R4).
	DerivedFrom []string `json:"derived_from,omitempty"`
}

type CarryRecord struct {
	Used     bool              `json:"used"`
	Reason   string            `json:"reason,omitempty"`
	BaseHead string            `json:"base_head,omitempty"`
	Changed  int               `json:"changed"`
	Selected map[string]string `json:"selected,omitempty"`
}

type RunResult struct {
	SchemaVersion      int               `json:"schema_version"`
	GeneratedAt        string            `json:"generated_at"`
	Mode               string            `json:"mode"`
	StackFilter        string            `json:"stack_filter,omitempty"`
	ModuleFilter       string            `json:"module_filter,omitempty"`
	GitHead            string            `json:"git_head,omitempty"`
	MatrixSHA256       string            `json:"matrix_sha256,omitempty"`
	ProvenanceDigest   string            `json:"provenance_digest,omitempty"`
	ScopeProvenance    map[string]string `json:"scope_provenance,omitempty"`
	MaterialProvenance map[string]string `json:"material_provenance,omitempty"`
	// EngineVersion and Carry let a later run judge this one as a base (spec
	// pose-validate-carries-unchanged-checks R2, R5).
	EngineVersion string       `json:"engine_version,omitempty"`
	Carry         *CarryRecord `json:"carry,omitempty"`
	// MaterialClean says the working copy matched HEAD in material paths when
	// the run started and still did when it ended, so the run validated the
	// commit it records. Only such a run can be a carry base (R2).
	MaterialClean bool `json:"material_clean,omitempty"`
	// Cancelled records a run a signal stopped, whatever its checks recorded.
	Cancelled bool `json:"cancelled,omitempty"`
	// Jobs is how many checks ran at once; WallSeconds the run's elapsed time
	// (spec pose-validate-concurrent-steps R3–R4).
	Jobs int `json:"jobs,omitempty"`
	// JobsSource says where Jobs came from: the flag, machine.jobs, auto or
	// --verbose (spec pose-machine-use-settings R4).
	JobsSource  string  `json:"jobs_source,omitempty"`
	WallSeconds float64 `json:"wall_seconds,omitempty"`
	// Outcome semantics (R3): fail = required check failed; partial =
	// tolerated (optional or infra-only) failures; pass = everything green.
	Outcome string        `json:"outcome"`
	Counts  RunCounts     `json:"counts"`
	Checks  []CheckResult `json:"checks"`
}

type RunCounts struct {
	Executed       int `json:"executed"`
	Passed         int `json:"passed"`
	Failed         int `json:"failed"`
	OptionalFailed int `json:"optional_failed"`
	Errored        int `json:"errored"`
	Skipped        int `json:"skipped"`
	Carried        int `json:"carried,omitempty"`
}
