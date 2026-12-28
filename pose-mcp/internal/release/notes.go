package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// A release version is a Semantic Versioning 2.0 version with a leading v and no build
// metadata: numeric prerelease identifiers carry no leading zero and none is empty.
var releaseVersionRE = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-((?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?$`)

type ReleaseFragment struct {
	Spec     string `json:"spec"`
	Category string `json:"category"`
	Breaking bool   `json:"breaking"`
	Refs     string `json:"refs,omitempty"`
	Body     string `json:"body"`
	Path     string `json:"path"`
	Digest   string `json:"digest"`
}

func ValidateReleaseVersion(version string) error {
	if !releaseVersionRE.MatchString(version) || filepath.Base(version) != version {
		return fmt.Errorf("invalid release version %q (expected vX.Y.Z)", version)
	}
	return nil
}
func ReleaseDigest(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

type Contract struct {
	ID, Summary, LegacyField string
	TopLevel                 bool
}

func RenderReleaseNotes(version string, fragments []ReleaseFragment, policy ChangelogPolicy, contracts []Contract, strictBefore string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# POSE %s\n\n", version)
	// A release that introduces a governance contract says so before it says
	// anything else, because adopting one costs something an operator cannot see
	// from the fragment list.
	//
	// What it costs depends on how the adoption is written, and the first draft
	// of this got it wrong in the direction that matters: it told every reader of
	// every future contract to upgrade in lockstep. A contract carried by a
	// top-level policy key does refuse older strict decoders. A contract recorded
	// as an id inside `contract_adoptions` does not — the map is a key those
	// engines already model, so the policy still loads and they simply do not
	// apply the contract. The registry knows which kind each one is.
	if len(contracts) > 0 {
		subject, pronoun := "a governance contract", "it"
		if len(contracts) > 1 {
			subject, pronoun = fmt.Sprintf("%d governance contracts", len(contracts)), "them"
		}
		b.WriteString("## Compatibility\n\n")
		fmt.Fprintf(&b, "This release introduces %s. An engine older than %s does not know %s, so it never applies %s: reviews it performs are judged by the rules it has.\n\n", subject, version, pronoun, pronoun)
		for _, contract := range contracts {
			fmt.Fprintf(&b, "- `%s` — %s\n", contract.ID, contract.Summary)
			if contract.TopLevel {
				fmt.Fprintf(&b, "  Adopting it writes `%s` at the top level of the review policy. Engines before %s refuse a policy carrying a key they do not model, so they stop reading this repository altogether until they are updated — every tool reading it has to move together.\n", contract.LegacyField, strictBefore)
			} else {
				fmt.Fprintf(&b, "  Adopting it records the id inside `contract_adoptions`, which older engines already model, so they keep reading the repository — they only stop enforcing this contract.\n")
			}
		}
		b.WriteString("\n")
	}
	for _, category := range policy.RenderOrder() {
		items := []ReleaseFragment{}
		for _, fragment := range fragments {
			if fragment.Category == category {
				items = append(items, fragment)
			}
		}
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "## %s\n\n", CategoryLabel(category))
		for _, fragment := range items {
			fmt.Fprintf(&b, "- %s (%s)\n", strings.ReplaceAll(fragment.Body, "\n", " "), fragment.Spec)
		}
		b.WriteString("\n")
	}
	return b.String()
}
func CompareReleasePrecedence(a, b string) int {
	ma, mb := releaseVersionRE.FindStringSubmatch(a), releaseVersionRE.FindStringSubmatch(b)
	switch {
	case ma == nil && mb == nil:
		return strings.Compare(a, b)
	case ma == nil:
		return 1
	case mb == nil:
		return -1
	}
	for i := 1; i <= 3; i++ {
		if c := CompareNumericString(ma[i], mb[i]); c != 0 {
			return c
		}
	}
	pa, pb := ma[4], mb[4]
	switch {
	case pa == "" && pb == "":
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	}
	ia, ib := strings.Split(pa, "."), strings.Split(pb, ".")
	for i := 0; i < len(ia) && i < len(ib); i++ {
		x, y := ia[i], ib[i]
		xn, yn := IsNumericIdentifier(x), IsNumericIdentifier(y)
		switch {
		case xn && yn:
			if c := CompareNumericString(x, y); c != 0 {
				return c
			}
		case xn:
			return -1
		case yn:
			return 1
		default:
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(ia) < len(ib):
		return -1
	case len(ia) > len(ib):
		return 1
	}
	return 0
}
func IsNumericIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
func CompareNumericString(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}
