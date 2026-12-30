package pose

// .pose/project.json declares a repository's project id once, so the CLI, the
// MCP server and any checkout under any directory name resolve the same
// project (spec pose-project-identity-file). It sits after the explicit
// environment bindings and before the directory name, and an environment
// binding that disagrees with it is refused rather than silently preferred.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const ProjectFileSchemaVersion = 1

type ProjectFile struct {
	SchemaVersion int    `json:"schema_version"`
	ProjectID     string `json:"project_id"`
	Name          string `json:"name,omitempty"`
	// LayoutVersion is the instance layout (ADR instance-layout-by-purpose);
	// absent is layout 1.
	LayoutVersion int `json:"layout_version,omitempty"`
}

func projectFilePath(root string) string {
	return InstancePath(root, "project.json")
}

// ReadProjectFile returns the declared id. ok is false when the file is
// absent; err is set when it exists and does not declare a valid id, which a
// caller resolving an identity must treat as a failure, never as absence.
func ReadProjectFileIn(files Files, root string) (string, bool, error) {
	raw, err := files.ReadFile(projectFilePath(root))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	var doc ProjectFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", true, fmt.Errorf("invalid-project-id: .pose/project.json is not valid JSON: %v", err)
	}
	// Layout 2 declares schema 2 (spec pose-instance-layout-switch R7).
	if doc.SchemaVersion < ProjectFileSchemaVersion || doc.SchemaVersion > MaxInstanceSchemaVersion {
		return "", true, fmt.Errorf("invalid-project-id: .pose/project.json schema_version %d is not supported (engine reads %d to %d)", doc.SchemaVersion, ProjectFileSchemaVersion, MaxInstanceSchemaVersion)
	}
	// A declaration the layout migration wrote for an instance that had no
	// identity file names no project_id: the identity is undeclared there,
	// as with no file (spec pose-instance-layout-switch R1).
	if !declaresProjectID(raw) {
		return "", false, nil
	}
	if ValidateSlug(doc.ProjectID) != nil {
		return "", true, fmt.Errorf("invalid-project-id: .pose/project.json declares %q, which is not a valid project id", doc.ProjectID)
	}
	return doc.ProjectID, true, nil
}

// declaresProjectID reports a project file whose object has a project_id
// field.
func declaresProjectID(raw []byte) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return true
	}
	_, ok := fields["project_id"]
	return ok
}

// declaredProjectName is the name a valid .pose/project.json gives the project, else
// its id without the proj. prefix, else empty. The name lands in Markdown headings,
// so one that is not plain text on one line is not used.
func declaredProjectName(files Files, root string) string {
	id, ok, err := ReadProjectFileIn(files, root)
	if !ok || err != nil {
		return ""
	}
	var doc ProjectFile
	if raw, err := files.ReadFile(projectFilePath(root)); err == nil && json.Unmarshal(raw, &doc) == nil {
		if name := strings.TrimSpace(doc.Name); plainProjectName.MatchString(name) {
			return name
		}
	}
	return strings.TrimPrefix(id, "proj.")
}

// DeclaredDisplayNameIn is the name a valid .pose/project.json gives the
// project when it is plain text on one line, and empty otherwise: never the
// id stem, so a caller that recovered a name elsewhere keeps it (batch round
// 28, Scaffold11NameFallback).
func DeclaredDisplayNameIn(files Files, root string) string {
	if _, ok, err := ReadProjectFileIn(files, root); !ok || err != nil {
		return ""
	}
	var doc ProjectFile
	if raw, err := files.ReadFile(projectFilePath(root)); err == nil && json.Unmarshal(raw, &doc) == nil {
		if name := strings.TrimSpace(doc.Name); plainProjectName.MatchString(name) {
			return name
		}
	}
	return ""
}

var plainProjectName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} .-]*$`)

// ReadProjectFile reads and writes the filesystem directly; ReadProjectFileIn takes the
// operation's files.
func ReadProjectFile(root string) (string, bool, error) {
	return ReadProjectFileIn(NativeFiles(), root)
}

// WriteProjectFile declares id unless a file already exists, and reports
// whether it wrote. A declared identity is never rewritten: other
// repositories may already reference the project by it.
func WriteProjectFileIn(files Files, root, id, name string) (bool, error) {
	written := false
	err := withGovernanceWriteGuard(ProjectRead{Root: root, FS: files}, "project.identity.write", GuardedFiles(func(root string, files Files) error {
		var err error
		written, err = writeProjectFileIn(FilesOrNative(files), root, id, name)
		return err
	}))
	return written, err
}

// NewInstanceLayoutVersion is the layout a fresh install declares: layout 2
// once the engine's readers are ready for it, layout 1 until then.
func NewInstanceLayoutVersion() int {
	if layoutV2ReadersReady {
		return LayoutVersion2
	}
	return LayoutVersion1
}

// DeclareNewInstanceLayoutIn writes the project file of a fresh install,
// before anything else under .pose/, with its identity and the layout every
// later write resolves through (spec pose-instance-layout-docs-and-scaffold).
// An existing project file is left as it is.
func DeclareNewInstanceLayoutIn(files Files, root, id, name string, layout int) (bool, error) {
	if ValidateSlug(id) != nil {
		return false, fmt.Errorf("pose: %q is not a valid project id", id)
	}
	path := projectFilePath(root)
	// An existing declaration is validated, never taken on trust: an
	// interrupted write left by an earlier install is refused (batch review
	// F6).
	if _, err := files.Stat(path); err == nil {
		if _, _, rerr := ReadProjectFileIn(files, root); rerr != nil {
			return false, rerr
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	doc := ProjectFile{SchemaVersion: SchemaVersionOfLayout(layout), ProjectID: id, Name: name}
	if layout > LayoutVersion1 {
		doc.LayoutVersion = layout
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	if err := files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	// Created whole and only if absent: a concurrent installer never
	// replaces the first identity (batch review F6).
	if err := files.CreateExclusive(path, append(raw, '\n'), 0o644, true); err != nil {
		if errors.Is(err, os.ErrExist) {
			if _, _, rerr := ReadProjectFileIn(files, root); rerr != nil {
				return false, rerr
			}
			return false, nil
		}
		return false, err
	}
	ForgetInstanceLayoutVersion(root)
	return true, nil
}

func writeProjectFileIn(files Files, root, id, name string) (bool, error) {
	if ValidateSlug(id) != nil {
		return false, fmt.Errorf("pose: %q is not a valid project id", id)
	}
	var raw []byte
	if existing, err := files.ReadFile(projectFilePath(root)); err == nil {
		// A declaration without an identity, as the layout migration writes
		// for an instance that had none, gets the identity added and keeps
		// every other field (spec pose-instance-layout-switch R1).
		var fields map[string]json.RawMessage
		if declaresProjectID(existing) || json.Unmarshal(existing, &fields) != nil || fields == nil {
			return false, nil
		}
		fields["project_id"], _ = json.Marshal(id)
		if name != "" {
			fields["name"], _ = json.Marshal(name)
		}
		if raw, err = json.MarshalIndent(fields, "", "  "); err != nil {
			return false, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	} else if raw, err = json.MarshalIndent(ProjectFile{SchemaVersion: ProjectFileSchemaVersion, ProjectID: id, Name: name}, "", "  "); err != nil {
		return false, err
	}
	if err := files.MkdirAll(filepath.Dir(projectFilePath(root)), 0o755); err != nil {
		return false, err
	}
	if err := files.WriteFile(projectFilePath(root), append(raw, '\n'), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// WriteProjectFile reads and writes the filesystem directly; WriteProjectFileIn takes the
// operation's files.
func WriteProjectFile(root, id, name string) (bool, error) {
	return WriteProjectFileIn(NativeFiles(), root, id, name)
}
