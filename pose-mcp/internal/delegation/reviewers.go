package delegation

// ReviewersPolicySchemaVersion versions .pose/policy/reviewers.json.
const ReviewersPolicySchemaVersion = 1

// ReviewerAdapter is one configured reviewer command.
type ReviewerAdapter struct {
	Containment *ReviewerContainment `json:"containment,omitempty"`
	// Command is the argv; "{output}" is replaced by a file the reviewer may
	// write its final message to. The brief arrives on stdin and the working
	// directory is the disposable worktree.
	Executor         string           `json:"executor,omitempty"`
	Command          []string         `json:"command"`
	Vendor           string           `json:"vendor"`
	Model            string           `json:"model"`
	Timeout          string           `json:"timeout,omitempty"`
	MaxRunsPerBundle int              `json:"max_runs_per_bundle,omitempty"`
	Limit            *ReviewerLimit   `json:"limit,omitempty"`
	Session          *ReviewerSession `json:"session,omitempty"`
	Resume           *ReviewerResume  `json:"resume,omitempty"`
	// Events and Effort come from a delegation.json agent (schema 2); a
	// schema 1 adapter has neither, so its projection is unchanged.
	Events string          `json:"events,omitempty"`
	Effort *ReviewerEffort `json:"effort,omitempty"`
}

// ReviewersPolicy is .pose/policy/reviewers.json.
type ReviewersPolicy struct {
	Provenance    *ReviewRunProvenancePolicy `json:"provenance,omitempty"`
	SchemaVersion int                        `json:"schema_version"`
	Adapters      map[string]ReviewerAdapter `json:"adapters"`
}
