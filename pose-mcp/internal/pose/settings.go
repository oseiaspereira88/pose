package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	cfg "github.com/harne8/pose-mcp/internal/settings"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Deprecated: temporary compatibility names during the capability migration.
// Remove when remaining engine consumers import internal/settings directly.
const SettingsPolicyFile = cfg.SettingsPolicyFile
const SettingCIObservation = cfg.SettingCIObservation
const CIObservationWatch = cfg.CIObservationWatch
const CIObservationSkip = cfg.CIObservationSkip
const SettingKindEnum = cfg.SettingKindEnum
const SettingKindInt = cfg.SettingKindInt
const SettingKindEnumOrInt = cfg.SettingKindEnumOrInt
const SettingKindEnumOrPrefixed = cfg.SettingKindEnumOrPrefixed
const MachineJobsAuto = cfg.MachineJobsAuto
const MachineJobsAll = cfg.MachineJobsAll
const ReviewBatchParallelPerGroup = cfg.ReviewBatchParallelPerGroup
const GateModeFull = cfg.GateModeFull
const GateModeDeferred = cfg.GateModeDeferred
const ReviewModeBatch = cfg.ReviewModeBatch
const ReviewModePerSpec = cfg.ReviewModePerSpec
const ReviewModeAuto = cfg.ReviewModeAuto
const BatchGroupingAccumulate = cfg.BatchGroupingAccumulate
const BatchGroupingAuto = cfg.BatchGroupingAuto
const SettingReviewDeferredMode = cfg.SettingReviewDeferredMode
const SettingReviewBatchGrouping = cfg.SettingReviewBatchGrouping
const SettingGatesMode = cfg.SettingGatesMode
const SettingGatesBatchCeiling = cfg.SettingGatesBatchCeiling
const SettingMachineJobs = cfg.SettingMachineJobs
const SettingMaxParallelSpecs = cfg.SettingMaxParallelSpecs
const SettingReviewBatchParallelGroups = cfg.SettingReviewBatchParallelGroups
const SettingReviewBatchGroupMaxMembers = cfg.SettingReviewBatchGroupMaxMembers
const SettingActivityActor = cfg.SettingActivityActor
const SettingReviewIndependence = cfg.SettingReviewIndependence
const ActivityActorAgentOrGitName = cfg.ActivityActorAgentOrGitName
const ActivityActorPseudonym = cfg.ActivityActorPseudonym

type ProjectSettings = cfg.ProjectSettings
type SettingDefinition = cfg.SettingDefinition
type SettingValue = cfg.SettingValue

func SettingDefinitions() []SettingDefinition            { return cfg.SettingDefinitions() }
func LookupSetting(key string) (SettingDefinition, bool) { return cfg.LookupSetting(key) }
func ParseSettingValue(def SettingDefinition, text string) (json.RawMessage, error) {
	return cfg.ParseSettingValue(def, text)
}
func settingText(def SettingDefinition, raw json.RawMessage) (string, error) {
	return cfg.SettingText(def, raw)
}
func boundedSettingText(s string) string { return cfg.BoundedSettingText(s) }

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
		return ProjectSettings{SchemaVersion: 1}.WithSource(source), nil
	}
	settings, err := decodeProjectSettings(raw)
	settings = settings.WithSource(source)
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
