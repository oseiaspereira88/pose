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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SettingHousekeepingUnownedRetentionHours is how long a leftover without an
// owner file stays before it is collected (spec
// pose-reclaims-its-own-leftovers R5).
const SettingHousekeepingUnownedRetentionHours = "housekeeping.unowned_retention_hours"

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
	{"review-runtime", reviewRuntimeNameRE},
	{"task-runtime", regexp.MustCompile(`^pose-task-run-[0-9]{1,20}$`)},
	{"index-scratch", regexp.MustCompile(`^pose-index-[0-9]{1,20}$`)},
	{"extension-catalog-scratch", regexp.MustCompile(`^pose-extension-catalog-[0-9]{1,20}$`)},
	{"publish-scratch", regexp.MustCompile(`^pose-publish-[0-9]{1,20}$`)},
}

// Leftover is one directory the engine left under TMPDIR, with what
// housekeeping decides about it.
type Leftover struct {
	Family   string `json:"family"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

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
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !ownedByCurrentUser(info) {
			continue // not something this engine, as this user, created
		}
		entry := Leftover{Family: family, Path: path}
		entry.Decision, entry.Reason = leftoverDecision(path, info, retentionHours, now)
		entry.Bytes = treeBytes(path)
		scan.Entries = append(scan.Entries, entry)
	}
	sort.Slice(scan.Entries, func(i, j int) bool { return scan.Entries[i].Path < scan.Entries[j].Path })
	return scan, nil
}

func leftoverFamilyOf(name string) string {
	for _, f := range leftoverFamilies {
		if f.Form.MatchString(name) {
			return f.Name
		}
	}
	return ""
}

// leftoverDecision judges one directory: by its owner when it names one,
// otherwise by how long it has gone unchanged.
func leftoverDecision(path string, info fs.FileInfo, retentionHours int, now time.Time) (string, string) {
	ownerPath := filepath.Join(path, runtimeOwnerFile)
	ownerInfo, err := os.Lstat(ownerPath)
	var raw []byte
	if err == nil {
		raw, err = ReadRegularFileBounded(ownerPath, ownerInfo, 64<<10)
	}
	if err == nil {
		var owner StartLockOwner
		if json.Unmarshal(raw, &owner) != nil {
			return LeftoverKeep, "its owner file cannot be read; remove it by hand once no run uses it"
		}
		liveness, detail := probeStartLockOwner(owner)
		switch liveness {
		case LockOwnerDead:
			return LeftoverCollect, "the run that created it is gone: " + detail
		case LockOwnerActive:
			return LeftoverKeep, "in use: " + detail
		default:
			return LeftoverKeep, "its owner cannot be checked: " + detail
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return LeftoverKeep, "its owner file cannot be read: " + err.Error()
	}
	changed := latestChange(path, info.ModTime())
	age := now.Sub(changed)
	limit := time.Duration(retentionHours) * time.Hour
	if age < limit {
		return LeftoverKeep, fmt.Sprintf("no owner recorded and changed %s ago, within the %dh retention (%s)", age.Round(time.Minute), retentionHours, SettingHousekeepingUnownedRetentionHours)
	}
	return LeftoverCollect, fmt.Sprintf("no owner recorded and unchanged for %s, past the %dh retention", age.Round(time.Hour), retentionHours)
}

// latestChange is the newest modification time among dir and its direct
// entries: a run writes into its directory, rarely into the directory entry
// itself.
func latestChange(dir string, latest time.Time) time.Time {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return latest
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest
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
	info, err := os.Lstat(entry.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 || !ownedByCurrentUser(info) {
		return fmt.Errorf("%s changed since the scan; it is left in place", entry.Path)
	}
	if err := os.RemoveAll(entry.Path); err == nil {
		return nil
	}
	root, err := os.OpenRoot(entry.Path)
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
	return os.RemoveAll(entry.Path)
}
