package pose

import "strings"

// ReviewAssurance discloses what a review record proves about who reviewed
// and how separate that reviewer was (spec pose-review-assurance-disclosure).
//
// Three separation readings are kept apart because they answer different
// questions. Required is what the plan demands. Declared is what the record's
// own identity strings say, which under `declared` assurance anyone can type.
// Verified is what an authorized issuer's signed claim, bound to this bundle,
// established. None of them is cognitive independence: the engine can observe
// principals, executions and credentials, never whether a second reviewer
// thought independently, so that field is a constant and exists to be read.
type ReviewAssurance struct {
	RunReference          *ReviewRunReference     `json:"run_reference,omitempty"`
	Run                   *ReviewRunAssurance     `json:"run,omitempty"`
	Temporal              *ReviewTrustTime        `json:"temporal,omitempty"`
	Reuse                 []ReviewReuseDisclosure `json:"reuse,omitempty"`
	IdentityAssurance     string                  `json:"identity_assurance"`
	Reviewer              string                  `json:"reviewer,omitempty"`
	ReviewerIdentity      string                  `json:"reviewer_identity"`
	ReviewerRole          string                  `json:"reviewer_role"`
	SeparationRequired    string                  `json:"separation_required"`
	SeparationDeclared    string                  `json:"separation_declared"`
	SeparationVerified    string                  `json:"separation_verified"`
	VerifiedClaim         *ReviewAssuranceClaim   `json:"verified_claim,omitempty"`
	CognitiveIndependence string                  `json:"cognitive_independence"`
	Limitations           []string                `json:"limitations"`
	// Attribution separates who prepared, concluded, confirmed and applied
	// the record (spec pose-review-attribution-roles).
	Attribution *ReviewAttributionDisclosure `json:"attribution,omitempty"`
}

// ReviewAssuranceClaim is the part of a verified authority claim the
// disclosure names: who, in which role, which two executions, which issuer,
// for which project.
type ReviewAssuranceClaim struct {
	Principal               string `json:"principal"`
	Role                    string `json:"role"`
	ReviewExecution         string `json:"review_execution"`
	ImplementationPrincipal string `json:"implementation_principal,omitempty"`
	ImplementationExecution string `json:"implementation_execution,omitempty"`
	Issuer                  string `json:"issuer"`
	Audience                string `json:"audience"`
	BundleDigest            string `json:"bundle_digest"`
}

const (
	reviewAssuranceNotVerified   = "not-verified"
	reviewAssuranceNotRequired   = "not-required"
	reviewCognitiveNotObservable = "not-observable"

	// Limitation codes. They are stable identifiers; renders explain them.
	ReviewLimitationIdentityDeclared   = "identity-is-the-string-the-reviewer-wrote"
	ReviewLimitationSeparationDeclared = "separation-is-declared-not-authenticated"
	ReviewLimitationClaimNotVerified   = "verified-assurance-required-but-claim-not-verified"
	ReviewLimitationIssuerTruthfulness = "issuer-truthfulness-is-the-issuers-authority"
	ReviewLimitationCognitive          = "cognitive-independence-is-not-observable"
	ReviewLimitationNoRecord           = "no-review-record"
)

func reviewDeclaredRole(reviewer string) string {
	switch {
	case strings.HasPrefix(reviewer, "human:"):
		return "human"
	case strings.HasPrefix(reviewer, "agent:"):
		return "agent"
	}
	return "unknown"
}

// reviewDeclaredSeparation is the prefix reading the declared path performs,
// named as a declaration.
func reviewDeclaredSeparation(reviewer string) string {
	switch {
	case reviewer == "":
		return "none"
	case strings.HasPrefix(reviewer, "human:"):
		return "declared-human"
	case strings.HasPrefix(reviewer, "agent:independent-"):
		return "declared-independent-agent"
	case strings.HasPrefix(reviewer, "agent:"):
		return "declared-agent"
	}
	return "malformed"
}

func reviewVerifiedSeparation(independence string) string {
	switch independence {
	case "same-actor-separate-execution":
		return "execution"
	case "different-actor":
		return "actor-and-execution"
	case "mandatory-human":
		return "human-actor-and-execution"
	case "":
		return reviewAssuranceNotRequired
	}
	return independence
}

// DescribeReviewAssurance discloses a bundle attestation. att may be nil when
// the bundle has no attestation yet; the disclosure then states what will be
// required and that nothing was verified.
func (r AssuranceReader) DescribeReviewAssurance(bundle ReviewBundle, att *ReviewAttestation) ReviewAssurance {
	assurance, records := r.open()
	out := assurance.describeReviewAssurance(bundle, att)
	if att != nil {
		supplements, _ := records.ListReviewAttributionSupplements(att.AttestationID)
		attribution := DescribeReviewAttribution(*att, out, supplements)
		out.Attribution = &attribution
	}
	return out
}

func (s reviewAssuranceReader) describeReviewAssurance(bundle ReviewBundle, att *ReviewAttestation) (out ReviewAssurance) {
	authority := s.authority
	defer func() { out.Limitations = uniqueStable(append(out.Limitations, bundle.Payload.Plan.Limitations...)) }()
	out = ReviewAssurance{
		IdentityAssurance:     bundle.Payload.SealedGates().IdentityAssurance,
		SeparationRequired:    firstNonempty(bundle.Payload.Plan.Independence, "none"),
		SeparationVerified:    reviewAssuranceNotVerified,
		ReviewerIdentity:      reviewAssuranceNotVerified,
		ReviewerRole:          "unknown",
		SeparationDeclared:    "none",
		CognitiveIndependence: reviewCognitiveNotObservable,
	}
	if att == nil {
		out.Limitations = []string{ReviewLimitationNoRecord, ReviewLimitationCognitive}
		return out
	}
	temporal := authority.reviewAuthorityTime(*att)
	out.Temporal = &temporal
	out.Reuse = s.reuse(bundle, *att)
	out.Reviewer = att.Reviewer
	out.SeparationDeclared = reviewDeclaredSeparation(att.Reviewer)
	out.ReviewerRole = reviewDeclaredRole(att.Reviewer)
	if att.Run != nil {
		ref := *att.Run
		out.RunReference = &ref
		if blockers := authority.runBackedReviewBlockers(bundle, *att); len(blockers) > 0 {
			out.ReviewerIdentity = reviewAssuranceNotVerified
			out.Limitations = []string{ReviewLimitationClaimNotVerified, ReviewLimitationCognitive}
			return out
		}
		proof, err := s.authority.verifyRunReviewReference(bundle, *att)
		if err != nil {
			out.Limitations = []string{ReviewLimitationClaimNotVerified}
			return out
		}
		out.Run = &proof
		out.ReviewerIdentity = ReviewRunMachineAttested
		out.ReviewerRole = "agent"
		out.SeparationVerified = "signed-executor-execution"
		if bundle.Payload.Plan.Independence == "different-actor" {
			out.SeparationVerified = "vendor-or-model"
		}
		claim := att.Authority
		out.VerifiedClaim = &ReviewAssuranceClaim{Principal: claim.Principal, Role: "agent", ReviewExecution: claim.ReviewExecution, ImplementationPrincipal: claim.ImplementationPrincipal, ImplementationExecution: claim.ImplementationExecution, Issuer: claim.Issuer, Audience: claim.Audience, BundleDigest: claim.BundleDigest}
		out.Limitations = proof.Limitations
		return out
	}
	if policy, _, err := loadReviewPolicy(s.root, s.files); err != nil || delegatedRunProofApplies(policy.DelegatedReview, bundle.Payload.Plan, att.Reviewer) {
		out.ReviewerIdentity = reviewAssuranceNotVerified
		out.Limitations = []string{"signed-run-proof-required", ReviewLimitationCognitive}
		return out
	}
	if out.IdentityAssurance != ReviewIdentityAssuranceVerified {
		out.ReviewerIdentity = ReviewIdentityAssuranceDeclared
		out.Limitations = []string{ReviewLimitationIdentityDeclared, ReviewLimitationSeparationDeclared, ReviewLimitationCognitive}
		return out
	}
	if att.Authority == nil || len(authority.verifiedAuthorityBlockers(bundle, *att)) > 0 {
		out.Limitations = []string{ReviewLimitationClaimNotVerified, ReviewLimitationCognitive}
		return out
	}
	claim := att.Authority
	out.ReviewerIdentity = ReviewIdentityAssuranceVerified
	out.ReviewerRole = claim.Role
	out.SeparationVerified = reviewVerifiedSeparation(bundle.Payload.Plan.Independence)
	out.VerifiedClaim = &ReviewAssuranceClaim{
		Principal: claim.Principal, Role: claim.Role, ReviewExecution: claim.ReviewExecution,
		ImplementationPrincipal: claim.ImplementationPrincipal, ImplementationExecution: claim.ImplementationExecution,
		Issuer: claim.Issuer, Audience: claim.Audience, BundleDigest: claim.BundleDigest,
	}
	out.Limitations = []string{ReviewLimitationIssuerTruthfulness, ReviewLimitationCognitive}
	return out
}

// describeAttemptAssurance discloses the legacy attempt path, which has no
// sealed bundle and therefore no verified assurance at all.
func describeAttemptAssurance(assurance, independence string, attempt *ReviewAttempt) ReviewAssurance {
	out := ReviewAssurance{
		IdentityAssurance: firstNonempty(assurance, ReviewIdentityAssuranceDeclared), SeparationRequired: firstNonempty(independence, "none"),
		SeparationVerified: reviewAssuranceNotVerified, ReviewerIdentity: ReviewIdentityAssuranceDeclared,
		ReviewerRole: "unknown", SeparationDeclared: "none", CognitiveIndependence: reviewCognitiveNotObservable,
		Limitations: []string{ReviewLimitationIdentityDeclared, ReviewLimitationSeparationDeclared, ReviewLimitationCognitive},
	}
	if attempt == nil {
		out.ReviewerIdentity = reviewAssuranceNotVerified
		out.Limitations = []string{ReviewLimitationNoRecord, ReviewLimitationCognitive}
		return out
	}
	legacy := ReviewAttributionDisclosure{State: ReviewAttributionLegacy, ConfirmationMode: ReviewConfirmationNone, ConfirmationAssurance: reviewConfirmationAssuranceNone}
	out.Attribution = &legacy
	out.Reviewer = attempt.Reviewer
	out.ReviewerRole = reviewDeclaredRole(attempt.Reviewer)
	out.SeparationDeclared = reviewDeclaredSeparation(attempt.Reviewer)
	if out.IdentityAssurance == ReviewIdentityAssuranceVerified {
		// A legacy attempt carries no signed claim, so a policy that requires
		// verified assurance has verified nothing about it.
		out.ReviewerIdentity = reviewAssuranceNotVerified
		out.Limitations = []string{ReviewLimitationClaimNotVerified, ReviewLimitationCognitive}
	}
	return out
}

// RenderReviewAssurance is the one-line human summary every review surface
// prints, so no surface can describe the same record more strongly than
// another.
func RenderReviewAssurance(a ReviewAssurance) string {
	reviewer := a.Reviewer
	if reviewer == "" {
		reviewer = "(no record)"
	}
	identity := "declared identity"
	switch a.ReviewerIdentity {
	case ReviewIdentityAssuranceVerified:
		identity = "verified " + a.ReviewerRole + " identity"
	case ReviewRunMachineAttested:
		identity = "machine-attested executor declaration"
	case reviewAssuranceNotVerified:
		identity = "identity not verified"
	}
	text := reviewer + " — " + identity + "; assurance " + a.IdentityAssurance +
		"; separation required " + a.SeparationRequired + ", declared " + a.SeparationDeclared + ", verified " + a.SeparationVerified +
		"; cognitive independence " + a.CognitiveIndependence
	if a.Run != nil {
		text += "; run " + a.Run.RunID + " proof " + a.Run.ProofID + "; reviewer " + a.Run.Reviewer.Vendor + "/" + a.Run.Reviewer.Model + "; implementation " + a.Run.Implementation.Vendor + "/" + a.Run.Implementation.Model + "; source " + a.Run.IdentitySource
		if a.Run.IndependenceAchieved != "" {
			text += "; implementation identity " + a.Run.ImplementationSource + "; independence achieved " + a.Run.IndependenceAchieved
		}
		text += "; reviewer level " + RunReviewerLevel(*a.Run)
	}
	if a.Temporal != nil {
		text += "; historical claim " + a.Temporal.HistoricalValidity + " at " + a.Temporal.TimeBasis + "; current operation " + a.Temporal.CurrentValidity + "; historical authorization " + a.Temporal.HistoricalAuthorization
	}
	for _, reuse := range a.Reuse {
		text += "; reuse " + reuse.Criterion + " " + reuse.Mode + " " + reuse.State
	}
	if a.Attribution != nil {
		text += "; " + RenderReviewAttribution(*a.Attribution)
	}
	return text
}

type reviewAssuranceReader struct {
	authority attestationAuthority
	reuse     func(ReviewBundle, ReviewAttestation) []ReviewReuseDisclosure
	root      string
	files     Files
}

func reviewAssuranceReaderInWalk(s ProjectRead, walk proofWalk) reviewAssuranceReader {
	return reviewAssuranceReader{authority: attestationAuthorityInWalk(s, walk), reuse: reuseInWalk(s, walk).describeReviewReuse, root: s.Root, files: FilesOrNative(s.FS)}
}
