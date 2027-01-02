package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-public-claims-publication-provenance.

func writeReleaseRecord(t *testing.T, root, version string, events ...string) {
	t.Helper()
	dir := filepath.Join(root, ".pose", "releases", version)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "manifest.json"), string(posemodel.CanonicalJSON(posemodel.NewReleaseManifest(version, "", "2026-10-02T00:00:00Z", []posemodel.ReleaseFragment{}, posemodel.ReleasePolicy{SchemaVersion: 1, VersionSource: &posemodel.ReleaseVersionSource{Path: "VERSION", Kind: "text"}}, posemodel.ChangelogPolicy{}, map[string]string{"source": "VERSION", "kind": "text", "value": version}))))
	if len(events) > 0 {
		// Once a release is tagged, the tag's tree holds its snapshot: that is what makes the
		// events evidence and not a claim.
		mustWrite(t, filepath.Join(root, ".pose", "changelogs", version+".md"), posemodel.RenderReleaseNotes(version, []posemodel.ReleaseFragment{}, posemodel.ChangelogPolicy{}))
		mustWrite(t, filepath.Join(root, ".pose", "policy", "release.json"), `{"schema_version":1,"adopted_at":"","tag_pattern":"","allow_empty":false,"legacy_cutoff":"","provider":"","repository":"","require_verification":false,"version_source":{"path":"VERSION","kind":"text"}}`)
		mustWrite(t, filepath.Join(root, "VERSION"), version+"\n")
		git := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
			git("init", "-q")
		}
		git("add", "-A")
		git("commit", "-q", "-m", "tag "+version)
		git("tag", version)
		// Events follow the fixture tag. Replay checks the evidence digest,
		// the immutable commit and asset identity before accepting publication.
		at := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
		evidence := posemodel.ReleaseEvidence{SchemaVersion: 1, Provider: "github", Repository: "fixture/example", Version: version, Tag: version, Commit: fixtureGit(t, root, "rev-parse", version+"^{commit}")}
		var lines []string
		for _, state := range events {
			if state == "published" {
				evidence.PublishedAt = at.Format(time.RFC3339)
				evidence.URL = "https://example.invalid/" + version
				evidence.Assets = map[string]string{"fixture.tar.gz": posemodel.ReleaseDigest("fixture")}
			}
			event := posemodel.NewReleaseEvent(version, state, evidence, at)
			raw, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, string(raw))
		}
		mustWrite(t, filepath.Join(dir, "events.jsonl"), strings.Join(lines, "\n")+"\n")
	}
}

func claimsProvenance(t *testing.T, root string) publicVersionProvenance {
	t.Helper()
	code, out := runClaims(t, root, "--json")
	if code != 0 {
		t.Fatalf("exit=%d out=%s", code, out)
	}
	var payload struct {
		Released   string                  `json:"released_version"`
		Provenance publicVersionProvenance `json:"version_provenance"`
		Deprecated map[string]string       `json:"deprecated_fields"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if payload.Released != payload.Provenance.CandidateVersion || payload.Deprecated["released_version"] == "" {
		t.Fatalf("legacy field must keep the candidate and be marked deprecated: %+v", payload)
	}
	return payload.Provenance
}

func TestPublicClaimsReportsAPreparedCandidateAsPreparedNeverPublished(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "POSE 1.7.10\n")
	writeReleaseRecord(t, root, "v1.7.10")
	writeReleaseRecord(t, root, "v1.7.9", "tagged", "published")

	p := claimsProvenance(t, root)
	if p.CandidateVersion != "1.7.10" || p.CandidateState != "prepared" || p.PreparedVersion != "1.7.10" {
		t.Fatalf("prepared candidate misreported: %+v", p)
	}
	if p.PublishedVersion != "1.7.9" || p.PublishedVersionState != "published" || !strings.HasSuffix(p.PublishedSource, "v1.7.9/events.jsonl") {
		t.Fatalf("the latest proven publication is the older release: %+v", p)
	}

	_, out := runClaims(t, root, "--strict")
	if !strings.Contains(out, "public-claims.candidate_state=prepared") || !strings.Contains(out, "public-claims.published_version=1.7.9 (published") {
		t.Fatalf("terminal does not separate prepared from published: %s", out)
	}
}

func TestPublicClaimsWithoutRetainedPublicationEvidenceSaysUnproven(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "POSE 1.7.10\n")

	p := claimsProvenance(t, root)
	if p.CandidateState != "unprepared" || p.PublishedVersion != "" || p.PublishedVersionState != "unproven" {
		t.Fatalf("local metadata alone was read as more than a candidate: %+v", p)
	}
	_, out := runClaims(t, root, "--strict")
	if !strings.Contains(out, "public-claims.published_version=unproven") {
		t.Fatalf("missing publication evidence not rendered as unproven: %s", out)
	}
}

func TestPublicClaimsRejectsAPublicationWithLifecycleGaps(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeClaimsFixture(t, root, `{"path":"README.md","version_claims":"current-only"}`)
	writeSurface(t, root, "README.md", "POSE 1.7.10\n")
	// published without a tagged predecessor is a gap, not proof.
	writeReleaseRecord(t, root, "v1.7.10", "published")
	p := claimsProvenance(t, root)
	if p.PublishedVersion != "" {
		t.Fatalf("a publication record with lifecycle gaps was accepted as proof: %+v", p)
	}
}
