package pose

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type ReleaseAssetObservation struct {
	Digest   string `json:"digest"`
	Platform string `json:"platform"`
	Method   string `json:"method"`
	Matched  bool   `json:"matched"`
}
type ReleaseAssurance struct {
	Mode             string                             `json:"mode"`
	EvidenceContract int                                `json:"evidence_contract"`
	Publisher        string                             `json:"publisher,omitempty"`
	Verifier         string                             `json:"verifier,omitempty"`
	Run              string                             `json:"run,omitempty"`
	Publication      string                             `json:"publication_digest,omitempty"`
	Assets           map[string]ReleaseAssetObservation `json:"assets,omitempty"`
	Complete         bool                               `json:"complete"`
	Trust            string                             `json:"trust"`
	TagPattern       string                             `json:"tag_pattern,omitempty"`
	RequireVerify    bool                               `json:"require_verification"`
	Limits           []string                           `json:"limits"`
}

var eventCommit = regexp.MustCompile("^[a-f0-9]{40}$")
var eventSHA = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

func validateEvidencePolicy(p ReleasePolicy) error {
	if p.EvidenceContract == 0 {
		return nil
	}
	if p.EvidenceContract != 2 || p.VerifierProvider == "" || p.Provider == "" || p.Repository == "" {
		return fmt.Errorf("invalid release evidence contract")
	}
	a, e := ParseAuthorizedKey(p.PublisherKey)
	b, f := ParseAuthorizedKey(p.VerifierKey)
	if e != nil || f != nil || a.Fingerprint() == b.Fingerprint() {
		return fmt.Errorf("distinct publisher and verifier keys required")
	}
	if p.TagPattern != "" {
		_, e = regexp.Compile(p.TagPattern)
		return e
	}
	return nil
}

func checkReleaseRole(policy ReleasePolicy, state string, e ReleaseEvidence) error {
	if state != "published" && state != "verified" {
		return nil
	}
	if state == "published" && policy.Provider != "" && policy.Provider != e.Provider {
		return fmt.Errorf("publisher differs from cut policy")
	}
	if policy.EvidenceContract == 0 {
		return nil
	}
	key := policy.PublisherKey
	if state == "verified" {
		if e.Provider != policy.VerifierProvider || strings.TrimSpace(e.WorkflowRun) == "" {
			return fmt.Errorf("verifier provider and run required")
		}
		key = policy.VerifierKey
	}
	public, err := ParseAuthorizedKey(key)
	if err != nil {
		return err
	}
	sig := e.Signature
	e.Signature = ""
	checked, err := VerifySSHSignature(sig, "pose-release-"+state, CanonicalJSON(e))
	if err != nil || public.Fingerprint() != checked.Key.Fingerprint() {
		return fmt.Errorf("untrusted %s signature", state)
	}
	return nil
}

// legacyActionsPublication recognizes only the original v1 journals present
// before role enforcement (23881da8e). The publisher field there named the
// workflow runner. Neither its name nor a GitHub URL proves an identity.
// Bind the tag commit, policy, manifest and the entire original sequence,
// leaving subsequent journal entries subject to the ordinary role checks.
func legacyActionsPublication(commit string, policy ReleasePolicy, manifest *ReleaseManifest, events []ReleaseEvent) bool {
	if policy.EvidenceContract != 0 || policy.Provider != "github" || len(events) < 3 ||
		events[1].State != "published" || events[1].Evidence.Provider != "github-actions" {
		return false
	}
	switch ReleaseDigest([]any{commit, policy, manifest, events[:3]}) {
	case "sha256:954a94c894630ddb8489cadbfdae0fb2555cbb49b80bacb266653738d6ac7d0a": // v2.0.1
		return true
	case "sha256:9c8f0702a899610f4a62cc1781c45a756f6966209097c2e0d2d9ada4c6b4024d": // v2.0.2
		return true
	case "sha256:dcba58d3586fe2c23dd32f5713533d1cb4b45b2a7957bfac4f5e94cd6e309aac": // v3.0.0
		return true
	case "sha256:ce13cd476de3d0355cd61a591e597a443d1f061d8ea26cac34f0a96bf51d9b0e": // v4.0.0
		return true
	case "sha256:36edcd02600c2c65ed76be125aede19e11645f63bc89965f1c353678de747f2c": // v4.0.1
		return true
	case "sha256:0e98a8a192c4bce8da688ef0b7077c5c8afd53ed48cf13857cea1a2c3f263e49": // v5.0.0
		return true
	case "sha256:188149dad57f621c941884752ae2f76118c3b6d035a0a7f8782c5a7cff0c89e9": // v5.0.1
		return true
	case "sha256:c636eedb1c8bdca95c242dcd141fb575d7970b75c56513e181b1fcbeed5c1088": // v5.0.2
		return true
	case "sha256:2838b559867a7eec88e144520bfdae9704a38cf5557851dd22ee15cd81344c3d": // v5.0.3
		return true
	case "sha256:1d2a02588a2b345d4d9088816e1fe1804dce559d33f907410950d4a5d0191b17": // v5.0.4
		return true
	case "sha256:c2d059b9c29d7a44ebb819076945a84bb4cb0b3c9a7df6b1e0c9337b22b65780": // v5.0.5
		return true
	case "sha256:c7086023ff0ff2b579dadd32ad39dfe28873561d81006514c3b279cae18b2914": // v5.0.6
		return true
	case "sha256:7382131e47de0f3f87f7b99b933c4b5c7d9588f89356eceb8b02c9b4afab8a43": // v5.0.7
		return true
	case "sha256:355e27ac783a8ca661d138da0f3b60a90442feb34a99ebd6d8989341d504b175": // v5.0.8
		return true
	}
	return false
}

// ReplayRelease evaluates the tagged contract without consulting today's policy.
func ReplayRelease(manifest *ReleaseManifest, events []ReleaseEvent, policy ReleasePolicy, commit string) ReleaseProjection {
	p := ReleaseProjection{Version: manifest.Version, State: "prepared", Manifest: manifest, Events: events, Gaps: []string{}}
	a := &p.Assurance
	a.Mode = "candidate-current"
	if commit != "" {
		a.Mode = "tagged-history"
	}
	a.Trust = "declared-only"
	a.TagPattern = policy.TagPattern
	a.RequireVerify = policy.RequireVerify
	a.EvidenceContract = policy.EvidenceContract
	a.Limits = []string{"Only the named channel and reported assets are observed. Provider strings and URLs do not prove execution or independent judgment."}
	if policy.EvidenceContract == 0 {
		a.Limits = append(a.Limits, "Legacy v1. Tag pattern and require_verification are configuration only. Adoption of signed reports requires two distinct trusted keys on a future cut.")
	} else if err := validateEvidencePolicy(policy); err != nil {
		p.Gaps = append(p.Gaps, err.Error())
		return p
	} else if policy.TagPattern != "" && !regexp.MustCompile(policy.TagPattern).MatchString(p.Version) {
		p.Gaps = append(p.Gaps, "tag violates adopted pattern")
		return p
	}
	repo := policy.Repository
	seen := map[string]bool{}
	var last time.Time
	for i, event := range events {
		e := event.Evidence
		fail := func(reason string) ReleaseProjection {
			p.Gaps = append(p.Gaps, fmt.Sprintf("event %d: %s", i+1, reason))
			if p.State == "verified" {
				p.State = "published"
				a.Complete = false
			}
			return p
		}
		at, err := time.Parse(time.RFC3339, event.RecordedAt)
		if err != nil || at.Before(last) || event.SchemaVersion != 1 || event.Version != manifest.Version || event.EvidenceDigest != ReleaseDigest(e) {
			return fail("invalid event schema, identity, time or evidence digest")
		}
		last = at
		if err := ValidateReleaseEvidence(event.State, p.Version, e); err != nil {
			return fail(err.Error())
		}
		if commit == "" {
			commit = e.Commit
		}
		if repo == "" {
			repo = e.Repository
		}
		if e.Repository != repo || e.Commit != commit {
			return fail("repository or tag commit mismatch")
		}
		if i == 1 && a.Mode == "tagged-history" && legacyActionsPublication(commit, policy, manifest, events) {
			a.Limits = append(a.Limits, "The original v1 publication recorded github-actions as the workflow runner for GitHub. Publisher identity is not authenticated.")
		} else if err := checkReleaseRole(policy, event.State, e); err != nil {
			return fail(err.Error())
		}
		identity := event.State + "/" + event.EvidenceDigest
		if seen[identity] {
			return fail("duplicate event")
		}
		seen[identity] = true
		if event.State != "published" && e.Supersedes != "" {
			return fail("only publication can supersede")
		}
		switch event.State {
		case "tagged":
			if p.State != "prepared" && p.State != "failed" {
				return fail("illegal tag transition")
			}
			p.State = "tagged"
		case "published":
			if a.Publication == "" {
				if p.State != "tagged" || e.Supersedes != "" {
					return fail("published event lacks tagged predecessor")
				}
			} else if e.Supersedes != a.Publication || p.State == "yanked" {
				return fail("conflicting publication needs current predecessor")
			}
			a.Publication = event.EvidenceDigest
			a.Publisher = e.Provider
			a.Verifier, a.Run = "", ""
			a.Complete = false
			a.Assets = map[string]ReleaseAssetObservation{}
			for name, digest := range e.Assets {
				a.Assets[name] = ReleaseAssetObservation{Digest: digest, Platform: "unknown", Method: "unavailable"}
			}
			if policy.EvidenceContract == 2 {
				a.Trust = "publisher-signature"
			}
			p.State = "published"
		case "verified":
			if p.State != "published" || e.Publication != a.Publication {
				return fail("verified evidence is not bound to current publication")
			}
			coverage := map[string]ReleaseAssetObservation{}
			for name, asset := range a.Assets {
				asset.Matched = false
				asset.Method = "unavailable"
				asset.Platform = "unknown"
				coverage[name] = asset
			}
			for name, digest := range e.Assets {
				asset, ok := coverage[name]
				if !ok || asset.Digest != digest {
					return fail("extra or mismatched asset " + name)
				}
				asset.Matched = true
				asset.Method = "digest"
				if method := e.Methods[name]; method != "" {
					asset.Method = method
				}
				if platform := e.Platforms[name]; platform != "" {
					asset.Platform = platform
				}
				coverage[name] = asset
			}
			a.Assets = coverage
			a.Verifier, a.Run = e.Provider, e.WorkflowRun
			a.Complete = len(e.Assets) == len(coverage)
			if a.Complete {
				p.State = "verified"
			}
			if policy.EvidenceContract == 2 {
				a.Trust = "publisher-and-verifier-signatures"
			}
		case "failed":
			if p.State == "yanked" || p.State == "failed" {
				return fail("illegal failure transition")
			}
			p.State = "failed"
			a.Complete = false
		case "yanked":
			if p.State != "published" && p.State != "verified" {
				return fail("yanked event lacks published predecessor")
			}
			p.State = "yanked"
		default:
			return fail("unknown event state " + event.State)
		}
	}
	return p
}

func ProjectRelease(manifest *ReleaseManifest, events []ReleaseEvent) ReleaseProjection {
	return ReplayRelease(manifest, events, ReleasePolicy{}, "")
}

func ProjectReleaseAtTag(root string, m *ReleaseManifest, events []ReleaseEvent, commit string) ReleaseProjection {
	policy, _, err := releasePolicyAt(root, commit)
	p := ReplayRelease(m, events, policy, commit)
	if err != nil && len(events) > 0 {
		p.Gaps = append(p.Gaps, "tagged release policy unavailable")
	}
	return p
}
func ValidateReleaseEvidence(event, target string, e ReleaseEvidence) error {
	if ValidateReleaseVersion(target) != nil || strings.TrimSpace(e.Provider) == "" || strings.TrimSpace(e.Repository) == "" {
		return fmt.Errorf("missing release identity")
	}
	if e.SchemaVersion != 1 || e.Version != target || e.Tag != target || e.Provider == "" || e.Repository == "" || !eventCommit.MatchString(e.Commit) {
		return fmt.Errorf("evidence identity must include schema, provider, repository, version/tag and immutable commit")
	}
	if event == "published" || event == "verified" {
		if e.URL == "" || e.PublishedAt == "" || len(e.Assets) == 0 {
			return fmt.Errorf("publication/verification evidence requires URL, time and assets")
		}
		for name, digest := range e.Assets {
			if name == "" || filepath.Base(name) != name || !eventSHA.MatchString(digest) {
				return fmt.Errorf("invalid asset digest for %s", name)
			}
		}
		if _, err := time.Parse(time.RFC3339, e.PublishedAt); err != nil {
			return fmt.Errorf("invalid publication time")
		}
		for n, m := range e.Methods {
			if e.Assets[n] == "" || (m != "native" && m != "digest" && m != "signature" && m != "provenance") {
				return fmt.Errorf("unknown verification method or asset")
			}
			if m == "native" && e.Platforms[n] == "" {
				return fmt.Errorf("native execution needs platform")
			}
		}
		for n := range e.Platforms {
			if e.Assets[n] == "" {
				return fmt.Errorf("unknown platform asset")
			}
		}
		parsed, err := url.Parse(e.URL)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return fmt.Errorf("publication URL must be canonical HTTPS without credentials")
		}
	}
	if event == "verified" && e.Publication == "" {
		return fmt.Errorf("verified evidence requires publication_digest")
	}
	return nil
}
