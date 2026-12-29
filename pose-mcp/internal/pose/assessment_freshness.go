package pose

import (
	"os"
	"path/filepath"
	"strings"
)

// EngineVersion is the running engine's version, recorded in assessment
// bindings. The binary sets it from internal/version at startup (packages cli
// and mcpserver); this package does not import internal/version, so a copy of
// its production files compiles outside this module, as the Harne8 Harness
// vendors it (spec pose-engine-package-stays-mirrorable). An embedder that does
// not set it records "unknown" and reads every stored binding as another engine.
var EngineVersion = "unknown"

// AssessmentBinding is what a component assessment was computed from (spec
// pose-adaptive-assessment-freshness). An assessment is reused only while
// the component's committed content, the engine and the validation matrix
// are the same; age alone never decides.
type AssessmentBinding struct {
	ContentTree   string `json:"content_tree"`
	EngineVersion string `json:"engine_version"`
	MatrixDigest  string `json:"matrix_digest"`
}

// AssessmentFreshness is the reuse decision for one component.
type AssessmentFreshness struct {
	Component string            `json:"component"`
	Path      string            `json:"path"`
	State     string            `json:"state"`
	Reasons   []string          `json:"reasons,omitempty"`
	Current   AssessmentBinding `json:"current"`
}

// Assessment freshness states.
const (
	AssessmentFresh   = "fresh"
	AssessmentStale   = "stale"
	AssessmentMissing = "missing"
)

// CurrentAssessmentBinding computes the binding of a component path now. A
// path with uncommitted changes has no committed content to bind to, so it
// is never fresh.
func (s Store) CurrentAssessmentBinding(relPath string) (AssessmentBinding, bool) {
	clean := filepath.ToSlash(filepath.Clean(relPath))
	binding := AssessmentBinding{EngineVersion: EngineVersion, MatrixDigest: "absent"}
	if raw, err := s.fsys().ReadFile(InstancePath(s.Root, "indexes/validation-matrix.json")); err == nil {
		binding.MatrixDigest = digestBytes(raw)
	} else if err != nil && !os.IsNotExist(err) {
		markGovernanceReadUnknownForProject(s.fsys(), s.Root, s.FederatedProjectID, "assessments", "validation matrix could not be read: "+err.Error())
	}
	spec := "HEAD:" + clean
	if clean == "." {
		spec = "HEAD^{tree}"
	}
	producer := governanceProducerFromFiles(s.fsys(), "assessments")
	tree, err := captureGovernanceGit(s.fsys(), s.Root, producer, "rev-parse", spec)
	if err != nil {
		markGovernanceReadUnknownForProject(s.fsys(), s.Root, s.FederatedProjectID, producer, "component content tree could not be read from Git: "+err.Error())
		return binding, false
	}
	binding.ContentTree = strings.TrimSpace(string(tree))
	status, err := captureGovernanceGit(s.fsys(), s.Root, producer, "status", "--porcelain", "--untracked-files=normal", "--", clean)
	if err != nil || len(strings.TrimSpace(string(status))) > 0 {
		if err != nil {
			markGovernanceReadUnknownForProject(s.fsys(), s.Root, s.FederatedProjectID, producer, "component worktree status could not be read from Git: "+err.Error())
		}
		return binding, false
	}
	return binding, true
}

// ComponentAssessmentFreshness decides reuse for one component path.
func (s Store) ComponentAssessmentFreshness(relPath string) AssessmentFreshness {
	clean := filepath.ToSlash(filepath.Clean(relPath))
	out := AssessmentFreshness{Component: slugifyAssessmentPath(clean), Path: clean}
	current, committed := s.CurrentAssessmentBinding(clean)
	out.Current = current
	stored, err := s.LoadComponentState(out.Component)
	switch {
	case err != nil || stored == nil:
		out.State, out.Reasons = AssessmentMissing, []string{"no assessment recorded for this component"}
		return out
	case stored.Binding == nil:
		out.State, out.Reasons = AssessmentStale, []string{"the recorded assessment predates binding; its inputs are unknown"}
		return out
	}
	if !committed {
		out.Reasons = append(out.Reasons, "the component has uncommitted changes")
	}
	if stored.Binding.ContentTree != current.ContentTree {
		out.Reasons = append(out.Reasons, "component content changed ("+short(stored.Binding.ContentTree)+" → "+short(current.ContentTree)+")")
	}
	if stored.Binding.EngineVersion != current.EngineVersion {
		out.Reasons = append(out.Reasons, "engine changed ("+stored.Binding.EngineVersion+" → "+current.EngineVersion+")")
	}
	if stored.Binding.MatrixDigest != current.MatrixDigest {
		out.Reasons = append(out.Reasons, "validation matrix changed")
	}
	out.State = AssessmentFresh
	if len(out.Reasons) > 0 {
		out.State = AssessmentStale
	}
	return out
}

func short(value string) string {
	if len(value) > 12 {
		return value[:12]
	}
	return value
}

// assessmentObligations projects missing or stale assessments of the
// components that in-progress specs declare. They are advisory: an
// assessment informs work, it does not gate it.
func assessmentObligations(projectRoot string, sourceFS Files, freshnessOf func(string) AssessmentFreshness, project string, specs []Spec) []Obligation {
	seen := map[string]bool{}
	var out []Obligation
	for _, sp := range specs {
		if sp.Status != "in-progress" {
			continue
		}
		for _, component := range sp.Components {
			component = strings.TrimSpace(component)
			if component == "" || seen[component] {
				continue
			}
			seen[component] = true
			if info, err := sourceFS.Stat(filepath.Join(projectRoot, filepath.FromSlash(component))); err != nil || !info.IsDir() {
				continue
			}
			fresh := freshnessOf(component)
			if fresh.State == AssessmentFresh {
				continue
			}
			o := newObligation(project, "assessments", specNode(project, sp.Slug), "assessment-freshness", component)
			o.Category = ObligationEvidence
			o.ReasonCode = "assessment-" + fresh.State
			o.Condition = "`pose assess discover --if-stale --component " + component + "` records an assessment bound to the current content, engine and matrix"
			o.Effects = []ObligationEffect{{Phase: PhaseExecution, Mode: EffectAdvisory}}
			o.Waiting = WaitingExecution
			o.Message = component + " assessment is " + fresh.State + ": " + strings.Join(fresh.Reasons, "; ")
			out = append(out, o)
		}
	}
	return out
}
