package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

func TestABMProgressiveReviewInstallAndCLIPlan(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Main([]string{"install", root, "--skip-mcp"}, &out, &errOut); code != 0 {
		t.Fatalf("install code=%d err=%s", code, errOut.String())
	}
	policyPath := instPath(root, "policy/review.json")
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"engineering-judgment", "high-criticality-review"} {
		if _, err := os.Stat(filepath.Join(instPath(root, "review-profiles"), name+".json")); err != nil {
			t.Fatalf("profile not installed: %v", err)
		}
		if bytes.Contains(raw, []byte(name+"@1")) {
			t.Fatalf("install activated %s", name)
		}
	}
	// Adopt explicitly only in the isolated installed fixture.
	policy["overlay_profiles"] = []string{"engineering-judgment@1", "high-criticality-review@1"}
	// A fresh install dates the structural overlay it adopts; replacing the
	// overlay list drops it, so its date goes too (an orphaned date is refused).
	delete(policy, "overlay_adopted_at")
	policy["component_aware"] = true
	policy["schema_version"] = 2
	// Schema 2 cannot carry the closeout review pair a fresh install adopts.
	delete(policy, "milestone_review_required")
	delete(policy, "roadmap_review_required")
	policy["component_aware_adopted_at"] = "2026-09-19"
	raw, err = json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	writeIndexFixture(t, root, "repo-map.json", `{"packages":[{"name":"api","path":"api","language":"go","criticality":"critical","metadataStatus":{"source":"declared"}}]}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/progressive.md", "---\nslug: progressive\nstatus: in-progress\ncreated_at: 2026-09-19\ncomponents: api\ndelivers: governance:authority\n---\n# Spec\n\n### Delivery targets\n- governance:authority module:api profile:backend-go entrypoint:api/AGENTS.md\n")
	out.Reset()
	errOut.Reset()
	if code := cmdReviewPlan(root, []string{"spec:progressive", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("review-plan code=%d err=%s", code, errOut.String())
	}
	var plan posemodel.ReviewPlan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	expected, err := posemodel.ReviewPlans(posemodel.Store{Root: root}).ReviewPlan("spec:progressive")
	if err != nil {
		t.Fatal(err)
	}
	// Compare the wire contract: omitempty intentionally removes empty slices.
	wantJSON, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(plan)
	if err != nil || !bytes.Equal(gotJSON, wantJSON) {
		t.Fatalf("CLI diverged from Store JSON: err=%v", err)
	}
	if plan.Independence != "different-actor" {
		t.Fatalf("critical governance scope did not escalate: %+v", plan)
	}
	count := 0
	for _, criterion := range plan.Criteria {
		if criterion.ID == "solution-proportionality" {
			count++
			if criterion.Kind != "judgment" || len(criterion.Profiles) != 2 {
				t.Fatalf("lost explicit judgment or origins: %+v", criterion)
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected one proportionality judgment, got %d", count)
	}
}

// R8: one plan, one reading. The CLI must show the band and the declared
// forecast without --explain, so a reviewer who never asks for the long form
// still sees that an obligation came from scope nobody declared.
func TestABMProgressiveReviewCLIShowsBandAndDeclaredForecast(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Main([]string{"install", root, "--skip-mcp"}, &out, &errOut); code != 0 {
		t.Fatalf("install code=%d err=%s", code, errOut.String())
	}
	raw, err := os.ReadFile(instPath(root, "policy/review.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	policy["overlay_profiles"] = []string{"engineering-judgment@1", "high-criticality-review@1"}
	// A fresh install dates the structural overlay it adopts; replacing the
	// overlay list drops it, so its date goes too (an orphaned date is refused).
	delete(policy, "overlay_adopted_at")
	policy["component_aware"] = true
	policy["schema_version"] = 2
	// Schema 2 cannot carry the closeout review pair a fresh install adopts.
	delete(policy, "milestone_review_required")
	delete(policy, "roadmap_review_required")
	policy["component_aware_adopted_at"] = "2026-09-19"
	raw, err = json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	writeIndexFixture(t, root, "repo-map.json",
		`{"packages":[{"name":"api","path":"api","language":"go","criticality":"medium","metadataStatus":{"source":"declared"}},`+
			`{"name":"web","path":"web","language":"go","criticality":"critical","metadataStatus":{"source":"declared"}}]}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/progressive.md", "---\nslug: progressive\nstatus: in-progress\ncreated_at: 2026-09-19\ncomponents: api\ndelivers: contract:api\n---\n# Spec\n\n### Delivery targets\n- contract:api module:api profile:backend-go entrypoint:api/server.go\n")
	writeIndexFixture(t, root, "delivery-integrity.json", `{"reverse":{"web/handler.go":["progressive"]}}`)

	out.Reset()
	errOut.Reset()
	if code := cmdReviewPlan(root, []string{"spec:progressive"}, &out, &errOut); code != 0 {
		t.Fatalf("review-plan code=%d err=%s", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{
		"review_plan.band=critical",
		"projection.basis=declared-forecast band=elevated independence=same-actor-separate-execution scope_expanded=true",
		"observed_components:web",
		"raised_band:elevated -> critical",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("plain output hid %q:\n%s", want, text)
		}
	}
	out.Reset()
	if code := cmdReviewPlan(root, []string{"spec:progressive", "--explain"}, &out, &errOut); code != 0 {
		t.Fatalf("review-plan --explain code=%d err=%s", code, errOut.String())
	}
	explain := out.String()
	for _, want := range []string{
		"band.baseline=trigger:scope_kind=spec",
		"band.critical=trigger:delivery_kind=contract criticality=critical",
		"component.web=origin:observed",
		"component.api=origin:declared",
	} {
		if !strings.Contains(explain, want) {
			t.Fatalf("explain output hid %q:\n%s", want, explain)
		}
	}
}

// writeIndexFixture replaces one index the way the engine does once the indexes
// are published as a generation: through a new generation, so the descriptor still
// describes the set. A hand-written file next to a descriptor is not read while the
// generation's copy exists, so the fixture would silently not apply.
func writeIndexFixture(t *testing.T, root, name, content string) {
	t.Helper()
	_, err := posemodel.IndexWrites(posemodel.Store{Root: root}).ReplaceIndex(name, []byte(content))
	if errors.Is(err, posemodel.ErrIndexGenerationLegacy) {
		writeCloseoutCLIFile(t, root, ".pose/indexes/"+name, content)
		return
	}
	if err != nil {
		t.Fatalf("replacing %s: %v", name, err)
	}
}
