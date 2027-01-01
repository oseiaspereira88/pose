package delegation

import ()

type ReviewRunProvenance struct {
	ExecutionState        string        `json:"execution_state"`
	PlannedWireDigest     string        `json:"planned_wire_digest"`
	WireBytes             int64         `json:"wire_bytes"`
	WireComplete          bool          `json:"wire_complete"`
	SchemaVersion         int           `json:"schema_version"`
	Project               string        `json:"project"`
	Audience              string        `json:"audience"`
	WorktreeDigest        string        `json:"worktree_digest"`
	Trust                 string        `json:"trust"`
	Implementation        ModelIdentity `json:"implementation"`
	Reviewer              ModelIdentity `json:"reviewer"`
	ConfigDigest          string        `json:"config_digest"`
	CommandTemplateDigest string        `json:"command_template_digest"`
	ArgvDigest            string        `json:"argv_digest"`
	ExecutableDigest      string        `json:"executable_digest"`
	TemplateVersion       string        `json:"template_version"`
	WireDigest            string        `json:"wire_digest"`
	NotesDigest           string        `json:"notes_digest"`
	RawTranscriptDigest   string        `json:"raw_transcript_digest"`
	RawOutputDigest       string        `json:"raw_output_digest"`
	OutputSource          string        `json:"output_source"`
	OutputComplete        bool          `json:"output_complete"`
}
