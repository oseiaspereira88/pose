package pose

import (
	specapi "github.com/harne8/pose-mcp/internal/specs"

	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The census opens files relative to the directory it has already checked.
// The second pass rehashes every observed public input. Retain only the
// authored texts needed by the existing catalogue and follow-up readers.
const (
	storageReadLimit   = 2 << 30
	storageRecordLimit = 16 << 20
)

type storageTexts struct {
	Files
	data map[string][]byte
}

func (t *storageTexts) ReadFile(name string) ([]byte, error) {
	raw, ok := t.data[filepath.Clean(name)]
	if !ok {
		return nil, os.ErrNotExist
	}
	return raw, nil
}

type storageSources struct {
	sealedFindings map[findingsBinding]bool
	resultEdges    map[resultLink]bool
	resultRoots    map[string]map[string]bool
	sealedResults  map[resultLink]bool
	attestations   map[string]ReviewBundleChild
	bundleScopes   map[string]string

	generation *IndexGenerationDescriptor
	children   []ReviewBundleChild

	root              string
	g                 *storageReferences
	texts             *storageTexts
	digests, policies map[string]string
	relocations       map[string]RelocationEntry
	runs              map[string]ReviewRun
	bundles           map[string]string
	used              [2]int64
	retained          int64
	buffer            []byte
}

func newStorageSources(root string, g *storageReferences) *storageSources {
	return &storageSources{
		root: root, g: g, buffer: make([]byte, 64<<10),
		texts:        &storageTexts{Files: NativeFiles(), data: map[string][]byte{}},
		attestations: map[string]ReviewBundleChild{}, bundleScopes: map[string]string{},
		digests: map[string]string{}, policies: map[string]string{}, relocations: map[string]RelocationEntry{},
		runs: map[string]ReviewRun{}, bundles: map[string]string{},
	}
}

func (s *storageSources) observe(dir *os.Root, rel, name string, info os.FileInfo, layout int, checking bool) {
	k, scope := storageArtifact(layout, rel)
	c := k.Custody()
	if c.Sensitivity == "private" {
		if !checking && c.Class == StorageUnknown {
			s.g.loss("", "unknown-producer")
		}
		return
	}
	pass := 0
	if checking {
		pass = 1
	}
	if info.Size() > storageReadLimit-s.used[pass] {
		s.g.loss("", "input-limit")
		return
	}
	s.used[pass] += info.Size()
	f, opened, _, err := OpenRegularIn(dir, name, info.Size())
	if err != nil || f == nil {
		s.g.loss("", "read-error")
		return
	}
	defer f.Close()
	if !os.SameFile(info, opened) {
		s.g.loss("", "inputs-changed")
		return
	}
	h := sha256.New()
	var raw bytes.Buffer
	var dest io.Writer = h
	structured := false
	if !checking {
		switch k.Type {
		case "releases":
			structured = name == "manifest.json"
		case "policy":
			structured = name == "storage-retention.json"
		case "transfers":
			structured = name == "plan.json"
		case "review-runs":
			structured = strings.HasSuffix(name, ".json")
		case "attestation", "generation.json", "spec-graph.json", "specs", "spec-amendments", "roadmaps", "actions", "relocations", "bundle", "review-bundles", "record.json", "review-triage", "starts", "adr":
			structured = true
		}
		if structured {
			if info.Size() > storageRecordLimit {
				s.g.loss("", "record-limit")
				structured = false
			} else {
				dest = io.MultiWriter(h, &raw)
			}
		}
	}
	n, err := io.CopyBuffer(dest, io.LimitReader(f, info.Size()+1), s.buffer)
	if err != nil || n != info.Size() {
		s.g.loss("", "inputs-changed")
		return
	}
	digest := fmt.Sprintf("sha256:%x", h.Sum(nil))
	if checking {
		if digest != s.digests[rel] {
			s.g.loss("", "inputs-changed")
		}
		return
	}
	s.digests[rel] = digest
	if k.Family == "governance" {
		s.policies[rel] = digest
	}
	if scope != "" && c.Class == StorageProbative {
		s.g.pin(scope, "bytes", "original-evidence")
	}
	if structured {
		s.consume(k.Type, scope, rel, raw.Bytes())
	}
}

func storageJSON(raw []byte, v any) bool {
	return rejectDuplicateJSONKeys(raw, false, true) == nil && json.Unmarshal(raw, v) == nil
}

func (s *storageSources) consume(kind, scope, rel string, raw []byte) {
	g := s.g
	switch kind {
	case "attestation":
		var att ReviewAttestation
		if !storageJSON(raw, &att) || att.AttestationID == "" || att.BundleID == "" || att.BundleDigest == "" {
			g.loss(scope, "attestation")
			return
		}
		if _, dup := s.attestations[att.AttestationID]; dup {
			g.loss(scope, "duplicate-attestation")
		}
		s.attestations[att.AttestationID] = ReviewBundleChild{Scope: scope, BundleID: att.BundleID, BundleDigest: att.BundleDigest}
	case "generation.json":
		var d IndexGenerationDescriptor
		if !storageJSON(raw, &d) || d.Validate() != nil {
			g.loss("", "invalid-generation")
			return
		}
		s.generation = &d
	case "spec-graph.json":
		var graph struct {
			Schema int                        `json:"schemaVersion"`
			Specs  map[string]json.RawMessage `json:"specs"`
		}
		if !storageJSON(raw, &graph) || graph.Schema != 1 || graph.Specs == nil {
			g.loss("", "invalid-spec-graph")
			return
		}
		for slug := range graph.Specs {
			s.target("spec:"+slug, "derived", "spec-index")
		}
	case "specs", "roadmaps":
		if int64(len(raw)) > catalogueInput-s.retained {
			g.loss("", "catalogue-limit")
			return
		}
		s.retained += int64(len(raw))
		s.texts.data[filepath.Join(s.root, filepath.FromSlash(rel))] = raw
	case "spec-amendments":
		events, err := parseAmendments(bytes.NewReader(raw))
		if err != nil || len(events) == 0 {
			g.loss(scope, "amendments")
		}
		g.pin(scope, "identity", "amendment")
	case "adr":
		fm, _ := SplitFrontmatter(string(raw))
		for _, ref := range parseInlineList(fm["specs"]) {
			s.target(ref, "identity", "adr")
		}
	case "starts":
		var start struct{ Spec string }
		if !storageJSON(raw, &start) || start.Spec == "" {
			g.loss("", "start")
			return
		}
		s.target(start.Spec, "bytes", "start")
	case "actions":
		if !strings.HasSuffix(rel, ".jsonl") {
			g.loss("", "action-format")
			return
		}
		events, err := parseActionJournal(raw)
		if err != nil || len(events) == 0 || events[0].Request == nil {
			g.loss("", "action-journal")
			return
		}
		request := events[0].Request
		if request.Project != g.project || request.RequestDigest != ActionRequestDigest(*request) {
			g.loss("", "action-binding")
		}
		for _, target := range request.Targets {
			s.target(target.Artifact, "bytes", "action")
		}
	case "transfers":
		var plan SpecTransferPlan
		if !storageJSON(raw, &plan) || validateTransferPlan(plan) != nil {
			g.loss("", "transfer-plan")
			return
		}
		g.pin(g.local(plan.Source), "bytes", "transfer")
		g.link(g.local(plan.Source), plan.Destination.String())
	case "relocations":
		var entry RelocationEntry
		if !storageJSON(raw, &entry) || validateRelocationEntry(entry) != nil {
			g.loss("", "relocation-journal")
			return
		}
		if _, dup := s.relocations[entry.From]; dup {
			g.loss("", "relocation-conflict")
			return
		}
		s.relocations[entry.From] = entry
	case "review-triage":
		var row struct{ Scope, Run, Schema string }
		if !storageJSON(raw, &row) || row.Schema != "pose.review.triage/v1" || row.Run == "" {
			g.loss("", "triage")
			return
		}
		s.target(row.Scope, "bytes", "triage")
	case "bundle", "review-bundles":
		var bundle ReviewBundle
		if !storageJSON(raw, &bundle) || bundle.BundleID == "" {
			g.loss(scope, "bundle")
			return
		}
		id := bundle.Payload.Scope.Ref
		digest, err := reviewBundlePayloadDigest(bundle.Payload)
		if err != nil || digest != bundle.BundleDigest || scope != "" && scope != id {
			g.loss(scope, "seal-binding")
		} else if bundle.SchemaVersion == 1 && bundle.State == "sealed" && legacySealID(bundle.BundleID, digest) {
			s.observeSealedFindings(id, bundle.Payload.ConsumedInputs)
			if s.sealedResults == nil {
				s.sealedResults = map[resultLink]bool{}
			}
			for _, ev := range bundle.Payload.Evidence {
				if derivedDesignEvidence(ev) {
					continue
				}
				if target := resultTarget(ev.Report, 1); target != "" {
					if len(s.sealedResults) >= storageMaxEdges {
						g.loss(scope, "result-edge-limit")
						break
					}
					s.sealedResults[resultLink{id, target}] = true
				}
			}
		}
		if _, dup := s.bundles[bundle.BundleID]; dup {
			g.loss(scope, "duplicate-bundle")
		}
		s.bundles[bundle.BundleID] = bundle.BundleDigest
		s.bundleScopes[bundle.BundleID] = id
		s.target(id, "bytes", "seal")
		for _, child := range bundle.Payload.Children {
			if len(s.children) >= storageMaxEdges {
				g.loss("", "edge-limit")
				break
			}
			s.children = append(s.children, child)
			g.link(id, child.Scope)
		}
		for _, ref := range bundle.Payload.Scope.DependsOn {
			g.link(id, ref)
		}
	case "review-runs", "record.json":
		var run ReviewRun
		if !storageJSON(raw, &run) || validateReviewRunRecord(run.RunID+".json", run) != nil || scope != "" && scope != run.Scope {
			g.loss(scope, "run-binding")
			return
		}
		if _, dup := s.runs[run.RunID]; dup {
			g.loss(scope, "duplicate-run")
		}
		// Retain no model output, notes or other private fields.
		s.runs[run.RunID] = ReviewRun{RunID: run.RunID, Scope: run.Scope, BundleID: run.BundleID, BundleDigest: run.BundleDigest, StartedAt: run.StartedAt, EndedAt: run.EndedAt, TranscriptPath: run.TranscriptPath, TranscriptDigest: run.TranscriptDigest}
		s.target(run.Scope, "bytes", "review-run")
	case "releases":
		var release struct {
			Specs   []string
			Version string
		}
		if !storageJSON(raw, &release) || release.Version == "" || release.Specs == nil {
			g.loss("", "release-manifest")
			return
		}
		for _, spec := range release.Specs {
			s.target(spec, "bytes", "release")
		}
	case "policy":
		if rel != InstanceRel(s.root, "policy/storage-retention.json") {
			g.loss("", "invalid-retention-policy")
			return
		}
		g.declared = true
		var policy struct {
			Version int      `json:"schema_version"`
			Holds   []string `json:"holds"`
			Readers []struct {
				Scope    string `json:"scope"`
				Requires string `json:"requires"`
			} `json:"readers"`
		}
		if rejectDuplicateJSONKeys(raw, false, true) != nil || strictJSONBytes(raw, &policy) != nil || policy.Version != 1 {
			g.loss("", "invalid-retention-policy")
			return
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || bytes.Equal(fields["holds"], []byte("null")) || bytes.Equal(fields["readers"], []byte("null")) {
			g.loss("", "invalid-retention-policy")
			return
		}
		for _, ref := range policy.Holds {
			s.target(ref, "hold", "explicit-hold")
		}
		for _, reader := range policy.Readers {
			if reader.Requires != "bytes" && reader.Requires != "identity" {
				g.loss("", "invalid-retention-policy")
				continue
			}
			s.target(reader.Scope, reader.Requires, "declared-reader")
		}
	}
}

func (s *storageSources) target(raw, kind, reason string) {
	ref, err := ParseArtifactRef(raw)
	if err != nil {
		s.g.loss("", "invalid-"+reason)
		return
	}
	s.g.pin(s.g.local(ref), kind, reason)
}

// Only structured claims on observed results or findings add protections. A matching
// name is not evidence that the current file still contains the released bytes.
func (s *storageSources) resultClaims(sp Spec, id string) {
	full, err := (specFileSource{s.root, s.texts}).detachedBodies().Read(sp, nil)
	if err != nil {
		s.g.loss(id, "result-claim-input")
		return
	}
	if !strings.Contains(full.Body, "/results/") && !strings.Contains(full.Body, "/investigations/") {
		return
	}
	claims, _, err := ParseArtifactClaims(*full, ArtifactPolicy{})
	if err != nil {
		s.g.loss(id, "result-claim-syntax")
		return
	}
	seenFindings := map[string]bool{}
	reason := "result-claim"
	historical := discoveryState(sp.Status) == "historical"
	if historical {
		reason = "historical-result-claim"
	}
	for _, claim := range claims {
		for _, candidate := range []string{claim.Path, claim.OldPath, claim.NewPath} {
			if name := findingsTarget(candidate, s.g.inventory.Layout); name != "" {
				s.pinFindingsClaim(id, name, historical, seenFindings)
				continue
			}
			original := resultTarget(candidate, s.g.inventory.Layout)
			if original == "" {
				continue
			}
			rel := s.resultDestination(original)
			if rel == "" || !s.resultRoot(id, rel) {
				continue
			}
			if rel != original {
				s.g.pin(id, "bytes", "relocated-result-claim")
			}
			s.g.pin(id, "bytes", reason)
			if s.g.pins[id][storagePin{"bytes", "release"}] > 0 {
				s.g.pin(id, "bytes", "release-result-claim")
			}
		}
	}
}

func (s *storageSources) finish() {
	g := s.g
	store := ProjectRead{Root: s.root, FS: s.texts}
	specs, err := Specs(store).List("", "")
	if err != nil {
		g.loss("", "spec-catalogue")
	}
	for _, sp := range specs {
		id := "spec:" + sp.Slug
		if g.scopes[id] != nil {
			g.loss(id, "duplicate-spec")
			continue
		}
		g.scopes[id] = &storageClock{status: sp.Status, closed: sp.CompletedAt}
		s.resultClaims(sp, id)
		switch discoveryState(sp.Status) {
		case "active":
			g.pin(id, "bytes", "active-work")
		case "historical":
			g.pin(id, "identity", "historical-spec")
		default:
			g.loss(id, "unknown-status")
		}
		for _, dep := range sp.DependsOn {
			g.link(id, dep)
		}
		remediations, err := ParseRemediationLinks(sp.Remediates)
		if err != nil {
			g.loss(id, "remediation")
		}
		for _, ref := range remediations {
			if strings.HasPrefix(ref.Ref, "finding:") {
				att, _, _ := strings.Cut(strings.TrimPrefix(ref.Ref, "finding:"), "/")
				if s.attestations[att].Scope == "" {
					g.loss(id, "finding")
					continue
				}
				g.link(id, s.attestations[att].Scope)
			} else {
				g.link(id, ref.Ref)
			}
		}
		if sp.Supersedes != "" {
			g.link(id, sp.Supersedes)
		}
	}
	read := ReadSpecFollowupsIn(s.texts, s.root)
	for _, lost := range read.Coverage.Losses {
		scope := ""
		if lost.Scope != "" {
			scope = "spec:" + lost.Scope
		}
		g.loss(scope, "followup-coverage")
	}
	for _, f := range read.Items {
		id := "spec:" + f.Spec
		if f.MetaErr != "" || f.DispositionErr != "" {
			g.loss(id, "invalid-followup")
		}
		if f.Unresolved() {
			g.pin(id, "bytes", "open-followup")
		}
		if f.Target != "" && (f.RawDisposition == "covered" || f.RawDisposition == "spawned" || f.RawDisposition == "duplicate") {
			g.link(id, f.Target)
		}
	}
	singleMember := map[string]string{}
	roadmaps := InstancePath(s.root, "roadmaps")
	for filename := range s.texts.data {
		if filepath.Dir(filename) != roadmaps || !strings.HasSuffix(filename, ".md") || strings.EqualFold(filepath.Base(filename), "README.md") {
			continue
		}
		rm, err := specapi.ReadRoadmap(s.texts, filename, strings.TrimSuffix(filepath.Base(filename), ".md"), false)
		if err != nil || ValidateSlug(rm.Slug) != nil {
			g.loss("", "roadmap")
			continue
		}
		id := "roadmap:" + rm.Slug
		if g.scopes[id] != nil {
			g.loss(id, "duplicate-roadmap")
			continue
		}
		g.scopes[id] = &storageClock{status: rm.Status}
		g.pin(id, "identity", "roadmap")
		for _, dep := range rm.DependsOn {
			g.link(id, dep)
		}
		for _, m := range rm.Milestones {
			mid := "milestone:" + rm.Slug + "/" + m.ID
			if ValidateSlug(m.ID) != nil || g.scopes[mid] != nil {
				g.loss(id, "milestone")
				continue
			}
			g.scopes[mid] = &storageClock{}
			// A one-member milestone may inherit that member’s approval.
			// Accept only its actual sole member with the sealed digest.
			if len(m.Specs) == 1 {
				ref, err := ParseArtifactRef(m.Specs[0])
				if err == nil && ref.Kind == "spec" {
					singleMember[mid] = g.local(ref)
				}
			}
			g.link(id, mid)
			for _, spec := range m.Specs {
				g.link(mid, spec)
			}
			for _, dep := range m.After {
				if !strings.Contains(dep, ":") {
					dep = "milestone:" + rm.Slug + "/" + dep
				}
				g.link(mid, dep)
			}
		}
	}
	for _, att := range s.attestations {
		if s.bundles[att.BundleID] != att.BundleDigest || s.bundleScopes[att.BundleID] != att.Scope {
			g.loss(att.Scope, "attestation-binding")
		}
	}
	for _, child := range s.children {
		bound := s.bundleScopes[child.BundleID]
		if child.BundleDigest == "" || s.bundles[child.BundleID] != child.BundleDigest || bound == "" || (bound != child.Scope && bound != singleMember[child.Scope]) {
			g.loss("", "child-seal-binding")
		}
	}
	if s.generation != nil {
		for _, file := range s.generation.Files {
			if s.digests[InstanceRel(s.root, "indexes/"+file.Name)] != file.SHA256 {
				g.loss("", "generation-binding")
			}
		}
	}
	for edge := range s.sealedResults {
		if rel := s.resultDestination(SpellInLayout(edge.to, g.inventory.Layout)); rel != "" {
			s.resultRoot(edge.from, rel)
			g.pin(edge.from, "bytes", "sealed-result")
		}
	}
	s.pinSealedFindings()
	s.pinResultDependencies()
	for _, entry := range s.relocations {
		dst := entry.To
		for n := 0; s.relocations[dst].From != ""; n++ {
			if n >= storageMaxDepth {
				g.loss("", "relocation-cycle")
				break
			}
			dst = s.relocations[dst].To
		}
		// A directory move binds a prefix. Its individual records retain
		// their own proof, including the keyed evidence read above.
		if entry.Kind != "" {
			continue
		}
		kind, scope := storageArtifact(g.inventory.Layout, dst)
		if entry.Operation == "layout-migration" && (kind.Family == "index" || kind.Family == "governance") && s.digests[dst] != "" {
			// Mutable projections and policy files legitimately change after
			// migration. The current generation is checked independently.
			continue
		}
		if s.digests[dst] != entry.Digest {
			g.loss(scope, "relocation-binding")
		}
		if scope != "" {
			g.pin(scope, "bytes", "relocation")
		}
	}
	for _, run := range s.runs {
		clock := g.scopes[run.Scope]
		if clock == nil {
			g.loss("", "unbound-run")
			continue
		}
		transcript := run.TranscriptPath
		if path.Base(transcript) != "transcript" && g.inventory.Layout == 2 {
			if keyed, err := keyedRunTranscriptRel(run.Scope, run.BundleID, run.RunID); err == nil {
				transcript = keyed
			}
		}
		start, _ := time.Parse(time.RFC3339Nano, run.StartedAt)
		ended, _ := time.Parse(time.RFC3339Nano, run.EndedAt)
		if ended.Before(start) || run.TranscriptDigest == "" || s.digests[transcript] != run.TranscriptDigest || run.BundleDigest == "" || s.bundles[run.BundleID] != run.BundleDigest || s.bundleScopes[run.BundleID] != run.Scope {
			g.loss(run.Scope, "log-binding")
			continue
		}
		clock.logs = append(clock.logs, ended.UTC())
	}
	for _, c := range g.scopes {
		sort.Slice(c.logs, func(i, j int) bool { return c.logs[i].Before(c.logs[j]) })
	}
}
