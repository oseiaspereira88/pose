package mcpserver

import (
	"github.com/harne8/pose-mcp/internal/pose"
	"testing"
)

func TestResidualIdentityMCP(t *testing.T) {
	r := &pose.TechDebtReportState{Complete: true, Items: []pose.TechDebtItem{{ID: "one", Coverage: "covered_by_spec"}, {ID: "two", Coverage: "uncovered", CandidateRefs: []string{"spec:work"}}}}
	if got := summarizeMCPUsage(r); got.FindingCount != 1 || got.Findings[0].ID != "two" {
		t.Fatal(got)
	}
	r.Items = r.Items[:1]
	if got := summarizeMCPUsage(r); got.Semantic != "pass" {
		t.Fatal(got)
	}
	r.Complete = false
	if got := summarizeMCPUsage(r); got.Semantic != "partial" {
		t.Fatal(got)
	}
}
