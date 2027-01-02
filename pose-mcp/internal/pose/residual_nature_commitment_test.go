package pose

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func residualFence(id, fields string) string {
	return "\n\n```pose-residual\nsubject=" + id + "\n" + fields + "\n```\n"
}

func TestResidualDimensionsIdentityAndScope(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".pose/specs/2026-10-01-work.md")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	body := "---\nslug: work\nstatus: in-progress\n---\n## 2. Requirements\n- R1: retry\n" +
		residualFence("spec:old#key", "nature=incomplete-commitment\nrequirement=spec:work#R1\nportion=retry\nrelease=v2\nconsumer=mobile\nimplementer=@ops") +
		"## 7. Final Report\n### Follow-ups\n- [open] @id(cache) @from(spec:old#key) retry (owner:@triage crit:low review:2026-01-01)\n- [open] TODO panic (owner:@ops crit:high review:2020-01-01)\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	read := ReadSpecFollowups(root)
	if len(read.Items) != 2 {
		t.Fatal(read)
	}
	d := read.Items[0].Dimensions
	if d.Nature != "incomplete-commitment" || d.Requirement != "spec:work#R1" || d.Implementer != "@ops" || d.TriageOwner != "@triage" || d.Consumer != "mobile" || d.Release != "v2" || d.Subject != "spec:work#cache" {
		t.Fatal(d)
	}
	if u := read.Items[1].Dimensions; u.Nature != "unknown" || u.Requirement != "" || u.Implementer != "" {
		t.Fatal(u)
	}
	reader := Store{Root: root}
	obs, err := followupObligations(reader.Root, FilesOrNative(reader.FS), Followups(reader).ReadFollowupCandidates, "proj.test", nil, "", nil)
	if err != nil || len(obs) != 2 {
		t.Fatal(obs, err)
	}
	for _, o := range obs {
		if o.Restricts(PhaseExecution) {
			t.Fatal(o)
		}
	}
	// Simulate an authoritative producer supplying a phase restriction.
	obs[0].Effects = []ObligationEffect{{Phase: PhaseRelease, Mode: EffectBlock}}
	att := BuildAttention(ObligationReport{Obligations: obs}, "")
	if !slices.Contains(att.Blocking[PhaseRelease], obs[0].ID) || len(att.Residual) != 1 || len(att.Blocking[PhaseExecution]) != 0 {
		t.Fatal(att)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != body {
		t.Fatal(err, string(raw))
	}
}

func TestResidualDimensionsRouteKeepsCommitment(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose/specs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for slug, body := range map[string]string{
		"origin": "## 2. Requirements\n- R1: retry timeout" + residualFence("spec:origin#intent", "nature=incomplete-commitment\nrequirement=spec:origin#R1\nportion=retry") + "## 7. Final Report\n### Follow-ups\n- [spawned: target] @id(intent) retry\n",
		"target": "# Destination\n"} {
		if err := os.WriteFile(filepath.Join(dir, "2026-10-01-"+slug+".md"), []byte("---\nslug: "+slug+"\nstatus: in-progress\n---\n"+body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	reader := Store{Root: root}
	items, err := followupObligations(reader.Root, FilesOrNative(reader.FS), Followups(reader).ReadFollowupCandidates, "proj.test", nil, "", nil)
	if err != nil || len(items) != 1 || items[0].ReasonCode != "followup-routed-commitment" {
		t.Fatal(err, items)
	}
	att := BuildAttention(ObligationReport{Obligations: items}, "")
	if g := att.ResidualGroups; g.RoutedCommitments != 1 || g.OpenFollowups != 0 || g.RoutingCandidates != 0 || len(g.Intentions) != 1 || len(att.Blocking) != 0 {
		t.Fatal(att)
	}
}
