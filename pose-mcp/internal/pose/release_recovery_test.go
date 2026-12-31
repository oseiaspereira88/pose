package pose

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type lostReleaseAck struct {
	Files
	suffix string
}

func (u lostReleaseAck) UnderlyingFiles() Files { return u.Files }
func (u lostReleaseAck) Publish(path string, data []byte, mode os.FileMode, class string, expect PublishExpectation) error {
	if err := u.Files.Publish(path, data, mode, class, expect); err != nil {
		return err
	}
	if strings.HasSuffix(path, u.suffix) {
		return ErrPublishUnsynced
	}
	return nil
}
func recoveryStore(t *testing.T) ProjectRead {
	root := t.TempDir()
	writeSourceFixture(t, root, ".pose/release-policy.json", `{"schema_version":1,"adopted_at":"2026-08-03","provider":"github","repository":"owner/repo","version_source":{"kind":"text","path":"VERSION"}}`)
	writeSourceFixture(t, root, "VERSION", "1.0.0\n")
	for _, name := range []string{"alpha", "beta"} {
		writeSourceFixture(t, root, ".pose/specs/"+name+"/spec.md", "---\nslug: "+name+"\nstatus: done\n---\n")
		writeSourceFixture(t, root, ".pose/changelogs/unreleased/"+name+".md", "---\nspec: "+name+"\ncategory: added\nbreaking: false\n---\n\nAdds "+name+".\n")
	}
	return ProjectRead{Root: root}
}
func TestReleaseRecovery(t *testing.T) {
	const v = "v1.0.0"
	for _, stop := range []string{".prepare-" + v + ".json", "one", "both", "/" + v + ".md", "manifest.json", ".receipt"} {
		t.Run(stop, func(t *testing.T) {
			s := recoveryStore(t)
			fault := s
			suffix := stop
			if stop == "one" || stop == "both" {
				suffix = ".prepare-" + v + ".json"
			}
			fault.FS = lostReleaseAck{FilesOrNative(s.FS), suffix}
			r := ReleaseWrites(fault).PrepareRelease(v, false, "")
			if len(r.Unconfirmed) != 1 {
				t.Fatalf("%+v %v", r, r.Error)
			}
			if stop == "one" || stop == "both" {
				base := InstancePath(s.Root, "changelogs")
				if err := os.MkdirAll(filepath.Join(base, v), 0755); err != nil {
					t.Fatal(err)
				}
				for _, file := range []string{"alpha.md", "beta.md"} {
					if err := os.Rename(filepath.Join(base, "unreleased", file), filepath.Join(base, v, file)); err != nil {
						t.Fatal(err)
					}
					if stop == "one" {
						break
					}
				}
			}
			if status, err := ReleaseHistory(s).GetReleaseStatus(v); err != nil || stop != ".receipt" && (len(status.Recovery) != 1 || !status.Recovery[0].Resumable) {
				t.Fatal("recovery status", status, err)
			}
			if r := ReleaseWrites(s).PrepareRelease(v, false, ""); r.Error != nil {
				t.Fatal(r.Step, r.Error)
			}
			if r := ReleaseWrites(s).PrepareRelease(v, false, ""); r.Outcome != OutcomeAlreadySatisfied || len(r.Effects) != 0 {
				t.Fatal(r, r.Error)
			}
			writeSourceFixture(t, s.Root, ".pose/changelogs/v1.0.0.md", "external")
			if r := ReleaseWrites(s).PrepareRelease(v, false, ""); r.Error == nil {
				t.Fatal("lost drift")
			}
		})
	}
}
func TestReleaseRecoveryConflict(t *testing.T) {
	s := recoveryStore(t)
	fault := s
	fault.FS = lostReleaseAck{FilesOrNative(s.FS), "v1.0.0.md"}
	if r := ReleaseWrites(fault).PrepareRelease("v1.0.0", false, ""); len(r.Unconfirmed) != 1 {
		t.Fatal(r.Error)
	}
	writeSourceFixture(t, s.Root, ".pose/changelogs/unreleased/alpha.md", "other")
	if r := ReleaseWrites(s).PrepareRelease("v1.0.0", false, ""); r.Error == nil {
		t.Fatal("overwrote destination")
	}
	for _, where := range []string{"unreleased", "v1.0.0"} {
		raw, err := os.ReadFile(filepath.Join(InstancePath(s.Root, "changelogs"), where, "alpha.md"))
		if err != nil || (where == "unreleased") != (string(raw) == "other") {
			t.Fatal(where, err)
		}
	}
}
func TestReleaseRecoveryRecord(t *testing.T) {
	s := recoveryStore(t)
	const v = "v1.0.0"
	if r := ReleaseWrites(s).PrepareRelease(v, false, ""); r.Error != nil {
		t.Fatal(r.Error)
	}
	relGit(t, s.Root, "init")
	relGit(t, s.Root, "add", ".")
	relGit(t, s.Root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-m", "snapshot")
	relGit(t, s.Root, "tag", v)
	commit, _, err := ResolveReleaseTag(s.Root, v)
	if err != nil {
		t.Fatal(err)
	}
	e := ReleaseEvidence{SchemaVersion: 1, Version: v, Tag: v, Provider: "github", Repository: "owner/repo", Commit: commit}
	writeSourceFixture(t, s.Root, "proof.json", string(CanonicalJSON(e)))
	fault := s
	fault.FS = lostReleaseAck{FilesOrNative(s.FS), "events.jsonl"}
	if r := ReleaseWrites(fault).RecordReleaseEvent(v, "tagged", "proof.json"); len(r.Unconfirmed) != 1 {
		t.Fatal(r, r.Error)
	}
	if r := ReleaseWrites(s).RecordReleaseEvent(v, "tagged", "proof.json"); r.Outcome != OutcomeAlreadySatisfied {
		t.Fatal(r, r.Error)
	}
	path := filepath.Join(InstancePath(s.Root, "releases"), v, "events.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Count(raw, []byte("\n")) != 1 {
		t.Fatal(err)
	}
	raw = append(raw, '{')
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if r := ReleaseWrites(s).RecordReleaseEvent(v, "tagged", "proof.json"); r.Error == nil {
		t.Fatal("accepted tail")
	}
	var j *ActionJournalError
	if _, err := LoadReleaseEvents(s.Root, v); !errors.As(err, &j) || j.Kind != JournalInterruptedTail || j.ValidEvents != 1 {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(raw, after) {
		t.Fatal("modified corrupt log")
	}
}

func TestReleaseWriterRejectsRetiredGuard(t *testing.T) {
	s := recoveryStore(t)
	var retained ReleaseWriter
	if err := withGovernanceWriteGuard(s, "release.prepare", func(g ProjectRead) error {
		retained = ReleaseWrites(g)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	const version = "v1.0.0"
	result := retained.PrepareRelease(version, false, "")
	if result.Error == nil || len(result.Effects) != 0 {
		t.Fatalf("expired writer: %+v", result)
	}
	if _, err := os.Lstat(filepath.Join(InstancePath(s.Root, "releases"), ".prepare-"+version+".json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected intent: %v", err)
	}
	if r := ReleaseWrites(s).PrepareRelease(version, false, ""); r.Error != nil || r.Outcome != OutcomeCompleted {
		t.Fatalf("fresh writer: %+v", r)
	}
}
