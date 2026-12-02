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

// SettingsPolicyFile is the project settings file under .pose/policy (spec
// pose-settings-and-deferred-gates-mode).
const SettingsPolicyFile = "settings.json"

// Setting kinds.
const (
	SettingKindEnum = "enum"
	SettingKindInt  = "int"
	// SettingKindEnumOrInt is one of the allowed words or an integer not below
	// the minimum (spec pose-machine-use-settings).
	SettingKindEnumOrInt = "enum-or-int"
)

// Machine-use values of machine.jobs.
const (
	MachineJobsAuto = "auto"
	MachineJobsAll  = "all"
)

// Gate modes.
const (
	GateModeFull     = "full"
	GateModeDeferred = "deferred"
)

// Registered setting keys.
const (
	SettingGatesMode         = "gates.mode"
	SettingGatesBatchCeiling = "gates.batch_ceiling"
	SettingMachineJobs       = "machine.jobs"
	SettingMaxParallelSpecs  = "work.max_parallel_specs"
)

// SettingDefinition is one registered setting. A later spec adds a setting by
// appending a definition here (D1).
type SettingDefinition struct {
	Key           string   `json:"key"`
	Kind          string   `json:"kind"`
	Default       string   `json:"default"`
	Allowed       []string `json:"allowed,omitempty"`
	Min           int      `json:"min,omitempty"`
	DescriptionEN string   `json:"description"`
}

var settingDefinitions = []SettingDefinition{
	{
		Key: SettingGatesMode, Kind: SettingKindEnum, Default: GateModeFull, Allowed: []string{GateModeFull, GateModeDeferred},
		DescriptionEN: "full runs every gate per spec; deferred lets in-progress specs wait for a batch review and closeout",
	},
	{
		Key: SettingGatesBatchCeiling, Kind: SettingKindInt, Default: "5", Min: 1,
		DescriptionEN: "in deferred mode, how many in-progress specs may wait before the batch closeout is due",
	},
	{
		Key: SettingMachineJobs, Kind: SettingKindEnumOrInt, Default: MachineJobsAuto, Allowed: []string{MachineJobsAuto, MachineJobsAll}, Min: 1,
		DescriptionEN: "how much of the machine parallel commands use: auto keeps half the cores (at most 8), all uses every core the memory allows, a number fixes it; --jobs and POSE_CHECK_WORKERS still win",
	},
	{
		Key: SettingMaxParallelSpecs, Kind: SettingKindInt, Default: "1", Min: 1,
		DescriptionEN: "how many independent specs pose specs parallel-plan puts in one batch to implement at once",
	},
}

// SettingDefinitions lists the registered settings, sorted by key.
func SettingDefinitions() []SettingDefinition {
	out := append([]SettingDefinition(nil), settingDefinitions...)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// LookupSetting returns the definition of key.
func LookupSetting(key string) (SettingDefinition, bool) {
	for _, def := range settingDefinitions {
		if def.Key == key {
			return def, true
		}
	}
	return SettingDefinition{}, false
}

// ProjectSettings is the settings file.
type ProjectSettings struct {
	SchemaVersion int                        `json:"schema_version"`
	Comment       string                     `json:"_comment,omitempty"`
	Values        map[string]json.RawMessage `json:"values,omitempty"`
}

// SettingsPath is the settings file of root.
func SettingsPath(root string) string {
	return filepath.Join(root, ".pose", "policy", SettingsPolicyFile)
}

// LoadProjectSettingsIn reads the settings file; an absent file is empty
// settings, every value its default.
func LoadProjectSettingsIn(files Files, root string) (ProjectSettings, error) {
	raw, err := FilesOrNative(files).ReadFile(SettingsPath(root))
	if errors.Is(err, fs.ErrNotExist) {
		return ProjectSettings{SchemaVersion: 1}, nil
	}
	if err != nil {
		return ProjectSettings{}, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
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

// ParseSettingValue checks text against the setting's kind and returns the
// JSON value to store.
func ParseSettingValue(def SettingDefinition, text string) (json.RawMessage, error) {
	switch def.Kind {
	case SettingKindEnum:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		return nil, fmt.Errorf("pose: %s must be one of %s, not %q", def.Key, strings.Join(def.Allowed, ", "), text)
	case SettingKindInt:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return nil, fmt.Errorf("pose: %s must be an integer, not %q", def.Key, text)
		}
		if n < def.Min {
			return nil, fmt.Errorf("pose: %s must be at least %d, not %d", def.Key, def.Min, n)
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	case SettingKindEnumOrInt:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < def.Min {
			return nil, fmt.Errorf("pose: %s must be one of %s or an integer of at least %d, not %q", def.Key, strings.Join(def.Allowed, ", "), def.Min, text)
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	}
	return nil, fmt.Errorf("pose: %s has an unknown kind %q", def.Key, def.Kind)
}

// settingText is the text form of a stored value, validated.
func settingText(def SettingDefinition, raw json.RawMessage) (string, error) {
	var text string
	switch def.Kind {
	case SettingKindEnum:
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a string", def.Key, SettingsPolicyFile)
		}
	case SettingKindInt:
		var n json.Number
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&n); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a number", def.Key, SettingsPolicyFile)
		}
		text = n.String()
	case SettingKindEnumOrInt:
		if err := json.Unmarshal(raw, &text); err != nil {
			var n json.Number
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			if err := dec.Decode(&n); err != nil {
				return "", fmt.Errorf("pose: %s in %s is neither a word nor a number", def.Key, SettingsPolicyFile)
			}
			text = n.String()
		}
	}
	if _, err := ParseSettingValue(def, text); err != nil {
		return "", fmt.Errorf("%w (in %s)", err, SettingsPolicyFile)
	}
	return text, nil
}

// SettingValue is a setting as resolved for a project.
type SettingValue struct {
	SettingDefinition
	Value string `json:"value"`
	// Source is "default" or the settings file.
	Source string `json:"source"`
}

// Resolve returns the value of key: the file's when set and valid, the
// default when unset. An invalid stored value is an error, never the default.
func (settings ProjectSettings) Resolve(key string) (SettingValue, error) {
	def, ok := LookupSetting(key)
	if !ok {
		return SettingValue{}, fmt.Errorf("pose: unknown setting %q; settings: %s", key, strings.Join(settingKeys(), ", "))
	}
	raw, set := settings.Values[key]
	if !set {
		return SettingValue{SettingDefinition: def, Value: def.Default, Source: "default"}, nil
	}
	text, err := settingText(def, raw)
	if err != nil {
		return SettingValue{}, err
	}
	return SettingValue{SettingDefinition: def, Value: text, Source: ".pose/policy/" + SettingsPolicyFile}, nil
}

func settingKeys() []string {
	keys := []string{}
	for _, def := range SettingDefinitions() {
		keys = append(keys, def.Key)
	}
	return keys
}

// Problems reports the keys the engine does not know (warnings) and the
// stored values it cannot read (errors).
func (settings ProjectSettings) Problems() (unknown []string, invalid []error) {
	for key := range settings.Values {
		if _, ok := LookupSetting(key); !ok {
			unknown = append(unknown, key)
			continue
		}
		if _, err := settings.Resolve(key); err != nil {
			invalid = append(invalid, err)
		}
	}
	sort.Strings(unknown)
	sort.Slice(invalid, func(i, j int) bool { return invalid[i].Error() < invalid[j].Error() })
	return unknown, invalid
}

// WithValue returns settings with key set to raw, or removed when raw is nil.
func (settings ProjectSettings) WithValue(key string, raw json.RawMessage) ProjectSettings {
	values := map[string]json.RawMessage{}
	for k, v := range settings.Values {
		values[k] = v
	}
	if raw == nil {
		delete(values, key)
	} else {
		values[key] = raw
	}
	settings.Values = values
	if settings.SchemaVersion == 0 {
		settings.SchemaVersion = 1
	}
	return settings
}

// WriteProjectSettings writes the settings file atomically.
func WriteProjectSettings(root string, settings ProjectSettings) error {
	if settings.SchemaVersion == 0 {
		settings.SchemaVersion = 1
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	path := SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// DeferredGatesStatus is what the deferred-gates mode reports.
type DeferredGatesStatus struct {
	Mode    string   `json:"mode"`
	Ceiling int      `json:"batch_ceiling"`
	Waiting []string `json:"waiting,omitempty"`
	Due     bool     `json:"batch_due"`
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
	if _, err := os.Stat(filepath.Join(s.Root, ".pose", "specs")); errors.Is(err, fs.ErrNotExist) {
		return status, nil
	}
	specs, err := s.ListSpecs("in-progress", "")
	if err != nil {
		return status, err
	}
	for _, spec := range specs {
		status.Waiting = append(status.Waiting, spec.Slug)
	}
	sort.Strings(status.Waiting)
	status.Due = len(status.Waiting) > status.Ceiling
	return status, nil
}

// MachineJobs resolves machine.jobs for root: the mode (auto or all) or, when
// a number is set, that number with mode "fixed". An unreadable setting is
// auto, the engine's conservative default, so a parallel command never fails
// over it; pose check reports it.
func MachineJobs(root string) (mode string, n int) {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return MachineJobsAuto, 0
	}
	value, err := settings.Resolve(SettingMachineJobs)
	if err != nil {
		return MachineJobsAuto, 0
	}
	if parsed, err := strconv.Atoi(value.Value); err == nil {
		return "fixed", parsed
	}
	return value.Value, 0
}
