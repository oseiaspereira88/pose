package pose

import (
	"encoding/json"
	"fmt"
	"sort"
)

// DeliveryValidationResultSchema is the schema of the structured result of `pose validate`.
const DeliveryValidationResultSchema = 1

// ParseDeliveryValidationRun reads the structured result of a validation run into the results
// the delivery index holds: one per check that declares an evidence class, with the run's head,
// time, provenance and scope provenance. relative is the path the results were read from. It is
// the one reading of that file: the index is built with it and checked against it.
func ParseDeliveryValidationRun(raw []byte, relative string) ([]DeliveryValidationResult, error) {
	return parseDeliveryValidationRun(raw, relative)
}

// ParseDeliveryValidationRunAt is ParseDeliveryValidationRun for the
// instance at root: a layout-2 instance names the report in the layout-1
// vocabulary the graph speaks, so a layout migration that moves the results
// file changes no binding and no result (spec pose-instance-layout-migrator,
// batch review F8); a layout-1 instance keeps the name it read, even a
// layout-2-shaped one (batch round 26, N9ReportIdentity).
func ParseDeliveryValidationRunAt(root string, raw []byte, relative string) ([]DeliveryValidationResult, error) {
	if InstanceLayoutVersion(root) >= 2 {
		relative = LayoutV1Path(relative)
	}
	return parseDeliveryValidationRun(raw, relative)
}

func parseDeliveryValidationRun(raw []byte, relative string) ([]DeliveryValidationResult, error) {
	var run struct {
		SchemaVersion      int               `json:"schema_version"`
		GeneratedAt        string            `json:"generated_at"`
		GitHead            string            `json:"git_head,omitempty"`
		ProvenanceDigest   string            `json:"provenance_digest,omitempty"`
		ScopeProvenance    map[string]string `json:"scope_provenance,omitempty"`
		MaterialProvenance map[string]string `json:"material_provenance,omitempty"`
		Checks             []struct {
			ID            string `json:"id"`
			Module        string `json:"module"`
			Name          string `json:"name"`
			Severity      string `json:"severity"`
			EvidenceClass string `json:"evidence_class,omitempty"`
			Outcome       string `json:"outcome"`
			// A carried check ran at its own head (spec
			// pose-validate-carries-unchanged-checks R7).
			CarriedFrom        string `json:"carried_from,omitempty"`
			CarriedGeneratedAt string `json:"carried_generated_at,omitempty"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(raw, &run); err != nil || run.SchemaVersion != DeliveryValidationResultSchema {
		return nil, fmt.Errorf("invalid structured validation result")
	}
	results := make([]DeliveryValidationResult, 0, len(run.Checks))
	for _, check := range run.Checks {
		if check.EvidenceClass == "" {
			continue
		}
		head, generated := run.GitHead, run.GeneratedAt
		if check.CarriedFrom != "" {
			head, generated = check.CarriedFrom, check.CarriedGeneratedAt
		}
		results = append(results, DeliveryValidationResult{ID: check.ID, Module: check.Module, Check: check.Name, EvidenceClass: check.EvidenceClass, Severity: check.Severity, Outcome: check.Outcome, GitHead: head, GeneratedAt: generated, ProvenanceDigest: run.ProvenanceDigest, ScopeProvenance: run.ScopeProvenance, MaterialProvenance: run.MaterialProvenance, Report: relative})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].ID < results[j].ID })
	return results, nil
}
