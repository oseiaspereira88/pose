package cli

import (
	"bytes"
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"strings"
	"testing"
)

func TestResidualIdentityCLI(t *testing.T) {
	root := p01Fixture(t)
	writeCloseoutCLIFile(t, root, "service/go.mod", "module example.test/service\n")
	writeCloseoutCLIFile(t, root, "service/a.go", "package a\n// TODO first\n// TODO second\n")
	scan := func() pose.TechDebtReportState {
		var out, errs bytes.Buffer
		var r pose.TechDebtReportState
		if cmdAssess(root, []string{"tech-debt", "--no-persist", "--json"}, &out, &errs) != 0 || json.Unmarshal(out.Bytes(), &r) != nil || len(r.Items) != 2 {
			t.Fatal(errs.String(), out.String())
		}
		return r
	}
	id := scan().Items[0].ID
	writeCloseoutCLIFile(t, root, ".pose/specs/work/spec.md", "---\nslug: work\nstatus: in-progress\n---\n# Work\nservice/a.go\n### Debt commitments\n- covers: "+id+"\n## 7. Final Report\n### Follow-ups\n- [open] @id(one) first\n")
	r := scan()
	if r.SchemaVersion != 2 || r.Summary.CoveredCount != 1 || r.Items[0].CoverageRef != "spec:work" || len(r.Items[1].CandidateRefs) != 1 {
		t.Fatal(r)
	}
	raw, _ := json.Marshal(followupsJSON(t, root))
	if !strings.Contains(string(raw), "spec:work#one") {
		t.Fatal(string(raw))
	}
}
