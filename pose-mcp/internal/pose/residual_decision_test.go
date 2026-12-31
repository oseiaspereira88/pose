package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type uncertainTriage struct{ Files }

func (u uncertainTriage) UnderlyingFiles() Files { return u.Files }
func (u uncertainTriage) Publish(path string, data []byte, mode os.FileMode, class string, expect PublishExpectation) error {
	if err := u.Files.Publish(path, data, mode, class, expect); err != nil {
		return err
	}
	return ErrPublishUnsynced
}

func TestResidualTriageDecision(t *testing.T) {
	s := actionFixture(t)
	const actor = "human:maintainer"
	key := newSSHTestKey(t, true)
	writeActionPolicy(t, s, keysPolicy("verified", map[string][]string{actor: {key.line("test")}}, nil))
	file := filepath.Join(s.Root, ".pose/specs/2026-10-04-storage.md")
	raw, _ := os.ReadFile(file)
	raw = append(raw, []byte("\n## 7. Final Report\n### Follow-ups\n- [open] @id(task) resolve later\n")...)
	os.WriteFile(file, raw, 0644)
	proof := filepath.Join(s.Root, "proof.md")
	os.WriteFile(proof, []byte("assessment"), 0644)
	dir := filepath.Join(s.Root, ".pose/results")
	os.MkdirAll(dir, 0755)
	os.WriteFile(filepath.Join(dir, "f05.json"), []byte(`{"schema_version":1,"baseline_commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","inventory":{"open":0},"triage":[]}`), 0644)
	now := time.Now().UTC().Truncate(time.Second)
	open := func(kind, previous, until string) string {
		p, err := TriageFor(s).PreviewResidualTriage("f05.json")
		if err != nil || !p.Complete || len(p.Current) != 1 {
			t.Fatal(p, err)
		}
		d := TriageDecision{1, "spec:storage#task", "f05.json", p.Digest, kind, "maintainer", "test", "scope", "check", until, previous}
		b, _ := json.Marshal(d)
		r := decisionRequest()
		r.Kind = ActionAcceptance
		r.Context = string(b)
		r.Options = []ActionOption{{"accept", "record intent"}, {"reject", "retain current intent"}}
		r.Recommend = ""
		r.Targets = []NodeRef{{Artifact: "self"}}
		r.Effects = []ObligationEffect{{Phase: PhaseExecution, Mode: EffectAdvisory}}
		r.Subject = &ActionSubject{Path: "proof.md"}
		v, err := ActionWrites(s).OpenActionRequest(r, now)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ActionWrites(s).ResolveActionRequest(signedAnswer(v, key, actor, "accept", "k1", sshSKUserPresent), now)
		if err != nil {
			t.Fatal(err)
		}
		return v.Request.ID
	}
	id := open("accept-risk", "", now.Add(time.Hour).Format(time.RFC3339))
	stale := open("defer", "", "")
	view, e := ActionHistoryFor(s).LoadActionRequest(id)
	if e != nil {
		t.Fatal(e)
	}
	view.Request.Options = view.Request.Options[:1]
	if _, e := triageReceipt(view); e == nil {
		t.Fatal("one-sided acceptance")
	}
	writeActionPolicy(t, s, keysPolicy("verified", map[string][]string{actor: {key.line("test")}}, map[string]any{"roles": map[string][]string{"maintainer": {"human:other"}}}))
	if _, e := TriageFor(s).TriageAction(id, actor, "k1", true, now); e == nil {
		t.Fatal("revoked membership")
	}
	writeActionPolicy(t, s, keysPolicy("verified", map[string][]string{actor: {key.line("test")}}, nil))
	if out, e := TriageFor(s).TriageAction(id, actor, "k1", false, now); e != nil || out.Status != "preview" || len(out.History) != 0 {
		t.Fatal(out, e)
	}
	os.WriteFile(file, []byte(strings.ReplaceAll(string(raw), "later", "soon")), 0644)
	if _, e := TriageFor(s).TriageAction(id, actor, "k1", true, now); e == nil {
		t.Fatal("accepted stale diff")
	}
	os.WriteFile(file, raw, 0644)
	if err := withGovernanceWriteGuard(s, "test", func(ProjectRead) error {
		if _, err := TriageFor(s).TriageAction(id, actor, "k1", true, now); err == nil {
			t.Fatal("concurrent application")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	faulty := s
	faulty.FS = uncertainTriage{FilesOrNative(s.FS)}
	if _, e := TriageFor(faulty).TriageAction(id, actor, "k1", true, now); !errors.Is(e, ErrPublishUnsynced) {
		t.Fatal(e)
	}
	os.WriteFile(proof, []byte("changed"), 0644)
	if out, e := TriageFor(s).TriageAction(id, actor, "k1", false, now); e != nil || out.Validity != "unknown" || out.Reconsider == "" {
		t.Fatal(out, e)
	}
	os.WriteFile(proof, []byte("assessment"), 0644)
	if out, e := TriageFor(s).TriageAction(id, actor, "k1", true, now.Add(time.Hour)); e != nil || out.Status != "recorded" || out.Reconsider == "" || len(out.History) != 1 {
		t.Fatal(out, e)
	}
	if _, e := TriageFor(s).TriageAction(stale, actor, "k1", true, now); e == nil {
		t.Fatal("accepted concurrent decision")
	}
	for i, kind := range []string{"renew", "revoke", "wont-do", "defer"} {
		id = open(kind, id, "")
		out, e := TriageFor(s).TriageAction(id, actor, "k1", true, now)
		if e != nil || len(out.History) != i+2 || kind == "renew" && out.Validity != "unknown" {
			t.Fatal(out, e)
		}
	}
	id = open("accept-risk", id, "")
	os.WriteFile(proof, []byte("changed"), 0644)
	if _, e := TriageFor(s).TriageAction(id, actor, "k1", true, now); e == nil {
		t.Fatal("accepted stale evidence")
	}
	if got, _ := os.ReadFile(file); string(got) != string(raw) {
		t.Fatal("changed source")
	}
}
