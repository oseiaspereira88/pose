package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSourceFixture(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func validSourceObligations(t *testing.T) func([]Obligation, error) []Obligation {
	return func(items []Obligation, err error) []Obligation {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range items {
			if err := ValidateObligation(o); err != nil {
				t.Fatalf("invalid obligation: %v", err)
			}
			if !strings.Contains(o.Source.Ref.String(), "/project:proj.test#") {
				t.Fatalf("a project-level obligation does not originate on the project: %s", o.Source.Ref.String())
			}
		}
		return items
	}
}

// An open docs review mark is owed by the doc's owner until resolved.
func TestAttentionSourceDocsReviewMarksAreOwed(t *testing.T) {
	root := t.TempDir()
	writeSourceFixture(t, root, ".pose/docs.json", `{"schema_version":1,"entries":[{"path":"docs/guide.md","doc_type":"howto","owner":"@docs-team"}]}`)
	writeSourceFixture(t, root, ".pose/docs-review.jsonl", `{"at":"2026-10-01T00:00:00Z","doc":"docs/guide.md","kind":"marked","trigger":"spec:demo"}
{"at":"2026-10-02T00:00:00Z","doc":"docs/old.md","kind":"marked","trigger":"spec:demo"}
{"at":"2026-10-03T00:00:00Z","doc":"docs/old.md","kind":"resolved","outcome":"no_change_needed","reason":"unaffected"}
`)
	items := validSourceObligations(t)(docsProjectionFor(ProjectRead{Root: root}).docsReviewObligations("proj.test"))
	if len(items) != 1 || items[0].Source.Detail != "docs/guide.md" || items[0].Recipient.Principal != "@docs-team" || items[0].Waiting != WaitingActor {
		t.Fatalf("docs review obligations = %+v", items)
	}
}

// A mechanism with a stale trigger is owed a reassessment; a retired one is not.
func TestAttentionSourceCapabilityTriggersAreOwed(t *testing.T) {
	root := t.TempDir()
	writeSourceFixture(t, root, ".pose/capabilities/assessment.md", strings.Replace(validAssessment, "- gaps: RBAC mapping open; retrieval is lexical\n", "- gaps: RBAC mapping open; retrieval is lexical\n- stale: since=2026-10-02T00:00:00Z;trigger=spec:demo\n", 1))
	store := ProjectRead{Root: root}
	assessment, err := Capabilities(store).LoadCapabilityAssessment()
	if err != nil {
		t.Fatal(err)
	}
	stale := 0
	for _, m := range assessment.Mechanisms {
		if len(m.StaleTriggers) > 0 && !m.Retired {
			stale++
		}
	}
	items := validSourceObligations(t)(capabilityTriggerObligations(Capabilities(store), "proj.test"))
	if len(items) != stale || stale == 0 {
		t.Fatalf("capability obligations = %+v (stale mechanisms %d)", items, stale)
	}
}

// Only releases newer than the newest verified one are in flight. A release counts as tagged,
// published or verified only with a tag whose tree holds its intact snapshot.
func TestAttentionSourceReleaseQueueSkipsSupersededReleases(t *testing.T) {
	r := newReleaseRepo(t, "v1.1.0")
	relGit(t, r.root, "tag", "v1.1.0")
	r.addVersion(t, "v1.0.0")
	r.addVersion(t, "v1.2.0")
	root := r.root
	commit, _, err := ResolveReleaseTag(root, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	evidence := ReleaseEvidence{SchemaVersion: 1, Version: "v1.1.0", Tag: "v1.1.0", Provider: "github", Repository: "owner/repo", Commit: commit, Assets: map[string]string{"asset": "sha256:" + strings.Repeat("b", 64)}, URL: "https://example.org/release", PublishedAt: "2026-10-02T00:00:00Z"}
	var journal strings.Builder
	for _, state := range []string{"tagged", "published", "verified"} {
		event := NewReleaseEvent(evidence.Version, state, evidence, time.Now())
		if err := json.NewEncoder(&journal).Encode(event); err != nil {
			t.Fatal(err)
		}
		if state == "published" {
			evidence.Publication = event.EvidenceDigest
		}
	}
	writeSourceFixture(t, root, ".pose/releases/v1.1.0/events.jsonl", journal.String())
	writeSourceFixture(t, root, ".pose/releases/v1.0.0/events.jsonl", `{"version":"v1.0.0","state":"failed"}
`)
	items := validSourceObligations(t)(releaseQueueObligations(ReleaseHistory(ProjectRead{Root: root}).GetReleaseStatus, "proj.test"))
	if len(items) != 1 || items[0].Source.Detail != "v1.2.0" || items[0].ReasonCode != "release-prepared" {
		t.Fatalf("release queue = %+v", items)
	}
	// A verified release whose tag does not hold an intact snapshot does not retire the older ones.
	relGit(t, root, "tag", "-d", "v1.1.0")
	if items := validSourceObligations(t)(releaseQueueObligations(ReleaseHistory(ProjectRead{Root: root}).GetReleaseStatus, "proj.test")); len(items) < 2 {
		t.Fatalf("a verified claim without a tag retired the queue: %+v", items)
	}
	relGit(t, root, "tag", "v1.1.0", r.headCommit(t, "v1.1.0"))
	// A later release that was tagged abandons the prepared one.
	r.addVersion(t, "v1.3.0")
	relGit(t, root, "tag", "v1.3.0")
	evidence.Version, evidence.Tag, evidence.Publication = "v1.3.0", "v1.3.0", ""
	evidence.Commit, _, err = ResolveReleaseTag(root, evidence.Tag)
	if err != nil {
		t.Fatal(err)
	}
	tagEvent, _ := json.Marshal(NewReleaseEvent(evidence.Version, "tagged", evidence, time.Now()))
	writeSourceFixture(t, root, ".pose/releases/v1.3.0/events.jsonl", string(tagEvent)+"\n")
	items = validSourceObligations(t)(releaseQueueObligations(ReleaseHistory(ProjectRead{Root: root}).GetReleaseStatus, "proj.test"))
	if len(items) != 1 || items[0].Source.Detail != "v1.3.0" || items[0].ReasonCode != "release-tagged" {
		t.Fatalf("release queue after a later tag = %+v", items)
	}
}

// An accepted risk past its review date in the latest record is owed; one in a
// superseded record, or not yet due, is not.
func TestAttentionSourceOverdueFindingsAreOwed(t *testing.T) {
	root := t.TempDir()
	record := func(name, at, findings string) {
		writeSourceFixture(t, root, ".pose/reviews/"+name+".md", "---\nschema_version: 1\nreview_id: "+name+"\nscope: spec:alpha\nscope_digest: sha256:x\nprofile: spec-closeout@1\nreviewer: agent:r\ndecision: approved\nreviewed_at: "+at+"\nsupersedes:\nevidence_refs: []\n---\n\n## Criteria\n- scope [passed] evidence:x\n\n## Findings\n"+findings)
	}
	record("rvw-old", "2026-09-01T00:00:00Z", "- stale-risk [accepted-risk] severity:low action:a owner:@old rationale:r review_by:2026-09-02\n")
	record("rvw-new", "2026-10-01T00:00:00Z", "- due-risk [accepted-risk] severity:low action:a owner:@team rationale:r review_by:2026-10-05\n- later-risk [accepted-risk] severity:low action:a owner:@team rationale:r review_by:2026-12-01\n")
	items := validSourceObligations(t)(findingObligations((ReviewRecords{Root: root}).ReadReviewAttempts, "proj.test", time.Date(2026, 10, 9, 0, 0, 0, 0, time.UTC), nil, "", nil))
	if len(items) != 1 || !strings.HasSuffix(items[0].Source.Detail, "/due-risk") || items[0].Recipient.Principal != "@team" {
		t.Fatalf("finding obligations = %+v", items)
	}
}
