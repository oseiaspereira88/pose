package cli

// pose cleanup: lists and, with --apply, removes what the engine left under
// TMPDIR, and prunes the worktree registrations of this repository whose
// directory is gone (spec pose-reclaims-its-own-leftovers R2).

import (
	"github.com/harne8/pose-mcp/internal/core"

	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	valcap "github.com/harne8/pose-mcp/internal/validate"
)

// cleanupReport is the JSON form of pose cleanup.
type cleanupReport struct {
	Applied bool                          `json:"applied"`
	Scan    posemodel.LeftoverScan        `json:"scan"`
	Removed int                           `json:"removed"`
	Freed   int64                         `json:"freed_bytes"`
	Failed  []string                      `json:"failed,omitempty"`
	Prune   *cleanupWorktreeRegistrations `json:"worktree_registrations,omitempty"`
	Note    string                        `json:"note,omitempty"`
}

// cleanupWorktreeRegistrations are the registrations of this repository whose
// worktree directory is gone.
type cleanupWorktreeRegistrations struct {
	Prunable []string `json:"prunable"`
	// Entries are the prunable registrations with their metadata's size
	// and why each is the engine's (batch round 34, reclaims C19).
	Entries []cleanupRegistration `json:"entries"`
	Pruned  bool                  `json:"pruned"`
	// Kept names the engine's gone registrations the prune would refuse.
	Kept  []string `json:"kept,omitempty"`
	Error string   `json:"error,omitempty"`
}

// cleanupRegistration is one prunable registration.
type cleanupRegistration struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	Reason string `json:"reason"`
}

func (inv Invocation) cmdCleanup(args []string, stdout, stderr io.Writer) int {
	locale := cliLocaleValue()
	text := func(english, portuguese string) string { return cliText(locale, english, portuguese) }
	jsonOut, apply := false, false
	for _, a := range args {
		switch a {
		case "--json":
			jsonOut = true
		case "--apply":
			apply = true
		case "-h", "--help":
			_, _ = io.WriteString(stdout, text(
				"Usage: pose cleanup [--json] [--apply] — list what the engine left under TMPDIR; --apply removes what no live run uses",
				"Uso: pose cleanup [--json] [--apply] — lista o que o motor deixou no TMPDIR; --apply remove o que nenhum run vivo usa")+"\n")
			return 0
		default:
			_, _ = io.WriteString(stderr, fmt.Sprintf(text("Error: invalid argument: %s\n", "Erro: argumento inválido: %s\n"), a))
			return 2
		}
	}
	report := cleanupReport{Applied: apply}
	root, rootErr := inv.projectRoot()
	// Outside Git the project root falls back to the working directory:
	// there is no registration to check, so none is listed or pruned
	// (batch round 33, reclaims N12). Only a directory Git says is no
	// repository is that: Git missing, or a project layout or setting
	// refused, leaves the retention unknown, and nothing is collected by
	// age then, a project's longer retention never being cut to the
	// default (batch round 35, reclaims J7).
	retentionUnknown := ""
	if rootErr != nil {
		retentionUnknown = "the project cannot be resolved: " + rootErr.Error()
	} else if out, err := core.SystemProcesses().CombinedOutput(posemodel.RawHistoryGit(root, "rev-parse", "--git-dir")); err != nil {
		rootErr = err
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || !strings.Contains(string(out), "not a git repository") {
			retentionUnknown = "Git cannot tell whether this is a repository: " + strings.TrimSpace(err.Error()+" "+string(out))
		}
	}
	retention := 72
	if rootErr == nil {
		var err error
		retention, err = posemodel.HousekeepingRetentionHours(root)
		if err != nil {
			retentionUnknown = "the retention setting cannot be read: " + err.Error()
		}
	}
	switch {
	case retentionUnknown != "":
		report.Note = fmt.Sprintf("%s; nothing is collected by age, only what an ended run proves", retentionUnknown)
		// As the note says: no age collects (batch round 46, reclaims F16).
		retention = math.MaxInt
	case rootErr != nil:
		report.Note = fmt.Sprintf("outside a repository the retention is the default %dh and no worktree registration is checked", retention)
	}
	scan, err := posemodel.ScanLeftoversFor(root, "", retention, core.SystemClock().Now())
	if err != nil {
		_, _ = io.WriteString(stderr, fmt.Sprintf(text("Error: pose cleanup: %v\n", "Erro: pose cleanup: %v\n"), err))
		return 1
	}
	if retentionUnknown != "" {
		for i := range scan.Entries {
			if e := &scan.Entries[i]; e.Decision == posemodel.LeftoverCollect && e.Basis == posemodel.LeftoverBasisRetention {
				e.Decision, e.Reason = posemodel.LeftoverKeep, "kept: "+retentionUnknown
			}
		}
	}
	// An aside an interrupted removal of this project names is settled by
	// that removal's recovery, which records it (batch round 38, reclaims
	// W7).
	if rootErr == nil {
		reserved := pendingRemovalAsides(root)
		for i := range scan.Entries {
			if e := &scan.Entries[i]; e.Decision == posemodel.LeftoverCollect && reserved[filepath.Base(e.Path)] {
				e.Decision, e.Reason = posemodel.LeftoverKeep, "an interrupted removal of this project holds it; the next batch close or prepare finishes and records it"
			}
		}
	}
	report.Scan = scan
	if apply {
		for _, e := range scan.Entries {
			if e.Decision != posemodel.LeftoverCollect {
				continue
			}
			if err := posemodel.RemoveLeftover(scan.Dir, e); err != nil {
				// One another collector took is not counted, and not a
				// failure (batch round 32, N1).
				if !errors.Is(err, posemodel.ErrLeftoverGone) {
					report.Failed = append(report.Failed, err.Error())
				}
				continue
			}
			report.Removed++
			report.Freed += e.Bytes
		}
	}
	if rootErr == nil {
		// A runtime this run collects, or with --apply collected, no
		// longer holds its registration's checkout name.
		collected := map[string]bool{}
		for _, e := range scan.Entries {
			if e.Decision == posemodel.LeftoverCollect {
				if _, err := os.Lstat(e.Path); !apply || errors.Is(err, fs.ErrNotExist) {
					collected[e.Path] = true
				}
			}
		}
		report.Prune = cleanupPrunableRegistrationsAfter(root, apply, collected)
	}
	code := 0
	// A prune --apply asked for and Git refused is a failure too (batch
	// round 31, Status).
	if len(report.Failed) > 0 || apply && report.Prune != nil && report.Prune.Error != "" {
		code = 1
	}
	if jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return code
	}
	cleanupPrint(stdout, report, locale)
	return code
}

// cleanupPrunableRegistrations lists, and with apply prunes, the registrations of
// root's repository whose worktree is gone: a removed review runtime leaves
// one behind in the repository that dispatched it.
func cleanupPrunableRegistrations(root string, apply bool) *cleanupWorktreeRegistrations {
	return cleanupPrunableRegistrationsAfter(root, apply, nil)
}

// cleanupPrunableRegistrationsAfter is cleanupPrunableRegistrations once
// the runtimes in collected are, or will be, removed.
func cleanupPrunableRegistrationsAfter(root string, apply bool, collected map[string]bool) *cleanupWorktreeRegistrations {
	out := &cleanupWorktreeRegistrations{Prunable: []string{}, Entries: []cleanupRegistration{}}
	entries, err := listPrunableRegistrationEntries(root, &out.Kept, collected)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	for _, e := range entries {
		out.Prunable = append(out.Prunable, e.Path)
	}
	out.Entries = entries
	if apply && len(out.Prunable) > 0 {
		failed := []string{}
		for _, registration := range out.Prunable {
			if msg, err := pruneWorktreeRegistration(root, registration); err != nil {
				failed = append(failed, registration+": "+err.Error()+": "+strings.TrimSpace(string(msg)))
			}
		}
		if len(failed) > 0 {
			out.Error = "git worktree remove: " + strings.Join(failed, "; ")
		} else {
			out.Pruned = true
		}
	}
	return out
}

// pruneWorktreeRegistration forgets one registration whose worktree is
// gone, and no other, with Git: git worktree remove, never forced, removes
// only the administrative files of a missing worktree and refuses a
// checkout remounted there with changes. The spec forbids deleting Git's
// metadata by hand (batch round 34, reclaims C4). A registration that is
// locked, or holds an index or HEAD lock, is uncertain and kept. A test
// replaces it to make the removal fail.
var pruneWorktreeRegistration = func(root, worktree string) ([]byte, error) {
	if _, err := registrationPrunable(root, worktree); err != nil {
		return nil, err
	}
	// A runtime's checkout cannot come back while Git removes its
	// registration: a file of this process holds the gone runtime's name,
	// so nothing is created or mounted below it, and Git, finding no
	// checkout, forgets only the metadata. A runtime whose directory is
	// still there is uncertain, and its registration is kept (batch round
	// 36, reclaims K3).
	return removeGoneRegistration(root, worktree)
}

// beforeRegistrationRetire runs, in tests, between a registration's check
// and its retirement; afterRegistrationAside once it is moved aside, before
// Git removes it.
var beforeRegistrationRetire, afterRegistrationAside func()

// afterRegistrationRepair runs, in tests, once Git moved a registration
// aside and before the move is checked.
var afterRegistrationRepair func()

// registrationAsidePrefix names the private directory, in the temporary
// directory, a gone registration is moved to for its removal; the file
// registrationOriginalFile in it keeps the path it was registered at, so
// an interrupted or refused removal is taken up again, or put back, by the
// next cleanup (batch round 41, reclaims N4).
const (
	registrationAsidePrefix  = "pose-registration-"
	registrationOriginalFile = "original"
)

// registrationAsideHeader opens the record of a registration moved aside.
const registrationAsideHeader = "pose.registration-aside/v1"

// registrationAsideOriginal is the path a registration moved aside to
// worktree was registered at, when worktree is such an aside of root's
// repository. The proof is bound to the repository: the record names the
// administrative directory Git keeps for the aside, which must be the one
// root's repository holds for worktree, and the private directory is a
// directory of its own, never a link (batch round 42, reclaims L2).
func registrationAsideOriginal(root, worktree string) (string, bool) {
	original, _, ok := registrationAside(root, worktree)
	return original, ok
}

// registrationAside is registrationAsideOriginal with the administrative
// directory the record names. The original must be a checkout path of the
// engine's own, as the cleanup admits one: a record naming any other path
// never directs a directory or a fence there (batch round 44, reclaims
// V20).
func registrationAside(root, worktree string) (string, string, bool) {
	private := filepath.Dir(worktree)
	if filepath.Base(worktree) != "worktree" || !strings.HasPrefix(filepath.Base(private), registrationAsidePrefix) || !sameDirectory(filepath.Dir(private), os.TempDir()) {
		return "", "", false
	}
	if info, err := os.Lstat(private); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", "", false
	}
	raw, err := readGitdirFile(filepath.Join(private, registrationOriginalFile))
	if err != nil {
		return "", "", false
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 3 || lines[0] != registrationAsideHeader {
		return "", "", false
	}
	original, admin := lines[1], lines[2]
	if !filepath.IsAbs(original) || !filepath.IsAbs(admin) || filepath.Clean(original) == filepath.Clean(worktree) {
		return "", "", false
	}
	if _, ok := engineRegistrationOn(root, original, ""); !ok {
		return "", "", false
	}
	if found, err := worktreeAdminDir(root, worktree); err != nil || found != admin {
		return "", "", false
	}
	return original, admin, true
}

// removeGoneRegistration removes the registration of worktree, gone, with
// Git only: the spec forbids deleting Git's metadata by hand (batch round
// 40, reclaims N1). Git is first told, through git worktree repair, that
// the worktree lives at a path of this process's own private directory,
// where nothing else can create anything; the path it came from is kept in
// that directory (batch round 41, reclaims N4). That path is emptied, and
// git worktree remove, finding no checkout there, forgets only the
// metadata. The worktree's own path is never touched: a checkout that
// comes back there before Git removes the registration gets it back,
// with its HEAD and index (batch round 41, reclaims N1), and one that
// comes back later keeps every file, and is said (batch round 36, reclaims
// K3; batch round 37, reclaims S4). A locked registration is refused by
// Git.
func removeGoneRegistration(root, worktree string) ([]byte, error) {
	if original, admin, ok := registrationAside(root, worktree); ok {
		if _, err := registrationPrunable(root, worktree); err != nil {
			return nil, err
		}
		return finishRegistrationAside(root, original, worktree, newRegistrationAsideDir(filepath.Dir(worktree), original, admin, nil))
	}
	admin, err := registrationPrunable(root, worktree)
	if err != nil {
		return nil, err
	}
	// An engine runtime still there is not collected, and keeps its
	// checkout's registration (batch round 36, reclaims K3).
	if parent := filepath.Dir(worktree); posemodel.LeftoverFamilyOf(filepath.Base(parent)) != "" {
		if _, err := os.Lstat(parent); !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s is there again, or cannot be checked; the registration of %s is kept", parent, worktree)
		}
	}
	private, err := os.MkdirTemp("", registrationAsidePrefix)
	if err != nil {
		return nil, fmt.Errorf("the registration of %s cannot be moved aside: %v; it is kept", worktree, err)
	}
	// The directory made is the one emptied: a directory put at its name
	// later is never taken for it (batch round 45, reclaims A3).
	made, err := os.Lstat(private)
	if err != nil || !made.IsDir() {
		return nil, fmt.Errorf("the registration of %s cannot be moved aside: %s is no longer this process's directory; it is kept", worktree, private)
	}
	aside := newRegistrationAsideDir(private, worktree, admin, made)
	held := filepath.Join(private, "worktree")
	if err := writeSynced(filepath.Join(private, registrationOriginalFile), []byte(registrationAsideHeader+"\n"+worktree+"\n"+admin+"\n")); err != nil {
		dropRegistrationAside(aside)
		return nil, fmt.Errorf("the registration of %s cannot be moved aside: %v; it is kept", worktree, err)
	}
	if err := os.Mkdir(held, 0o700); err != nil {
		dropRegistrationAside(aside)
		return nil, fmt.Errorf("the registration of %s cannot be moved aside: %v; it is kept", worktree, err)
	}
	// The directory is pinned once made: its Git pointer is written and
	// removed through it, never through a link put at its name (batch
	// round 43, reclaims Q2).
	heldRoot, _, err := pinOwnDir(held)
	if err == nil {
		err = writePinned(heldRoot, ".git", []byte("gitdir: "+filepath.ToSlash(admin)+"\n"))
	}
	if err != nil {
		if heldRoot != nil {
			heldRoot.Close()
		}
		dropRegistrationAside(aside)
		return nil, fmt.Errorf("the registration of %s cannot be moved aside: %v; it is kept", worktree, err)
	}
	if beforeRegistrationRetire != nil {
		beforeRegistrationRetire()
	}
	out, err := core.SystemProcesses().CombinedOutput(posemodel.RawHistoryGit(root, "worktree", "repair", "--", held))
	heldRoot.Remove(".git")
	heldRoot.Close()
	if err == nil && afterRegistrationRepair != nil {
		afterRegistrationRepair()
	}
	if err != nil {
		dropRegistrationAside(aside)
		return out, fmt.Errorf("Git could not move the registration of %s aside: %v; it is kept", worktree, err)
	}
	// Git may have moved the registration even when the check cannot
	// confirm it: the record of the original path stays, for the next
	// cleanup or for git worktree repair (batch round 42, reclaims L14).
	if moved, err := worktreeAdminDir(root, held); err != nil || moved != admin {
		return out, fmt.Errorf("Git's move of the registration of %s aside to %s cannot be confirmed; the original path stays recorded in %s: run git worktree repair %s if it returns", worktree, held, private, worktree)
	}
	more, err := finishRegistrationAside(root, worktree, held, aside)
	return append(out, more...), err
}

// finishRegistrationAside removes the registration moved aside to held from
// original, or gives it back when a checkout is at original again.
func finishRegistrationAside(root, original, held string, aside registrationAsideDir) ([]byte, error) {
	// A checkout back at original, or one that cannot be checked, gets its
	// registration back. A fence an interrupted cleanup left there is this
	// engine's own and goes first (batch round 44, reclaims V3).
	giveBack := func() ([]byte, error, bool) {
		clearStaleFence(original, held)
		if _, err := os.Lstat(original); errors.Is(err, fs.ErrNotExist) {
			return nil, nil, false
		}
		out, rerr := core.SystemProcesses().CombinedOutput(posemodel.RawHistoryGit(root, "worktree", "repair", "--", original))
		if rerr != nil {
			return out, fmt.Errorf("%s is there again, or cannot be checked, while its registration is moved aside to %s, and Git could not give it back (%v); run git worktree repair %s", original, held, rerr, original), true
		}
		dropRegistrationAside(aside)
		return out, fmt.Errorf("%s is there again; its registration is given back and kept", original), true
	}
	if out, err, back := giveBack(); back {
		return out, err
	}
	// Only what this process put in its own directory goes, through the
	// directories pinned and its content checked: one replaced by a link,
	// or by a real checkout, keeps everything it holds (batch round 43,
	// reclaims Q2; batch round 44, reclaims V2).
	if err := emptyRegistrationAside(aside, false); err != nil {
		return nil, fmt.Errorf("the registration of %s, moved aside to %s, cannot be emptied (%v); the next pose cleanup takes it up again", original, held, err)
	}
	if afterRegistrationAside != nil {
		afterRegistrationAside()
	}
	// The last look comes right before Git removes the registration: a
	// checkout restored while the aside was emptied keeps its HEAD and
	// index (batch round 42, reclaims L1). From that look until Git is
	// done, original is fenced by this process's own file, in its parent
	// pinned, so no checkout can be restored there while Git removes its
	// HEAD and index (batch round 43, reclaims Q1); a fence that cannot be
	// put keeps the registration.
	if out, err, back := giveBack(); back {
		return out, err
	}
	fence, err := fenceRegistrationOriginal(original, held)
	if errors.Is(err, fs.ErrExist) {
		if out, err, back := giveBack(); back {
			return out, err
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be kept free while Git removes its registration (%v); the registration stays moved aside to %s, and the next pose cleanup takes it up again, or gives it back if %s returns", original, err, held, original)
	}
	if beforeRegistrationRemove != nil {
		beforeRegistrationRemove()
	}
	out, err := core.SystemProcesses().CombinedOutput(posemodel.RawHistoryGit(root, "worktree", "remove", "--", held))
	// The parent replaced while Git ran is said: a checkout restored there
	// by renaming the fenced parent away may have lost its HEAD and index,
	// which no fence of the same user's process can exclude (batch round
	// 44, reclaims V1).
	moved := fence.moved()
	fence.remove()
	if err != nil {
		return out, fmt.Errorf("%v; the registration of %s stays moved aside to %s, and the next pose cleanup takes it up again, or gives it back if %s returns", err, original, held, original)
	}
	dropRegistrationAside(aside)
	if moved {
		return out, fmt.Errorf("the directory of %s was replaced while Git removed its registration; a checkout restored there meanwhile is no longer registered and its HEAD and index are gone", original)
	}
	if _, err := os.Lstat(original); !errors.Is(err, fs.ErrNotExist) {
		return out, fmt.Errorf("%s came back while its registration was removed; every file of it stays, and it is no longer registered", original)
	}
	return out, nil
}

// dropRegistrationAside removes this process's private directory of a
// registration, entry by entry and never recursively, through the
// directory pinned and only what this engine put there (batch round 43,
// reclaims Q2; batch round 44, reclaims V2).
func dropRegistrationAside(aside registrationAsideDir) {
	_ = emptyRegistrationAside(aside, true)
}

// registrationAsideDir is a private directory of a registration moved
// aside: the record it holds, and, when this process made it, the
// directory made (batch round 45, reclaims A3).
type registrationAsideDir struct {
	private, admin, record string
	made                   fs.FileInfo
}

func newRegistrationAsideDir(private, original, admin string, made fs.FileInfo) registrationAsideDir {
	return registrationAsideDir{private: private, admin: admin, record: registrationAsideHeader + "\n" + original + "\n" + admin + "\n", made: made}
}

// beforeRegistrationRemove runs, in tests, while original is fenced and
// before Git removes the registration.
var beforeRegistrationRemove func()

// registrationFenceHeader opens the file that fences an original path: it
// names the aside it was put for, so an interrupted cleanup's fence is
// told from a returned checkout (batch round 44, reclaims V3).
const registrationFenceHeader = "pose.registration-fence/v1"

// registrationFence is this process's own file at an original path, in its
// parent pinned.
type registrationFence struct {
	parent     *os.Root
	parentInfo fs.FileInfo
	parentPath string
	made       bool
	name       string
	file       fs.FileInfo
	// handle keeps the fence locked while this process holds it (batch
	// round 45, reclaims A2).
	handle *os.File
}

// moved reports whether the parent's name no longer holds the directory
// pinned, or the fence is no longer there.
func (f *registrationFence) moved() bool {
	now, err := os.Lstat(f.parentPath)
	if err != nil || !now.IsDir() || !os.SameFile(now, f.parentInfo) {
		return true
	}
	at, err := f.parent.Lstat(f.name)
	return err != nil || !os.SameFile(at, f.file)
}

// remove takes the fence down, and the parent when this process made it,
// only while each is still what was made.
func (f *registrationFence) remove() {
	if at, err := f.parent.Lstat(f.name); err == nil && f.file != nil && os.SameFile(at, f.file) {
		_ = f.parent.Remove(f.name)
	}
	if f.handle != nil {
		f.handle.Close()
	}
	f.parent.Close()
	if now, err := os.Lstat(f.parentPath); f.made && err == nil && now.IsDir() && os.SameFile(now, f.parentInfo) {
		_ = syscall.Rmdir(f.parentPath)
	}
}

// fenceRegistrationOriginal puts this process's own file at original,
// making its parent first when it is missing, so no checkout can be
// restored there, by a rename or a new checkout, until the fence is
// removed. The parent is a directory of its own, never a link, and the
// fence is created through it pinned (batch round 44, reclaims V4).
func fenceRegistrationOriginal(original, held string) (*registrationFence, error) {
	parent := filepath.Dir(original)
	made := false
	if err := os.Mkdir(parent, 0o700); err == nil {
		made = true
	} else if !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	root, info, err := pinOwnDir(parent)
	if err != nil {
		if made {
			_ = syscall.Rmdir(parent)
		}
		return nil, err
	}
	f := &registrationFence{parent: root, parentInfo: info, parentPath: parent, made: made, name: filepath.Base(original)}
	file, err := root.OpenFile(f.name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		f.remove()
		return nil, err
	}
	// Locked before its text is written: a cleanup that finds the fence
	// either reads it incomplete or finds it held, and leaves it (batch
	// round 45, reclaims A2).
	f.handle = file
	lerr := lockRegistrationFence(file)
	var werr, serr error
	if lerr == nil {
		_, werr = file.Write([]byte(registrationFenceHeader + "\n" + held + "\n"))
		serr = file.Sync()
	}
	f.file, err = file.Stat()
	if lerr != nil || werr != nil || serr != nil || err != nil {
		if f.file != nil {
			_ = root.Remove(f.name)
		}
		f.file = nil
		f.remove()
		return nil, errors.Join(lerr, werr, serr, err)
	}
	return f, nil
}

// clearStaleFence removes, from original, a fence an interrupted cleanup
// put for held: a regular file holding exactly that fence's text, that no
// process holds. It is looked at and removed through original's parent
// pinned, a directory of its own, never a link to one elsewhere (batch
// round 45, reclaims A2 and A4).
func clearStaleFence(original, held string) {
	want := registrationFenceHeader + "\n" + held + "\n"
	parent, _, err := pinOwnDir(filepath.Dir(original))
	if err != nil {
		return
	}
	defer parent.Close()
	name := filepath.Base(original)
	info, err := parent.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
		return
	}
	file, err := parent.OpenFile(name, os.O_RDWR|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(opened, info) {
		return
	}
	// A fence another cleanup holds is live: it is never taken down
	// under it.
	if lockRegistrationFence(file) != nil {
		return
	}
	raw := make([]byte, len(want)+1)
	n, _ := file.ReadAt(raw, 0)
	if string(raw[:n]) != want {
		return
	}
	if now, err := parent.Lstat(name); err == nil && os.SameFile(now, info) {
		_ = parent.Remove(name)
	}
}

// pinOwnDir opens dir, a directory, without following a link at its name:
// the handle is that directory, whatever its name holds later.
func pinOwnDir(dir string) (*os.Root, fs.FileInfo, error) {
	before, err := os.Lstat(dir)
	if err != nil {
		return nil, nil, err
	}
	if !before.IsDir() {
		return nil, nil, fmt.Errorf("%s is no longer this process's directory", dir)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	if now, err := r.Stat("."); err != nil || !os.SameFile(now, before) {
		r.Close()
		return nil, nil, fmt.Errorf("%s is no longer this process's directory", dir)
	}
	return r, before, nil
}

// writePinned writes a new file name in r.
func writePinned(r *os.Root, name string, raw []byte) error {
	f, err := r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(raw)
	if cerr := f.Close(); werr == nil {
		return cerr
	}
	return werr
}

// emptyRegistrationAside removes what this engine put in its private
// directory, all through the directory pinned: the held directory, only
// while it holds nothing but the Git pointer this engine wrote for admin,
// then, with all, the record and the private directory itself. Anything
// else found there is left, and said.
func emptyRegistrationAside(aside registrationAsideDir, all bool) error {
	private := aside.private
	r, before, err := pinOwnDir(private)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer r.Close()
	if aside.made != nil && !os.SameFile(before, aside.made) {
		return fmt.Errorf("%s is no longer this process's directory", private)
	}
	if err := emptyHeldIn(r, aside.admin); err != nil {
		return err
	}
	if !all {
		return nil
	}
	// The record goes only while it is the one this engine wrote: a file
	// of the same name it did not write is left (batch round 45, reclaims
	// A3).
	if info, err := r.Lstat(registrationOriginalFile); err == nil {
		if !info.Mode().IsRegular() || info.Size() != int64(len(aside.record)) {
			return fmt.Errorf("%s holds a record this engine never wrote", private)
		}
		raw, rerr := r.ReadFile(registrationOriginalFile)
		if rerr != nil || string(raw) != aside.record {
			return fmt.Errorf("%s holds a record this engine never wrote", private)
		}
		if now, err := r.Lstat(registrationOriginalFile); err != nil || !os.SameFile(now, info) {
			return fmt.Errorf("%s holds a record this engine never wrote", private)
		}
		if err := r.Remove(registrationOriginalFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if now, err := os.Lstat(private); err != nil || !now.IsDir() || !os.SameFile(now, before) {
		return fmt.Errorf("%s is no longer this process's directory", private)
	}
	// Rmdir removes only an empty directory, never a file put at the name.
	if err := syscall.Rmdir(private); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// emptyHeldIn removes worktree, the held directory in the private
// directory r, when it holds nothing or only the Git pointer to admin.
func emptyHeldIn(r *os.Root, admin string) error {
	info, err := r.Lstat("worktree")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("its held directory was replaced")
	}
	held, err := r.OpenRoot("worktree")
	if err != nil {
		return err
	}
	defer held.Close()
	if now, err := held.Stat("."); err != nil || !os.SameFile(now, info) {
		return errors.New("its held directory was replaced")
	}
	d, err := held.Open(".")
	if err != nil {
		return err
	}
	names, err := d.Readdirnames(-1)
	d.Close()
	if err != nil {
		return err
	}
	for _, name := range names {
		if name != ".git" {
			return errors.New("its held directory holds " + name + ", which this engine never put there")
		}
		pointer := "gitdir: " + filepath.ToSlash(admin) + "\n"
		at, err := held.Lstat(".git")
		if err != nil || !at.Mode().IsRegular() || at.Size() != int64(len(pointer)) {
			return errors.New("its held directory holds a Git pointer this engine never wrote")
		}
		raw, err := held.ReadFile(".git")
		if err != nil || string(raw) != pointer {
			return errors.New("its held directory holds a Git pointer this engine never wrote")
		}
		if err := held.Remove(".git"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if now, err := r.Lstat("worktree"); err != nil || !now.IsDir() || !os.SameFile(now, info) {
		return errors.New("its held directory was replaced")
	}
	if err := r.Remove("worktree"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// writeSynced writes a new file durably.
func writeSynced(path string, raw []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(raw)
	serr := f.Sync()
	if cerr := f.Close(); werr == nil && serr == nil {
		return cerr
	}
	if werr != nil {
		return werr
	}
	return serr
}

// registrationPrunable is the one check the listing and the prune share
// (batch round 35, reclaims J16): the registration's administrative
// directory is found, holds no lock, and its worktree is gone. It returns
// the directory.
func registrationPrunable(root, worktree string) (string, error) {
	dir, err := worktreeAdminDir(root, worktree)
	if err != nil {
		return "", fmt.Errorf("the registration of %s cannot be found: %v; it is kept", worktree, err)
	}
	for _, lock := range []string{"locked", "index.lock", "HEAD.lock"} {
		if _, err := os.Lstat(filepath.Join(dir, lock)); !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("the registration of %s holds %s, or it cannot be checked; it is kept", worktree, lock)
		}
	}
	if _, err := os.Lstat(worktree); !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s is present again; its registration is kept", worktree)
	}
	return dir, nil
}

// worktreeAdminDir is the administrative directory of the registration of
// worktree in root's repository.
func worktreeAdminDir(root, worktree string) (string, error) {
	out, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if err != nil {
		return "", fmt.Errorf("the common Git directory cannot be read: %w", err)
	}
	admin := filepath.Join(valcap.GitLine(out), "worktrees")
	entries, err := os.ReadDir(admin)
	if err != nil {
		return "", err
	}
	want := filepath.Join(worktree, ".git")
	for _, e := range entries {
		dir := filepath.Join(admin, e.Name())
		// A gitdir is a short path: it is read bounded, from a regular file
		// opened without blocking, so a FIFO or a huge file in the admin
		// directory cannot stall or exhaust the cleanup (batch round 36,
		// reclaims K11).
		raw, err := readGitdirFile(filepath.Join(dir, "gitdir"))
		if err == nil && filepath.Clean(valcap.GitLine(raw)) == want {
			return dir, nil
		}
	}
	return "", fmt.Errorf("no registration of %s was found", worktree)
}

// readGitdirFile reads a worktree registration's gitdir file, bounded.
func readGitdirFile(path string) ([]byte, error) {
	f, err := openRegularNoBlock(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, gitdirFileMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > gitdirFileMaxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, gitdirFileMaxBytes)
	}
	return raw, nil
}

// gitdirFileMaxBytes bounds a gitdir file: a path, at most a few KiB.
const gitdirFileMaxBytes = 64 << 10

// poseRegistration says why a registered worktree path is one the engine
// creates: a review runtime's checkout, or a publication's gate checkout,
// directly in the temporary directory, or a batch worktree beside this
// repository's main checkout whose batch record exists. Another ancestor of
// the engine's family name, or a batch-like name elsewhere, does not
// qualify (batch round 33, N2; batch round 34, reclaims C5 and C8).
func poseRegistration(root, worktree string) (string, bool) {
	return poseRegistrationOn(root, worktree, "")
}

// poseRegistrationOn is poseRegistration for a registration Git lists on
// branch (a full ref, or "" when not known): a batch worktree's must be
// its batch's branch, so a record that outlived its worktree never claims
// an unrelated checkout that reused the path (batch round 36, reclaims
// K10).
func poseRegistrationOn(root, worktree, branch string) (string, bool) {
	// A registration this engine moved aside for its removal is taken up
	// again (batch round 41, reclaims N4).
	if original, ok := registrationAsideOriginal(root, worktree); ok {
		return "a registration of " + original + " the engine moved aside to remove", true
	}
	return engineRegistrationOn(root, worktree, branch)
}

// engineRegistrationOn is poseRegistrationOn for a checkout path of the
// engine's own, not one moved aside.
func engineRegistrationOn(root, worktree, branch string) (string, bool) {
	if m := poseBatchWorktreeName.FindStringSubmatch(filepath.Base(worktree)); m != nil {
		main, err := publishingCheckout(root)
		if err != nil || filepath.Base(worktree) != "."+filepath.Base(main)+".pose-batch-"+m[1] || !sameDirectory(filepath.Dir(worktree), filepath.Dir(main)) {
			return "", false
		}
		dir, err := batchGitDir(root)
		if err != nil {
			return "", false
		}
		// The record must be this batch's, for this worktree of this
		// project: a regular file at the name is not proof (batch round 35,
		// reclaims J6).
		path := batchRecordPath(dir, m[1])
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", false
		}
		raw, err := posemodel.ReadRegularFileBounded(path, info, reviewBatchRecordMaxBytes)
		if err != nil {
			return "", false
		}
		var b reviewBatch
		if json.Unmarshal(raw, &b) != nil || b.Schema != reviewBatchSchema || b.ID != m[1] || b.Worktree == "" || !sameDirectory(filepath.Dir(b.Worktree), filepath.Dir(worktree)) || filepath.Base(b.Worktree) != filepath.Base(worktree) || b.Origin == "" || b.Branch != "pose-batch/"+m[1] || branch != "" && branch != "refs/heads/"+b.Branch {
			return "", false
		}
		return "the worktree of review batch " + m[1] + " is gone", true
	}
	parent := filepath.Dir(worktree)
	switch family := posemodel.LeftoverFamilyOf(filepath.Base(parent)); {
	case filepath.Base(worktree) == "worktree" && family == "review-runtime":
	case publishCheckoutName.MatchString(filepath.Base(worktree)) && family == "publish-scratch":
	default:
		return "", false
	}
	if !sameDirectory(filepath.Dir(parent), os.TempDir()) {
		return "", false
	}
	return "the checkout of the engine's " + posemodel.LeftoverFamilyOf(filepath.Base(parent)) + " " + filepath.Base(parent) + " is gone", true
}

// publishCheckoutName is the name a publication gives a gate checkout.
var publishCheckoutName = regexp.MustCompile(`^checkout-[1-9][0-9]{0,3}$`)

// sameDirectory reports whether a and b name one directory, compared
// after resolving links, or lexically when either cannot be resolved.
func sameDirectory(a, b string) bool {
	ra, aerr := filepath.EvalSymlinks(a)
	rb, berr := filepath.EvalSymlinks(b)
	if aerr != nil || berr != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// poseBatchWorktreeName is the name prepare gives a batch worktree.
var poseBatchWorktreeName = regexp.MustCompile(`^\..+\.pose-batch-([0-9]{8}T[0-9]{6}-[0-9a-f]{8})$`)

// listPrunableRegistrations lists the worktrees of root's repository Git
// marks prunable.
func listPrunableRegistrations(root string) ([]string, error) {
	entries, err := listPrunableRegistrationEntries(root, new([]string), nil)
	paths := []string{}
	for _, e := range entries {
		paths = append(paths, e.Path)
	}
	return paths, err
}

// listPrunableRegistrationEntries lists the engine's prunable registrations
// with the size of each one's metadata and why it is the engine's.
//
// A registration whose engine runtime is still there and not collected is
// kept: its removal holds the runtime's name, which a kept runtime still
// takes (batch round 37, reclaims S9).
func listPrunableRegistrationEntries(root string, kept *[]string, collected map[string]bool) ([]cleanupRegistration, error) {
	raw, err := core.SystemProcesses().Output(posemodel.RawHistoryGit(root, "worktree", "list", "--porcelain"))
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	// Only the engine's own registrations, gone and not locked: a locked
	// registration is one its owner asked Git to keep (batch round 32, N2).
	prunable := []cleanupRegistration{}
	current, branch, gone, locked := "", "", false, false
	flush := func() {
		if current == "" || !gone || locked {
			return
		}
		reason, ok := poseRegistrationOn(root, current, branch)
		if ok && poseBatchWorktreeName.MatchString(filepath.Base(current)) && branch == "" {
			ok = false
		}
		if !ok {
			return
		}
		// What the prune would refuse is not listed as prunable: it is
		// said kept, with why (batch round 35, reclaims J16).
		dir, err := registrationPrunable(root, current)
		if err != nil {
			*kept = append(*kept, err.Error())
			return
		}
		if parent := filepath.Dir(current); posemodel.LeftoverFamilyOf(filepath.Base(parent)) != "" && !collected[parent] {
			if _, err := os.Lstat(parent); !errors.Is(err, fs.ErrNotExist) {
				*kept = append(*kept, fmt.Sprintf("the runtime %s of %s is kept, so its registration is kept with it", parent, current))
				return
			}
		}
		prunable = append(prunable, cleanupRegistration{Path: current, Bytes: posemodel.TreeBytes(dir), Reason: reason + "; its registration is unlocked"})
	}
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			current, branch, gone, locked = strings.TrimPrefix(line, "worktree "), "", false, false
		case strings.HasPrefix(line, "branch "):
			branch = strings.TrimPrefix(line, "branch ")
		case line == "prunable" || strings.HasPrefix(line, "prunable "):
			gone = true
		case line == "locked" || strings.HasPrefix(line, "locked "):
			locked = true
		}
	}
	flush()
	return prunable, nil
}

func cleanupPrint(w io.Writer, r cleanupReport, locale cliLocale) {
	text := func(english, portuguese string) string { return cliText(locale, english, portuguese) }
	var b strings.Builder
	defer func() { _, _ = io.WriteString(w, b.String()) }()
	count, bytes := r.Scan.Collectable()
	kept := len(r.Scan.Entries) - count
	b.WriteString(fmt.Sprintf("cleanup.dir=%s\n", r.Scan.Dir))
	b.WriteString(fmt.Sprintf("cleanup.retention_hours=%d\n", r.Scan.RetentionHours))
	for _, e := range r.Scan.Entries {
		b.WriteString(fmt.Sprintf("cleanup.entry.%s=%s %s %s — %s\n", e.Family, e.Decision, e.Path, humanBytes(e.Bytes), e.Reason))
	}
	for _, p := range r.Scan.Problems {
		b.WriteString(fmt.Sprintf("cleanup.problem=%s\n", p))
	}
	b.WriteString(fmt.Sprintf("cleanup.collectable=%d (%s)\n", count, humanBytes(bytes)))
	b.WriteString(fmt.Sprintf("cleanup.kept=%d\n", kept))
	if r.Prune != nil {
		b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.prunable=%d\n", len(r.Prune.Prunable)))
		// Each candidate is named, so the registrations --apply forgets
		// can be inspected first (batch round 33, N14).
		for _, registration := range r.Prune.Entries {
			b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.candidate=%q size=%s reason=%q\n", registration.Path, humanBytes(registration.Bytes), registration.Reason))
		}
		for _, k := range r.Prune.Kept {
			b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.kept=%q\n", k))
		}
		if r.Prune.Error != "" {
			b.WriteString(fmt.Sprintf("cleanup.worktree_registrations.error=%s\n", r.Prune.Error))
		}
	}
	if r.Applied {
		b.WriteString(fmt.Sprintf("cleanup.removed=%d (%s)\n", r.Removed, humanBytes(r.Freed)))
		for _, f := range r.Failed {
			b.WriteString(fmt.Sprintf("cleanup.failed=%s\n", f))
		}
		if r.Prune != nil && r.Prune.Pruned {
			b.WriteString("cleanup.worktree_registrations.pruned=true" + "\n")
		}
	} else if count > 0 || (r.Prune != nil && len(r.Prune.Prunable) > 0) {
		b.WriteString(text("[hint] pose cleanup --apply removes them", "[hint] pose cleanup --apply os remove") + "\n")
	}
	if r.Note != "" {
		b.WriteString(fmt.Sprintf("cleanup.note=%s\n", r.Note))
	}
}

// humanBytes is n in the largest binary unit that keeps it at least 1.
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
