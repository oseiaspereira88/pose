package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/harne8/pose-mcp/internal/core/jsoncheck"
)

// ReleaseManifestSchemaVersion is the manifest schema this engine reads.
const ReleaseManifestSchemaVersion = 1

// releaseManifestFields are the exact names of the manifest schema.
var releaseManifestFields = map[string]bool{
	"schema_version": true, "version": true, "previous_version": true, "prepared_at": true, "specs": true,
	"categories": true, "fragments": true, "breaking": true, "notes_digest": true, "release_input_digest": true,
	"policy_digest": true, "version_evidence": true, "selection": true,
}

// releaseFragmentFields are the exact names of a frozen fragment.
var releaseFragmentFields = map[string]bool{
	"spec": true, "category": true, "breaking": true, "refs": true, "body": true, "path": true, "digest": true,
}

var releaseDigestRE = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ValidateReleaseManifestBytes decodes raw as the manifest of version and checks what can be
// checked from the manifest and nothing else: the schema and its shapes, unknown fields,
// the version, the paths, and the projections (specs, categories, breaking) and the input digest it
// repeats, recomposed from the fragments it freezes. A parseable JSON object is not a manifest.
func ValidateReleaseManifestBytes(raw []byte, version string) (*ReleaseManifest, []ReleaseManifestIssue) {
	var issues []ReleaseManifestIssue
	add := func(field, msg string) { issues = append(issues, ReleaseManifestIssue{Field: field, Message: msg}) }
	// One JSON document, no repeated key, the exact names of the schema, and every field the
	// schema requires present: a struct decoder alone accepts a second object after the first,
	// the last of two repeated keys, `VERSION` for `version` and an absent `breaking`.
	if err := jsoncheck.RejectDuplicateKeys(raw, false, true); err != nil {
		add("manifest", "is not an unambiguous JSON document: "+err.Error())
		return nil, issues
	}
	var fields map[string]json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		add("manifest", "does not decode as a JSON object")
		return nil, issues
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		add("manifest", "has content after the manifest object")
		return nil, issues
	}
	for name, value := range fields {
		if !releaseManifestFields[name] {
			add(name, "is not a field of the release manifest schema (field names are exact)")
		} else if string(bytes.TrimSpace(value)) == "null" {
			add(name, "is null")
		}
	}
	for name := range releaseManifestFields {
		if _, ok := fields[name]; !ok && name != "previous_version" && name != "selection" {
			add(name, "is required and absent")
		}
	}
	if len(issues) > 0 {
		return nil, issues
	}
	// The objects inside are held to the same contract as the root: exact names, every
	// required field, no null (refs is the one optional field).
	var rawFragments []map[string]json.RawMessage
	if err := json.Unmarshal(fields["fragments"], &rawFragments); err != nil {
		add("fragments", "is not a list of objects")
		return nil, issues
	}
	for i, obj := range rawFragments {
		if obj == nil {
			add(fmt.Sprintf("fragments[%d]", i), "is null")
			continue
		}
		// Free text (body, refs) may span lines; the names a fragment is addressed by may not.
		for _, name := range []string{"spec", "category", "path", "digest"} {
			var value string
			if json.Unmarshal(obj[name], &value) == nil && strings.ContainsFunc(value, unicode.IsControl) {
				add(fmt.Sprintf("fragments[%d].%s", i, name), "holds a control character")
			}
		}
		for name, value := range obj {
			switch {
			case !releaseFragmentFields[name]:
				add(fmt.Sprintf("fragments[%d].%s", i, name), "is not a field of a frozen fragment (field names are exact)")
			case string(bytes.TrimSpace(value)) == "null":
				add(fmt.Sprintf("fragments[%d].%s", i, name), "is null")
			}
		}
		for name := range releaseFragmentFields {
			if _, ok := obj[name]; !ok && name != "refs" {
				add(fmt.Sprintf("fragments[%d].%s", i, name), "is required and absent")
			}
		}
	}
	if len(issues) > 0 {
		return nil, issues
	}
	var manifest ReleaseManifest
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&manifest); err != nil {
		add("manifest", "does not decode as a release manifest: "+err.Error())
		return nil, issues
	}
	if manifest.SchemaVersion != ReleaseManifestSchemaVersion {
		add("schema_version", fmt.Sprintf("%d is not a schema this engine reads (supported: %d)", manifest.SchemaVersion, ReleaseManifestSchemaVersion))
		return &manifest, issues
	}
	if err := ValidateReleaseVersion(manifest.Version); err != nil {
		add("version", err.Error())
	} else if version != "" && manifest.Version != version {
		add("version", fmt.Sprintf("%q is not the release of this directory (%q)", manifest.Version, version))
	}
	if manifest.PreviousVersion != "" {
		if err := ValidateReleaseVersion(manifest.PreviousVersion); err != nil {
			add("previous_version", err.Error())
		} else if manifest.PreviousVersion == manifest.Version {
			add("previous_version", "equals the release itself")
		} else if ValidateReleaseVersion(manifest.Version) == nil && CompareReleasePrecedence(manifest.PreviousVersion, manifest.Version) >= 0 {
			add("previous_version", "is not older than the release by version precedence")
		}
	}
	if _, err := time.Parse(time.RFC3339, manifest.PreparedAt); err != nil {
		add("prepared_at", "is not RFC3339")
	}
	for _, field := range []struct{ name, value string }{{"notes_digest", manifest.NotesDigest}, {"release_input_digest", manifest.ReleaseInputDigest}, {"policy_digest", manifest.PolicyDigest}} {
		if !releaseDigestRE.MatchString(field.value) {
			add(field.name, "is not a sha256 digest")
		}
	}
	for key := range manifest.VersionEvidence {
		if key != "source" && key != "kind" && key != "value" {
			add("version_evidence."+key, "is not part of the version evidence contract (source, kind, value)")
		}
	}
	evidence := manifest.VersionEvidence
	switch {
	case evidence["value"] == "":
		add("version_evidence.value", "is absent: the manifest records no version the cut was compared with")
	case manifest.Version != "" && evidence["value"] != manifest.Version:
		add("version_evidence.value", fmt.Sprintf("%q is not the version of the release (%q)", evidence["value"], manifest.Version))
	}
	if source := evidence["source"]; source == "" {
		add("version_evidence.source", "is absent: the manifest names no file the version came from")
	} else if filepath.IsAbs(source) || strings.Contains(source, "\\") || path.Clean(source) != source || strings.HasPrefix(source, "../") {
		add("version_evidence.source", "is not a clean project-relative path")
	}
	if kind := evidence["kind"]; kind != "" && kind != ReleaseVersionSourceText && kind != ReleaseVersionSourceJSON {
		add("version_evidence.kind", fmt.Sprintf("%q is not a version source kind (%s, %s, or none for the engine version file)", kind, ReleaseVersionSourceText, ReleaseVersionSourceJSON))
	}
	specs, categories, breaking := []string{}, map[string]int{}, false
	seen := map[string]bool{}
	for i, f := range manifest.Fragments {
		field := fmt.Sprintf("fragments[%d]", i)
		switch {
		case f.Spec == "":
			add(field+".spec", "is empty")
		case seen[f.Spec]:
			add(field+".spec", fmt.Sprintf("%q is frozen more than once", f.Spec))
		}
		seen[f.Spec] = true
		if f.Path == "" || strings.ContainsAny(f.Path, `/\`) || f.Path == "." || f.Path == ".." {
			add(field+".path", "is not a file name inside the release directory")
		}
		if !releaseDigestRE.MatchString(f.Digest) {
			add(field+".digest", "is not a sha256 digest")
		}
		if f.Category == "" {
			add(field+".category", "is empty")
		}
		specs = append(specs, f.Spec)
		categories[f.Category]++
		breaking = breaking || f.Breaking
	}
	if !slices.Equal(manifest.Specs, specs) {
		add("specs", "differs from the specs of the frozen fragments")
	}
	if !maps.Equal(manifest.Categories, categories) {
		add("categories", "differs from the categories of the frozen fragments")
	}
	if manifest.Breaking != breaking {
		add("breaking", "differs from the breaking flag of the frozen fragments")
	}
	// The input digest is composed of the manifest's own fields: it can be recomposed without
	// the policy or the notes, and a manifest whose digest does not follow from its fields was
	// edited after it was prepared.
	input := struct {
		Version   string            `json:"version"`
		Previous  string            `json:"previous"`
		Fragments []ReleaseFragment `json:"fragments"`
		Policy    string            `json:"policy"`
		Evidence  map[string]string `json:"evidence"`
	}{manifest.Version, manifest.PreviousVersion, manifest.Fragments, manifest.PolicyDigest, manifest.VersionEvidence}
	if sel := manifest.Selection; sel != nil {
		if jsoncheck.DecodeStrictJSON(fields["selection"], &ReleaseSelection{}) != nil || sel.Schema != 1 || !(strings.HasPrefix(sel.Scope, "spec:") || strings.HasPrefix(sel.Scope, "roadmap:") || strings.HasPrefix(sel.Scope, "milestone:")) || !releaseDigestRE.MatchString(sel.Plan) || ReleaseDigest(sel.Specs) != ReleaseDigest(manifest.Specs) || len(sel.Specs) == 0 || len(sel.Conditions) == 0 {
			add("selection", "invalid scoped contract")
		}
		for _, slug := range manifest.Specs {
			if !releaseDigestRE.MatchString(sel.Sources["spec:"+slug]) {
				add("selection", "missing member source")
			}
		}
		for _, c := range sel.Conditions {
			if c.State != "waived" && c.State != "met" && c.State != "not-applicable" {
				add("selection", "condition unresolved")
			}
		}
	}
	if SelectionDigest(ReleaseDigest(input), manifest.Selection) != manifest.ReleaseInputDigest {
		add("release_input_digest", "does not follow from the version, the fragments, the policy digest and the version evidence")
	}
	return &manifest, issues
}

// NewReleaseManifest freezes the fragments, the digest of their rendered notes
// and the inputs of a cut.
func NewReleaseManifest(version, previous, preparedAt string, fragments []ReleaseFragment, policy ReleasePolicy, notes string, versionEvidence map[string]string) ReleaseManifest {
	specs := []string{}
	categories := map[string]int{}
	breaking := false
	if fragments == nil {
		// An empty release freezes an empty list, never null.
		fragments = []ReleaseFragment{}
	}
	for _, f := range fragments {
		specs = append(specs, f.Spec)
		categories[f.Category]++
		breaking = breaking || f.Breaking
	}
	input := struct {
		Version   string            `json:"version"`
		Previous  string            `json:"previous"`
		Fragments []ReleaseFragment `json:"fragments"`
		Policy    string            `json:"policy"`
		Evidence  map[string]string `json:"evidence"`
	}{version, previous, fragments, ReleaseDigest(policy), versionEvidence}
	return ReleaseManifest{SchemaVersion: 1, Version: version, PreviousVersion: previous, PreparedAt: preparedAt, Specs: specs, Categories: categories, Fragments: fragments, Breaking: breaking, NotesDigest: ReleaseDigest(notes), ReleaseInputDigest: ReleaseDigest(input), PolicyDigest: ReleaseDigest(policy), VersionEvidence: versionEvidence}
}

// SelectionDigest binds a scoped cut to its base digest.
func SelectionDigest(base string, sel *ReleaseSelection) string {
	if sel == nil {
		return base
	}
	return ReleaseDigest(struct {
		Base      string
		Selection *ReleaseSelection
	}{base, sel})
}
