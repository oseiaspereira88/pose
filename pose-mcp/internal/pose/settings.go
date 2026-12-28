package pose

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// SettingsPath is the settings file of root.
func SettingsPath(root string) string {
	return filepath.Join(InstancePath(root, "policy"), cfg.SettingsPolicyFile)
}

// LoadProjectSettingsIn reads the settings file; an absent file is empty
// settings, every value its default.
func LoadProjectSettingsIn(files Files, root string) (cfg.ProjectSettings, error) {
	return SettingsReader(Store{Root: root, FS: files}).Load()
}

// SettingsDisk supplies the instance layout, confinement, lock and publisher.
func SettingsDisk(root string) cfg.Disk {
	return cfg.Disk{
		Root: root, PolicyDir: func() string { return InstanceRel(root, "policy") },
		OpenDir: OpenInstanceDir, Read: ReadRegularIn, Lock: lockInstanceFile, Conflict: ErrPublishConflict,
		Publish: func(dir *os.Root, name string, data []byte, mode fs.FileMode, prior []byte, exists bool) error {
			return PublishInExpecting(dir, name, data, mode, ExpectBytes(prior, exists))
		},
	}
}

func readSettingsRaw(files Files, root string) ([]byte, bool, error) {
	files = FilesOrNative(files)
	disk := SettingsDisk(root)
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

// LoadProjectSettings reads the settings file from disk.
func LoadProjectSettings(root string) (cfg.ProjectSettings, error) {
	return LoadProjectSettingsIn(nil, root)
}

// Deprecated: use SettingsDisk(root).Update.
func UpdateProjectSettings(root string, change func(cfg.ProjectSettings) cfg.ProjectSettings) error {
	return SettingsDisk(root).Update(change)
}

// duplicateJSONKey returns a key an object of raw gives twice, or "".
func duplicateJSONKey(raw []byte) string {
	key, _ := cfg.FindDuplicateJSONKey(raw)
	return key
}

// WriteProjectSettings replaces the settings through the bounded, confined
// and serialized update path (batch round 14, N513).
func WriteProjectSettings(root string, settings cfg.ProjectSettings) error {
	return UpdateProjectSettings(root, func(cfg.ProjectSettings) cfg.ProjectSettings { return settings })
}

// SettingsReader preserves the operation's snapshots for both settings and specs.
func SettingsReader(s Store) cfg.Reader {
	return cfg.Reader{
		ReadRaw:    func() ([]byte, bool, error) { return readSettingsRaw(s.fsys(), s.Root) },
		SourcePath: func() string { return InstanceRel(s.Root, "policy/"+cfg.SettingsPolicyFile) },
		GroupLimit: ReviewGroupMaxMembers,
		Members: func() ([]cfg.Member, bool, error) {
			if _, err := s.fsys().Stat(InstancePath(s.Root, "specs")); errors.Is(err, fs.ErrNotExist) {
				return nil, false, nil
			}
			specs, err := Specs(s).List("in-progress", "")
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
	value, err := settings.Resolve(cfg.SettingReviewBatchGroupMaxMembers)
	if err != nil {
		return ReviewGroupMaxMembers, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return ReviewGroupMaxMembers, fmt.Errorf("%s is %q, not a positive integer", cfg.SettingReviewBatchGroupMaxMembers, value.Value)
	}
	return n, nil
}

func groupMaxMembers(settings cfg.ProjectSettings) int {
	return cfg.GroupMaxMembers(settings, ReviewGroupMaxMembers)
}

// MachineJobs resolves machine.jobs for root: the mode (auto or all) or, when
// a number is set, that number with mode "fixed". An unreadable setting is
// auto, the engine's conservative default, so a parallel command never fails
// over it; pose check reports it.
func MachineJobs(root string) (mode string, n int) {
	choice := MachineJobsIn(nil, root)
	return choice.Mode, choice.N
}

func MachineJobsIn(files Files, root string) cfg.MachineJobsChoice {
	return SettingsReader(Store{Root: root, FS: files}).MachineJobs()
}
