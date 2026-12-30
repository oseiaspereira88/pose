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
	wrong := e
	wrong.Provider = "github-actions"
	if got := ReplayRelease(m, []ReleaseEvent{tag, event("published", wrong)}, policy, e.Commit); len(got.Gaps) == 0 {
		t.Fatal("signed report with the verifier's provider accepted as publisher")
	}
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

// The v1 policy in these tags predates signed publication reports. Use the
// shipped ledger so this regression also runs in a source archive without Git.
func TestHistoricalActionsPublications(t *testing.T) {
	root := "../../.."
	policy := ReleasePolicy{
		SchemaVersion: 1, AdoptedAt: "2026-08-03",
		TagPattern: `^v[0-9]+\.[0-9]+\.[0-9]+$`, LegacyCutoff: "v0.15.0",
		Provider: "github", Repository: "oseiaspereira88/pose", RequireVerify: true,
	}
	for _, version := range []string{"v2.0.1", "v2.0.2", "v3.0.0", "v4.0.0", "v4.0.1", "v5.0.0", "v5.0.1", "v5.0.2", "v5.0.3", "v5.0.4", "v5.0.5", "v5.0.6", "v5.0.7", "v5.0.8"} {
		t.Run(version, func(t *testing.T) {
			m, err := LoadReleaseManifest(root, version)
			if err != nil {
				t.Fatal(err)
			}
			events, err := LoadReleaseEvents(root, version)
			if err != nil || len(events) < 3 {
				t.Fatalf("journal: %v (%d events)", err, len(events))
			}
			events = events[:3]
			commit := events[0].Evidence.Commit
			if m.PolicyDigest != ReleaseDigest(policy) {
				t.Fatalf("wrong policy %s", ReleaseDigest(policy))
			}
			before := ReleaseDigest(events)
			p := ReplayRelease(m, events, policy, commit)
			if len(p.Gaps) != 0 || p.State != "verified" || !p.Assurance.Complete ||
				p.Assurance.Publisher != "github-actions" || p.Assurance.Trust != "declared-only" ||
				!strings.Contains(strings.Join(p.Assurance.Limits, " "), "github-actions") || ReleaseDigest(events) != before {
				t.Fatalf("state %s, gaps %v, limits %v", p.State, p.Gaps, p.Assurance.Limits)
			}
			reject := func(label string, manifest *ReleaseManifest, journal []ReleaseEvent, cut ReleasePolicy, tag string) {
				t.Helper()
				if got := ReplayRelease(manifest, journal, cut, tag); len(got.Gaps) == 0 || got.State == "verified" || got.Assurance.Complete {
					t.Errorf("%s accepted: %s", label, got.State)
				}
			}
			reject("candidate", m, events, policy, "")
			reject("other tag", m, events, policy, strings.Repeat("b", 40))
			reject("incomplete history", m, events[:2], policy, commit)
			other := policy
			other.Provider = "another"
			reject("different policy", m, events, other, commit)
			changed := *m
			changed.NotesDigest = "sha256:" + strings.Repeat("0", 64)
			reject("different manifest", &changed, events, policy, commit)
			retry := events[1]
			retry.Evidence.Supersedes = retry.EvidenceDigest
			retry.EvidenceDigest = ReleaseDigest(retry.Evidence)
			retry.RecordedAt = events[2].RecordedAt
			reject("later publication", m, append(events[:3:3], retry), policy, commit)
			edited := append([]ReleaseEvent(nil), events...)
			edited[1].Evidence.WorkflowRun += "0"
			edited[1].EvidenceDigest = ReleaseDigest(edited[1].Evidence)
			edited[2].Evidence.Publication = edited[1].EvidenceDigest
			edited[2].EvidenceDigest = ReleaseDigest(edited[2].Evidence)
			reject("rewritten publisher and rebound verifier", m, edited, policy, commit)
		})
	}
}
