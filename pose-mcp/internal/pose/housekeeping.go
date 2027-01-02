package pose

// The engine's leftovers outside the repository (spec
// pose-reclaims-its-own-leftovers R1, R2, R5).
//
// A delegated review works in a runtime directory under TMPDIR, and a few
// other commands keep a scratch directory there while they run. Each removes
// its directory when it ends; a process that is killed, or a machine that
// stops, leaves it behind. Nothing else removed them: a machine running the
// suites and the review rounds accumulated about 21 thousand of them, 100 GiB.
//
// A leftover is recognised by its name, the form the engine gives it, and is
// collected only with proof that no live process uses it: the owner file the
// engine writes into a runtime directory names the process that created it,
// and a directory without one (an earlier engine's, or a scratch directory)
// is collected only after housekeeping.unowned_retention_hours without a
// change. A resumed review does not need the old directory: it recreates its
// checkout, and refuses to start while the path is taken, so collecting a
// dead runtime directory frees the resume instead of losing it.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	cfg "github.com/harne8/pose-mcp/internal/settings"
)

// Bases of a collect decision.
const (
	LeftoverBasisOwner     = "owner"
	LeftoverBasisRetention = "retention"
)

// runtimeOwnerFile names, inside a runtime directory, the process that
// created it.
const runtimeOwnerFile = ".pose-owner.json"

// Leftover decisions.
const (
	LeftoverCollect = "collect"
	LeftoverKeep    = "keep"
)

// leftoverFamily is one kind of directory the engine leaves under TMPDIR.
type leftoverFamily struct {
	Name string
	Form *regexp.Regexp
}

// leftoverFamilies are the names the engine gives what it creates under
// TMPDIR: os.MkdirTemp appends a decimal number to a pattern, and a review
// runtime named after its attempt carries ten hex digits.
var leftoverFamilies = []leftoverFamily{
	// Only the two forms the engine generates: os.MkdirTemp's decimal
	// suffix and an attempt's ten hex digits; a recorded name of any other
	// form is no proof the directory is the engine's (batch round 31,
	// Names).
	{"review-runtime", regexp.MustCompile(`^pose-review-run-([0-9]{1,10}|[0-9a-f]{10})$`)},
	{"task-runtime", regexp.MustCompile(`^pose-task-run-[0-9]{1,10}$`)},
	{"index-scratch", regexp.MustCompile(`^pose-index-[0-9]{1,10}$`)},
	{"extension-catalog-scratch", regexp.MustCompile(`^pose-extension-catalog-[0-9]{1,10}$`)},
	{"publish-scratch", regexp.MustCompile(`^pose-publish-[0-9]{1,10}$`)},
}

// Leftover is one directory the engine left under TMPDIR, with what
// housekeeping decides about it.
type Leftover struct {
	Family   string `json:"family"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Decision string `json:"decision"`
	// Basis is what decided it: the recorded owner, or the retention of a
	// directory without one.
	Basis  string `json:"basis"`
	Reason string `json:"reason"`
	// scanned is the object the scan judged: a removal takes only that
	// object, never one created at the same name since (batch round 32,
	// N1).
	scanned fs.FileInfo
	// scannedChange is the newest change the scan saw in the tree: a
	// removal revalidates the tree against it once the entry is excluded
	// (batch round 33, N6).
	scannedChange  time.Time
	scannedEntries int
	// allocated is the disk space the tree held alone at the scan, when known.
	allocated *int64
}

// ErrLeftoverGone is an entry no longer there when its removal came: another
// collector took it, and this removal is not counted (batch round 32, N1).
var ErrLeftoverGone = errors.New("is already gone")

// LeftoverScan is what one scan of TMPDIR found.
type LeftoverScan struct {
	Dir            string     `json:"dir"`
	RetentionHours int        `json:"retention_hours"`
	Entries        []Leftover `json:"entries"`
	// Problems are entries the scan could not judge; they are kept.
	Problems []string `json:"problems,omitempty"`
}

// Collectable counts the entries to collect and their bytes.
func (s LeftoverScan) Collectable() (count int, bytes int64) {
	for _, e := range s.Entries {
		if e.Decision == LeftoverCollect {
			count++
			bytes += e.Bytes
		}
	}
	return count, bytes
}

// writeRuntimeOwner records in dir the process creating it, so housekeeping
// can tell a live run's directory from a dead one's.

// The operations a runtime owner records, one per runtime family.
const (
	runtimeOwnerReviewOperation  = "delegated review run"
	runtimeOwnerTaskOperation    = "delegated task run"
	ScratchOwnerPublishOperation = "publish gates"
	ScratchOwnerIndexOperation   = "private index copy"
	ScratchOwnerCatalogOperation = "extension catalog fetch"
)

// HoldScratchOwner records the running producer of the scratch directory
// dir and holds its runtime lock until the returned release, which comes
// before dir is removed: a producer that only reads its scratch for longer
// than the retention is live, never collected (batch round 34, reclaims
// C11).
func HoldScratchOwner(dir, root, operation string) (func(), error) {
	return writeRuntimeOwner(dir, root, operation)
}

// ownerFitsEntry reports whether an owner file belongs to the entry it was
// found in: the schema the engine writes, the entry's own runtime resource,
// and the operation of its family. A copied owner names another directory
// and proves nothing about this one (batch round 32, N4).
func ownerFitsEntry(owner StartLockOwner, entry string) bool {
	if owner.SchemaVersion != StartLockOwnerSchemaVersion || owner.Resource != "runtime:"+entry {
		return false
	}
	switch leftoverFamilyOf(entry) {
	case "review-runtime":
		return owner.Operation == runtimeOwnerReviewOperation
	case "task-runtime":
		return owner.Operation == runtimeOwnerTaskOperation
	case "publish-scratch":
		return owner.Operation == ScratchOwnerPublishOperation
	case "index-scratch":
		return owner.Operation == ScratchOwnerIndexOperation
	case "extension-catalog-scratch":
		return owner.Operation == ScratchOwnerCatalogOperation
	}
	return false
}

// writeRuntimeOwner records the run that owns dir and takes the runtime
// lock it holds until the returned release: the lock is the run's lifetime
// on every platform, so a collector can tell a live run from an ended one
// where no process proof exists, and a current lock is never overridden by
// an owner whose process is gone (batch round 33, N4 and N5). The release
// comes before the run removes dir.
func writeRuntimeOwner(dir, root, operation string) (func(), error) {
	owner := currentStartLockOwner(root, "runtime:"+filepath.Base(dir), operation)
	owner.Directory = pathIdentity(dir)
	raw, err := json.Marshal(owner)
	if err != nil {
		return func() {}, err
	}
	release, err := holdRuntimeLock(dir)
	if err != nil {
		return func() {}, fmt.Errorf("the runtime lock cannot be taken: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, runtimeOwnerFile), append(raw, '\n'), 0o600); err != nil {
		release()
		return func() {}, err
	}
	return release, nil
}

// runtimeLockWait bounds how long a start waits for a probe holding its
// runtime lock.
var runtimeLockWait = 5 * time.Second

// runtimeLockFile is the file a live run keeps locked in its directory.
const runtimeLockFile = ".pose-runtime.lock"

// holdRuntimeLock takes dir's runtime lock without waiting.
// A scan probing the lock holds it only for that probe: a start that meets
// such a probe waits for it rather than fail (batch round 34, reclaims C1).
func holdRuntimeLock(dir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, runtimeLockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	release, err := lockSpecTransferFile(f)
	for deadline := engineEffects().Now().Add(runtimeLockWait); err != nil && lockContended(err) && engineEffects().Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		release, err = lockSpecTransferFile(f)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	// This process records what it holds: a lock file replaced under a
	// live hold reads free to a probe, and only this record proves the
	// original released (batch round 39, reclaims Z9).
	keys := heldRuntimeKeys(dir)
	heldRuntimeLocks.Lock()
	for _, k := range keys {
		heldRuntimeLocks.m[k]++
	}
	heldRuntimeLocks.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			release()
			_ = f.Close()
			heldRuntimeLocks.Lock()
			for _, k := range keys {
				if heldRuntimeLocks.m[k]--; heldRuntimeLocks.m[k] <= 0 {
					delete(heldRuntimeLocks.m, k)
				}
			}
			heldRuntimeLocks.Unlock()
		})
	}, nil
}

// heldRuntimeLocks counts the runtime locks this process holds, by the
// directory's path and identity.
var heldRuntimeLocks = struct {
	sync.Mutex
	m map[string]int
}{m: map[string]int{}}

// heldRuntimeKeys are the keys dir is held under: its clean path, and its
// identity where the platform gives one, so a rename does not hide it.
func heldRuntimeKeys(dir string) []string {
	keys := []string{"path:" + filepath.Clean(dir)}
	if id := pathIdentity(dir); id != "" {
		keys = append(keys, "id:"+id)
	}
	return keys
}

// runtimeHeldHere reports whether this process still holds dir's runtime
// lock through the hold it took.
func runtimeHeldHere(dir string) bool {
	heldRuntimeLocks.Lock()
	defer heldRuntimeLocks.Unlock()
	for _, k := range heldRuntimeKeys(dir) {
		if heldRuntimeLocks.m[k] > 0 {
			return true
		}
	}
	return false
}

// Runtime lock states.
const (
	runtimeLockAbsent  = "absent"
	runtimeLockHeld    = "held"
	runtimeLockFree    = "free"
	runtimeLockUnknown = "unknown"
)

// takeRuntimeLock takes dir's runtime lock when a run left one and none
// holds it: the state, and the release while it is taken.
func takeRuntimeLock(dir string) (string, func()) {
	path := filepath.Join(dir, runtimeLockFile)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return runtimeLockAbsent, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return runtimeLockUnknown, nil
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return runtimeLockUnknown, nil
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		_ = f.Close()
		return runtimeLockUnknown, nil
	}
	release, err := lockSpecTransferFile(f)
	if err != nil {
		_ = f.Close()
		if lockContended(err) {
			return runtimeLockHeld, nil
		}
		return runtimeLockUnknown, nil
	}
	return runtimeLockFree, func() { release(); _ = f.Close() }
}

// HousekeepingRetentionHours is the retention the settings of root give, or
// the default with the reason it could not be read.
func HousekeepingRetentionHours(root string) (int, error) {
	const fallback = 72
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		return fallback, fmt.Errorf("the settings cannot be read: %w", err)
	}
	value, err := settings.Resolve(cfg.SettingHousekeepingUnownedRetentionHours)
	if err != nil {
		return fallback, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return fallback, fmt.Errorf("%s is %q, not a positive integer", cfg.SettingHousekeepingUnownedRetentionHours, value.Value)
	}
	// The retention every report states is the one the decision uses: an
	// hour count past what a duration holds is the longest retention
	// (batch round 32, N43).
	if n > maxRetentionHours {
		n = maxRetentionHours
	}
	return n, nil
}

// ScanLeftovers lists the engine's leftovers in dir (TMPDIR when empty) with
// a decision for each. Nothing is removed.
func ScanLeftovers(dir string, retentionHours int, now time.Time) (LeftoverScan, error) {
	return ScanLeftoversFor("", dir, retentionHours, now)
}

// ScanLeftoversFor is ScanLeftovers for the project at root: a lockless
// runtime whose run an active delegation marker of the project still names
// is in use, whatever its owner file or age says (batch round 35, reclaims
// J4).
func ScanLeftoversFor(root, dir string, retentionHours int, now time.Time) (LeftoverScan, error) {
	return scanMaintenance(root, dir, retentionHours, now, nil)
}

func scanMaintenance(root, dir string, retentionHours int, now time.Time, round *MaintenanceRound) (LeftoverScan, error) {
	var active map[string]bool
	activeLoaded := false
	if dir == "" {
		dir = os.TempDir()
	}
	scan := LeftoverScan{Dir: dir, RetentionHours: retentionHours, Entries: []Leftover{}}
	entries, err := round.listTop(dir)
	if err != nil || (round != nil && round.report.Partial != "") {
		return scan, err
	}
	if round != nil && round.report.Cursor != "" {
		for i, e := range entries {
			if maintenanceKey(e.Name()) == round.report.Cursor {
				entries = append(entries[i+1:], entries[:i+1]...)
				break
			}
		}
		round.report.Cursor = ""
	}
	for _, e := range entries {
		family := leftoverFamilyOf(e.Name())
		if family == "" {
			continue
		}
		if !round.Admit() {
			break
		}
		if round != nil {
			round.report.Cursor = maintenanceKey(e.Name())
		}
		path := filepath.Join(dir, e.Name())
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			scan.Problems = append(scan.Problems, fmt.Sprintf("%s cannot be read: %v", path, err))
			continue
		}
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !ownedByCurrentUser(path, info) {
			continue // not something this engine, as this user, created
		}
		entry := Leftover{Family: family, Path: path, scanned: info}
		if round == nil {
			var complete bool
			entry.scannedChange, entry.Bytes, complete = scanLeftoverTree(path, info.ModTime())
			entry.Decision, entry.Basis, entry.Reason = decideLeftover(path, info, retentionHours, now, func(string, time.Time) (time.Time, bool) {
				return entry.scannedChange, complete
			})
			if !complete {
				entry.Decision, entry.Basis, entry.Reason = LeftoverKeep, LeftoverBasisRetention, "incomplete tree inspection"
			}
		} else {
			var complete bool
			start := round.inspected
			entry.scannedChange, entry.Bytes, complete = round.inspectTree(path, info)
			entry.scannedEntries = round.inspected - start
			if allocated := round.allocated; !round.allocationUnknown {
				entry.allocated = &allocated
			}
			if !complete {
				break
			}
			entry.Decision, entry.Basis, entry.Reason = decideLeftover(path, info, retentionHours, now, func(string, time.Time) (time.Time, bool) {
				return entry.scannedChange, true
			})
		}
		// An aside another collection's removal reserved is its alone,
		// whichever project scans (batch round 39, reclaims Z6).
		if collectingSuffix.MatchString(e.Name()) {
			if why := asideReserved(dir, e.Name()); why != "" {
				entry.Decision, entry.Basis, entry.Reason = LeftoverKeep, LeftoverBasisOwner, why
			}
		}
		// A review runtime's own project, the one its owner names, is
		// asked whether a run of it is active, whether its lock is free or
		// it has none: markers that cannot all be read, or a project that
		// cannot be established, prove nothing (batch round 36, reclaims
		// K2; round 38, W4).
		if entry.Decision == LeftoverCollect && family == "review-runtime" {
			if !activeLoaded {
				active, activeLoaded = activeRuntimeNames(root), true
			}
			if why := legacyRuntimeInUse(root, path, active); why != "" {
				entry.Decision, entry.Basis, entry.Reason = LeftoverKeep, LeftoverBasisOwner, why
			} else if pendingRuntimeContinuation(path) {
				entry.Decision, entry.Basis, entry.Reason = LeftoverKeep, LeftoverBasisOwner, "a review continuation is pending or cannot be verified"
			}
		}
		// A run whose owner ended may have been interrupted resumably: its
		// runtime is kept until the retention passes, as a resumable
		// session keeps its directory until the resume or the deadline
		// (batch round 38, reclaims W20).
		if entry.Decision == LeftoverCollect && entry.Basis == LeftoverBasisOwner && family == "review-runtime" {
			if why := resumableRuntimeKept(path, entry.scannedChange, retentionHours, now); why != "" {
				entry.Decision, entry.Reason = LeftoverKeep, why
			}
		}
		scan.Entries = append(scan.Entries, entry)
	}
	sort.Slice(scan.Entries, func(i, j int) bool { return scan.Entries[i].Path < scan.Entries[j].Path })
	return scan, nil
}

// LeftoverFamilyOf is the family of an entry name the engine creates under
// TMPDIR, or "" for any other name.
func LeftoverFamilyOf(name string) string { return leftoverFamilyOf(name) }

// collectingSuffix marks an entry a removal moved aside: one a removal that
// failed or was interrupted left behind is still its run's leftover, found
// by cleanup and doctor again (batch round 33, N11).
var collectingSuffix = regexp.MustCompile(`\.pose-collecting-[0-9a-f]{12}$`)

// leftoverRunName is an entry's name without the mark of a removal.
func leftoverRunName(name string) string {
	return collectingSuffix.ReplaceAllString(name, "")
}

func leftoverFamilyOf(name string) string {
	name = leftoverRunName(name)
	for _, f := range leftoverFamilies {
		if f.Form.MatchString(name) && mkdirTempSuffix(f.Name, name) {
			return f.Name
		}
	}
	return ""
}

// mkdirTempSuffix reports whether name ends as os.MkdirTemp names it, a
// canonical uint32 in decimal, or as an attempt's ten hex digits: a
// decimal no MkdirTemp can produce, such as pose-index-123456789012345 or
// one with a leading zero, is not the engine's (batch round 32, N3).
func mkdirTempSuffix(family, name string) bool {
	suffix := name[strings.LastIndexByte(name, '-')+1:]
	if family == "review-runtime" && len(suffix) == 10 && strings.Trim(suffix, "0123456789abcdef") == "" {
		return true // an attempt's hex digits
	}
	n, err := strconv.ParseUint(suffix, 10, 32)
	return err == nil && strconv.FormatUint(n, 10) == suffix
}

// maxRetentionHours is the longest retention a duration holds.
const maxRetentionHours = int(math.MaxInt64 / int64(time.Hour))

// ownerPublished reports whether dir holds the owner file of its own run.
// ownerPublished says whether dir's run published its owner: published,
// absent, or present but not this run's or unreadable (batch round 35,
// settings N73).
func ownerPublished(dir string) ownerPublication {
	_, state := readRuntimeOwner(dir)
	return state
}

// readRuntimeOwner reads dir's owner file and says whether it is this
// run's.
func readRuntimeOwner(dir string) (StartLockOwner, ownerPublication) {
	var owner StartLockOwner
	path := filepath.Join(dir, runtimeOwnerFile)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return owner, ownerAbsent
	}
	if err != nil {
		return owner, ownerInvalid
	}
	raw, err := ReadRegularFileBounded(path, info, 64<<10)
	if err != nil {
		return owner, ownerInvalid
	}
	if json.Unmarshal(raw, &owner) != nil || !ownerFitsEntry(owner, leftoverRunName(filepath.Base(dir))) || !ownerBindsDir(owner, dir) {
		return owner, ownerInvalid
	}
	return owner, ownerValid
}

// ownerBindsDir reports whether owner was written in dir itself, by the
// directory identity it records. An owner with no identity binds nothing:
// a copy of it in a fresh directory of the same name would otherwise
// authorize that directory's deletion (batch round 39, reclaims Z8).
func ownerBindsDir(owner StartLockOwner, dir string) bool {
	id := pathIdentity(dir)
	return id != "" && owner.Directory == id
}

type ownerPublication int

const (
	ownerAbsent ownerPublication = iota
	ownerValid
	ownerInvalid
)

// legacyRuntimeInUse says why the lockless review runtime at path may be
// in use, or "": its project is the one its owner names, else root.
func legacyRuntimeInUse(root, path string, active map[string]bool) string {
	// A runtime with no owner naming its project may be another project's
	// sharing this TMPDIR: this project's markers say nothing of it, so it
	// is kept (batch round 37, reclaims S2).
	owner, state := readRuntimeOwner(path)
	if state != ownerValid || owner.Worktree == "" {
		return "its project cannot be established, so its active runs cannot be checked; remove it by hand once no run uses it"
	}
	project := owner.Worktree
	if project == "" {
		return "its project is unknown, so its active runs cannot be checked; remove it by hand once no run uses it"
	}
	names := active
	if project != root {
		var ok bool
		if names, ok = activeRuntimeNamesOf(project); !ok {
			return "the active runs of its project " + project + " cannot all be read; remove it by hand once no run uses it"
		}
	} else if active == nil {
		return "the active runs of its project cannot all be read; remove it by hand once no run uses it"
	}
	// The project the scan runs for is asked too.
	if name := leftoverRunName(filepath.Base(path)); names[name] || active[name] {
		return "in use: an active delegation of its project names its run"
	}
	return ""
}

// A continuation claim outlives ordinary retention until its result is
// confirmed. Check all runs sharing this runtime, including later rounds
// whose attempt ID would otherwise point at a different directory.
func pendingRuntimeContinuation(runtime string) bool {
	owner, state := readRuntimeOwner(runtime)
	if state != ownerValid || owner.Worktree == "" {
		return true
	}
	project := owner.Worktree
	dir, err := OpenInstanceDir(project, InstanceRel(project, reviewContinuationsDir), false)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	defer dir.Close()
	// The record inventory verifies the predecessor and receipt bindings.
	// Transcripts and private session contents are not needed here.
	runs, lost, err := ReviewRuns(Store{Root: project}).reviewRunRecords()
	if err != nil || len(lost) > 0 {
		return true
	}
	name := leftoverRunName(filepath.Base(runtime))
	for _, run := range runs {
		path, ok := reviewRunRuntimeDirPath(runtimeSourceOf(run))
		if !ok || filepath.Base(path) != name {
			continue
		}
		claim, err := dir.Lstat(run.RunID + ".json")
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !claim.Mode().IsRegular() {
			return true
		}
		receipt, err := dir.Lstat(run.RunID + ".result.json")
		if err != nil || !receipt.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// resumableRuntimeKept says why a review runtime whose owner ended is kept
// for a resume: its project's history records its attempt as interrupted,
// resumable and not yet continued, or cannot be read, and the retention has
// not passed since the runtime last changed. It is "" when it can go.
func resumableRuntimeKept(path string, changed time.Time, retentionHours int, now time.Time) string {
	owner, state := readRuntimeOwner(path)
	known := state == ownerValid && owner.Worktree != ""
	// The retention is the longer of the collector's and the owning
	// project's own: a project that keeps its interrupted runs 72 hours
	// keeps them that long whoever collects (batch round 46, reclaims F9).
	// An owner whose retention cannot be read keeps its runtime.
	if known {
		ownHours, err := HousekeepingRetentionHours(owner.Worktree)
		if err != nil {
			return "the retention of its project cannot be read (" + err.Error() + "), so it is kept"
		}
		retentionHours = max(retentionHours, ownHours)
	}
	if age := now.Sub(changed); age >= time.Duration(min(retentionHours, maxRetentionHours))*time.Hour {
		return ""
	}
	if !known {
		return "its project cannot be established, so whether its run can be resumed cannot be checked; it is kept for the retention"
	}
	runs, lost, err := ReviewRuns(Store{Root: owner.Worktree}).ReadReviewRuns("")
	if err != nil || len(lost) > 0 {
		return "the review history of its project cannot all be read, so whether its run can be resumed cannot be checked; it is kept for the retention"
	}
	if id := resumableRunOf(runs, filepath.Base(path)); id != "" {
		return fmt.Sprintf("its run %s was interrupted and can be resumed; it is kept for the %dh retention (%s)", id, retentionHours, cfg.SettingHousekeepingUnownedRetentionHours)
	}
	return ""
}

// resumableRunOf is the run whose runtime is named name, when it was
// interrupted resumably and no run continued it yet.
func resumableRunOf(runs []ReviewRun, name string) string {
	continued := map[string]bool{}
	for _, run := range runs {
		if run.Resumes != "" {
			continued[run.Resumes] = true
		}
	}
	for _, run := range runs {
		// A continued round runs in its predecessor's runtime, which its
		// safety record names: the directory is the one runtimeSourceOf
		// gives, not its own attempt's (batch round 39, reclaims Z3).
		if dir, ok := reviewRunRuntimeDirPath(runtimeSourceOf(run)); !ok || filepath.Base(dir) != name {
			continue
		}
		if run.Status == ReviewRunInterrupted && run.Interruption != nil && run.Interruption.Resumable && !continued[run.RunID] {
			return run.RunID
		}
	}
	return ""
}

// activeRuntimeNames are the review runtime names of root's delegation
// markers whose run is not proven ended; nil when they cannot all be read.
func activeRuntimeNames(root string) map[string]bool {
	if root == "" {
		return map[string]bool{}
	}
	out, ok := activeRuntimeNamesOf(root)
	if !ok {
		return nil
	}
	return out
}

func activeRuntimeNamesOf(root string) (map[string]bool, bool) {
	out := map[string]bool{}
	markers, lost, err := (DelegationActivity{Root: root}).ListDelegationActive()
	if err != nil || len(lost) > 0 {
		return nil, false
	}
	for _, m := range markers {
		if m.Liveness == LockOwnerDead {
			continue
		}
		if path, ok := reviewRunRuntimeDirPath(m.AttemptID); ok {
			out[filepath.Base(path)] = true
		}
	}
	return out, true
}

// TerminationUnconfirmedFile marks a runtime whose run could not confirm
// that every process it started ended.
const TerminationUnconfirmedFile = ".pose-termination-unconfirmed"

// markRunUnconfirmed writes the mark in the runtime root before a launch:
// created exclusively through the root, it never follows a link a run left
// (batch round 36, reclaims K19).
func markRunUnconfirmed(root *os.Root) error {
	f, err := root.OpenFile(TerminationUnconfirmedFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte("processes the run started may still run\n"))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// clearRunUnconfirmed drops the mark once the run's processes are
// confirmed ended.
func clearRunUnconfirmed(root *os.Root) error {
	err := root.Remove(TerminationUnconfirmedFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// hasRuntimeLockFile reports whether dir holds a runtime lock file: there
// the lock, not a marker, decides.
func hasRuntimeLockFile(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, runtimeLockFile))
	return err == nil
}

// leftoverDecision judges one directory: by its owner when it names one,
// otherwise by how long it has gone unchanged.
func leftoverDecision(path string, info fs.FileInfo, retentionHours int, now time.Time) (decision, basis, reason string) {
	return decideLeftover(path, info, retentionHours, now, latestChange)
}

func decideLeftover(path string, info fs.FileInfo, retentionHours int, now time.Time, change func(string, time.Time) (time.Time, bool)) (decision, basis, reason string) {
	// A run that could not confirm its processes ended left them its
	// runtime: it stays until someone checks by hand, whatever the lock
	// says (batch round 35, reclaims J19).
	// No scan proves the mark stale: a helper with a clean environment can
	// hold the runtime's path without naming it anywhere a scan reads, so
	// the mark stands until someone confirms the end (batch round 38,
	// reclaims W3, replacing the round 36 K1 scan).
	if _, err := os.Lstat(filepath.Join(path, TerminationUnconfirmedFile)); !errors.Is(err, fs.ErrNotExist) {
		return LeftoverKeep, LeftoverBasisOwner, "its run could not confirm its processes ended, and they may still use it; remove it by hand once none runs"
	}
	// A run's lock is its lifetime on every platform: held, the run is
	// live whatever its recorded process says; free, the run ended (batch
	// round 33, N4 and N5).
	switch state, release := takeRuntimeLock(path); state {
	case runtimeLockHeld:
		return LeftoverKeep, LeftoverBasisOwner, "in use: its run holds the runtime lock"
	case runtimeLockFree:
		release()
		// A free lock proves a run ended only where that run published its
		// owner, which it does once it holds the lock: a lock without one is
		// a start not yet past its creation, or no run's (batch round 34,
		// reclaims C1). Such a directory is judged as one without an owner.
		owner, published := readRuntimeOwner(path)
		switch published {
		case ownerValid:
			// A free lock against a live owner is conflicting evidence: a
			// run whose lock file was replaced still holds the old one
			// (batch round 36, reclaims K20).
			// An owner that is this very process held the lock through
			// another open file, which the lock just taken shows released:
			// its producer ended here (as a publication's scratch, released
			// before the collection in the same process).
			self := currentStartLockOwner("", "", "")
			ownedHere := owner.PID == self.PID && owner.Host == self.Host && owner.BootID == self.BootID && owner.PIDNamespace == self.PIDNamespace && owner.ProcessStart == self.ProcessStart
			// Matching PID and hostname alone cannot override an unknown
			// machine, boot or namespace. Only a confirmed live self can
			// use the in-process lock registry as proof of release.
			liveness, detail := probeRuntimeOwner(owner)
			ownedHere = ownedHere && liveness == LockOwnerActive
			if liveness != LockOwnerDead && !ownedHere {
				return LeftoverKeep, LeftoverBasisOwner, "its runtime lock is free but its owner is not proven gone (" + detail + "); remove it by hand once no run uses it"
			}
			// This process's own run counts as ended only once its hold
			// on the original lock was released: a replaced lock file
			// reads free while the producer still holds the old one
			// (batch round 39, reclaims Z9).
			if ownedHere && runtimeHeldHere(path) {
				return LeftoverKeep, LeftoverBasisOwner, "in use: a run in this process still holds its runtime lock"
			}
			return LeftoverCollect, LeftoverBasisOwner, "the run that created it ended: its runtime lock is free"
		case ownerInvalid:
			// An owner file that cannot be read, or names another run, is
			// kept as the lockless case keeps it: the retention judges
			// only a directory without one (batch round 35, settings N73).
			return LeftoverKeep, LeftoverBasisOwner, "its runtime lock is free but its owner file cannot be read or names another run; remove it by hand once no run uses it"
		}
		changed, complete := change(path, info.ModTime())
		if !complete {
			return LeftoverKeep, LeftoverBasisRetention, "no owner recorded and its contents cannot all be inspected; remove it by hand once no run uses it"
		}
		if age := now.Sub(changed); age < time.Duration(min(retentionHours, maxRetentionHours))*time.Hour {
			return LeftoverKeep, LeftoverBasisRetention, "its runtime lock is free but no owner was published, and it changed within the retention"
		}
		return LeftoverCollect, LeftoverBasisRetention, "its runtime lock is free, no owner was published, and it has not changed within the retention"
	case runtimeLockUnknown:
		return LeftoverKeep, LeftoverBasisOwner, "its runtime lock cannot be checked; remove it by hand once no run uses it"
	}
	ownerPath := filepath.Join(path, runtimeOwnerFile)
	ownerInfo, err := os.Lstat(ownerPath)
	var raw []byte
	if err == nil {
		raw, err = ReadRegularFileBounded(ownerPath, ownerInfo, 64<<10)
	}
	if err == nil {
		var owner StartLockOwner
		if json.Unmarshal(raw, &owner) != nil {
			return LeftoverKeep, LeftoverBasisOwner, "its owner file cannot be read; remove it by hand once no run uses it"
		}
		if !ownerFitsEntry(owner, leftoverRunName(filepath.Base(path))) || !ownerBindsDir(owner, path) {
			return LeftoverKeep, LeftoverBasisOwner, "its owner file does not name this directory's run; remove it by hand once no run uses it"
		}
		liveness, detail := probeStartLockOwner(owner)
		switch liveness {
		case LockOwnerDead:
			return LeftoverCollect, LeftoverBasisOwner, "the run that created it is gone: " + detail
		case LockOwnerActive:
			return LeftoverKeep, LeftoverBasisOwner, "in use: " + detail
		default:
			// An owner from before the runtime lock whose liveness cannot
			// be proven here is kept: the retention would delete a quiet
			// live run (batch round 33, N5).
			return LeftoverKeep, LeftoverBasisOwner, "its owner cannot be checked, and it records no runtime lock; remove it by hand once no run uses it: " + detail
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return LeftoverKeep, LeftoverBasisOwner, "its owner file cannot be read: " + err.Error()
	}
	changed, complete := change(path, info.ModTime())
	if !complete {
		return LeftoverKeep, LeftoverBasisRetention, "no owner recorded and its contents cannot all be inspected; remove it by hand once no run uses it"
	}
	age := now.Sub(changed)
	// An hour count past what a duration holds would wrap negative and
	// collect a fresh directory: it is the longest retention instead
	// (batch round 30, N7).
	if retentionHours > maxRetentionHours {
		retentionHours = maxRetentionHours
	}
	limit := time.Duration(retentionHours) * time.Hour
	if age < limit {
		return LeftoverKeep, LeftoverBasisRetention, fmt.Sprintf("no owner recorded and changed %s ago, within the %dh retention (%s)", age.Round(time.Minute), retentionHours, cfg.SettingHousekeepingUnownedRetentionHours)
	}
	return LeftoverCollect, LeftoverBasisRetention, fmt.Sprintf("no owner recorded and unchanged for %s, past the %dh retention", age.Round(time.Hour), retentionHours)
}

// latestChange is the newest modification time in the whole tree under
// dir, links not followed: a run writes deep in its checkout, so a file
// edited at worktree/sub/file leaves dir and its direct entries unchanged.
// A tree that cannot be inspected in full reports ok false, and the entry is
// kept (batch round 32, N5).
func latestChange(dir string, latest time.Time) (time.Time, bool) {
	changed, _, ok := scanLeftoverTree(dir, latest)
	return changed, ok
}

// A manual scan uses one observation for size and age. Removal still
// rechecks the tree independently after moving it under the lock.
func scanLeftoverTree(dir string, latest time.Time) (time.Time, int64, bool) {
	var size int64
	complete := true
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			complete = false
			return fs.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			complete = false
			return fs.SkipAll
		}
		if info.Mode().IsRegular() {
			size += info.Size()
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	return latest, size, complete && err == nil
}

// treeBytes is the size of the regular files under dir, links not followed.
// TreeBytes is the size of the regular files under dir, links not
// followed.
func TreeBytes(dir string) int64 { return treeBytes(dir) }

func treeBytes(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

// RemoveLeftover removes one entry a scan decided to collect, after checking
// again that it is still a directory of the engine's form in the scanned
// directory, created by this user. Directories a run left without write
// permission are made writable inside the entry only; links are not followed.
// Identity is the device and inode of the directory the scan judged, or
// "" where the platform gives none.
func (l Leftover) Identity() string {
	if l.scanned == nil {
		return ""
	}
	return fileIdentity(l.scanned)
}

// FileIdentity is the device and inode of info, or "".
func FileIdentity(info fs.FileInfo) string { return fileIdentity(info) }

// LeftoverRemoval is how a caller follows one removal: Suffix names the
// aside the entry is moved to (twelve hex digits, random when empty), and
// Verified is called once the aside is proven the very tree the scan
// judged, before it is deleted; an error from it puts the entry back
// (batch round 38, reclaims W1 and W6: a recovery knows the exact aside and
// whether it was verified, so it needs no inode).
type LeftoverRemoval struct {
	Suffix string
	// Verified is told the aside's identity once it is proven the tree
	// the scan judged, before its deletion begins.
	Verified func(identity string) error
	// Owner and Removal name the project and the removal that reserve
	// the aside, in a reservation every collector of the directory reads
	// (batch round 39, reclaims Z6).
	Owner, Removal string
}

// reservationPrefix names, beside an aside, the reservation of the removal
// that moved it there: no leftover family starts with a dot.
const reservationPrefix = ".pose-reservation-"

// reserveAside records, exclusively, that owner's removal holds aside in
// dir.
func reserveAside(dir, aside, owner, removal string) error {
	f, err := os.OpenFile(filepath.Join(dir, reservationPrefix+aside), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(owner + "\n" + removal + "\n"))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// releaseAside drops aside's reservation.
func releaseAside(dir, aside string) {
	_ = os.Remove(filepath.Join(dir, reservationPrefix+aside))
}

// asideReserved says why aside in dir is held by another collection's
// removal, or "" when none holds it: a reservation whose removal's intent
// is gone from its project is stale. One that cannot be read holds.
func asideReserved(dir, aside string) string {
	path := filepath.Join(dir, reservationPrefix+aside)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		return "its removal's reservation cannot be read: " + err.Error()
	}
	raw, err := ReadRegularFileBounded(path, info, 8<<10)
	if err != nil || !ownedByCurrentUser(path, info) {
		return "its removal's reservation cannot be read"
	}
	owner, removal, _ := strings.Cut(strings.TrimSpace(string(raw)), "\n")
	if !filepath.IsAbs(owner) || !removalIDForm.MatchString(removal) {
		return "its removal's reservation cannot be read"
	}
	_, err = os.Lstat(InstancePath(owner, "housekeeping/removals/"+removal+".json"))
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	return "held by an interrupted removal of " + owner
}

var removalIDForm = regexp.MustCompile(`^[0-9a-f]{16}$`)

// SettleOutcome is what settling an interrupted collection did.
type SettleOutcome int

const (
	// SettleKept leaves the aside, and the intent, for later.
	SettleKept SettleOutcome = iota
	// SettlePutBack means the removal deleted nothing: the aside went
	// back, or was never made.
	SettlePutBack
	// SettleDeleted means this call deleted the aside.
	SettleDeleted
	// SettleEnded means a verified aside was gone already: the deletion
	// ended before the stop.
	SettleEnded
)

// ErrLeftoverReserved marks an entry a pending removal holds.
var ErrLeftoverReserved = errors.New("is held by an interrupted removal")

// CollectingName is the aside a removal of entry with suffix moves it to.
func CollectingName(entry, suffix string) string {
	return leftoverRunName(entry) + ".pose-collecting-" + suffix
}

// SettleInterruptedCollection settles a removal of path a collection was
// stopped in, by the aside it named, whether it recorded the aside
// verified, and the identity it verified. It acts only in dir, the trusted
// temporary directory, and only on that exact aside, checked again to be
// a directory of this user's: an unverified aside is put back, and a
// verified one deleted when destroy allows, only while it is still the
// object verified and no run holds its lock (batch round 38, reclaims W1,
// W5 and W6; round 39, Z1).
func SettleInterruptedCollection(dir, path, aside, identity string, verified, destroy bool) (SettleOutcome, error) {
	clean := filepath.Clean(dir)
	entry := filepath.Base(path)
	if filepath.Dir(path) != clean || leftoverFamilyOf(entry) == "" || filepath.Base(aside) != aside || !collectingSuffix.MatchString(aside) || leftoverRunName(aside) != leftoverRunName(entry) {
		return SettleKept, fmt.Errorf("%s names no removal in %s", path, clean)
	}
	unlock, err := holdCollectorLock(clean)
	if err != nil {
		return SettleKept, err
	}
	defer unlock()
	asidePath := filepath.Join(clean, aside)
	info, err := os.Lstat(asidePath)
	if errors.Is(err, fs.ErrNotExist) {
		releaseAside(clean, aside)
		// Unverified, nothing was deleted: the entry was never moved, or
		// was put back. Verified, the deletion ended.
		if verified {
			return SettleEnded, nil
		}
		return SettlePutBack, nil
	}
	if err != nil {
		return SettleKept, err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !ownedByCurrentUser(asidePath, info) {
		return SettleKept, fmt.Errorf("%s is not the directory its removal moved aside", asidePath)
	}
	if !verified {
		// Never proven the tree the scan judged: it goes back.
		if err := renameNoReplacePath(asidePath, path); err != nil {
			return SettleKept, fmt.Errorf("%s could not be put back from %s: %v", path, asidePath, err)
		}
		releaseAside(clean, aside)
		return SettlePutBack, nil
	}
	if !destroy {
		return SettleKept, nil
	}
	// Its protection is asked again: a run holding its lock keeps it.
	state, release := takeRuntimeLock(asidePath)
	switch state {
	case runtimeLockHeld:
		return SettleKept, fmt.Errorf("%s is in use: a run holds its runtime lock; it is left in place", asidePath)
	case runtimeLockUnknown:
		return SettleKept, fmt.Errorf("%s: its runtime lock cannot be checked; it is left in place", asidePath)
	}
	if release == nil {
		release = func() {}
	}
	// Only the object verified is deleted, checked once its lock was:
	// another directory put at the aside's name is not (batch round 39,
	// reclaims Z1).
	if identity == "" || pathIdentity(asidePath) != identity {
		release()
		return SettleKept, fmt.Errorf("%s is not the directory its removal verified; it is left in place", asidePath)
	}
	// Its protections are asked again under the lock: a run that marked
	// its end unconfirmed since keeps it (batch round 40, reclaims N3).
	if _, err := os.Lstat(filepath.Join(asidePath, TerminationUnconfirmedFile)); !errors.Is(err, fs.ErrNotExist) {
		release()
		return SettleKept, fmt.Errorf("%s holds a run that could not confirm its processes ended, or cannot be checked; it is left in place", asidePath)
	}
	// The lock is held through the deletion of everything but itself
	// (batch round 40, reclaims N3).
	if err := removeAsideHolding(asidePath, info, release); err != nil {
		return SettleKept, err
	}
	releaseAside(clean, aside)
	return SettleDeleted, nil
}

// removeAside deletes an aside, making the directories a run left without
// write permission writable inside it only.
func removeAside(aside string) error {
	if err := os.RemoveAll(aside); err == nil {
		return nil
	}
	root, err := os.OpenRoot(aside)
	if err != nil {
		return err
	}
	_ = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = root.Chmod(rel, 0o700)
		}
		return nil
	})
	_ = root.Close()
	return os.RemoveAll(aside)
}

// removeAsideHolding deletes aside while release still holds its runtime
// lock: every entry but the lock goes first, so a run that takes the lock
// once it is released finds nothing of the tree to lose; then the lock is
// released and the directory goes with it.
func removeAsideHolding(aside string, want os.FileInfo, release func()) error {
	released := false
	done := func() {
		if !released {
			released = true
			release()
		}
	}
	defer done()
	// Every change goes through one handle on the verified directory: an
	// aside replaced by a link after its check is never followed, by name,
	// out of TMPDIR (batch round 41, reclaims N2).
	if beforeAsideOpen != nil {
		beforeAsideOpen(aside)
	}
	info, err := os.Lstat(aside)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || (want != nil && !os.SameFile(want, info)) {
		return fmt.Errorf("%s is not the directory its removal verified; it is left in place", aside)
	}
	root, err := os.OpenRoot(aside)
	if err != nil {
		return err
	}
	defer root.Close()
	if opened, err := root.Stat("."); err != nil || !os.SameFile(opened, info) {
		return fmt.Errorf("%s is not the directory its removal verified; it is left in place", aside)
	}
	if afterAsideOpen != nil {
		afterAsideOpen(aside)
	}
	_ = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = root.Chmod(rel, 0o700)
		}
		return nil
	})
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := dir.ReadDir(-1)
	_ = dir.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == runtimeLockFile {
			continue
		}
		if err := root.RemoveAll(e.Name()); err != nil {
			return err
		}
	}
	// The lock is retired while it is still held, where the platform lets
	// an open file go; a run that comes after it finds no lock of this
	// tree to take (batch round 41, reclaims N3).
	if afterAsideEmptied != nil {
		afterAsideEmptied(aside)
	}
	lockErr := root.Remove(runtimeLockFile)
	done()
	if lockErr != nil && !errors.Is(lockErr, fs.ErrNotExist) {
		if err := root.Remove(runtimeLockFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if afterAsideReleased != nil {
		afterAsideReleased(aside)
	}
	// The directory itself goes only empty: whatever a new holder put in
	// it once the lock was released stays (batch round 41, reclaims N3).
	// Only the directory verified goes, and only as a directory: a file put
	// at its name once it was renamed away is never unlinked (batch round
	// 42, reclaims L4).
	if now, err := os.Lstat(aside); err != nil || !now.IsDir() || !os.SameFile(now, want) {
		return fmt.Errorf("%s was emptied, but its name no longer holds the directory emptied; what is there is left in place", aside)
	}
	if err := syscall.Rmdir(aside); err != nil {
		return fmt.Errorf("%s was emptied, but something was put in it once its lock was released; it is left in place: %v", aside, err)
	}
	return nil
}

// beforeAsideOpen runs, in tests, between an aside's verification and the
// opening of its handle; afterAsideOpen once it is open; afterAsideReleased once its lock is released,
// before the directory goes.
var beforeAsideOpen, afterAsideOpen, afterAsideReleased func(aside string)

// afterAsideEmptied runs, in tests, once an aside holds only its lock and
// before the lock is released.
var afterAsideEmptied func(aside string)

func RemoveLeftover(scanDir string, entry Leftover) error {
	return RemoveLeftoverFollowed(scanDir, entry, LeftoverRemoval{})
}

// RemoveLeftoverFollowed is RemoveLeftover followed by how.
func RemoveLeftoverFollowed(scanDir string, entry Leftover, how LeftoverRemoval) error {
	return removeScannedLeftover(scanDir, entry, how, nil)
}

func removeScannedLeftover(scanDir string, entry Leftover, how LeftoverRemoval, round *MaintenanceRound) error {
	if entry.Decision != LeftoverCollect {
		return fmt.Errorf("%s is kept: %s", entry.Path, entry.Reason)
	}
	if filepath.Dir(entry.Path) != filepath.Clean(scanDir) || leftoverFamilyOf(filepath.Base(entry.Path)) == "" {
		return fmt.Errorf("%s is not an engine leftover in %s", entry.Path, scanDir)
	}
	if entry.scanned == nil {
		return fmt.Errorf("%s was not judged by a scan; it is left in place", entry.Path)
	}
	// The entry is first moved aside under a name no run creates, then
	// checked to be the very object the scan judged: a second collector
	// that removed it, and a resume that created a new directory at the
	// name since, leave the new one in place (batch round 32, N1).
	// The object at the name is checked before anything moves: a live
	// replacement is never renamed (batch round 33, N1). A run's lock is
	// taken and held through the move, so a run of the entry cannot be
	// live meanwhile.
	// Collectors of one directory are serialized from this check through
	// the put back: a second collector re-reads the name only after the
	// first moved the entry, so it never renames a replacement a resume
	// created meanwhile (batch round 34, reclaims C2).
	wait := 30 * time.Second
	if round != nil {
		wait = min(wait, max(0, round.deadline.Sub(engineEffects().Now())))
	}
	unlockCollectors, err := holdCollectorLockFor(scanDir, wait)
	if err != nil {
		return fmt.Errorf("%s: the collectors' lock cannot be taken: %v; it is left in place", entry.Path, err)
	}
	defer unlockCollectors()
	current, err := os.Lstat(entry.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s %w", entry.Path, ErrLeftoverGone)
	}
	if err != nil || !current.IsDir() || current.Mode()&fs.ModeSymlink != 0 || !os.SameFile(entry.scanned, current) || !current.ModTime().Equal(entry.scanned.ModTime()) {
		return fmt.Errorf("%s changed since the scan; it is left in place", entry.Path)
	}
	state, unlock := takeRuntimeLock(entry.Path)
	switch state {
	case runtimeLockHeld:
		return fmt.Errorf("%s is in use: its run holds the runtime lock; it is left in place", entry.Path)
	case runtimeLockUnknown:
		return fmt.Errorf("%s: its runtime lock cannot be checked; it is left in place", entry.Path)
	}
	released := false
	release := func() {
		if unlock != nil && !released {
			unlock()
			released = true
		}
	}
	defer release()
	// A scan is not a lease. A resume may have claimed the session in
	// its project without changing any file in the runtime tree.
	if leftoverFamilyOf(filepath.Base(entry.Path)) == "review-runtime" && pendingRuntimeContinuation(entry.Path) {
		return errors.New("review continuation pending or unverified")
	}
	suffix := how.Suffix
	if suffix == "" {
		var b [6]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		suffix = hex.EncodeToString(b[:])
	}
	aside := filepath.Join(filepath.Dir(entry.Path), CollectingName(filepath.Base(entry.Path), suffix))
	if !collectingSuffix.MatchString(aside) {
		return fmt.Errorf("%s: %q names no aside; it is left in place", entry.Path, suffix)
	}
	// The aside is reserved where every collector of the directory reads
	// it, before it exists: another project's collection never takes it
	// under a removal of its own (batch round 39, reclaims Z6).
	scanned := filepath.Dir(entry.Path)
	if how.Owner != "" {
		if err := reserveAside(scanned, filepath.Base(aside), how.Owner, how.Removal); err != nil {
			return fmt.Errorf("%s: its aside cannot be reserved: %v; it is left in place", entry.Path, err)
		}
	}
	unreserve := func() {
		if how.Owner != "" {
			releaseAside(scanned, filepath.Base(aside))
		}
	}
	if err := os.Rename(entry.Path, aside); err != nil {
		unreserve()
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s %w", entry.Path, ErrLeftoverGone)
		}
		return err
	}
	putBack := func(why string) error {
		release()
		// A directory created at the name since is never replaced.
		if rerr := renameNoReplacePath(aside, entry.Path); rerr != nil {
			return fmt.Errorf("%s %s and could not be put back from %s: %v", entry.Path, why, aside, rerr)
		}
		unreserve()
		return fmt.Errorf("%s %s; it is left in place", entry.Path, why)
	}
	info, err := os.Lstat(aside)
	if err != nil || !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !os.SameFile(entry.scanned, info) || !info.ModTime().Equal(entry.scanned.ModTime()) || !ownedByCurrentUser(aside, info) {
		return putBack("changed since the scan")
	}
	// Excluded from new writes by its name, the tree is judged again: a
	// write deep in it after the scan, which leaves the entry's own time
	// unchanged, keeps it (batch round 33, N6).
	if round != nil {
		// Replay only the census already admitted for this item. The initial
		// reservation has charged its bytes, so do not charge them twice.
		check := MaintenanceRound{deadline: round.deadline, treeLimit: entry.scannedEntries, remaining: entry.Bytes}
		changed, size, complete := check.inspectTree(aside, info)
		if !complete || changed.After(entry.scannedChange) || size != entry.Bytes || check.inspected != entry.scannedEntries {
			round.report.Partial = check.report.Partial
			if round.report.Partial == "" {
				round.report.Partial = "inspection"
			}
			return putBack("could not confirm its scanned contents")
		}
	} else if changed, complete := latestChange(aside, info.ModTime()); !complete || changed.After(entry.scannedChange) {
		return putBack("was written to since the scan")
	}
	if how.Verified != nil {
		identity := pathIdentity(aside)
		if identity == "" {
			return putBack("has no identity a recovery could bind,")
		}
		if err := how.Verified(identity); err != nil {
			return putBack(fmt.Sprintf("could not record its removal: %v,", err))
		}
	}
	// The collectors' lock is held through the deletion: the aside is
	// itself a name a scan lists, and a second collector moving it before
	// this removal ends would count, and journal, the same bytes (batch
	// round 35, reclaims J3). The run's lock is too, for everything but
	// itself (batch round 40, reclaims N3).
	if err := removeAsideHolding(aside, info, release); err != nil {
		return err
	}
	unreserve()
	return nil
}

// HousekeepingAutoCleanupMode is what root's settings say the batch flow
// collects on its own, or proven, the default, with the reason the setting
// could not be read.
func HousekeepingAutoCleanupMode(root string) (string, error) {
	settings, err := SettingsReader(Store{Root: root}).Load()
	if err != nil {
		return cfg.AutoCleanupProven, fmt.Errorf("the settings cannot be read: %w", err)
	}
	value, err := settings.Resolve(cfg.SettingHousekeepingAutoCleanup)
	if err != nil {
		return cfg.AutoCleanupProven, err
	}
	switch value.Value {
	case cfg.AutoCleanupProven, cfg.AutoCleanupRetention, cfg.AutoCleanupOff:
		return value.Value, nil
	}
	return cfg.AutoCleanupProven, fmt.Errorf("%s is %q, not proven, retention or off", cfg.SettingHousekeepingAutoCleanup, value.Value)
}

// AutoCleanup is what one collection inside the flow did.
type AutoCleanup struct {
	Mode    string     `json:"mode"`
	Dir     string     `json:"dir,omitempty"`
	Removed []Leftover `json:"removed"`
	Freed   int64      `json:"freed_bytes"`
	// Unproven counts the directories pose cleanup would collect by the
	// retention that the proven mode leaves in place.
	Unproven int      `json:"unproven,omitempty"`
	Failed   []string `json:"failed,omitempty"`
	// Problems are the entries the scan could not judge and kept, as
	// pose cleanup reports them (batch round 32, N15).
	Problems []string `json:"problems,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// AutoCollectLeftovers collects the engine's leftovers in dir (TMPDIR when
// empty) as housekeeping.auto_cleanup of root allows: with proven, only the
// directories whose recorded owner is gone; with retention, also those
// without an owner past the retention; with off, nothing. A live run's
// directory is never collected. Failures are reported, never returned: the
// collection never fails the command it runs in.
// Each removal is handed to onRemoved, when given, before the next starts:
// an interruption keeps every earlier removal's record (batch round 34,
// reclaims C21).
func AutoCollectLeftovers(root, dir string, now time.Time, onRemoved ...func(Leftover)) AutoCleanup {
	return AutoCollectLeftoversWith(root, dir, now, func(Leftover) (LeftoverRemoval, func(bool), error) {
		return LeftoverRemoval{}, func(bool) {}, nil
	}, onRemoved...)
}

// AutoCollectLeftoversWith is AutoCollectLeftovers with before called ahead
// of each removal: an entry before refuses is left in place, and the
// function before returns is told whether the removal happened (batch
// round 35, reclaims J9: a removal's intent is persisted before it runs).
func AutoCollectLeftoversWith(root, dir string, now time.Time, before func(Leftover) (LeftoverRemoval, func(removed bool), error), onRemoved ...func(Leftover)) AutoCleanup {
	return CollectMaintenance(nil, root, dir, now, before, onRemoved...)
}

func CollectMaintenance(round *MaintenanceRound, root, dir string, now time.Time, before func(Leftover) (LeftoverRemoval, func(removed bool), error), onRemoved ...func(Leftover)) AutoCleanup {
	mode, err := HousekeepingAutoCleanupMode(root)
	result := AutoCleanup{Mode: mode, Removed: []Leftover{}}
	if err != nil {
		result.Note = err.Error()
		return result
	}
	if mode == cfg.AutoCleanupOff {
		return result
	}
	retention, err := HousekeepingRetentionHours(root)
	if err != nil {
		result.Note = err.Error()
		return result
	}
	scan, err := round.scanWithin(func(r *MaintenanceRound) (LeftoverScan, error) {
		return scanMaintenance(root, dir, retention, now, r)
	})
	result.Dir = scan.Dir
	result.Problems = scan.Problems
	if err != nil {
		result.Failed = append(result.Failed, fmt.Sprintf("%s cannot be read: %v", scan.Dir, err))
		return result
	}
	for _, e := range scan.Entries {
		if e.Decision != LeftoverCollect {
			continue
		}
		if mode == cfg.AutoCleanupProven && e.Basis != LeftoverBasisOwner {
			result.Unproven++
			continue
		}
		if !round.Reserve(e.Bytes) {
			continue
		}
		how, after, err := before(e)
		if errors.Is(err, ErrLeftoverReserved) {
			// Its own removal's recovery settles it (batch round 38,
			// reclaims W7).
			continue
		}
		if err != nil {
			result.Failed = append(result.Failed, fmt.Sprintf("%s is left in place: %v", e.Path, err))
			continue
		}
		var free uint64
		var measured bool
		if round != nil {
			free, measured = FreeBytes(scan.Dir)
			if !round.Reserve(0) {
				after(false)
				break
			}
		}
		if err := removeScannedLeftover(scan.Dir, e, how, round); err != nil {
			after(false)
			if !errors.Is(err, ErrLeftoverGone) {
				result.Failed = append(result.Failed, err.Error())
			}
			continue
		}
		if round != nil {
			available, ok := FreeBytes(scan.Dir)
			round.recordSpace(free, available, measured && ok)
			round.recordReleased(e)
		}
		result.Removed = append(result.Removed, e)
		result.Freed += e.Bytes
		for _, record := range onRemoved {
			record(e)
		}
		after(true)
	}
	if err := round.compactWorkLedger(root); err != nil {
		result.Problems = append(result.Problems, "work reservation maintenance unavailable")
	}
	return result
}

// insideUserProfile reports whether dir is home or below it: where the
// platform cannot name an entry's owner, only a temporary directory in the
// user's own profile is the user's (batch round 32, N8).
// resolvedInsideProfile reports whether path, its links and junctions
// resolved, stays in home resolved the same way.
func resolvedInsideProfile(path, home string) bool {
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		return false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	return insideUserProfile(filepath.Dir(realPath), realHome) && filepath.Base(realPath) == filepath.Base(path)
}

func insideUserProfile(dir, home string) bool {
	if home == "" || !filepath.IsAbs(dir) || !filepath.IsAbs(home) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(home), filepath.Clean(dir))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}

// collectorLockFile serializes one account's collectors of one directory.
// It is per account: in a shared TMPDIR the first user's lock, mode 0600,
// would refuse every other account, whose own entries it never guards,
// since an account removes only what it owns (batch round 35, reclaims J1).
var collectorLockFile = ".pose-collectors-" + collectorAccount() + ".lock"

// collectorAccount names this account in the collectors' lock.
func collectorAccount() string {
	if uid := os.Getuid(); uid >= 0 {
		return strconv.Itoa(uid)
	}
	if u := os.Getenv("USERNAME"); u != "" {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return '_'
		}, u)
	}
	return "user"
}

// holdCollectorLock takes dir's collectors' lock, waiting for another
// collector's move and put back to end.
func holdCollectorLock(dir string) (func(), error) {
	return holdCollectorLockFor(dir, 30*time.Second)
}

func holdCollectorLockFor(dir string, wait time.Duration) (func(), error) {
	path := filepath.Join(dir, collectorLockFile)
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	release, err := lockSpecTransferFile(f)
	for deadline := engineEffects().Now().Add(wait); err != nil && lockContended(err) && engineEffects().Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
		release, err = lockSpecTransferFile(f)
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, errFileLockUnsupported) {
			return func() {}, nil
		}
		return nil, err
	}
	var once sync.Once
	return func() { once.Do(func() { release(); _ = f.Close() }) }, nil
}

// renameIfAbsent renames from to to after checking to is absent.
// RenameNoReplace renames from to to only when to is absent.
func RenameNoReplace(from, to string) error { return renameNoReplacePath(from, to) }

func renameIfAbsent(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return &fs.PathError{Op: "rename", Path: to, Err: fs.ErrExist}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(from, to)
}
