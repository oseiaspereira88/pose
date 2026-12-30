package pose

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseSelection(t *testing.T) {
	const v = "v1.0.0"
	for _, scope := range []string{"spec:alpha", "milestone:program/first"} {
		t.Run(scope, func(t *testing.T) {
			s := recoveryStore(t)
			writeSourceFixture(t, s.Root, ".pose/specs/beta/spec.md", "---\nslug: beta\nstatus: draft\n---\n")
			writeSourceFixture(t, s.Root, ".pose/roadmaps/program.md", "---\nslug: program\nstatus: in-progress\n---\n## Milestone: first\n- specs: alpha\n## Milestone: later\n- specs: beta\n")
			relGit(t, s.Root, "init")
			relGit(t, s.Root, "add", ".")
			relGit(t, s.Root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "snapshot")
			if p, err := ReleasePlans(s).PlanReleaseScope(v, false, "roadmap:program"); err == nil && len(p.Blockers) == 0 {
				t.Fatal("draft member")
			}
			p, err := ReleasePlans(s).PlanReleaseScope(v, false, scope)
			if err != nil || len(p.Blockers) != 0 || len(p.Specs) != 1 || p.Specs[0] != "alpha" || len(p.Outside) != 1 {
				t.Fatal(err, p)
			}
			path := filepath.Join(InstancePath(s.Root, "changelogs/unreleased"), "beta.md")
			old, _ := os.ReadFile(path)
			fault := s
			fault.FS = lostReleaseAck{FilesOrNative(s.FS), "v1.0.0.md"}
			if r := ReleaseWrites(fault).PrepareReleaseScope(v, false, p.Binding, scope); len(r.Unconfirmed) == 0 {
				t.Fatal(r.Error)
			}
			if r := ReleaseWrites(s).PrepareRelease(v, false, ""); r.Error == nil {
				t.Fatal("changed selection")
			}
			if r := ReleaseWrites(s).PrepareReleaseScope(v, false, p.Binding, scope); r.Error != nil {
				t.Fatal(r.Error)
			}
			if got, _ := os.ReadFile(path); !bytes.Equal(old, got) {
				t.Fatal("outside cut changed")
			}
			m, err := LoadReleaseManifest(s.Root, v)
			if err != nil || m.Selection == nil || m.Selection.Plan != p.Binding || m.ReleaseInputDigest != p.Digest || len(m.Fragments) != 1 {
				t.Fatal(m, err)
			}
			relGit(t, s.Root, "add", ".")
			relGit(t, s.Root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "snapshot")
			relGit(t, s.Root, "tag", v)
			if snap, err := ReadReleaseSnapshot(s.Root, v); err != nil || !snap.Intact() {
				t.Fatal(err, snap.Gaps)
			}
			m.Selection.Scope = "spec:beta"
			if _, issues := ValidateReleaseManifestBytes(CanonicalJSON(m), v); len(issues) == 0 {
				t.Fatal("unbound scope")
			}
		})
	}
}
func TestReleaseAssignment(t *testing.T) {
	const v = "v1.0.0"
	for _, variant := range []string{"alias", "unknown", "other", "queue", "missing"} {
		t.Run(variant, func(t *testing.T) {
			s := recoveryStore(t)
			p, err := ReleasePlans(s).PlanReleaseScope(v, false, "spec:alpha")
			if err != nil {
				t.Fatal(err)
			}
			switch variant {
			case "alias", "other":
				slug := "spec:alpha"
				if variant == "other" {
					slug = "beta"
				}
				writeSourceFixture(t, s.Root, ".pose/changelogs/v0.9.0/old.md", "---\nspec: "+slug+"\ncategory: fixed\n---\nOld.\n")
			case "unknown":
				writeSourceFixture(t, s.Root, ".pose/releases/v0.9.0/manifest.json", `{"schema_version":9}`)
			case "queue":
				writeSourceFixture(t, s.Root, ".pose/changelogs/unreleased/beta.md", "---\nspec: beta\ncategory: added\n---\nEdited\n")
			case "missing":
				if err := os.Remove(filepath.Join(s.Root, ".pose/specs/alpha/spec.md")); err != nil {
					t.Fatal(err)
				}
			}
			now, err := ReleasePlans(s).PlanReleaseScope(v, true, "spec:alpha")
			if variant == "other" {
				if err != nil || len(now.Blockers) != 0 {
					t.Fatal(err, now.Blockers)
				}
				return
			}
			if variant != "queue" && err == nil && len(now.Blockers) == 0 {
				t.Fatal("accepted", now)
			}
			if variant == "alias" && !strings.Contains(strings.Join(ReleasePlans(s).ReleaseAssignmentGaps(p.Policy, "", nil), " "), "assigned") {
				t.Fatal("global check diverged")
			}
			if r := ReleaseWrites(s).PrepareReleaseScope(v, true, p.Binding, "spec:alpha"); r.Error == nil || len(r.Effects) > 0 {
				t.Fatal(r)
			}
			if _, err := os.Stat(filepath.Join(s.Root, ".pose/changelogs/unreleased/alpha.md")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestReleaseConcurrentSelection(t *testing.T) {
	s := recoveryStore(t)
	out := make(chan OperationResult, 2)
	for _, scope := range []string{"spec:alpha", "spec:beta"} {
		go func(scope string) { out <- ReleaseWrites(s).PrepareReleaseScope("v1.0.0", false, "", scope) }(scope)
	}
	a, b := <-out, <-out
	if (a.Error == nil) == (b.Error == nil) {
		t.Fatal(a.Error, b.Error)
	}
	files, err := os.ReadDir(InstancePath(s.Root, "changelogs/unreleased"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestReleaseSelectionCommitment(t *testing.T) {
	s := recoveryStore(t)
	const subject = "spec:alpha#cache"
	writeSourceFixture(t, s.Root, ".pose/specs/gamma/spec.md", "---\nslug: gamma\nstatus: in-progress\n---\n## 2. Requirements\n- R1: retry\n")
	body := "---\nslug: alpha\nstatus: done\n---\n## 2. Requirements\n- R1: retry\n" + residualFence(subject, "nature=incomplete-commitment\nrequirement=spec:gamma#R1\nportion=retry\nrelease=next\nconsumer=mobile") + "## 7. Final Report\n### Follow-ups\n- [covered:beta] @id(cache) retry\n"
	writeSourceFixture(t, s.Root, ".pose/specs/alpha/spec.md", body)
	p, err := ReleasePlans(s).PlanReleaseScope("v1.0.0", false, "spec:alpha")
	if err != nil || len(p.Residuals) != 1 || !strings.Contains(strings.Join(p.Blockers, " "), "done without material evidence") {
		t.Fatal(err, p.Residuals, p.Blockers)
	}
}
