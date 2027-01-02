package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 42, knowledge Guard12: an archive directory rotated between
// the guard and the move takes both: the guard stands beside what was
// moved, wherever the directory went.
func TestARotatedArchiveKeepsTheGuardBesideTheMove(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows holds both parents through the move: neither can be renamed")
	}
	root, note := archiveFixture(t)
	archive := filepath.Join(root, ".pose", "knowledge", "archive")
	rotated := archive + "-old"
	target := filepath.Join(archive, filepath.Base(note))
	guardName := archiveGuardName(filepath.Base(target))
	afterArchiveGuard = func() {
		if err := os.Rename(archive, rotated); err != nil {
			t.Fatal(err)
		}
		os.Mkdir(archive, 0o755)
	}
	besideMove := false
	afterArchiveMove = func() {
		_, movedErr := os.Lstat(filepath.Join(rotated, filepath.Base(note)))
		_, guardErr := os.Lstat(filepath.Join(rotated, guardName))
		besideMove = movedErr == nil && guardErr == nil
	}
	defer func() { afterArchiveGuard, afterArchiveMove = nil, nil }()
	_ = archiveRecorded(root, note, target, "knowledge-archive")
	if !besideMove {
		t.Fatal("Guard12: the guard did not stand beside the moved original in the rotated directory")
	}
	if _, err := os.Lstat(filepath.Join(archive, guardName)); !os.IsNotExist(err) {
		t.Fatalf("Guard12: a guard was left in the new directory: %v", err)
	}
}

// Batch round 42, knowledge Retry12: a guard that cannot be written is
// removed, and the next archive goes on.
func TestAGuardThatCannotBeWrittenIsRemoved(t *testing.T) {
	for name, move := range map[string]func(*os.Root, string, string, string) (archiveMove, error){"platform": moveArchive, "portable": portableArchiveMove} {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			target := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
			guard := filepath.Join(filepath.Dir(target), archiveGuardName(filepath.Base(target)))
			project, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer project.Close()
			relFrom, _ := filepath.Rel(root, note)
			relTo, _ := filepath.Rel(root, target)
			relGuard, _ := filepath.Rel(root, guard)
			beforeArchiveGuardFill = func(f *os.File) { f.Close() }
			m, err := move(project, filepath.ToSlash(relFrom), filepath.ToSlash(relTo), filepath.ToSlash(relGuard))
			beforeArchiveGuardFill = nil
			var ge *archiveGuardError
			if err == nil || m.undo != nil || !errors.As(err, &ge) {
				t.Fatalf("Retry12: a failed guard write was not refused: %v", err)
			}
			if _, err := os.Lstat(guard); !os.IsNotExist(err) {
				t.Fatalf("Retry12: the failed guard stayed: %v", err)
			}
			if _, err := os.Lstat(note); err != nil {
				t.Fatalf("Retry12: the note moved: %v", err)
			}
		})
	}
	root, note := archiveFixture(t)
	target := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
	beforeArchiveGuardFill = func(f *os.File) { f.Close() }
	err := archiveRecorded(root, note, target, "knowledge-archive")
	beforeArchiveGuardFill = nil
	if err == nil || !strings.Contains(err.Error(), "cannot be written") {
		t.Fatalf("Retry12: the failure was not said: %v", err)
	}
	if err := archiveRecorded(root, note, target, "knowledge-archive"); err != nil {
		t.Fatalf("Retry12: the retry was refused: %v", err)
	}
}

// Batch round 42, knowledge Retry12: a move refused after its guard was
// written takes the guard away with it.
func TestARefusedMoveTakesItsGuardAway(t *testing.T) {
	for name, move := range map[string]func(*os.Root, string, string, string) (archiveMove, error){"platform": moveArchive, "portable": portableArchiveMove} {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			target := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
			guard := filepath.Join(filepath.Dir(target), archiveGuardName(filepath.Base(target)))
			project, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer project.Close()
			relFrom, _ := filepath.Rel(root, note)
			relTo, _ := filepath.Rel(root, target)
			relGuard, _ := filepath.Rel(root, guard)
			archiveBeforeClaim = func() {
				os.WriteFile(note+".new", []byte("saved\n"), 0o644)
				os.Rename(note+".new", note)
			}
			m, err := move(project, filepath.ToSlash(relFrom), filepath.ToSlash(relTo), filepath.ToSlash(relGuard))
			archiveBeforeClaim = nil
			if m.release != nil {
				m.release()
			}
			if err == nil || m.undo != nil {
				t.Fatalf("a replaced source was archived: %v", err)
			}
			if _, err := os.Lstat(guard); !os.IsNotExist(err) {
				t.Fatalf("Retry12: the refused move left its guard: %v", err)
			}
		})
	}
}

// Batch round 42, knowledge Guard12: once moved, the guard is the
// caller's: releasing the directories leaves it, for an original left
// unjournaled keeps it.
func TestAMovedFilesGuardOutlivesTheRelease(t *testing.T) {
	t.Parallel()
	for name, move := range map[string]func(*os.Root, string, string, string) (archiveMove, error){"platform": moveArchive, "portable": portableArchiveMove} {
		t.Run(name, func(t *testing.T) {
			root, note := archiveFixture(t)
			target := filepath.Join(root, ".pose", "knowledge", "archive", filepath.Base(note))
			guard := filepath.Join(filepath.Dir(target), archiveGuardName(filepath.Base(target)))
			project, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer project.Close()
			relFrom, _ := filepath.Rel(root, note)
			relTo, _ := filepath.Rel(root, target)
			relGuard, _ := filepath.Rel(root, guard)
			m, err := move(project, filepath.ToSlash(relFrom), filepath.ToSlash(relTo), filepath.ToSlash(relGuard))
			if err != nil {
				t.Fatal(err)
			}
			m.release()
			if _, err := os.Lstat(guard); err != nil {
				t.Fatalf("Guard12: the release removed the guard of a moved file: %v", err)
			}
		})
	}
}
