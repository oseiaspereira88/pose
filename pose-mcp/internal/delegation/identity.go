package delegation

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

// Sources of an implementation identity.
const (
	ImplementationDetected = "detected"
	ImplementationDeclared = "declared"
)

// ImplementationUnknown stands for a vendor or a model nobody declared. It
// never establishes a difference (D2).
const ImplementationUnknown = "unknown"

// sessionVendorMarkers are the variables by which an agent host tells its
// children they run inside one of its sessions, and the variable among them
// that names the session.
var sessionVendorMarkers = []struct {
	vendor  string
	markers []string
	session []string
}{
	{"anthropic", []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SESSION_ID"}, []string{"CLAUDE_CODE_SESSION_ID"}},
	{"openai", []string{"CODEX_THREAD_ID", "CODEX_SESSION_ID", "CODEX_SANDBOX", "CODEX_CI"}, []string{"CODEX_THREAD_ID", "CODEX_SESSION_ID"}},
}

// ParseLead reads --lead <vendor>[/<model>].
func ParseLead(value string) (vendor, model string, err error) {
	vendor, model, _ = strings.Cut(strings.TrimSpace(value), "/")
	vendor, model = strings.ToLower(strings.TrimSpace(vendor)), strings.ToLower(strings.TrimSpace(model))
	if !runIdentityComponent.MatchString(vendor) || vendor == ImplementationUnknown || strings.Contains(vendor, "/") {
		return "", "", fmt.Errorf("pose: --lead takes <vendor>[/<model>], such as openai or anthropic/claude-opus-5-5")
	}
	if model != "" && (!runIdentityComponent.MatchString(model) || model == ImplementationUnknown || strings.Contains(model, "/")) {
		return "", "", fmt.Errorf("pose: --lead model %q is not a model name", model)
	}
	return vendor, model, nil
}

// SessionIdentity determines the identity of the session that runs the engine:
// declared with lead, or detected from getenv; the model comes from lead or
// from leadModels, and stays unknown otherwise. Markers of more than one vendor
// leave the vendor unknown rather than pick one, and say so in the warning.
func SessionIdentity(getenv func(string) string, lead string, leadModels map[string]string) (ReviewBundleImplementation, string, error) {
	id := ReviewBundleImplementation{Vendor: ImplementationUnknown, Model: ImplementationUnknown, Source: ImplementationDetected}
	warning := ""
	session := ""
	if lead != "" {
		vendor, model, err := ParseLead(lead)
		if err != nil {
			return id, "", err
		}
		id.Vendor, id.Source = vendor, ImplementationDeclared
		if model != "" {
			id.Model = model
		}
		for _, m := range sessionVendorMarkers {
			if m.vendor == vendor {
				session = firstSet(getenv, m.session)
			}
		}
	} else {
		vendors := []string{}
		for _, m := range sessionVendorMarkers {
			if firstSet(getenv, m.markers) != "" {
				vendors = append(vendors, m.vendor)
				session = firstSet(getenv, m.session)
			}
		}
		switch len(vendors) {
		case 1:
			id.Vendor = vendors[0]
		case 0:
			session = ""
		default:
			sort.Strings(vendors)
			session = ""
			warning = "the session carries the markers of " + strings.Join(vendors, " and ") + "; the implementation vendor is recorded as unknown (declare it with --lead)"
		}
	}
	if id.Model == ImplementationUnknown && id.Vendor != ImplementationUnknown {
		if model := strings.ToLower(strings.TrimSpace(leadModels[id.Vendor])); model != "" {
			id.Model = model
		}
	}
	if id.Vendor != ImplementationUnknown {
		id.Principal = "agent:" + id.Vendor + "/" + id.Model
	}
	if session != "" {
		id.ExecutionDigest = core.DigestBytes([]byte(session))
	}
	return id, warning, nil
}

func firstSet(getenv func(string) string, names []string) string {
	for _, name := range names {
		if value := strings.TrimSpace(getenv(name)); value != "" {
			return value
		}
	}
	return ""
}

// ValidateBundleImplementation checks a recorded identity's shape.
func ValidateBundleImplementation(id ReviewBundleImplementation) error {
	if id.Source != ImplementationDetected && id.Source != ImplementationDeclared {
		return fmt.Errorf("implementation source %q is not detected or declared", id.Source)
	}
	for _, v := range []string{id.Vendor, id.Model} {
		if !runIdentityComponent.MatchString(v) {
			return fmt.Errorf("implementation vendor or model %q is malformed", v)
		}
	}
	if id.Principal != "" && !ValidReviewPrincipal(id.Principal) {
		return fmt.Errorf("implementation principal %q is malformed", id.Principal)
	}
	if id.ExecutionDigest != "" && !ValidProofDigest(id.ExecutionDigest) {
		return fmt.Errorf("implementation execution digest is malformed")
	}
	if id.Replaces != "" && (!strings.HasPrefix(id.Replaces, "rvb-") || len(id.Replaces) != 20) {
		return fmt.Errorf("implementation replaces %q, which is not a bundle id", id.Replaces)
	}
	return nil
}

// DescribeImplementation renders an identity for disclosure, labelling a
// declared one as such (security of the spec).
func DescribeImplementation(id ReviewBundleImplementation) string {
	return id.Vendor + "/" + id.Model + " (" + id.Source + ")"
}

func ValidReviewPrincipal(value string) bool {
	return (strings.HasPrefix(value, "agent:") || strings.HasPrefix(value, "human:")) && len(value) > len("agent:") && !strings.ContainsAny(value, "\r\n")
}

// ModelIdentity is explicitly declared by the executor's protected policy.
// Signing authenticates that declaration, never an independent vendor receipt.
type ModelIdentity struct {
	Principal string `json:"principal"`
	Execution string `json:"execution,omitempty"`
	Vendor    string `json:"vendor"`
	Model     string `json:"model"`
}

type ReviewRunProvenancePolicy struct {
	Trust          string        `json:"trust"`
	Implementation ModelIdentity `json:"implementation"`
}

var runIdentityComponent = regexp.MustCompile(`^[a-z0-9][a-z0-9._:/@+\-]{0,255}$`)

func NormalizeModelIdentity(id ModelIdentity) (ModelIdentity, error) {
	id.Vendor = strings.ToLower(strings.TrimSpace(id.Vendor))
	id.Model = strings.ToLower(strings.TrimSpace(id.Model))
	if !ValidReviewPrincipal(id.Principal) || strings.TrimSpace(id.Principal) != id.Principal {
		return id, fmt.Errorf("provenance principal must be explicit")
	}
	for _, value := range []string{id.Vendor, id.Model} {
		if !runIdentityComponent.MatchString(value) || value == "unknown" || value == "unspecified" || value == "default" {
			return id, fmt.Errorf("provenance vendor/model baseline is unknown or malformed")
		}
	}
	if id.Execution != "" && (len(id.Execution) > 256 || strings.TrimSpace(id.Execution) != id.Execution || strings.ContainsAny(id.Execution, "\r\n\x00")) {
		return id, fmt.Errorf("invalid implementation execution")
	}
	return id, nil
}

func ValidateRunProvenancePolicy(policy ReviewersPolicy) error {
	if policy.Provenance == nil {
		return nil
	}
	if policy.Provenance.Trust != "executor-attested" {
		return fmt.Errorf("provenance requires explicit executor-attested trust")
	}
	// The implementation is read from here only for bundles sealed before
	// they recorded it (spec pose-delegation-routing R4); a policy for later
	// bundles may omit it, but one that declares it declares it whole.
	if policy.Provenance.Implementation != (ModelIdentity{}) {
		id, e := NormalizeModelIdentity(policy.Provenance.Implementation)
		if e != nil {
			return e
		}
		if id.Execution == "" {
			return fmt.Errorf("provenance needs implementation execution")
		}
	}
	for name, adapter := range policy.Adapters {
		reviewer, e := NormalizeModelIdentity(ModelIdentity{Principal: adapter.Executor, Vendor: adapter.Vendor, Model: adapter.Model})
		if e != nil || !strings.HasPrefix(reviewer.Principal, "agent:") {
			return fmt.Errorf("adapter %s needs an explicit agent executor and known vendor/model", name)
		}
	}
	return nil
}

func ValidProofDigest(value string) bool {
	return regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(value)
}
