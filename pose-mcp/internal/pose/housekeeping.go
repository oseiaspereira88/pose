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
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SettingHousekeepingUnownedRetentionHours is how long a leftover without an
// owner file stays before it is collected (spec
// pose-reclaims-its-own-leftovers R5).
const SettingHousekeepingUnownedRetentionHours = "housekeeping.unowned_retention_hours"

// SettingHousekeepingAutoCleanup says what the batch flow collects on its
// own when a batch ends (spec pose-reclaims-its-own-leftovers R3, ADR
// 2026-12-12-engine-reclaims-leftovers-within-the-flow).
const SettingHousekeepingAutoCleanup = "housekeeping.auto_cleanup"

// Values of housekeeping.auto_cleanup.
const (
	// AutoCleanupProven collects only the directories whose recorded owner
	// is proven gone.
	AutoCleanupProven = "proven"
	// AutoCleanupRetention also collects the directories without an owner
	// past housekeeping.unowned_retention_hours, as pose cleanup does.
	AutoCleanupRetention = "retention"
	// AutoCleanupOff collects nothing; pose cleanup still does.
	AutoCleanupOff = "off"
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
// ownerLivenessProvable says whether this platform can prove a recorded
// owner gone; elsewhere the retention judges a directory with an owner too.
var ownerLivenessProvable = runtime.GOOS == "linux"

// The operations a runtime owner records, one per runtime family.
const (
	runtimeOwnerReviewOperation = "delegated review run"
	runtimeOwnerTaskOperation   = "delegated task run"
)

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
	}
	return false
}

func writeRuntimeOwner(dir, root, operation string) error {
	owner := currentStartLockOwner(root, "runtime:"+filepath.Base(dir), operation)
	raw, err := json.Marshal(owner)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, runtimeOwnerFile), append(raw, '\n'), 0o600)
}

// HousekeepingRetentionHours is the retention the settings of root give, or
// the default with the reason it could not be read.
func HousekeepingRetentionHours(root string) (int, error) {
	const fallback = 72
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return fallback, fmt.Errorf("the settings cannot be read: %w", err)
	}
	value, err := settings.Resolve(SettingHousekeepingUnownedRetentionHours)
	if err != nil {
		return fallback, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(value.Value))
	if err != nil || n < 1 {
		return fallback, fmt.Errorf("%s is %q, not a positive integer", SettingHousekeepingUnownedRetentionHours, value.Value)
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
	if dir == "" {
		dir = os.TempDir()
	}
	scan := LeftoverScan{Dir: dir, RetentionHours: retentionHours, Entries: []Leftover{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return scan, err
	}
	for _, e := range entries {
		family := leftoverFamilyOf(e.Name())
		if family == "" {
			continue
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
		entry.Decision, entry.Basis, entry.Reason = leftoverDecision(path, info, retentionHours, now)
		entry.Bytes = treeBytes(path)
		scan.Entries = append(scan.Entries, entry)
	}
	sort.Slice(scan.Entries, func(i, j int) bool { return scan.Entries[i].Path < scan.Entries[j].Path })
	return scan, nil
}

// LeftoverFamilyOf is the family of an entry name the engine creates under
// TMPDIR, or "" for any other name.
func LeftoverFamilyOf(name string) string { return leftoverFamilyOf(name) }

func leftoverFamilyOf(name string) string {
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

// leftoverDecision judges one directory: by its owner when it names one,
// otherwise by how long it has gone unchanged.
func leftoverDecision(path string, info fs.FileInfo, retentionHours int, now time.Time) (decision, basis, reason string) {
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
		if !ownerFitsEntry(owner, filepath.Base(path)) {
			return LeftoverKeep, LeftoverBasisOwner, "its owner file does not name this directory's run; remove it by hand once no run uses it"
		}
		liveness, detail := probeStartLockOwner(owner)
		switch liveness {
		case LockOwnerDead:
			return LeftoverCollect, LeftoverBasisOwner, "the run that created it is gone: " + detail
		case LockOwnerActive:
			return LeftoverKeep, LeftoverBasisOwner, "in use: " + detail
		default:
			// Where no platform proof of an exit exists, a recorded owner
			// would keep its directory forever: the retention judges it,
			// as it judges one without an owner (batch round 32, N9).
			if ownerLivenessProvable {
				return LeftoverKeep, LeftoverBasisOwner, "its owner cannot be checked: " + detail
			}
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return LeftoverKeep, LeftoverBasisOwner, "its owner file cannot be read: " + err.Error()
	}
	changed, complete := latestChange(path, info.ModTime())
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
		return LeftoverKeep, LeftoverBasisRetention, fmt.Sprintf("no owner recorded and changed %s ago, within the %dh retention (%s)", age.Round(time.Minute), retentionHours, SettingHousekeepingUnownedRetentionHours)
	}
	return LeftoverCollect, LeftoverBasisRetention, fmt.Sprintf("no owner recorded and unchanged for %s, past the %dh retention", age.Round(time.Hour), retentionHours)
}

// latestChange is the newest modification time in the whole tree under
// dir, links not followed: a run writes deep in its checkout, so a file
// edited at worktree/sub/file leaves dir and its direct entries unchanged.
// A tree that cannot be inspected in full reports ok false, and the entry is
// kept (batch round 32, N5).
func latestChange(dir string, latest time.Time) (time.Time, bool) {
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
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	return latest, complete && err == nil
}

// treeBytes is the size of the regular files under dir, links not followed.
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
func RemoveLeftover(scanDir string, entry Leftover) error {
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
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	aside := entry.Path + ".pose-collecting-" + hex.EncodeToString(suffix[:])
	if err := os.Rename(entry.Path, aside); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s %w", entry.Path, ErrLeftoverGone)
		}
		return err
	}
	info, err := os.Lstat(aside)
	if err != nil || !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !os.SameFile(entry.scanned, info) || !info.ModTime().Equal(entry.scanned.ModTime()) || !ownedByCurrentUser(entry.Path, info) {
		if rerr := os.Rename(aside, entry.Path); rerr != nil {
			return fmt.Errorf("%s changed since the scan and could not be put back from %s: %v", entry.Path, aside, rerr)
		}
		return fmt.Errorf("%s changed since the scan; it is left in place", entry.Path)
	}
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

// HousekeepingAutoCleanupMode is what root's settings say the batch flow
// collects on its own, or proven, the default, with the reason the setting
// could not be read.
func HousekeepingAutoCleanupMode(root string) (string, error) {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return AutoCleanupProven, fmt.Errorf("the settings cannot be read: %w", err)
	}
	value, err := settings.Resolve(SettingHousekeepingAutoCleanup)
	if err != nil {
		return AutoCleanupProven, err
	}
	switch value.Value {
	case AutoCleanupProven, AutoCleanupRetention, AutoCleanupOff:
		return value.Value, nil
	}
	return AutoCleanupProven, fmt.Errorf("%s is %q, not proven, retention or off", SettingHousekeepingAutoCleanup, value.Value)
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
func AutoCollectLeftovers(root, dir string, now time.Time) AutoCleanup {
	mode, err := HousekeepingAutoCleanupMode(root)
	result := AutoCleanup{Mode: mode, Removed: []Leftover{}}
	notes := []string{}
	if err != nil {
		notes = append(notes, fmt.Sprintf("the mode is the default %s: %v", mode, err))
	}
	if mode == AutoCleanupOff {
		result.Note = strings.Join(notes, "; ")
		return result
	}
	retention, err := HousekeepingRetentionHours(root)
	if err != nil {
		notes = append(notes, fmt.Sprintf("the retention is the default %dh: %v", retention, err))
	}
	result.Note = strings.Join(notes, "; ")
	scan, err := ScanLeftovers(dir, retention, now)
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
		if mode == AutoCleanupProven && e.Basis != LeftoverBasisOwner {
			result.Unproven++
			continue
		}
		if err := RemoveLeftover(scan.Dir, e); err != nil {
			if !errors.Is(err, ErrLeftoverGone) {
				result.Failed = append(result.Failed, err.Error())
			}
			continue
		}
		result.Removed = append(result.Removed, e)
		result.Freed += e.Bytes
	}
	return result
}

// insideUserProfile reports whether dir is home or below it: where the
// platform cannot name an entry's owner, only a temporary directory in the
// user's own profile is the user's (batch round 32, N8).
func insideUserProfile(dir, home string) bool {
	if home == "" || !filepath.IsAbs(dir) || !filepath.IsAbs(home) {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(home), filepath.Clean(dir))
	return err == nil && (rel == "." || filepath.IsLocal(rel))
}
