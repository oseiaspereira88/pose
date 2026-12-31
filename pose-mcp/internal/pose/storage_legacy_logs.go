package pose

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Accept complete machine-shaped rows and footers. Plain prose, partial
// commands and fragments of an otherwise familiar log stay unresolved.
var (
	legacySteps      = regexp.MustCompile(`^([1-9][0-9]*) step\(s\) · ([1-9][0-9]*) pass · ([0-9]+(?:\.[0-9]+)?s)$`)
	legacyWarnings   = regexp.MustCompile(`^Result: SUCCESS — \(strict mode\) with ([1-9][0-9]*) warning\(s\)\.$`)
	legacySourceLine = regexp.MustCompile(`^[a-zA-Z0-9_./-]+\.go:[1-9][0-9]*:.+$`)
)

func legacyLogGroup(raw []byte, extension string) string {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' || bytes.IndexByte(raw, 0) >= 0 || !utf8.Valid(raw) {
		return ""
	}
	text := strings.TrimSuffix(string(raw), "\n")
	lines := strings.Split(text, "\n")
	n := len(lines)
	last := lines[n-1]
	switch strings.ToLower(extension) {
	case ".jsonl":
		for _, line := range lines {
			var e struct {
				Args   []string `json:"args"`
				Locale string   `json:"LC_ALL"`
				Lang   string   `json:"LANG"`
			}
			if rejectDuplicateJSONKeys([]byte(line), false, true) != nil || DecodeStrictJSON([]byte(line), &e) != nil ||
				e.Locale == "" || e.Lang == "" || len(e.Args) < 3 || e.Args[0] != "-C" || e.Args[1] == "" || e.Args[2] == "" {
				return ""
			}
		}
		return "legacy-git-environment-traces"
	case ".txt":
		for _, line := range lines {
			if !legacySourceLine.MatchString(line) || strings.Contains(line[:strings.IndexByte(line, ':')], "..") {
				return ""
			}
		}
		return "legacy-source-locations"
	case ".log":
	default:
		return ""
	}
	switch {
	case strings.HasPrefix(text, "[module] ") && n >= 5:
		if strings.HasPrefix(last, "json: ") && strings.HasSuffix(last, ".json") {
			n--
		}
		footer := legacySteps.FindStringSubmatch(lines[n-2])
		if len(footer) == 0 || footer[1] != footer[2] || lines[n-1] != "Result: SUCCESS" {
			return ""
		}
		started, passed := 0, 0
		for _, line := range lines[:n-2] {
			if strings.HasPrefix(line, "  -> ") {
				started++
			}
			if strings.HasPrefix(line, "  <- ") {
				fields := strings.Fields(line)
				if len(fields) < 4 || fields[2] != "pass" {
					return ""
				}
				passed++
			}
		}
		if started == passed && strconv.Itoa(passed) == footer[1] {
			return "legacy-validation-summaries"
		}
	case strings.HasPrefix(text, "---\n") && n > 6:
		if !legacySuccess(last) || lines[n-2] != "lint.specs.failed=0" || lines[n-4] != "" {
			return ""
		}
		count := 0
		finished := 0
		for _, line := range lines[:n-4] {
			if strings.HasPrefix(line, "spec.path=") && strings.HasSuffix(line, ".md") {
				count++
			}
			if line == "spec.amendments.failures=0" {
				finished++
			}
		}
		if count > 0 && count == finished && lines[n-3] == "lint.specs.checked="+strconv.Itoa(count) {
			return "legacy-spec-lint-summaries"
		}
	case strings.HasPrefix(text, "⚠ warning "):
		match := legacyWarnings.FindStringSubmatch(last)
		if len(match) == 2 && match[1] == strconv.Itoa(n-1) && strings.Count("\n"+text, "\n⚠ warning ") == n-1 {
			return "legacy-structural-summaries"
		}
	case n == 4 && legacySuccess(last) && legacyCounts(lines, "history.untracked", "history.modified_unstaged", "history.staged_or_clean"):
		return "legacy-history-summaries"
	case n == 7 && legacySuccess(last) && legacyCounts(lines, "knowledge.schema.errors", "knowledge.schema.warnings", "knowledge.schema.checked", "knowledge.overdue_count", "knowledge.max_overdue", "knowledge.ref_failures"):
		return "legacy-knowledge-summaries"
	case strings.HasPrefix(text, "?   \t"), strings.HasPrefix(text, "ok  \t"):
		tests := 0
		for _, line := range lines {
			if strings.HasPrefix(line, "?   \t") && strings.HasSuffix(line, "\t[no test files]") &&
				strings.Count(line, "\t") == 2 && strings.Contains(line, "/") {
				continue
			}
			if !goPackageResult(line, "ok  ") {
				return ""
			}
			tests++
		}
		if tests > 0 {
			return "legacy-go-test-summaries"
		}
	case strings.HasPrefix(text, "=== RUN   ") || strings.HasPrefix(text, "--- FAIL: "):
		if n >= 4 && last == "FAIL" && lines[n-3] == "FAIL" && goPackageResult(lines[n-2], "FAIL") && strings.Contains(text, "--- FAIL: Test") {
			return "legacy-go-test-failures"
		}
		if n >= 3 && lines[n-2] == "PASS" && goPackageResult(last, "ok  ") && strings.Contains(text, "--- PASS: Test") &&
			!strings.Contains(text, "--- FAIL: ") {
			return "legacy-go-test-summaries"
		}
	}
	return legacyCommandLog(lines)
}

func legacySuccess(line string) bool {
	return line == "Resultado: SUCESSO" || line == "Result: SUCCESS"
}

func goPackageResult(line, status string) bool {
	fields := strings.Split(line, "\t")
	if len(fields) != 3 || fields[0] != status || !strings.Contains(fields[1], "/") || strings.ContainsAny(fields[1], " \r") {
		return false
	}
	duration, err := time.ParseDuration(fields[2])
	return err == nil && duration >= 0
}

// These CLI records have a fixed, ordered header. Diagnostic lines after
// that header are informational and cannot authorize a recorded outcome.
func legacyCommandLog(lines []string) string {
	n := len(lines)
	header := func(prefix, keys string) map[string]string {
		values := map[string]string{}
		for i, key := range strings.Fields(keys) {
			if i >= n {
				return nil
			}
			v, ok := strings.CutPrefix(lines[i], prefix+"."+key+"=")
			if !ok || v == "" {
				return nil
			}
			values[key] = v
		}
		return values
	}
	warnings := func(start int) bool {
		for _, line := range lines[start:] {
			if !strings.HasPrefix(line, "[WARN] ") {
				return false
			}
		}
		return true
	}
	switch {
	case strings.HasPrefix(lines[0], "closeout_plan."):
		h := header("closeout_plan", "scope digest step.context blocker")
		if n == 5 && legacySpecScope(h["scope"]) && isSHA256(h["digest"]) &&
			strings.HasPrefix(h["step.context"], "blocked — ") &&
			lines[4] == "Error: pose close: step context is blocked: "+strings.TrimPrefix(h["step.context"], "blocked — ") {
			return "legacy-closeout-blockers"
		}
	case strings.HasPrefix(lines[0], "closeout.scope="):
		h := header("closeout", "scope digest lifecycle_done review_approved terminal next_action review_assurance")
		if !legacySpecScope(h["scope"]) || !isSHA256(h["digest"]) || h["review_approved"] != "true" || h["terminal"] != h["lifecycle_done"] {
			return ""
		}
		if n == 7 && h["terminal"] == "true" && h["next_action"] == "none" || n == 8 && h["terminal"] == "false" &&
			h["next_action"] != "none" && lines[7] == "[ERROR] lifecycle status is not done" {
			return "legacy-closeout-summaries"
		}
	case strings.HasPrefix(lines[0], "review_verify."):
		h := header("review_verify", "scope state fresh approved next_action assurance")
		if legacySpecScope(h["scope"]) && (h["state"] == "closed" || h["state"] == "ready-to-close") && h["fresh"] == "true" &&
			h["approved"] == "true" && warnings(6) {
			return "legacy-review-summaries"
		}
	case strings.HasPrefix(lines[0], "review."):
		h := header("review", "scope required profile digest fresh approved assurance")
		if legacySpecScope(h["scope"]) && h["required"] == "true" && isSHA256(h["digest"]) && h["fresh"] == "true" &&
			h["approved"] == "true" && warnings(7) {
			return "legacy-review-summaries"
		}
	case strings.HasPrefix(lines[0], "review_bundle."):
		h := header("review_bundle", "id digest scope state subject.patch_digest subject.tree_digest criteria tools evidence")
		if legacySpecScope(h["scope"]) && h["state"] == "sealed" && legacySealID(h["id"], h["digest"]) &&
			isSHA256(h["subject.patch_digest"]) && isSHA256(h["subject.tree_digest"]) &&
			legacyCounts(lines[6:9], "review_bundle.criteria", "review_bundle.tools", "review_bundle.evidence") && warnings(9) {
			return "legacy-seal-summaries"
		}
	case strings.HasPrefix(lines[0], "review_attestation."):
		h := header("review_attestation", "plan bundle_id bundle_digest")
		if !legacySealID(h["bundle_id"], h["bundle_digest"]) {
			return ""
		}
		switch h["plan"] {
		case "record":
			if n == 5 && isSHA256(strings.TrimPrefix(lines[3], "review_attestation.plan_digest=")) &&
				strings.HasPrefix(lines[3], "review_attestation.plan_digest=") && lines[4] == "review_attestation.apply=false" {
				return "legacy-attestation-previews"
			}
		case "auto-attest":
			if n < 9 || !legacyAgent(strings.TrimPrefix(lines[3], "review_attestation.reviewer=")) ||
				!strings.HasPrefix(lines[3], "review_attestation.reviewer=") ||
				!legacyCounts(lines[4:7], "review_attestation.criteria_count", "review_attestation.tools_count", "review_attestation.pending_count") ||
				lines[6] != "review_attestation.pending_count="+strconv.Itoa(n-9) || lines[7] != "review_attestation.complete=false" ||
				lines[8] != "review_attestation.apply=false" {
				return ""
			}
			for _, line := range lines[9:] {
				if !strings.HasPrefix(line, "review_attestation.pending=") || strings.Count(line, "|") != 2 {
					return ""
				}
			}
			return "legacy-attestation-previews"
		}
	case strings.HasPrefix(lines[0], "artifact."):
		h := header("artifact", "spec change_set change_set.base change_set.head change_set.commits diff_digest claims observed findings")
		if ValidateSlug(h["spec"]) != nil || !legacyRevision(h["change_set.base"]) || !legacyRevision(h["change_set.head"]) ||
			!isSHA256(h["diff_digest"]) || !legacyCounts(lines[6:9], "artifact.claims", "artifact.observed", "artifact.findings") ||
			(n-9)%3 != 0 || h["findings"] != strconv.Itoa((n-9)/3) {
			return ""
		}
		for i := 9; i < n; i += 3 {
			if !strings.HasPrefix(lines[i], "⚠ warning ") || !strings.HasPrefix(lines[i+1], "    ") || !strings.HasPrefix(lines[i+2], "    fix: ") {
				return ""
			}
		}
		return "legacy-artifact-summaries"
	case strings.HasPrefix(lines[0], "Discovered "):
		if n < 3 || n%2 != 1 || lines[0] != "Discovered "+strconv.Itoa((n-1)/2)+" components:" {
			return ""
		}
		for i := 1; i < n; i += 2 {
			fields := strings.Fields(lines[i])
			if len(fields) < 4 || fields[0] != "-" || fields[2] != "LOC:" || !strings.HasPrefix(lines[i+1], "assess.freshness."+fields[1]+"=") {
				return ""
			}
		}
		return "legacy-assessment-summaries"
	}
	return ""
}
