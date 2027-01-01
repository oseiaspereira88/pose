package release

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	ReleaseVersionSourceText = "text"
	ReleaseVersionSourceJSON = "json"

	releaseVersionTextLimit = 4 << 10
	releaseVersionJSONLimit = 1 << 20
	releaseVersionDevSuffix = "-dev"
)

var releaseSourceVersionRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// ReleaseVersionSource declares where a project's authoritative version lives.
type ReleaseVersionSource struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
}

// Validate checks the declaration without touching the file system.
func (s ReleaseVersionSource) Validate() error {
	if strings.TrimSpace(s.Path) == "" {
		return fmt.Errorf("path is required")
	}
	if filepath.IsAbs(s.Path) || strings.Contains(s.Path, "\\") {
		return fmt.Errorf("path must be project-relative")
	}
	switch s.Kind {
	case ReleaseVersionSourceText:
		if s.Key != "" {
			return fmt.Errorf("key is only valid for kind %q", ReleaseVersionSourceJSON)
		}
	case ReleaseVersionSourceJSON:
		if s.Key == "" {
			return fmt.Errorf("key is required for kind %q", ReleaseVersionSourceJSON)
		}
	default:
		return fmt.Errorf("kind must be %q or %q", ReleaseVersionSourceText, ReleaseVersionSourceJSON)
	}
	return nil
}

// Limit bounds the read of the declared file.
func (s ReleaseVersionSource) Limit() int64 {
	if s.Kind == ReleaseVersionSourceJSON {
		return releaseVersionJSONLimit
	}
	return releaseVersionTextLimit
}

// ParseReleaseVersionSource reads the declared version as vX.Y.Z and shows
// nothing else from the file.
func ParseReleaseVersionSource(raw []byte, source ReleaseVersionSource) (string, error) {
	if err := source.Validate(); err != nil {
		return "", fmt.Errorf("release policy version_source: %w", err)
	}
	limit := source.Limit()
	if int64(len(raw)) > limit {
		return "", fmt.Errorf("release policy version_source %q: file exceeds %d bytes", source.Path, limit)
	}
	value := ""
	switch source.Kind {
	case ReleaseVersionSourceText:
		value = strings.TrimSpace(string(raw))
		if strings.ContainsAny(value, "\r\n") {
			return "", fmt.Errorf("release policy version_source %q: expected a single line", source.Path)
		}
	case ReleaseVersionSourceJSON:
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return "", fmt.Errorf("release policy version_source %q: not a JSON object", source.Path)
		}
		field, ok := fields[source.Key]
		if !ok {
			return "", fmt.Errorf("release policy version_source %q: key %q is absent", source.Path, source.Key)
		}
		if err := json.Unmarshal(field, &value); err != nil {
			return "", fmt.Errorf("release policy version_source %q: key %q is not a string", source.Path, source.Key)
		}
	}
	value = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(value), "v"), releaseVersionDevSuffix)
	if !releaseSourceVersionRE.MatchString(value) {
		return "", fmt.Errorf("release policy version_source %q: value is not a semantic version X.Y.Z", source.Path)
	}
	return "v" + value, nil
}
