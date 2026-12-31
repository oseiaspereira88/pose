package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
)

type ArtifactPolicy struct {
	SchemaVersion int               `json:"schema_version"`
	Enabled       bool              `json:"enabled"`
	AdoptedAt     string            `json:"adopted_at,omitempty"`
	GovernedRoots []string          `json:"governed_roots"`
	Exclusions    []string          `json:"exclusions,omitempty"`
	NoneReasons   []string          `json:"none_reasons,omitempty"`
	Severities    map[string]string `json:"severities,omitempty"`
	// HistoryBaseline is the commit up to which history is not judged for
	// attribution, and HistoryBaselineApproval the answered action request
	// that let it move forward (ADR history-attribution-baseline).
	HistoryBaseline         string `json:"history_baseline,omitempty"`
	HistoryBaselineApproval string `json:"history_baseline_approval,omitempty"`
	// LayoutVersion is the instance's declared layout, set by the loader and
	// never written: the graph maps layout-2 paths back only for a layout-2
	// instance (batch round 23, Resolver6Identity).
	LayoutVersion int `json:"-"`
}

type ArtifactClaim struct {
	Spec    string `json:"spec"`
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type ObservedPath struct {
	Action  string `json:"action"`
	Path    string `json:"path,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
}

type DeliveryIntegrityFinding struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Spec        string `json:"spec,omitempty"`
	Path        string `json:"path,omitempty"`
	ChangeSet   string `json:"change_set,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation"`
}

type DeliveryIntegrityNode struct {
	ID         string            `json:"id"`
	Type       string            `json:"type"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type DeliveryIntegrityEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

var datePrefixRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-`)

func NormalizeSpecPath(p string) string {
	const specPrefix = core.InstanceDirectory + "/specs/"
	p = filepath.ToSlash(filepath.Clean(p))
	if !strings.HasPrefix(p, specPrefix) {
		return p
	}
	rel := strings.TrimPrefix(p, specPrefix)
	if strings.HasSuffix(rel, "/spec.md") {
		slug := strings.TrimSuffix(rel, "/spec.md")
		slug = datePrefixRE.ReplaceAllString(slug, "")
		return specPrefix + slug
	}
	if strings.HasSuffix(rel, ".md") && !strings.Contains(rel, "/") {
		slug := strings.TrimSuffix(rel, ".md")
		slug = datePrefixRE.ReplaceAllString(slug, "")
		return specPrefix + slug
	}
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = datePrefixRE.ReplaceAllString(part, "")
	}
	return specPrefix + strings.Join(parts, "/")
}
func ClaimKey(c ArtifactClaim) string { return c.Spec + "\x00" + ClaimKeyNoSpec(c) }
func ClaimKeyNoSpec(c ArtifactClaim) string {
	if c.Action == "renamed" {
		return c.Action + "\x00" + NormalizeSpecPath(c.OldPath) + "\x00" + NormalizeSpecPath(c.NewPath)
	}
	return c.Action + "\x00" + NormalizeSpecPath(c.Path)
}
func ObservedKey(p ObservedPath) string {
	if p.Action == "renamed" {
		return p.Action + "\x00" + NormalizeSpecPath(p.OldPath) + "\x00" + NormalizeSpecPath(p.NewPath)
	}
	return p.Action + "\x00" + NormalizeSpecPath(p.Path)
}
func ObservedPaths(p ObservedPath) []string {
	if p.Action == "renamed" {
		return []string{p.OldPath, p.NewPath}
	}
	return []string{p.Path}
}
func FirstObservedPath(p ObservedPath) string {
	if p.Action == "renamed" {
		return p.NewPath
	}
	return p.Path
}
func ClaimMatchesObserved(claims []ArtifactClaim, observed ObservedPath) bool {
	for _, claim := range claims {
		if ClaimKeyNoSpec(claim) == ObservedKey(observed) {
			return true
		}
		if claim.Action == "created" && observed.Action == "modified" && NormalizeSpecPath(claim.Path) == NormalizeSpecPath(observed.Path) {
			return true
		}
	}
	return false
}
func AppendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
func AppendNode(nodes []DeliveryIntegrityNode, node DeliveryIntegrityNode) []DeliveryIntegrityNode {
	for _, existing := range nodes {
		if existing.ID == node.ID {
			return nodes
		}
	}
	return append(nodes, node)
}
func Severity(policy ArtifactPolicy, code string) string {
	if value := policy.Severities[code]; value != "" {
		return value
	}
	return "warning"
}
func NewDeliveryIntegrityFinding(code, severity, spec, path, set, message, remediation string) DeliveryIntegrityFinding {
	sum := sha256.Sum256([]byte(code + "\x00" + spec + "\x00" + path + "\x00" + set))
	return DeliveryIntegrityFinding{ID: "dif-" + hex.EncodeToString(sum[:6]), Code: code, Severity: severity, Spec: spec, Path: path, ChangeSet: set, Message: message, Remediation: remediation}
}
func GovernedPath(path string, policy ArtifactPolicy) bool {
	path = filepath.ToSlash(filepath.Clean(path))
	for _, exclusion := range policy.Exclusions {
		exclusion = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(exclusion)), "/")
		if path == exclusion || strings.HasPrefix(path, exclusion+"/") {
			return false
		}
	}
	if len(policy.GovernedRoots) == 0 {
		return false
	}
	for _, root := range policy.GovernedRoots {
		root = strings.TrimSuffix(filepath.ToSlash(filepath.Clean(root)), "/")
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}
func SelectPath(reverse map[string][]string, findings []DeliveryIntegrityFinding, path string) (map[string][]string, []DeliveryIntegrityFinding) {
	wanted := filepath.ToSlash(filepath.Clean(path))
	reverse = map[string][]string{wanted: reverse[wanted]}
	// Allocates rather than filtering through the backing array: the graph
	// may come from the parse cache, and writing through it would narrow
	// every later caller's findings to this one path.
	filtered := []DeliveryIntegrityFinding{}
	for _, finding := range findings {
		if finding.Path == wanted {
			filtered = append(filtered, finding)
		}
	}
	findings = filtered
	return reverse, filtered
}
