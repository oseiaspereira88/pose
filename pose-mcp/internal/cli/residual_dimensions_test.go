package cli

import (
	"bytes"
	"encoding/json"
	"github.com/harne8/pose-mcp/internal/pose"
	"testing"
)

func TestResidualDimensionsCLI(t *testing.T) {
	t.Parallel()
	root := p01Fixture(t)
	writeCloseoutCLIFile(t, root, "service/go.mod", "module example.test/service\n")
	writeCloseoutCLIFile(t, root, "service/a.go", "package service\n// TODO first\n// TODO second\n")
	scan := func() pose.TechDebtReportState {
		t.Helper()
		var out, errOut bytes.Buffer
		var report pose.TechDebtReportState
		if cmdAssess(root, []string{"tech-debt", "--no-persist", "--json"}, &out, &errOut) != 0 || json.Unmarshal(out.Bytes(), &report) != nil || len(report.Items) != 2 {
			t.Fatal(out.String(), errOut.String())
		}
		return report
	}
	id := scan().Items[0].ID
	spec := "---\nslug: work\nstatus: in-progress\n---\n# Work\n### Debt commitments\n- covers: " + id + "\n\n```pose-residual\nsubject=" + id + "\nnature=optional-improvement\nvalue=speed\ntrigger=traffic\n```\n"
	writeCloseoutCLIFile(t, root, ".pose/specs/work/spec.md", spec)
	report := scan()
	if report.Summary.MarkerNatures["unknown"] != 1 || report.Summary.MarkerNatures["optional-improvement"] != 1 || report.Items[0].Dimensions.Source != "spec:work" || report.Items[1].Dimensions.Source != "" {
		t.Fatalf("%+v", report)
	}
}
