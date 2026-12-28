package delegation

import (
	"slices"
	"strings"
)

// Selection is the lifecycle filter or the recorded values of one attempt.
type Selection struct{ Agent, Access, Label, Lead string }

// Mismatch names the first conflicting flag, in CLI precedence order.
func (f Selection) Mismatch(a Selection) string {
	vendor, _, _ := strings.Cut(f.Lead, "/")
	switch {
	case f.Agent != "" && f.Agent != "auto" && f.Agent != a.Agent:
		return "--agent " + f.Agent
	case f.Access != "" && f.Access != a.Access:
		return "--access " + f.Access
	case f.Label != "" && f.Label != a.Label:
		return "--label " + f.Label
	case f.Lead != "" && f.Lead != a.Lead && vendor != a.Lead:
		return "--lead " + f.Lead
	}
	return ""
}

// Continuation holds only the fields needed to resolve a resume target.
type Continuation struct{ ID, Status, Resumes string }

// ResumeTarget gives explicit run references precedence. Replaying a completed
// continuation targets its interrupted predecessor to preserve idempotence.
func ResumeTarget(runs []string, ref string, latest *Continuation) (string, bool) {
	if slices.Contains(runs, ref) {
		return ref, true
	}
	if latest == nil {
		return "", false
	}
	if latest.Status == "interrupted" {
		return latest.ID, true
	}
	return latest.Resumes, latest.Resumes != ""
}
