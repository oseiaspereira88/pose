package pose

// The identity of whoever produced a subject (spec pose-delegation-routing
// R1–R3, R10). A bundle records it when it is sealed, so a reviewer is compared
// with the implementation and not with whoever happened to start the run. The
// identity is a declaration of the sealing session — detected from the
// variables its agent host sets, or declared with --lead — never a vendor
// receipt, and it says which.

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"os"

	"strings"
)

// Independence a run achieved against the implementation (R8).
const (
	IndependenceDifferentVendor = "different-vendor"
	IndependenceDifferentModel  = "different-model"
	IndependenceSameModel       = "same-model"
)

// EnvironmentSessionIdentity is SessionIdentity over the process environment.
func EnvironmentSessionIdentity(lead string, leadModels map[string]string) (ReviewBundleImplementation, string, error) {
	return delegation.SessionIdentity(os.Getenv, lead, leadModels)
}

// normalizeIdentityPart reads a vendor or a model the way provenance does.
func normalizeIdentityPart(v string) string { return strings.ToLower(strings.TrimSpace(v)) }

// AchievedIndependence compares an agent with the implementation. An unknown
// vendor or model on either side establishes no difference (D2).
func AchievedIndependence(implVendor, implModel, vendor, model string) string {
	known := func(v string) bool { return v != "" && v != ImplementationUnknown }
	implVendor, implModel, vendor, model = normalizeIdentityPart(implVendor), normalizeIdentityPart(implModel), normalizeIdentityPart(vendor), normalizeIdentityPart(model)
	switch {
	case known(implVendor) && known(vendor) && implVendor != vendor:
		return IndependenceDifferentVendor
	case known(implModel) && known(model) && implModel != model:
		return IndependenceDifferentModel
	}
	return IndependenceSameModel
}
