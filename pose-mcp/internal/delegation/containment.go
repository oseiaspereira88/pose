package delegation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// ReviewerContainment is optional schema-1 adapter policy. Pointers distinguish
// omitted finite defaults from explicit zero, which is invalid for byte limits.
type ReviewerContainment struct {
	SchemaVersion       int      `json:"schema_version"`
	Profile             string   `json:"profile"`
	Required            []string `json:"required,omitempty"`
	Environment         []string `json:"environment,omitempty"`
	Credentials         []string `json:"credentials,omitempty"`
	StreamBytes         *int64   `json:"stream_bytes,omitempty"`
	OutputBytes         *int64   `json:"output_bytes,omitempty"`
	RetainedBytes       *int64   `json:"retained_bytes,omitempty"`
	RetentionTTLSeconds int64    `json:"retention_ttl_seconds"`
	MemoryBytes         *int64   `json:"memory_bytes,omitempty"`
	CPUTimeMS           *int64   `json:"cpu_time_ms,omitempty"`
}

// UnmarshalJSON refuses misspelled enforcement fields instead of dropping them.
func (p *ReviewerContainment) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for name, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("containment field %s cannot be null; omit optional fields for defaults", name)
		}
	}
	type plain ReviewerContainment
	var decoded plain
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&decoded); err != nil {
		return err
	}
	*p = ReviewerContainment(decoded)
	return nil
}

// ReviewExecutionSafety is retained with the exact run and covered by its hash,
// witness and optional native signature. No environment values are exported.
type ReviewExecutionSafety struct {
	SchemaVersion   int                  `json:"schema_version"`
	Profile         string               `json:"profile"`
	Platform        string               `json:"platform"`
	Capabilities    map[string]string    `json:"capabilities"`
	Limitations     []string             `json:"limitations"`
	StreamBytes     int64                `json:"stream_bytes"`
	OutputBytes     int64                `json:"output_bytes"`
	RetainedBytes   int64                `json:"retained_bytes"`
	TimeoutMS       int64                `json:"timeout_ms"`
	MaxRuns         int                  `json:"max_runs_per_bundle"`
	Retention       string               `json:"retention"`
	CaptureComplete bool                 `json:"capture_complete"`
	RuntimeID       string               `json:"runtime_id,omitempty"`
	ExecutionCause  string               `json:"execution_cause,omitempty"`
	Operation       core.OperationResult `json:"operation"`
}

var adapterEnvironmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func EffectiveReviewMaxRuns(a ReviewerAdapter) int {
	if a.MaxRunsPerBundle == 0 {
		return 3
	}
	return a.MaxRunsPerBundle
}

// Host is what containment resolution asks of the machine that would run the
// adapter.
type Host struct {
	// ProcessGroup reports whether ending a process group can be verified.
	ProcessGroup func() error
	// Shim reports whether the run shim that reaps escaped descendants exists.
	Shim bool
}

func resolveReviewerContainment(a ReviewerAdapter, host Host) (*ReviewExecutionSafety, error) {
	for _, identity := range []string{a.Vendor, a.Model} {
		if strings.TrimSpace(identity) == "" || strings.ContainsAny(identity, "\x00\r\n") {
			return nil, fmt.Errorf("adapter identity must be nonempty without surrounding whitespace")
		}
	}
	if len(a.Command) == 0 || strings.TrimSpace(a.Command[0]) == "" || strings.TrimSpace(a.Command[0]) != a.Command[0] {
		return nil, fmt.Errorf("adapter argv requires a nonempty executable")
	}
	for _, arg := range a.Command {
		if strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("adapter argv contains NUL")
		}
	}
	if a.Executor != "" && (strings.TrimSpace(a.Executor) != a.Executor || !strings.HasPrefix(a.Executor, "agent:") || strings.TrimSpace(strings.TrimPrefix(a.Executor, "agent:")) == "") {
		return nil, fmt.Errorf("adapter executor identity is invalid")
	}
	if a.MaxRunsPerBundle < 0 || a.MaxRunsPerBundle > 100 {
		return nil, fmt.Errorf("max_runs_per_bundle must be 1..100 when present (omitted defaults to 3)")
	}
	timeout := time.Hour
	if a.Timeout != "" {
		var err error
		timeout, err = time.ParseDuration(a.Timeout)
		if err != nil || timeout < time.Millisecond || timeout > 24*time.Hour || strings.TrimSpace(a.Timeout) != a.Timeout {
			return nil, fmt.Errorf("adapter timeout must be a positive duration up to 24h")
		}
	}
	r := &ReviewExecutionSafety{SchemaVersion: 1, Profile: "legacy-trusted", Platform: runtime.GOOS + "/" + runtime.GOARCH, StreamBytes: 8 << 20, OutputBytes: 64 << 10, RetainedBytes: 16 << 20, TimeoutMS: timeout.Milliseconds(), MaxRuns: EffectiveReviewMaxRuns(a), Retention: "retain-evidence; ttl=0; no automatic deletion", Capabilities: map[string]string{
		"bounded-capture": "available", "environment-allowlist": "available", "parent-termination": "available", "process-group-termination": "unsupported", "filesystem-isolation": "unavailable", "origin-isolation": "unavailable", "shared-git-isolation": "unavailable", "network-isolation": "unavailable", "credential-filesystem-isolation": "unavailable", "escaped-descendant-termination": "unavailable", "memory-limit": "unavailable", "cpu-limit": "unavailable", "automatic-expiry": "unavailable",
	}, Limitations: []string{"trusted local executable required; worktree is not a sandbox", "outside writes, transient writes, shared Git and credential files are not isolated", "no memory/CPU quota or control of descendants escaping the process group", "cleanup filesystem calls remain subject to operating-system I/O latency"}}
	if runtime.GOOS == "linux" {
		if err := host.ProcessGroup(); err == nil {
			r.Capabilities["process-group-termination"] = "available"
			// Preserve the historical capability label for shim-enabled runs.
			if host.Shim {
				r.Capabilities["escaped-descendant-termination"] = "environment-marked"
			}
			for i, limit := range r.Limitations {
				if limit == "no memory/CPU quota or control of descendants escaping the process group" {
					r.Limitations[i] = "no memory/CPU quota; without the shim, a matching checkout outside the group blocks cleanup without authorizing termination"
				}
			}
		} else {
			r.Capabilities["process-group-termination"] = "unavailable"
			r.Limitations = append(r.Limitations, "process inventory not observable on this host")
		}
	} else {
		r.Limitations = append(r.Limitations, "process-group termination not qualified on this platform")
		if runtime.GOOS == "windows" {
			// On Windows the adapter runs in a kill-on-close job object that the
			// dispatch terminates (review round 13, N1).
			r.Limitations = append(r.Limitations, "on Windows the adapter's descendants are ended through its job object")
		}
	}
	p := a.Containment
	if p == nil {
		r.Limitations = append(r.Limitations, "legacy compatibility: HOME retained; other ambient credentials excluded")
		return r, nil
	}
	if p.SchemaVersion != 1 || p.Profile != "trusted-process" {
		return nil, fmt.Errorf("unsupported containment schema/profile; use schema_version 1 and trusted-process")
	}
	r.Profile = p.Profile
	for _, limit := range []struct {
		name   string
		value  *int64
		target *int64
		max    int64
	}{{"stream_bytes", p.StreamBytes, &r.StreamBytes, 64 << 20}, {"output_bytes", p.OutputBytes, &r.OutputBytes, 128 << 10}, {"retained_bytes", p.RetainedBytes, &r.RetainedBytes, 128 << 20}} {
		if limit.value != nil {
			if *limit.value <= 0 || *limit.value > limit.max {
				return nil, fmt.Errorf("%s must be 1..%d bytes", limit.name, limit.max)
			}
			*limit.target = *limit.value
		}
	}
	if r.RetainedBytes < r.StreamBytes+6*r.OutputBytes+(1<<20) {
		return nil, fmt.Errorf("retained_bytes must cover stream_bytes + 6*output_bytes + 1048576 bytes of record overhead")
	}
	if p.RetentionTTLSeconds != 0 {
		return nil, fmt.Errorf("automatic retention expiry unavailable; retention_ttl_seconds must be 0 (retain evidence)")
	}
	if p.MemoryBytes != nil || p.CPUTimeMS != nil {
		return nil, fmt.Errorf("memory/CPU enforcement unavailable in trusted-process; omit memory_bytes/cpu_time_ms")
	}
	for _, capability := range p.Required {
		state, ok := r.Capabilities[capability]
		if !ok || state != "available" {
			return nil, fmt.Errorf("required capability %q unsupported/unavailable on %s; select a qualified backend or remove that requirement", capability, r.Platform)
		}
	}
	if len(p.Environment) > 128 || len(p.Credentials) > 32 {
		return nil, fmt.Errorf("environment allowlist exceeds 128 names or 32 credential names")
	}
	seen := map[string]bool{}
	for _, name := range append(append([]string{}, p.Environment...), p.Credentials...) {
		if len(name) > 128 || !adapterEnvironmentName.MatchString(name) || seen[strings.ToUpper(name)] {
			return nil, fmt.Errorf("environment/credentials require unique valid variable names")
		}
		upper := strings.ToUpper(name)
		seen[upper] = true
		// Loader hooks can turn a trusted binary into an unrelated executable.
		if strings.HasPrefix(upper, "LD_") || strings.HasPrefix(upper, "DYLD_") || strings.HasPrefix(upper, "GIT_") || upper == "BASH_ENV" || upper == "ENV" || upper == "SHELLOPTS" || upper == "HOME" || upper == "USERPROFILE" || upper == "TMPDIR" || upper == "TMP" || upper == "TEMP" {
			return nil, fmt.Errorf("environment variable %s is reserved or unsafe", name)
		}
	}
	for _, name := range p.Environment {
		upper := strings.ToUpper(name)
		for _, mark := range []string{"TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "API_KEY", "PRIVATE_KEY"} {
			if strings.Contains(upper, mark) {
				return nil, fmt.Errorf("sensitive environment variable %s requires credentials authorization", name)
			}
		}
	}
	return r, nil
}

func validateExplicitReviewBudget(raw []byte) error {
	var policy struct {
		Adapters map[string]map[string]json.RawMessage `json:"adapters"`
	}
	if err := json.Unmarshal(raw, &policy); err != nil {
		return err
	}
	for name, a := range policy.Adapters {
		if value, ok := a["max_runs_per_bundle"]; ok {
			var n int
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) || json.Unmarshal(value, &n) != nil || n <= 0 || n > 100 {
				return fmt.Errorf("adapter %s: explicit max_runs_per_bundle must be 1..100; omit for default 3", name)
			}
		}
	}
	return nil
}

// A single longest-first replacement pass handles overlapping session and
// credential values without rescanning placeholders. The writer refuses growth
// beyond the byte budget even for a one-byte session repeated across a stream.
func RedactReviewCapture(raw []byte, secrets []string, session string, limit int64) ([]byte, error) {
	replacements := map[string]string{}
	for _, secret := range secrets {
		replacements[secret] = "[credential]"
	}
	if session != "" {
		if _, exists := replacements[session]; !exists {
			replacements[session] = "[private-session]"
		}
	}
	keys := make([]string, 0, len(replacements))
	for key := range replacements {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) == len(keys[j]) {
			return keys[i] < keys[j]
		}
		return len(keys[i]) > len(keys[j])
	})
	pairs := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		pairs = append(pairs, key, replacements[key])
	}
	w := &reviewRedactionWriter{limit: limit}
	if _, err := strings.NewReplacer(pairs...).WriteString(w, string(raw)); err != nil {
		return nil, err
	}
	return w.buf.Bytes(), nil
}

type reviewRedactionWriter struct {
	buf   bytes.Buffer
	limit int64
}

func (w *reviewRedactionWriter) Write(p []byte) (int, error) {
	if int64(w.buf.Len())+int64(len(p)) > w.limit {
		return 0, fmt.Errorf("redacted capture exceeds byte budget")
	}
	return w.buf.Write(p)
}
