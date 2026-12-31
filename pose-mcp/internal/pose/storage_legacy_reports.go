package pose

import (
	"encoding/json"
	"path"
	"strings"
	"time"
)

// Historical envelopes identify the producer's observation. Never infer
// that a decision, signature, command, or recorded outcome is trustworthy.
type legacyFields map[string]json.RawMessage

func (f legacyFields) text(key string) string {
	var v string
	if json.Unmarshal(f[key], &v) != nil {
		return ""
	}
	return v
}

func (f legacyFields) object(key string) legacyFields {
	var obj legacyFields
	if json.Unmarshal(f[key], &obj) != nil {
		return nil
	}
	return obj
}
func (f legacyFields) list(key string) []legacyFields {
	var rows []legacyFields
	if json.Unmarshal(f[key], &rows) != nil {
		return nil
	}
	return rows
}
func (f legacyFields) count(key string, n int) bool {
	var got *int
	return json.Unmarshal(f[key], &got) == nil && got != nil && *got == n
}
func legacyRevision(s string) bool { return len(s) == 40 && isLowerHex(s) }
func legacyHash(s string) bool     { return len(s) == 64 && isLowerHex(s) }

// Reject competing producer discriminators before trying any one parser.
// Some reviews embed mutation statistics as an object. Only an array
// denotes the independent mutation producer.
func ambiguousLegacyEnvelope(f legacyFields) bool {
	for key := range f {
		if key != "schema_version" && strings.EqualFold(key, "schema_version") {
			return true
		}
	}
	count := 0
	for _, key := range []string{"source_validation", "selected_project_id", "driver", "probe_script", "class_counts", "request", "parser_version", "steps", "current", "native_benchmarks", "policy_schema_version", "from_status", "review_bundle", "payload", "document_type"} {
		if f[key] != nil {
			count++
		}
	}
	if f["mutations"] != nil && f.object("mutations") == nil {
		count++
	}
	if count > 1 {
		return true
	}
	return f["reviewer"] != nil && count > 0 && f["review_bundle"] == nil
}

func legacySourceAnalysis(f legacyFields) bool {
	doc := f.text("document_type")
	rev := f.text("source_revision")
	if doc == "analysis_reconciliation" {
		items := f.list("items")
		if !legacyRevision(rev) || !legacyRevision(f.text("previous_source_revision")) || len(items) == 0 || len(f.object("snapshot")) == 0 {
			return false
		}
		seen := map[string]bool{}
		for _, row := range items {
			id := row.text("previous_id")
			if id == "" || seen[id] || row.text("title") == "" || row.text("classification") == "" {
				return false
			}
			seen[id] = true
		}
		return true
	}
	rows := f.list("sources")
	if len(rows) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, r := range rows {
		name := r.text("path")
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) ||
			name != path.Clean(name) || strings.ContainsAny(name, "\\\r\n\x00") || seen[name] || !legacyHash(r.text("sha256")) {
			return false
		}
		seen[name] = true
	}
	switch doc {
	case "trust_chain_analysis", "delegated_review_analysis", "actions_obligations_analysis":
		items := f.list("items")
		if !legacyRevision(rev) || len(items) == 0 || f["front"] != nil {
			return false
		}
		for _, item := range items {
			if item.text("id") == "" || item.text("title") == "" || item.text("priority") == "" {
				return false
			}
		}
		return doc == "trust_chain_analysis" || f.object("counts").count("backlog_candidates", len(items))
	case "proposed-consolidated-backlog":
		units, candidates := f.list("units"), f.list("source_candidates")
		counts := f.object("counts")
		return f.count("front", 10) && legacyRevision(rev) && len(units) > 0 && len(candidates) > 0 && counts.count("canonical_units", len(units)) && counts.count("source_candidates", len(candidates)) && len(f.object("candidate_ownership")) == len(candidates)
	case "":
		if f["document_type"] != nil {
			return false
		}
		switch string(f["front"]) {
		case "5", "6", "7":
			probes := f.object("probes")
			return legacyRevision(f.text("baseline_commit")) && legacyHash(probes.text("binary_sha256")) && len(probes.object("observations")) > 0 && len(f.object("validation")) > 0
		case "8":
			return legacyRevision(rev) && len(f.object("pr_validation")) > 0 && len(f.object("query_benchmarks")) > 0
		case "9":
			return legacyRevision(rev) && len(f.object("pr_validation")) > 0 && len(f.object("black_box_probes")) > 0
		}
	}
	return false
}

// A differential probe compares the same named observations from two
// independently identified binaries. Driver names are data only.
func legacyProbeComparison(f legacyFields) bool {
	before, script, key := "before", "driver", "probes"
	if f["schema_version"] != nil {
		if !f.count("schema_version", 1) || f["driver"] != nil || f["before"] != nil {
			return false
		}
		before, script, key = "base", "probe_script", "observations"
	}
	if ValidateSlug(f.text("spec")) != nil || !strings.HasSuffix(resultTarget(f.text(script), 1), ".py") {
		return false
	}
	left, right := f.object(before), f.object("after")
	a, b := left.object(key), right.object(key)
	if !legacyHash(left.text("binary_sha256")) || !legacyHash(right.text("binary_sha256")) || len(a) == 0 || len(a) != len(b) {
		return false
	}
	for name := range a {
		if name == "" || len(a.object(name)) == 0 || len(b.object(name)) == 0 {
			return false
		}
	}
	return true
}

func legacyReviewSeries(f legacyFields) bool {
	if ValidateSlug(f.text("spec")) != nil || !legacyRevision(f.text("reviewed_head")) ||
		!legacyAgent(f.text("reviewer")) || f.text("decision") != "approved" || len(f.object("native_closeout")) == 0 {
		return false
	}
	rounds := f.list("rounds")
	for i, round := range rounds {
		if i == 0 || round["schema_version"] != nil || round["spec"] != nil {
			if !round.count("schema_version", 1) || round.text("spec") != f.text("spec") {
				return false
			}
		}
		if round.text("decision") != "approved" && round.text("decision") != "changes-requested" {
			return false
		}
		if round.text("reviewer") != f.text("reviewer") || !legacyRevision(round.text("reviewed_head")) {
			return false
		}
	}
	return len(rounds) > 0 && rounds[len(rounds)-1].text("reviewed_head") == f.text("reviewed_head") && rounds[len(rounds)-1].text("decision") == f.text("decision")
}

func legacyAgent(name string) bool {
	id, ok := strings.CutPrefix(name, "agent:")
	return ok && ValidateSlug(id) == nil
}

// Different generations used a spec slug, a typed scope, or a PR number
// paired with the full reviewed revision. Short Git prefixes are ambiguous.
func legacyIndependentReview(f legacyFields) bool {
	if f["current"] != nil || f["total"] != nil || f["mutations"] != nil && f.object("mutations") == nil ||
		f["mode"] != nil || f["steps"] != nil || f["payload"] != nil {
		return false
	}
	head, spec := f.text("head"), f.text("spec")
	if scope := f.text("scope"); scope != "" {
		if !legacySpecScope(scope) || spec != "" && scope != "spec:"+spec {
			return false
		}
		spec = strings.TrimPrefix(scope, "spec:")
	}
	if subject := f.object("review_scope"); subject != nil {
		if head != "" || spec != "" {
			return false
		}
		head, spec = subject.text("head"), subject.text("spec")
	}
	if r := f.text("reviewed_head"); r != "" {
		if head != "" && head != r {
			return false
		}
		head = r
	}
	if r := f.object("subject").text("head"); r != "" {
		if head != "" && head != r {
			return false
		}
		head = r
	}
	var pr int
	if !legacyRevision(head) || ValidateSlug(spec) != nil && (spec != "" || json.Unmarshal(f["pr"], &pr) != nil || pr <= 0) {
		return false
	}
	reviewer := f.text("reviewer")
	if obj := f.object("reviewer"); obj != nil {
		for _, key := range []string{"id", "principal", "identity"} {
			if obj[key] != nil {
				if key == "identity" && reviewer != "" && !strings.HasPrefix(obj.text(key), "agent:") {
					continue
				}
				if reviewer != "" || !legacyAgent(obj.text(key)) {
					return false
				}
				reviewer = obj.text(key)
			}
		}
	}
	if !legacyAgent(reviewer) {
		return false
	}
	switch f.text("decision") {
	case "approved":
		if f["blocking"] != nil || f["merge_blockers"] != nil {
			return false
		}
		if seal := f.object("sealed_bundle"); seal != nil && f["findings"] == nil {
			return seal.text("state") == "sealed" && legacySealID(seal.text("id"), seal.text("digest")) && isSHA256(seal.text("plan_digest")) && validReviewAttestationID(f.text("attestation_id")) && legacyClosedReview(f.object("review_verify"))
		}
		return f.list("findings") != nil && len(f.list("findings")) == 0 && (len(f.object("checks")) > 0 || legacyHash(f.text("outputs_manifest_sha256")))
	case "changes-requested":
		if obj := f.object("findings"); obj != nil {
			var ids []string
			if !isSHA256(f.text("plan_digest")) || f["blocking"] != nil || f["merge_blockers"] != nil ||
				json.Unmarshal(obj["merge_blocking"], &ids) != nil || len(ids) == 0 {
				return false
			}
			seen := map[string]bool{}
			for _, id := range ids {
				if strings.TrimSpace(id) == "" || seen[id] {
					return false
				}
				seen[id] = true
			}
			return true
		}
		key := "findings"
		if f["blocking"] != nil {
			if f[key] != nil {
				return false
			}
			key = "blocking"
		} else if f[key] == nil {
			key = "merge_blockers"
		}
		findings := f.list(key)
		if len(findings) == 0 {
			return false
		}
		seen := map[string]bool{}
		blockers := 0
		for _, finding := range findings {
			if finding.text("classification") == "merge-blocker" {
				blockers++
			}
			id := finding.text("id")
			if strings.TrimSpace(id) == "" || seen[id] || strings.TrimSpace(finding.text("title")+finding.text("summary")) == "" {
				return false
			}
			seen[id] = true
			switch finding.text("severity") {
			case "critical", "high", "medium", "low":
			default:
				return false
			}
		}
		return key == "merge_blockers" || f["merge_blockers"] == nil || blockers > 0 && f.count("merge_blockers", blockers)
	}
	return false
}

func legacySealedBundle(b ReviewBundle) bool {
	if b.SchemaVersion != 1 || b.State != "sealed" || !legacySpecScope(b.Payload.Scope.Ref) || !legacySealID(b.BundleID, b.BundleDigest) {
		return false
	}
	if _, err := time.Parse(time.RFC3339, b.SealedAt); err != nil {
		return false
	}
	digest, err := reviewBundlePayloadDigest(b.Payload)
	return err == nil && digest == b.BundleDigest
}

func legacyReportGroup(raw []byte, f legacyFields) string {
	if f["driver"] != nil || f["probe_script"] != nil {
		if legacyProbeComparison(f) {
			return "legacy-probe-comparisons"
		}
		return ""
	}
	if f["schema_version"] == nil {
		if group := legacyExecution(raw, f); group != "" {
			return group
		}
		var v ReviewBundleVerification
		if f["attestation"] != nil && f["bundle"] != nil && DecodeStrictJSON(raw, &v) == nil && v.Bundle != nil &&
			v.Attestation != nil && legacySealedBundle(*v.Bundle) && v.Scope == v.Bundle.Payload.Scope.Ref && v.State == "closed" &&
			v.Fresh && v.Approved && v.Attestation.BundleID == v.Bundle.BundleID &&
			v.Attestation.BundleDigest == v.Bundle.BundleDigest && validReviewAttestationID(v.Attestation.AttestationID) {
			return "legacy-review-verifications"
		}
		return ""
	}
	if !f.count("schema_version", 1) {
		if f.count("schema_version", 2) && legacyReviewSeries(f) {
			return "legacy-review-series"
		}
		return ""
	}
	switch {
	case f["document_type"] != nil && f.text("document_type") == "pose-implementation-plan":
		return legacyCatalogue(raw, f)
	case f["sources"] != nil || f["document_type"] != nil:
		if legacySourceAnalysis(f) {
			return "legacy-source-analyses"
		}
	case f["reviewer"] != nil:
		if rounds := f.object("rounds"); len(rounds) == 2 && legacyAgent(f.text("reviewer")) &&
			ValidateSlug(f.text("spec")) == nil && f.text("final_decision") == "approved (round 2)" && f["decision"] == nil {
			a, b := rounds.object("1"), rounds.object("2")
			if legacyRevision(a.text("head")) && legacyRevision(b.text("head")) && a.text("decision") == "changes-requested" &&
				b.text("decision") == "approved" && string(a["closed"]) == "false" && string(b["closed"]) == "true" {
				return "legacy-review-series"
			}
		}
		if legacyIndependentReview(f) {
			return "legacy-review-envelopes"
		}
	case f["payload"] != nil:
		var b ReviewBundle
		if DecodeStrictJSON(raw, &b) == nil && legacySealedBundle(b) {
			return "legacy-sealed-bundles"
		}
	case f["policy_schema_version"] != nil:
		var p ReviewPlan
		if DecodeStrictJSON(raw, &p) == nil && legacySpecScope(p.Scope) && isSHA256(p.ScopeDigest) && isSHA256(p.PlanDigest) &&
			p.PolicySchemaVersion > 0 && p.BaseProfile != "" && len(p.Criteria) > 0 && p.Tools != nil {
			return "legacy-review-plans"
		}
	case f["roadmap"] != nil:
		var r struct {
			Roadmap, Status    string
			Terminal           *bool
			Criteria           []json.RawMessage
			Blockers, Warnings []string
		}
		if json.Unmarshal(raw, &r) == nil && ValidateSlug(r.Roadmap) == nil && r.Terminal != nil && !*r.Terminal &&
			r.Status == "active" && r.Blockers != nil && r.Warnings != nil && r.Criteria != nil && isSHA256(f.text("graph_digest")) {
			return "legacy-roadmap-checks"
		}
	case f["change_sets"] != nil:
		var g DeliveryIntegrityGraph
		if DecodeStrictJSON(raw, &g) == nil && isSHA256(g.InputDigest) && isSHA256(g.ProvenanceDigest) &&
			len(g.ChangeSets) > 0 && g.Claims != nil && g.Nodes != nil && g.Edges != nil && g.Findings != nil && g.Reverse != nil {
			return "legacy-artifact-checks"
		}
	case f.text("phase") == "recorded":
		scopes, run := f.list("scopes"), f.object("source_validation")
		if len(scopes) == 0 || !legacyRevision(run.text("git_head")) || run.text("outcome") != "pass" || !run.positive("checks") {
			return ""
		}
		seen := map[string]bool{}
		for _, scope := range scopes {
			slug := scope.text("scope")
			if scope["spec"] != nil {
				if scope["scope"] != nil {
					return ""
				}
				slug = "spec:" + scope.text("spec")
			}
			if ref, err := ParseScopeRef(slug); err != nil || ref.String() != slug || seen[slug] ||
				!validReviewBundleID(scope.text("bundle_id")) || !isSHA256(scope.text("plan_digest")) ||
				string(scope["approved"]) != "true" || string(scope["fresh"]) != "true" {
				return ""
			}
			seen[slug] = true
		}
		return "legacy-dependency-reviews"
	case f["phase"] != nil && f["spec"] != nil:
		var r StartStatus
		if DecodeStrictJSON(raw, &r) == nil && ValidateSlug(r.Spec) == nil && r.Phase == "started" && r.Status == "done" &&
			r.Nodes != nil && r.Obligations != nil {
			return "legacy-start-status"
		}
	default:
		return legacyCatalogue(raw, f)
	}
	return ""
}

func legacySealID(id, digest string) bool {
	return isSHA256(digest) && id == "rvb-"+strings.TrimPrefix(digest, "sha256:")[:16]
}

func legacyClosedReview(f legacyFields) bool {
	return f.text("state") == "closed" && string(f["approved"]) == "true" && string(f["fresh"]) == "true"
}

func (f legacyFields) positive(key string) bool {
	var n int
	return json.Unmarshal(f[key], &n) == nil && n > 0
}

// Execution summaries predate the common schema. Require the discriminating
// fields of a single producer, including its subject and output bindings.
func legacyExecution(raw []byte, f legacyFields) string {
	switch {
	case f["preserved_review"] != nil:
		r := f.object("preserved_review")
		if legacySpecScope(f.text("scope")) && legacyRevision(f.text("base_main")) &&
			legacyRevision(f.text("published_candidate")) && legacyRevision(f.text("published_candidate_tree")) &&
			validReviewBundleID(r.text("bundle")) && validReviewAttestationID(r.text("attestation")) &&
			legacyClosedReview(f.object("published_native_verification").object("review-verify")) {
			return "legacy-publication-checks"
		}
	case f["scanner"] != nil:
		var prints []string
		if strings.HasPrefix(f.text("scanner"), "gitleaks v") && strings.HasPrefix(f.text("command"), "gitleaks git ") &&
			f.count("exit_code", 1) && json.Unmarshal(f["fingerprints"], &prints) == nil && len(prints) > 0 &&
			f.count("findings", len(prints)) {
			for _, p := range prints {
				parts := strings.Split(p, ":")
				if len(parts) != 4 || !legacyRevision(parts[0]) || parts[1] == "" || parts[2] == "" || parts[3] == "" {
					return ""
				}
			}
			return "legacy-scanner-summaries"
		}
	case f["checked_head"] != nil:
		units, counts := f.list("units"), f.object("spec_reference_status_counts")
		if !legacyRevision(f.text("checked_head")) || len(units) == 0 || !f.count("unit_count", len(units)) || !f.count("status_mismatch_count", 0) {
			return ""
		}
		got := map[string]int{}
		for _, u := range units {
			refs := u.list("spec_refs")
			if u.text("unit") == "" || refs == nil {
				return ""
			}
			for _, r := range refs {
				status := r.text("actual_status")
				if status == "" || status != r.text("planned_status") || string(r["matches"]) != "true" || r.text("path") == "" {
					return ""
				}
				got[status]++
			}
		}
		if len(got) == 0 || len(got) != len(counts) {
			return ""
		}
		for k, n := range got {
			if !counts.count(k, n) {
				return ""
			}
		}
		return "legacy-plan-reconciliations"
	case f["request"] != nil:
		var a ActionRequestView
		if DecodeStrictJSON(raw, &a) == nil && a.Request.SchemaVersion == 1 && a.Request.ID != "" && a.State == "answered" &&
			a.Answer != "" && a.AnsweredBy != "" && a.Revision == 2 && len(a.Events) == 2 {
			first, last := a.Events[0], a.Events[1]
			if first.Seq == 1 && first.Type == "opened" && first.Request != nil && first.Request.ID == a.Request.ID &&
				last.Seq == 2 && last.Type == "answered" && last.Actor == a.AnsweredBy && last.Answer == a.Answer {
				return "legacy-action-answers"
			}
		}
	case f["phases"] != nil:
		var r struct {
			Readiness
			Phases []PhaseReadiness `json:"phases"`
		}
		if DecodeStrictJSON(raw, &r) == nil && ValidateSlug(r.Slug) == nil && terminalStatuses[r.Status] && r.Terminal &&
			string(f["ready"]) == "false" && r.WaitingOn != nil && len(r.Phases) > 0 {
			for _, p := range r.Phases {
				if p.Phase == "" || p.State == "" {
					return ""
				}
			}
			return "legacy-readiness"
		}
	case f["change_sets"] != nil:
		changes := f.list("change_sets")
		if len(changes) > 0 && strings.HasPrefix(f.text("command"), "pose artifact-check ") &&
			legacyRevision(f.text("source_head")) && f.count("exit_code", 0) && isSHA256(f.text("input_digest")) &&
			isSHA256(f.text("provenance_digest")) {
			for _, change := range changes {
				if !legacyRevision(change.text("resolved_head")) || !legacyRevision(change.text("resolved_base")) ||
					!isSHA256(change.text("diff_digest")) || ValidateSlug(change.text("spec")) != nil {
					return ""
				}
			}
			return "legacy-artifact-summaries"
		}
	case f["document_type"] != nil:
		var command []string
		if f.text("document_type") == "surface-check-execution-summary" && legacyRevision(f.text("qualification_head")) &&
			legacySpecScope(f.text("scope")) && json.Unmarshal(f["command"], &command) == nil && len(command) >= 4 &&
			command[0] == "pose" && command[1] == "surface-check" && command[2] == "--spec" &&
			"spec:"+command[3] == f.text("scope") && f.count("exit_code", 0) && legacyHash(f.text("raw_output_sha256")) &&
			f.positive("raw_output_bytes") && isSHA256(f.text("native_input_digest")) &&
			isSHA256(f.text("native_provenance_digest")) {
			return "legacy-surface-summaries"
		}
	case f["review_bundle"] != nil:
		if legacyRevision(f.text("source_head")) && legacySpecScope(f.text("scope")) && legacyAgent(f.text("reviewer")) &&
			validReviewBundleID(f.text("review_bundle")) && validReviewAttestationID(f.text("review_attestation")) &&
			isSHA256(f.text("closeout_plan_digest")) && f.text("review_state") == "closed" && string(f["fresh"]) == "true" &&
			string(f["approved"]) == "true" && string(f["terminal"]) == "true" {
			return "legacy-publication-checks"
		}
	case f["gates"] != nil:
		gates := f.list("gates")
		if legacyRevision(f.text("reviewed_head")) && validReviewBundleID(f.text("bundle_id")) &&
			validReviewAttestationID(f.text("attestation_id")) && legacyClosedReview(f.object("review_verify")) && len(gates) > 0 {
			for _, g := range gates {
				if !strings.HasPrefix(g.text("command"), "pose ") || !g.count("exit_code", 0) || g.text("stdout") == "" {
					return ""
				}
			}
			return "legacy-closeout-executions"
		}
	case f["native_review"] != nil:
		r := f.object("native_review")
		if legacyRevision(f.text("subject_commit")) && ValidateSlug(f.text("spec")) == nil &&
			legacyAgent(f.text("reviewer")) && legacySealID(r.text("bundle_id"), r.text("bundle_digest")) &&
			validReviewAttestationID(r.text("attestation_id")) && isSHA256(r.text("plan_digest")) {
			return "legacy-review-executions"
		}
	case f["reviewed_commit"] != nil:
		v := f.object("validation")
		var n int
		if legacyRevision(f.text("reviewed_commit")) && legacyAgent(f.text("reviewer")) && f.text("decision") == "approved" &&
			validReviewBundleID(f.text("bundle_id")) && validReviewAttestationID(f.text("attestation_id")) &&
			len(f.object("native_closeout")) > 0 && json.Unmarshal(v["executed"], &n) == nil && n > 0 && v.count("passed", n) &&
			v.count("failed", 0) && v.count("errored", 0) {
			return "legacy-review-executions"
		}
	}
	return ""
}

func legacyCatalogue(raw []byte, f legacyFields) string {
	switch {
	case f["native_benchmarks"] != nil:
		corpus := f.object("real_index_comparison").text("corpus_revision")
		runs := f.object("native_benchmarks")
		if ValidateSlug(f.text("spec")) != nil || f.text("status") != "measurements-collected" || !legacyRevision(corpus) || len(runs) < 2 {
			return ""
		}
		for key := range runs {
			run := runs.object(key)
			r := run.object("report")
			if !isSHA256(run.text("raw_report_digest")) || !r.count("schema_version", 1) || !isSHA256(r.text("binary_digest")) ||
				r.text("corpus_revision") != corpus || len(r.list("samples")) == 0 {
				return ""
			}
		}
		return "legacy-benchmark-comparisons"
	case f["corpus"] != nil:
		c := f.object("corpus")
		if ValidateSlug(f.text("spec")) != nil || c.text("repository") == "" || len(c.text("revision")) < 7 ||
			!isLowerHex(c.text("revision")) || f.text("engine") == "" {
			return ""
		}
		switch f.text("kind") {
		case "shadow":
			configs := f.object("configs")
			if len(configs) < 2 || configs.object("base") == nil || len(f.object("findings")) == 0 {
				return ""
			}
			for key := range configs {
				entry := configs.object(key)
				if entry.object("flags") == nil || !entry.object("lint_all").count("exit", 0) || !entry.object("attention").count("exit", 0) {
					return ""
				}
			}
			return "legacy-shadow-comparisons"
		case "automated-rehearsal":
			steps := f.list("steps")
			if len(steps) == 0 || !f.object("summary").count("commands", len(steps)) {
				return ""
			}
			for _, step := range steps {
				if step.text("step") == "" || !strings.HasPrefix(step.text("cmd"), "pose ") || (step.text("expect") != "0" &&
					step.text("expect") != "1") || step.text("expect") != string(step["exit"]) {
					return ""
				}
			}
			return "legacy-rehearsals"
		}
	case f["selected_project_id"] != nil:
		var c AgentProjectContext
		if DecodeStrictJSON(raw, &c) == nil && c.SelectedProjectID != "" && legacyRevision(c.SelectedRevision) &&
			c.TaskRef != "" && c.Authority != nil && c.TaskResolution != nil && legacyHash(c.ContextRevision) &&
			len(c.SupportedContracts) > 0 {
			return "legacy-review-contexts"
		}
	case f["from_status"] != nil:
		var p StartPlan
		if DecodeStrictJSON(raw, &p) == nil && ValidateSlug(p.Spec) == nil && p.FromStatus == "draft" &&
			legacyHash(p.SpecDigest) && legacyRevision(p.Revision) && p.Digest == p.PlanDigest() {
			return "legacy-start-plans"
		}
	case f.text("scope") == "historical-authoring-only":
		records := f.list("records")
		if !legacyRevision(f.text("baseline")) || len(records) == 0 {
			return ""
		}
		seen := map[string]bool{}
		for _, r := range records {
			slug := r.text("slug")
			if ValidateSlug(slug) != nil || seen[slug] || !strings.HasPrefix(LayoutV1Name(r.text("report")), "reports/") ||
				!legacyRevision(r.text("snapshot")) || !legacyHash(r.text("original_code_sha256")) ||
				!legacyHash(r.text("executed_code_sha256")) || !r.count("exit_code", 0) {
				return ""
			}
			seen[slug] = true
		}
		return "legacy-authoring-audits"
	case f.text("document_type") == "pose-implementation-plan":
		c, counts := f.object("historical_catalog"), f.object("counts")
		units, batches := f.list("units"), f.list("batches")
		if !legacyRevision(f.text("source_revision")) || resultTarget(c.text("path"), 1) == "" ||
			!legacyRevision(c.text("revision")) || !legacyHash(c.text("sha256")) || !counts.positive("source_candidates") ||
			!counts.count("source_candidates", len(f.object("candidate_ownership"))) || len(units) == 0 ||
			!counts.count("canonical_units", len(units)) || len(batches) == 0 || !counts.count("authoring_batches", len(batches)) {
			return ""
		}
		for kind, rows := range [][]legacyFields{units, batches} {
			seen := map[string]bool{}
			for index, row := range rows {
				id := row.text("id")
				if kind == 1 && row.count("id", index) {
					id = string(row["id"])
				}
				if id == "" || seen[id] || row.text("title") == "" {
					return ""
				}
				seen[id] = true
			}
		}
		return "legacy-implementation-plans"
	case f["class_counts"] != nil:
		rows, counts := f.list("followups"), f.object("class_counts")
		if ValidateSlug(f.text("spec")) != nil || len(rows) == 0 || !f.object("snapshot").count("open", len(rows)) {
			return ""
		}
		got := map[string]int{}
		for i, row := range rows {
			if !row.count("n", i+1) || row.text("class") == "" || row.text("text") == "" || ValidateSlug(row.text("spec")) != nil {
				return ""
			}
			got[row.text("class")]++
		}
		if len(got) != len(counts) {
			return ""
		}
		for k, n := range got {
			if !counts.count(k, n) {
				return ""
			}
		}
		return "legacy-backlog-reconciliations"
	case f.text("mode") == "snapshot/no-publication":
		steps := f.list("steps")
		start, a := time.Parse(time.RFC3339, f.text("createdAt"))
		end, b := time.Parse(time.RFC3339, f.text("updatedAt"))
		if !legacyRevision(f.text("headSha")) || !f.positive("attempt") || !f.positive("databaseId") || a != nil || b != nil ||
			end.Before(start) || len(steps) == 0 || f.text("conclusion") != "success" {
			return ""
		}
		for _, step := range steps {
			if step.text("name") == "" || step.text("conclusion") != "success" && step.text("conclusion") != "skipped" {
				return ""
			}
		}
		return "legacy-workflow-snapshots"
	}
	return ""
}

func legacyToolArray(raw []byte) string {
	var args []string
	if json.Unmarshal(raw, &args) == nil && len(args) >= 14 && len(args)%2 == 0 && path.Base(args[0]) == "pose-review" &&
		args[1] == "review" && args[2] == "attest" && legacySpecScope(args[3]) && args[4] == "--reviewer" &&
		legacyAgent(args[5]) && args[6] == "--decision" && args[7] == "approved" && args[8] == "--plan-digest" &&
		isSHA256(args[9]) {
		seen := map[string]bool{}
		for i := 10; i < len(args); i += 2 {
			if args[i+1] == "" {
				return ""
			}
			switch args[i] {
			case "--prepared-by", "--concluded-by", "--applied-by":
				if seen[args[i]] || !legacyAgent(args[i+1]) {
					return ""
				}
			case "--criterion", "--tool", "--evidence":
			default:
				return ""
			}
			seen[args[i]] = true
		}
		if len(seen) == 6 {
			return "legacy-attestation-requests"
		}
	}
	var rows []legacyFields
	if json.Unmarshal(raw, &rows) != nil || len(rows) == 0 {
		return ""
	}
	if rows[0]["Fingerprint"] != nil {
		for _, r := range rows {
			commit, file, rule := r.text("Commit"), r.text("File"), r.text("RuleID")
			if !legacyRevision(commit) || file == "" || rule == "" || !r.positive("StartLine") ||
				!strings.HasPrefix(r.text("Fingerprint"), commit+":"+file+":"+rule+":") {
				return ""
			}
		}
		return "legacy-scanner-findings"
	}
	for _, r := range rows {
		var args []string
		if json.Unmarshal(r["command"], &args) != nil || len(args) < 2 || args[0] != "pose" || args[1] == "" ||
			!r.count("exit_code", 0) || string(r["stderr"]) != "\"\"" && (r["stderr"] != nil || r.text("publication") == "") {
			return ""
		}
		if r["result"] != nil {
			if !legacyHash(r.text("raw_stdout_sha256")) || !r.object("result").count("schema_version", 1) || r["stdout"] != nil {
				return ""
			}
		} else if r.text("stdout") == "" || r["raw_stdout_sha256"] != nil {
			return ""
		}
	}
	return "legacy-review-tools"
}
