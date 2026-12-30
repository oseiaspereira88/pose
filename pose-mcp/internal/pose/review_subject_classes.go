package pose

// The review-subject classes of repository paths. The tables name layout-1
// paths under .pose/; a layout-2 path is mapped back before it is
// classified, so this file is the one place, besides the resolver and the
// migrator, that spells .pose/ paths (spec pose-instance-path-resolver).

import (
	"path/filepath"
	"strings"
)

// ReviewSubjectPathClass is the review-subject class of a path outside any
// scope's own files, "" when the path is unclassified and a seal would refuse
// it. Tests outside this package use it to guard what the engine writes.
func ReviewSubjectPathClass(path string) string {
	class, _ := reviewBundlePathClass(2, path, ScopeRef{Kind: "spec", Slug: "\x00none"}, nil)
	return class
}

func reviewBundlePathClass(layout int, path string, scope ScopeRef, components []ReviewPlanComponent) (string, bool) {
	// A layout-2 instance's path is classified as the layout-1 path it maps
	// from, so the tables below serve both layouts; a layout-1 tree keeps its
	// own spelling (spec pose-instance-path-resolver R4; batch round 24,
	// N3).
	path = filepath.ToSlash(filepath.Clean(path))
	// A barrier file at a layout-1 directory path is the engine's, never an
	// authority record (spec pose-instance-layout-switch R7, R9).
	if layout >= 2 && isLayoutMarkerPath(path) {
		return "derived-evidence", false
	}
	if layout >= 2 {
		path = LayoutV1Path(path)
	}
	if path == "." || path == "" {
		return "", false
	}
	// Review evidence keyed by scope and bundle has no layout-1 spelling:
	// it is evidence about work, like the ledgers it replaces (spec
	// pose-evidence-ledgers-keyed-by-scope R1).
	if path == KeyedEvidenceRoot || strings.HasPrefix(path, KeyedEvidenceRoot+"/") {
		return "derived-evidence", false
	}
	if scope.Kind == "spec" && (path == ".pose/specs/"+scope.Slug+"/spec.md" || path == ".pose/specs/"+scope.Slug+".md" || strings.HasPrefix(path, ".pose/specs/"+scope.Slug+"/")) {
		return "semantic-scope", false
	}
	if strings.HasPrefix(path, ".pose/specs/") {
		return "semantic-scope", false
	}
	// The capability history appends snapshots taken from the assessment, so
	// it carries nothing a reviewer must judge apart from it. The assessment
	// itself is classified with the governance records below.
	if path == ".pose/capabilities/history.jsonl" {
		return "derived-evidence", false
	}
	// .pose/review-runs/ records delegated review runs, .pose/delegate-runs/
	// the task runs kept with --record (spec pose-delegation-task),
	// .pose/review-conclusions/ what the engine did with a run's conclusion
	// (spec pose-delegated-review-conclusions), .pose/review-triage/ the
	// implementer's decision on each follow-up of a conclusion (spec
	// pose-review-batch-asks-a-disposition-per-follow-up), .pose/adjudications/ the
	// verdicts of adjudication runs (spec pose-delegated-verdict-destinations), .pose/events/ DORA
	// events and .pose/investigations/ investigation notes: evidence about
	// work, like reviews (spec pose-review-subject-classifies-engine-records).
	// .pose/telemetry.json, .pose/continuous-closeout.json and
	// .pose/pose-validate.log are operational state: an opt-in switch, a
	// running closeout session and a log.
	switch path {
	case ".pose/telemetry.json", ".pose/continuous-closeout.json", ".pose/pose-validate.log":
		return "derived-evidence", false
	case ".pose/LICENSE", ".pose/NOTICE":
		// The distribution's license terms, copied by install; classified
		// like the repository's own LICENSE and NOTICE (found in review).
		return "documentation", true
	case InstanceReadmeRel:
		// The instance README the engine delivers is documentation too
		// (spec pose-instance-layout-switch R4).
		return "documentation", true
	}
	for _, prefix := range []string{".pose/state/", ".pose/assessments/", ".pose/reports/", ".pose/results/", ".pose/reviews/", ".pose/review-bundles/", ".pose/review-attestations/", ".pose/review-attribution-supplements/", ".pose/closeout-plans/", ".pose/contributions/", ".pose/feedback/", ".pose/review-runs/", ".pose/review-attempts/", ".pose/review-run-ledger/", ".pose/review-continuations/", ".pose/review-private/", ".pose/review-run-proofs/", ".pose/delegate-runs/", ".pose/review-conclusions/", ".pose/review-closeouts/", ".pose/review-triage/", ".pose/adjudications/", ".pose/events/", ".pose/investigations/", ".pose/cache/", ".pose/migrations/"} {
		if strings.HasPrefix(path, prefix) {
			return "derived-evidence", false
		}
	}
	for _, exact := range []string{".pose/indexes/delivery-integrity.json", ".pose/indexes/releases.json", ".pose/indexes/spec-graph.json"} {
		if path == exact {
			return "derived-index", false
		}
	}
	for _, exact := range []string{".pose/indexes/validation-matrix.json", ".pose/indexes/module-metadata.json", ".pose/indexes/task-map.json", ".pose/indexes/repo-map.json"} {
		if path == exact {
			return "governance", true
		}
	}
	if strings.HasPrefix(path, ".pose/indexes/") {
		return "derived-index", false
	}
	// Client aliases are authored governance, not generated evidence. Only a
	// single skill name is classified; its link is validated when hashed.
	if reviewBundleClaudeSkillAlias(path) {
		return "governance", true
	}
	// .pose/public/ holds the public claims contract (spec
	// pose-public-claims-contract): what the project asserts about itself in
	// public. It is authored policy, not derived output, so a change to it
	// belongs in the review subject exactly like a rule or a workflow.
	// The transfer lock is runtime state, never an authority record.
	if path == ".pose/transfers/.authority-transfer.lock" {
		return "derived-evidence", false
	}
	// A start lock is runtime state too: it names the call that holds it,
	// never what was started (spec pose-journal-checkpoint-and-lock-recovery).
	if strings.HasPrefix(path, ".pose/starts/.") && strings.HasSuffix(path, ".lock") {
		return "derived-evidence", false
	}
	// .pose/transfers/ holds transfer and reconciliation plans, receipts,
	// archived sources and redirects: the record of who owns a spec.
	// .pose/actions/ holds action request journals: decisions, approvals and
	// their answers, which restrict phases (spec pose-action-requests).
	// .pose/capabilities/ holds the capability assessment, whose bullets are
	// the authority on each mechanism's state (spec
	// review-subject-classifies-capabilities).
	// .pose/starts/ holds atomic start records: the baseline a started spec is
	// reconciled against (spec pose-atomic-start-adoption-cutoff).
	// .pose/review-ledgers/ holds signed legacy ledgers, which decide which
	// unsigned attestations stay trusted; `pose adopt` writes them, and a scope
	// that carried one could not be sealed (spec
	// pose-review-subject-classifies-engine-records). .pose/schema-version is
	// the instance's schema stamp. .pose/usage/ holds the usage verdict
	// journal, reviewed in Git (ADR 2026-10-01-reviewable-usage-verdict-journal).
	// .pose/policy-migrations/ keeps a policy file pose update converted, which
	// still carries the baseline of runs recorded before it (spec
	// pose-delegation-surface D7).
	// .pose/parity/ holds the authored parity matrices a retirement is gated
	// by (spec pose-delegation-parity-gate R1).
	// .pose/relocations/ is the relocation journal: where each moved
	// artifact is now, which every reader of a sealed path relies on (spec
	// pose-instance-relocation-journal).
	if path == ".pose/schema-version" || path == legacyInstancePath("project", "vision.json") {
		return "governance", true
	}
	for _, prefix := range []string{".pose/policy/", ".pose/public/", ".pose/releases/", ".pose/review-profiles/", ".pose/rules/", ".pose/workflows/", ".pose/roadmaps/", ".agents/skills/", "extensions/", ".pose/changelogs/", ".pose/adr/", ".pose/knowledge/", ".pose/templates/", ".pose/transfers/", ".pose/capabilities/", ".pose/actions/", ".pose/starts/", ".pose/review-ledgers/", ".pose/usage/", ".pose/policy-migrations/", ".pose/parity/", ".pose/relocations/"} {
		if strings.HasPrefix(path, prefix) {
			return "governance", true
		}
	}
	// composition-contract.json joins the list for the same reason compatibility.json
	// is on it: both are published root manifests describing what this repository
	// exposes, and a change to either is a governance change. Without it, a spec that
	// adds an environment variable — which the composition contract enumerates —
	// could not seal a review bundle at all, because the classifier refuses an
	// unclassified subject path rather than guessing at one.
	// The root .env.example is an authored configuration example. Keep it in
	// the subject for byte-level review without classifying secret-bearing .env.
	for _, exact := range []string{".pose/docs.json", ".pose/docs-review.jsonl", ".pose/release-policy.json", ".pose/project.json", ".env.example", ".gitleaks.toml", ".gitleaksignore", "compatibility.json", "composition-contract.json", "pose-mcp/server.json"} {
		if path == exact {
			return "governance", true
		}
	}
	baseName := filepath.Base(path)
	manifestNames := map[string]bool{
		"go.mod": true, "go.sum": true, "go.work": true, "go.work.sum": true,
		"package.json": true, "package-lock.json": true, "pnpm-lock.yaml": true, "yarn.lock": true, "bun.lockb": true,
		"Cargo.toml": true, "Cargo.lock": true,
		"pyproject.toml": true, "poetry.lock": true, "requirements.txt": true, "Pipfile": true, "Pipfile.lock": true, "setup.py": true, "setup.cfg": true,
		"pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "settings.gradle": true, "settings.gradle.kts": true,
		"CMakeLists.txt": true, "Makefile": true, "Dockerfile": true, "docker-compose.yml": true, "docker-compose.yaml": true, "compose.yaml": true, "compose.yml": true,
		"tsconfig.json": true, "jsconfig.json": true, "turbo.json": true, "biome.json": true,
		".gitignore": true, ".gitattributes": true, ".editorconfig": true, ".mcp.json": true,
		".golangci.yml": true, ".golangci.yaml": true, "buf.yaml": true, "buf.gen.yaml": true,
		".pre-commit-config.yaml": true, ".goreleaser.yaml": true, ".goreleaser.yml": true,
	}
	if manifestNames[baseName] || strings.HasPrefix(baseName, ".eslintrc") || strings.HasPrefix(baseName, ".prettierrc") || strings.HasPrefix(baseName, "vite.config.") || strings.HasPrefix(baseName, "webpack.config.") || strings.HasPrefix(baseName, "rollup.config.") || strings.HasPrefix(baseName, "next.config.") {
		return "governance", true
	}
	if !strings.Contains(path, "/") {
		baseLower := strings.ToLower(path)
		if strings.HasSuffix(baseLower, ".md") || strings.HasSuffix(baseLower, ".txt") || strings.HasPrefix(baseLower, "license") || baseLower == "notice" {
			return "documentation", true
		}
	}
	for _, component := range components {
		root := strings.TrimSuffix(filepath.ToSlash(filepath.Clean(component.Path)), "/")
		if root == "." || root == "" {
			if !strings.HasPrefix(path, ".pose/") && !strings.HasPrefix(path, ".git/") {
				return "implementation", true
			}
		} else if path == root || strings.HasPrefix(path, root+"/") {
			return "implementation", true
		}
	}
	if strings.HasPrefix(path, "docs/decisions/") {
		return "governance", true
	}
	if strings.HasPrefix(path, "docs-site/docs/") || strings.HasPrefix(path, "docs/") || strings.HasPrefix(path, "locales/") {
		return "documentation", true
	}
	for _, prefix := range []string{"pose-mcp/", "mcp-enforce/", "docs-site/", "locales/", "scripts/", "tests/", ".github/", "cmd/", "internal/", "pkg/", "src/", "lib/", "app/", "api/"} {
		if strings.HasPrefix(path, prefix) {
			return "implementation", true
		}
	}
	return "", false
}
