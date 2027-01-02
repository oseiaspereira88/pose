package specs

import (
	"strings"
	"testing"
)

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
				var catalog ResidualCatalog
				catalog.Add("work", "in-progress", "## 2. Requirements\n- R1: retry\n"+residualFence(subject, "nature="+nature+"\n"+fields))
				got := catalog.Describe(subject, "")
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

func TestResidualDimensionsFailClosed(t *testing.T) {
	const key = "spec:work#key"
	valid := residualFence(key, "nature=defect\nexpected=x\nobserved=y\nreproduction=test")
	for _, body := range []string{strings.TrimSuffix(valid, "```\n"), strings.Replace(valid, "nature=defect", "nature=defect\neffect=block", 1), valid + valid, strings.Replace(valid, "expected=x", "expected=x\nexpected=x", 1), residualFence(key, "nature=incomplete-commitment\nrequirement=spec:missing#R1\nportion=a"), "<!--\n" + valid + "\n-->", "~~~text\n" + valid + "~~~\n"} {
		var c ResidualCatalog
		c.Add("work", "in-progress", body)
		if d := c.Describe(key, ""); d.Nature != "unknown" || d.Limit == "" || d.Requirement != "" {
			t.Fatalf("%s: %+v", body, d)
		}
	}
}

func TestResidualDimensionsRequirementLimits(t *testing.T) {
	const subject = "spec:work#intent"
	decl := residualFence(subject, "nature=incomplete-commitment\nrequirement=spec:work#R1\nportion=retry\nrelease=next")
	for _, body := range []string{"- R1: retrying", "- R1: retry\n- R1: retry", "~~~\n- R1: retry\n~~~", "- R1: retry\n\n## 6. Validation\n### Requirement trace\n- R1 [satisfied] test:TestRetry"} {
		var c ResidualCatalog
		c.Add("work", "in-progress", "## 2. Requirements\n"+body+decl)
		if d := c.Describe(subject, ""); d.Requirement != "" || d.Release != "" || d.Nature != "unknown" {
			t.Fatal(body, d)
		}
	}
}

func residualFence(id, fields string) string {
	return "\n\n```pose-residual\nsubject=" + id + "\n" + fields + "\n```\n"
}
