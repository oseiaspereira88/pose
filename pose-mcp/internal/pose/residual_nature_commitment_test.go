package pose

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func residualFence(id, fields string) string {
	return "\n\n```pose-residual\nsubject=" + id + "\n" + fields + "\n```\n"
}

func TestResidualDimensionsNature(t *testing.T) {
	for nature, fields := range map[string]string{
		"technical-debt":        "decision=cache\ncost=memory\ntrigger=load",
		"defect":                "expected=200\nobserved=500\nreproduction=TestRead",
		"incomplete-commitment": "requirement=spec:work#R1\nportion=retry",
		"evidence-gap":          "criterion=load\nmissing=trace",
		"adoption-operation":    "consumer=mobile\naction=install\nimplementer=@ops",
		"optional-improvement":  "value=speed\ntrigger=traffic",
	} {
		t.Run(nature, func(t *testing.T) {
			const subject = "spec:work#cache"
			for _, fields := range []string{"", fields} {
				var catalog residualCatalog
				catalog.add("work", "in-progress", "## 2. Requirements\n- R1: retry\n"+residualFence(subject, "nature="+nature+"\n"+fields))
				got := catalog.describe(subject, "")
				if fields == "" {
					if got.Nature != "unknown" || got.Limit == "" {
						t.Fatal(got)
					}
				} else if got.Nature != nature || got.Source != "spec:work" || len(got.Basis) == 0 {
					t.Fatal(got)
				}
			}
		})
	}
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

func TestResidualDimensionsFailClosed(t *testing.T) {
	const key = "spec:work#key"
	valid := residualFence(key, "nature=defect\nexpected=x\nobserved=y\nreproduction=test")
	for _, body := range []string{strings.TrimSuffix(valid, "```\n"), strings.Replace(valid, "nature=defect", "nature=defect\neffect=block", 1), valid + valid, strings.Replace(valid, "expected=x", "expected=x\nexpected=x", 1), residualFence(key, "nature=incomplete-commitment\nrequirement=spec:missing#R1\nportion=a"), "<!--\n" + valid + "\n-->", "~~~text\n" + valid + "~~~\n"} {
		var c residualCatalog
		c.add("work", "in-progress", body)
		if d := c.describe(key, ""); d.Nature != "unknown" || d.Limit == "" || d.Requirement != "" {
			t.Fatalf("%s: %+v", body, d)
		}
	}
}

func TestResidualDimensionsRequirementLimits(t *testing.T) {
	const subject = "spec:work#intent"
	decl := residualFence(subject, "nature=incomplete-commitment\nrequirement=spec:work#R1\nportion=retry\nrelease=next")
	for _, body := range []string{"- R1: retrying", "- R1: retry\n- R1: retry", "~~~\n- R1: retry\n~~~", "- R1: retry\n\n## 6. Validation\n### Requirement trace\n- R1 [satisfied] test:TestRetry"} {
		var c residualCatalog
		c.add("work", "in-progress", "## 2. Requirements\n"+body+decl)
		if d := c.describe(subject, ""); d.Requirement != "" || d.Release != "" || d.Nature != "unknown" {
			t.Fatal(body, d)
		}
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
