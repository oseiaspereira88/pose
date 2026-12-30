package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func artifactGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeArtifactTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func artifactGitFixture(t *testing.T) (root, base, head string) {
	t.Helper()
	root = t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error","orphan":"warning"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- modified: internal/core.go\n- created: internal/new.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "internal/core.go", "package internal\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")
	base = artifactGit(t, root, "rev-parse", "HEAD")
	writeArtifactTestFile(t, root, "internal/core.go", "package internal\n// changed\n")
	writeArtifactTestFile(t, root, "internal/new.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/core.go", "internal/new.go")
	artifactGit(t, root, "commit", "-q", "-m", "implement alpha", "-m", "POSE-Spec: alpha")
	head = artifactGit(t, root, "rev-parse", "HEAD")
	return root, base, head
}

func TestSpecTrailerAttributionSurvivesUnrelatedCommits(t *testing.T) {
	root, _, tagged := artifactGitFixture(t)
	for i := 0; i < 500; i++ {
		artifactGit(t, root, "commit", "-q", "--allow-empty", "-m", "unrelated evidence")
	}
	commits, err := commitsWithSpecTrailer(root, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 1 || commits[0] != tagged {
		t.Fatalf("unrelated commits changed tagged attribution: %v, want %s", commits, tagged)
	}
}

func TestArtifactCheckMatchesExplicitGitChangeSetAndRejectsUnsafeRevision(t *testing.T) {
	root, base, head := artifactGitFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "alpha", "--from", base, "--to", head, "--strict", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check code=%d err=%s out=%s", code, errOut.String(), out.String())
	}
	var graph posemodel.DeliveryIntegrityGraph
	if err := json.Unmarshal(out.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.ChangeSets) != 1 || len(graph.ChangeSets[0].Paths) != 2 || graph.ChangeSets[0].DiffDigest == "" {
		t.Fatalf("unexpected graph: %+v", graph)
	}
	out.Reset()
	errOut.Reset()
	if code := cmdArtifactCheck(root, []string{"--spec", "alpha", "--from", "--upload-pack=evil", "--to", head}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "unsafe Git revision") {
		t.Fatalf("unsafe revision accepted: code=%d err=%s", code, errOut.String())
	}
}

// The default output must carry the change set's provenance, not only --json.
// When observed exceeds claims, the first question is which revisions were
// attributed and how many commits they span; advising "narrow the attributed
// change set" without naming it leaves the operator nothing to pull on (spec
// pose-diagnose-invisible-governance-failures).
func TestArtifactCheckPrintsChangeSetProvenanceWithoutJSON(t *testing.T) {
	root, base, head := artifactGitFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "alpha", "--from", base, "--to", head}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check code=%d err=%s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"artifact.change_set.base=", "artifact.change_set.head=", "artifact.change_set.commits="} {
		if !strings.Contains(text, want) {
			t.Errorf("default output omits %s: %s", want, text)
		}
	}
	if strings.Contains(text, "artifact.change_set.base=\n") {
		t.Errorf("base printed empty, so it names no revision: %s", text)
	}
}

func TestArtifactCheckFindsUndeclaredAndActionMismatch(t *testing.T) {
	root, base, head := artifactGitFixture(t)
	path := filepath.Join(root, ".pose/specs/alpha/spec.md")
	raw, _ := os.ReadFile(path)
	text := strings.Replace(string(raw), "- created: internal/new.go", "- removed: internal/missing.go", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "alpha", "--from", base, "--to", head, "--strict"}, &out, &errOut); code != 1 {
		t.Fatalf("mismatch should block: code=%d out=%s err=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "action-mismatch") || !strings.Contains(out.String(), "undeclared") {
		t.Fatalf("missing findings: %s", out.String())
	}
}

func TestArtifactCheckMatchesRenameWithEditAndRemoval(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/rename/spec.md", "---\nslug: rename\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: rename\n\n## 3. Technical Plan\n\n### Artifacts\n- renamed: internal/old.go -> internal/new.go\n- removed: internal/obsolete.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "internal/old.go", "package internal\n\nfunc preservedOne() {}\nfunc preservedTwo() {}\nfunc preservedThree() {}\n")
	writeArtifactTestFile(t, root, "internal/obsolete.go", "package internal\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")
	base := artifactGit(t, root, "rev-parse", "HEAD")
	artifactGit(t, root, "mv", "--", "internal/old.go", "internal/new.go")
	writeArtifactTestFile(t, root, "internal/new.go", "package internal\n\nfunc preservedOne() {}\nfunc preservedTwo() {}\nfunc preservedThree() {}\n// edited after rename\n")
	artifactGit(t, root, "rm", "-q", "--", "internal/obsolete.go")
	artifactGit(t, root, "add", "--", "internal/new.go")
	artifactGit(t, root, "commit", "-q", "-m", "rename and remove", "-m", "POSE-Spec: rename")
	head := artifactGit(t, root, "rev-parse", "HEAD")
	var out, errOut bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "rename", "--from", base, "--to", head, "--strict", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("rename/remove check code=%d err=%s out=%s", code, errOut.String(), out.String())
	}
	var graph posemodel.DeliveryIntegrityGraph
	if err := json.Unmarshal(out.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	if got := graph.ChangeSets[0].Paths; len(got) != 2 || got[0].Action != "removed" || got[1].Action != "renamed" {
		t.Fatalf("unexpected rename/remove observations: %+v", got)
	}
}

func TestArtifactCheckReconcilesRecordedReleaseRename(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, "README.md", "fixture\n")
	artifactGit(t, root, "add", "--", "README.md")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["release"],"severities":{"action-mismatch":"error","undeclared":"warning"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: done\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- created: release/unreleased/alpha.md\n")
	writeArtifactTestFile(t, root, "release/unreleased/alpha.md", "alpha\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "implement alpha", "-m", "POSE-Spec: alpha")

	base := artifactGit(t, root, "rev-parse", "HEAD")
	if err := os.MkdirAll(filepath.Join(root, "release/v1.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	artifactGit(t, root, "mv", "--", "release/unreleased/alpha.md", "release/v1.1.0/alpha.md")
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: done\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- renamed: release/unreleased/alpha.md -> release/v1.1.0/alpha.md\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "prepare release")
	head := artifactGit(t, root, "rev-parse", "HEAD")

	var reportOut, reportErr bytes.Buffer
	args := []string{"--task", "alpha release attribution", "--spec", "alpha", "--outcome", "pass", "--change-from", base, "--change-to", head}
	if code := cmdReport(root, args, &reportOut, &reportErr); code != 0 {
		t.Fatalf("report code=%d err=%s", code, reportErr.String())
	}

	var out, errOut bytes.Buffer
	if code := cmdArtifactCheck(root, []string{"--spec", "alpha", "--strict", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("artifact-check code=%d err=%s out=%s", code, errOut.String(), out.String())
	}
	var graph posemodel.DeliveryIntegrityGraph
	if err := json.Unmarshal(out.Bytes(), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.ChangeSets) != 2 {
		t.Fatalf("recorded release change set was not reconciled: %+v", graph.ChangeSets)
	}
	for _, finding := range graph.Findings {
		if finding.Code == "action-mismatch" {
			t.Fatalf("recorded release rename did not satisfy the final claim: %+v", finding)
		}
	}
}

func TestArtifactBackfillDryRunDoesNotMutateSpecs(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	path := filepath.Join(root, ".pose/specs/alpha/spec.md")
	before, _ := os.ReadFile(path)
	var out, errOut bytes.Buffer
	if code := cmdArtifactBackfill(root, []string{"--from-git"}, &out, &errOut); code != 0 {
		t.Fatalf("backfill code=%d err=%s", code, errOut.String())
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) || !strings.Contains(out.String(), `"dry_run": true`) || !strings.Contains(out.String(), `"confidence"`) {
		t.Fatalf("dry run mutated spec or omitted marker")
	}
	out.Reset()
	errOut.Reset()
	if code := cmdArtifactBackfill(root, nil, &out, &errOut); code != 2 {
		t.Fatalf("backfill without selector should be usage error: code=%d err=%s", code, errOut.String())
	}
}

func TestReportChangeSetPersistsImmutableGitEvidence(t *testing.T) {
	root, base, head := artifactGitFixture(t)
	var out, errOut bytes.Buffer
	args := []string{"--task", "alpha delivery", "--spec", "alpha", "--outcome", "pass", "--change-from", base, "--change-to", head}
	if code := cmdReport(root, args, &out, &errOut); code != 0 {
		t.Fatalf("report code=%d err=%s", code, errOut.String())
	}
	history := filepath.Join(root, ".pose/reports/history/standard-alpha-delivery.jsonl")
	raw, err := os.ReadFile(history)
	if err != nil {
		t.Fatal(err)
	}
	var record reportRecord
	if err := json.Unmarshal(bytes.TrimSpace(raw), &record); err != nil {
		t.Fatal(err)
	}
	if record.ChangeSet == nil || record.ChangeSet.ResolvedBase != base || record.ChangeSet.ResolvedHead != head || record.ChangeSet.DiffDigest == "" {
		t.Fatalf("missing change-set evidence: %+v", record)
	}
	if record.StableHash == "" {
		t.Fatal("change-set did not participate in stable record")
	}
}

func TestMalformedReportHistoryCannotFabricateChangeSet(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	writeArtifactTestFile(t, root, ".pose/reports/history/broken.jsonl", "{not-json}\n")
	if sets := loadRecordedChangeSets(root); len(sets) != 0 {
		t.Fatalf("malformed history produced evidence: %+v", sets)
	}
}

func TestIndexWritesDeliveryIntegrityGraphAndReverseLookup(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	var out, errOut bytes.Buffer
	if code := cmdIndex(root, nil, &out, &errOut); code != 0 {
		t.Fatalf("index code=%d err=%s", code, errOut.String())
	}
	graph, err := posemodel.DeliveryFor(posemodel.Store{Root: root}).GetDeliveryIntegrity("internal/core.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := graph.Reverse["internal/core.go"]; len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("reverse=%v", graph.Reverse)
	}
}

func TestCollectArtifactGraphInputsGitParity(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	specs, claims, changeSets, tracked, policy, err := collectArtifactGraphInputs(root)
	if err != nil {
		t.Fatalf("collectArtifactGraphInputs err=%v", err)
	}
	if len(changeSets) != 1 || changeSets[0].Spec != "alpha" {
		t.Fatalf("expected live git changeset for alpha, got: %+v", changeSets)
	}
	graph := posemodel.BuildDeliveryIntegrity(specs, claims, changeSets, tracked, policy)
	for _, finding := range graph.Findings {
		if finding.Spec == "alpha" && finding.Code == "action-mismatch" {
			t.Fatalf("unexpected action-mismatch on live git commit: %+v", finding)
		}
	}
}

func TestNonContiguousCommitDiffResolution(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: alpha\n\n## 3. Technical Plan\n\n### Artifacts\n- created: internal/alpha1.go\n- created: internal/alpha2.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "README.md", "base\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "baseline")

	// Commit 1 for alpha
	writeArtifactTestFile(t, root, "internal/alpha1.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/alpha1.go")
	artifactGit(t, root, "commit", "-q", "-m", "alpha part 1", "-m", "POSE-Spec: alpha")

	// Interleaved commit for unrelated beta
	writeArtifactTestFile(t, root, "internal/beta.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/beta.go")
	artifactGit(t, root, "commit", "-q", "-m", "unrelated beta work", "-m", "POSE-Spec: beta")

	// Commit 2 for alpha
	writeArtifactTestFile(t, root, "internal/alpha2.go", "package internal\n")
	artifactGit(t, root, "add", "--", "internal/alpha2.go")
	artifactGit(t, root, "commit", "-q", "-m", "alpha part 2", "-m", "POSE-Spec: alpha")

	set, err := resolveGitChangeSet(root, "alpha", "", "")
	if err != nil {
		t.Fatalf("resolveGitChangeSet err=%v", err)
	}
	if len(set.Commits) != 2 {
		t.Fatalf("expected 2 commits attributed to alpha, got %d", len(set.Commits))
	}
	for _, p := range set.Paths {
		if strings.Contains(p.Path, "beta") {
			t.Fatalf("unrelated commit file leaked into non-contiguous changeset: %+v", set.Paths)
		}
	}
	if len(set.Paths) != 2 {
		t.Fatalf("expected exactly 2 observed paths for alpha, got: %+v", set.Paths)
	}
}

func TestDeliverySpecBlockersPathAndRemediationDiagnostics(t *testing.T) {
	root, _, _ := artifactGitFixture(t)
	// Mutate spec to claim a missing file
	path := filepath.Join(root, ".pose/specs/alpha/spec.md")
	raw, _ := os.ReadFile(path)
	text := strings.Replace(string(raw), "- created: internal/new.go", "- created: internal/missing.go", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	blockers := deliverySpecBlockers(root, "alpha")
	if len(blockers) == 0 {
		t.Fatal("expected blockers for mismatched artifact")
	}
	foundPath := false
	for _, b := range blockers {
		if strings.Contains(b, "[internal/missing.go]") {
			foundPath = true
		}
	}
	if !foundPath {
		t.Fatalf("blockers did not include exact artifact path: %v", blockers)
	}
}

func TestArtifactCheckNoneActionClaimTolerance(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, "init.txt", "initial\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "initial baseline")

	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["internal"],"severities":{"resolvability":"error"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/docs-only/spec.md", "---\nslug: docs-only\nstatus: in-progress\ncreated_at: 2026-08-03\n---\n\n# Spec: docs-only\n\n## 3. Technical Plan\n\n### Artifacts\n- none: documentation\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "README.md", "docs update\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "update docs", "-m", "POSE-Spec: docs-only")

	var stdout, stderr bytes.Buffer
	code := cmdArtifactCheck(root, []string{"--spec", "docs-only", "--strict"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cmdArtifactCheck failed for none-claim spec: code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "resolvability") {
		t.Fatalf("unexpected resolvability finding on none-claim spec: %s", stdout.String())
	}
}

func TestArtifactCheckHonorsRecordedChangeSets(t *testing.T) {
	root := t.TempDir()
	artifactGit(t, root, "init", "-q")
	artifactGit(t, root, "config", "user.email", "pose@example.invalid")
	artifactGit(t, root, "config", "user.name", "POSE Tests")
	writeArtifactTestFile(t, root, "init.txt", "initial\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "initial")

	writeArtifactTestFile(t, root, ".pose/policy/artifacts.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-03","governed_roots":["src"],"severities":{"action-mismatch":"error","undeclared":"error"}}`)
	writeArtifactTestFile(t, root, ".pose/specs/feature-x/spec.md", "---\nslug: feature-x\nstatus: in-progress\ncreated_at: 2026-08-22\n---\n\n# Spec: feature-x\n\n## 3. Technical Plan\n\n### Artifacts\n- modified: src/feature.go\n\n## 4. Tasks\nwork\n")
	writeArtifactTestFile(t, root, "src/feature.go", "package src\n")
	artifactGit(t, root, "add", "--", ".")
	artifactGit(t, root, "commit", "-q", "-m", "add feature.go")
	headSha := artifactGit(t, root, "rev-parse", "HEAD")

	// Write recorded change set in report history
	recordedSet := posemodel.ChangeSet{
		ID:           "cs-rec-1",
		Spec:         "feature-x",
		Selector:     "range:base..head",
		Base:         headSha + "^",
		Head:         headSha,
		ResolvedBase: headSha + "^",
		ResolvedHead: headSha,
		Paths:        []posemodel.ObservedPath{{Action: "modified", Path: "src/feature.go"}},
		DiffDigest:   "sha256:3333333333333333333333333333333333333333333333333333333333333333",
	}
	record := reportRecord{
		ReportPath: ".pose/reports/report.md",
		Task:       "feature",
		Spec:       "feature-x",
		ChangeSet:  &recordedSet,
	}
	recordRaw, _ := json.Marshal(record)
	writeArtifactTestFile(t, root, ".pose/reports/history/standard-feature.jsonl", string(recordRaw)+"\n")

	var stdout, stderr bytes.Buffer
	code := cmdArtifactCheck(root, []string{"--spec", "feature-x", "--strict"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("cmdArtifactCheck failed for recorded change-set: code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "artifact.change_set=cs-rec-1") {
		t.Fatalf("expected recorded change_set cs-rec-1 in output, got:\n%s", stdout.String())
	}
}
