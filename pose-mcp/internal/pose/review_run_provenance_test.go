package pose

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// fixtureExtraReviewers are agents the fixture's policy declares from the
// start beside "fake", so a continuation to them is planned against the
// policy the run was dispatched under.
var fixtureExtraReviewers map[string]ReviewerAdapter

type runProvenanceFixture struct {
	store  ProjectRead
	key    IssuerKey
	run    ReviewRun
	proof  ReviewRunProof
	bundle ReviewBundle
}

func provenanceRunFixture(t *testing.T, vendor, model string, changes ...func(*ReviewerAdapter)) runProvenanceFixture {
	t.Helper()
	return provenanceRunFixtureAs(t, nil, vendor, model, changes...)
}

// provenanceRunFixtureAs seals with identity; nil seals the way bundles were
// sealed before they recorded one.
func provenanceRunFixtureAs(t *testing.T, identity *ReviewBundleImplementation, vendor, model string, changes ...func(*ReviewerAdapter)) runProvenanceFixture {
	t.Helper()
	useIssuerHome(t)
	key, e := CreateIssuerKey("", "executor-fixture", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	root, s := reviewBundleFixture(t)
	writeReviewFixture(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"fixture-project","name":"fixture"}`)
	raw, e := os.ReadFile(filepath.Join(root, ".pose/policy/review.json"))
	if e != nil {
		t.Fatal(e)
	}
	var policy map[string]any
	if e = json.Unmarshal(raw, &policy); e != nil {
		t.Fatal(e)
	}
	policy["reviewer_independence"] = map[string]string{"spec": "different-actor"}
	policy["identity_assurance"] = map[string]string{"spec": "verified"}
	policy["delegated_review"] = true
	policy["authority_project"] = "fixture-project"
	policy["authority_audience"] = "fixture-audience"
	policy["trusted_attestation_issuers"] = []string{key.Pin()}
	raw, _ = json.Marshal(policy)
	writeReviewFixture(t, root, ".pose/policy/review.json", string(raw))
	// The reviewer returns the typed conclusion its brief asks for, written
	// once the bundle is sealed: a run's attestation states that conclusion
	// (spec pose-delegated-review-conclusions D1).
	draftPath := filepath.Join(t.TempDir(), "draft.txt")
	reviewers := ReviewersPolicy{SchemaVersion: 1, Provenance: &ReviewRunProvenancePolicy{Trust: "executor-attested", Implementation: ModelIdentity{Principal: "agent:implementer", Execution: "implementation-fixture", Vendor: "openai", Model: "implementation-model"}}, Adapters: map[string]ReviewerAdapter{"fake": {Executor: "agent:reviewer", Command: []string{"sh", "-c", "cat >/dev/null; cat '" + draftPath + "'"}, Vendor: vendor, Model: model}}}
	adapter := reviewers.Adapters["fake"]
	for _, change := range changes {
		change(&adapter)
	}
	reviewers.Adapters["fake"] = adapter
	for name, extra := range fixtureExtraReviewers {
		reviewers.Adapters[name] = extra
	}
	raw, _ = json.Marshal(reviewers)
	writeReviewFixture(t, root, ".pose/policy/reviewers.json", string(raw))
	writeReviewFixture(t, root, ".gitignore", ".pose/indexes/delivery-integrity.json\n")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %v %s", args, e, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", "-A")
	git("commit", "-q", "-m", "fixture")
	head := git("rev-parse", "HEAD")
	graphPath := filepath.Join(root, ".pose/indexes/delivery-integrity.json")
	raw, e = os.ReadFile(graphPath)
	if e != nil {
		t.Fatal(e)
	}
	var graph DeliveryIntegrityGraph
	json.Unmarshal(raw, &graph)
	for i := range graph.ChangeSets {
		graph.ChangeSets[i].Base = head
		graph.ChangeSets[i].Head = head
		graph.ChangeSets[i].ResolvedBase = head
		graph.ChangeSets[i].ResolvedHead = head
		graph.ChangeSets[i].Selector = "range:" + head + ".." + head
	}
	for i := range graph.ValidationResults {
		graph.ValidationResults[i].GitHead = head
	}
	raw, _ = json.Marshal(graph)
	if e = os.WriteFile(graphPath, raw, 0644); e != nil {
		t.Fatal(e)
	}
	// Without an identity, the bundle is sealed the way bundles were before
	// they recorded their implementation, and the run is compared with the
	// policy's declaration (spec pose-delegation-routing R4).
	bundle, e := sealReviewBundle(Sealer(s), "spec:backend", identity, identity != nil, "", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(draftPath, []byte(draftFrom(t, approvedBundleAttestation(bundle, "agent:reviewer"), nil)), 0o600); e != nil {
		t.Fatal(e)
	}
	plan, e := DispatchPlans(s).PlanReviewDispatch(bundle.BundleID, "review", "fixture labelled notes", "fake")
	if e != nil {
		t.Fatal(e)
	}
	run, e := DispatchRuns(s).RunReviewDispatch(plan, time.Now)
	if e != nil {
		t.Fatalf("dispatch: %+v %v", run, e)
	}
	return runProvenanceFixture{store: s, key: key, run: run, bundle: bundle}
}
func provenanceFixture(t *testing.T, vendor, model string, changes ...func(*ReviewerAdapter)) runProvenanceFixture {
	t.Helper()
	return provenanceFixtureAs(t, nil, vendor, model, changes...)
}

func provenanceFixtureAs(t *testing.T, identity *ReviewBundleImplementation, vendor, model string, changes ...func(*ReviewerAdapter)) runProvenanceFixture {
	t.Helper()
	f := provenanceRunFixtureAs(t, identity, vendor, model, changes...)
	proof, e := Provenance(f.store).SignReviewRunProof(f.run.RunID, f.key, time.Hour, time.Now(), true)
	if e != nil {
		t.Fatal(e)
	}
	f.proof = proof
	return f
}

func (f runProvenanceFixture) attestation(t *testing.T, decision ...string) ReviewAttestation {
	t.Helper()
	att := approvedBundleAttestation(f.bundle, "agent:reviewer")
	if len(decision) > 0 {
		att.Decision = decision[0]
	}
	// A run whose final message carries no typed conclusion concluded no
	// criterion, tool or finding (D1).
	if draft, _ := ParseReviewDraft(f.run.Output); draft == nil {
		att.Criteria, att.Tools, att.Findings = nil, nil, nil
	}
	att.Run = &ReviewRunReference{RunID: f.run.RunID, ProofID: f.proof.ProofID}
	envelope, e := Attestations(f.store).SignReviewAttestation(att, f.key, nil, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	verified, e := Attestations(f.store).VerifyReviewAttestationEnvelope(envelope)
	if e != nil {
		t.Fatal(e)
	}
	return verified
}
func TestRunProvenanceSignedBindingAndDisclosure(t *testing.T) {
	f := provenanceFixture(t, "openai", "review-model")
	proof, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID)
	if e != nil || !proof.ModelDifference || proof.VendorDifference || !proof.CompleteReview {
		t.Fatal(proof, e)
	}
	att := f.attestation(t)
	if blockers := attestationAuthorityFor(f.store).runBackedReviewBlockers(f.bundle, att); len(blockers) > 0 {
		t.Fatal(blockers)
	}
	a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &att)
	if a.ReviewerIdentity != ReviewRunMachineAttested || a.Run == nil || a.Run.IdentitySource != "native-issuer-signed-executor-declaration" || a.ReviewerRole != "agent" || a.SeparationVerified != "vendor-or-model" {
		t.Fatalf("disclosure %+v", a)
	}
	if blockers := Attestations(f.store).PreflightReviewAttestation(att, time.Now()); len(blockers) > 0 {
		t.Fatal(blockers)
	}
	if _, e = Attestations(f.store).RecordReviewAttestationEnvelope(ReviewAttestationEnvelope{SchemaVersion: 1, Issuer: att.Envelope.Issuer, Subject: att.Envelope.Subject, Algorithm: att.Envelope.Algorithm, PublicKey: att.Envelope.PublicKey, Signature: att.Envelope.Signature, Attestation: func() ReviewAttestation { x := att; x.Path = ""; x.Envelope = nil; return x }()}, true); e != nil {
		t.Fatal(e)
	}
	verification, e := Verification(f.store).VerifyReviewBundle("spec:backend")
	if e != nil || !verification.Approved || verification.Assurance.Run == nil {
		t.Fatal(verification.Blockers, e)
	}
	if !strings.Contains(RenderReviewAssurance(a), "not-observable") || !strings.Contains(RenderReviewAssurance(a), "machine-attested") {
		t.Fatal(RenderReviewAssurance(a))
	}
}
func TestRunProvenanceSameModelAndUnknownBaselineRefused(t *testing.T) {
	for _, pair := range [][2]string{{"openai", "implementation-model"}, {" OpenAI ", " IMPLEMENTATION-MODEL "}} {
		t.Run(pair[0]+pair[1], func(t *testing.T) {
			f := provenanceFixture(t, pair[0], pair[1])
			att := f.attestation(t)
			if blockers := attestationAuthorityFor(f.store).runBackedReviewBlockers(f.bundle, att); len(blockers) == 0 {
				t.Fatal("same normalized model/vendor proved different actor")
			}
			if a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &att); a.ReviewerIdentity == ReviewRunMachineAttested {
				t.Fatal("same model disclosed as independent")
			}
		})
	}
	if _, e := delegation.NormalizeModelIdentity(ModelIdentity{Principal: "agent:i", Vendor: "unknown", Model: "m"}); e == nil {
		t.Fatal("unknown vendor accepted")
	}
	if _, e := delegation.NormalizeModelIdentity(ModelIdentity{Principal: "agent:i", Vendor: "openai", Model: "   "}); e == nil {
		t.Fatal("empty model accepted")
	}
}
func TestRunProvenanceTamperingRevocationAndExpiry(t *testing.T) {
	t.Run("proof", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		att := f.attestation(t)
		rel, _ := runProofPath(f.run, f.proof.ProofID)
		raw, e := os.ReadFile(filepath.Join(f.store.Root, rel))
		if e != nil {
			t.Fatal(e)
		}
		raw = []byte(strings.Replace(string(raw), f.proof.Claim.OutputDigest, "sha256:"+strings.Repeat("0", 64), 1))
		os.WriteFile(filepath.Join(f.store.Root, rel), raw, 0644)
		if _, e = Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("rewritten proof accepted")
		}
		if a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &att); a.ReviewerIdentity == ReviewRunMachineAttested || a.Run != nil {
			t.Fatal("tampered proof disclosed machine assurance")
		}
	})
	t.Run("expiry", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		if _, e := Provenance(atReviewTime(f.store, time.Now().Add(2*time.Hour))).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("expired proof accepted")
		}
	})
	t.Run("run", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		path := filepath.Join(f.store.Root, f.run.Path)
		raw, _ := os.ReadFile(path)
		raw = []byte(strings.Replace(string(raw), "decision: approved", "decision: rejected", 1))
		os.WriteFile(path, raw, 0644)
		if _, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("rewritten output accepted")
		}
	})
	t.Run("transcript", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		os.WriteFile(filepath.Join(f.store.Root, f.run.TranscriptPath), []byte("changed"), 0644)
		if _, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("rewritten transcript accepted")
		}
	})
	t.Run("issuer", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		path := filepath.Join(f.store.Root, ".pose/policy/review.json")
		raw, _ := os.ReadFile(path)
		raw = []byte(strings.Replace(string(raw), f.key.Pin(), "revoked#sha256:"+strings.Repeat("0", 64), 1))
		os.WriteFile(path, raw, 0644)
		if _, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("revoked issuer accepted")
		}
	})
}
func TestRunProvenancePrefixAndHumanNeverUpgrade(t *testing.T) {
	f := provenanceFixture(t, "different-vendor", "implementation-model")
	att := approvedBundleAttestation(f.bundle, "agent:independent-prefix-only")
	if blockers := validateBundleAttestation(attestationChecksFor(f.store).validateBundleAttestationWith, f.bundle, att); len(blockers) == 0 {
		t.Fatal("prefix-only accepted after opt-in")
	}
	att = f.attestation(t)
	bundle := f.bundle
	bundle.Payload.Plan.Independence = "mandatory-human"
	if blockers := attestationAuthorityFor(f.store).runBackedReviewBlockers(bundle, att); len(blockers) == 0 {
		t.Fatal("machine proof satisfied human requirement")
	}
	if a := Assurances(f.store).DescribeReviewAssurance(bundle, &att); a.ReviewerIdentity == ReviewRunMachineAttested || a.ReviewerRole == "human" {
		t.Fatal("machine impersonated human")
	}
}

func TestRunProvenanceRejectingOrAmbiguousDraftCannotApprove(t *testing.T) {
	for _, output := range []string{"decision: rejected", "decision: approved\ndecision: rejected", "no conclusion"} {
		t.Run(output, func(t *testing.T) {
			f := provenanceFixture(t, "different-vendor", "implementation-model", func(a *ReviewerAdapter) {
				a.Command = []string{"sh", "-c", `cat >/dev/null; printf '%s\n' "$1"`, "sh", output}
			})
			att := f.attestation(t)
			if output != "decision: rejected" {
				audit, err := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID)
				if err != nil || audit.CompleteReview {
					t.Fatal("unknown draft claimed complete review", audit, err)
				}
			}
			if blockers := Attestations(f.store).PreflightReviewAttestation(att, time.Now()); len(blockers) == 0 {
				t.Fatal("contradictory run-backed approval accepted")
			}
			if a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &att); a.ReviewerIdentity == ReviewRunMachineAttested {
				t.Fatal("contradictory approval disclosed as run-backed")
			}
			if output == "decision: rejected" {
				negative := f.attestation(t, "rejected")
				if blockers := attestationAuthorityFor(f.store).runBackedReviewBlockers(f.bundle, negative); len(blockers) > 0 {
					t.Fatal(blockers)
				}
			}
		})
	}
}
func TestRunProvenanceMissingAttemptReceiptInvalidatesAuthority(t *testing.T) {
	f := provenanceFixture(t, "different-vendor", "implementation-model")
	att := f.attestation(t)
	attempts, e := readDelegatedReviewAttempts(f.store.Root, FilesOrNative(f.store.FS), f.store.capture.inventory, f.run.BundleID)
	if e != nil || len(attempts) != 1 {
		t.Fatal(attempts, e)
	}
	if e = os.Remove(attemptReceiptPath(f.store.Root, attempts[0])); e != nil {
		t.Fatal(e)
	}
	if _, e = Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
		t.Fatal("missing initial receipt retained machine proof")
	}
	if a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &att); a.ReviewerIdentity == ReviewRunMachineAttested {
		t.Fatal("missing receipt retained disclosure")
	}
}
func TestRunProvenanceTruncatedOutputAndPartialAudit(t *testing.T) {
	f := provenanceRunFixture(t, "different-vendor", "implementation-model", func(a *ReviewerAdapter) {
		a.Command = []string{"sh", "-c", `cat >/dev/null; printf 'decision: approved\n'; head -c 24000 /dev/zero | tr '\000' x`}
	})
	if f.run.Status != ReviewRunFailed || f.run.Provenance.OutputComplete {
		t.Fatal("fixture did not truncate", f.run.Status)
	}
	proof, e := Provenance(f.store).SignReviewRunProof(f.run.RunID, f.key, time.Hour, time.Now(), true)
	if e != nil {
		t.Fatal(e)
	}
	audit, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, proof.ProofID)
	if e != nil || audit.CompleteReview || audit.State != ReviewRunFailed {
		t.Fatal("truncated draft became a review", audit, e)
	}
	f = provenanceFixture(t, "different-vendor", "implementation-model", func(a *ReviewerAdapter) {
		a.Command = []string{"sh", "-c", `cat >/dev/null; printf 'session: private-fixture-ref\ndecision: rejected\n'; exit 75`}
		a.Limit = &ReviewerLimit{ExitCodes: []int{75}}
		a.Session = &ReviewerSession{Pattern: `session: (\S+)`}
		a.Resume = &ReviewerResume{Command: []string{"sh", "-c", `cat >/dev/null; printf 'decision: approved\n'`, "sh", "{session}"}}
	})
	audit, e = Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID)
	if e != nil || audit.State != ReviewRunInterrupted || audit.CompleteReview {
		t.Fatal("partial audit became review", audit, e)
	}
	if strings.Contains(f.run.Output, "private-fixture-ref") {
		t.Fatal("session leaked to public run")
	}
	if blockers := attestationAuthorityFor(f.store).runBackedReviewBlockers(f.bundle, f.attestation(t)); len(blockers) == 0 {
		t.Fatal("partial audit authorized review")
	}
}

func TestRunProvenanceAttestationCannotPredateExecutionOrProof(t *testing.T) {
	f := provenanceFixture(t, "different-vendor", "implementation-model")
	att := approvedBundleAttestation(f.bundle, "agent:reviewer")
	att.Run = &ReviewRunReference{RunID: f.run.RunID, ProofID: f.proof.ProofID}
	envelope, e := Attestations(f.store).SignReviewAttestation(att, f.key, nil, time.Now().Add(-time.Hour))
	if e != nil {
		return
	}
	verified, e := Attestations(f.store).VerifyReviewAttestationEnvelope(envelope)
	if e != nil {
		t.Fatal(e)
	}
	blockers := Attestations(f.store).PreflightReviewAttestation(verified, time.Now())
	if len(blockers) == 0 || !strings.Contains(strings.Join(blockers, ";"), "predates") {
		t.Fatal("backdated run association admitted", blockers)
	}
	if a := Assurances(f.store).DescribeReviewAssurance(f.bundle, &verified); a.ReviewerIdentity == ReviewRunMachineAttested {
		t.Fatal("backdated run association disclosed machine assurance")
	}
}

func TestRunProvenancePartialStdinAndUnstartedAudit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "head -c 16 >/dev/null")
	command.WaitDelay = time.Second
	wire := strings.Repeat("x", 4<<20)
	digest, n, complete, started, e := runProvenanceCommand(command, wire)
	if e == nil || !started || complete || n < 0 || n >= int64(len(wire)) || digest != digestBytes([]byte(wire)[:int(n)]) {
		t.Fatal("partial stdin claimed complete delivery", n, complete, started, e)
	}
	f := provenanceRunFixture(t, "different-vendor", "implementation-model", func(a *ReviewerAdapter) { a.Command = []string{"/nonexistent/provenance-fixture-command"} })
	if f.run.Status != ReviewRunFailed || f.run.Provenance.ExecutionState != "not-started" || f.run.Provenance.WireComplete || f.run.Provenance.WireDigest != "" {
		t.Fatal("unstarted run claimed transmitted brief", f.run)
	}
	proof, e := Provenance(f.store).SignReviewRunProof(f.run.RunID, f.key, time.Hour, time.Now(), true)
	if e != nil {
		t.Fatal(e)
	}
	audit, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, proof.ProofID)
	if e != nil || audit.CompleteReview || audit.State != ReviewRunFailed {
		t.Fatal("unstarted audit became review", audit, e)
	}
}

func TestRunProvenanceProjectConfigAndImmutablePublication(t *testing.T) {
	t.Run("project", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		writeReviewFixture(t, f.store.Root, ".pose/project.json", `{"schema_version":1,"project_id":"other-project"}`)
		if _, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("foreign declared project retained proof")
		}
	})
	t.Run("config", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		path := filepath.Join(f.store.Root, ".pose/policy/reviewers.json")
		raw, _ := os.ReadFile(path)
		raw = []byte(strings.Replace(string(raw), "implementation-model", "changed-model", 1))
		os.WriteFile(path, raw, 0644)
		if _, e := Provenance(f.store).VerifyReviewRunProof(f.run.RunID, f.proof.ProofID); e == nil {
			t.Fatal("changed policy retained proof")
		}
	})
	t.Run("publication", func(t *testing.T) {
		f := provenanceFixture(t, "different-vendor", "implementation-model")
		rel, _ := runProofPath(f.run, f.proof.ProofID)
		if e := publishLedgerJSON(f.store.Root, rel, f.proof); e != nil {
			t.Fatal(e)
		}
		altered := f.proof
		altered.Claim.OutputDigest = "changed"
		if e := publishLedgerJSON(f.store.Root, rel, altered); e == nil {
			t.Fatal("immutable proof overwritten")
		}
	})
}

func TestRunProvenancePreservesArgvZeroAndResolvesWorktreeCommand(t *testing.T) {
	f := provenanceFixture(t, "different-vendor", "implementation-model", func(a *ReviewerAdapter) {
		a.Command = []string{"sh", "-c", `test "$0" = sh || exit 2; cat >/dev/null; printf 'decision: approved\n'`}
	})
	if f.run.Status != ReviewRunCompleted {
		t.Fatal("logical argv0 changed", f.run.Failure)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "reviewer")
	if e := os.WriteFile(file, []byte("#!/bin/sh\nexit 0\n"), 0755); e != nil {
		t.Fatal(e)
	}
	resolved, e := resolveProvenanceExecutable("./reviewer", dir)
	if e != nil || resolved != file {
		t.Fatal("relative executable not resolved in worktree", resolved, e)
	}
}

func TestRunProvenanceLiveOptInDoesNotGrandfatherPrefix(t *testing.T) {
	root, s := reviewBundleFixture(t)
	useIssuerHome(t)
	key, e := CreateIssuerKey("", "fixture-trust", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, ".pose/policy/review.json")
	raw, _ := os.ReadFile(path)
	var policy map[string]any
	json.Unmarshal(raw, &policy)
	policy["reviewer_independence"] = map[string]string{"spec": "different-actor"}
	policy["identity_assurance"] = map[string]string{"spec": "declared"}
	policy["authority_project"] = "fixture-project"
	policy["authority_audience"] = "fixture-audience"
	policy["trusted_attestation_issuers"] = []string{key.Pin()}
	raw, _ = json.Marshal(policy)
	os.WriteFile(path, raw, 0644)
	bundle, e := Sealer(s).SealReviewBundle("spec:backend", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	att, _, e := Attestations(s).SignableReviewAttestation(approvedBundleAttestation(bundle, "agent:independent-legacy-prefix"), time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if blockers := validateBundleAttestation(attestationChecksFor(s).validateBundleAttestationWith, bundle, att); len(blockers) > 0 {
		t.Fatal("non-adopting declared compatibility changed", blockers)
	}
	policy["delegated_review"] = true
	raw, _ = json.Marshal(policy)
	os.WriteFile(path, raw, 0644)
	blockers := validateBundleAttestation(attestationChecksFor(s).validateBundleAttestationWith, bundle, att)
	if len(blockers) == 0 || !strings.Contains(strings.Join(blockers, ";"), "signed run reference") {
		t.Fatal("old declared gate exempted prefix after live adoption", blockers)
	}
}

func TestRunProvenanceRelativeScriptKeepsOriginalExecPath(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "reviewer.sh")
	body := "#!/bin/sh\ntest \"$0\" = ./reviewer.sh || exit 7\ncat >/dev/null\nprintf 'decision: approved\\n'\n"
	if e := os.WriteFile(script, []byte(body), 0755); e != nil {
		t.Fatal(e)
	}
	selected, hashed, e := provenanceExecutableSelection("./reviewer.sh", root)
	if e != nil || selected != "./reviewer.sh" || hashed != script {
		t.Fatal(selected, hashed, e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, selected)
	command.Dir = root
	command.Args[0] = "./reviewer.sh"
	var output bytes.Buffer
	command.Stdout = &output
	_, _, complete, started, e := runProvenanceCommand(command, "fixture brief")
	if e != nil || !complete || !started || !strings.Contains(output.String(), "decision: approved") {
		t.Fatal("relative shebang argv0 changed", complete, started, e, output.String())
	}
}

// Review round 26: a transcript lost from another run does not invalidate an
// intact run's signed proof; only the run's own transcript is verified.
func TestRunProvenanceIgnoresAnotherRunsLostTranscript(t *testing.T) {
	f := provenanceFixture(t, "openai", "review-model")
	plan, e := DispatchPlans(f.store).PlanReviewDispatch(f.bundle.BundleID, "review", "a second run", "fake", "a second opinion")
	if e != nil {
		t.Fatal(e)
	}
	other, e := DispatchRuns(f.store).RunReviewDispatch(plan, time.Now)
	if e != nil || other.RunID == f.run.RunID || other.Supersedes == f.run.RunID {
		t.Fatalf("second run: %+v %v", other, e)
	}
	if e = os.Remove(filepath.Join(f.store.Root, filepath.FromSlash(other.TranscriptPath))); e != nil {
		t.Fatal(e)
	}
	// Whether the run stands is read from the records and its own transcript:
	// the other run's loss does not unseat it. The proof's lineage is read
	// per scope (spec pose-governance-ledgers-indexed-by-scope D1), so a loss
	// in another scope does not reach it either.
	records, _, e := ReviewRuns(f.store).reviewRunRecords()
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range records {
		if r.RunID == f.run.RunID {
			if why := ReviewRuns(f.store).ReviewRunRecordStands(r); why != "" {
				t.Fatal(why)
			}
			return
		}
	}
	t.Fatal("the run's record is missing")
}

// Spec pose-batch-review-checks-out-the-batch-head: a run checked out at the
// batch head is signed and verified with the batch section its record yields.
func TestRunProvenanceReplaysTheBatchHeadSection(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "review-model")
	root := f.store.Root
	git := func(args ...string) string {
		t.Helper()
		out, e := exec.Command("git", append([]string{"-C", root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %v %s", args, e, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("add", "-A")
	git("commit", "-q", "--allow-empty", "-m", "another spec", "-m", "POSE-Spec: frontend")
	head := git("rev-parse", "HEAD")
	plan, e := DispatchPlans(f.store).WithBatchHead(context.Background(), "").PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "a batch review")
	if e != nil {
		t.Fatal(e)
	}
	run, e := DispatchRuns(f.store).RunReviewDispatch(plan, time.Now)
	if e != nil || run.CheckoutBasis != CheckoutBasisBatchHead || run.SealedCommit != head || len(run.BatchCommits) != 1 {
		t.Fatalf("batch-head run: %+v %v", run, e)
	}
	proof, e := Provenance(f.store).SignReviewRunProof(run.RunID, f.key, time.Hour, time.Now(), true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Provenance(f.store).VerifyReviewRunProof(run.RunID, proof.ProofID); e != nil {
		t.Fatal(e)
	}
}

func TestRunProvenanceReaderKeepsInventoryAndClockLocal(t *testing.T) {
	f := provenanceFixture(t, "different-vendor", "implementation-model")
	reader := ReviewRuns(f.store)
	for i := 0; i < 2; i++ {
		before := reviewInventoryBudgetsMade.Load()
		run, err := reader.LoadProvenanceReviewRun(f.run.RunID)
		if err != nil || run.RunID != f.run.RunID {
			t.Fatalf("read %d: %q, %v", i, run.RunID, err)
		}
		if made := reviewInventoryBudgetsMade.Load() - before; made != 1 {
			t.Fatalf("read %d used %d allowances, want one", i, made)
		}
	}
	now := time.Now()
	current := Provenance(atReviewTime(f.store, now))
	expired := Provenance(atReviewTime(f.store, now.Add(2*time.Hour)))
	verify := func(p RunProvenance) error {
		_, err := p.VerifyReviewRunProofForReading(f.run.RunID, f.proof.ProofID)
		return err
	}
	if err := verify(current); err != nil {
		t.Fatal(err)
	}
	if err := verify(expired); err == nil {
		t.Fatal("nested verification dropped the future clock")
	}
	if err := verify(current); err != nil {
		t.Fatalf("future clock leaked into current reader: %v", err)
	}
}
