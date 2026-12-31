package cli

// Structured validation results (spec pose-structured-validation-results):
// one canonical, versioned result model emitted as deterministic JSON with
// documented JUnit and SARIF projections. Text output stays authoritative
// for humans; machine formats are additive. Captured output is bounded and
// redacted; inherited environment values never enter the result.

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"encoding/json"
	"os"

	"path/filepath"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// validationResultSchema versions the JSON result contract.
const validationResultSchema = posemodel.DeliveryValidationResultSchema

type checkResult = valcap.CheckResult
type validationRunResult = valcap.RunResult
type runCounts = valcap.RunCounts

const redactedValue = valcap.RedactedValue

// --- Harness execution plan -------------------------------------------------
// Remote plans bind project, spec, check plan, input digests and an approval
// slot (spec pose-validation-runtime-guardrails R3). The CLI only authors the
// envelope; approval identity is stamped by the control plane (Conductor)
// with an expiring execution identity before the Harness may run it. The
// local boundary never executes isolation-required checks.

type executionPlan struct {
	SchemaVersion int           `json:"schema_version"`
	GeneratedAt   string        `json:"generated_at"`
	ProjectID     string        `json:"project_id"`
	Spec          string        `json:"spec,omitempty"`
	GitHead       string        `json:"git_head,omitempty"`
	MatrixSHA256  string        `json:"matrix_sha256"`
	Checks        []checkResult `json:"checks"` // isolation-required only
	Approval      planApproval  `json:"approval"`
}

type planApproval struct {
	Required bool   `json:"required"`
	Identity string `json:"identity,omitempty"` // expiring execution identity (ADR-007), stamped externally
	Expires  string `json:"expires,omitempty"`
}

func writeExecutionPlan(root, path string, plan executionPlan) error {
	payload, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	diagnostic := posemodel.ValidationOutput(payload, false)
	return diagnostic.ExportDiagnostic(root, path, payload)
}

func writeValidationJSON(root, path string, run validationRunResult) error {
	payload, err := marshalValidationJSON(run)
	if err != nil {
		return err
	}
	diagnostic := posemodel.ValidationOutput(payload, false)
	return diagnostic.ExportDiagnostic(root, path, payload)
}

func marshalValidationJSON(run validationRunResult) ([]byte, error) { return valcap.MarshalResult(run) }

// configuredDeliveryResultsPath identifies the project-local JSON artifact
// that downstream delivery and closeout gates consume. Other --json-out
// paths remain ordinary exports and keep their existing writer behavior.
func configuredDeliveryResultsPath(root string) string {
	policy, err := posemodel.LoadDeliveryPolicy(root)
	if err != nil || policy.ResultsPath == "" {
		return ""
	}
	return normalizeValidationOutputPath(policy.ResultsPath)
}

// Check both normalized spelling and existing filesystem aliases. Recheck
// after running the matrix because a producer may have changed either.
func aliasesDeliveryResult(root, output, canonical string) bool {
	if canonical == "" || output == "" {
		return false
	}
	if normalizeValidationOutputPath(output) == canonical {
		return true
	}
	result, err := os.Stat(filepath.Join(root, filepath.FromSlash(canonical)))
	if err != nil {
		return !os.IsNotExist(err)
	}
	export, err := os.Stat(filepath.Join(root, filepath.FromSlash(output)))
	if err != nil {
		return !os.IsNotExist(err)
	}
	return os.SameFile(export, result)
}

func normalizeValidationOutputPath(path string) string { return valcap.NormalizeOutputPath(path) }

// publishCanonicalValidationJSON rechecks the delivery policy after acquiring
// the root lease, then publishes the exact canonical result through B14. A
// changed path is refused before creating or replacing the result.
func publishCanonicalValidationJSON(root, relative, expectedPolicyPath string, run validationRunResult) error {
	return publishCanonicalValidationJSONIn(cliGovernedStore(root), relative, expectedPolicyPath, run)
}

func publishCanonicalValidationJSONIn(store posemodel.ProjectRead, relative, expectedPolicyPath string, run validationRunResult) error {
	return posemodel.WithGovernanceWriteGuardForProjects(store, "validate.publish-results", nil, posemodel.GuardedFiles(func(root string, files posemodel.Files) error {
		policy, err := posemodel.LoadDeliveryPolicyIn(files, root)
		if err != nil {
			return err
		}
		return valcap.PublishResult(root, relative, expectedPolicyPath, policy.ResultsPath, run, posemodel.OpenInstanceDir, beforeResultsPublished, func(dir *os.Root, target string, payload []byte) error {
			_, err := posemodel.ValidationOutput(payload, true).PromoteValidation(files, dir, target, payload)
			return err
		})
	}))
}

// beforeResultsPublished is a test seam between the results directory's
// check and the publication through it.
var beforeResultsPublished func(dir string)

func writeValidationJUnit(root, path string, run validationRunResult) error {
	payload, err := valcap.MarshalJUnit(run)
	if err != nil {
		return err
	}
	diagnostic := posemodel.ValidationOutput(payload, false)
	return diagnostic.ExportDiagnostic(root, path, payload)
}
func writeValidationSARIF(root, path string, run validationRunResult) error {
	payload, err := valcap.MarshalSARIF(run, Version)
	if err != nil {
		return err
	}
	diagnostic := posemodel.ValidationOutput(payload, false)
	return diagnostic.ExportDiagnostic(root, path, payload)
}
