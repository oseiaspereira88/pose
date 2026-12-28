package index

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

const IndexGenerationSchemaVersion = 1

const (
	DescriptorName        = "generation.json"
	GenerationsDir        = "generations"
	indexGenerationPrefix = "gen-"
	// A reader that finds the descriptor replaced while it reads starts again,
	// this many times at most, then reports the set as changing.
	indexReadAttempts = 3
)

// IndexGenerationFiles are the files of a generation, in the order `pose index`
// has always listed them.
var IndexGenerationFiles = []string{
	"repo-map.json", "services.json", "packages.json", "spec-graph.json",
	"roadmaps.json", "delivery-integrity.json", "releases.json",
}

// IndexGenerationStatus says what a reader may conclude from the indexes.
type IndexGenerationStatus string

const (
	// IndexGenerationCurrent: the descriptor is valid and every file read
	// matches it. The set is whole and identified.
	IndexGenerationCurrent IndexGenerationStatus = "current"
	// IndexGenerationLegacy: no descriptor exists. The files are whatever
	// they are; nothing here claims they belong together.
	IndexGenerationLegacy IndexGenerationStatus = "legacy-unversioned"
	// IndexGenerationUnavailable: a descriptor exists and the files do not
	// match it, or it cannot be read. Reasons are in IndexGenerationView.Reason.
	IndexGenerationUnavailable IndexGenerationStatus = "unavailable"
)

// ErrIndexGenerationUnavailable is wrapped by every error a reader returns for
// an unavailable set, so a caller can tell it from a missing file.
var ErrIndexGenerationUnavailable = errors.New("index-generation-unavailable")

// IndexGenerationFile names one file of a generation.
type IndexGenerationFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

// IndexGenerationDescriptor is the commit record of a generation.
type IndexGenerationDescriptor struct {
	SchemaVersion int                   `json:"schema_version"`
	GenerationID  string                `json:"generation_id"`
	Files         []IndexGenerationFile `json:"files"`
	// Inputs binds the generation to what it was computed from: name to
	// "sha256:<hex>". Bindings are compared by IndexGenerationView.StaleInputs;
	// a different input does not make the set unavailable, it makes it stale.
	Inputs map[string]string `json:"inputs"`
}

// IndexGenerationView is what a reader got: the status, the descriptor it
// fixed and, for a current set, the bytes it read.
type IndexGenerationView struct {
	Status     IndexGenerationStatus
	Reason     string
	Descriptor IndexGenerationDescriptor
	Files      map[string][]byte
	// DescriptorBytes are the exact bytes of the descriptor this view was built
	// from; a replacement commits over them, not over whatever it reads later.
	DescriptorBytes []byte
	// Diverged lists the legacy names (.pose/indexes/<file>) whose bytes are not
	// those of the generation although the generation is whole: the file was
	// edited by hand, or a publication is running and has not committed yet.
	// Engine readers read the generation, so they do not see the difference;
	// `pose index --verify` does, and fails on it.
	Diverged []string
}

// IndexGenerationReceipt is the outcome of one publication.
type IndexGenerationReceipt struct {
	GenerationID string
	Previous     string
	// Committed: the descriptor now names GenerationID, even when the call
	// returned an error (a commit whose durability could not be confirmed).
	Committed bool
	// Unchanged: the descriptor already named this generation and every file,
	// under its legacy name too, matched it, so nothing was written. A legacy
	// name that diverged (edited by hand, a publication that stopped before the
	// commit) is written again.
	Unchanged bool
	// CleanupError is the retention step failing after the generation was
	// committed; it never makes the publication a failure.
	CleanupError error
}

var indexGenerationIDRE = regexp.MustCompile(`^gen-[0-9a-f]{16}$`)

// NewIndexGenerationDescriptor builds the descriptor for these outputs. The
// identity is a digest of the file digests and the bindings, so two runs over
// the same inputs name the same generation and a retry converges on it.
func NewIndexGenerationDescriptor(outputs map[string][]byte, inputs map[string]string) (IndexGenerationDescriptor, error) {
	if len(outputs) != len(IndexGenerationFiles) {
		return IndexGenerationDescriptor{}, fmt.Errorf("pose: an index generation has exactly %d files, got %d", len(IndexGenerationFiles), len(outputs))
	}
	files := make([]IndexGenerationFile, 0, len(IndexGenerationFiles))
	for _, name := range IndexGenerationFiles {
		raw, ok := outputs[name]
		if !ok {
			return IndexGenerationDescriptor{}, fmt.Errorf("pose: index generation is missing %s", name)
		}
		files = append(files, IndexGenerationFile{Name: name, SHA256: digest(raw), Bytes: len(raw)})
	}
	bound := map[string]string{}
	for key, value := range inputs {
		bound[key] = value
	}
	identity, err := json.Marshal(struct {
		Files  []IndexGenerationFile `json:"files"`
		Inputs map[string]string     `json:"inputs"`
	}{files, bound})
	if err != nil {
		return IndexGenerationDescriptor{}, err
	}
	sum := sha256.Sum256(identity)
	return IndexGenerationDescriptor{
		SchemaVersion: IndexGenerationSchemaVersion,
		GenerationID:  indexGenerationPrefix + hex.EncodeToString(sum[:8]),
		Files:         files,
		Inputs:        bound,
	}, nil
}

func (d IndexGenerationDescriptor) Bytes() ([]byte, error) {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func (d IndexGenerationDescriptor) File(name string) (IndexGenerationFile, bool) {
	for _, f := range d.Files {
		if f.Name == name {
			return f, true
		}
	}
	return IndexGenerationFile{}, false
}

// validate refuses a descriptor that is not the one this engine writes: another
// schema, another file set, a digest that is not a SHA-256, an id that is not
// the digest of the content.
func (d IndexGenerationDescriptor) Validate() error {
	if d.SchemaVersion != IndexGenerationSchemaVersion {
		return fmt.Errorf("schema_version %d is not supported (this engine reads %d)", d.SchemaVersion, IndexGenerationSchemaVersion)
	}
	if len(d.Files) != len(IndexGenerationFiles) {
		return fmt.Errorf("the descriptor lists %d files, a generation has %d", len(d.Files), len(IndexGenerationFiles))
	}
	for i, name := range IndexGenerationFiles {
		f := d.Files[i]
		if f.Name != name {
			return fmt.Errorf("file %d is %q, expected %q", i, f.Name, name)
		}
		if !strings.HasPrefix(f.SHA256, "sha256:") || len(f.SHA256) != len("sha256:")+64 {
			return fmt.Errorf("%s has no SHA-256 digest", name)
		}
	}
	if !indexGenerationIDRE.MatchString(d.GenerationID) {
		return fmt.Errorf("generation_id %q is malformed", d.GenerationID)
	}
	identity, err := json.Marshal(struct {
		Files  []IndexGenerationFile `json:"files"`
		Inputs map[string]string     `json:"inputs"`
	}{d.Files, nilToEmpty(d.Inputs)})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(identity)
	if want := indexGenerationPrefix + hex.EncodeToString(sum[:8]); want != d.GenerationID {
		return fmt.Errorf("generation_id %s does not match the descriptor content (%s)", d.GenerationID, want)
	}
	return nil
}

func nilToEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// readDescriptor reads the commit record. exists is false when there is none.
// StaleInputs lists the bindings of the generation whose current value differs
// from the one it was computed from, and the bindings it cannot recompute. The
// list is empty for a set computed from the inputs as they are. Compute maps a
// binding name to its current digest.
func (v IndexGenerationView) StaleInputs(compute func(name string) (string, bool)) []string {
	stale := []string{}
	names := make([]string, 0, len(v.Descriptor.Inputs))
	for name := range v.Descriptor.Inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		now, ok := compute(name)
		if !ok || now != v.Descriptor.Inputs[name] {
			stale = append(stale, name)
		}
	}
	return stale
}
