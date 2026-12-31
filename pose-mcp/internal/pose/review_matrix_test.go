package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewMatrixAfterLayoutMigration(t *testing.T) {
	root := relocationRepo(t)
	s := ProjectRead{Root: root}
	commit := func(message string) string {
		t.Helper()
		reviewFixtureGit(t, root, "add", "-A")
		reviewFixtureGit(t, root, "-c", "commit.gpgsign=false", "commit", "-qm", message)
		return reviewFixtureGit(t, root, "rev-parse", "HEAD")
	}
	subject := func(commits ...string) (ReviewBundleSubject, []string) {
		t.Helper()
		set := ChangeSet{
			Spec: "suite", ID: "set", Commits: commits,
			ResolvedHead: commits[len(commits)-1], ResolvedBase: commits[0] + "^",
			Paths: []ObservedPath{{Action: "modified", Path: validationMatrixPath}},
		}
		graph := DeliveryIntegrityGraph{ChangeSets: []ChangeSet{set}}
		sub, _, blockers, err := bundleViewFor(s).reviewBundleSubject(ScopeRef{Kind: "spec", Slug: "suite"}, []ReviewPlanComponent{{Path: "svc"}}, graph, nil)
		if err != nil {
			t.Fatal(err)
		}
		if graph.ChangeSets[0].Paths[0].Path != validationMatrixPath {
			t.Fatal("mutated the published graph")
		}
		return sub, blockers
	}
	writeRelocated(t, root, validationMatrixPath, validationMatrixBase)
	old := commit("matrix")
	if sub, why := subject(old); len(why) > 0 || len(sub.Entries) != 1 || sub.Entries[0].Path != validationMatrixPath {
		t.Fatalf("layout 1: %+v %v", sub, why)
	}
	writeRelocated(t, root, ".pose/project.json", `{"schema_version":1,"project_id":"suite","layout_version":2}`)
	ForgetInstanceLayoutVersion(root)
	current := ResolveInstanceRef(root, validationMatrixPath)
	writeRelocated(t, root, current, validationMatrixBase)
	if err := os.Remove(filepath.Join(root, validationMatrixPath)); err != nil {
		t.Fatal(err)
	}
	move, err := Evidence(s).RecordRelocation(validationMatrixPath, current, "layout-migration")
	if err != nil {
		t.Fatal(err)
	}
	migration := commit("migrate")
	changed := strings.Replace(validationMatrixBase, `"mode": "strict"`, `"mode": "tolerant"`, 1)
	writeRelocated(t, root, current, changed)
	edit := commit("matrix edit\n\nPOSE-Spec: suite")
	writeRelocated(t, root, "README.md", "unrelated")
	other := commit("unrelated")
	sub, why := subject(edit, other)
	if len(why) > 0 || len(sub.Entries) != 1 || sub.Entries[0].Path != current ||
		sub.Entries[0].Digest != digestBytes([]byte(changed)) || sub.Entries[0].Class != "governance" ||
		len(sub.Attribution) != 1 || sub.Attribution[0].Path != current {
		t.Fatalf("edited current matrix: %+v, blockers %v", sub, why)
	}
	segments := sub.Attribution[0].Segments
	before := reviewFixtureGit(t, root, "rev-parse", migration+":"+current)
	after := reviewFixtureGit(t, root, "rev-parse", edit+":"+current)
	if len(segments) != 1 || segments[0].Before != before || segments[0].After != after {
		t.Fatalf("expected blobs %s -> %s, got %+v", before, after, segments)
	}
	bundle := ReviewBundle{}
	bundle.Payload.Subject = sub
	if err := verifyBundleAtCommitIn(FilesOrNative(s.FS), root, bundle, edit); err != nil {
		t.Fatal(err)
	}
	report, err := AssessDesignDelta(root, sub, "spec:suite", DesignDeltaOptions{})
	if err != nil || len(report.Deltas) != 1 || report.Deltas[0].Kind != "delivery-metadata" {
		t.Fatalf("lost structural change: %+v %v", report.Deltas, err)
	}
	if _, err := Evidence(s).ResolveRelocatedPath(validationMatrixPath); err == nil {
		t.Fatal("old reference no longer bound to its digest")
	}
	for _, commits := range [][]string{{old}, {migration}, {other}, {old, edit}, {other, edit, "invalid"}} {
		if _, why := subject(commits...); len(why) == 0 {
			t.Fatalf("accepted ambiguous or unrelated commits %v", commits)
		}
	}
	t.Run("insufficient attribution", func(t *testing.T) {
		observed := []ObservedPath{{Action: "modified", Path: validationMatrixPath}}
		valid := ChangeSet{Commits: []string{edit}, Paths: observed}
		for _, incomplete := range []ChangeSet{
			{Paths: observed},
			{Paths: observed, Commits: make([]string, reviewAttributionMaxCommits)},
			{Paths: []ObservedPath{{Action: "renamed", OldPath: validationMatrixPath, NewPath: current}}, Commits: []string{migration}},
		} {
			got, err := reviewMaterialFor(Evidence(s)).reviewMatrixLocation([]ChangeSet{valid, incomplete})
			if err != nil || got != validationMatrixPath {
				t.Fatalf("incomplete observer promoted matrix to %s: %v", got, err)
			}
		}
	})
	reviewFixtureGit(t, root, "update-index", "--assume-unchanged", current)
	writeRelocated(t, root, current, "local")
	if _, why := subject(edit); len(why) == 0 {
		t.Fatal("accepted local changes")
	}
	writeRelocated(t, root, current, changed)
	reviewFixtureGit(t, root, "update-index", "--no-assume-unchanged", current)
	t.Run("unsafe destination", func(t *testing.T) {
		absolute := filepath.Join(root, current)
		target := filepath.Join(t.TempDir(), "same-bytes")
		if err := os.WriteFile(target, []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(absolute); err != nil {
			t.Fatal(err)
		}
		defer reviewFixtureGit(t, root, "restore", "--", current)
		if err := os.Symlink(target, absolute); err != nil {
			t.Skip(err)
		}
		if _, why := subject(edit); len(why) == 0 {
			t.Fatal("accepted symlink with identical content")
		}
	})
	// A validly named record whose source commit never held these bytes.
	bad := move
	bad.Commit = edit
	raw, err := json.Marshal(bad)
	if err != nil {
		t.Fatal(err)
	}
	record := InstanceRel(root, "relocations/"+relocationEntryName(move))
	writeRelocated(t, root, record, string(raw))
	if _, why := subject(edit); len(why) == 0 {
		t.Fatal("ignored unverified journal origin")
	}
	reviewFixtureGit(t, root, "restore", "--", record)
	if _, why := subject(edit); len(why) > 0 {
		t.Fatalf("restored origin: %v", why)
	}
	added := strings.Replace(changed, `"checks": [`, `"checks": [{"name":"extra","program":"go","args":["vet","./..."],"severity":"required"},`, 1)
	writeRelocated(t, root, current, added)
	addition := commit("add check")
	plus, why := subject(addition)
	delta, err := AssessDesignDelta(root, plus, "spec:suite", DesignDeltaOptions{})
	if err != nil || len(why) > 0 || len(delta.Deltas) != 1 || delta.Deltas[0].Kind != "validation-check" || delta.Deltas[0].Path != current {
		t.Fatalf("lost check addition: %v %+v %v", why, delta.Deltas, err)
	}
	move.To = "other/matrix.json"
	raw, err = json.Marshal(move)
	if err != nil {
		t.Fatal(err)
	}
	writeRelocated(t, root, InstanceRel(root, "relocations/"+relocationEntryName(move)), string(raw))
	if _, why := subject(edit); len(why) == 0 {
		t.Fatal("ignored conflicting journal")
	}
}
