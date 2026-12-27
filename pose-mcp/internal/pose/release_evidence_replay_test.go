package pose

import (
	"strings"
	"testing"
	"time"
)

func TestReleaseEvidenceReplay(t *testing.T) {
	m := &ReleaseManifest{Version: "v1.0.0"}
	now := time.Now()
	digest := "sha256:" + strings.Repeat("1", 64)
	e := ReleaseEvidence{SchemaVersion: 1, Provider: "git", Repository: "owner/project", Version: m.Version, Tag: m.Version, Commit: strings.Repeat("a", 40), URL: "https://example.org/v1", PublishedAt: now.UTC().Format(time.RFC3339)}
	pub, ver := newSSHTestKey(t, true), newSSHTestKey(t, true)
	policy := ReleasePolicy{EvidenceContract: 2, PublisherKey: pub.line("publisher"), VerifierKey: ver.line("verifier"), Provider: "github", VerifierProvider: "github-actions", Repository: e.Repository}
	event := func(state string, e ReleaseEvidence) ReleaseEvent {
		if state == "verified" {
			e.Signature = ver.sign("pose-release-verified", CanonicalJSON(e), sshSKUserPresent)
		}
		if state == "published" {
			e.Signature = pub.sign("pose-release-published", CanonicalJSON(e), sshSKUserPresent)
		}
		return NewReleaseEvent(m.Version, state, e, now)
	}
	tag := event("tagged", e)
	e.Provider = "github"
	e.Assets = map[string]string{"linux": digest, "mac": digest}
	published := event("published", e)
	v := e
	v.Publication = published.EvidenceDigest
	v.Provider = "github-actions"
	v.WorkflowRun = "run-1"
	v.Methods = map[string]string{"linux": "native"}
	v.Platforms = map[string]string{"linux": "linux/amd64"}
	full := event("verified", v)
	project := func(events ...ReleaseEvent) ReleaseProjection { return ReplayRelease(m, events, policy, e.Commit) }
	p := project(tag, published, full)
	if p.State != "verified" || !p.Assurance.Complete || p.Assurance.Assets["mac"].Method != "digest" {
		t.Fatal(p.Gaps)
	}
	v.Assets = map[string]string{"linux": digest}
	if p = project(tag, published, event("verified", v)); p.State != "published" || p.Assurance.Complete || len(p.Gaps) > 0 {
		t.Fatal(p)
	}
	bad := full
	bad.Evidence.Assets = map[string]string{"linux": "sha256:" + strings.Repeat("2", 64)}
	if len(project(tag, published, bad).Gaps) == 0 {
		t.Fatal("old digest")
	}
	bad.EvidenceDigest = ReleaseDigest(bad.Evidence)
	if len(project(tag, published, bad).Gaps) == 0 {
		t.Fatal("invalid signature")
	}
	v.Assets = bad.Evidence.Assets
	if len(project(tag, published, event("verified", v)).Gaps) == 0 {
		t.Fatal("mismatched digest")
	}
	v.Assets = map[string]string{"extra": digest}
	if len(project(tag, published, event("verified", v)).Gaps) == 0 {
		t.Fatal("unknown asset")
	}
	e.Supersedes = published.EvidenceDigest
	retry := event("published", e)
	if p = project(tag, published, full, retry); p.State != "published" || p.Assurance.Complete || p.Assurance.Verifier != "" {
		t.Fatal(p.Gaps)
	}
	if len(project(tag, published, retry, full).Gaps) == 0 {
		t.Fatal("old proof")
	}
	if len(project(published).Gaps) == 0 {
		t.Fatal("no tag")
	}
	if len(ReplayRelease(m, []ReleaseEvent{tag}, policy, strings.Repeat("b", 40)).Gaps) == 0 {
		t.Fatal("foreign commit")
	}
}
