package core

import (
	"fmt"
	"io/fs"
)

// Files is what one operation reads and changes. Paths are OS paths; a
// relative path is taken from the working directory, as os does.
//
// The changes are distinct operations because the filesystem treats them
// differently: WriteFile overwrites in place and follows a final link, so it
// needs the file to be writable; Publish replaces the directory entry whole,
// so it replaces a link instead of writing through it and needs the directory
// to be writable; CreateExclusive refuses any existing entry, a dangling link
// included.
type Files[P, E any] interface {
	ReadFile(name string) ([]byte, error)
	Open(name string) (fs.File, error)
	Stat(name string) (fs.FileInfo, error)
	Lstat(name string) (fs.FileInfo, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Readlink(name string) (string, error)
	EvalSymlinks(name string) (string, error)

	// WriteFile is os.WriteFile.
	WriteFile(name string, data []byte, perm fs.FileMode) error
	// CreateExclusive creates name holding data, failing when any entry
	// exists there; sync makes the bytes durable before it returns.
	CreateExclusive(name string, data []byte, perm fs.FileMode, sync bool) error
	// Publish is PublishFile.
	Publish(name string, data []byte, perm fs.FileMode, class string, expect E) error
	MkdirAll(name string, perm fs.FileMode) error
	Mkdir(name string, perm fs.FileMode) error
	Remove(name string) error
	RemoveAll(name string) error
	Symlink(oldname, newname string) error

	// Preview is the preview this operation records into, nil when it
	// applies. Code that takes a lock or spawns a process asks it, because
	// neither is a file a view can stage.
	Preview() P
	// Now is the instant the operation captured, so every date it writes —
	// a policy stamp, a request id — is the same whether it applies or
	// previews.
	Clock
}

// PreviewOperation is one change a preview staged or refused, in order.
type PreviewOperation struct {
	Op        string `json:"op"`
	Path      string `json:"path"`
	Location  string `json:"location"`
	Target    string `json:"target,omitempty"`
	Class     string `json:"class,omitempty"`
	Refused   string `json:"refused,omitempty"`
	Cause     error  `json:"-"`
	Unchanged bool   `json:"unchanged,omitempty"`
}

// ReadViewMetadata identifies the inputs verified for one operation. Root
// paths are represented by digests to avoid disclosing host paths.
type ReadViewMetadata struct {
	SchemaVersion  int               `json:"schema_version"`
	ID             string            `json:"id"`
	Scope          string            `json:"scope,omitempty"`
	Freshness      string            `json:"freshness"`
	EngineVersion  string            `json:"engine_version"`
	ParserVersions map[string]string `json:"parser_versions"`
	Bindings       []ReadViewBinding `json:"bindings"`
	ObservedInputs int               `json:"observed_inputs"`
	InputBytes     int64             `json:"input_bytes"`
	Limitations    []string          `json:"limitations,omitempty"`
}

// ReadViewBinding is one authorized root in an operation's generation vector.
type ReadViewBinding struct {
	ProjectID       string `json:"project_id"`
	RootDigest      string `json:"root_digest"`
	SourceRevision  string `json:"source_revision"`
	IndexGeneration string `json:"index_generation,omitempty"`
}

// DirectoryMetadataBytes charges capture and audit for the same directory listing.
func DirectoryMetadataBytes(entries []fs.DirEntry) int64 {
	var total int64
	for _, entry := range entries {
		// Charge both the retained name and the canonical identity text, plus
		// conservative slice/string metadata overhead.
		total += int64(len(entry.Name())*2 + len(fmt.Sprintf("%s\x00%o", entry.Name(), entry.Type())) + 128)
	}
	return total
}
