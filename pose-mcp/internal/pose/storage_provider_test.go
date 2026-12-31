package pose

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvidenceDirectory(t *testing.T) {
	raw := []byte("fixture")
	item := PortableObject{Path: ".pose/review-bundles/rvb-0123456789abcdef.json", Size: int64(len(raw)), Digest: sha256Prefixed(raw)}
	m := PortableInventory{Schema: 1, Project: "project.a", Revision: strings.Repeat("a", 40), Root: item.Path, Objects: []PortableObject{item}}
	body, err := m.validate()
	if err != nil {
		t.Fatal(err)
	}
	grant := sha256Prefixed(body)
	open := func(root string) EvidenceDirectory {
		d, err := OpenEvidenceDirectory(root, m.Project, func(p, id string, write bool) bool { return p == "project.a" && id == grant })
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	source := func(PortableObject) ([]byte, error) { return raw, nil }
	for _, kind := range []string{"local", "share"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			d := open(root)
			if _, err := d.verifyInventory(m); !errors.Is(err, ErrEvidenceAbsent) {
				t.Fatal(err)
			}
			if _, err := d.CopyEvidence(m, func(PortableObject) ([]byte, error) { return raw[1:], nil }); !errors.Is(err, ErrEvidenceCorrupt) {
				t.Fatal(err)
			}
			if _, err := d.verifyInventory(m); !errors.Is(err, ErrEvidenceAbsent) {
				t.Fatal("partial inventory", err)
			}
			for range 2 {
				if id, err := d.CopyEvidence(m, source); err != nil || id != grant {
					t.Fatal(id, err)
				}
			}
			if err := d.RestoreEvidence(m, d); !errors.Is(err, ErrEvidenceDenied) {
				t.Fatal(err)
			}
			dst := open(t.TempDir())
			if err := d.RestoreEvidence(m, dst); err != nil {
				t.Fatal(err)
			}
			cross := m
			cross.Project = "other"
			if _, err := d.CopyEvidence(cross, func(PortableObject) ([]byte, error) { t.Fatal("read before grant"); return nil, nil }); !errors.Is(err, ErrEvidenceDenied) {
				t.Fatal(err)
			}
			file := filepath.Join(root, portableName(m.Project, item.Digest))
			if err := os.WriteFile(file, raw[:1], 0600); err != nil {
				t.Fatal(err)
			}
			if err := d.RestoreEvidence(m, dst); !errors.Is(err, ErrEvidenceCorrupt) {
				t.Fatal(err)
			}
			if _, err := d.CopyEvidence(m, source); !errors.Is(err, ErrEvidenceCorrupt) {
				t.Fatal("overwritten damaged object", err)
			}
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := d.RestoreEvidence(m, dst); !errors.Is(err, ErrEvidenceAbsent) {
				t.Fatal(err)
			}
			if err := os.Rename(root, root+"-gone"); err != nil {
				t.Fatal(err)
			}
			defer os.Rename(root+"-gone", root)
			if _, err := d.verifyInventory(m); !errors.Is(err, ErrEvidenceUnavailable) {
				t.Fatal(err)
			}
			if err := dst.RestoreEvidence(m, open(t.TempDir())); err != nil {
				t.Fatal("copy relied on original", err)
			}
		})
	}
	bad := m
	bad.Schema = 2
	if _, err := bad.validate(); !errors.Is(err, ErrEvidenceSchema) {
		t.Fatal(err)
	}
	for _, p := range []string{"https://example.invalid/secret", "../outside", ".pose/review-private/key", ".pose/credentials", ".pose/keys/key.pem"} {
		bad := m
		bad.Root = p
		bad.Objects = []PortableObject{{Path: p, Digest: item.Digest, Size: item.Size}}
		if _, err := bad.validate(); err == nil {
			t.Fatalf("accepted %q", p)
		}
	}
	item.Requires = []string{".pose/review-bundles/rvb-1111111111111111.json"}
	bad = m
	bad.Objects = []PortableObject{item}
	if _, err := bad.validate(); !errors.Is(err, ErrEvidenceCorrupt) {
		t.Fatal("incomplete closure", err)
	}
	if _, err := readEvidencePayload(strings.NewReader("over"), 3, io.ErrShortBuffer); err != io.ErrShortBuffer {
		t.Fatal(err)
	}
}

func TestEvidenceDirectoryOfflineClone(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string { return strings.TrimSpace(runStateTestGit(t, root, args...)) }
	git("init", "-q")
	storageFixture(t, root, "project.json", `{"schema_version":1,"project_id":"proj.test","name":"test"}`)
	name := "review-bundles/rvb-0123456789abcdef.json"
	data := "versioned test bytes"
	storageFixture(t, root, name, data)
	git("add", ".pose")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	file := ".pose/" + name
	digest := sha256Prefixed([]byte(data))
	inv := PortableInventory{Schema: 1, Project: "proj.test", Revision: git("rev-parse", "HEAD"), Root: file, Objects: []PortableObject{{Path: file, Size: int64(len(data)), Digest: digest}}}
	raw, err := inv.validate()
	if err != nil {
		t.Fatal(err)
	}
	allowed := true
	grant := func(project, inventory string, _ bool) bool {
		return allowed && project == inv.Project && inventory == sha256Prefixed(raw)
	}
	checkout := filepath.Join(t.TempDir(), "clone")
	git("clone", "-q", "--no-local", root, checkout)
	local, err := OpenEvidenceDirectory(t.TempDir(), inv.Project, grant)
	if err != nil {
		t.Fatal(err)
	}
	s := ProjectRead{Root: checkout}
	if _, err := Evidence(s).CopyLooseEvidence(inv, local); err != nil {
		t.Fatal(err)
	}
	other, err := OpenEvidenceDirectory(t.TempDir(), inv.Project, grant)
	if err != nil {
		t.Fatal(err)
	}
	if err := local.RestoreEvidence(inv, other); err != nil {
		t.Fatal(err)
	}
	allowed = false
	if err := local.RestoreEvidence(inv, other); !errors.Is(err, ErrEvidenceDenied) {
		t.Fatal("permission cached", err)
	}
	allowed = true
	if err := os.WriteFile(filepath.Join(checkout, file), []byte("tamper"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Evidence(s).CopyLooseEvidence(inv, other); !errors.Is(err, ErrEvidenceCorrupt) {
		t.Fatal("accepted changed source", err)
	}
}

func TestEvidenceDirectoryLostDuringCopy(t *testing.T) {
	root := t.TempDir()
	d, err := OpenEvidenceDirectory(root, "proj.test", func(string, string, bool) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	p := ".pose/review-bundles/rvb-0123456789abcdef.json"
	m := PortableInventory{Schema: 1, Project: "proj.test", Revision: strings.Repeat("a", 40), Root: p, Objects: []PortableObject{{Path: p, Digest: sha256Prefixed([]byte("x")), Size: 1}}}
	old := filepath.Join(t.TempDir(), "old")
	_, err = d.CopyEvidence(m, func(PortableObject) ([]byte, error) {
		if err := os.Rename(root, old); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatal(err)
		}
		return []byte("x"), nil
	})
	if !errors.Is(err, ErrEvidenceUnavailable) {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) > 0 {
		t.Fatal("wrote into replacement", err)
	}
}

func TestEvidenceDirectorySharedRestore(t *testing.T) {
	raw := []byte("fixture")
	item := PortableObject{Path: ".pose/review-bundles/rvb-0123456789abcdef.json", Size: int64(len(raw)), Digest: sha256Prefixed(raw)}
	m := PortableInventory{Schema: 1, Project: "project.a", Revision: strings.Repeat("a", 40), Root: item.Path, Objects: []PortableObject{item}}
	grant := func(string, string, bool) bool { return true }
	src, err := OpenEvidenceDirectory(t.TempDir(), m.Project, grant)
	if err != nil {
		t.Fatal(err)
	}
	id, err := src.CopyEvidence(m, func(PortableObject) ([]byte, error) { return raw, nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{portableName(m.Project, item.Digest), portableName(m.Project, id) + ".json"} {
		dst, err := OpenEvidenceDirectory(t.TempDir(), m.Project, grant)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Link(filepath.Join(src.root, name), filepath.Join(dst.root, name)); err != nil {
			t.Fatal(err)
		}
		if err := src.RestoreEvidence(m, dst); !errors.Is(err, ErrEvidenceDenied) {
			t.Errorf("accepted shared object or manifest: %v", err)
		}
	}
}

func TestEvidenceDirectoryWitnessInventory(t *testing.T) {
	root := t.TempDir()
	s := ProjectRead{Root: root}
	git := func(args ...string) string { return strings.TrimSpace(runStateTestGit(t, root, args...)) }
	git("init", "-q")
	storageFixture(t, root, "project.json", `{"schema_version":1,"project_id":"proj.test","name":"test"}`)
	run := attemptLedgerRun(t, s, DelegatedReviewAttempt{}, ReviewRunCompleted, "decision: rejected")
	place := legacyReviewRunPlace(run.RunID)
	git("add", ".pose/project.json", place.Witness, place.Record, place.Transcript)
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	rev := git("rev-parse", "HEAD")
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	w, r, tr := read(place.Witness), read(place.Record), read(place.Transcript)
	m, err := RunWitnessInventory("proj.test", rev, w, r, tr)
	if err != nil || m.Root != place.Witness || len(m.Objects) != 3 {
		t.Fatal(m, err)
	}
	for _, changed := range [][3][]byte{{w, r, nil}, {w, nil, tr}, {[]byte("{}"), r, tr}} {
		if bad, err := RunWitnessInventory("proj.test", rev, changed[0], changed[1], changed[2]); err == nil || len(bad.Objects) != 0 {
			t.Fatal("accepted broken chain")
		}
	}
	body, err := m.validate()
	if err != nil {
		t.Fatal(err)
	}
	open := func() EvidenceDirectory {
		d, err := OpenEvidenceDirectory(t.TempDir(), m.Project, func(p, id string, _ bool) bool { return p == m.Project && id == sha256Prefixed(body) })
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	src, dst := open(), open()
	if _, err := Evidence(s).CopyLooseEvidence(m, src); err != nil {
		t.Fatal(err)
	}
	if err := src.RestoreEvidence(m, dst); err != nil {
		t.Fatal(err)
	}
	if err := dst.RestoreEvidence(m, open()); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceDirectoryRejectsSessionInventory(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	tr := []byte("fixture")
	run, err := RunWrites(s).recordReviewRun(ReviewRun{SchemaVersion: 1, Scope: "spec:alpha", BundleID: "rvb-ledger", Adapter: "fake", Vendor: "synthetic", Model: "test", StartedAt: "2026-10-25T00:00:00Z", EndedAt: "2026-10-25T00:00:01Z", Status: ReviewRunCompleted, SessionDigest: digestBytes(tr)}, tr)
	if err != nil {
		t.Fatal(err)
	}
	place := legacyReviewRunPlace(run.RunID)
	w, err := os.ReadFile(filepath.Join(s.Root, place.Witness))
	if err != nil {
		t.Fatal(err)
	}
	r, err := os.ReadFile(filepath.Join(s.Root, place.Record))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := RunWitnessInventory("proj.test", strings.Repeat("a", 40), w, r, tr); !errors.Is(err, ErrEvidenceDenied) || len(m.Objects) > 0 {
		t.Fatalf("session not refused: %v", err)
	}
}

func TestEvidenceDirectorySealedChildren(t *testing.T) {
	records := map[string][]byte{}
	seal := func(scope string, children ...ReviewBundleChild) (string, ReviewBundleChild) {
		payload := ReviewBundlePayload{Scope: ReviewBundleScope{Ref: scope}, Children: children}
		digest, err := reviewBundlePayloadDigest(payload)
		if err != nil {
			t.Fatal(err)
		}
		id := "rvb-" + strings.TrimPrefix(digest, "sha256:")[:16]
		b := ReviewBundle{SchemaVersion: ReviewBundleSchemaVersion, State: "sealed", SealedAt: "2026-10-01T00:00:00Z", BundleID: id, BundleDigest: digest, Payload: payload}
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := EvidenceBundleRel(scope, id)
		if err != nil {
			t.Fatal(err)
		}
		name := dir + "/" + keyedBundleFile
		records[name] = raw
		return name, ReviewBundleChild{Scope: scope, BundleID: id, BundleDigest: digest}
	}
	leaf, child := seal("spec:alpha")
	parent, top := seal("milestone:plan/one", child)
	build := func() (PortableInventory, error) {
		return SealedBundleInventory("project.a", strings.Repeat("a", 40), parent, records)
	}
	m, err := build()
	if err != nil || len(m.Objects) != 2 {
		t.Fatal(m, err)
	}
	encoded, _ := m.validate()
	grant := digestBytes(encoded)
	open := func() EvidenceDirectory {
		d, err := OpenEvidenceDirectory(t.TempDir(), m.Project, func(p, d string, w bool) bool { return p == m.Project && d == grant })
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	source := open()
	if _, err := source.CopyEvidence(m, func(o PortableObject) ([]byte, error) { return records[o.Path], nil }); err != nil {
		t.Fatal(err)
	}
	if err := source.RestoreEvidence(m, open()); err != nil {
		t.Fatal(err)
	}
	t.Run("bound run", func(t *testing.T) {
		store := ProjectRead{Root: t.TempDir()}
		tr := []byte("fixture")
		buildRun := func(digest string) (PortableInventory, map[string][]byte, error) {
			run, err := RunWrites(store).recordReviewRun(ReviewRun{SchemaVersion: 1, Scope: top.Scope, BundleID: top.BundleID, BundleDigest: digest, Adapter: "fake", Vendor: "synthetic", Model: "test", StartedAt: "2026-10-25T00:00:00Z", EndedAt: "2026-10-25T00:00:01Z", Status: ReviewRunCompleted}, tr)
			if err != nil {
				t.Fatal(err)
			}
			place := legacyReviewRunPlace(run.RunID)
			files := map[string][]byte{parent: records[parent], leaf: records[leaf], place.Transcript: tr}
			for _, name := range []string{place.Record, place.Witness} {
				files[name], err = os.ReadFile(filepath.Join(store.Root, name))
				if err != nil {
					t.Fatal(err)
				}
			}
			inv, err := SealedRunInventory(m.Project, m.Revision, parent, records, files[place.Witness], files[place.Record], tr)
			return inv, files, err
		}
		inv, files, err := buildRun(top.BundleDigest)
		if err != nil || len(inv.Objects) != 5 {
			t.Fatal(inv, err)
		}
		if _, err = source.CopyEvidence(inv, func(o PortableObject) ([]byte, error) { return files[o.Path], nil }); !errors.Is(err, ErrEvidenceDenied) {
			t.Fatal(err)
		}
		raw, err := inv.validate()
		if err != nil {
			t.Fatal(err)
		}
		grant = digestBytes(raw)
		if _, err = source.CopyEvidence(inv, func(o PortableObject) ([]byte, error) { return files[o.Path], nil }); err != nil {
			t.Fatal(err)
		}
		if err = source.RestoreEvidence(inv, open()); err != nil {
			t.Fatal(err)
		}
		if bad, _, err := buildRun(child.BundleDigest); !errors.Is(err, ErrEvidenceCorrupt) || len(bad.Objects) > 0 {
			t.Fatal(bad, err)
		}
	})
	raw := records[leaf]
	delete(records, leaf)
	if _, err := build(); !errors.Is(err, ErrEvidenceAbsent) {
		t.Fatal(err)
	}
	records[leaf] = []byte(strings.Replace(string(raw), "spec:alpha", "spec:wrong", 1))
	if _, err := build(); err == nil {
		t.Fatal("changed scope accepted")
	}
	records[leaf] = raw
	seal("spec:unrelated")
	if _, err := build(); err == nil {
		t.Fatal("extra seal accepted")
	}
}

func TestEvidenceDirectoryInterruptedClosure(t *testing.T) {
	t.Parallel()
	d, err := OpenEvidenceDirectory(t.TempDir(), "proj.test", func(string, string, bool) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	a := ".pose/review-bundles/rvb-0123456789abcdef.json"
	b := ".pose/review-bundles/rvb-1123456789abcdef.json"
	m := PortableInventory{Schema: 1, Project: "proj.test", Revision: strings.Repeat("a", 40), Root: a, Objects: []PortableObject{
		{Path: a, Size: int64(len(a)), Digest: sha256Prefixed([]byte(a)), Requires: []string{b}},
		{Path: b, Size: int64(len(b)), Digest: sha256Prefixed([]byte(b))},
	}}
	_, err = d.CopyEvidence(m, func(o PortableObject) ([]byte, error) {
		if o.Path == b {
			return nil, io.ErrUnexpectedEOF
		}
		return []byte(o.Path), nil
	})
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	if _, err = d.verifyInventory(m); !errors.Is(err, ErrEvidenceAbsent) {
		t.Fatal("partial closure visible", err)
	}
	if _, err = d.CopyEvidence(m, func(o PortableObject) ([]byte, error) { return []byte(o.Path), nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = d.verifyInventory(m); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceDirectoryRestoreWithOnlyInventoryID(t *testing.T) {
	t.Parallel()
	raw := []byte("offline")
	item := PortableObject{Path: ".pose/review-bundles/rvb-0123456789abcdef.json", Size: int64(len(raw)), Digest: sha256Prefixed(raw)}
	m := PortableInventory{Schema: 1, Project: "project.a", Revision: strings.Repeat("a", 40), Root: item.Path, Objects: []PortableObject{item}}
	manifest, err := m.validate()
	if err != nil {
		t.Fatal(err)
	}
	id := sha256Prefixed(manifest)
	open := func(root string, write bool) EvidenceDirectory {
		d, err := OpenEvidenceDirectory(root, "project.a", func(project, digest string, w bool) bool {
			return project == "project.a" && digest == id && (!w || write)
		})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	source := t.TempDir()
	if _, err := open(source, true).CopyEvidence(m, func(PortableObject) ([]byte, error) { return raw, nil }); err != nil {
		t.Fatal(err)
	}
	m = PortableInventory{}
	reader := open(source, false)
	if _, err := reader.ReadInventory(sha256Prefixed([]byte("ungranted"))); !errors.Is(err, ErrEvidenceDenied) {
		t.Fatal(err)
	}
	restored, err := reader.ReadInventory(id)
	if err != nil {
		t.Fatal(err)
	}
	dest := open(t.TempDir(), true)
	if err := reader.RestoreEvidence(restored, dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(source, portableName("project.a", item.Digest))); err != nil {
		t.Fatal(err)
	}
	if err := reader.RestoreEvidence(restored, open(t.TempDir(), true)); !errors.Is(err, ErrEvidenceAbsent) {
		t.Fatal(err)
	}
	if err := dest.RestoreEvidence(restored, open(t.TempDir(), true)); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceDirectoryReadInventoryRefusals(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	d, err := OpenEvidenceDirectory(root, "project.a", func(_, _ string, w bool) bool { return !w })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.ReadInventory("../escape"); !errors.Is(err, ErrEvidenceCorrupt) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		raw  string
		want error
	}{
		{`{"schema_version":2,"project":"project.a"}`, ErrEvidenceSchema},
		{`{"schema_version":1,"project":"project.b"}`, ErrEvidenceDenied},
		{`{"schema_version":1,"project":"project.a","project":"project.b"}`, ErrEvidenceCorrupt},
		{strings.Repeat("x", evidenceInventoryLimit+1), ErrEvidenceCorrupt},
	} {
		id := sha256Prefixed([]byte(tc.raw))
		if _, err := d.ReadInventory(id); !errors.Is(err, ErrEvidenceAbsent) {
			t.Fatal(err)
		}
		name := filepath.Join(root, portableName("project.a", id)+".json")
		if err := os.WriteFile(name, []byte(tc.raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.ReadInventory(id); !errors.Is(err, tc.want) {
			t.Fatal(err, tc.want)
		}
	}
}
