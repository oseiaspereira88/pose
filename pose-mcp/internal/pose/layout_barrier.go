package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// MaxInstanceSchemaVersion is the newest instance schema this engine reads.
// Layout 2 publishes schema 2, so an engine from before layout 2, which
// refuses a schema it does not know, stops before it reads or writes a
// layout-1 path of a migrated instance (ADR instance-layout-by-purpose,
// section 5; spec pose-instance-layout-switch R7).
const MaxInstanceSchemaVersion = 2

// SchemaVersionOfLayout is the instance schema a layout carries, in
// .pose/schema-version and in the project file's schema_version.
func SchemaVersionOfLayout(layout int) int {
	if layout >= LayoutVersion2 {
		return 2
	}
	return 1
}

// InstanceSchemaVersion is the schema root's declared layout carries.
func InstanceSchemaVersion(root string) int {
	return SchemaVersionOfLayout(InstanceLayoutVersion(root))
}

// layoutMarkerPrefix opens every barrier file the migration leaves at a
// layout-1 directory's path.
const layoutMarkerPrefix = "pose-layout-2-marker: "

// layoutMarkerMaxBytes bounds a barrier file: a larger file is content, not
// a barrier.
const layoutMarkerMaxBytes = 512

// layoutMarkerBody is the barrier file's text: what it is and where the
// directory went.
func layoutMarkerBody(root, v1 string) []byte {
	return []byte(layoutMarkerPrefix + "this layout-1 directory moved to " + InstanceRel(root, v1) + "; an engine from before layout 2 cannot write here, and this engine never reads it\n")
}

// layout1Rel spells a layout-1 entry of the instance directory, which the
// resolver would map to its layout-2 place.
func layout1Rel(root, name string) string {
	return filepath.ToSlash(filepath.Join(filepath.Base(filepath.Dir(projectFilePath(root))), name))
}

// LayoutMarkerNames are the layout-1 directories of .pose/ that get a
// barrier file once layout 2 is published: every top-level directory the map
// moves elsewhere, whether or not the instance had it (R9). Files the map
// moves (docs.json), paths below a directory (indexes/x.json) and a
// directory that keeps its place (cache) get none.
func LayoutMarkerNames() []string {
	names := []string{}
	for from, to := range layoutV2Map {
		if strings.Contains(from, "/") || strings.Contains(from, ".") || from == to {
			continue
		}
		names = append(names, from)
	}
	sort.Strings(names)
	return names
}

// IsLayoutMarker reports whether the file at path is a barrier file: a
// regular file, small, that opens with the marker's prefix. Readers of a
// layout-2 instance never take it as content.
func IsLayoutMarker(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > layoutMarkerMaxBytes {
		return false
	}
	raw, err := os.ReadFile(path)
	return err == nil && bytes.HasPrefix(raw, []byte(layoutMarkerPrefix))
}

// EnsureLayoutBarrier makes a layout-2 instance refuse engines from before
// layout 2: .pose/schema-version says 2, and every layout-1 directory path
// holds a barrier file, so such an engine can neither pass its schema check
// nor create the directory it would write into (spec
// pose-instance-layout-switch R7, R9). It is idempotent: the migration calls
// it after publishing layout 2, and `pose update` calls it again, which
// completes a barrier an interrupted migration left partial. Call it under
// the governance write guard. A layout-1 path that still holds content is
// left alone and reported.
func EnsureLayoutBarrier(root string) ([]string, error) {
	if InstanceLayoutVersion(root) < LayoutVersion2 {
		return nil, errors.New("pose: the layout barrier is for a layout-2 instance")
	}
	pose := filepath.Dir(projectFilePath(root))
	// An instance migrated before the barrier declared layout 2 with schema
	// 1: its declaration gets schema 2, its other fields kept.
	if declared, err := declaredProjectSchema(root); err != nil {
		return nil, err
	} else if declared != SchemaVersionOfLayout(LayoutVersion2) {
		project, err := readProjectDocument(root)
		if err != nil {
			return nil, err
		}
		raw, err := layoutDeclarationCandidate(project)
		if err != nil {
			return nil, err
		}
		if err := publishSharedLayoutFile(projectFilePath(root), raw); err != nil {
			return nil, err
		}
		ForgetInstanceLayoutVersion(root)
	}
	if err := publishSharedLayoutFile(InstancePath(root, "schema-version"), []byte(strconv.Itoa(SchemaVersionOfLayout(LayoutVersion2))+"\n")); err != nil {
		return nil, fmt.Errorf("pose: %s cannot be written: %w", InstanceRel(root, "schema-version"), err)
	}
	left := []string{}
	for _, name := range LayoutMarkerNames() {
		path := filepath.Join(pose, name)
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return left, err
		case IsLayoutMarker(path):
			continue
		case info.IsDir() && name == "transfers" && onlyTheLayout1Lock(path):
			// The layout-1 writer lock outlives the migration that held it;
			// with layout 2 published, no writer of this engine takes it.
			if err := os.Remove(filepath.Join(path, ".authority-transfer.lock")); err != nil {
				return left, err
			}
			if err := os.Remove(path); err != nil {
				return left, err
			}
		case info.IsDir() && emptyDir(path):
			if err := os.Remove(path); err != nil {
				return left, err
			}
		default:
			left = append(left, layout1Rel(root, name))
			continue
		}
		if err := publishSharedLayoutFile(path, layoutMarkerBody(root, name)); err != nil {
			return left, fmt.Errorf("pose: the barrier at %s cannot be written: %w", layout1Rel(root, name), err)
		}
	}
	return left, nil
}

// publishSharedLayoutFile publishes a tracked instance file readable by the
// whole checkout, as git checks it out, not with a temporary file's 0600.
func publishSharedLayoutFile(path string, raw []byte) error {
	if err := publishLayoutFile(path, raw); err != nil {
		return err
	}
	return os.Chmod(path, 0o644)
}

// declaredProjectSchema is the schema_version the project file declares.
func declaredProjectSchema(root string) (int, error) {
	raw, err := os.ReadFile(projectFilePath(root))
	if err != nil {
		return 0, err
	}
	var doc struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return 0, err
	}
	return doc.SchemaVersion, nil
}

func onlyTheLayout1Lock(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 1 && entries[0].Name() == ".authority-transfer.lock" && entries[0].Type().IsRegular()
}

func emptyDir(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 0
}

// migratedFromLayout1 reports whether the instance's relocation journal
// records the layout migration: only a migrated instance had layout-1
// directories an older engine could write into again.
func migratedFromLayout1(root string) bool {
	entries, err := readRelocationsIn(NativeFiles(), layoutJournalDir(root))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Operation == "layout-migration" {
			return true
		}
	}
	return false
}

// MissingLayoutBarrier names what a layout-2 instance migrated from layout 1
// lacks of its barrier: a schema-version other than 2, and each layout-1
// directory path that holds no barrier file. Empty for a layout-1 instance
// and for one installed in layout 2, which never had layout-1 directories:
// its schema 2 is its barrier (ADR instance-layout-by-purpose, section 5).
func MissingLayoutBarrier(root string) []string {
	if InstanceLayoutVersion(root) < LayoutVersion2 || !migratedFromLayout1(root) {
		return nil
	}
	missing := []string{}
	if declared, err := declaredProjectSchema(root); err != nil || declared != SchemaVersionOfLayout(LayoutVersion2) {
		missing = append(missing, InstanceRel(root, "project.json")+" schema_version")
	}
	raw, err := os.ReadFile(InstancePath(root, "schema-version"))
	if err != nil || strings.TrimSpace(string(raw)) != strconv.Itoa(SchemaVersionOfLayout(LayoutVersion2)) {
		missing = append(missing, InstanceRel(root, "schema-version"))
	}
	for _, name := range LayoutMarkerNames() {
		if !IsLayoutMarker(filepath.Join(filepath.Dir(projectFilePath(root)), name)) {
			missing = append(missing, layout1Rel(root, name))
		}
	}
	return missing
}

// RepairLayoutBarrier completes the barrier of a layout-2 instance under the
// governance write guard; it returns the layout-1 paths that still hold
// content and got no barrier. Nothing is written for a complete barrier or a
// layout-1 instance.
func RepairLayoutBarrier(root string) ([]string, error) {
	if len(MissingLayoutBarrier(root)) == 0 {
		return nil, nil
	}
	var left []string
	err := WithGovernanceWriteGuard("layout.barrier", []Store{{Root: root}}, func([]Store) error {
		var err error
		left, err = EnsureLayoutBarrier(root)
		return err
	})
	return left, err
}
