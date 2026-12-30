package mcpserver_test

import (
	"bytes"
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/cli"
	"github.com/harne8/pose-mcp/internal/mcpserver"
	"github.com/harne8/pose-mcp/internal/pose"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResidualTriageSignedAcrossCLIAndMCP(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("POSE_DEFAULT_PROJECT_ID", "proj.storage-test")
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip(err)
	}
	key := filepath.Join(t.TempDir(), "id")
	if err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", key).Run(); err != nil {
		t.Fatal(err)
	}
	public, _ := os.ReadFile(key + ".pub")
	policy, _ := json.Marshal(map[string]any{"schema_version": 1, "roles": map[string][]string{"maintainer": {"human:maintainer"}}, "identity_assurance": "verified", "keys": map[string][]map[string]string{"human:maintainer": {{"key": strings.TrimSpace(string(public))}}}})
	for path, body := range map[string]string{
		".pose/specs/storage/spec.md": "---\nslug: storage\nstatus: in-progress\n---\n## 7. Final Report\n### Follow-ups\n- [open] @id(task) work\n",
		".pose/results/f05.json":      `{"schema_version":1,"baseline_commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","inventory":{"open":0},"triage":[]}`,
		".pose/policy/actions.json":   string(policy), "proof.md": "test",
	} {
		os.MkdirAll(filepath.Dir(path), 0755)
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := pose.Store{Root: root}
	p, err := pose.TriageFor(s).PreviewResidualTriage("f05.json")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := json.Marshal(pose.TriageDecision{Version: 1, Subject: "spec:storage#task", Snapshot: "f05.json", PreviewDigest: p.Digest, Kind: "defer", Owner: "maintainer", Reason: "test", Condition: "scope", Trigger: "check"})
	const actor = "human:maintainer"
	v, err := pose.ActionWrites(s).OpenActionRequest(pose.ActionRequest{Origin: "spec:storage", Question: "Defer?", Kind: pose.ActionAcceptance, RequestedBy: pose.ActionPrincipal{Principal: "agent:impl"}, Recipient: pose.ObligationActor{Role: "maintainer"}, Context: string(d), Subject: &pose.ActionSubject{Path: "proof.md"}, Targets: []pose.NodeRef{{Artifact: "self"}}, Effects: []pose.ObligationEffect{{Phase: pose.PhaseExecution, Mode: pose.EffectAdvisory}}, Options: []pose.ActionOption{{ID: "accept", Consequence: "record intent"}, {ID: "reject", Consequence: "keep intent"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	sign := exec.Command(keygen, "-Y", "sign", "-f", key, "-n", pose.ActionAnswerNamespace)
	sign.Stdin = bytes.NewReader(pose.AnswerStatement(v.Request, actor, "accept", "k1", "").Canonical())
	sig, err := sign.Output()
	if err != nil {
		t.Fatal(err)
	}
	_, err = pose.ActionWrites(s).ResolveActionRequest(pose.ActionResolution{Type: pose.ActionEventAnswered, RequestID: v.Request.ID, RequestDigest: v.Request.RequestDigest, ExpectedRevision: v.Revision, Actor: actor, Answer: "accept", IdempotencyKey: "k1", Signature: string(sig), Channel: "mcp"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(mcpserver.New(s.Root).Handler("", ""))
	defer ts.Close()
	for _, step := range []struct {
		tool, apply bool
		status      string
	}{{false, false, "preview"}, {true, false, "preview"}, {true, true, "applied"}, {false, true, "recorded"}} {
		var result pose.TriageResult
		if step.tool {
			body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "pose_action_resolve", "arguments": map[string]any{"id": v.Request.ID, "actor": actor, "idempotency_key": "k1", "operation": "triage", "apply": step.apply}}})
			resp, e := http.Post(ts.URL+"/mcp", "application/json", bytes.NewReader(body))
			if e != nil {
				t.Fatal(e)
			}
			var rpc governanceReadViewJSONRPCResponse
			json.NewDecoder(resp.Body).Decode(&rpc)
			resp.Body.Close()
			if e := json.Unmarshal(rpc.Result.StructuredContent, &result); e != nil {
				t.Fatal(e, rpc)
			}
		} else {
			args := []string{"action", "triage", v.Request.ID, actor, "k1", "--json"}
			if step.apply {
				args = append(args, "--apply")
			}
			var out, errs bytes.Buffer
			if cli.Main(args, &out, &errs) != 0 || json.Unmarshal(out.Bytes(), &result) != nil {
				t.Fatal(out.String(), errs.String())
			}
		}
		if result.Status != step.status {
			t.Fatal(result)
		}
	}
}
