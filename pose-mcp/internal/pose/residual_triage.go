package pose

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// The historical inventory is supplied as data. Its editorial hypotheses
// are deliberately absent from the decision model.
type triageSnapshot struct {
	Version   int    `json:"schema_version"`
	Revision  string `json:"baseline_commit"`
	Inventory struct {
		Open int `json:"open"`
	} `json:"inventory"`
	Rows []TriageOrigin `json:"triage"`
}

type TriageOrigin struct {
	Number      int    `json:"snapshot_number"`
	Source      string `json:"source_ref"`
	Spec        string `json:"spec"`
	Status      string `json:"spec_status"`
	TrackedID   string `json:"tracked_id,omitempty"`
	Text        string `json:"text"`
	Disposition string `json:"raw_disposition"`
	Target      string `json:"target"`
	Owner       string `json:"owner"`
	Criticality string `json:"criticality"`
	Review      string `json:"review"`
}

type TriageDelta struct {
	Origin     TriageOrigin `json:"origin"`
	Match      string       `json:"match"`
	Occurrence string       `json:"occurrence_id,omitempty"`
	Changes    []string     `json:"changed_fields,omitempty"`
}

type TriageObservation struct {
	Effects []ObligationEffect `json:"followup_effects,omitempty"`
	ResidualIdentity
	Spec       string             `json:"spec"`
	Path       string             `json:"path"`
	Status     string             `json:"spec_status"`
	Text       string             `json:"text"`
	Target     string             `json:"target,omitempty"`
	Before     string             `json:"before"`
	After      string             `json:"after"`
	Dimensions ResidualDimensions `json:"dimensions"`
	Open       bool               `json:"open"`
	Reason     string             `json:"reason"`
	Trigger    string             `json:"reconsider_when"`
	Authority  string             `json:"authority"`
	Evidence   []string           `json:"evidence,omitempty"`
	Applicable bool               `json:"applicable"`
	Limits     []string           `json:"limits,omitempty"`
}

type TriagePreview struct {
	PolicyDigest  string              `json:"policy_digest,omitempty"`
	Version       int                 `json:"schema_version"`
	Snapshot      string              `json:"snapshot"`
	Baseline      string              `json:"baseline_commit"`
	CorpusDigest  string              `json:"corpus_digest"`
	Historical    []TriageDelta       `json:"historical"`
	Matches       map[string]int      `json:"matches"`
	Revision      string              `json:"current_revision,omitempty"`
	CurrentDigest string              `json:"current_digest"`
	Current       []TriageObservation `json:"current"`
	Open          int                 `json:"current_open"`
	Coverage      SourceCoverage      `json:"current_coverage"`
	Complete      bool                `json:"current_complete"`
	Limits        []string            `json:"limits"`
	Digest        string              `json:"preview_digest"`
}

var snapshotName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,159}\.json$`)
var snapshotRevision = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)

func readTriageSnapshot(raw []byte) (triageSnapshot, error) {
	var snap triageSnapshot
	if err := rejectDuplicateJSONKeys(raw, false, true); err != nil {
		return snap, fmt.Errorf("invalid or ambiguous snapshot JSON")
	}
	if err := json.Unmarshal(raw, &snap); err != nil || snap.Version != 1 || !snapshotRevision.MatchString(snap.Revision) || snap.Rows == nil || snap.Inventory.Open != len(snap.Rows) {
		return snap, fmt.Errorf("invalid triage snapshot header or inventory")
	}
	seen := map[int]bool{}
	for _, row := range snap.Rows {
		if row.Number < 1 || seen[row.Number] || ValidateSlug(row.Spec) != nil || row.Source != "spec:"+row.Spec || strings.TrimSpace(row.Text) == "" || !FollowupUnresolved(row.Disposition) {
			return snap, fmt.Errorf("invalid historical row %d", row.Number)
		}
		if row.TrackedID != "" && (!strings.HasPrefix(row.TrackedID, row.Source+"#") || !triageKey.MatchString(row.TrackedID)) {
			return snap, fmt.Errorf("invalid historical identity at row %d", row.Number)
		}
		seen[row.Number] = true
	}
	return snap, nil
}

var triageKey = regexp.MustCompile(`^spec:[a-z0-9][a-z0-9._-]*#[a-z0-9][a-z0-9-]{0,63}$`)

// PreviewResidualTriage reads only a single result from the selected instance.
// It has no write mode. A matching row never conveys approval.
func (s ResidualTriage) PreviewResidualTriage(name string) (TriagePreview, error) {
	var zero TriagePreview
	if !snapshotName.MatchString(name) {
		return zero, fmt.Errorf("expected a JSON result filename")
	}
	rel := InstanceRel(s.root, "results/"+name)
	full, err := ConfinedProjectPathIn(s.files, s.root, rel)
	if err != nil {
		return zero, fmt.Errorf("cannot resolve triage snapshot")
	}
	raw, err := readBoundedRegularIn(s.files, full, 8<<20)
	if err != nil {
		return zero, fmt.Errorf("cannot read bounded triage snapshot")
	}
	snap, err := readTriageSnapshot(raw)
	if err != nil {
		return zero, err
	}
	revision, _ := captureGovernanceGitBounded(s.files, s.root, "followups", 256, "rev-parse", "--verify", "HEAD")
	read := ReadSpecFollowupsIn(s.files, s.root)
	p := TriagePreview{
		Version: 1, Snapshot: rel, Baseline: snap.Revision,
		CorpusDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(raw)),
		Coverage:     read.Coverage, Complete: read.Coverage.Complete(), Matches: map[string]int{},
		Historical: []TriageDelta{}, Current: []TriageObservation{}, Limits: []string{
			"Historical rows describe the supplied result. The baseline is declared, not re-read from Git.",
			"Current inventory includes spec follow-ups only. Legacy text matches are candidates, never identity or proof of delivery.",
			"No authorization was evaluated. This preview cannot change obligations, dispositions or policy.",
		}}
	if snapshotRevision.Match(bytes.TrimSpace(revision)) {
		p.Revision = strings.TrimSpace(string(revision))
	} else {
		p.Limits = append(p.Limits, "current Git revision unavailable")
	}
	for _, f := range read.Items {
		path, err := filepath.Rel(s.root, f.Path)
		if err != nil || path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator)) {
			return zero, fmt.Errorf("invalid follow-up source")
		}
		p.Current = append(p.Current, observeTriage(f, filepath.ToSlash(path)))
		if f.Unresolved() {
			p.Open++
		}
	}
	p.CurrentDigest, err = digestJSON(struct {
		Items    []TriageObservation
		Coverage SourceCoverage
	}{p.Current, p.Coverage})
	if err != nil {
		return zero, err
	}
	p.reconcile(snap.Rows)
	if policy, e := LoadActionPolicyIn(s.files, s.root); e == nil {
		p.PolicyDigest, _ = digestJSON(policy)
	} else {
		p.Limits = append(p.Limits, "action policy unavailable")
	}
	p.Digest, err = digestJSON(p)
	return p, err
}

func observeTriage(f SpecFollowup, path string) TriageObservation {
	o := TriageObservation{
		Effects: f.residualEffects(), ResidualIdentity: f.ResidualIdentity,
		Spec: f.Spec, Path: path, Status: f.SpecStatus, Text: f.Text, Target: f.Target,
		Before: f.RawDisposition, After: f.RawDisposition, Dimensions: f.Dimensions, Open: f.Unresolved(),
		Authority: "not-evaluated", Reason: "preserve recorded disposition", Trigger: "new evidence or change in scope",
	}
	if o.Open {
		o.Reason = "no verified decision"
		o.Trigger = "verify evidence and authority for this intent"
	}
	if f.Review != "" && o.Open {
		o.Trigger += "; review on " + f.Review + " UTC"
	}
	if f.Route != nil {
		o.Evidence = append(o.Evidence, "destination "+f.Target+": "+f.Route.Reason)
		if f.Route.Candidate {
			o.Reason = "routing needs reconciliation"
			o.Trigger = "verify destination and adequacy for the original intent"
		}
	}
	if d := f.Dimensions; d.Requirement != "" {
		o.Evidence = append(o.Evidence, d.Requirement+" "+d.Portion)
		o.Trigger = "recheck the linked requirement and remaining scope"
	}
	for _, limit := range []string{f.IdentityLimit, f.MetaErr, f.DispositionErr, f.Dimensions.Limit} {
		if limit != "" {
			o.Limits = append(o.Limits, limit)
		}
	}
	return o
}

// Both directions must be unique. In particular, a historical duplicate
// cannot borrow another row's successor, even through a former key.
func (p *TriagePreview) reconcile(rows []TriageOrigin) {
	type local struct{ spec, text string }
	byText := map[local][]int{}
	byKey := map[string][]int{}
	for i, o := range p.Current {
		k := local{o.Spec, o.Text}
		byText[k] = append(byText[k], i)
		for _, key := range []string{o.TrackedID, o.Alias} {
			if key != "" {
				byKey[key] = append(byKey[key], i)
			}
		}
	}
	candidates := make([][]int, len(rows))
	claims := map[int]int{}
	for i, row := range rows {
		if row.TrackedID != "" {
			candidates[i] = byKey[row.TrackedID]
		} else {
			candidates[i] = byText[local{row.Spec, row.Text}]
		}
		if len(candidates[i]) == 1 {
			claims[candidates[i][0]]++
		}
	}
	for i, row := range rows {
		d := TriageDelta{Origin: row, Match: "ambiguous"}
		hits := candidates[i]
		switch {
		case len(hits) == 0:
			d.Match = "not-observed"
			if len(p.Coverage.LossesFor(row.Spec)) > 0 || row.TrackedID != "" && !p.Complete {
				d.Match = "unknown"
			}
		case len(hits) == 1 && claims[hits[0]] == 1:
			o := p.Current[hits[0]]
			d.Occurrence = o.OccurrenceID
			switch {
			case row.TrackedID == "":
				d.Match = "text-candidate"
			case row.TrackedID == o.TrackedID:
				d.Match = "tracked"
			default:
				d.Match = "alias"
			}
			for _, field := range [][3]string{
				{"spec", row.Spec, o.Spec}, {"spec_status", row.Status, o.Status}, {"text", row.Text, o.Text},
				{"disposition", row.Disposition, o.Before}, {"target", row.Target, o.Target},
				{"owner", row.Owner, o.Dimensions.TriageOwner}, {"criticality", row.Criticality, o.Dimensions.Criticality}, {"review", row.Review, o.Dimensions.Review},
			} {
				if field[1] != field[2] {
					d.Changes = append(d.Changes, field[0])
				}
			}
		}
		p.Historical = append(p.Historical, d)
		p.Matches[d.Match]++
	}
}
