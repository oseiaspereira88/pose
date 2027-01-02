package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 41, knowledge Identity11: a purge never removes by name what
// it did not judge as one object.
func TestAPurgeWithoutAJudgedObjectKeepsIt(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	victim := filepath.Join(root, ".pose", "knowledge", "archive", "2020-01-01-x.md")
	os.WriteFile(victim, []byte("x"), 0o644)
	var err error
	if label, _ := purgeLabelIf(root, victim, true, &err, nil, nil); label != "KEPT" {
		t.Fatalf("Identity11: an object never judged was %s", label)
	}
	if _, err := os.Lstat(victim); err != nil {
		t.Fatalf("Identity11: the unjudged file was removed: %v", err)
	}
}

// Batch round 41, knowledge Size11: a large expired note is judged by its
// frontmatter like any other.
func TestALargeExpiredNoteIsStillListed(t *testing.T) {
	t.Parallel()
	root, _ := archiveFixture(t)
	big := filepath.Join(root, ".pose", "knowledge", "2020-01-02-big.md")
	body := "---\ntype: note\nexpires_at: 2020-02-01\n---\n\n" + strings.Repeat("x", 2<<20) + "\n"
	if err := os.WriteFile(big, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := knowledgeHousekeepingAt(root, []string{"list-expired"}, &out, &errOut, time.Now()); code != 0 {
		t.Fatalf("list-expired: %d %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), big+"|2020-02-01") {
		t.Fatalf("Size11: a 2 MiB expired note was not listed: %s", out.String())
	}
}

// Batch round 41, knowledge Protection11: a guard stands through the move
// and goes once it is recorded; a guarded archived file is never purged.
func TestAnArchiveMoveIsGuardedUntilRecorded(t *testing.T) {
	root, note := archiveFixture(t)
	target := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
	guard := filepath.Join(filepath.Dir(target), archiveGuardName(filepath.Base(target)))
	seen := false
	afterArchiveMove = func() {
		_, err := os.Lstat(guard)
		seen = err == nil
	}
	defer func() { afterArchiveMove = nil }()
	if err := archiveRecorded(root, note, target, "knowledge-archive"); err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatal("Protection11: no guard stood while the move was unrecorded")
	}
	if _, err := os.Lstat(guard); !os.IsNotExist(err) {
		t.Fatalf("Protection11: the guard stayed after the move was recorded: %v", err)
	}

	stale := filepath.Join(root, ".pose", "knowledge", "archive", "2019-01-01-left.md")
	os.WriteFile(stale, []byte("---\ntype: note\nexpires_at: 2019-02-01\n---\n"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(stale), archiveGuardName(filepath.Base(stale))), []byte("moving\n"), 0o644)
	var dry, dryErr bytes.Buffer
	knowledgeHousekeepingAt(root, []string{"purge-archived"}, &dry, &dryErr, time.Now())
	if !strings.Contains(dry.String(), "KEPT|"+stale) {
		t.Fatalf("Protection11: the dry run would purge a guarded note: %s", dry.String())
	}
	var out, errOut bytes.Buffer
	knowledgeHousekeepingAt(root, []string{"purge-archived", "--apply"}, &out, &errOut, time.Now())
	if _, err := os.Lstat(stale); err != nil {
		t.Fatalf("Protection11: a guarded archived note was purged: %v %s", err, out.String())
	}
	if !strings.Contains(out.String(), "KEPT|"+stale) {
		t.Fatalf("Protection11: the guarded note was not said kept: %s", out.String())
	}
}

// Batch round 41, knowledge Protection11: a guard written once the
// candidate was judged is read again under the archive lock.
func TestAGuardWrittenMeanwhileKeepsTheFile(t *testing.T) {
	root, _ := archiveFixture(t)
	stale := filepath.Join(root, ".pose", "knowledge", "archive", "2019-01-01-left.md")
	os.WriteFile(stale, []byte("---\ntype: note\nexpires_at: 2019-02-01\n---\n"), 0o644)
	beforePurgeLock = func() {
		os.WriteFile(filepath.Join(filepath.Dir(stale), archiveGuardName(filepath.Base(stale))), []byte("moving\n"), 0o644)
	}
	defer func() { beforePurgeLock = nil }()
	var out, errOut bytes.Buffer
	knowledgeHousekeepingAt(root, []string{"purge-archived", "--apply"}, &out, &errOut, time.Now())
	if _, err := os.Lstat(stale); err != nil {
		t.Fatalf("Protection11: a note guarded meanwhile was purged: %v %s", err, out.String())
	}
}
