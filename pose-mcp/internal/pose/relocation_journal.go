package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The relocation journal records every artifact the engine moves: the path
// it had, the path it has, the digest of its content and the operation that
// moved it. Sealed records keep the paths they were sealed with; a reader
// resolves such a path through the journal instead of rewriting the record
// (ADR instance-layout-by-purpose; spec pose-instance-relocation-journal).
//
// Each entry is its own file named by the digest of its content, so two
// branches that move different artifacts merge without conflict, and two that
// move the same artifact to different places are found as a conflict.

// RelocationsDir is the journal directory under the project root.
const RelocationsDir = ".pose/relocations"

// RelocationEntry is one move.
type RelocationEntry struct {
	SchemaVersion int    `json:"schema_version"`
	From          string `json:"from"`
	To            string `json:"to"`
	Digest        string `json:"digest"`
	Operation     string `json:"operation"`
	At            string `json:"at"`
	// Kind is "directory" for a whole directory moved at once, whose records
	// verify themselves by their own digests; empty is one file.
	Kind string `json:"kind,omitempty"`
}

// RelocationDirectoryDigest is the digest of a directory entry: its content
// is not hashed, each record in it carries its own digest.
const RelocationDirectoryDigest = "directory"

// ErrRelocationConflict is a path the journal moves to two places.
var ErrRelocationConflict = errors.New("pose: the relocation journal moves this path to more than one place")

func relocationDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func cleanRelocationPath(p string) (string, error) {
	p = path.Clean(filepath.ToSlash(p))
	if p == "." || strings.HasPrefix(p, "../") || p == ".." || path.IsAbs(p) {
		return "", fmt.Errorf("pose: relocation path %q is not project-relative", p)
	}
	return p, nil
}

// RecordRelocation writes the journal entry of a move whose destination
// already holds the content; it is idempotent for the same move.
func (s Store) RecordRelocation(from, to, operation string) (RelocationEntry, error) {
	var err error
	if from, err = cleanRelocationPath(from); err != nil {
		return RelocationEntry{}, err
	}
	if to, err = cleanRelocationPath(to); err != nil {
		return RelocationEntry{}, err
	}
	if from == to {
		return RelocationEntry{}, fmt.Errorf("pose: a relocation from %s to itself", from)
	}
	raw, err := os.ReadFile(filepath.Join(s.Root, filepath.FromSlash(to)))
	if err != nil {
		return RelocationEntry{}, fmt.Errorf("pose: the relocated content cannot be read at %s: %w", to, err)
	}
	entry := RelocationEntry{SchemaVersion: 1, From: from, To: to, Digest: relocationDigest(raw), Operation: operation, At: time.Now().UTC().Format(time.RFC3339)}
	entries, err := s.ReadRelocations()
	if err != nil {
		return RelocationEntry{}, err
	}
	for _, prior := range entries {
		if prior.From == from && prior.To == to && prior.Digest == entry.Digest {
			return prior, nil
		}
		if prior.From == from && (prior.To != to || prior.Digest != entry.Digest) {
			return RelocationEntry{}, fmt.Errorf("%w: %s", ErrRelocationConflict, from)
		}
	}
	key := relocationDigest([]byte(from + "\x00" + to + "\x00" + entry.Digest))
	name := strings.TrimPrefix(key, "sha256:")[:24] + ".json"
	body, _ := json.MarshalIndent(entry, "", "  ")
	dir := InstancePath(s.Root, "relocations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return RelocationEntry{}, err
	}
	tmp, err := os.CreateTemp(dir, ".relocation-*.tmp")
	if err != nil {
		return RelocationEntry{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(body, '\n')); err != nil {
		tmp.Close()
		return RelocationEntry{}, err
	}
	if err := tmp.Close(); err != nil {
		return RelocationEntry{}, err
	}
	return entry, os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// ReadRelocations reads every journal entry, sorted by source path. A
// malformed entry is an error: an unreadable journal resolves nothing.
func (s Store) ReadRelocations() ([]RelocationEntry, error) {
	files := s.fsys()
	dir := InstancePath(s.Root, "relocations")
	entries, err := files.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := []RelocationEntry{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := files.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var entry RelocationEntry
		if err := DecodeStrictJSON(raw, &entry); err != nil || entry.SchemaVersion != 1 || entry.From == "" || entry.To == "" || entry.Digest == "" || (entry.Kind != "" && entry.Kind != "directory") {
			return nil, fmt.Errorf("pose: relocation entry %s is not valid", e.Name())
		}
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out, nil
}

// ResolveRelocatedPath returns where a project-relative path recorded before
// a move is now: the path itself when it still exists, or the end of its
// chain in the journal, whose content must still have the journal's digest.
// A path moved to two places is ErrRelocationConflict.
func (s Store) ResolveRelocatedPath(recorded string) (string, error) {
	p, err := cleanRelocationPath(recorded)
	if err != nil {
		return "", err
	}
	// A layout migration moved the path: its layout-1 spelling resolves to
	// where the instance's layout keeps it.
	if mapped := ResolveInstanceRef(s.Root, p); mapped != p {
		if _, err := os.Lstat(filepath.Join(s.Root, filepath.FromSlash(mapped))); err == nil {
			return mapped, nil
		}
	}
	if _, err := s.fsys().Lstat(filepath.Join(s.Root, filepath.FromSlash(p))); err == nil {
		return p, nil
	}
	entries, err := s.ReadRelocations()
	if err != nil {
		return "", err
	}
	byFrom := map[string]RelocationEntry{}
	for _, entry := range entries {
		if prior, ok := byFrom[entry.From]; ok && (prior.To != entry.To || prior.Digest != entry.Digest) {
			return "", fmt.Errorf("%w: %s", ErrRelocationConflict, entry.From)
		}
		byFrom[entry.From] = entry
	}
	current, seen := p, map[string]bool{}
	var last RelocationEntry
	viaDirectory := false
	for {
		entry, ok := byFrom[current]
		if !ok {
			// A file under a moved directory moves with it.
			moved := false
			for from, dir := range byFrom {
				if dir.Kind == "directory" && strings.HasPrefix(current, from+"/") {
					entry, ok, moved = RelocationEntry{From: current, To: dir.To + strings.TrimPrefix(current, from), Kind: "directory", Digest: RelocationDirectoryDigest}, true, true
					break
				}
			}
			if !moved {
				break
			}
		}
		if seen[current] {
			return "", fmt.Errorf("pose: the relocation journal moves %s in a cycle", p)
		}
		seen[current] = true
		last, current = entry, entry.To
	}
	if last.Kind == "directory" {
		viaDirectory = true
	}
	if current == p {
		return p, fs.ErrNotExist
	}
	if viaDirectory {
		if _, err := s.fsys().Lstat(filepath.Join(s.Root, filepath.FromSlash(current))); err != nil {
			return "", err
		}
		return current, nil
	}
	raw, err := s.fsys().ReadFile(filepath.Join(s.Root, filepath.FromSlash(current)))
	if err != nil {
		return "", err
	}
	if relocationDigest(raw) != last.Digest {
		return "", fmt.Errorf("pose: %s was moved to %s, whose content no longer matches the journal", p, current)
	}
	return current, nil
}

// recordDirectoryRelocationIn writes a directory entry into the journal
// directory dir, for the migrator, which writes into the journal's
// destination while the instance still declares the old layout.
func recordDirectoryRelocationIn(dir, from, to, operation string) error {
	entry := RelocationEntry{SchemaVersion: 1, From: from, To: to, Digest: RelocationDirectoryDigest, Operation: operation, At: time.Now().UTC().Format(time.RFC3339), Kind: "directory"}
	key := relocationDigest([]byte(from + "\x00" + to + "\x00" + entry.Digest))
	body, _ := json.MarshalIndent(entry, "", "  ")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, strings.TrimPrefix(key, "sha256:")[:24]+".json"), append(body, '\n'), 0o644)
}
