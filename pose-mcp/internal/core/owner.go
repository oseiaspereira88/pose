package core

import ()

// StartLockOwner identifies the process that holds a start lock, with enough
// context to tell a live owner from a dead one on the same machine: host,
// machine and boot identity, PID namespace, PID and the process start time,
// so a reused PID is not mistaken for the owner (spec
// pose-journal-checkpoint-and-lock-recovery R6). Machine and boot are
// application-specific digests, never the raw IDs. Fields a platform cannot
// observe are empty, and an owner missing them is never proven dead.
type StartLockOwner struct {
	SchemaVersion int    `json:"schema_version"`
	Resource      string `json:"resource"`
	Worktree      string `json:"worktree"`
	Operation     string `json:"operation"`
	Host          string `json:"host"`
	MachineID     string `json:"machine_id,omitempty"`
	BootID        string `json:"boot_id,omitempty"`
	PIDNamespace  string `json:"pid_namespace,omitempty"`
	PID           int    `json:"pid"`
	ProcessStart  string `json:"process_start,omitempty"`
	AcquiredAt    string `json:"acquired_at"`
	// Directory is the identity of the runtime directory a runtime owner
	// was written in: a copy of it in a later directory of the same name
	// does not fit (batch round 37, reclaims S3).
	Directory string `json:"directory,omitempty"`
}
