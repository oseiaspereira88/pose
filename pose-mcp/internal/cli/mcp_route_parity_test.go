package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/mcpserver"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// mcpToolParity names, for every advertised MCP tool, what compares it with
// the CLI, or says why there is nothing to compare (spec
// pose-mcp-server-thin-adapter R3). A tool is in exactly one of the two lists:
// a new one cannot ship without an answer.
var mcpToolParity = struct {
	comparedBy map[string]string
	noCommand  map[string]string
}{
	comparedBy: map[string]string{
		"pose_action_fulfil":                "TestMCPRefusalsAreTheCLIs",
		"pose_action_open":                  "TestActionOpenHTTPCLI",
		"pose_action_requests":              "TestMCPBoundReadParity",
		"pose_action_resolve":               "TestResidualTriageSignedAcrossCLIAndMCP",
		"pose_capability_state":             "TestMCPRouteParity",
		"pose_check":                        "TestMCPRouteParity",
		"pose_closeout_state":               "TestMCPRouteParity",
		"pose_component_discover":           "TestMCPRouteParity",
		"pose_delegate_handoff":             "TestDelegateToolsOverMCPMatchTheCLI",
		"pose_delegate_resume":              "TestDelegateToolsOverMCPMatchTheCLI",
		"pose_delegate_start":               "TestDelegateToolsOverMCPMatchTheCLI",
		"pose_delegate_status":              "TestDelegateToolsOverMCPMatchTheCLI",
		"pose_delegate_wait":                "TestDelegateToolsOverMCPMatchTheCLI",
		"pose_delivery_integrity":           "TestMCPRouteParity",
		"pose_design_delta":                 "TestMCPRouteParity",
		"pose_docs_state":                   "TestMCPRouteParity",
		"pose_extension_list":               "TestMCPBoundReadParity",
		"pose_federated_roadmap_acceptance": "TestMCPRouteParity",
		"pose_get_changelog":                "TestMCPRouteParity",
		"pose_get_followups":                "TestMCPBoundReadParity",
		"pose_get_integration_matrix":       "TestMCPRouteParity",
		"pose_get_tech_debt_report":         "TestMCPRouteParity",
		"pose_governance_stats":             "TestMCPBoundReadParity",
		"pose_insights":                     "TestMCPBoundReadParity",
		"pose_integration_check":            "TestMCPRouteParity",
		"pose_lint_spec":                    "TestMCPBoundReadParity",
		"pose_list_specs":                   "TestMCPBoundReadParity",
		"pose_mcp_context":                  "TestMCPRouteParity",
		"pose_next":                         "TestMCPBoundReadParity",
		"pose_next_claim":                   "TestMCPRouteParity",
		"pose_obligations":                  "TestMCPRouteParity",
		"pose_project_state":                "TestMCPRouteParity",
		"pose_release_status":               "TestMCPBoundReadParity",
		"pose_review_attest":                "TestReviewDomainPreflightCLIImportAndMCPAgreeWithTheDomain",
		"pose_review_bundle":                "TestMCPRouteParity",
		"pose_review_plan":                  "TestMCPRouteParity",
		"pose_review_prepare":               "TestMCPRouteParity",
		"pose_skills_check":                 "TestMCPBoundReadParity",
		"pose_spec_transfer_status":         "TestMCPRefusalsAreTheCLIs",
		"pose_start_status":                 "TestMCPBoundReadParity",
		"pose_suggest":                      "TestMCPBoundReadParity",
		"pose_surface_assurance":            "TestMCPRouteParity",
		"pose_tech_debt_check":              "TestMCPRouteParity",
		"pose_usage":                        "TestMCPBoundReadParity",
	},
	noCommand: map[string]string{
		"conductor_run_close":     "reports to the Conductor",
		"conductor_run_event":     "reports to the Conductor",
		"conductor_run_open":      "reports to the Conductor",
		"pose_capability_history": "the CLI writes the snapshots and lists none",
		"pose_capability_stale":   "the CLI writes the marks and lists none",
		"pose_get_assessment":     "returns a file of the project",
		"pose_get_knowledge":      "returns a file of the project",
		"pose_get_report":         "returns a file of the project",
		"pose_get_roadmap":        "returns a file of the project",
		"pose_get_rules":          "returns a file of the project",
		"pose_get_skill":          "returns a file of the project",
		"pose_get_spec":           "returns a file of the project",
		"pose_get_workflow":       "returns a file of the project",
		"pose_list_assessments":   "lists files of the project",
		"pose_list_knowledge":     "lists files of the project",
		"pose_list_reports":       "lists files of the project",
		"pose_list_roadmaps":      "lists files of the project",
		"pose_requirement_trace":  "the CLI judges the trace in lint-spec and prints none",
		"pose_spec_amendments":    "the CLI writes the amendments and lists none",
		"pose_spec_readiness":     "the CLI gives the cause inside state and prints no document",
		"pose_validate_approve":   "a request another actor executes; the CLI runs the checks itself",
		"pose_validate_cancel":    "a request another actor executes; the CLI runs the checks itself",
		"pose_validate_request":   "a request another actor executes; the CLI runs the checks itself",
		"pose_validate_status":    "a request another actor executes; the CLI runs the checks itself",
		"pose_validate_submit":    "a request another actor executes; the CLI runs the checks itself",
	},
}

const parityProject = "proj.parity"

// selectParityProject gives the CLI the project the server is bound to.
func selectParityProject(t *testing.T, root string) {
	t.Helper()
	t.Setenv("POSE_DEFAULT_PROJECT_ID", parityProject)
	t.Setenv("POSE_PROJECT_ROOTS", mustParityJSON(map[string]string{parityProject: root}))
}

// runBuiltApart runs the built pose and returns its two streams.
func runBuiltApart(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(poseBinary(t), args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = root, &stdout, &stderr
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

// mcpCall runs one tool over HTTP and returns its document, or its refusal.
func mcpCall(t *testing.T, root, method, tool string, args map[string]any) (any, bool) {
	t.Helper()
	params := map[string]any{}
	if tool != "" {
		params = map[string]any{"name": tool, "arguments": args}
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	roots := posemodel.NewRoots(posemodel.RootsConfig{DefaultRoot: root, DefaultProjectID: parityProject, Explicit: map[string]string{parityProject: root}})
	mcpserver.NewWithRoots(roots).Handler("", "").ServeHTTP(w, req)
	var rpc struct {
		Result map[string]any
		Error  any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &rpc); err != nil || rpc.Error != nil || w.Code != 200 {
		t.Fatalf("%s %s: %v %.300s", method, tool, err, w.Body)
	}
	if tool == "" {
		return rpc.Result, false
	}
	refused, _ := rpc.Result["isError"].(bool)
	if doc, ok := rpc.Result["structuredContent"]; ok && doc != nil {
		return doc, refused
	}
	text := rpc.Result["content"].([]any)[0].(map[string]any)["text"].(string)
	var doc any
	if json.Unmarshal([]byte(text), &doc) == nil {
		return doc, refused
	}
	return text, refused
}

func TestEveryMCPToolHasAParityAnswer(t *testing.T) {
	t.Parallel()
	listed, _ := mcpCall(t, t.TempDir(), "tools/list", "", nil)
	tests := map[string]string{}
	for _, dir := range []string{".", "../mcpserver"} {
		files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if err != nil || len(files) == 0 {
			t.Fatal(dir, err)
		}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range regexp.MustCompile(`(?m)^func (Test\w+)\(`).FindAllStringSubmatch(string(raw), -1) {
				tests[m[1]] = string(raw)
			}
		}
	}
	advertised := map[string]bool{}
	for _, tool := range listed.(map[string]any)["tools"].([]any) {
		name := tool.(map[string]any)["name"].(string)
		advertised[name] = true
		by, compared := mcpToolParity.comparedBy[name]
		why, excused := mcpToolParity.noCommand[name]
		switch {
		case compared == excused:
			t.Errorf("%s: compared=%t, without a command=%t; say exactly one", name, compared, excused)
		case excused && why == "":
			t.Errorf("%s: no reason", name)
		case compared && !strings.Contains(tests[by], `"`+name+`"`):
			t.Errorf("%s: %s does not exist or does not call it", name, by)
		}
	}
	for _, list := range []map[string]string{mcpToolParity.comparedBy, mcpToolParity.noCommand} {
		for name := range list {
			if !advertised[name] {
				t.Errorf("%s is not advertised", name)
			}
		}
	}
}

// volatile are the fields that hold the instant or the cost of the call.
var volatile = map[string]bool{"generated_at": true, "evaluated_at": true, "discovered_at": true, "producer_seconds": true}

func withoutVolatile(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			if !volatile[key] {
				out[key] = withoutVolatile(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = withoutVolatile(v[i])
		}
		return out
	}
	return value
}

func at(path ...string) func(*testing.T, any) any {
	return func(t *testing.T, doc any) any {
		t.Helper()
		for _, key := range path {
			if list, ok := doc.([]any); ok && key == "0" && len(list) == 1 {
				doc = list[0]
				continue
			}
			m, ok := doc.(map[string]any)
			if !ok || m[key] == nil {
				t.Fatalf("no %q in %.300v", path, doc)
			}
			doc = m[key]
		}
		return doc
	}
}

// R3: each common read gives the same document on both channels. Where one
// channel wraps it, the case names the part they share.
func TestMCPRouteParity(t *testing.T) {
	root := dispatchInstance(t)
	// The graph commands read an index the engine built, not the fixture's.
	indexed := dispatchInstance(t)
	writeCloseoutCLIFile(t, indexed, ".pose/indexes/validation-matrix.json", `{"schema_version": 1, "modules": []}`)
	if code, out := runBuilt(t, indexed, "index"); code != 0 {
		t.Fatalf("index: %d %s", code, out)
	}
	selectParityProject(t, root)
	writeCloseoutCLIFile(t, root, ".pose/roadmaps/road.md", "---\nslug: road\nstatus: active\n---\n\n# Roadmap: road\n\n## Milestone: m1\n\n- specs: alpha\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: draft\ncreated_at: 2026-08-02\n---\n\n# Spec: beta\n\n## 2. Requirements\n- R1: works\n")
	writeCloseoutCLIFile(t, root, ".pose/changelogs/unreleased/alpha.md", "---\nspec: alpha\ncategory: added\nbreaking: false\n---\nThe alpha command\n")
	writeCloseoutCLIFile(t, root, "docs/guide.md", "# Guide\n\nText.\n")
	writeCloseoutCLIFile(t, root, "pose-mcp/debt.go", "package posemcp\n\n// TODO retry\n")
	for _, args := range [][]string{{"docs-init"}, {"assess", "init"}} {
		if code, out := runBuilt(t, root, args...); code != 0 {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
	sealed, err := posemodel.ReviewArchiveFor(posemodel.Store{Root: root}).ListReviewBundles("")
	if err != nil || len(sealed) != 1 {
		t.Fatal(len(sealed), err)
	}
	whole := at()
	for _, tc := range []struct {
		tool   string
		input  map[string]any
		args   []string
		codes  string // exit codes the command may end with
		ofMCP  func(*testing.T, any) any
		ofCLI  func(*testing.T, any) any
		asText func(t *testing.T, mcp any, cli string)
	}{
		{tool: "pose_closeout_state", input: map[string]any{"scope": "spec:alpha"}, args: []string{"closeout-check", "spec:alpha", "--json"}, codes: "1", ofMCP: whole, ofCLI: whole},
		{tool: "pose_closeout_state", input: map[string]any{"scope": "spec:alpha", "include_plan": true}, args: []string{"close", "spec:alpha", "--plan", "--json"}, codes: "0", ofMCP: at("execution_plan"), ofCLI: whole},
		{tool: "pose_component_discover", input: map[string]any{"component_path": "pose-mcp"}, args: []string{"assess", "discover", "--component", "pose-mcp", "--json"}, codes: "0", ofMCP: whole, ofCLI: at("0")},
		{tool: "pose_delivery_integrity", input: map[string]any{}, args: []string{"surface-check", "--tolerant", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_surface_assurance", input: map[string]any{}, args: []string{"surface-check", "--tolerant", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_design_delta", input: map[string]any{"slug": "alpha"}, args: []string{"assess", "design", "--spec", "alpha", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_docs_state", input: map[string]any{}, args: []string{"docs-check", "--json"}, codes: "01", ofMCP: at("result"), ofCLI: whole},
		{tool: "pose_federated_roadmap_acceptance", input: map[string]any{"slug": "road"}, args: []string{"roadmap-check", "road", "--json"}, codes: "01", ofMCP: whole, ofCLI: at("federated_acceptance")},
		{tool: "pose_integration_check", input: map[string]any{}, args: []string{"assess", "integrate", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_get_integration_matrix", input: map[string]any{}, args: []string{"assess", "integrate", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_tech_debt_check", input: map[string]any{}, args: []string{"assess", "tech-debt", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_get_tech_debt_report", input: map[string]any{}, args: []string{"assess", "tech-debt", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_mcp_context", input: map[string]any{}, args: []string{"context", "--json"}, codes: "0", ofMCP: at("project_context"), ofCLI: whole},
		{tool: "pose_next_claim", input: map[string]any{"queue": "implementation", "agent": "agent:x"}, args: []string{"next", "implementation", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_obligations", input: map[string]any{}, args: []string{"state", "--attention", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_project_state", input: map[string]any{}, args: []string{"state", "--governance", "--json"}, codes: "0", ofMCP: at("effective_governance"), ofCLI: whole},
		{tool: "pose_review_bundle", input: map[string]any{"scope": "spec:alpha"}, args: []string{"review", "verify", "spec:alpha", "--json"}, codes: "1", ofMCP: whole, ofCLI: whole},
		{tool: "pose_review_plan", input: map[string]any{"scope": "spec:alpha"}, args: []string{"review-plan", "spec:alpha", "--json"}, codes: "0", ofMCP: whole, ofCLI: whole},
		{tool: "pose_capability_state", input: map[string]any{}, args: []string{"assess", "--json"}, codes: "0", ofMCP: func(t *testing.T, doc any) any {
			m := doc.(map[string]any)
			return []any{float64(len(m["mechanisms"].([]any))), m["assessed_at"], m["age_days"]}
		}, ofCLI: func(t *testing.T, doc any) any {
			m := doc.(map[string]any)
			return []any{m["mechanisms"], m["assessed_at"], m["age_days"]}
		}},
		{tool: "pose_get_changelog", input: map[string]any{}, args: []string{"release-notes", "--preview"}, codes: "0", asText: func(t *testing.T, mcp any, cli string) {
			if raw := mustParityJSON(at("unreleased")(t, mcp)); !strings.Contains(raw, "The alpha command") || !strings.Contains(cli, "The alpha command") {
				t.Fatalf("%s\n%s", raw, cli)
			}
		}},
		{tool: "pose_check", input: map[string]any{"strict": false}, args: []string{"check", "--tolerant"}, codes: "01", asText: func(t *testing.T, mcp any, cli string) {
			// The two streams reach each channel in their own order.
			lines := func(text string) []string {
				out := strings.Split(strings.TrimSpace(text), "\n")
				sort.Strings(out)
				return out
			}
			if out := at("output")(t, mcp).(string); !reflect.DeepEqual(lines(out), lines(cli)) {
				t.Fatalf("%s\n---\n%s", out, cli)
			}
		}},
		{tool: "pose_review_prepare", input: map[string]any{"bundle_id": sealed[0].BundleID, "reviewer": "agent:x"}, args: []string{"review", "auto-attest", "spec:alpha", "--reviewer", "agent:x"}, codes: "01", asText: func(t *testing.T, mcp any, cli string) {
			m := mcp.(map[string]any)
			pending := m["pending"].([]any)
			for _, want := range []string{"bundle_digest=" + at("attestation", "bundle_digest")(t, mcp).(string), fmt.Sprintf("criteria_count=%d", len(at("attestation", "criteria")(t, mcp).([]any))),
				fmt.Sprintf("tools_count=%d", len(at("attestation", "tools")(t, mcp).([]any))), fmt.Sprintf("pending_count=%d", len(pending)), fmt.Sprintf("complete=%t", m["complete"])} {
				if !strings.Contains(cli, "review_attestation."+want+"\n") {
					t.Errorf("no %q in %s", want, cli)
				}
			}
			for _, item := range pending {
				p := item.(map[string]any)
				if want := fmt.Sprintf("review_attestation.pending=%v|%v|%v\n", p["criterion"], p["kind"], p["reason"]); !strings.Contains(cli, want) {
					t.Errorf("no %q in %s", want, cli)
				}
			}
		}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			if tc.tool == "pose_check" {
				t.Setenv("POSE_EXECUTABLE", poseBinary(t))
			}
			root := root
			if tc.args[0] == "surface-check" {
				root = indexed
				selectParityProject(t, root)
			}
			code, out, diagnostics := runBuiltApart(t, root, tc.args...)
			got, refused := mcpCall(t, root, "tools/call", tc.tool, tc.input)
			if tc.asText != nil {
				out += diagnostics
			}
			if refused || code < 0 || !strings.Contains(tc.codes, string(rune('0'+code))) {
				t.Fatalf("CLI %d %.400s %.400s\nMCP refused=%t %.400v", code, out, diagnostics, refused, got)
			}
			if tc.asText != nil {
				tc.asText(t, got, out)
				return
			}
			var want any
			if err := json.Unmarshal([]byte(out), &want); err != nil {
				t.Fatalf("%v %.300s", err, out)
			}
			got, want = withoutVolatile(tc.ofMCP(t, got)), withoutVolatile(tc.ofCLI(t, want))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("MCP %.900s\nCLI %.900s", mustParityJSON(got), mustParityJSON(want))
			}
		})
	}
}

// R3: what the domain refuses, both channels refuse with its words.
func TestMCPRefusalsAreTheCLIs(t *testing.T) {
	root := dispatchInstance(t)
	selectParityProject(t, root)
	writeCloseoutCLIFile(t, root, "scratch/envelope.json", `{"request_id":"act-0000000000000000","request_digest":"sha256:`+strings.Repeat("0", 64)+`","expected_revision":1,"idempotency_key":"k","run_id":"rrn-0000000000000000","runner":"agent:x","channel":"mcp"}`)
	var envelope any
	raw, err := os.ReadFile(filepath.Join(root, "scratch/envelope.json"))
	if err != nil || json.Unmarshal(raw, &envelope) != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tool  string
		input map[string]any
		args  []string
	}{
		{"pose_action_fulfil", map[string]any{"envelope": envelope, "apply": true}, []string{"action", "fulfil", "--envelope", "scratch/envelope.json", "--apply"}},
		{"pose_get_followups", map[string]any{"triage": "absent.json"}, []string{"followups", "--triage", "absent.json", "--json"}},
		{"pose_review_plan", map[string]any{"scope": "spec:absent"}, []string{"review-plan", "spec:absent"}},
		{"pose_closeout_state", map[string]any{"scope": "alpha"}, []string{"closeout-check", "alpha"}},
		{"pose_release_status", map[string]any{"plan": true, "version": "v9.9.9"}, []string{"release", "plan", "--version", "v9.9.9"}},
		{"pose_spec_transfer_status", map[string]any{"operation_id": "absent", "project_id": parityProject}, []string{"spec-transfer", "status", "--operation", "absent", "--project", parityProject}},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			code, _, out := runBuiltApart(t, root, tc.args...)
			got, refused := mcpCall(t, root, "tools/call", tc.tool, tc.input)
			text, ok := got.(string)
			if !ok || !refused || code == 0 || text == "" || !strings.Contains(out, text) {
				t.Fatalf("CLI %d %s\nMCP refused=%t %v", code, out, refused, got)
			}
		})
	}
}
