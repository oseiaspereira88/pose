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

// Only identify the envelope. Review-specific probes and recurrence data
// are opaque and cannot be used to infer approval or authenticate a reviewer.
func legacyReviewEnvelope(fields map[string]json.RawMessage) bool {
	var spec, head, decision string
	var reviewer map[string]json.RawMessage
	var findings []struct{ ID, Severity, Title, Summary string }
	if string(fields["schema_version"]) != "1" || json.Unmarshal(fields["spec"], &spec) != nil || ValidateSlug(spec) != nil ||
		json.Unmarshal(fields["head"], &head) != nil || len(head) != 40 || !isLowerHex(head) ||
		json.Unmarshal(fields["decision"], &decision) != nil || decision != "changes-requested" ||
		json.Unmarshal(fields["findings"], &findings) != nil || len(findings) == 0 ||
		json.Unmarshal(fields["reviewer"], &reviewer) != nil {
		return false
	}
	seen := map[string]bool{}
	for _, finding := range findings {
		if strings.TrimSpace(finding.ID) == "" || seen[finding.ID] || strings.TrimSpace(finding.Title+finding.Summary) == "" {
			return false
		}
		seen[finding.ID] = true
		switch finding.Severity {
		case "critical", "high", "medium", "low":
		default:
			return false
		}
	}
	count := 0
	for _, key := range []string{"id", "principal", "identity"} {
		if value, ok := reviewer[key]; ok {
			var id string
			if json.Unmarshal(value, &id) != nil || !strings.HasPrefix(id, "agent:") || ValidateSlug(strings.TrimPrefix(id, "agent:")) != nil {
				return false
			}
			count++
		}
	}
	return count == 1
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
	case fields["reviewer"] != nil:
		if fields["generated_at"] == nil && fields["current"] == nil && fields["total"] == nil && legacyReviewEnvelope(fields) {
			return "legacy-review-envelopes"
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
	if s.resultLinks == nil {
		s.resultLinks = map[string]bool{}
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
				visit("", item)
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
			case strings.HasPrefix(x, ".pose/results/") || strings.HasPrefix(x, ".pose/delivery/results/"):
				if path.Clean(x) != x || strings.ContainsAny(x, "\\\x00\r\n") {
					return
				}
				x = SpellInLayout(x, s.report.Layout)
			case key == "probe_harness" && path.Base(x) == x && strings.HasSuffix(x, ".py"):
				x = path.Join(path.Dir(rel), x)
			default:
				return
			}
			s.resultLinks[x] = true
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
			return "legacy-recurrence-summaries"
		}
	case strings.HasPrefix(text, "ok  \t"):
		for row := range strings.SplitSeq(text, "\n") {
			fields := strings.Split(row, "\t")
			if len(fields) != 3 || fields[0] != "ok  " || !strings.Contains(fields[1], "/") || strings.ContainsAny(fields[1], " \r") {
				return ""
			}
			if duration, err := time.ParseDuration(fields[2]); err != nil || duration < 0 {
				return ""
			}
		}
		return "legacy-go-test-summaries"
	}
	return ""
}

func legacyCounts(lines []string, keys ...string) bool {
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
