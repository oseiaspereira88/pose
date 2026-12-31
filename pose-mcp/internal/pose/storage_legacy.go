package pose

import (
	"bytes"
	"encoding/json"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// This predates lifecycle_done. Keep field order for the historical digest.
type legacyTerminalPlan struct {
	Schema   int                `json:"schema_version"`
	Scope    string             `json:"scope"`
	Digest   string             `json:"digest"`
	Inputs   CloseoutPlanInputs `json:"inputs"`
	Steps    []CloseoutPlanStep `json:"steps"`
	Terminal bool               `json:"terminal"`
}

func legacyTerminal(raw []byte) bool {
	var p legacyTerminalPlan
	if DecodeStrictJSON(raw, &p) != nil || p.Schema != 1 || !p.Terminal || !legacySpecScope(p.Scope) ||
		!isSHA256(p.Inputs.PolicyDigest) || !isSHA256("sha256:"+p.Inputs.SpecDigest) || len(p.Inputs.Revision) != 40 || !isLowerHex(p.Inputs.Revision) {
		return false
	}
	ids := []string{CloseoutStepContext, CloseoutStepTrace, CloseoutStepEvidence, CloseoutStepIndex, CloseoutStepSeal, CloseoutStepMechanical, CloseoutStepJudgment, CloseoutStepVerify, CloseoutStepTransition}
	if len(ids) != len(p.Steps) {
		return false
	}
	for i, id := range ids {
		if p.Steps[i].ID != id || p.Steps[i].State != CloseoutStateDone {
			return false
		}
	}
	want := p.Digest
	p.Digest = ""
	got, err := digestJSON(p)
	return err == nil && got == want
}

func legacySpecScope(scope string) bool {
	slug, ok := strings.CutPrefix(scope, "spec:")
	return ok && ValidateSlug(slug) == nil
}

func legacyMutations(raw []byte) bool {
	var r struct {
		Total  int  `json:"total"`
		Killed *int `json:"killed"`
		Rows   []struct {
			Name    string `json:"mutation"`
			Tests   string `json:"tests"`
			Verdict string `json:"verdict"`
		} `json:"mutations"`
	}
	if DecodeStrictJSON(raw, &r) != nil || r.Total <= 0 || r.Total != len(r.Rows) || r.Killed == nil {
		return false
	}
	killed := 0
	for _, m := range r.Rows {
		if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Tests) == "" {
			return false
		}
		switch m.Verdict {
		case "killed":
			killed++
		case "survived":
		default:
			return false
		}
	}
	return killed == *r.Killed
}

func legacyExtraGroup(raw []byte, fields map[string]json.RawMessage) string {
	switch {
	case fields["steps"] != nil:
		if legacyTerminal(raw) {
			return "legacy-terminal-plans"
		}
	case fields["review"] != nil && fields["lifecycle_done"] != nil:
		var c CloseoutState
		if DecodeStrictJSON(raw, &c) == nil && c.SchemaVersion == 1 && legacySpecScope(c.Scope) &&
			c.Scope == c.Review.Scope && isSHA256(c.ScopeDigest) && c.ScopeDigest == c.Review.ScopeDigest &&
			c.Terminal && c.LifecycleDone && c.NextAction == "none" &&
			c.Blockers != nil && len(c.Blockers) == 0 && legacyReviewCheck(fields["review"]) {
			return "legacy-closeout-checks"
		}
	case fields["parser_version"] != nil:
		var d DesignDeltaReport
		if DecodeStrictJSON(raw, &d) == nil && d.SchemaVersion == 1 && d.ParserVersion == "pose-design-delta/v2" &&
			d.Status == "observed" && legacySpecScope(d.Scope) && isSHA256(d.InputDigest) &&
			d.InputDigest == d.CacheKey && isSHA256(d.Subject.PatchDigest) && d.Subject.Entries > 0 &&
			d.Subject.Entries == d.Coverage.FilesInSubject && d.Coverage.FilesObserved == d.Subject.Entries &&
			!d.Coverage.Truncated && d.Coverage.BytesRead >= 0 && d.Coverage.BytesRead <= d.Coverage.MaxBytes &&
			d.Subject.Entries <= d.Coverage.MaxFiles && len(d.Coverage.Detectors) > 0 {
			return "legacy-design-coverage"
		}
	case fields["mutations"] != nil:
		if legacyMutations(raw) {
			return "legacy-mutations"
		}
	}
	return ""
}

// Record only whole JSON values. Never open a path supplied by a report.
// A mention protects a dependency, without certifying the referring document.
func (s *storageScan) observeResultLinks(raw []byte, rel string) {
	var doc any
	if json.Unmarshal(raw, &doc) != nil {
		return
	}
	var visit func(string, any)
	visit = func(key string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				visit(k, item)
			}
		case []any:
			for _, item := range x {
				visit(key, item)
			}
		case string:
			// Historical reproduction records quote the interpreter and script
			// as one command. Accept only literal arguments, never evaluate them.
			if key == "reproduce" || key == "command" {
				if args, ok := strings.CutPrefix(x, "python3 -I "); ok {
					if strings.ContainsAny(args, "\\\"'`$;&|<>*?[]{}()!\t\r\n") {
						return
					}
					script, _, _ := strings.Cut(args, " ")
					if !strings.HasSuffix(script, ".py") {
						return
					}
					x = script
				}
			}
			switch {
			case isSHA256(x):
				x = strings.ToLower(x)
			case len(x) == 64 && isLowerHex(x) && strings.HasSuffix(key, "sha256"):
				x = "sha256:" + x
			case s.sources != nil && strings.HasSuffix(x, "-findings.md"):
				x = findingsTarget(x, s.report.Layout)
				if x == "" {
					return
				}
			case strings.HasPrefix(x, instancePrefix) && strings.HasPrefix(LayoutV1Name(x), "results/"):
				x = resultTarget(x, s.report.Layout)
				if x == "" {
					return
				}
			case (key == "probe_harness" || key == "probe_script") && !strings.ContainsAny(x, "\\\x00\r\n") && path.Base(x) == x && strings.HasSuffix(x, ".py"):
				x = path.Join(path.Dir(rel), x)
			default:
				return
			}
			s.linkResult(rel, x)
		}
	}
	visit("", doc)
}

// Terminal summaries describe historical observations only. Require every
// binding row, or the complete ordered footer, including its final newline.
func legacyTextGroup(raw []byte) string {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return ""
	}
	text := strings.TrimSuffix(string(raw), "\n")
	switch {
	case goPackageResult(text, "ok  "):
		return "legacy-go-test-summaries"
	case strings.HasPrefix(text, "- ") && strings.Contains(text, " matrix bound for review ("):
		owner := ""
		for row := range strings.SplitSeq(text, "\n") {
			fields := strings.Split(row, " ")
			if len(fields) != 8 || fields[0] != "-" || ValidateSlug(fields[2]) != nil || owner != "" && fields[2] != owner || strings.Join(fields[3:7], " ") != "matrix bound for review" {
				return ""
			}
			if _, err := time.Parse(time.RFC3339, fields[1]); err != nil {
				return ""
			}
			revision := fields[7]
			if len(revision) != 10 || revision[0] != '(' || revision[9] != ')' || !isLowerHex(revision[1:9]) {
				return ""
			}
			owner = fields[2]
		}
		return "legacy-matrix-bindings"
	case strings.HasPrefix(text, "surface.spec="):
		lines := strings.Split(text, "\n")
		if len(lines) == 5 && ValidateSlug(strings.TrimPrefix(lines[0], "surface.spec=")) == nil &&
			legacyCounts(lines[1:4], "surface.targets", "surface.results", "surface.findings") &&
			strings.HasPrefix(lines[4], "surface.provenance_digest=") && isSHA256(strings.TrimPrefix(lines[4], "surface.provenance_digest=")) {
			return "legacy-surface-summaries"
		}
	case strings.Contains(text, "recurrence.flapping_keys="):
		lines := strings.Split(text, "\n")
		if len(lines) >= 6 && legacyCounts(lines[len(lines)-6:], "recurrence.flapping_keys", "recurrence.resolved_clusters", "recurrence.window_days", "recurrence.threshold", "recurrence.records_scanned", "recurrence.flagged_keys") {
			values := lines[len(lines)-6:]
			for _, i := range []int{2, 3} {
				_, v, _ := strings.Cut(values[i], "=")
				if strings.Trim(v, "0") == "" {
					return ""
				}
			}
			return "legacy-recurrence-summaries"
		}

	}
	return ""
}

func legacyCounts(lines []string, keys ...string) bool {
	if len(lines) < len(keys) {
		return false
	}
	for i, key := range keys {
		value, ok := strings.CutPrefix(lines[i], key+"=")
		if !ok {
			return false
		}
		if _, err := strconv.ParseUint(value, 10, 64); err != nil {
			return false
		}
	}
	return true
}
