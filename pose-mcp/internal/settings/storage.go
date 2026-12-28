package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Disk binds layout resolution and the shared instance primitives. Read and
// Publish must use the supplied directory handle. Publish compares the prior
// bytes and presence at commit time and returns Conflict on a lost race.
type Disk struct {
	Root      string
	PolicyDir func() string
	OpenDir   func(root, rel string, create bool) (*os.Root, error)
	Read      func(*os.Root, string, int64) ([]byte, fs.FileInfo, bool, error)
	Lock      func(root, name string) (func(), error)
	Publish   func(dir *os.Root, name string, data []byte, mode fs.FileMode, prior []byte, exists bool) error
	Conflict  error
}

const MaxBytes = 1 << 20

// View is an operation's virtual filesystem. Capture is set only for a
// snapshot backed by native files, so its bytes come from the held handle.
type View struct {
	Validate func() error
	Lstat    func(string) (fs.FileInfo, error)
	Open     func(string) (fs.File, error)
	Capture  func(string, []byte, fs.FileInfo) error
}

// ReadRaw treats only confirmed absence as a missing document.
func (d Disk) ReadRaw(view *View) ([]byte, bool, error) {
	if view == nil {
		raw, exists, err := d.readConfined()
		return raw.bytes, exists, err
	}
	if err := view.Validate(); err != nil {
		if _, statErr := view.Lstat(filepath.Join(d.Root, d.PolicyDir())); errors.Is(statErr, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	path := filepath.Join(d.Root, d.PolicyDir(), SettingsPolicyFile)
	// Through a governance read view over the disk, the value is read once,
	// through the confined descriptor, and those bytes are the view's
	// capture: the capture is of the checked object (batch round 24, N1).
	if view.Capture != nil {
		raw, exists, err := d.readConfined()
		if err != nil || !exists {
			if !exists && err == nil {
				// The absence is observed through the view, as before; an
				// observation that fails for any other reason is an error,
				// never default settings (batch round 26,
				// Round7-settings-error).
				if _, lerr := view.Lstat(path); lerr == nil {
					return nil, false, fmt.Errorf("pose: %s changed while it was read", SettingsPolicyFile)
				} else if !errors.Is(lerr, fs.ErrNotExist) {
					return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, lerr)
				}
			}
			return nil, false, err
		}
		if err := view.Capture(path, raw.bytes, raw.info); err != nil {
			return nil, false, err
		}
		return raw.bytes, true, nil
	}
	info, err := view.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBytes {
		return nil, false, fmt.Errorf("pose: %s is not a regular file of at most %d bytes", SettingsPolicyFile, MaxBytes)
	}
	// The limit holds while reading, not only at the preflight: a file that
	// grows after it is never read past the bound (batch review round 6,
	// settings-read-preflight-is-not-an-opening-bound).
	f, err := view.Open(path)
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	f.Close()
	if err != nil {
		return nil, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	if len(raw) > MaxBytes {
		return nil, false, fmt.Errorf("pose: %s exceeds %d bytes", SettingsPolicyFile, MaxBytes)
	}
	return raw, true, nil
}

type confinedRead struct {
	bytes []byte
	info  fs.FileInfo
}

// readConfined reads the settings through the policy directory
// opened from the project root without following a link.
func (d Disk) readConfined() (confinedRead, bool, error) {
	dir, err := d.OpenDir(d.Root, d.PolicyDir(), false)
	if errors.Is(err, fs.ErrNotExist) {
		return confinedRead{}, false, nil
	}
	if err != nil {
		return confinedRead{}, false, fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	defer dir.Close()
	raw, info, exists, err := d.Read(dir, SettingsPolicyFile, MaxBytes)
	if !exists {
		return confinedRead{}, false, nil
	}
	if err != nil {
		return confinedRead{}, false, fmt.Errorf("pose: read %s: %w", SettingsPolicyFile, err)
	}
	return confinedRead{bytes: raw, info: info}, true, nil
}

// Update changes the settings file by change, publishing only
// over the bytes it read and reading again when another writer got there
// first, so concurrent changes of different keys both stand (batch review
// settings-lost-update).
func (d Disk) Update(change func(ProjectSettings) ProjectSettings) error {
	// The policy directory's existing ancestors are checked before anything
	// is created (batch review round 6, settings-mkdir-before-confinement).
	if err := ancestorsInsideProject(d.Root, d.PolicyDir()); err != nil {
		return fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
	}
	// One writer at a time: the read, the change and the publication happen
	// under the settings lock (settings-update-has-no-writer-lock).
	release, err := d.Lock(d.Root, "settings.lock")
	if err != nil {
		return err
	}
	defer release()
	for attempt := 0; attempt < 8; attempt++ {
		raw, exists, err := d.ReadRaw(nil)
		if err != nil {
			return err
		}
		settings := ProjectSettings{SchemaVersion: 1}
		if exists {
			if settings, err = Decode(raw); err != nil {
				return err
			}
		}
		next := change(settings)
		if next.SchemaVersion == 0 {
			next.SchemaVersion = 1
		}
		data, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return err
		}
		// What is published can be read back (settings-publisher-can-exceed-reader-limit).
		if len(data)+1 > MaxBytes {
			return fmt.Errorf("pose: %s would exceed %d bytes", SettingsPolicyFile, MaxBytes)
		}
		// The publication goes through the directory handle that was
		// checked: the bytes it replaces are read again through it, and the
		// staging file and the rename stay in that directory whatever its
		// path names by then (batch round 28, IO9SettingsPublication).
		dir, err := d.OpenDir(d.Root, d.PolicyDir(), true)
		if err != nil {
			return fmt.Errorf("pose: the settings directory is not inside the project: %w", err)
		}
		name := SettingsPolicyFile
		current, currentInfo, present, rerr := d.Read(dir, name, MaxBytes)
		if rerr != nil {
			dir.Close()
			return rerr
		}
		if present != exists || !bytes.Equal(current, raw) {
			dir.Close()
			continue
		}
		// A replacement keeps the file's own permissions, taken from the
		// descriptor the bytes were read through, not from a later look at
		// the name: a restrictive settings file is not widened (batch round
		// 14, N511; batch round 30, IO11Mode).
		mode := os.FileMode(0o644)
		if present && currentInfo != nil {
			mode = currentInfo.Mode().Perm()
		}
		// Published only over the bytes read: an edit made while the new
		// bytes were staged is read again, never overwritten (batch round
		// 30, IO11Conflict).
		err = d.Publish(dir, name, append(data, '\n'), mode, raw, exists)
		dir.Close()
		if err != nil && errors.Is(err, d.Conflict) {
			continue
		}
		return err
	}
	return fmt.Errorf("pose: %s kept changing while it was updated; try again", SettingsPolicyFile)
}

// ancestorsInsideProject refuses rel when one of its existing components,
// from the project root down, is a link or not a directory: nothing is
// created through it.
func ancestorsInsideProject(root, rel string) error {
	current := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%s is not a directory of the project", current)
		}
	}
	return nil
}

// Replace serializes a complete document through the same guarded update.
func (d Disk) Replace(doc ProjectSettings) error {
	return d.Update(func(ProjectSettings) ProjectSettings { return doc })
}
