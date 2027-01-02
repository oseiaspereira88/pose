package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/testgit"
)

func TestMain(m *testing.M) {
	// A dispatch re-enters this binary as the review run shim.
	if len(os.Args) > 1 && os.Args[1] == posemodel.ReviewShimArg {
		os.Exit(posemodel.RunReviewShim(os.Args[2:]))
	}
	posemodel.ReviewShimAvailable = true
	if posemodel.EngineVersion == "unknown" {
		posemodel.EngineVersion = "pose-test-engine"
	}
	_ = os.Setenv("POSE_USAGE_DISABLED", "1")
	// A bundle sealed here must not record the agent running the suite as its
	// implementation (spec pose-delegation-routing R2).
	for _, name := range posemodel.DelegationSessionVariables() {
		_ = os.Unsetenv(name)
	}
	// They name this one session instead.
	_ = os.Setenv("CODEX_THREAD_ID", "implementing-thread")
	// Nor the project another checkout on this machine is bound to.
	for _, name := range []string{"POSE_PROJECT_ROOT", "POSE_PROJECT_ROOTS", "POSE_DEFAULT_PROJECT_ID", "HARNE8_PROJECTS_DIR"} {
		_ = os.Unsetenv(name)
	}
	// A detached run started in this process would run the test binary as
	// its supervisor; the detach tests run the built pose command instead.
	delegateExecutable = func() (string, error) {
		return "", fmt.Errorf("tests start detached runs through the built pose command (poseBinary)")
	}
	cleanup, err := testgit.Isolate()
	if err != nil {
		panic(err)
	}
	// Native issuer keys live beside the isolated Git configuration, never in
	// the person's own store.
	issuers, err := os.MkdirTemp("", "pose-issuers-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("POSE_ISSUER_HOME", filepath.Join(issuers, "issuers"))
	if fixtureIssuerKey, err = posemodel.CreateIssuerKey("", "fixture-executor", time.Now()); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(issuers)
	// The pose command the detach tests built is removed with the run.
	if builtPose != "" {
		_ = os.RemoveAll(filepath.Dir(builtPose))
	}
	cleanup()
	os.Exit(code)
}

// fixtureIssuerKey is the one signing key of the fixtures, in the key store
// TestMain sets apart.
var fixtureIssuerKey posemodel.IssuerKey

// newGitRepo creates a temp dir initialized as a git repository and returns
// its path. Tests run commands there with invocationIn.
func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	return dir
}

func TestVersionWorksOutsideRepo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir() // not a git repo, no .pose

	var out, errB bytes.Buffer
	code := fixtureInvocation(dir).Main([]string{"version"}, &out, &errB)
	if code != 0 {
		t.Fatalf("version exit=%d stderr=%s", code, errB.String())
	}
	if !strings.Contains(out.String(), "pose ") {
		t.Fatalf("version output missing binary version: %q", out.String())
	}

}

// TestVersionWithPathArgReportsRecordedEngineVersion pins
// spec pose-instance-engine-version-tracking: a fresh install records the
// delivering engine's version.Version in machinery-manifest.json, and
// `pose version <path>` — run from a different directory — resolves that
// target instance and prints it, without relying on cwd.
func TestVersionWithPathArgReportsRecordedEngineVersion(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var installOut, installErr bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &installOut, &installErr); code != 0 {
		t.Fatalf("install exit=%d err=%s", code, installErr.String())
	}
	elsewhere := t.TempDir()

	var out, errB bytes.Buffer
	if code := fixtureInvocation(elsewhere).Main([]string{"version", repo}, &out, &errB); code != 0 {
		t.Fatalf("version exit=%d stderr=%s", code, errB.String())
	}
	if !strings.Contains(out.String(), "schema:") {
		t.Errorf("version <path> did not resolve the target instance's schema: %q", out.String())
	}
	want := "instance last updated by: pose " + Version
	if !strings.Contains(out.String(), want) {
		t.Errorf("version <path> missing recorded engine version %q: %q", want, out.String())
	}

}

// TestVersionOmitsEngineVersionForPreExistingManifest pins R4: a manifest
// written before this field existed (no engine_version key) must not make
// `pose version` print a guessed or blank line.
func TestVersionOmitsEngineVersionForPreExistingManifest(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var installOut, installErr bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &installOut, &installErr); code != 0 {
		t.Fatalf("install exit=%d err=%s", code, installErr.String())
	}
	manifestPath := instPath(repo, "state/machinery-manifest.json")
	if err := os.WriteFile(manifestPath, []byte(`{"schema_version":1,"paths":["a"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errB bytes.Buffer
	if code := fixtureInvocation(repo).Main([]string{"version", repo}, &out, &errB); code != 0 {
		t.Fatalf("version exit=%d stderr=%s", code, errB.String())
	}
	if strings.Contains(out.String(), "instance last updated by") {
		t.Errorf("version printed an engine version for a manifest that never recorded one: %q", out.String())
	}
}

func TestUnknownCommandExit2(t *testing.T) {
	t.Parallel()
	var out, errB bytes.Buffer
	code := fixtureInvocation(t.TempDir()).Main([]string{"definitely-not-a-command"}, &out, &errB)
	if code != 2 {
		t.Fatalf("unknown command exit=%d, want 2", code)
	}
	// One shape for every unrecognised token, naming the token alone
	// (spec pose-cli-output-rendering-system R11).
	if !strings.Contains(errB.String(), `unknown command: "definitely-not-a-command"`) {
		t.Fatalf("missing error message: %q", errB.String())
	}
}

func TestInitNativeCreatesStructure(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"init"}, &out, &errB); code != 0 {
			t.Fatalf("init exit=%d stderr=%s", code, errB.String())
		}
		for _, rel := range instanceDirs {
			if _, err := os.Stat(instRef(repo, rel)); err != nil {
				t.Errorf("missing dir after init: %s", rel)
			}
		}
		// Idempotent second run.
		out.Reset()
		if code := invocationIn(repo).Main([]string{"init"}, &out, &errB); code != 0 {
			t.Fatalf("second init exit=%d", code)
		}
		// The first run installed; the second finds the instance and writes
		// nothing (spec pose-init-is-install).
		if !strings.Contains(out.String(), "already installed") {
			t.Fatalf("second init not idempotent: %q", out.String())
		}
	}
}

func TestNewSpecNativeCreatesTemplateAndRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	templateDir := instPath(repo, "templates")
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	template := "slug: <feature-slug>\ncreated_at: <YYYY-MM-DD>\n"
	if err := os.WriteFile(filepath.Join(templateDir, "spec.md"), []byte(template), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"new-spec", "user-auth"}, &out, &errB); code != 0 {
			t.Fatalf("new-spec exit=%d stderr=%s", code, errB.String())
		}
		today := time.Now().UTC().Format("2006-01-02")
		content, err := os.ReadFile(filepath.Join(instPath(repo, "specs"), today+"-user-auth.md"))
		if err != nil || !strings.Contains(string(content), "slug: user-auth") || strings.Contains(string(content), "<YYYY-MM-DD>") {
			t.Fatalf("template not materialized: %q err=%v", content, err)
		}
		if code := invocationIn(repo).Main([]string{"new-spec", "user-auth"}, &out, &errB); code != 0 || !strings.Contains(out.String(), "Canonical spec") {
			t.Fatalf("existing canonical task should be reused: exit=%d stdout=%s stderr=%s", code, out.String(), errB.String())
		}
		if code := invocationIn(repo).Main([]string{"new-spec", "../escape"}, &out, &errB); code != 2 {
			t.Fatalf("invalid slug exit=%d, want 2", code)
		}
	}
}

func TestInstallMigratesOnlyLegacyMCPEntries(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, ".mcp.json")
	legacy := `{"mcpServers":{"harne8-pose":{"type":"stdio","command":"/project/.pose/bin/pose-mcp-claude","env":{"KEEP":"yes"}},"custom":{"command":"custom-mcp","args":["serve"]},"custom-same-basename":{"command":"/company/pose-mcp","args":["proxy"]}}}`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	action, err := configureMCP(path, root, "proj.test")
	if err != nil || action != "migrated" {
		t.Fatalf("configureMCP action=%q err=%v", action, err)
	}
	var payload map[string]any
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &payload) != nil {
		t.Fatalf("reading migrated config: %v", err)
	}
	servers := payload["mcpServers"].(map[string]any)
	poseEntry := servers["harne8-pose"].(map[string]any)
	if poseEntry["command"] != "pose" {
		t.Fatalf("pose command = %v", poseEntry["command"])
	}
	args := poseEntry["args"].([]any)
	if len(args) != 2 || args[0] != "serve-mcp" || args[1] != "--stdio" {
		t.Fatalf("pose args = %v", args)
	}
	env := poseEntry["env"].(map[string]any)
	if env["KEEP"] != "yes" || env["POSE_PROJECT_ROOT"] != root || env["POSE_DEFAULT_PROJECT_ID"] != "proj.test" {
		t.Fatalf("pose env = %v", env)
	}
	if servers["custom"].(map[string]any)["command"] != "custom-mcp" {
		t.Fatalf("custom server changed: %v", servers["custom"])
	}
	if servers["custom-same-basename"].(map[string]any)["command"] != "/company/pose-mcp" {
		t.Fatalf("custom same-basename server changed: %v", servers["custom-same-basename"])
	}
}

func TestInstallPreservesCustomMCPConfig(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, ".mcp.json")
	custom := []byte(`{"mcpServers":{"pose":{"command":"company-pose-proxy","args":["run"]}}}`)
	if err := os.WriteFile(path, custom, 0o644); err != nil {
		t.Fatal(err)
	}
	action, err := configureMCP(path, root, "proj.test")
	if err != nil || action != "preserved" {
		t.Fatalf("configureMCP action=%q err=%v", action, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != string(custom) {
		t.Fatalf("custom config changed: %q err=%v", raw, err)
	}
}

func TestNativeScaffoldsCreateContractArtifacts(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errB bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &out, &errB); code != 0 {
		t.Fatalf("install fixture exit=%d err=%s", code, errB.String())
	}
	{
		out.Reset()
		if code := invocationIn(repo).Main([]string{"new-roadmap", "adoption-v3"}, &out, &errB); code != 0 {
			t.Fatalf("new-roadmap exit=%d err=%s", code, errB.String())
		}
		roadmap, err := os.ReadFile(instPath(repo, "roadmaps/adoption-v3.md"))
		if err != nil || !strings.Contains(string(roadmap), "slug: adoption-v3") || strings.Contains(string(roadmap), "<YYYY-MM-DD>") || strings.Contains(string(roadmap), "<created_at>") {
			t.Fatalf("roadmap artifact=%q err=%v", roadmap, err)
		}

		out.Reset()
		if code := invocationIn(repo).Main([]string{"new-adr", "Structured Validation"}, &out, &errB); code != 0 {
			t.Fatalf("new-adr exit=%d err=%s", code, errB.String())
		}
		adrs, _ := filepath.Glob(instPath(repo, "adr/*-structured-validation.md"))
		if len(adrs) != 1 {
			t.Fatalf("ADR artifact=%v", adrs)
		}

		out.Reset()
		if code := invocationIn(repo).Main([]string{"new-knowledge", "handoff", "Release Readiness", "--ttl-days", "7", "--restricted"}, &out, &errB); code != 0 {
			t.Fatalf("new-knowledge exit=%d err=%s", code, errB.String())
		}
		knowledge, _ := filepath.Glob(instPath(repo, "knowledge/*-handoff-release-readiness.md"))
		if len(knowledge) != 1 {
			t.Fatalf("knowledge artifact=%v", knowledge)
		}
		content, _ := os.ReadFile(knowledge[0])
		if !strings.Contains(string(content), "sensitivity: restricted") || strings.Contains(string(content), "<expires_at>") {
			t.Fatalf("knowledge content=%s", content)
		}
	}
}

func TestFollowupsNativeOpenAllAndJSON(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	for slug, body := range map[string]string{
		"one": "## 7. Final Report\n\n### Follow-ups\n- [open] investigate cache\n- [done] shipped\n",
		"two": "---\nstatus: in-progress\n---\n## 7. Final Report\n\n### Follow-ups\n- untriaged item\n- [covered: cache-spec] investigate cache behavior\n",
	} {
		path := filepath.Join(instPath(repo, "specs"), slug)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "spec.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"followups"}, &out, &errB); code != 0 || strings.Contains(out.String(), "shipped") || !strings.Contains(out.String(), "investigate cache") {
			t.Fatalf("open output=%q code=%d err=%q", out.String(), code, errB.String())
		}
		out.Reset()
		invocationIn(repo).Main([]string{"followups", "--all"}, &out, &errB)
		if !strings.Contains(out.String(), "shipped") {
			t.Fatalf("all output=%q", out.String())
		}
		out.Reset()
		invocationIn(repo).Main([]string{"followups", "--json"}, &out, &errB)
		if !strings.Contains(out.String(), `"total":4`) || !strings.Contains(out.String(), `"open":2`) || !strings.Contains(out.String(), "near_duplicate_candidates") {
			t.Fatalf("json output=%q", out.String())
		}
		out.Reset()
		invocationIn(repo).Main([]string{"followups", "--all", "--json", "--similarity", "80"}, &out, &errB)
		if !strings.Contains(out.String(), `"target":"cache-spec"`) || !strings.Contains(out.String(), `"spec_status":"in-progress"`) || !strings.Contains(out.String(), `"total":4`) {
			t.Fatalf("all JSON missing parity fields: %q", out.String())
		}
		if code := invocationIn(repo).Main([]string{"followups", "--similarity", "101"}, &out, &errB); code != 2 {
			t.Fatalf("invalid similarity exit=%d, want 2", code)
		}
	}
}

func TestReportNativeCreatesMarkdownAndValidatesArgs(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"report", "--task", "native report", "--outcome", "pass"}, &out, &errB); code != 0 {
			t.Fatalf("report exit=%d stderr=%s", code, errB.String())
		}
		matches, err := filepath.Glob(instPath(repo, "reports/*-standard-native-report.md"))
		if err != nil || len(matches) != 1 {
			t.Fatalf("report path matches=%v err=%v", matches, err)
		}
		content, _ := os.ReadFile(matches[0])
		if !strings.Contains(string(content), "Outcome: pass") {
			t.Fatalf("report content=%q", content)
		}
		history, err := os.ReadFile(instPath(repo, "reports/history/standard-native-report.jsonl"))
		if err != nil || !strings.Contains(string(history), `"outcome":"pass"`) {
			t.Fatalf("history=%q err=%v", history, err)
		}
		if code := invocationIn(repo).Main([]string{"report", "--task", "x", "--outcome", "bad"}, &out, &errB); code != 2 {
			t.Fatalf("invalid outcome exit=%d", code)
		}
		if code := invocationIn(repo).Main([]string{"report", "--task", "x", "--type", "../../escape"}, &out, &errB); code != 2 {
			t.Fatalf("unsafe report type exit=%d", code)
		}
		if code := invocationIn(repo).Main([]string{"report", "--task", "x", "--validate-output", "../escape.log"}, &out, &errB); code != 2 {
			t.Fatalf("unsafe validation log exit=%d", code)
		}
		if code := invocationIn(repo).Main([]string{"report", "--task", "x", "--unknown", "value"}, &out, &errB); code != 2 {
			t.Fatalf("unknown flag exit=%d", code)
		}
		logPath := filepath.Join(repo, "validate.log")
		if err := os.WriteFile(logPath, []byte("  -> go test ./...\nResult: FAILURE_TOLERATED\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if code := invocationIn(repo).Main([]string{"report", "--task", "native report", "--validate-output", logPath}, &out, &errB); code != 0 {
			t.Fatalf("derived report exit=%d err=%s", code, errB.String())
		}
		history, _ = os.ReadFile(instPath(repo, "reports/history/standard-native-report.jsonl"))
		if !strings.Contains(string(history), `"sequence":2`) || !strings.Contains(string(history), `"outcome":"partial"`) || !strings.Contains(string(history), `"outcome_source":"derived"`) {
			t.Fatalf("derived history=%s", history)
		}
	}
}

func TestParseStructuredChecks(t *testing.T) {
	t.Parallel()
	checks, err := parseStructuredChecks([]byte(`{"stacks":{"go":{"checks":[{"name":"test","program":"go","args":["test","./..."],"env":{"GOCACHE":"/tmp/cache"}}]}}}`))
	if err != nil || len(checks) != 1 || checks[0].Program != "go" || checks[0].Env["GOCACHE"] != "/tmp/cache" {
		t.Fatalf("checks=%+v err=%v", checks, err)
	}
	if _, err := parseStructuredChecks([]byte(`{`)); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestValidateNativeRunsStructuredChecksWithoutShell(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	module := filepath.Join(repo, "service")
	if err := os.MkdirAll(module, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module example.test/service\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	truePath, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	matrixDir := instPath(repo, "indexes")
	if err := os.MkdirAll(matrixDir, 0o755); err != nil {
		t.Fatal(err)
	}
	matrix := fmt.Sprintf(`{"defaults":{"mode":"strict"},"stacks":{"go":{"checks":[{"name":"self","program":%q,"args":[],"severity":"required"}]},"contract":{"checks":[]}},"moduleOverrides":{"contracts":{"stack":"contract","checks":[{"name":"self","program":%q,"args":[],"severity":"required"}]}}}`, truePath, truePath)
	if err := os.WriteFile(filepath.Join(matrixDir, "validation-matrix.json"), []byte(matrix), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"validate", "--module", "service"}, &out, &errB); code != 0 {
			t.Fatalf("validate exit=%d out=%s err=%s", code, out.String(), errB.String())
		}
		if !strings.Contains(out.String(), "Result: SUCCESS") || strings.Contains(errB.String(), "deprecated script engine") {
			t.Fatalf("validate not native: out=%q err=%q", out.String(), errB.String())
		}
		out.Reset()
		errB.Reset()
		// The module header is progress and lands on stderr
		// (spec pose-cli-output-rendering-system R4).
		if code := invocationIn(repo).Main([]string{"validate", "--module", "contracts"}, &out, &errB); code != 0 || !strings.Contains(errB.String(), "[module] contracts") {
			t.Fatalf("override-only module not discovered: exit=%d out=%s err=%s", code, out.String(), errB.String())
		}
		if code := invocationIn(repo).Main([]string{"validate", "--module", "../escape"}, &out, &errB); code != 2 {
			t.Fatalf("unsafe module exit=%d", code)
		}
		unsafeMatrix := fmt.Sprintf(`{"defaults":{"mode":"strict"},"stacks":{"go":{"checks":[{"name":"unsafe","program":%q,"args":[],"severity":"required","when":{"fileExists":"../../secret"}}]}},"moduleOverrides":{}}`, truePath)
		if err := os.WriteFile(filepath.Join(matrixDir, "validation-matrix.json"), []byte(unsafeMatrix), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := invocationIn(repo).Main([]string{"validate", "--module", "service"}, &out, &errB); code != 2 || !strings.Contains(errB.String(), "must remain inside") {
			t.Fatalf("unsafe when path accepted: exit=%d err=%s", code, errB.String())
		}
	}
}

func TestCheckNativeParityAndSchemaFailures(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var installOut, installErr bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &installOut, &installErr); code != 0 {
		t.Fatalf("install fixture exit=%d out=%s err=%s", code, installOut.String(), installErr.String())
	}
	{
		var nativeOut, nativeErr bytes.Buffer
		if code := invocationIn(repo).Main([]string{"check", "--strict"}, &nativeOut, &nativeErr); code != 0 {
			t.Fatalf("native healthy exit=%d out=%s err=%s", code, nativeOut.String(), nativeErr.String())
		}
		// The summary line's language follows the process locale (whatever
		// it resolves to in this environment) — this assertion is about
		// native/compatible parity, not language, so it accepts either.
		summaryOK := strings.Contains(nativeOut.String(), "Resultado: SUCESSO") || strings.Contains(nativeOut.String(), "Result: SUCCESS")
		if !summaryOK || strings.Contains(nativeErr.String(), "deprecated script engine") {
			t.Fatalf("check was not native/compatible: out=%q err=%q", nativeOut.String(), nativeErr.String())
		}
		matrixPath := instPath(repo, "indexes/validation-matrix.json")
		raw, err := os.ReadFile(matrixPath)
		if err != nil {
			t.Fatal(err)
		}
		var matrix map[string]any
		if err := json.Unmarshal(raw, &matrix); err != nil {
			t.Fatal(err)
		}
		matrix["severty"] = "required"
		broken, _ := json.Marshal(matrix)
		if err := os.WriteFile(matrixPath, broken, 0o644); err != nil {
			t.Fatal(err)
		}
		nativeOut.Reset()
		if code := invocationIn(repo).Main([]string{"check", "--strict"}, &nativeOut, &nativeErr); code != 1 || !strings.Contains(nativeOut.String(), "unknown key") {
			t.Fatalf("unknown matrix key accepted: exit=%d out=%s", code, nativeOut.String())
		}

		if err := os.Remove(instPath(repo, "schema-version")); err != nil {
			t.Fatal(err)
		}
		nativeOut.Reset()
		if code := invocationIn(repo).Main([]string{"check", "--tolerant"}, &nativeOut, &nativeErr); code != 0 || !strings.Contains(nativeOut.String(), "warning schema:") {
			t.Fatalf("tolerant schema behavior: exit=%d out=%s", code, nativeOut.String())
		}
	}
}

func TestCLILocaleSelectionAndFallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		locale, want string
	}{
		{"en", `unknown command: "not-a-command"`},
		{"pt-BR", `comando desconhecido: "not-a-command"`},
		{"fr", `unknown command: "not-a-command"`},
	} {
		inv := fixtureInvocation(t.TempDir())
		inv.Getenv = func(key string) string {
			if key == "POSE_LOCALE" {
				return tc.locale
			}
			return ""
		}
		var out, errB bytes.Buffer
		if code := inv.Main([]string{"not-a-command"}, &out, &errB); code != 2 || !strings.Contains(errB.String(), tc.want) {
			t.Fatalf("locale=%s code=%d stderr=%q", tc.locale, code, errB.String())
		}
	}
}

func TestNativeCommandLocaleMessagesAndStableAnchors(t *testing.T) {
	old := os.Getenv("POSE_LOCALE")
	t.Cleanup(func() { _ = os.Setenv("POSE_LOCALE", old) })
	for _, tc := range []struct {
		locale, wantUsage, wantError, wantHelp, wantReport, wantCheck, wantIssue string
	}{
		{"en", "Usage: pose new-spec", "Error: provide <slug> or --all", "Usage: pose <command>", "Error: --task is required.", "Result: FAILURE", "error Required path missing"},
		{"pt-BR", "Uso: pose new-spec", "Erro: informe <slug> ou --all", "Uso: pose <comando>", "Erro: --task é obrigatório.", "Resultado: FALHA", "erro Path obrigatório ausente"},
	} {
		_ = os.Setenv("POSE_LOCALE", tc.locale)
		var out, errB bytes.Buffer
		if code := cmdNewSpec(t.TempDir(), nil, &out, &errB); code != 2 || !strings.Contains(errB.String(), tc.wantUsage) {
			t.Fatalf("locale=%s scaffold exit=%d stderr=%q", tc.locale, code, errB.String())
		}
		out.Reset()
		errB.Reset()
		if code := processInvocation().cmdLintSpec(nil, &out, &errB); code != 2 || !strings.Contains(errB.String(), tc.wantError) {
			t.Fatalf("locale=%s lint exit=%d stderr=%q", tc.locale, code, errB.String())
		}
		out.Reset()
		errB.Reset()
		if code := Main([]string{"help"}, &out, &errB); code != 0 || !strings.Contains(out.String(), tc.wantHelp) {
			t.Fatalf("locale=%s help exit=%d out=%q", tc.locale, code, out.String())
		}
		out.Reset()
		errB.Reset()
		if code := cmdReport(t.TempDir(), nil, &out, &errB); code != 2 || !strings.Contains(errB.String(), tc.wantReport) {
			t.Fatalf("locale=%s report exit=%d stderr=%q", tc.locale, code, errB.String())
		}
		out.Reset()
		errB.Reset()
		if code := cmdCheck(t.TempDir(), []string{"--tolerant"}, &out, &errB); code != 1 || !strings.Contains(out.String(), tc.wantCheck) {
			t.Fatalf("locale=%s check summary exit=%d out=%q", tc.locale, code, out.String())
		}
		// A finding's severity used to be the literal "[ERRO]" in every
		// language — an untranslated anchor for tooling, and a Portuguese word
		// in an English interface. The human line now reads in the reader's
		// language, and the stable anchor moved to the machine channel, where a
		// tool should have been reading it all along
		// (spec pose-cli-output-rendering-system R3, R8).
		if !strings.Contains(out.String(), tc.wantIssue) {
			t.Fatalf("locale=%s finding must read in the reader's language: out=%q", tc.locale, out.String())
		}
		out.Reset()
		errB.Reset()
		if code := cmdCheck(t.TempDir(), []string{"--tolerant", "--json"}, &out, &errB); code != 1 {
			t.Fatalf("locale=%s check --json exit=%d out=%q", tc.locale, code, out.String())
		}
		var document struct {
			SchemaVersion int    `json:"schema_version"`
			Command       string `json:"command"`
			Outcome       string `json:"outcome"`
			Findings      []struct {
				Severity string `json:"severity"`
				Message  string `json:"message"`
			} `json:"findings"`
			Counts map[string]int `json:"counts"`
		}
		if err := json.Unmarshal(out.Bytes(), &document); err != nil {
			t.Fatalf("locale=%s --json must print one parseable document: %v in %q", tc.locale, err, out.String())
		}
		if document.SchemaVersion != 1 || document.Command != "check" || document.Outcome != "fail" || len(document.Findings) == 0 {
			t.Fatalf("locale=%s unexpected document: %+v", tc.locale, document)
		}
		if document.Findings[0].Severity != "error" {
			t.Fatalf("locale=%s the severity anchor must stay untranslated: %+v", tc.locale, document.Findings[0])
		}
		if document.Counts["errors"] == 0 {
			t.Fatalf("locale=%s the document must carry the counts: %+v", tc.locale, document.Counts)
		}
	}
}

func TestTelemetryOptInLifecycle(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"telemetry", "status"}, &out, &errB); code != 0 {
			t.Fatalf("status exit=%d", code)
		}
		if !strings.Contains(out.String(), "disabled") {
			t.Fatalf("default must be disabled: %q", out.String())
		}
		out.Reset()
		if code := invocationIn(repo).Main([]string{"telemetry", "enable"}, &out, &errB); code != 0 {
			t.Fatalf("enable exit=%d stderr=%s", code, errB.String())
		}
		out.Reset()
		invocationIn(repo).Main([]string{"telemetry", "status"}, &out, &errB)
		if !strings.Contains(out.String(), "enabled") || !strings.Contains(out.String(), "anon_id") {
			t.Fatalf("expected enabled with anon_id: %q", out.String())
		}
		// emit é no-op sem POSE_TELEMETRY_URL — não deve panicar nem demorar.
		invocationIn(repo).emitTelemetry("check")
		out.Reset()
		invocationIn(repo).Main([]string{"telemetry", "disable"}, &out, &errB)
		out.Reset()
		invocationIn(repo).Main([]string{"telemetry", "status"}, &out, &errB)
		if !strings.Contains(out.String(), "disabled") {
			t.Fatalf("expected disabled after disable: %q", out.String())
		}
	}
}

func TestDoctorHealthyAndBrokenInstance(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	{
		var out, errB bytes.Buffer
		// Sem .pose/: erro com hint de install.
		code := invocationIn(repo).Main([]string{"doctor"}, &out, &errB)
		if code != 1 {
			t.Fatalf("doctor sem .pose deve falhar: exit=%d out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), "install.sh") {
			t.Fatalf("hint de install ausente: %q", out.String())
		}
		// Minimal native instance + schema improves the result.
		if err := os.MkdirAll(filepath.Join(repo, ".pose"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(instPath(repo, "schema-version"), []byte("1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		code = invocationIn(repo).Main([]string{"doctor", "--json"}, &out, &errB)
		if code != 0 {
			t.Fatalf("doctor com instância mínima: exit=%d out=%s", code, out.String())
		}
		if !strings.Contains(out.String(), `"errors": 0`) {
			t.Fatalf("esperado errors=0 no JSON: %q", out.String())
		}
		// Instância mais nova que o motor: erro.
		if err := os.WriteFile(instPath(repo, "schema-version"), []byte("99\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		if code = invocationIn(repo).Main([]string{"doctor"}, &out, &errB); code != 1 {
			t.Fatalf("instância v99 > motor v1 deve falhar: exit=%d", code)
		}
	}
}

func TestInstallEmbeddedFreshAndIdempotent(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errB bytes.Buffer
	if code := Main([]string{"install", repo, "--skip-mcp"}, &out, &errB); code != 0 {
		t.Fatalf("install exit=%d\nout=%s\nerr=%s", code, out.String(), errB.String())
	}
	for _, rel := range []string{".pose/schema-version", "AGENTS.md", ".pose/LICENSE"} {
		if _, err := os.Stat(filepath.Join(repo, rel)); err != nil {
			t.Errorf("missing after install: %s", rel)
		}
	}
	if _, err := os.Stat(instPath(repo, "scripts")); !os.IsNotExist(err) {
		t.Error("legacy .pose/scripts must not be installed")
	}
	if _, err := os.Stat(filepath.Join(repo, "pose")); !os.IsNotExist(err) {
		t.Error("legacy root dispatcher must not be installed")
	}
	if b, _ := os.ReadFile(filepath.Join(repo, ".agents", "skills", "pose-feature", "SKILL.md")); !strings.Contains(string(b), "Use to implement a non-trivial feature") {
		t.Error("default English skill not installed")
	}
	// Conteúdo de usuário + rule custom sobrevivem ao re-run.
	if err := os.MkdirAll(instPath(repo, "specs/user-spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	userSpec := "---\nslug: user-spec\nstatus: draft\ncreated_at: 2026-07-17\n---\n\n# Spec: user-spec\n\nuser\n"
	os.WriteFile(instPath(repo, "specs/user-spec/spec.md"), []byte(userSpec), 0o644)
	os.WriteFile(instPath(repo, "rules/my-rule.md"), []byte("custom"), 0o644)
	agents, _ := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	os.WriteFile(filepath.Join(repo, "AGENTS.md"), append(agents, []byte("\nEDITED\n")...), 0o644)
	out.Reset()
	if code := Main([]string{"install", repo, "--skip-mcp"}, &out, &errB); code != 0 {
		t.Fatalf("re-run exit=%d err=%s", code, errB.String())
	}
	if b, _ := os.ReadFile(instPath(repo, "specs/user-spec/spec.md")); !strings.Contains(string(b), "user") {
		t.Error("user spec content lost")
	}
	if _, err := os.Stat(instPath(repo, "rules/my-rule.md")); err != nil {
		t.Error("custom rule deleted")
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "AGENTS.md")); !strings.Contains(string(b), "EDITED") {
		t.Error("edited AGENTS.md overwritten without --force")
	}
	// Locale pt-BR num alvo novo.
	repo2 := newGitRepo(t)
	out.Reset()
	if code := Main([]string{"install", repo2, "--skip-mcp", "--locale", "pt-BR"}, &out, &errB); code != 0 {
		t.Fatalf("locale install exit=%d err=%s", code, errB.String())
	}
	if b, _ := os.ReadFile(filepath.Join(repo2, "AGENTS.md")); !strings.Contains(string(b), "Precedência") {
		t.Error("pt-BR locale not applied")
	}
	if b, _ := os.ReadFile(filepath.Join(repo2, ".agents", "skills", "pose-feature", "SKILL.md")); !strings.Contains(string(b), "Use ao implementar") {
		t.Error("pt-BR skill overlay not applied")
	}
	// Every locale-overlaid directory uses the same convention (spec
	// pose-localization-docs-contract): .pose/templates/ must localize
	// exactly like workflows/rules/skills, not just the two files a
	// hand-picked assertion happens to check.
	for _, name := range []string{"knowledge.md", "doc-audit-report.md", "spec.md", "roadmap.md", "changelog-fragment.md"} {
		b, err := os.ReadFile(filepath.Join(instPath(repo2, "templates"), name))
		if err != nil {
			t.Errorf("pt-BR template overlay missing: %s: %v", name, err)
			continue
		}
		if !hasPortugueseAccent(string(b)) {
			t.Errorf("pt-BR template overlay not applied (no Portuguese content): %s", name)
		}
	}
}

// TestInstallGateFailureExplainsFilesWereAlreadyWritten pins the fix for
// github.com/oseiaspereira88/pose#18 (secondary finding, follow-up on
// pose-install-locale-autodetect): cmdInstall's final `pose check --strict`
// gate runs after every file is already on disk, and is not transactional.
// A pre-existing spec with an invalid status reliably fails that gate; the
// failure message must say files were already written and name both
// recovery paths (.pose-backup, git), not just "gate failed".
func TestInstallGateFailureExplainsFilesWereAlreadyWritten(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	if err := os.MkdirAll(instPath(repo, "specs/broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := "---\nslug: broken\nstatus: bogus-status\ncreated_at: 2026-08-15\n---\n\n# Spec: broken\n"
	if err := os.WriteFile(instPath(repo, "specs/broken/spec.md"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errB bytes.Buffer
	code := cmdInstall([]string{repo, "--skip-mcp"}, &out, &errB)
	if code == 0 {
		t.Fatalf("expected the post-install gate to fail on an invalid spec status, got exit=0\nout=%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(repo, "AGENTS.md")); err != nil {
		t.Fatalf("gate failure should not prevent earlier steps from writing files: AGENTS.md missing: %v", err)
	}
	if !strings.Contains(errB.String(), "already written") {
		t.Errorf("gate failure message does not say files were already written: %s", errB.String())
	}
	if !strings.Contains(errB.String(), ".pose-backup") || !strings.Contains(errB.String(), "git status") {
		t.Errorf("gate failure message does not name both recovery paths: %s", errB.String())
	}
}

func TestInstallSeedsReviewPolicyAndProfilesWithoutOverwriting(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	var out, errOut bytes.Buffer
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &out, &errOut); code != 0 {
		t.Fatalf("install exit=%d stderr=%s", code, errOut.String())
	}
	policyPath := instPath(repo, "policy/review.json")
	profilePath := instPath(repo, "review-profiles/spec-closeout.json")
	if _, err := os.Stat(policyPath); err != nil {
		t.Fatalf("review policy not seeded: %v", err)
	}
	if _, err := os.Stat(profilePath); err != nil {
		t.Fatalf("review profile not seeded: %v", err)
	}
	custom, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	// The customization changes a value the seed holds, so the policy stays
	// valid: a duplicated field is refused by check (batch round 32, Flow6).
	custom = bytes.Replace(custom, []byte(`"review_bundles": true`), []byte(`"review_bundles": false`), 1)
	if err := os.WriteFile(policyPath, custom, 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := cmdInstall([]string{repo, "--skip-mcp"}, &out, &errOut); code != 0 {
		t.Fatalf("reinstall exit=%d stderr=%s", code, errOut.String())
	}
	got, err := os.ReadFile(policyPath)
	if err != nil || !bytes.Equal(got, custom) {
		t.Fatalf("reinstall overwrote user policy: %q err=%v", got, err)
	}
}

func hasPortugueseAccent(s string) bool {
	for _, r := range "áéíóúãõâêôçÁÉÍÓÚÃÕÂÊÔÇ" {
		if strings.ContainsRune(s, r) {
			return true
		}
	}
	return false
}

// `pose validate --report` records the run it just made. It used to look for a
// pose-validate.latest.log native validation never writes, so every report
// said "Fill manually" and "No validation output detected" beside an outcome
// passed in as manual (spec pose-validate-report-carries-its-run).
func TestValidateReportRecordsTheRunItMade(t *testing.T) {
	t.Parallel()
	repo := newGitRepo(t)
	module := filepath.Join(repo, "service")
	if err := os.MkdirAll(module, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module example.test/service\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	truePath, err := exec.LookPath("true")
	if err != nil {
		t.Fatal(err)
	}
	matrixDir := instPath(repo, "indexes")
	if err := os.MkdirAll(matrixDir, 0o755); err != nil {
		t.Fatal(err)
	}
	matrix := fmt.Sprintf(`{"defaults":{"mode":"strict"},"stacks":{"go":{"checks":[{"name":"self","program":%q,"args":[],"severity":"required"}]}}}`, truePath)
	if err := os.WriteFile(filepath.Join(matrixDir, "validation-matrix.json"), []byte(matrix), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errB bytes.Buffer
		if code := invocationIn(repo).Main([]string{"validate", "--module", "service", "--report"}, &out, &errB); code != 0 {
			t.Fatalf("validate --report exit=%d out=%s err=%s", code, out.String(), errB.String())
		}
		matches, _ := filepath.Glob(instPath(repo, "reports/*-standard-validate-native.md"))
		if len(matches) != 1 {
			t.Fatalf("expected one validate report, got %v", matches)
		}
		report, _ := os.ReadFile(matches[0])
		for _, want := range []string{truePath, "Result: SUCCESS", "Validation profile: strict", "Outcome: pass (source: derived)"} {
			if !strings.Contains(string(report), want) {
				t.Errorf("the report does not record %q:\n%s", want, report)
			}
		}
		for _, unsupported := range []string{"_Fill manually_", "_No validation output detected_"} {
			if strings.Contains(string(report), unsupported) {
				t.Errorf("the report still says %q:\n%s", unsupported, report)
			}
		}
		if _, err := os.Stat(instPath(repo, "reports/pose-validate.latest.log")); err == nil {
			t.Error("the run's output was written to the tree; it is handed to the report in memory")
		}
	}
}
