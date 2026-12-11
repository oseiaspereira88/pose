package pose

import (
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R2: a claim inside a
// delivery root of a spec that declares no delivery is named before the
// seal; a declaration, or a claim outside the roots, names nothing.
func TestClaimsInADeliveryRootWithoutADeclarationAreNamed(t *testing.T) {
	policy := DeliveryPolicy{Enabled: true, Roots: []DeliveryRoot{{Path: "app/"}}}
	body := "# Spec: s\n\n### Artifacts\n- modified: app/main.go\n- modified: docs/a.md\n- renamed: lib/x.go -> app/x.go\n"
	got := UndeclaredDeliveryClaims(Spec{Slug: "s", Body: body}, policy)
	if strings.Join(got, ";") != "app/main.go (delivery root app/);app/x.go (delivery root app/)" {
		t.Fatalf("named %v", got)
	}
	if got := UndeclaredDeliveryClaims(Spec{Slug: "s", Body: body, Delivers: []string{"capability:x"}}, policy); len(got) != 0 {
		t.Fatalf("a spec that delivers was named: %v", got)
	}
	declared := body + "\n### Delivery targets\n- capability:x module:app profile:composed-capability entrypoint:app/main.go\n"
	if got := UndeclaredDeliveryClaims(Spec{Slug: "s", Body: declared}, policy); len(got) != 0 {
		t.Fatalf("a spec with targets was named: %v", got)
	}
	if got := UndeclaredDeliveryClaims(Spec{Slug: "s", Body: body}, DeliveryPolicy{Roots: policy.Roots}); len(got) != 0 {
		t.Fatalf("a disabled policy named claims: %v", got)
	}
}
