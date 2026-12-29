package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	slashpath "path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var deliveryRefRE = regexp.MustCompile(`^(surface|contract|capability|infrastructure|governance):([a-z0-9][a-z0-9._-]*)$`)
var roadmapCriterionRE = regexp.MustCompile(`^\s*-\s*(C[0-9]+):\s*(.+?)\s*$`)
var criterionRefRE = regexp.MustCompile(`\b(surface|contract|capability|infrastructure|governance|check|evidence|manual-review):[^\s,;)\]]+`)

// ValidEvidenceClasses is the single vocabulary of evidence classes: what a
// registered check may emit, and therefore what a review profile may demand.
// `pose validate` refuses to register a check outside it, and a review profile
// that declares a class outside it fails to load.
var ValidEvidenceClasses = map[string]bool{
	"build": true, "unit": true, "integration": true, "e2e": true,
	"reachability": true, "a11y": true, "design-system": true,
	"contrast": true, "visual-regression": true,
	// Static analysis, type checking, dependency and contract verification used
	// to have no class of their own and were reported as `build`. A criterion
	// asking for security assurance could then be satisfied by a successful
	// compilation — the same indistinction the single vocabulary closed one
	// level up, still open one level down.
	"lint": true, "typecheck": true, "security-scan": true, "contract": true,
	// Structural delta is emitted by the sealed review subject producer, not
	// by a generic build. It remains a distinct class so structure is never
	// mistaken for compilation or test evidence.
	"structure": true,
	// A delegated smoke run's observation of a delivered surface, recorded by
	// the engine from the run's verified verdict (spec
	// pose-delegated-verdict-destinations R2).
	"smoke": true,
}

type DeliveryPolicy struct {
	SchemaVersion int               `json:"schema_version"`
	Enabled       bool              `json:"enabled"`
	AdoptedAt     string            `json:"adopted_at"`
	ResultsPath   string            `json:"results_path"`
	Roots         []DeliveryRoot    `json:"roots"`
	Severities    map[string]string `json:"severities"`
}

type DeliveryRoot struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Profile    string `json:"profile"`
	Entrypoint string `json:"entrypoint"`
}

type DeliveryProfile struct {
	Kind                    string   `json:"kind"`
	RequiredEvidenceClasses []string `json:"requiredEvidenceClasses"`
	AnyEvidenceClasses      []string `json:"anyEvidenceClasses,omitempty"`
}

type DeliveryTarget struct {
	Spec       string `json:"spec"`
	Ref        string `json:"ref"`
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Module     string `json:"module"`
	Profile    string `json:"profile"`
	Entrypoint string `json:"entrypoint"`
}

type DeliveryValidationResult struct {
	ID               string            `json:"id"`
	Module           string            `json:"module"`
	Check            string            `json:"check"`
	EvidenceClass    string            `json:"evidence_class"`
	Severity         string            `json:"severity,omitempty"`
	Outcome          string            `json:"outcome"`
	GitHead          string            `json:"git_head,omitempty"`
	GeneratedAt      string            `json:"generated_at,omitempty"`
	ProvenanceDigest string            `json:"provenance_digest,omitempty"`
	Report           string            `json:"report,omitempty"`
	ScopeProvenance  map[string]string `json:"scope_provenance,omitempty"`
	// MaterialProvenance binds the result to the material of each scope (ADR
	// validation-evidence-binds-to-validated-material).
	MaterialProvenance map[string]string `json:"material_provenance,omitempty"`
	// Target and TargetSpec name the one delivery target a result observed —
	// a delegated smoke run's — which it is evidence of and of no other
	// (spec pose-delegated-verdict-destinations R2; review round 1, B03).
	Target     string `json:"target,omitempty"`
	TargetSpec string `json:"target_spec,omitempty"`
}

// resultCoversTarget reports whether result may be evidence of target: a
// result that names a target covers that target of that spec only, and a
// smoke result always names one.
func resultCoversTarget(result DeliveryValidationResult, target DeliveryTarget) bool {
	if result.Target != "" || result.EvidenceClass == "smoke" {
		return result.Target == target.Ref && result.TargetSpec == target.Spec
	}
	return true
}

type RoadmapCriterion struct {
	ManualAssurance string   `json:"manual_assurance,omitempty"`
	Roadmap         string   `json:"roadmap"`
	ID              string   `json:"id"`
	Refs            []string `json:"refs"`
	Raw             string   `json:"raw"`
	Passed          bool     `json:"passed"`
	Reasons         []string `json:"reasons,omitempty"`
}

func LoadDeliveryPolicyIn(files Files, root string) (DeliveryPolicy, error) {
	path := InstancePath(root, "policy/delivery.json")
	raw, err := files.ReadFile(path)
	if os.IsNotExist(err) {
		return DeliveryPolicy{}, nil
	}
	if err != nil {
		return DeliveryPolicy{}, err
	}
	var policy DeliveryPolicy
	if err := json.Unmarshal(raw, &policy); err != nil || policy.SchemaVersion != DeliveryIntegritySchemaVersion {
		return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery policy")
	}
	if metadataRaw, readErr := files.ReadFile(InstancePath(root, "indexes/module-metadata.json")); readErr == nil {
		_, modules, decodeErr := DecodeModuleMetadataStrings(metadataRaw)
		if decodeErr != nil {
			modules = nil
		}
		for module, values := range modules {
			if values["deliveryRole"] == "" || values["entrypoints"] == "" {
				continue
			}
			entrypoint := strings.TrimSpace(strings.Split(values["entrypoints"], ",")[0])
			derived := DeliveryRoot{Path: module, Kind: "capability", Profile: "composed-capability", Entrypoint: entrypoint}
			if values["deliveryRole"] == "product-surface" {
				derived.Kind, derived.Profile = "surface", "cli-surface"
			}
			duplicate := false
			for _, existing := range policy.Roots {
				if existing.Path == derived.Path {
					duplicate = true
				}
			}
			if !duplicate {
				policy.Roots = append(policy.Roots, derived)
			}
		}
	}
	sort.Slice(policy.Roots, func(i, j int) bool { return policy.Roots[i].Path < policy.Roots[j].Path })
	if policy.ResultsPath != "" {
		// The policy names the results file in the layout-1 vocabulary; it is
		// read where the instance's layout keeps it.
		recorded := policy.ResultsPath
		policy.ResultsPath = ResolveInstanceRef(root, recorded)
		// A results file the engine moved later is followed through the
		// relocation journal, under its digest contract, like every other
		// sealed path (batch review round 3 of
		// pose-instance-relocation-journal, attestation-evidence-relocation).
		// The results file is rewritten by every validation, so the move is
		// followed without holding the file to the bytes it had when it moved
		// (batch round 14, results-refresh-breaks-policy-load).
		if moved, err := Evidence((Store{Root: root, FS: files})).ResolveRelocatedWritablePath(recorded); err == nil {
			// Validation publishes the results over whatever the path
			// names: a followed move must keep the file's name and stay in
			// the instance, so no journal entry can send that write to an
			// unrelated file (batch round 30, J12Output).
			// The name of the results directory is kept too: a move to a file
			// of the same name in another directory of the instance, such as
			// .pose/fixtures/, is not followed (batch round 31, J13Output).
			// The destination is authorized on its own, whole, not by the
			// names it shares with the source: only where the layout keeps
			// the results, or where the knowledge archive keeps them, is a
			// writable destination; a move to .pose/fixtures/results/, which
			// shares both names, is not followed (batch round 32, N1402).
			if moved != policy.ResultsPath && !resultsDestinationAuthorized(root, recorded, moved) {
				return DeliveryPolicy{}, fmt.Errorf("pose: the delivery results path %s was relocated to %s, which is not a results file of the instance; nothing is written there", recorded, moved)
			}
			policy.ResultsPath = moved
		} else if !errors.Is(err, fs.ErrNotExist) {
			return DeliveryPolicy{}, fmt.Errorf("pose: the delivery results path was relocated, and the move cannot be followed: %w", err)
		}
		if err := ValidateArtifactPathIn(files, root, policy.ResultsPath, true); err != nil {
			return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery results path: %w", err)
		}
		// The results the index reads as validation input are evidence,
		// never in the disposable cache (batch review F4).
		// Judged by where the path leads, not how it is spelled: the clean
		// path and the real one, links resolved, are both outside the cache;
		// in layout 2 the canonical results live in delivery/ (batch review
		// round 3 of pose-instance-cache-family, delivery-results-in-cache).
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(policy.ResultsPath)))
		cache := InstanceRel(root, "cache")
		if clean == cache || strings.HasPrefix(clean, cache+"/") || resolvesInto(root, clean, cache) {
			return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery results path: %s is in the instance cache, which holds nothing authoritative", policy.ResultsPath)
		}
		if InstanceLayoutVersion(root) >= 2 {
			family := slashpath.Dir(InstanceRel(root, "results"))
			if !strings.HasPrefix(clean, family+"/") || !withinDeliveryFamily(files, root, clean, family) {
				return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery results path: %s is outside the delivery family, where canonical results are kept", policy.ResultsPath)
			}
		}
	}
	for _, item := range policy.Roots {
		if err := ValidateArtifactPathIn(files, root, item.Path, true); err != nil {
			return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery root %q: %w", item.Path, err)
		}
		if _, _, err := ParseDeliveryRef(item.Kind + ":root"); err != nil || item.Profile == "" {
			return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery root kind/profile for %q", item.Path)
		}
		if err := ValidateArtifactPathIn(files, root, item.Entrypoint, false); err != nil {
			return DeliveryPolicy{}, fmt.Errorf("pose: invalid delivery entrypoint %q: %w", item.Entrypoint, err)
		}
	}
	return policy, nil
}

// LoadDeliveryPolicy reads and writes the filesystem directly; LoadDeliveryPolicyIn takes the
// operation's files.
func LoadDeliveryPolicy(root string) (DeliveryPolicy, error) {
	return LoadDeliveryPolicyIn(NativeFiles(), root)
}

func ParseDeliveryRef(value string) (kind, id string, err error) {
	m := deliveryRefRE.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return "", "", fmt.Errorf("invalid delivery ref %q", value)
	}
	return m[1], m[2], nil
}

func ParseDeliveryTargets(spec Spec) ([]DeliveryTarget, bool, error) {
	lines := strings.Split(strings.ReplaceAll(spec.Body, "\r\n", "\n"), "\n")
	inSection, found := false, false
	inFence := false
	targets := []DeliveryTarget{}
	seen := map[string]bool{}
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if line == "### Delivery targets" {
			inSection, found = true, true
			continue
		}
		if inSection && strings.HasPrefix(line, "##") {
			break
		}
		if !inSection || !strings.HasPrefix(line, "- ") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "- "))
		if len(fields) != 4 {
			return nil, found, fmt.Errorf("pose: spec %s has malformed delivery target %q", spec.Slug, line)
		}
		kind, id, err := ParseDeliveryRef(fields[0])
		if err != nil || seen[fields[0]] {
			return nil, found, fmt.Errorf("pose: spec %s has invalid or duplicate delivery ref %q", spec.Slug, fields[0])
		}
		values := map[string]string{}
		for _, field := range fields[1:] {
			key, value, ok := strings.Cut(field, ":")
			if !ok || value == "" || values[key] != "" {
				return nil, found, fmt.Errorf("pose: spec %s has malformed delivery field %q", spec.Slug, field)
			}
			values[key] = value
		}
		if values["module"] == "" || values["profile"] == "" || values["entrypoint"] == "" || len(values) != 3 {
			return nil, found, fmt.Errorf("pose: spec %s delivery target requires module, profile and entrypoint", spec.Slug)
		}
		seen[fields[0]] = true
		targets = append(targets, DeliveryTarget{Spec: spec.Slug, Ref: fields[0], Kind: kind, ID: id, Module: filepath.ToSlash(filepath.Clean(values["module"])), Profile: values["profile"], Entrypoint: filepath.ToSlash(filepath.Clean(values["entrypoint"]))})
	}
	declared := append([]string{}, spec.Delivers...)
	sort.Strings(declared)
	bodyRefs := make([]string, 0, len(targets))
	for _, target := range targets {
		bodyRefs = append(bodyRefs, target.Ref)
	}
	sort.Strings(bodyRefs)
	if strings.Join(declared, "\x00") != strings.Join(bodyRefs, "\x00") {
		return nil, found, fmt.Errorf("pose: spec %s delivers frontmatter and Delivery targets must contain the exact same refs", spec.Slug)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Ref < targets[j].Ref })
	return targets, found, nil
}

func ValidateDeliveryTargetsIn(files Files, root string, targets []DeliveryTarget, profiles map[string]DeliveryProfile) error {
	for _, target := range targets {
		// A target written in the layout-1 vocabulary resolves for the
		// instance's layout (spec pose-instance-path-resolver).
		target.Module, target.Entrypoint = ResolveInstanceRef(root, target.Module), ResolveInstanceRef(root, target.Entrypoint)
		if err := ValidateArtifactPathIn(files, root, target.Module, true); err != nil {
			return fmt.Errorf("%s module: %w", target.Ref, err)
		}
		if info, err := files.Stat(filepath.Join(root, filepath.FromSlash(target.Module))); err != nil || !info.IsDir() {
			return fmt.Errorf("%s module must resolve to an existing directory", target.Ref)
		}
		if err := ValidateArtifactPathIn(files, root, target.Entrypoint, false); err != nil {
			return fmt.Errorf("%s entrypoint: %w", target.Ref, err)
		}
		if info, err := files.Stat(filepath.Join(root, filepath.FromSlash(target.Entrypoint))); err != nil || info.IsDir() {
			return fmt.Errorf("%s entrypoint must resolve to an existing file", target.Ref)
		}
		profile, ok := profiles[target.Profile]
		if !ok || profile.Kind != target.Kind {
			return fmt.Errorf("%s uses unknown or incompatible profile %q", target.Ref, target.Profile)
		}
	}
	return nil
}

// ValidateDeliveryTargets reads and writes the filesystem directly; ValidateDeliveryTargetsIn takes the
// operation's files.
func ValidateDeliveryTargets(root string, targets []DeliveryTarget, profiles map[string]DeliveryProfile) error {
	return ValidateDeliveryTargetsIn(NativeFiles(), root, targets, profiles)
}

func ValidateDeliveryTrace(spec Spec, targets []DeliveryTarget, specStatuses map[string]string) []string {
	trace := ParseRequirementTrace(spec.Body)
	errors := []string{}
	for _, requirement := range trace.Requirements {
		if requirement.Entry == nil {
			continue
		}
		for _, ref := range requirement.Entry.Refs {
			if strings.HasPrefix(ref, "evidence:") {
				level := strings.TrimPrefix(ref, "evidence:")
				if !map[string]bool{"unit": true, "integration": true, "e2e": true, "manual": true}[level] {
					errors = append(errors, requirement.ID+": unknown evidence level "+level)
				}
			}
		}
	}
	for _, target := range targets {
		if target.Kind != "surface" {
			continue
		}
		delivered, deferred := false, false
		for _, requirement := range trace.Requirements {
			if requirement.Entry == nil || !containsDeliveryRef(requirement.Entry.Refs, target.Ref) {
				continue
			}
			if requirement.Entry.Disposition == "satisfied" && (containsDeliveryRef(requirement.Entry.Refs, "evidence:integration") || containsDeliveryRef(requirement.Entry.Refs, "evidence:e2e")) {
				delivered = true
			}
			if requirement.Entry.Disposition == "deferred-integration" {
				ref := strings.TrimSpace(requirement.Entry.Reason)
				if strings.HasPrefix(ref, "spec:") && specStatuses[strings.TrimPrefix(ref, "spec:")] != "" && specStatuses[strings.TrimPrefix(ref, "spec:")] != "done" {
					deferred = true
				} else {
					errors = append(errors, requirement.ID+": deferred-integration must reference an existing non-terminal spec")
				}
			}
		}
		if !delivered && !deferred {
			errors = append(errors, target.Ref+": surface requires a satisfied requirement with evidence:integration or evidence:e2e")
		}
	}
	sort.Strings(errors)
	return errors
}

func containsDeliveryRef(refs []string, wanted string) bool {
	for _, ref := range refs {
		if ref == wanted {
			return true
		}
	}
	return false
}

func deferredDeliveryTargets(specs []Spec) map[string]bool {
	statuses := map[string]string{}
	for _, spec := range specs {
		statuses[spec.Slug] = spec.Status
	}
	deferred := map[string]bool{}
	for _, spec := range specs {
		for _, requirement := range ParseRequirementTrace(spec.Body).Requirements {
			if requirement.Entry == nil || requirement.Entry.Disposition != "deferred-integration" {
				continue
			}
			owner := strings.TrimPrefix(strings.TrimSpace(requirement.Entry.Reason), "spec:")
			status, exists := statuses[owner]
			if !strings.HasPrefix(strings.TrimSpace(requirement.Entry.Reason), "spec:") || !exists || status == "done" {
				continue
			}
			for _, ref := range requirement.Entry.Refs {
				if deliveryRefRE.MatchString(ref) {
					deferred[spec.Slug+"\x00"+ref] = true
				}
			}
		}
	}
	return deferred
}

func ParseRoadmapCriteria(roadmap Roadmap) ([]RoadmapCriterion, []string) {
	criteria := []RoadmapCriterion{}
	errors := []string{}
	inSection, seen := false, false
	ids := map[string]bool{}
	fence := ""
	for _, raw := range strings.Split(roadmap.Body, "\n") {
		line := strings.TrimSpace(raw)
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "~~~") || strings.HasPrefix(line, "```") {
			fence = line[:3]
			continue
		}
		if strings.HasPrefix(line, "#") {
			title := strings.ToLower(strings.Join(strings.Fields(strings.Trim(line, "# ")), " "))
			if line == "## Cut criteria" {
				if seen {
					errors = append(errors, "duplicate Cut criteria section")
				}
				seen, inSection = true, true
			} else if strings.Contains(title, "cut criteria") || title == "release criteria" {
				errors = append(errors, "unrecognized cut heading, use ## Cut criteria: "+line)
			} else if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ") {
				inSection = false
			}
			continue
		}
		if !inSection || line == "" || strings.HasPrefix(line, "<!--") && strings.HasSuffix(line, "-->") {
			continue
		}
		m := roadmapCriterionRE.FindStringSubmatch(line)
		if m == nil || strings.ContainsAny(m[2], "`|;&$<>") {
			errors = append(errors, "malformed or executable cut criterion: "+line)
			continue
		}
		if ids[m[1]] {
			errors = append(errors, "duplicate criterion "+m[1])
			continue
		}
		ids[m[1]] = true
		refs := criterionRefRE.FindAllString(m[2], -1)
		if len(refs) == 0 {
			errors = append(errors, m[1]+": cut criterion requires a registered delivery, check or manual-review ref")
			continue
		}
		criteria = append(criteria, RoadmapCriterion{Roadmap: roadmap.Slug, ID: m[1], Refs: refs, Raw: m[2]})
	}
	if seen && len(criteria) == 0 && len(errors) == 0 {
		errors = append(errors, "empty Cut criteria section, omit it for no criteria")
	}
	return criteria, errors
}

func BuildDeliverySurface(graph DeliveryIntegrityGraph, specs []Spec, targets []DeliveryTarget, results []DeliveryValidationResult, roadmaps []Roadmap, profiles map[string]DeliveryProfile, policy DeliveryPolicy) DeliveryIntegrityGraph {
	graph.Deliveries = append([]DeliveryTarget{}, targets...)
	graph.ValidationResults = append([]DeliveryValidationResult{}, results...)
	sort.Slice(graph.Deliveries, func(i, j int) bool { return graph.Deliveries[i].Ref < graph.Deliveries[j].Ref })
	sort.Slice(graph.ValidationResults, func(i, j int) bool { return graph.ValidationResults[i].ID < graph.ValidationResults[j].ID })
	if graph.Paths == nil {
		graph.Paths = map[string][]string{}
	}
	claimsBySpec := map[string][]ArtifactClaim{}
	specCreatedAt := map[string]string{}
	specStatus := map[string]string{}
	setsBySpec := map[string][]ChangeSet{}
	observedBySpecPath := map[string]bool{}
	targetsBySpec := map[string][]DeliveryTarget{}
	targetByRef := map[string]DeliveryTarget{}
	deferredTargets := deferredDeliveryTargets(specs)
	for _, claim := range graph.Claims {
		claimsBySpec[claim.Spec] = append(claimsBySpec[claim.Spec], claim)
	}
	for _, spec := range specs {
		specCreatedAt[spec.Slug] = spec.CreatedAt
		specStatus[spec.Slug] = spec.Status
	}
	for _, set := range graph.ChangeSets {
		setsBySpec[set.Spec] = append(setsBySpec[set.Spec], set)
		for _, observed := range set.Paths {
			for _, path := range observedPaths(observed) {
				observedBySpecPath[set.Spec+"\x00"+path] = true
			}
		}
	}
	for _, result := range graph.ValidationResults {
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "validation-result:" + result.ID, Type: "validation-result", Attributes: map[string]string{"check": result.Check, "evidence_class": result.EvidenceClass, "outcome": result.Outcome}})
	}
	for _, target := range graph.Deliveries {
		targetsBySpec[target.Spec] = append(targetsBySpec[target.Spec], target)
		targetByRef[target.Ref] = target
		targetNode := "delivery:" + target.Ref
		entryNode := "entrypoint:" + target.Entrypoint
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: targetNode, Type: target.Kind, Attributes: map[string]string{"module": target.Module, "profile": target.Profile}})
		if deferredTargets[target.Spec+"\x00"+target.Ref] {
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + target.Spec, To: targetNode, Type: "defers"})
			graph.Paths[target.Ref] = []string{"spec:" + target.Spec, targetNode}
			continue
		}
		graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: entryNode, Type: "entrypoint", Attributes: map[string]string{"path": target.Entrypoint}})
		graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "spec:" + target.Spec, To: targetNode, Type: "delivers"})
		graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: targetNode, To: entryNode, Type: map[bool]string{true: "reaches", false: "composes"}[target.Kind == "surface"]})
		path := []string{"spec:" + target.Spec}
		provenanceLinks := 0
		for _, claim := range claimsBySpec[target.Spec] {
			if claim.Action == "none" {
				continue
			}
			artifact := claim.Path
			if claim.Action == "renamed" {
				artifact = claim.NewPath
			}
			if !observedBySpecPath[target.Spec+"\x00"+artifact] {
				continue
			}
			graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "artifact:" + artifact, To: targetNode, Type: "implemented-by"})
			path = append(path, "artifact:"+artifact)
			provenanceLinks++
		}
		if provenanceLinks == 0 {
			code := "unconnected-artifact"
			if target.Kind == "surface" {
				code = "surface-without-provenance"
			}
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding(code, deliverySeverity(policy, code), target.Spec, target.Ref, "", "delivery target has no structured artifact provenance", "declare and reconcile exact artifacts before asserting delivery"))
		}
		path = append(path, targetNode, entryNode)
		profile := profiles[target.Profile]
		classes := append([]string{}, profile.RequiredEvidenceClasses...)
		missing := []string{}
		// Classes whose only passing evidence came from a containing module.
		// Reported once per target below, rather than per result: the question
		// an operator acts on is whether this target's coverage rests on an
		// inference, not which of several results happened to be inferred.
		inferredOnly := []string{}
		for _, class := range classes {
			passed := false
			passedExactly := false
			staleCandidate := ""
			for _, result := range graph.ValidationResults {
				if result.EvidenceClass != class || !moduleMatchesTarget(result.Module, target.Module) || !resultCoversTarget(result, target) {
					continue
				}
				if result.Outcome == "pass" && result.Severity == "required" && deliveryEvidenceCurrent(result, target.Spec, specStatus[target.Spec], graph, setsBySpec[target.Spec]) {
					passed = true
					if !moduleCoverageIsInferred(result.Module, target.Module) {
						passedExactly = true
					}
					graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: targetNode, To: "validation-result:" + result.ID, Type: "validated-by"})
					graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: entryNode, To: "validation-result:" + result.ID, Type: "validated-by"})
					path = append(path, "validation-result:"+result.ID)
				} else if result.Outcome == "pass" && staleCandidate == "" {
					staleCandidate = result.ID
				}
			}
			if !passed && staleCandidate != "" {
				graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("stale-evidence", deliverySeverity(policy, "stale-evidence"), target.Spec, target.Ref, staleCandidate, "passed "+class+" evidence is bound to a different scoped provenance digest", "rerun the registered validation check for this delivery scope"))
			}
			if !passed {
				missing = append(missing, class)
			}
			if passed && !passedExactly {
				inferredOnly = append(inferredOnly, class)
			}
		}
		if len(inferredOnly) > 0 {
			sort.Strings(inferredOnly)
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding(
				"inferred-coverage", deliverySeverity(policy, "inferred-coverage"), target.Spec, target.Ref, "",
				"evidence for "+strings.Join(inferredOnly, ", ")+" comes only from a module containing "+target.Module+", so covering it is inferred rather than reported",
				"register a check for "+target.Module+", or accept that a run of the containing module is what this target is gated on"))
		}
		if len(profile.AnyEvidenceClasses) > 0 {
			any := false
			for _, class := range profile.AnyEvidenceClasses {
				for _, result := range graph.ValidationResults {
					if result.EvidenceClass != class || !moduleMatchesTarget(result.Module, target.Module) || !resultCoversTarget(result, target) {
						continue
					}
					if result.Outcome == "pass" && result.Severity == "required" && deliveryEvidenceCurrent(result, target.Spec, specStatus[target.Spec], graph, setsBySpec[target.Spec]) {
						any = true
					}
				}
			}
			if !any {
				missing = append(missing, "one-of:"+strings.Join(profile.AnyEvidenceClasses, "|"))
			}
		}
		if len(missing) > 0 {
			code := "unconsumed-capability"
			if target.Kind == "surface" {
				code = "surface-without-reachability"
			}
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding(code, deliverySeverity(policy, code), target.Spec, target.Ref, "", "required current evidence is missing: "+strings.Join(missing, ", "), "run registered checks with the required evidenceClass against the current provenance digest"))
		}
		graph.Paths[target.Ref] = canonicalDeliveryPath(uniqueDeliveryPath(path))
	}
	for _, setList := range setsBySpec {
		for _, set := range setList {
			for _, observed := range set.Paths {
				path := firstObservedDeliveryPath(observed)
				if root, ok := matchingDeliveryRoot(path, policy.Roots); ok && len(targetsBySpec[set.Spec]) == 0 {
					level := deliverySeverity(policy, "undeclared-delivery")
					if policy.AdoptedAt != "" && specCreatedAt[set.Spec] < policy.AdoptedAt {
						level = "warning"
					}
					graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("undeclared-delivery", level, set.Spec, path, set.ID, "changed delivery root "+root.Path+" has no delivery declaration", "declare a typed delivery target or narrow the attributed change set"))
				}
			}
		}
	}
	for _, roadmap := range roadmaps {
		criteria, parseErrors := ParseRoadmapCriteria(roadmap)
		for _, message := range parseErrors {
			level := deliverySeverity(policy, "roadmap-criterion")
			if policy.AdoptedAt != "" && roadmap.CreatedAt < policy.AdoptedAt {
				level = "warning"
			}
			graph.Findings = append(graph.Findings, NewDeliveryIntegrityFinding("roadmap-criterion", level, "", roadmap.Slug, "", message, "reference registered delivery refs, checks or confined manual-review reports"))
		}
		for i := range criteria {
			criterion := &criteria[i]
			criterion.Passed = true
			for _, ref := range criterion.Refs {
				switch {
				case deliveryRefRE.MatchString(ref):
					target, ok := targetByRef[ref]
					if !ok {
						criterion.Passed = false
						criterion.Reasons = append(criterion.Reasons, "unknown delivery ref "+ref)
					} else if deferredTargets[target.Spec+"\x00"+ref] {
						criterion.Passed = false
						criterion.Reasons = append(criterion.Reasons, "deferred delivery ref "+ref)
					} else {
						for _, f := range graph.Findings {
							if f.Spec == target.Spec && f.Path == ref && releaseProofGap(f.Code) {
								criterion.Passed = false
								criterion.Reasons = append(criterion.Reasons, ref+" "+f.Code)
							}
						}
					}
				case strings.HasPrefix(ref, "evidence:"):
					criterion.Passed = false
					criterion.Reasons = append(criterion.Reasons, "unsupported standalone evidence evaluator: "+ref)
				case strings.HasPrefix(ref, "check:"):
					name := strings.TrimPrefix(ref, "check:")
					found := false
					for _, result := range results {
						if result.Check == name && result.Outcome == "pass" && result.Severity == "required" && result.ProvenanceDigest != "" && result.ProvenanceDigest == graph.ProvenanceDigest {
							found = true
						}
					}
					if !found {
						criterion.Passed = false
						criterion.Reasons = append(criterion.Reasons, "check is missing, failing or stale: "+name)
					}
				case strings.HasPrefix(ref, "manual-review:"):
					criterion.ManualAssurance = "reference-only, approval not established"
					path := strings.TrimPrefix(ref, "manual-review:")
					if _, err := validateArtifactPathSyntax(path); err != nil {
						criterion.Passed = false
						criterion.Reasons = append(criterion.Reasons, "invalid manual review ref")
					}
				}
			}
			graph.Nodes = appendNode(graph.Nodes, DeliveryIntegrityNode{ID: "roadmap-criterion:" + roadmap.Slug + "/" + criterion.ID, Type: "roadmap-criterion", Attributes: map[string]string{"passed": fmt.Sprint(criterion.Passed)}})
			for _, ref := range criterion.Refs {
				graph.Edges = append(graph.Edges, DeliveryIntegrityEdge{From: "roadmap-criterion:" + roadmap.Slug + "/" + criterion.ID, To: criterionNodeRef(ref), Type: "gates"})
			}
		}
		graph.RoadmapCriteria = append(graph.RoadmapCriteria, criteria...)
	}
	finalizeExtendedDeliveryGraph(&graph)
	return graph
}

// ScopedDeliveryProvenanceDigest binds evidence only to the claims and change
// sets consumed by one spec. Adding an unrelated target or change set cannot
// invalidate historical evidence for this scope.
func ScopedDeliveryProvenanceDigest(graph DeliveryIntegrityGraph, spec string) string {
	claims := []ArtifactClaim{}
	sets := []ChangeSet{}
	for _, claim := range graph.Claims {
		if claim.Spec == spec {
			claims = append(claims, claim)
		}
	}
	for _, set := range graph.ChangeSets {
		if set.Spec == spec {
			sets = append(sets, set)
		}
	}
	sort.Slice(claims, func(i, j int) bool { return claimKey(claims[i]) < claimKey(claims[j]) })
	sort.Slice(sets, func(i, j int) bool { return sets[i].ID < sets[j].ID })
	raw, _ := json.Marshal(struct {
		Claims []ArtifactClaim `json:"claims"`
		Sets   []ChangeSet     `json:"change_sets"`
	}{claims, withoutMaterialDigest(sets)})
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func deliveryEvidenceCurrent(result DeliveryValidationResult, spec, status string, graph DeliveryIntegrityGraph, sets []ChangeSet) bool {
	if bound := result.MaterialProvenance[spec]; bound != "" {
		// A material binding governs: a mismatch is stale, never a fall-through
		// to the commit-bound rules below. Only a closed spec keeps its exemption.
		if bound == ScopedMaterialDigest(graph, spec) {
			return true
		}
		return status == "done" && result.GeneratedAt != ""
	}
	if scoped := result.ScopeProvenance[spec]; scoped != "" {
		if scoped == ScopedDeliveryProvenanceDigest(graph, spec) {
			return true
		}
		if status == "done" && result.GeneratedAt != "" {
			return true
		}
		return false
	}
	if result.ProvenanceDigest != "" && result.ProvenanceDigest == graph.ProvenanceDigest {
		return true
	}
	// Results emitted before scope_provenance existed were module-wide. Preserve
	// them only for already-closed historical specs: their immutable closeout
	// cannot retroactively acquire the new field, and unrelated later targets
	// must not invalidate them. Open/current scopes never receive this bridge.
	if status == "done" && result.ProvenanceDigest != "" && result.GeneratedAt != "" {
		return true
	}
	if result.GitHead == "" {
		return false
	}
	for _, set := range sets {
		if result.GitHead == set.Head || result.GitHead == set.ResolvedHead {
			return true
		}
		for _, commit := range set.Commits {
			if result.GitHead == commit {
				return true
			}
		}
	}
	return false
}

func finalizeExtendedDeliveryGraph(graph *DeliveryIntegrityGraph) {
	sort.Slice(graph.Nodes, func(i, j int) bool { return graph.Nodes[i].ID < graph.Nodes[j].ID })
	sort.Slice(graph.Edges, func(i, j int) bool { return edgeLess(graph.Edges[i], graph.Edges[j]) })
	graph.Edges = dedupeSortedEdges(graph.Edges)
	sort.Slice(graph.Findings, func(i, j int) bool { return graph.Findings[i].ID < graph.Findings[j].ID })
	sort.Slice(graph.Deliveries, func(i, j int) bool { return graph.Deliveries[i].Ref < graph.Deliveries[j].Ref })
	sort.Slice(graph.ValidationResults, func(i, j int) bool { return graph.ValidationResults[i].ID < graph.ValidationResults[j].ID })
	sort.Slice(graph.RoadmapCriteria, func(i, j int) bool {
		return graph.RoadmapCriteria[i].Roadmap+"\x00"+graph.RoadmapCriteria[i].ID < graph.RoadmapCriteria[j].Roadmap+"\x00"+graph.RoadmapCriteria[j].ID
	})
	copy := *graph
	copy.InputDigest = ""
	raw, _ := json.Marshal(copy)
	sum := sha256.Sum256(raw)
	graph.InputDigest = "sha256:" + hex.EncodeToString(sum[:])
}

func deliverySeverity(policy DeliveryPolicy, code string) string {
	if value := policy.Severities[code]; value != "" {
		return value
	}
	return "warning"
}

// moduleMatchesTarget reports whether a result registered for `module` answers
// for `target`.
//
// It is directional, and it did not used to be. A result from a module that
// contains the target answers for it: a module-wide run — `go test ./...`, `npm
// test` — really does exercise the subtree, and running checks once at the
// module root is how nearly every project is laid out.
//
// The reverse does not follow. A result from `site/api` covers part of `site`
// and was accepted as if it covered all of it, so a criterion about a component
// could be satisfied by evidence from one directory inside it while the rest
// went unchecked. That is the same shape as evidence from a sibling component,
// which is already refused (spec pose-evidence-scoped-to-component): real
// evidence, of the right class, silent about most of the thing it was asked
// about.
func moduleMatchesTarget(module, target string) bool {
	module = filepath.ToSlash(filepath.Clean(module))
	target = filepath.ToSlash(filepath.Clean(target))
	if module == target {
		return true
	}
	// The repository root answers for everything, and everything answers for a
	// target declared at the root: a single-module project is its own component,
	// and refusing that would break every repository that never split.
	if module == "." || module == "" || module == "root" || target == "." || target == "" || target == "root" {
		return true
	}
	return strings.HasPrefix(target, strings.TrimSuffix(module, "/")+"/")
}

// moduleCoverageIsInferred reports whether a result answers for a target only
// because the target sits inside the result's module — as opposed to naming the
// same module, or one of the two being the repository root.
//
// That match is an inference, and the one part of this rule POSE cannot check:
// a module-wide run usually does exercise its subtree, and a run configured to
// skip a directory inside it does not, and nothing in the result says which
// (spec pose-report-coverage-that-rests-on-inference).
func moduleCoverageIsInferred(module, target string) bool {
	module = filepath.ToSlash(filepath.Clean(module))
	target = filepath.ToSlash(filepath.Clean(target))
	if module == target {
		return false
	}
	if module == "." || module == "" || module == "root" || target == "." || target == "" || target == "root" {
		return false
	}
	return strings.HasPrefix(target, strings.TrimSuffix(module, "/")+"/")
}
func firstObservedDeliveryPath(path ObservedPath) string {
	if path.Action == "renamed" {
		return path.NewPath
	}
	return path.Path
}
func matchingDeliveryRoot(path string, roots []DeliveryRoot) (DeliveryRoot, bool) {
	for _, root := range roots {
		clean := strings.TrimSuffix(root.Path, "/")
		if path == clean || strings.HasPrefix(path, clean+"/") {
			return root, true
		}
	}
	return DeliveryRoot{}, false
}

// canonicalDeliveryPath lists the validation results at the end of a path in
// sorted order. They are a set, not a sequence; the index stores them as one, so
// the order they were found in is not something it can give back.
func canonicalDeliveryPath(path []string) []string {
	tail := len(path)
	for tail > 0 && strings.HasPrefix(path[tail-1], validationResultPrefix) {
		tail--
	}
	sort.Strings(path[tail:])
	return path
}

func uniqueDeliveryPath(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
func criterionNodeRef(ref string) string {
	if strings.HasPrefix(ref, "check:") {
		return "validation-check:" + strings.TrimPrefix(ref, "check:")
	}
	if strings.HasPrefix(ref, "manual-review:") {
		return "manual-review:" + strings.TrimPrefix(ref, "manual-review:")
	}
	if deliveryRefRE.MatchString(ref) {
		return "delivery:" + ref
	}
	return "evidence:" + ref
}

func (s DeliveryReader) GetSurfaceAssurance(ref, roadmap string) (DeliveryIntegrityGraph, error) {
	graph, err := s.GetDeliveryIntegrity("")
	if err != nil {
		return graph, err
	}
	if ref != "" {
		if _, _, err := ParseDeliveryRef(ref); err != nil {
			return graph, err
		}
		filtered := graph.Deliveries[:0]
		for _, target := range graph.Deliveries {
			if target.Ref == ref {
				filtered = append(filtered, target)
			}
		}
		graph.Deliveries = filtered
		paths := map[string][]string{ref: graph.Paths[ref]}
		graph.Paths = paths
	}
	if roadmap != "" {
		if ValidateSlug(roadmap) != nil {
			return graph, fmt.Errorf("pose: invalid roadmap slug %q", roadmap)
		}
		filtered := graph.RoadmapCriteria[:0]
		for _, criterion := range graph.RoadmapCriteria {
			if criterion.Roadmap == roadmap {
				filtered = append(filtered, criterion)
			}
		}
		graph.RoadmapCriteria = filtered
	}
	return graph, nil
}

// sortedEvidenceClasses lists the vocabulary for an error message, so a profile
// author is told what they may write rather than only what they may not.
func sortedEvidenceClasses() []string {
	classes := make([]string, 0, len(ValidEvidenceClasses))
	for class := range ValidEvidenceClasses {
		classes = append(classes, class)
	}
	sort.Strings(classes)
	return classes
}

// Check every existing prefix in the operation's view, including the
// parent of a report that validation has yet to create.
func withinDeliveryFamily(files Files, root, rel, family string) bool {
	base, err := files.EvalSymlinks(root)
	if err != nil {
		return false
	}
	boundary := filepath.Join(base, filepath.FromSlash(family))
	probe := boundary
	for _, part := range strings.Split(strings.TrimPrefix(rel, family), "/") {
		probe = filepath.Join(probe, part)
		if _, err := files.Lstat(probe); err != nil {
			return errors.Is(err, fs.ErrNotExist)
		}
		resolved, err := files.EvalSymlinks(probe)
		if err != nil {
			return false
		}
		tail, err := filepath.Rel(boundary, resolved)
		if err != nil || !filepath.IsLocal(tail) {
			return false
		}
	}
	return true
}

// resolvesInto reports whether rel, through the links of its nearest existing
// ancestor, leads into dir; both are project-relative.
func resolvesInto(root, rel, dir string) bool {
	realDir, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return false
	}
	probe := filepath.Join(root, filepath.FromSlash(rel))
	rest := ""
	for {
		if real, err := filepath.EvalSymlinks(probe); err == nil {
			target := filepath.Join(real, rest)
			r, err := filepath.Rel(realDir, target)
			return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return false
		}
		rest = filepath.Join(filepath.Base(probe), rest)
		probe = parent
	}
}

// UndeclaredDeliveryClaims lists the paths the spec's ### Artifacts claims
// inside a delivery root while the spec declares no delivery, the condition
// the seal refuses as undeclared-delivery, so lint can say it before the
// seal does (spec pose-engine-diagnoses-operating-pitfalls R2). Each entry
// is "<path> (delivery root <root>)".
func UndeclaredDeliveryClaims(spec Spec, policy DeliveryPolicy) []string {
	if !policy.Enabled || len(spec.Delivers) > 0 {
		return nil
	}
	// An empty `### Delivery targets` heading declares nothing: the seal
	// counts targets, not headings (batch round 30, N1).
	if targets, _, err := ParseDeliveryTargets(spec); err != nil || len(targets) > 0 {
		return nil
	}
	claims, _, err := ParseArtifactClaims(spec, ArtifactPolicy{})
	if err != nil {
		return nil
	}
	out := []string{}
	for _, claim := range claims {
		for _, p := range []string{claim.Path, claim.NewPath} {
			if p == "" {
				continue
			}
			if root, ok := matchingDeliveryRoot(p, policy.Roots); ok {
				out = append(out, p+" (delivery root "+root.Path+")")
			}
		}
	}
	return out
}

// resultsDestinationAuthorized reports whether moved is a place the engine
// itself keeps the results file recorded: the layout's own location, or the
// same path in the knowledge archive, in either layout's spelling (batch
// round 32, N1402).
func resultsDestinationAuthorized(root, recorded, moved string) bool {
	v1 := slashpath.Clean(filepath.ToSlash(recorded))
	v1Instance := slashpath.Dir(layoutDeclarationRel) + "/"
	if !strings.HasPrefix(v1, v1Instance) {
		return InstanceLayoutVersion(root) == LayoutVersion2 && rootReportName(v1) && moved == rootReportDestination(v1)
	}
	inner := strings.TrimPrefix(v1, v1Instance)
	current := slashpath.Clean(filepath.ToSlash(ResolveInstanceRef(root, v1)))
	instance := slashpath.Dir(filepath.ToSlash(InstanceRel(root, "project.json")))
	archive := slashpath.Clean(filepath.ToSlash(InstanceRel(root, "archive")))
	allowed := []string{v1, current, slashpath.Join(archive, inner)}
	if strings.HasPrefix(current, instance+"/") {
		allowed = append(allowed, slashpath.Join(archive, strings.TrimPrefix(current, instance+"/")))
	}
	moved = slashpath.Clean(filepath.ToSlash(moved))
	for _, a := range allowed {
		if moved == a {
			return true
		}
	}
	return false
}
