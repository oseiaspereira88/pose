package cli

import (
	"bytes"
	"strings"
	"testing"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

const readyTraceSpec = `---
slug: fixture
status: in-progress
created_at: 2026-07-01
---

## 1. Intent
Content.
## 2. Requirements
- R1: behave.
## 3. Technical Plan
Content.
## 4. Tasks
- [ ] do
## 6. Validation
### Requirement trace
TRACE
## 7. Final Report
Pending.
`

// Spec pose-ready-check-refuses-duplicate-trace: the ready-check refuses a
// trace the closeout refuses, with the parser's own message, and accepts a
// clean one.
func TestReadyCheckRefusesWhatTheCloseoutRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		trace, want string
	}{
		{"- R1 [satisfied] check:test\n- R1 [satisfied] check:build", "R1: duplicate trace entry"},
		{"- R1 [satisfied] check:test\n- R9 [satisfied] check:test", "R9 is traced but not declared"},
		{"- R1 [done] check:test", "invalid trace disposition"},
		// Stripping comments twice would assemble one that hides the
		// duplicate; the closeout reads the raw document and sees it (batch
		// review B1).
		{"- R1 [satisfied] check:test\n<<!-- a -->!-- x\n- R1 [satisfied] check:build\n-->", "R1: duplicate trace entry"},
		{"- R1 [satisfied]", "R1"},
	} {
		body := strings.Replace(readyTraceSpec, "TRACE", tc.trace, 1)
		var out, errOut bytes.Buffer
		if code := lintOneSpec(writeTraceSpec(t, body), false, true, &out, &errOut); code == 0 || !strings.Contains(out.String()+errOut.String(), tc.want) {
			t.Fatalf("%q: code %d\n%s%s", tc.trace, code, out.String(), errOut.String())
		}
		// The closeout's own trace gate refuses the same document (batch
		// review B2).
		if blockers := posepkg.RequirementTraceCloseoutBlockers(body); len(blockers) == 0 {
			t.Fatalf("%q: readiness refused what the closeout accepts", tc.trace)
		}
	}
	clean := strings.Replace(readyTraceSpec, "TRACE", "- R1 [satisfied] check:test", 1)
	var out, errOut bytes.Buffer
	if code := lintOneSpec(writeTraceSpec(t, clean), false, true, &out, &errOut); code != 0 {
		t.Fatalf("a clean trace was refused: %s%s", out.String(), errOut.String())
	}
	if blockers := posepkg.RequirementTraceCloseoutBlockers(clean); len(blockers) != 0 {
		t.Fatalf("the closeout refuses the clean trace readiness accepts: %v", blockers)
	}
}
