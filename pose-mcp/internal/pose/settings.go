package pose

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// SettingsPath is the settings file of root.
func SettingsPath(root string) string {
	return filepath.Join(InstancePath(root, "policy"), cfg.SettingsPolicyFile)
}

// SettingsDisk supplies the instance layout, confinement, lock and publisher.
func SettingsDisk(root string) cfg.Disk {
	disk := readOnlySettingsDisk(root)
	disk.OpenDir = OpenInstanceDir
	disk.Lock = lockInstanceFile
	disk.Conflict = ErrPublishConflict
	disk.Publish = func(dir *os.Root, name string, data []byte, mode fs.FileMode, prior []byte, exists bool) error {
		return PublishInExpecting(dir, name, data, mode, ExpectBytes(prior, exists))
	}
	return disk
}

// Readers cannot lock, publish or create missing policy directories.
func readOnlySettingsDisk(root string) cfg.Disk {
	return cfg.Disk{
		Root:      root,
		PolicyDir: func() string { return InstanceRel(root, "policy") },
		Read:      ReadRegularIn,
		OpenDir: func(root, rel string, create bool) (*os.Root, error) {
			if create {
				return nil, fs.ErrPermission
			}
			return walkInstanceDir(root, rel, nil)
		},
	}
}

func readSettingsRaw(files Files, root string) ([]byte, bool, error) {
	files = FilesOrNative(files)
	disk := readOnlySettingsDisk(root)
	if IsNativeFiles(files) {
		return disk.ReadRaw(nil)
	}
	v := cfg.View{Validate: func() error { return ValidateArtifactPathIn(files, root, disk.PolicyDir(), true) }, Lstat: files.Lstat, Open: files.Open}
	if c, ok := files.(confinedCapture); ok && IsNativeFiles(c.UnderlyingFiles()) {
		v.Capture = c.CaptureConfined
	}
	return disk.ReadRaw(&v)
}

// confinedCapture is a Files that records bytes read through a confined
// descriptor as its capture (a governance read view).
type confinedCapture interface {
	UnderlyingFiles() Files
	CaptureConfined(name string, raw []byte, info fs.FileInfo) error
}

// SettingsReader preserves the operation's snapshots for both settings and specs.
func SettingsReader[S readInput](input S) cfg.Reader {
	s := projectRead(input)
	root, files, view := s.Root, FilesOrNative(s.FS), s.capture.view
	catalogue := Specs(s)
	// Reopen the same underlying files after retirement, retaining any lease.
	currentFiles := func() Files {
		if operationRetired(files, view) {
			base, _ := unwrapGovernanceReadViewFiles(files)
			return base
		}
		return files
	}
	return cfg.Reader{
		ReadRaw:    func() ([]byte, bool, error) { return readSettingsRaw(currentFiles(), root) },
		SourcePath: func() string { return InstanceRel(root, "policy/"+cfg.SettingsPolicyFile) },
		GroupLimit: ReviewGroupMaxMembers,
		Members: func() ([]cfg.Member, bool, error) {
			if _, err := currentFiles().Stat(InstancePath(root, "specs")); errors.Is(err, fs.ErrNotExist) {
				return nil, false, nil
			}
			specs, err := catalogue.List("in-progress", "")
			if err != nil {
				return nil, false, err
			}
			members := make([]cfg.Member, len(specs))
			for i, sp := range specs {
				members[i] = cfg.Member{Slug: sp.Slug, CreatedAt: sp.CreatedAt}
			}
			return members, true, nil
		},
	}
}
