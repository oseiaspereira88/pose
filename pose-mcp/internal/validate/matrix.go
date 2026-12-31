package validate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type When struct {
	FileExists    string `json:"fileExists"`
	FileNotExists string `json:"fileNotExists"`
	// FileNotExistsAny (spec pose-stack-catalog-expansion): skip when ANY of
	// these files exist — expresses manager-priority exclusion (e.g. a pip
	// check yields to poetry/pipenv when their lockfiles are present)
	// without needing repeated single-field checks.
	FileNotExistsAny []string `json:"fileNotExistsAny"`
}

type Check struct {
	Name          string            `json:"name"`
	Command       string            `json:"command"`
	Program       string            `json:"program"`
	Args          []string          `json:"args"`
	Env           map[string]string `json:"env"`
	Severity      string            `json:"severity"`
	EvidenceClass string            `json:"evidenceClass,omitempty"`
	When          When              `json:"when"`
	// Runtime guardrails (spec pose-validation-runtime-guardrails).
	TimeoutSeconds int    `json:"timeoutSeconds"` // 0 = defaults.timeoutSeconds (600)
	Isolation      string `json:"isolation"`      // "" | "required" — required never runs locally
	// Exclusive runs the check with no other check running (spec
	// pose-validate-concurrent-steps R2).
	Exclusive bool `json:"exclusive,omitempty"`
}

type Stack struct {
	Checks []Check `json:"checks"`
}

type Override[M any] struct {
	MutationTest         *M      `json:"mutationTest,omitempty"`
	Stack                string  `json:"stack"`
	Mode                 string  `json:"mode"`
	Checks               []Check `json:"checks"`
	ReplaceDefaultChecks bool    `json:"replaceDefaultChecks"`
}

type Matrix[M, D any] struct {
	Defaults struct {
		Mode           string `json:"mode"`
		TimeoutSeconds int    `json:"timeoutSeconds"` // safe default 600 when 0
		MaxOutputBytes int    `json:"maxOutputBytes"` // safe default 1 MiB when 0
	} `json:"defaults"`
	Stacks           map[string]Stack       `json:"stacks"`
	ModuleOverrides  map[string]Override[M] `json:"moduleOverrides"`
	DeliveryProfiles map[string]D           `json:"deliveryProfiles,omitempty"`
}

func Parse[M, D any](raw []byte) (Matrix[M, D], error) {
	var matrix Matrix[M, D]
	err := json.Unmarshal(raw, &matrix)
	return matrix, err
}

func StructuredChecks[M, D any](raw []byte) ([]Check, error) {
	matrix, err := Parse[M, D](raw)
	if err != nil {
		return nil, err
	}
	var checks []Check
	for _, stack := range matrix.Stacks {
		for _, check := range stack.Checks {
			if check.Program != "" {
				checks = append(checks, check)
			}
		}
	}
	return checks, nil
}

type Module struct {
	Rel, Abs, Stack string
}

func ConfinedRelativePath(path string) bool {
	if strings.TrimSpace(path) == "" {
		return true
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	return !filepath.IsAbs(clean) && clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func Select[M, D any](module Module, matrix Matrix[M, D], stackFilter, moduleFilter string) (string, []Check, bool) {
	override := matrix.ModuleOverrides[module.Rel]
	stack := module.Stack
	if override.Stack != "" {
		stack = override.Stack
	}
	if stackFilter != "" && stack != stackFilter || moduleFilter != "" && module.Rel != moduleFilter {
		return stack, nil, false
	}
	checks := append([]Check(nil), matrix.Stacks[stack].Checks...)
	if override.ReplaceDefaultChecks {
		checks = nil
	}
	return stack, append(checks, override.Checks...), true
}
func SkipReason(module string, when When) string {
	if when.FileExists != "" {
		if !ConfinedRelativePath(when.FileExists) {
			return "when.fileExists escapes the module: " + when.FileExists
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(when.FileExists))); err != nil {
			return "when.fileExists not met: " + when.FileExists
		}
	}
	if when.FileNotExists != "" {
		if !ConfinedRelativePath(when.FileNotExists) {
			return "when.fileNotExists escapes the module: " + when.FileNotExists
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(when.FileNotExists))); err == nil {
			return "when.fileNotExists violated: " + when.FileNotExists + " exists"
		}
	}
	for _, excl := range when.FileNotExistsAny {
		if !ConfinedRelativePath(excl) {
			return "when.fileNotExistsAny escapes the module: " + excl
		}
		if _, err := os.Stat(filepath.Join(module, filepath.FromSlash(excl))); err == nil {
			return "when.fileNotExistsAny violated: higher-priority manager marker present: " + excl
		}
	}
	return ""
}
func Limits[M, D any](check Check, matrix Matrix[M, D]) (int, int) {
	timeout := check.TimeoutSeconds
	if timeout <= 0 {
		timeout = matrix.Defaults.TimeoutSeconds
	}
	if timeout <= 0 {
		timeout = 600 // documented safe default
	}
	maxOutput := matrix.Defaults.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = 1 << 20 // 1 MiB documented safe default
	}
	return timeout, maxOutput
}
