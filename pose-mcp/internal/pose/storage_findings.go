package pose

import (
	"bytes"
	"errors"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

type FindingsDisposition struct {
	Schema            int    `json:"schema_version"`
	Choice            string `json:"choice"`
	FindingsDigest    string `json:"findings_digest"`
	Destination       string `json:"destination,omitempty"`
	DestinationDigest string `json:"destination_digest,omitempty"`
	PreserveOriginal  bool   `json:"preserve_original"`
	PlanDigest        string `json:"plan_digest"`
}

const findingsDocumentLimit = 8 << 20

var errFindingsDocument = errors.New("invalid disposition or unavailable project document")

// Only canonical instance paths can name evidence. In particular the layout
// 2 knowledge directory also contains state and other unrelated producers.
func findingsDocumentPath(rel string, layout int, source bool) string {
	if !strings.HasPrefix(rel, instancePrefix) || !strings.HasSuffix(rel, ".md") || !utf8.ValidString(rel) ||
		path.Clean(rel) != rel || strings.ContainsAny(rel, "\\:\x00\r\n\t") {
		return ""
	}
	if _, err := validateArtifactPathSyntax(rel); err != nil {
		return ""
	}
	name := SpellInLayout(rel, layout)
	k := StorageArtifact(layout, name)
	if source {
		parts := strings.Split(LayoutV1Name(name), "/")
		if k.Type != "investigations" || len(parts) != 3 || ValidateSlug(parts[1]) != nil || !strings.HasSuffix(parts[2], "-findings.md") || parts[2] == "-findings.md" {
			return ""
		}
		return name
	}
	switch k.Type {
	case "knowledge", "reports", "specs", "rules", "adr":
		return name
	}
	return ""
}

type findingsDocument struct {
	name, digest string
	info         os.FileInfo
}

func (d findingsDocument) matches(other findingsDocument) bool {
	return d.name == other.name && d.digest == other.digest && d.sameFile(other.info)
}

// Check both names after both content reads. In particular the destination
// may have been moved or replaced while rereading the original.
func (d findingsDocument) stillNamed(root string) bool {
	dir, err := OpenInstanceDir(root, path.Dir(d.name), false)
	if err != nil {
		return false
	}
	defer dir.Close()
	info, err := dir.Lstat(path.Base(d.name))
	return err == nil && info.Mode().IsRegular() && d.sameFile(info)
}

func (d findingsDocument) sameFile(info os.FileInfo) bool {
	return os.SameFile(d.info, info) && d.info.Size() == info.Size() && d.info.ModTime().Equal(info.ModTime())
}

// A plan is evidence of the observed Markdown bytes, not a judgment that
// an authored summary covers the investigation. Reject an unfinished
// front matter block, but do not require metadata or a backlink.
func findingsMarkdown(raw []byte) bool {
	if !utf8.Valid(raw) || len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	for _, c := range raw {
		if c < 32 && c != '\n' && c != '\r' && c != '\t' {
			return false
		}
	}
	line, body, _ := bytes.Cut(raw, []byte("\n"))
	if string(bytes.TrimSpace(line)) != "---" {
		return true
	}
	for len(body) > 0 {
		line, body, _ = bytes.Cut(body, []byte("\n"))
		switch string(bytes.TrimSpace(line)) {
		case "---", "...":
			return len(bytes.TrimSpace(body)) > 0
		}
	}
	return false
}

func readFindingsDocument(root, name string) (findingsDocument, error) {
	dir, err := OpenInstanceDir(root, path.Dir(name), false)
	if err != nil {
		return findingsDocument{}, err
	}
	defer dir.Close()
	raw, info, present, err := ReadRegularIn(dir, path.Base(name), findingsDocumentLimit)
	if err != nil {
		return findingsDocument{}, errFindingsDocument
	}
	if !present {
		return findingsDocument{}, os.ErrNotExist
	}
	if int64(len(raw)) != info.Size() || !findingsMarkdown(raw) {
		return findingsDocument{}, errFindingsDocument
	}
	return findingsDocument{name, sha256Prefixed(raw), info}, nil
}

// Prefer the live name. A missing name may follow an exact file move,
// never an unbound directory move. Check the allowed family before each
// read and apply the disposition byte limit even to a journal destination.
func resolveFindingsDocument(root, rel string, layout int, source bool) (findingsDocument, error) {
	name := findingsDocumentPath(rel, layout, source)
	if name == "" {
		return findingsDocument{}, errFindingsDocument
	}
	doc, err := readFindingsDocument(root, name)
	if !errors.Is(err, os.ErrNotExist) {
		return doc, err
	}
	entries, err := Evidence(ProjectRead{Root: root}).ReadRelocations()
	if err != nil {
		return findingsDocument{}, errFindingsDocument
	}
	byName := map[string]RelocationEntry{}
	for _, entry := range entries {
		if prior, ok := byName[entry.From]; ok && (prior.To != entry.To || prior.Kind != entry.Kind || prior.Digest != entry.Digest) {
			entry.untrusted = true
		}
		if byName[entry.From].untrusted {
			entry.untrusted = true
		}
		byName[entry.From] = entry
	}
	want := ""
	for range storageMaxDepth {
		entry, ok := byName[name]
		if !ok || entry.Kind != "" || entry.untrusted || !isSHA256(entry.Digest) || want != "" && entry.Digest != want {
			break
		}
		name, want = entry.To, entry.Digest
		if findingsDocumentPath(name, layout, source) != name {
			break
		}
		doc, err = readFindingsDocument(root, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || doc.digest != want {
			break
		}
		return doc, nil
	}
	return findingsDocument{}, errFindingsDocument
}

// PlanFindingsDisposition never changes a project document. A backlink
// or matching summary never discharges a claim on the original bytes.
func PlanFindingsDisposition(root, source, choice, destination string) (FindingsDisposition, error) {
	return planFindingsDisposition(root, source, choice, destination, resolveFindingsDocument)
}

type findingsReader func(string, string, int, bool) (findingsDocument, error)

func planFindingsDisposition(root, source, choice, destination string, read findingsReader) (FindingsDisposition, error) {
	var zero FindingsDisposition
	if choice != "keep" && choice != "triage" && choice != "consolidate" || (choice == "consolidate") != (destination != "") {
		return zero, errFindingsDocument
	}
	layout := freshLayoutVersion(root)
	if layout.supported() != nil || layout.version != InstanceLayoutVersion(root) {
		return zero, errFindingsDocument
	}
	original, err := read(root, source, layout.version, true)
	if err != nil {
		return zero, errFindingsDocument
	}
	plan := FindingsDisposition{Schema: 1, Choice: choice, FindingsDigest: original.digest, PreserveOriginal: true}
	var dest findingsDocument
	if destination != "" {
		dest, err = read(root, destination, layout.version, false)
		if err != nil || os.SameFile(original.info, dest.info) {
			return zero, errFindingsDocument
		}
		plan.Destination, plan.DestinationDigest = dest.name, dest.digest
	}
	// Reopen the paths, not just the descriptors: replacement of either
	// document with a byte-identical file invalidates this observation.
	if destination != "" {
		now, err := read(root, destination, layout.version, false)
		if err != nil || !dest.matches(now) {
			return zero, errFindingsDocument
		}
	}
	now, err := read(root, source, layout.version, true)
	if err != nil || !original.matches(now) {
		return zero, errFindingsDocument
	}
	if !original.stillNamed(root) || destination != "" && !dest.stillNamed(root) {
		return zero, errFindingsDocument
	}
	if current := freshLayoutVersion(root); current.supported() != nil || current.digest != layout.digest || current.exists != layout.exists {
		return zero, errFindingsDocument
	}
	// Portable across independent clones. Bind both names, the requested
	// operation and exact contents, never machine-local identifiers.
	plan.PlanDigest, err = digestJSON([]string{"findings-disposition/v1", source, original.name, original.digest, choice, destination, dest.name, dest.digest})
	if err != nil {
		return zero, err
	}
	return plan, nil
}

// Investigation links can only add protection. The inventory also keeps
// every unclaimed original, including those that have no return link.
func findingsTarget(name string, layout int) string {
	if !strings.HasSuffix(name, "-findings.md") {
		return ""
	}
	return findingsDocumentPath(name, layout, true)
}

func (s *storageSources) pinFindingsClaim(id, name string, historical bool, seen map[string]bool) {
	rel := s.boundDestination(name, findingsTarget)
	if rel == "" || seen[rel] {
		return
	}
	seen[rel] = true
	reason := "findings-claim"
	if historical {
		reason = "historical-findings-claim"
	}
	s.g.pin(id, "bytes", reason)
	if name != rel {
		s.g.pin(id, "bytes", "relocated-findings-claim")
	}
	if s.g.pins[id][storagePin{"bytes", "release"}] > 0 {
		s.g.pin(id, "bytes", "release-findings-claim")
	}
}

// Only inputs in the sealed payload contribute. ExcludedInputs are outside
// the digest. Never attribute them to a reviewer as consumed originals.
func (s *storageSources) observeSealedFindings(scope string, inputs []ReviewBundleInput) {
	for _, input := range inputs {
		name := findingsTarget(input.Path, 1)
		if name == "" {
			continue
		}
		if !isSHA256(input.Digest) {
			s.g.loss(scope, "findings-binding")
			continue
		}
		if len(s.sealedFindings) >= storageMaxEdges {
			s.g.loss(scope, "findings-edge-limit")
			return
		}
		if s.sealedFindings == nil {
			s.sealedFindings = map[findingsBinding]bool{}
		}
		s.sealedFindings[findingsBinding{scope, name, input.Digest}] = true
	}
}

type findingsBinding struct{ scope, name, digest string }

func (s *storageSources) pinSealedFindings() {
	seen := map[resultLink]bool{}
	for ref := range s.sealedFindings {
		name := SpellInLayout(ref.name, s.g.inventory.Layout)
		rel := s.boundDestination(name, findingsTarget)
		if rel == "" || s.digests[rel] != ref.digest {
			s.g.loss(ref.scope, "findings-binding")
			continue
		}
		k := resultLink{ref.scope, rel}
		if !seen[k] {
			s.g.pin(ref.scope, "bytes", "sealed-findings")
			seen[k] = true
		}
	}
}
