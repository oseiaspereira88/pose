package pose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Spec pose-review-brief-states-the-conclusion-rules R2.
//
// The messages the preflight can refuse a conclusion with are read from the source of the
// functions that raise them. Each fragment either names the sentence of the brief that states
// its rule, or is exempt with the reason a reviewer cannot break it. A fragment that is in
// neither fails the build: a blocker added to the preflight cannot ship without the brief
// saying so, or without someone writing down why it need not.

var preflightFunctions = map[string][]string{
	"review_bundle_attest.go":    {"completeReviewAttestation", "checkAttestationReviewerLevel", "reviewApprovalAdmissionBlockers"},
	"review_bundle_verify.go":    {"reviewFindingDecisionBlockers", "unsealedLimitBlockers", "verifiedAuthorityBlockers", "validateBundleAttestationWith", "attestationContentBlockers", "reviewCriterionEvidenceBlockers", "classlessValidateBlockers"},
	"review_attribution.go":      {"ValidateReviewAttribution"},
	"review_structure.go":        {"reviewStructuralCausalityBlockers"},
	"causality_closeout.go":      {"reviewCausalityCloseoutBlockers"},
	"review_reuse_provenance.go": {"evaluateReviewReuse", "verifyReuseSource"},
	"review_rounds.go":           {"ParseReviewDraft", "validateReviewDraft", "ValidateRoundDraft"},
	"review_draft_check.go":      {"CheckReviewDraftIn"},
	"review_conclusions.go":      {"reviewConclusionChecks", "reviewConclusionCurrency", "concludeReviewRun"},
	"delegated_verdicts.go":      {"verdictCoverageReasons"},
	"review_run_provenance.go":   {"runBackedReviewBlockers", "verifyRunReviewReference", "verifyRunProofCore", "verifyRunProof", "SignReviewRunProof", "VerifyReviewRunProof"},
	"../delegation/policy.go":    {"ExactJSONKeys"},
	"review_trust_time.go":       {"reviewClaimTimeBlockers", "reviewNewOperationTimeBlockers", "reviewAuthorityTime"},
	"review_closeout.go":         {"evaluateReviewToolCoverageIn", "reviewToolEvidenceBlocker"},
}

// stated maps a fragment to the words of the current brief that state its rule.
var stated = map[string]string{
	"cites check:validate with no passing sealed result of its component": "passes only when a passing result of its component is sealed",
	"check:validate":                 "cite `check:validate`",
	"unknown criterion":              "every required criterion and every tool above is answered",
	"duplicate criterion":            "every required criterion and every tool above is answered",
	"missing criterion":              "every required criterion and every tool above is answered",
	"has invalid disposition":        "`passed`, `failed`, `not-used` or `deferred`",
	"lacks not-applicable rationale": "a `not-applicable` carries a `rationale`",
	"is not-applicable while the bundle seals evidence of class":                                        "refused when the bundle seals evidence of a class the criterion asks for",
	"; missing judgment is a pendency, not inapplicability":                                             "refused when the bundle seals evidence of a class the criterion asks for",
	"is disposed as a finding and names none":                                                           "disposed `finding` carries as its `evidence` the `id` of a finding",
	", which this attestation does not record":                                                          "the `id` of a finding listed in `findings`",
	"is a judgment criterion passed with no conclusion; record what was examined and what it concluded": "carries a `rationale` saying what you examined and what you concluded",
	"is passed with no evidence":                                                                        "exactly one of the refs listed under Sealed evidence",
	"cites evidence absent from the sealed bundle:":                                                     "exactly one of the refs listed under Sealed evidence",
	"requires evidence class":                                                                           "of a class the criterion asks for",
	"but cites evidence from":                                                                           "of that component",
	"unknown review tool disposition":                                                                   "every required criterion and every tool above is answered",
	"duplicate review tool disposition":                                                                 "every required criterion and every tool above is answered",
	"has no registered producer and still needs a not-used rationale":                                   "`not-used` is accepted for a required tool only when the plan says no producer exists",
	"lacks not-used rationale":                                                                          "a recommended tool you did not run is `not-used` with a `rationale`",
	"has invalid deferred disposition":                                                                  "answer it `deferred` with a `rationale`",
	"missing required review tool disposition":                                                          "every required criterion and every tool above is answered",
	"has no disposition":                                                                                "every required criterion and every tool above is answered",
	"has no evidence":                                                                                   "`command:` followed by the command you ran",
	"lacks a required evidence class":                                                                   "when the tool lists evidence classes, a ref of one of them that the bundle sealed",
	"cites evidence from":                                                                               "of that component",
	"every required criterion is not-applicable; a scope where the whole plan is inapplicable is not reviewed by it": "dispenses with every required criterion as `not-applicable` is refused",
}

// exempt names fragments no reviewer's draft can break, and why.
var exempt = map[string]string{
	// The tail of the absent-evidence refusal, whose rule the brief states
	// ("exactly one of the refs listed under Sealed evidence"): it says why
	// no other citation can pass, it is not another rule (batch round 26,
	// N7-BR18-ClassfulAbsence).
	"; the bundle seals no evidence of class":                                          "tail of the absent-evidence refusal, whose rule the brief states",
	"for it, so no citation can pass until the subject is resealed with that evidence": "tail of the absent-evidence refusal, whose rule the brief states",
	"attestation does not retain the sealed review limitations":                        "engine-written for a run-backed attestation",
	"attestation does not reference the exact sealed bundle":                           "engine-written",
	"attested_at must be RFC3339":                                                      "engine-written",
	"reviewer execution identity is malformed":                                         "the identity of the run, not of the draft",
	"different-actor": "a policy value, not a message",
	"delegated-review requires a signed run reference; reviewer prefix does not prove independence": "the run's proof, written by the engine",
	"agent:independent-": "a prefix constant, not a message",
	"review policy requires a different-actor reviewer identity; under declared assurance that is read from the reviewer prefix, not authenticated": "the identity of the run",
	"mandatory-human":                       "a policy value, not a message",
	"review policy requires human approval": "a policy refusal of a delegated run altogether",
	"explicit-judgment":                     "a contract name, not a message",
	"structural-causality":                  "a contract name, not a message",
	"validate-sealed-result":                "a contract name, not a message",
	"not-applicable":                        "a disposition name, not a message",
	"review-complete":                       "a precondition name, not a message",
	"delivery-target-declared":              "a precondition name, not a message",
	"required review tool":                  "the prefix of a message whose rule is stated by its other fragment",
	"recommended review tool":               "the prefix of a message whose rule is stated by its other fragment",
}

func preflightFragments(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	for file, funcs := range preflightFunctions {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]bool{}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			named := false
			for _, name := range funcs {
				named = named || fn.Name.Name == name
			}
			if !named {
				continue
			}
			found[fn.Name.Name] = true
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if lit, ok := node.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if value, err := strconv.Unquote(lit.Value); err == nil && strings.TrimSpace(value) != "" {
						seen[strings.TrimSpace(value)] = true
					}
				}
				return true
			})
		}
		for _, name := range funcs {
			if !found[name] {
				t.Errorf("missing refusal source %s in %s", name, file)
			}
		}
	}
	out := make([]string, 0, len(seen))
	for fragment := range seen {
		out = append(out, fragment)
	}
	sort.Strings(out)
	if len(out) < 300 {
		t.Fatalf("read only %d message fragments from the preflight: the extraction lost them", len(out))
	}
	return out
}

func TestEveryMessageThePreflightCanRefuseWithIsStatedByTheBriefOrExempt(t *testing.T) {
	stated, exempt := additionalRefusals()
	brief := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindReview, reviewBriefTemplates[ReviewBriefKindReview], "", nil, &ReviewRound{Number: 1}, true, nil)
	fragments := preflightFragments(t)
	for _, fragment := range fragments {
		if phrase, ok := stated[fragment]; ok {
			if phrase == "" || !strings.Contains(brief, phrase) {
				t.Errorf("the brief does not state the rule behind %q (%q)", fragment, phrase)
			}
			continue
		}
		if why, ok := exempt[fragment]; ok && strings.TrimSpace(why) != "" {
			continue
		}
		t.Errorf("the preflight can refuse a conclusion with %q and neither the brief states the rule nor is it exempt: add the sentence to the brief (a new template version) or record why a reviewer cannot break it", fragment)
	}
	for fragment := range stated {
		found := false
		for _, seen := range fragments {
			found = found || seen == fragment
		}
		if !found {
			t.Errorf("the table names %q, which the preflight no longer raises: remove it", fragment)
		}
	}
}

// Explicit fragments only. No new message inherits the disposition of
// another one merely by appearing in the same function.
func additionalRefusals() (map[string]string, map[string]string) {
	stated, exempt := maps.Clone(stated), maps.Clone(exempt)
	group := func(dst map[string]string, explanation string, fragments ...string) {
		for _, f := range fragments {
			dst[f] = explanation
		}
	}
	group(stated, "unique ID of 1–64",
		"duplicate finding",
		"finding id %q is not a unique identifier without a round prefix")
	group(stated, "severity of high, medium or low",
		"finding %s: severity %q is not high, medium or low",
		"low",
		"high",
		"medium")
	group(stated, "Choose blocker or follow-up",
		"finding %s: disposition %q is not blocker or follow-up",
		"blocker",
		"follow-up")
	group(stated, "nonempty summary, a nonnegative line", "finding %s needs a bounded summary and location")
	group(stated, "permitted severity, action, owner and review date",
		"lacks severity or action",
		"has unapproved or incomplete accepted risk",
		"accepted-risk",
		"wont-fix")
	group(stated, "name a sealed limit and explain why",
		"names accepted limit",
		", which this bundle did not seal",
		"is within limit",
		"without saying why",
		"is within-limit of",
		", which bundle",
		"within-limit",
		"did not seal")
	group(stated, "Open blockers prevent approval",
		"review decision does not permit closeout:",
		"open",
		"run draft does not support an approval: decision is %s",
		"run draft does not support a rejecting attestation: decision is %s")
	group(stated, "Choose approved, changes-requested or rejected",
		"changes-requested",
		"the draft's decision %q is not approved, changes-requested or rejected",
		"approved",
		"rejected",
		"pose: invalid review decision %q")
	group(stated, "observed material or unknown coverage rules out not-applicable",
		"is not-applicable while the bundle seals",
		"); an observed structural change is not inapplicable, it is unmapped",
		"is not-applicable while structural coverage is unknown (",
		"); unknown is a gap in the reading, not an absence of structure")
	group(stated, "answer each material delta exactly once",
		", which this subject does not observe as material",
		"passes without answering for",
		"twice")
	group(stated, "declared basis that reaches a requirement or constraint",
		"as mapped and names no basis",
		", which is not a decision-basis ref",
		", which this scope's decision basis does not declare",
		", which reaches no requirement or constraint; a decision without the requirement that pays for it does not justify")
	group(stated, "give a rationale and omit the basis",
		"with no rationale",
		"and still names basis",
		"; state one or the other",
		", which is not mapped, missing-evidence, not-applicable or accepted-risk")
	group(stated, "withdrawn decisions or withdrawn or invalidated assumptions",
		"; reconcile the basis before it justifies",
		"to withdrawn decision",
		"withdrawn",
		"invalidated")
	group(stated, "Explain the link for each fact", "without saying why; a resolvable link is complete, not accepted")
	group(stated, "Map integrity facts or raise a finding", ") as a risk; an integrity fact is mapped or raised as a finding, never waived")
	group(stated, "A risk needs an @owner and a review-by date", "as a risk without an @owner and a review-by date")
	group(stated, "Three or more facts on one basis with the same reason", "with one pasted reason; give each its own reason or record a proportionality finding")
	group(stated, "Each reused criterion must be unique, required and unchanged",
		"duplicate reused criterion",
		"reused criterion",
		"is not required by the current bundle",
		"input digest changed")
	group(stated, "Reuse requires the sealed gate to allow it", "criterion reuse is not permitted by the bundle's sealed gates")
	group(stated, "passing source criterion in an available approving attestation and bundle",
		"references an unavailable attestation:",
		"references an unavailable bundle:",
		"references a non-approving attestation:",
		"source criterion is not unchanged and passed")
	group(stated, "Verified sources need signed proof",
		"verified-source requires a signed source; legacy reference is not a verified historical pass",
		"reuse source proof:")
	group(stated, "Current reaffirmation needs a current passed judgment with a conclusion", "current-reaffirmation requires a current passed judgment with a conclusion")
	group(stated, "Use exactly one pose-draft block",
		"the message carries more than one pose-draft block",
		"needs a pose-draft block",
		"the conclusion cannot be read:",
		"the final message carries no pose-draft block",
		"the run's final message carries no pose-draft block")
	group(stated, "three backticks immediately followed by pose-draft",
		"line %d opens a pose-draft block in a form the engine does not read: %q",
		"~~~")
	group(stated, "Close on a line containing only three backticks",
		"line %d inside the pose-draft block is not its closing fence: %q",
		"the pose-draft block is not closed",
		"```")
	group(stated, "one JSON object with unique, exactly spelled schema keys and no trailing data",
		"the pose-draft block is not a draft: %v",
		"the pose-draft block carries data after the draft",
		"the pose-draft block is ambiguous: %v",
		"key %q appears twice in one object",
		"key %q is not spelled as a field of this object (field names are exact)")
	group(stated, "Every decision: line outside the block must agree", "the draft's decision %s differs from the decision line %q")
	group(stated, "Use schema pose.review.draft/v1", "the draft's schema is %q, not %s")
	group(stated, "within 500 entries", "the draft exceeds its bounds")
	group(stated, "unique criterion slug IDs with passed, finding or not-applicable",
		"criterion %q is not a unique criterion id",
		"criterion %s: disposition %q is not passed, finding or not-applicable")
	group(stated, "Text limits in bytes are 4000",
		"criterion %s exceeds its bounds",
		"finding %s exceeds its bounds",
		"prior finding %s: evidence exceeds its bound")
	group(stated, "256 for delta, basis, owner or tool component", "criterion %s: a mapping needs a delta and bounded text")
	group(stated, "Give each tool a slug ID and a disposition", "tool %q needs an id, a disposition and bounded text")
	group(stated, "a question and two to eight options with unique slug IDs and a consequence each",
		"a business decision needs a bounded question and two to eight options",
		"business decision option %q needs a unique slug and its consequence")
	group(stated, "answer exactly the requested IDs once each",
		"question %q is not a unique decision or requirement id",
		"surface %q is not a unique delivery target",
		"is not answered",
		"the draft's verdict does not answer what the run was asked:",
		"was not asked")
	group(stated, "holds, does-not-hold or cannot-determine and a rationale",
		"question %s: verdict %q is not holds, does-not-hold or cannot-determine",
		"question %s needs a bounded rationale")
	group(stated, "observed, not-observed or not-reachable", "surface %s: outcome %q is not observed, not-observed or not-reachable")
	group(stated, "the observation and 1–64 nonempty commands",
		"surface %s needs the commands run and what was observed",
		"surface %s: a command must be non-empty and bounded")
	group(stated, "each open carried ID at most once and no other prior IDs",
		"prior finding id %q is not a unique carried identifier",
		"is not an open finding of the scope's rounds")
	group(stated, "Choose fixed, partial, not-fixed or superseded", "prior finding %s: status %q is not fixed, partial, not-fixed or superseded")
	group(stated, "From round two, account for all open findings",
		"a draft of round",
		"is not accounted for",
		"the draft does not account for its round:",
		"the run's draft is invalid for round %d: %s")
	group(stated, "give evidence for each fix", "is reported fixed with no evidence")
	group(stated, "state what you swept", "the draft does not state what it swept")
	group(stated, "a tool listed as required must be run and `passed`", "did not pass")
	group(stated, "every required criterion and every tool above is answered", "was not used")
	group(stated, "a complete approving draft", "truncated or incomplete draft cannot establish completed review")
	group(stated, "of that component", "is scoped to")
	group(stated, "of a class the criterion asks for", "but cites")
	group(stated, "the `id` of a finding listed in `findings`", "names finding")
	group(exempt, "A token, field value or connective fragment without a separate refusal rule.",
		"\u0000",
		"%s",
		"(",
		"(none)",
		")",
		") on",
		",",
		", which is",
		":",
		";",
		"accepts",
		"agent",
		"agent:",
		"as",
		"assumption",
		"band seals",
		"criterion",
		"critical",
		"decision",
		"deferred",
		"disposes",
		"draft-check",
		"ed25519",
		"elevated",
		"facts (",
		"failed",
		"finding",
		"human",
		"human:",
		"inconclusive",
		"invalid-claim",
		"is",
		"issuer",
		"justifies",
		"maps",
		"none",
		"not-evaluated",
		"not-started",
		"not-used",
		"not-verified",
		"or",
		"pass",
		"passed",
		"pose:",
		"prior finding",
		"required",
		"resolved",
		"review tool",
		"run to answer",
		"spec",
		"started",
		"the",
		"to",
		"to assumption",
		"unproved",
		"valid-claim",
		"validate",
		"|")
	group(exempt, "The sealed scope, plan, declared targets and current checkout are inputs outside the draft.",
		": the subject, the plan or the policy changed since it was sealed",
		"and no required criterion answers for observed structure; add a profile criterion that maps it",
		"causality closeout cannot be checked for scope",
		"not recorded: conclude this run again once the working tree holds its bundle's subject (commit or set aside the local edits)",
		"structural causality cannot be checked for scope",
		"the adjudicated questions cannot be read:",
		"the delivery targets cannot be read:",
		"the run no longer governs:",
		"the run's bundle cannot be read:",
		"the run's bundle no longer governs",
		"the scope records nothing for a")
	group(exempt, "The engine supplies the attestation identity and authority fields. The draft cannot set policy or grant a role.",
		"a human authority claim must name a human principal",
		"agent:draft-check/unknown",
		"an agent authority claim must name an agent principal",
		"an authority claim is only as good as its signature and this attestation carries none",
		"and this project answers to",
		"and this project is",
		"approved-with-reservations",
		"is trusted to sign attestations but is not authorised to assert a human principal",
		"review policy requires a different actor and the claim does not say who implemented",
		"review policy requires a different actor and the same principal implemented and reviewed",
		"review policy requires a separate execution and the claim names the implementation's own run",
		"review policy requires a separate review execution and the claim names the implementation's own run",
		"review policy requires human approval and the claim asserts role",
		"review policy requires the implementation principal and execution in the authority claim",
		"review policy requires verified identity assurance and the attestation carries no authority claim; a reviewer prefix is a declaration, not a proof",
		"review policy requires verified identity assurance but declares no authority_audience, so a claim issued for any project would satisfy it",
		"same-actor-separate-execution",
		"the authority claim binds a different bundle than the one attested",
		"the authority claim has unsupported schema version %d",
		"the authority claim is addressed to",
		"the authority claim must name the reviewing execution",
		"the authority claim names an issuer other than the one that signed the attestation",
		"the authority claim names an unknown role",
		"the authority claim names no audience, so it is satisfied by any project that replays it",
		"the authority claim names no project",
		"the authority claim names project",
		"the authority claim principal does not match the attestation reviewer")
	group(exempt, "The engine binds execution identity, provenance and signed proof. Draft fields cannot alter them.",
		"actual stdin digest differs from transmitted brief prefix",
		"adapter configuration differs",
		"attestation and referenced run context differ",
		"attestation authority differs from run provenance",
		"brief/template/notes/transmitted bytes differ",
		"captured executor provenance is absent",
		"captured provenance digest differs",
		"command template differs",
		"current adapter is missing",
		"current execution policy is missing",
		"execution or original-byte digests missing",
		"executor-attested",
		"handoff section differs from the predecessor's record",
		"implementation and review executions are the same",
		"implementation baseline differs or is unknown",
		"invalid issuer key",
		"issuer has no loaded native key",
		"issuer is not trusted under current pins",
		"issuer-asserted-signed-attested-at",
		"legacy run has no captured provenance; it cannot be reconstructed",
		"legacy-editable-attested-at",
		"machine-attested run cannot satisfy mandatory-human",
		"not-established",
		"project or audience differs from protected policy",
		"proof does not bind the exact run and output",
		"proof predates the ended run",
		"resume configuration missing",
		"reviewer identity differs or is unknown",
		"reviewer vendor and model both match the implementation",
		"run issuer is not pinned for attestations",
		"run proof TTL must be nonnegative and at most 365 days",
		"run proof cannot govern: %s",
		"run proof filename identity differs",
		"run provenance: %s",
		"run-backed attestation predates its completed run or authenticated run proof",
		"signature verification failed",
		"signed run reference is missing",
		"stdin byte count is outside the configured brief",
		"the attestation does not state the run's conclusion: %s",
		"the attestation states reviewer level %s and its run's proof establishes %s",
		"the continued run cannot be read",
		"the handoff predecessor cannot be read",
		"the origin worktree of the run is not recorded",
		"the reviewed bundle cannot be read",
		"trusted-under-current-pins",
		"unknown execution observation",
		"unsupported or rewritten proof")
	group(exempt, "This is a successful preview message.",
		"and recorded if the attestation preflight admits them, which a preview does not run",
		"preview: the run passes the conclusion checks; on apply its proof and its attestation are signed by")
	group(exempt, "The engine verifies issuer timestamps and claims independently of draft content.",
		"attested_at is in the future of the operation",
		"authority time context is missing",
		"complete stdin claim is inconsistent",
		"historical claim lacks authenticated time under current issuer trust",
		"operation-clock",
		"signed attested_at is in the future of the verification context",
		"the authority claim expired at",
		"the authority claim expires before it was issued",
		"the authority claim has an unparseable expires_at",
		"the authority claim has no valid issued_at",
		"the authority claim issued_at is in the future of the applicable time context",
		"unstarted audit claims an executed or transmitted review")
	group(exempt, "The engine selects the reuse mode and enforces provenance traversal limits.",
		"current-judgment-recorded",
		"historical-pass-not-verified",
		"legacy-reaffirmation",
		"reuse provenance cycle (inconclusive)",
		"reuse traversal depth budget exceeded (inconclusive)",
		"source-verified-under-current-trust",
		"unsupported reuse mode")
	group(exempt, "This wraps the specific preflight messages checked separately.",
		"the attestation preflight refuses it:",
		"the attestation preflight refuses it: %s")
	group(exempt, "The run record, issuer and proof lifecycle are controlled by the host.",
		"the conclusions issuer cannot sign:",
		"the run captured no provenance, so it cannot be signed",
		"the run did not complete: it is",
		"the run is not a review, an adjudication or a smoke run",
		"the run is superseded by",
		"the run's cleanup is not confirmed complete",
		"the run's proof cannot be signed:",
		"the run's record cannot be read:",
		"the run's record is not intact:",
		"the signed proof does not establish a complete review",
		"the signed proof does not verify:")
	group(exempt, "The current subject and supersession are checked against the live worktree, outside the draft.",
		"; review the current bundle",
		"; seal the current bundle and review it",
		"bundle",
		"cannot be established:",
		"is superseded by",
		"no longer represents the current semantic inputs of",
		"the current review subject of")
	group(exempt, "The engine constructs attestation metadata, attribution and reviewer level after the draft is parsed.",
		"applied_by",
		"concluded_by",
		"confirmed_by",
		"pose: a confirmation digest without a confirming principal confirms nothing",
		"pose: a run-backed review attestation states the reviewer level its run proved",
		"pose: a schema %d review attestation states no reviewer level",
		"pose: an attribution block must name at least one role",
		"pose: attestation bundle digest mismatch",
		"pose: attestation id does not match its content digest",
		"pose: attestation must retain the sealed review limitations",
		"pose: attested_at must be RFC3339",
		"pose: attribution %s must be an agent: or human: principal",
		"pose: confirmation_mode %s requires confirmed_by",
		"pose: confirmed_by requires confirmation_mode adopted-conclusions or authorized-operation",
		"pose: invalid attestation id",
		"pose: invalid reviewer execution identity",
		"pose: the confirmation is bound to different content than this attestation records",
		"pose: unknown confirmation_mode %q",
		"pose: unsupported review attribution schema %d",
		"prepared_by",
		"rva-")
	return stated, exempt
}
