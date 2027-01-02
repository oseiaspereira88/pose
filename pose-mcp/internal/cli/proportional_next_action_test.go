package cli

import (
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"strings"
	"testing"
)

func TestProportionalNextActionCLI(t *testing.T) {
	t.Parallel()
	root := actionCLIFixture(t)
	if code, out := runPose(t, root, append(openArgs, "--apply")...); code != 0 {
		t.Fatal(out)
	}
	for _, flag := range []string{"--actor", "--holder"} {
		code, out := runPose(t, root, "state", "--attention", flag, "human:maintainer", "--kind", "actor-action", "--json")
		var r struct{ Attention pose.Attention }
		if code != 0 || json.Unmarshal([]byte(out), &r) != nil {
			t.Fatal(out)
		}
		a := r.Attention
		if (len(a.ForActor) == 1) != (flag == "--holder") || len(a.Steps) != 1 || a.Steps[0].Handoff.Digest == "" || len(a.Timings) != 1 || !a.Steps[0].Interrupt {
			t.Fatal(a)
		}
	}
}

func TestProportionalNextActionCLIResume(t *testing.T) {
	t.Parallel()
	root := actionCLIFixture(t)
	for _, kind := range []string{pose.ActionInput, pose.ActionExternalOperation} {
		code, out := runPose(t, root, "action", "open", "--origin", "spec:storage", "--target", "self", "--effect", "review:block", "--requested-by", "agent:impl", "--recipient-role", "maintainer", "--kind", kind, "--question", kind+"?", "--apply", "--json")
		var v pose.ActionRequestView
		if code != 0 || json.Unmarshal([]byte(out), &v) != nil {
			t.Fatal(out)
		}
		args := []string{"action", "resolve", v.Request.ID, "--actor", "human:maintainer", "--request-digest", v.Request.RequestDigest, "--expected-revision", "1", "--idempotency-key", "k1", "--apply", "--answer"}
		if kind == pose.ActionInput {
			args = append(args, "private-value")
		} else {
			args = append(args, "done", "--evidence", "report.md")
		}
		if code, out = runPose(t, root, args...); code != 0 {
			t.Fatal(out)
		}
	}
	code, out := runPose(t, root, "state", "--attention", "--holder", "human:maintainer", "--kind", "actor-action", "--json")
	var r struct {
		Attention   pose.Attention
		Obligations []pose.Obligation
	}
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil || len(r.Attention.Steps) != 0 || len(r.Obligations) != 2 || strings.Contains(out, "private-value") {
		t.Fatal("expected completed requests with redacted input", code, len(r.Obligations))
	}
}
