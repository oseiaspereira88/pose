package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// ProjectSettings is the settings file.
type ProjectSettings struct {
	SchemaVersion int                        `json:"schema_version"`
	Comment       string                     `json:"_comment,omitempty"`
	Values        map[string]json.RawMessage `json:"values,omitempty"`
	// source is the settings file as the project's layout places it.
	source string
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
		return nil, fmt.Errorf("pose: %s must be one of %s, not %q", def.Key, strings.Join(def.Allowed, ", "), BoundedSettingText(text))
	case SettingKindInt:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return nil, fmt.Errorf("pose: %s must be an integer, not %q", def.Key, BoundedSettingText(text))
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
			return nil, fmt.Errorf("pose: %s must be one of %s or an integer of at least %d, not %q", def.Key, strings.Join(def.Allowed, ", "), def.Min, BoundedSettingText(text))
		}
		return json.RawMessage(strconv.Itoa(n)), nil
	case SettingKindEnumOrPrefixed:
		for _, allowed := range def.Allowed {
			if text == allowed {
				raw, _ := json.Marshal(text)
				return raw, nil
			}
		}
		if id, ok := strings.CutPrefix(text, def.Prefix); ok && def.Prefix != "" && settingPrefixedIdentifier.MatchString(id) {
			raw, _ := json.Marshal(text)
			return raw, nil
		}
		return nil, fmt.Errorf("pose: %s must be one of %s or %s<id> (letters, digits, dots, dashes, underscores), not %q", def.Key, strings.Join(def.Allowed, ", "), def.Prefix, BoundedSettingText(text))
	case SettingKindGlobs:
		globs, err := ParseSurfaceGlobs(text)
		if err != nil {
			return nil, fmt.Errorf("pose: %s: %w", def.Key, err)
		}
		raw, _ := json.Marshal(globs)
		return raw, nil
	case SettingKindActivitySinks:
		sinks, err := ParseActivitySinks(text)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(activitySinksText(sinks)), nil
	}
	return nil, fmt.Errorf("pose: %s has an unknown kind %q", def.Key, def.Kind)
}

// settingText is the text form of a stored value, validated.
func SettingText(def SettingDefinition, raw json.RawMessage) (string, error) {
	var text string
	// JSON null decodes into a Go string without error: it is reported as
	// the null it is, never as an empty string the operator stored (batch
	// round 28, GroupsNullDiagnostic).
	if string(bytes.TrimSpace(raw)) == "null" {
		return "", fmt.Errorf("pose: %s in %s is null, not a value of kind %s", def.Key, SettingsPolicyFile, def.Kind)
	}
	switch def.Kind {
	case SettingKindEnum, SettingKindEnumOrPrefixed:
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a string", def.Key, SettingsPolicyFile)
		}
	case SettingKindActivitySinks, SettingKindGlobs:
		// The stored value is the array itself, never a string holding one.
		if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '[' {
			return "", fmt.Errorf("pose: %s in %s is not a JSON array", def.Key, SettingsPolicyFile)
		}
		text = string(bytes.TrimSpace(raw))
	case SettingKindInt:
		// An integer is a JSON number, never a string holding one (batch
		// review settings-quoted-integer).
		if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] == '"' {
			return "", fmt.Errorf("pose: %s in %s is not a number", def.Key, SettingsPolicyFile)
		}
		var n json.Number
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&n); err != nil {
			return "", fmt.Errorf("pose: %s in %s is not a number", def.Key, SettingsPolicyFile)
		}
		text = n.String()
	case SettingKindEnumOrInt:
		if err := json.Unmarshal(raw, &text); err == nil {
			// A string is one of the words; a number is a JSON number, never
			// a string holding one, as for an int setting (batch round 27,
			// F1).
			word := false
			for _, allowed := range def.Allowed {
				word = word || text == allowed
			}
			if _, err := strconv.Atoi(strings.TrimSpace(text)); !word && def.QuotedNumber && err == nil {
				word = true
			}
			if !word {
				return "", fmt.Errorf("pose: %s in %s must be one of %s or a JSON number, not the string %q", def.Key, SettingsPolicyFile, strings.Join(def.Allowed, ", "), BoundedSettingText(text))
			}
		} else {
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
	if flowAlias(key) != "" {
		return settings.resolveFlow(key)
	}
	return settings.resolveDirect(key)
}
func (settings ProjectSettings) resolveDirect(key string) (SettingValue, error) {
	def, ok := LookupSetting(key)
	if !ok {
		return SettingValue{}, fmt.Errorf("pose: unknown setting %q; settings: %s", key, strings.Join(settingKeys(), ", "))
	}
	raw, set := settings.Values[key]
	if !set {
		return SettingValue{SettingDefinition: def, Value: def.Default, Source: "default"}, nil
	}
	text, err := SettingText(def, raw)
	if err != nil {
		return SettingValue{}, err
	}
	// The source is where the layout puts the file (batch round 14, N504).
	source := settings.source
	if source == "" {
		source = path.Join(core.InstanceDirectory, "policy", SettingsPolicyFile)
	}
	return SettingValue{SettingDefinition: def, Value: text, Source: source}, nil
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
	if alias := flowAlias(key); alias != "" {
		delete(values, alias)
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

// BoundedSettingText is a rejected value as a diagnostic shows it: at most 64
// bytes, so an oversized argument is not echoed whole (batch review round 6,
// settings-validation-echoes-rejected-values).
func BoundedSettingText(s string) string {
	if len(s) > 64 {
		return s[:64] + "…"
	}
	return s
}
func ParseSurfaceGlobs(text string) ([]string, error) {
	var globs []string
	if err := json.Unmarshal([]byte(text), &globs); err != nil || globs == nil {
		return nil, fmt.Errorf("must be a JSON array of path globs")
	}
	if len(globs) > 256 {
		return nil, fmt.Errorf("holds %d globs, more than 256", len(globs))
	}
	for _, glob := range globs {
		if glob == "" || len(glob) > 256 || strings.HasPrefix(glob, "/") || strings.Contains(glob, `\`) {
			return nil, fmt.Errorf("%q is not a relative slash path glob of at most 256 bytes", BoundedSettingText(glob))
		}
		for _, seg := range strings.Split(glob, "/") {
			if seg == "" || seg == "." || seg == ".." {
				return nil, fmt.Errorf("%q has an empty, . or .. segment", BoundedSettingText(glob))
			}
			if seg == "**" {
				continue
			}
			if _, err := path.Match(seg, ""); err != nil {
				return nil, fmt.Errorf("%q is not a valid glob: %v", BoundedSettingText(glob), err)
			}
		}
	}
	return globs, nil
}
func (s ProjectSettings) WithSource(source string) ProjectSettings { s.source = source; return s }
