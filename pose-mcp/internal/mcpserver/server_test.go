package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/testgit"
	usagepkg "github.com/harne8/pose-mcp/internal/usage"
	"github.com/harne8/pose-mcp/internal/version"
)

func TestMain(m *testing.M) {
	if pose.EngineVersion == "unknown" {
		pose.EngineVersion = "pose-test-engine"
	}
	_ = os.Setenv("POSE_USAGE_DISABLED", "1")
	// A bundle sealed here must not record the agent running the suite as its
	// implementation (spec pose-delegation-routing R2).
	for _, name := range pose.DelegationSessionVariables() {
		_ = os.Unsetenv(name)
	}
	cleanup, err := testgit.Isolate()
	if err != nil {
		panic(err)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

// fakeReporter implements Reporter for testing the conductor_run_* tools.
type fakeReporter struct {
	runID  string
	taskID string
	events []string // event types posted
	err    error
}

func (f *fakeReporter) OpenRun(_ context.Context, _, _, _, _ string) (string, string, error) {
	if f.err != nil {
		return "", "", f.err
	}
	return f.runID, f.taskID, nil
}

func (f *fakeReporter) PostEvent(_ context.Context, _ string, evtType string, _ map[string]any, _ float64) error {
	if f.err != nil {
		return f.err
	}
	f.events = append(f.events, evtType)
	return nil
}

func newTestServerWithReporter(t *testing.T, r Reporter) *httptest.Server {
	t.Helper()
	root := t.TempDir()
	ts := httptest.NewServer(New(pose.Store{Root: root}).WithReporter(r).Handler("", ""))
	t.Cleanup(ts.Close)
	return ts
}

func newTestServer(t *testing.T, token string) *httptest.Server {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: done\ncreated_at: 2026-06-01\ncompleted_at: 2026-06-02\n---\n\n# Spec: alpha\n\nBody.\n")
	write(".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: draft\ncreated_at: 2026-06-03\n---\n\n# Spec: beta\n")
	write(".pose/workflows/feature.md", "# Workflow: Feature\n\nChecklist.\n")
	write(".pose/rules/security.md", "# Rule: Security\n")
	write(".pose/rules/backend-go.md", "# Rule: Backend Go\n")
	write(".pose/knowledge/handbook.md", "---\nslug: handbook\ntype: handoff\nowner: @platform\nsensitivity: public-internal\ncreated_at: 2026-06-01\n---\n\n# Handbook\n\nTeam processes.\n")
	write(".pose/reports/history/standard-feature.jsonl", `{"generated_at":"2026-06-11T12:00:00Z","task":"feature","task_slug":"alpha","workflow":"feature","context":"ci","report_path":"/abs/path/to/2026-06-11-standard-feature.md","outcome":"pass"}`)
	write(".pose/reports/2026-06-11-standard-feature.md", "# Report Feature\nPassed standard validation.")
	write(".pose/policy/review.json", `{"schema_version":1,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"}}`)
	write(".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)

	ts := httptest.NewServer(New(pose.Store{Root: root}).Handler(token, ""))
	t.Cleanup(ts.Close)
	return ts
}

type rpcResult struct {
	Result map[string]any `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func post(t *testing.T, ts *httptest.Server, body string) (*http.Response, rpcResult) {
	t.Helper()
	resp, err := http.Post(ts.URL+"/mcp", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	var out rpcResult
	if resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decoding response: %v", err)
		}
	}
	return resp, out
}

func TestInitialize(t *testing.T) {
	ts := newTestServer(t, "")
	resp, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Mcp-Session-Id") == "" {
		t.Error("missing Mcp-Session-Id header")
	}
	if out.Result["protocolVersion"] != "2025-03-26" {
		t.Errorf("protocolVersion = %v", out.Result["protocolVersion"])
	}
	info, _ := out.Result["serverInfo"].(map[string]any)
	if info["name"] != "harne8-pose-mcp" {
		t.Errorf("serverInfo.name = %v", info["name"])
	}
	// spec pose-version-contract R1: serverInfo.version follows the
	// authoritative binary version on every transport.
	if info["version"] != version.Version {
		t.Errorf("serverInfo.version = %v, want %v", info["version"], version.Version)
	}
}

func TestInitializeStdioVersionMatchesAuthority(t *testing.T) {
	s := &Server{}
	resp := s.dispatchRPC(context.Background(), rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "initialize"})
	res, _ := resp.Result.(map[string]any)
	info, _ := res["serverInfo"].(map[string]any)
	if info["version"] != version.Version {
		t.Errorf("stdio serverInfo.version = %v, want %v", info["version"], version.Version)
	}
}

func TestNotificationAccepted(t *testing.T) {
	ts := newTestServer(t, "")
	resp, _ := post(t, ts, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if resp.StatusCode != http.StatusAccepted {
		t.Errorf("status = %d, want 202", resp.StatusCode)
	}
}

func TestToolsList(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	tools, _ := out.Result["tools"].([]any)
	if len(tools) != 69 {
		t.Fatalf("tools = %d, want 69", len(tools))
	}
	names := map[string]bool{}
	for _, raw := range tools {
		tool := raw.(map[string]any)
		names[tool["name"].(string)] = true
		if tool["inputSchema"] == nil {
			t.Errorf("tool %v missing inputSchema", tool["name"])
		}
	}
	for _, want := range []string{"pose_next", "pose_next_claim", "pose_get_spec", "pose_list_specs", "pose_spec_readiness",
		"pose_list_roadmaps", "pose_get_roadmap", "pose_get_changelog", "pose_release_status", "pose_closeout_state", "pose_review_plan", "pose_review_bundle", "pose_review_attest", "pose_review_prepare", "pose_delegate_start", "pose_delegate_status", "pose_delegate_wait", "pose_delegate_resume", "pose_delegate_handoff", "pose_federated_roadmap_acceptance", "pose_spec_transfer_status", "pose_delivery_integrity",
		"pose_suggest", "pose_get_workflow", "pose_get_rules", "pose_insights", "pose_governance_stats", "pose_design_delta", "pose_usage", "pose_get_followups", "pose_check",
		"pose_lint_spec", "pose_list_knowledge", "pose_get_knowledge", "pose_list_reports",
		"pose_get_report"} {
		if !names[want] {
			t.Errorf("missing tool %s (got %v)", want, names)
		}
	}
}

func TestUsageRecordsMCPDispatchAndExcludesItsOwnQuery(t *testing.T) {
	root := t.TempDir()
	usageDir := t.TempDir()
	t.Setenv("POSE_USAGE_DIR", usageDir)
	t.Setenv("POSE_USAGE_DISABLED", "")
	workflow := filepath.Join(root, ".pose", "workflows", "feature.md")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workflow, []byte("# Feature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	server := New(pose.Store{Root: root})
	if _, err := server.dispatch(context.Background(), "pose_get_workflow", json.RawMessage(`{"name":"feature"}`)); err != nil {
		t.Fatalf("dispatch workflow: %v", err)
	}
	out, err := server.dispatch(context.Background(), "pose_usage", json.RawMessage(`{"since_days":0,"surface":"mcp"}`))
	if err != nil {
		t.Fatalf("dispatch usage: %v", err)
	}
	report, ok := out.(usagepkg.Report)
	if !ok {
		t.Fatalf("usage type = %T", out)
	}
	if len(report.Rows) != 1 || report.Rows[0].Tool != "pose_get_workflow" || report.Rows[0].Calls != 1 {
		t.Fatalf("unexpected usage rows: %+v", report.Rows)
	}
}

func TestUsageMCPReportsHumanVerdictsBesideAutomaticCounts(t *testing.T) {
	root := t.TempDir()
	usageDir := t.TempDir()
	t.Setenv("POSE_USAGE_DIR", usageDir)
	if err := os.Mkdir(filepath.Join(root, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := usagepkg.RecordVerdict(root, usagepkg.VerdictInput{Tool: "pose_check", FindingID: "rule-a", Disposition: "false-positive", Reason: "Reviewed in project", By: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	server := New(pose.Store{Root: root})
	out, err := server.dispatch(context.Background(), "pose_usage", json.RawMessage(`{"since_days":0,"tool":"pose_check"}`))
	if err != nil {
		t.Fatal(err)
	}
	report, ok := out.(usagepkg.Report)
	if !ok || report.Available || len(report.Adjudications) != 1 || report.Adjudications[0].Unmatched != 1 || report.RecordsMatched != 0 {
		t.Fatalf("MCP usage projection=%+v type=%T", out, out)
	}
}

func TestMCPUsageKeepsUnstructuredGateFailureConservative(t *testing.T) {
	summary := summarizeMCPUsage(&pose.GateResult{
		Command: "pose check --strict",
		Passed:  false,
		Output:  "[ERRO] missing workflow\n[ERRO] invalid spec\nResultado: FALHA",
	})
	if summary.Semantic != "fail" || len(summary.Findings) != 1 || summary.Complete {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestToolsCall_GetSpec(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"pose_get_spec","arguments":{"slug":"alpha"}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected error: %+v", out.Error)
	}
	if out.Result["isError"] != false {
		t.Errorf("isError = %v", out.Result["isError"])
	}
	content := out.Result["content"].([]any)[0].(map[string]any)
	if !strings.Contains(content["text"].(string), `"status": "done"`) {
		t.Errorf("content text missing status: %v", content["text"])
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["slug"] != "alpha" {
		t.Errorf("structuredContent.slug = %v", structured["slug"])
	}
}

func TestToolsCall_ListSpecsFilter(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"pose_list_specs","arguments":{"status":"draft"}}}`)
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["count"].(float64) != 1 {
		t.Errorf("count = %v, want 1", structured["count"])
	}
}

func TestMCPServer_ListSpecsRecent(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"pose_list_specs","arguments":{"recent":1}}}`)
	if out.Error != nil || out.Result["isError"] != false {
		t.Fatalf("list_specs recent failed: %+v", out)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["count"].(float64) != 1 {
		t.Errorf("count = %v, want 1", structured["count"])
	}
}

func TestToolsCall_Insights(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":31,"method":"tools/call","params":{"name":"pose_insights","arguments":{"group_by":"task","since_days":0}}}`)
	if out.Error != nil || out.Result["isError"] != false {
		t.Fatalf("insights failed: error=%+v result=%v", out.Error, out.Result)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["group_by"] != "task" || structured["records_scanned"] != float64(1) {
		t.Fatalf("unexpected insights: %v", structured)
	}
	rows, _ := structured["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["key"] != "alpha" {
		t.Fatalf("unexpected rows: %v", rows)
	}
}

func TestToolsCall_InsightsRejectsInvalidInputs(t *testing.T) {
	ts := newTestServer(t, "")
	for _, arguments := range []string{`{"group_by":"owner"}`, `{"since_days":-1}`} {
		body := `{"jsonrpc":"2.0","id":32,"method":"tools/call","params":{"name":"pose_insights","arguments":` + arguments + `}}`
		_, out := post(t, ts, body)
		if out.Error != nil || out.Result["isError"] != true {
			t.Fatalf("invalid arguments %s did not fail closed: error=%+v result=%v", arguments, out.Error, out.Result)
		}
	}
}

func TestToolsCall_GovernanceStats(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":33,"method":"tools/call","params":{"name":"pose_governance_stats","arguments":{"since_days":0,"band":"critical","report_type":"doc-audit"}}}`)
	if out.Error != nil || out.Result["isError"] != false {
		t.Fatalf("governance stats failed: error=%+v result=%v", out.Error, out.Result)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["schema_version"] != float64(pose.GovernanceOutcomesSchemaVersion) {
		t.Fatalf("unexpected governance schema: %v", structured)
	}
	if _, ok := structured["coverage"]; !ok {
		t.Fatalf("governance report missing coverage: %v", structured)
	}
	filters, _ := structured["filters"].(map[string]any)
	if filters["band"] != "critical" || filters["report_type"] != "doc-audit" || structured["provenance"] == nil {
		t.Fatalf("governance report omitted schema 2 cohort/provenance: %v", structured)
	}
	_, invalid := post(t, ts, `{"jsonrpc":"2.0","id":34,"method":"tools/call","params":{"name":"pose_governance_stats","arguments":{"band":"all"}}}`)
	if invalid.Error != nil || invalid.Result["isError"] != true {
		t.Fatalf("invalid cohort selector did not fail closed: error=%+v result=%v", invalid.Error, invalid.Result)
	}
}

func TestToolsCall_DesignDeltaRejectsMissingSlug(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":34,"method":"tools/call","params":{"name":"pose_design_delta","arguments":{}}}`)
	if out.Error != nil || out.Result["isError"] != true {
		t.Fatalf("design delta accepted missing slug: error=%+v result=%v", out.Error, out.Result)
	}
}

// newMultiProjectServer builds two project roots with distinct specs, served by
// one project-aware server (pose-mcp-multi-project).
func newMultiProjectServer(t *testing.T) *httptest.Server {
	t.Helper()
	mk := func(slug string) string {
		root := t.TempDir()
		path := filepath.Join(root, ".pose", "specs", slug, "spec.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nslug: " + slug + "\nstatus: done\ncreated_at: 2026-06-01\ncompleted_at: 2026-06-02\n---\n\n# Spec: " + slug + "\n"
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		history := filepath.Join(root, ".pose", "reports", "history", "runs.jsonl")
		if err := os.MkdirAll(filepath.Dir(history), 0o755); err != nil {
			t.Fatal(err)
		}
		record := `{"generated_at":"2026-07-18T00:00:00Z","workflow":"feature","task_slug":"` + slug + `","outcome":"pass"}`
		if err := os.WriteFile(history, []byte(record+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return root
	}
	rootA := mk("only-in-a")
	rootB := mk("only-in-b")
	roots := pose.NewRoots(pose.RootsConfig{
		DefaultRoot:      rootA,
		DefaultProjectID: "proj.a",
		Explicit:         map[string]string{"proj.b": rootB},
	})
	ts := httptest.NewServer(NewWithRoots(roots).Handler("", ""))
	t.Cleanup(ts.Close)
	return ts
}

func TestToolsCall_RequirePrincipal_DeniesAnonymous(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs", "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "alpha", "spec.md"),
		[]byte("---\nslug: alpha\nstatus: draft\ncreated_at: 2026-06-01\n---\n# alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	roots := pose.NewRoots(pose.RootsConfig{DefaultRoot: root, DefaultProjectID: "proj.a"})
	srv := NewWithRootsAndPolicy(roots, NewPolicyGate(PolicyConfig{RequirePrincipal: true}))
	ts := httptest.NewServer(srv.Handler("", ""))
	t.Cleanup(ts.Close)

	// No X-MCP-Principal header → anonymous → policy denied.
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":30,"method":"tools/call","params":{"name":"pose_get_spec","arguments":{"slug":"alpha"}}}`)
	if out.Error == nil || out.Error.Code != -32004 {
		t.Fatalf("anonymous tools/call = %+v, want -32004 policy denied", out.Error)
	}
}

func TestToolsCall_ListSpecs_ScopedByProject(t *testing.T) {
	ts := newMultiProjectServer(t)

	_, outA := post(t, ts, `{"jsonrpc":"2.0","id":20,"method":"tools/call","params":{"name":"pose_list_specs","arguments":{"project_id":"proj.a"}}}`)
	sa, _ := outA.Result["structuredContent"].(map[string]any)
	specsA, _ := sa["specs"].([]any)
	if len(specsA) != 1 || specsA[0].(map[string]any)["slug"] != "only-in-a" {
		t.Fatalf("proj.a specs = %v, want [only-in-a]", sa["specs"])
	}

	_, outB := post(t, ts, `{"jsonrpc":"2.0","id":21,"method":"tools/call","params":{"name":"pose_list_specs","arguments":{"project_id":"proj.b"}}}`)
	sb, _ := outB.Result["structuredContent"].(map[string]any)
	specsB, _ := sb["specs"].([]any)
	if len(specsB) != 1 || specsB[0].(map[string]any)["slug"] != "only-in-b" {
		t.Fatalf("proj.b specs = %v, want [only-in-b]", sb["specs"])
	}
}

func TestToolsCall_InsightsProject(t *testing.T) {
	ts := newMultiProjectServer(t)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":23,"method":"tools/call","params":{"name":"pose_insights","arguments":{"project_id":"proj.b","group_by":"task"}}}`)
	structured, _ := out.Result["structuredContent"].(map[string]any)
	rows, _ := structured["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["key"] != "only-in-b" {
		t.Fatalf("proj.b insights = %v, want only-in-b", structured)
	}
}

func TestToolsCall_UnknownProjectIsToolError(t *testing.T) {
	ts := newMultiProjectServer(t)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":22,"method":"tools/call","params":{"name":"pose_list_specs","arguments":{"project_id":"proj.ghost"}}}`)
	if out.Result["isError"] != true {
		t.Fatalf("expected isError=true for unknown project, got %v", out.Result)
	}
}

func TestToolsCall_GetWorkflow(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"pose_get_workflow","arguments":{"name":"feature"}}}`)
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["title"] != "Workflow: Feature" {
		t.Errorf("title = %v", structured["title"])
	}
	if !strings.Contains(structured["body"].(string), "Checklist.") {
		t.Error("workflow body missing")
	}
}

func TestToolsCall_ListRules(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"pose_get_rules","arguments":{}}}`)
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["count"].(float64) != 2 {
		t.Errorf("rules count = %v, want 2", structured["count"])
	}
}

func TestToolsCall_CheckWithoutCLIIsToolError(t *testing.T) {
	// A Go test process is not a runnable native pose executable: failure must surface as a
	// tool-level error (isError=true), never as a crash or protocol error.
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"pose_check","arguments":{}}}`)
	if out.Error != nil {
		t.Fatalf("expected tool-level error, got protocol error: %+v", out.Error)
	}
	if out.Result["isError"] != true {
		t.Errorf("isError = %v, want true", out.Result["isError"])
	}
}

func TestToolsCall_UnknownTool(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope","arguments":{}}}`)
	if out.Error == nil || out.Error.Code != -32602 {
		t.Errorf("error = %+v, want -32602", out.Error)
	}
}

func TestToolsCall_MissingSlugIsToolError(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"pose_get_spec","arguments":{}}}`)
	if out.Error != nil {
		t.Fatalf("expected tool-level error, got protocol error: %+v", out.Error)
	}
	if out.Result["isError"] != true {
		t.Errorf("isError = %v, want true", out.Result["isError"])
	}
}

func TestUnknownMethod(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":7,"method":"resources/list","params":{}}`)
	if out.Error == nil || out.Error.Code != -32601 {
		t.Errorf("error = %+v, want -32601", out.Error)
	}
}

func TestGetMethodNotAllowed(t *testing.T) {
	ts := newTestServer(t, "")
	resp, err := http.Get(ts.URL + "/mcp")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotAcceptable {
		t.Errorf("GET status = %d, want 406 without SSE Accept", resp.StatusCode)
	}
}

func TestGetSSE(t *testing.T) {
	ts := newTestServer(t, "")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /mcp: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.Contains(got, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if resp.Header.Get("Mcp-Session-Id") == "" {
		t.Fatal("missing Mcp-Session-Id")
	}
	reader := bufio.NewReader(resp.Body)
	idLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read SSE id line: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(idLine), "id: ") {
		t.Fatalf("first SSE line = %q, want a resumption id", idLine)
	}
	eventLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read SSE event line: %v", err)
	}
	if strings.TrimSpace(eventLine) != "event: endpoint" {
		t.Fatalf("second SSE line = %q, want endpoint event", eventLine)
	}
}

// TestGetSSE_ResumesFromLastEventID exercises pose-mcp-enterprise-hardening's
// resumable-cursor requirement end to end: a reconnect with Last-Event-ID
// replays what happened on that session while the client was away, before
// the stream resumes live.
func TestGetSSE_ResumesFromLastEventID(t *testing.T) {
	root := t.TempDir()
	server := New(pose.Store{Root: root})
	ts := httptest.NewServer(server.Handler("", ""))
	t.Cleanup(ts.Close)

	sessionID := "session_resume_test"

	// First connection: read just the initial "endpoint" event (id 1), then
	// disconnect — simulating a client that drops before ever seeing
	// anything else.
	req1, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req1.Header.Set("Accept", "text/event-stream")
	req1.Header.Set("Mcp-Session-Id", sessionID)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("first GET /mcp: %v", err)
	}
	reader1 := bufio.NewReader(resp1.Body)
	if _, err := reader1.ReadString('\n'); err != nil { // id: 1
		t.Fatalf("read id line: %v", err)
	}
	if _, err := reader1.ReadString('\n'); err != nil { // event: endpoint
		t.Fatalf("read event line: %v", err)
	}
	resp1.Body.Close()

	// Something happens on this session while the client is disconnected —
	// simulated directly via the store rather than waiting for a real
	// 15-second ping tick.
	if _, err := server.cursorStore().Append(context.Background(), sessionID, "missed", json.RawMessage(`{"n":1}`)); err != nil {
		t.Fatalf("simulate missed event: %v", err)
	}

	// Reconnect with Last-Event-ID: 1 — the replay must include the missed
	// event (id 2) before the stream continues.
	req2, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req2.Header.Set("Accept", "text/event-stream")
	req2.Header.Set("Mcp-Session-Id", sessionID)
	req2.Header.Set("Last-Event-ID", "1")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("second GET /mcp: %v", err)
	}
	defer resp2.Body.Close()
	reader2 := bufio.NewReader(resp2.Body)

	idLine, err := reader2.ReadString('\n')
	if err != nil {
		t.Fatalf("read replayed id line: %v", err)
	}
	if strings.TrimSpace(idLine) != "id: 2" {
		t.Fatalf("replayed id line = %q, want id: 2 (the missed event)", idLine)
	}
	eventLine, err := reader2.ReadString('\n')
	if err != nil {
		t.Fatalf("read replayed event line: %v", err)
	}
	if strings.TrimSpace(eventLine) != "event: missed" {
		t.Fatalf("replayed event line = %q, want event: missed", eventLine)
	}
}

// TestGetSSE_NoLastEventIDSkipsReplay confirms a plain (non-resuming)
// connection never sees another session's or a stale replay — only its own
// fresh "endpoint" event.
func TestGetSSE_NoLastEventIDSkipsReplay(t *testing.T) {
	ts := newTestServer(t, "")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /mcp: %v", err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	idLine, _ := reader.ReadString('\n')
	if strings.TrimSpace(idLine) != "id: 1" {
		t.Fatalf("id line = %q, want id: 1 (fresh session, no replay)", idLine)
	}
}

func TestToolsCall_ListKnowledge(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"pose_list_knowledge","arguments":{}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected error: %+v", out.Error)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["count"].(float64) != 1 {
		t.Errorf("count = %v, want 1", structured["count"])
	}
	entries, _ := structured["entries"].([]any)
	if len(entries) != 1 {
		t.Errorf("entries length = %d, want 1", len(entries))
	}
}

func TestToolsCall_GetKnowledge(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"pose_get_knowledge","arguments":{"slug":"handbook"}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected error: %+v", out.Error)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["slug"] != "handbook" {
		t.Errorf("slug = %v", structured["slug"])
	}
	if !strings.Contains(structured["body"].(string), "Team processes") {
		t.Errorf("body missing expected content: %q", structured["body"])
	}
}

func TestToolsCall_ListReports(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"pose_list_reports","arguments":{}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected error: %+v", out.Error)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["count"].(float64) != 1 {
		t.Errorf("count = %v, want 1", structured["count"])
	}
	reports, _ := structured["reports"].([]any)
	if len(reports) != 1 {
		t.Errorf("reports length = %d, want 1", len(reports))
	}
	r := reports[0].(map[string]any)
	if r["task"] != "feature" || r["outcome"] != "pass" || r["filename"] != "2026-06-11-standard-feature.md" {
		t.Errorf("unexpected report content: %+v", r)
	}
}

func TestToolsCall_GetReport(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":14,"method":"tools/call","params":{"name":"pose_get_report","arguments":{"filename":"2026-06-11-standard-feature.md"}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected error: %+v", out.Error)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["filename"] != "2026-06-11-standard-feature.md" {
		t.Errorf("filename = %v", structured["filename"])
	}
	if !strings.Contains(structured["body"].(string), "Passed standard validation.") {
		t.Errorf("body missing expected content: %q", structured["body"])
	}
}

func TestTokenAuthNoTokenAllowsAll(t *testing.T) {
	ts := newTestServer(t, "")
	resp, _ := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestTokenAuthRejectsNoHeader(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestTokenAuthRejectsGetSSEWithoutHeader(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestTokenAuthAcceptsGetSSEWithCorrectToken(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestTokenAuthRejectsWrongToken(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer wrongtoken")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestTokenAuthAcceptsCorrectToken(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestTokenAuthHealthzExempt(t *testing.T) {
	ts := newTestServer(t, "secret")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestConductorRunOpen_ReporterNotConfigured(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"conductor_run_open","arguments":{"title":"test"}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %v", out.Error)
	}
	// Tool execution failure is returned as isError=true in result content (MCP spec).
	content, _ := out.Result["content"].([]any)
	if len(content) == 0 {
		t.Fatal("expected content in result")
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "not configured") {
		t.Errorf("expected 'not configured' error, got: %s", text)
	}
	isErr, _ := out.Result["isError"].(bool)
	if !isErr {
		t.Error("expected isError=true when reporter not configured")
	}
}

func TestConductorRunOpen(t *testing.T) {
	r := &fakeReporter{runID: "run.ext.123", taskID: "task.ext.123"}
	ts := newTestServerWithReporter(t, r)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"conductor_run_open","arguments":{"title":"Fix auth","spec_slug":"portal-auth","adapter":"claude-code"}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %v", out.Error)
	}
	isErr, _ := out.Result["isError"].(bool)
	if isErr {
		content, _ := out.Result["content"].([]any)
		text, _ := content[0].(map[string]any)["text"].(string)
		t.Fatalf("isError=true: %s", text)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["run_id"] != "run.ext.123" {
		t.Errorf("run_id = %v, want run.ext.123", structured["run_id"])
	}
	if structured["task_id"] != "task.ext.123" {
		t.Errorf("task_id = %v, want task.ext.123", structured["task_id"])
	}
	if structured["status"] != "open" {
		t.Errorf("status = %v, want open", structured["status"])
	}
}

func TestConductorRunEvent(t *testing.T) {
	r := &fakeReporter{runID: "run.ext.456", taskID: "task.ext.456"}
	ts := newTestServerWithReporter(t, r)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"conductor_run_event","arguments":{"run_id":"run.ext.456","type":"run.checkpoint","cost_usd":0.05}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %v", out.Error)
	}
	isErr, _ := out.Result["isError"].(bool)
	if isErr {
		t.Fatal("unexpected isError=true")
	}
	if len(r.events) != 1 || r.events[0] != "run.checkpoint" {
		t.Errorf("events = %v, want [run.checkpoint]", r.events)
	}
}

func TestConductorRunEvent_MissingRunID(t *testing.T) {
	r := &fakeReporter{runID: "run.ext.789", taskID: "task.ext.789"}
	ts := newTestServerWithReporter(t, r)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"conductor_run_event","arguments":{"type":"run.event"}}}`)
	isErr, _ := out.Result["isError"].(bool)
	if !isErr {
		t.Error("expected isError=true for missing run_id")
	}
}

func TestConductorRunClose(t *testing.T) {
	r := &fakeReporter{runID: "run.ext.close", taskID: "task.ext.close"}
	ts := newTestServerWithReporter(t, r)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"conductor_run_close","arguments":{"run_id":"run.ext.close","outcome":"succeeded","cost_usd":1.23}}}`)
	if out.Error != nil {
		t.Fatalf("unexpected JSON-RPC error: %v", out.Error)
	}
	isErr, _ := out.Result["isError"].(bool)
	if isErr {
		t.Fatal("unexpected isError=true")
	}
	if len(r.events) != 1 || r.events[0] != "run.succeeded" {
		t.Errorf("events = %v, want [run.succeeded]", r.events)
	}
	structured, _ := out.Result["structuredContent"].(map[string]any)
	if structured["status"] != "closed" {
		t.Errorf("status = %v, want closed", structured["status"])
	}
	if structured["event"] != "run.succeeded" {
		t.Errorf("event = %v, want run.succeeded", structured["event"])
	}
}

func TestConductorRunClose_DefaultOutcomeSucceeded(t *testing.T) {
	r := &fakeReporter{runID: "run.ext.def", taskID: "task.ext.def"}
	ts := newTestServerWithReporter(t, r)
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"conductor_run_close","arguments":{"run_id":"run.ext.def"}}}`)
	isErr, _ := out.Result["isError"].(bool)
	if isErr {
		t.Fatal("unexpected isError=true")
	}
	if len(r.events) != 1 || r.events[0] != "run.succeeded" {
		t.Errorf("events = %v, want [run.succeeded] for empty outcome", r.events)
	}
}

func TestConductorRunOpen_InToolList(t *testing.T) {
	ts := newTestServer(t, "")
	_, out := post(t, ts, `{"jsonrpc":"2.0","id":7,"method":"tools/list","params":{}}`)
	tools, _ := out.Result["tools"].([]any)
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		if m, ok := tool.(map[string]any); ok {
			names = append(names, m["name"].(string))
		}
	}
	for _, want := range []string{"conductor_run_open", "conductor_run_event", "conductor_run_close"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("tool %q not found in tools/list: %v", want, names)
		}
	}
}

func TestAdminRefresh_DiscoversNewProjectWithoutWaitingForThrottle(t *testing.T) {
	base := t.TempDir()
	roots := pose.NewRoots(pose.RootsConfig{ProjectsDir: base})
	if got := len(roots.Projects()); got != 0 {
		t.Fatalf("initial projects = %d, want 0", got)
	}
	ts := httptest.NewServer(NewWithRoots(roots).Handler("", ""))
	t.Cleanup(ts.Close)

	// Materialize a new project after the server started, like onboarding does.
	if err := os.MkdirAll(filepath.Join(base, "proj.new", ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/admin/refresh", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body map[string]int
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["projects"] != 1 {
		t.Fatalf("projects in response = %d, want 1", body["projects"])
	}
	if got := roots.Projects(); len(got) != 1 || got[0] != "proj.new" {
		t.Fatalf("roots.Projects() = %v, want [proj.new]", got)
	}
}

func TestAdminRefresh_RequiresCorrectAdminToken(t *testing.T) {
	roots := pose.NewRoots(pose.RootsConfig{ProjectsDir: t.TempDir()})
	ts := httptest.NewServer(NewWithRoots(roots).Handler("", "admin-secret"))
	t.Cleanup(ts.Close)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/admin/refresh", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminRefresh_AcceptsCorrectAdminToken(t *testing.T) {
	roots := pose.NewRoots(pose.RootsConfig{ProjectsDir: t.TempDir()})
	ts := httptest.NewServer(NewWithRoots(roots).Handler("", "admin-secret"))
	t.Cleanup(ts.Close)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/admin/refresh", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer admin-secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestAdminRefresh_MethodNotAllowed(t *testing.T) {
	roots := pose.NewRoots(pose.RootsConfig{ProjectsDir: t.TempDir()})
	ts := httptest.NewServer(NewWithRoots(roots).Handler("", ""))
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/admin/refresh")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", resp.StatusCode)
	}
}

// TestAdminRefresh_IndependentFromGeneralToken: the general MCP bearer token
// (TokenAuth) wraps the whole mux, but with no admin token configured,
// /admin/refresh needs nothing beyond it — the two secrets are independent.
func TestAdminRefresh_IndependentFromGeneralToken(t *testing.T) {
	roots := pose.NewRoots(pose.RootsConfig{ProjectsDir: t.TempDir()})
	ts := httptest.NewServer(NewWithRoots(roots).Handler("mcp-secret", ""))
	t.Cleanup(ts.Close)

	req, err := http.NewRequest(http.MethodPost, ts.URL+"/admin/refresh", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer mcp-secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestMarkdownCatalogueMCP(t *testing.T) {
	for _, tc := range []struct{ tool, arg, key, dir string }{
		{"pose_get_workflow", "name", "workflows", ".pose/workflows"},
		{"pose_get_rules", "domain", "rules", ".pose/rules"},
		{"pose_get_skill", "name", "skills", ".agents/skills"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			root := t.TempDir()
			ts := httptest.NewServer(New(pose.Store{Root: root}).Handler("", ""))
			t.Cleanup(ts.Close)
			call := func(name string, wantErr bool) map[string]any {
				t.Helper()
				args := map[string]string{}
				if name != "" {
					args[tc.arg] = name
				}
				raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tc.tool, "arguments": args}})
				if err != nil {
					t.Fatal(err)
				}
				_, out := post(t, ts, string(raw))
				if out.Error != nil || (out.Result["isError"] == true) != wantErr {
					t.Fatalf("%q: %+v", name, out)
				}
				content, _ := out.Result["structuredContent"].(map[string]any)
				return content
			}
			call("", true)
			for _, name := range []string{"zeta", "_base", "README"} {
				path := filepath.Join(root, tc.dir, name+".md")
				if tc.key == "skills" {
					path = filepath.Join(root, tc.dir, name, "SKILL.md")
				}
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if tc.key == "skills" && name == "README" {
					continue
				}
				if err := os.WriteFile(path, []byte("# "+name+"\n\nTexto.\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			list := call("", false)
			items, ok := list[tc.key].([]any)
			if !ok || len(items) != 2 || list["count"] != float64(2) {
				t.Fatal(list)
			}
			for i, name := range []string{"_base", "zeta"} {
				item := items[i].(map[string]any)
				if _, hasBody := item["body"]; hasBody || item["name"] != name || item["title"] != name {
					t.Fatal(item)
				}
				one := call(name, false)
				if one["body"] != "# "+name+"\n\nTexto.\n" || one["path"] != item["path"] {
					t.Fatal(one)
				}
			}
			call("../escape", true)
			call("missing", true)
		})
	}
}
