package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Spec pose-release-manifest-tag-integrity: a release manifest is valid only if its shape and
// the projections it repeats agree with the fragments it freezes, and a tag is a release only
// if the tree it points at holds that manifest, its notes and its fragments.

// ReleaseManifestSchemaVersion is the manifest schema this engine reads.
const ReleaseManifestSchemaVersion = 1

// ReleaseManifestIssue is one reason a manifest is not valid, localized to its field.
type ReleaseManifestIssue struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (i ReleaseManifestIssue) String() string { return i.Field + ": " + i.Message }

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
	if err := rejectDuplicateJSONKeys(raw, false, true); err != nil {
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
	if !equalStrings(manifest.Specs, specs) {
		add("specs", "differs from the specs of the frozen fragments")
	}
	if !equalCounts(manifest.Categories, categories) {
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
		if DecodeStrictJSON(fields["selection"], &ReleaseSelection{}) != nil || sel.Schema != 1 || !(strings.HasPrefix(sel.Scope, "spec:") || strings.HasPrefix(sel.Scope, "roadmap:") || strings.HasPrefix(sel.Scope, "milestone:")) || !releaseDigestRE.MatchString(sel.Plan) || ReleaseDigest(sel.Specs) != ReleaseDigest(manifest.Specs) || len(sel.Specs) == 0 || len(sel.Conditions) == 0 {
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
	if selectionDigest(ReleaseDigest(input), manifest.Selection) != manifest.ReleaseInputDigest {
		add("release_input_digest", "does not follow from the version, the fragments, the policy digest and the version evidence")
	}
	return &manifest, issues
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalCounts(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Why a tag could not be read as a release.
var (
	ErrReleaseTagMissing      = errors.New("pose: the release tag does not exist")
	ErrReleaseSnapshotMissing = errors.New("pose: the tag's tree does not hold the release snapshot")
)

type releaseTagBinding struct {
	ObjectID  string
	Commit    string
	Annotated bool
	Err       error
}

// captureReleaseTagBindings fixes release tag names and object identities from
// one bounded Git listing. Annotated tags are peeled from their captured object
// ID, so a later move of refs/tags cannot redirect tree reads in this operation.
func captureReleaseTagBindings(files Files, root, producer string) (map[string]releaseTagBinding, error) {
	files = FilesOrNative(files)
	producer = governanceProducerFromFiles(files, producer)
	raw, err := captureGovernanceGit(files, root, producer, "for-each-ref", "--format=%(refname:strip=2)%00%(objectname)%00%(objecttype)", "refs/tags")
	if err != nil {
		if gitNotARepository(root) {
			return map[string]releaseTagBinding{}, nil
		}
		markGovernanceReadUnknown(files, root, producer, "release tag references could not be read whole")
		return nil, fmt.Errorf("pose: the release tags could not be listed: %w", err)
	}
	if int64(len(raw)) > governanceReadViewMaxMetadata {
		markGovernanceReadUnknown(files, root, producer, "release tag reference metadata exceeded its bounded budget")
		return nil, errGovernanceReadViewBudget
	}
	tags := map[string]releaseTagBinding{}
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || fields[2] == "" {
			markGovernanceReadUnknown(files, root, producer, "release tag reference inventory could not be parsed whole")
			return nil, fmt.Errorf("pose: release tag reference inventory is malformed")
		}
		tag := fields[0]
		if ValidateReleaseVersion(tag) != nil {
			continue
		}
		binding := releaseTagBinding{ObjectID: fields[1]}
		switch fields[2] {
		case "commit":
			binding.Commit = fields[1]
		case "tag":
			binding.Annotated = true
			commit, peelErr := captureGovernanceGit(files, root, producer, "rev-parse", "--verify", "--quiet", fields[1]+"^{commit}")
			if peelErr != nil {
				binding.Err = fmt.Errorf("%w: %s", ErrReleaseTagNotCommit, tag)
			} else {
				binding.Commit = strings.TrimSpace(string(commit))
				if binding.Commit == "" {
					markGovernanceReadUnknown(files, root, producer, "captured annotated tag did not yield a commit identity")
					return nil, fmt.Errorf("pose: captured tag %s has no commit identity", tag)
				}
			}
		default:
			binding.Err = fmt.Errorf("%w: %s", ErrReleaseTagNotCommit, tag)
		}
		if _, duplicate := tags[tag]; duplicate {
			markGovernanceReadUnknown(files, root, producer, "release tag reference inventory contains a duplicate name")
			return nil, fmt.Errorf("pose: duplicate release tag reference %s", tag)
		}
		tags[tag] = binding
	}
	return tags, nil
}

// ReleaseSnapshot is what the tree a tag points at says about its release.
type ReleaseSnapshot struct {
	Tag string `json:"tag"`
	// ManifestDigest is the digest of the manifest as the tagged tree holds it, which the
	// working tree's manifest is bound to.
	ManifestDigest string                 `json:"manifest_digest,omitempty"`
	Commit         string                 `json:"commit"`
	Annotated      bool                   `json:"annotated"`
	Manifest       *ReleaseManifest       `json:"manifest,omitempty"`
	Issues         []ReleaseManifestIssue `json:"issues,omitempty"`
	Gaps           []string               `json:"gaps,omitempty"`
	// Limits say what could not be re-verified from the snapshot, which is not a failure.
	Limits []string `json:"limits,omitempty"`
}

// Intact reports a snapshot with a valid manifest and nothing contradicting it.
func (s ReleaseSnapshot) Intact() bool {
	return s.Manifest != nil && len(s.Issues) == 0 && len(s.Gaps) == 0
}

// ErrReleaseTagNotCommit means a tag exists and does not lead to a commit.
var ErrReleaseTagNotCommit = errors.New("pose: the release tag does not point at a commit")

// ResolveReleaseTag peels a tag to the commit it names: a lightweight tag is that commit, an
// annotated one is the object it points at. A name that is not a tag is not resolved. Three
// answers are kept apart: the tag is not there (ErrReleaseTagMissing), it is there and is not a
// commit (ErrReleaseTagNotCommit), and Git could not answer (any other error, which is neither).
func ResolveReleaseTag(root, tag string) (commit string, annotated bool, err error) {
	if ValidateReleaseVersion(tag) != nil {
		return "", false, fmt.Errorf("pose: %q is not a release tag", tag)
	}
	object, verr := gitOutput(root, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag)
	if verr != nil {
		if gitNotARepository(root) {
			// No repository: there is no tag, which is a different thing from a tag Git could not read.
			return "", false, fmt.Errorf("%w: %s (not a git repository)", ErrReleaseTagMissing, tag)
		}
		var commandErr *gitCommandError
		if errors.As(verr, &commandErr) && commandErr.Stderr != "" {
			return "", false, fmt.Errorf("pose: the tag %s could not be resolved: %w", tag, verr)
		}
		var exit *exec.ExitError
		if errors.As(verr, &exit) && exit.ExitCode() == 1 {
			return "", false, fmt.Errorf("%w: %s", ErrReleaseTagMissing, tag)
		}
		return "", false, fmt.Errorf("pose: the tag %s could not be resolved: %w", tag, verr)
	}
	// The ref is read every time, since a tag can move; what the object it
	// names is, and the commit it peels to, never change, and are kept per
	// object (spec pose-federated-proof-reads-each-input-once).
	return peelReleaseTagObject(root, tag, strings.TrimSpace(object))
}

// peelReleaseTagObject resolves the object a release tag's ref names to the
// commit it peels to, and whether it is an annotated tag.
func peelReleaseTagObject(root, tag, object string) (commit string, annotated bool, err error) {
	// Only a peel that reached a commit is kept: a failed inspection or peel
	// may be an object not fetched yet, or a failing git, and is asked again
	// (review round 1, F3).
	peeled := releaseTagObjects.get(filepath.Clean(root)+"\x00"+object, func() (releaseTagObject, bool) {
		kind, err := gitOutput(root, "cat-file", "-t", object)
		if err != nil {
			return releaseTagObject{err: fmt.Errorf("pose: the tag %s could not be inspected: %w", tag, err)}, false
		}
		out, err := gitOutput(root, "rev-parse", "--verify", object+"^{commit}")
		if err != nil {
			return releaseTagObject{err: fmt.Errorf("%w: %s", ErrReleaseTagNotCommit, tag)}, false
		}
		return releaseTagObject{commit: strings.TrimSpace(out), annotated: strings.TrimSpace(kind) == "tag"}, isGitRevision(object)
	})
	return peeled.commit, peeled.annotated, peeled.err
}

// releaseTagRefs lists, in one git process, the object every tag's ref
// names. ok is false when git cannot answer; the caller then reads each tag
// on its own.
func releaseTagRefs(root string) (map[string]string, bool) {
	out, err := gitOutput(root, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/tags/")
	if err != nil {
		return nil, false
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		name, object, found := strings.Cut(line, "\x00")
		if !found {
			continue
		}
		if tag, isTag := strings.CutPrefix(name, "refs/tags/"); isTag && isGitRevision(object) {
			refs[tag] = object
		}
	}
	return refs, true
}

// resolveListedReleaseTag resolves a tag from a listing of the tags' refs,
// as ResolveReleaseTag reads it alone: a tag absent from the listing is
// missing.
func resolveListedReleaseTag(root, tag string, refs map[string]string) (string, bool, error) {
	object, ok := refs[tag]
	if !ok {
		return "", false, fmt.Errorf("%w: %s", ErrReleaseTagMissing, tag)
	}
	return peelReleaseTagObject(root, tag, object)
}

// releaseTagObjects keeps, per repository and tag object, the commit the
// object peels to (empty when it is not a commit) and whether it is an
// annotated tag: both are fixed by the object's content.
var releaseTagObjects = newKeptCache[releaseTagObject](10000)

type releaseTagObject struct {
	commit    string
	annotated bool
	err       error
}

func gitOutput(root string, args ...string) (string, error) {
	return gitOutputIn(root, nil, args...)
}

// gitOutputUntranslated runs git in the C locale, for the callers that read what git says: a
// translated git words the same answer differently.
func gitOutputUntranslated(root string, args ...string) (string, error) {
	return gitOutputIn(root, []string{"LC_ALL=C"}, args...)
}

func gitOutputIn(root string, env []string, args ...string) (string, error) {
	cmd := RawHistoryGit(root, args...)
	if env != nil {
		cmd.Env = append(cmd.Env, env...)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := engineEffects().Output(cmd)
	if err != nil {
		return "", &gitCommandError{Op: args[0], Stderr: strings.TrimSpace(stderr.String()), Err: err}
	}
	if strings.TrimSpace(stderr.String()) != "" {
		return "", &gitCommandError{Op: args[0], Stderr: strings.TrimSpace(stderr.String()), Err: errors.New("Git reported an incomplete or uncertain result")}
	}
	return string(out), nil
}

// ListReleaseTags preserves warnings about broken refs as incomplete inventory.
// Git may omit a broken loose tag while returning success; absence cannot be inferred.
func ListReleaseTags(root string) (string, error) {
	return gitOutput(root, "tag", "--list", "v*")
}

// gitTreeEntry looks one path up in a commit's tree. found=false with a nil error is the tree
// proving the path is not there; any failure to read the tree is an error, never absence.
// releaseTree belongs to one snapshot read. Only a successful declaration
// lookup at a full object ID may be reused, never a failure or a moving ref.
type releaseTree struct {
	root, commit string
	layout       int
}

var releaseObjectName = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func gitTreeEntry(root, commit, rel string) (mode, kind, object string, found bool, err error) {
	return (&releaseTree{root: root, commit: commit}).gitTreeEntry(rel)
}

func (tree *releaseTree) gitTreeEntry(rel string) (mode, kind, object string, found bool, err error) {
	// A tree spells .pose/ paths in the layout its own declaration names:
	// that spelling is the one looked up, so an explicit layout-1 path keeps
	// verifying in a layout-1 tree whatever occupies the other spelling
	// (batch round 16 of pose-instance-path-resolver, P2-N7).
	spelled, err := tree.treeLayoutSpelling(rel)
	if err != nil {
		return "", "", "", false, err
	}
	// A layout-1 instance asking a layout-1 tree for a name with the shape
	// of a layout-2 path: when the tree holds that exact name, it is the
	// recorded file, as before the resolver (R4; batch round 23,
	// Resolver6TreeIdentity). A layout-2 instance reading history from
	// before its migration still reads the layout-1 file (P2-N7).
	// Its absence is absence, as before the resolver: the translated
	// spelling is not tried in its place (batch round 24, N2).
	if spelled != rel && spelled == LayoutV1Path(filepath.ToSlash(rel)) && InstanceLayoutVersion(tree.root) < LayoutVersion2 {
		return gitTreeEntryExact(tree.root, tree.commit, rel)
	}
	return gitTreeEntryExact(tree.root, tree.commit, spelled)
}

// treeLayoutSpelling is rel spelled in the layout commit's tree declares.
func (tree *releaseTree) treeLayoutSpelling(rel string) (string, error) {
	if OtherLayoutSpelling(rel) == rel {
		return rel, nil
	}
	if tree.layout != 0 {
		return SpellInLayout(rel, tree.layout), nil
	}
	v, err := treeLayoutVersion(tree.root, tree.commit)
	if err != nil {
		return "", err
	}
	if releaseObjectName.MatchString(tree.commit) {
		tree.layout = v
	}
	return SpellInLayout(rel, v), nil
}

// treeLayoutVersion reads the layout commit's tree declares in its own
// .pose/project.json: 1 when the file or the field is absent.
func treeLayoutVersion(root, commit string) (int, error) {
	return treeLayoutVersionWith(gitOutput, root, commit)
}

// Historical reads must observe the declaration through the same Git view
// as the file whose spelling it determines.
type treeGitOutput func(root string, args ...string) (string, error)

func treeLayoutVersionWith(git treeGitOutput, root, commit string) (int, error) {
	_, kind, object, found, err := gitTreeEntryExactWith(git, root, commit, layoutDeclarationRel)
	if err != nil {
		return 0, err
	}
	if !found {
		return LayoutVersion1, nil
	}
	if kind != "blob" {
		return 0, fmt.Errorf("pose: %s of commit %s is not a file", layoutDeclarationRel, commit)
	}
	raw, err := git(root, "cat-file", "blob", object)
	if err != nil {
		return 0, err
	}
	v := parseLayoutVersion([]byte(raw))
	if err := layoutVersionSupported(v); err != nil {
		return 0, fmt.Errorf("commit %s: %w", commit, err)
	}
	return v, nil
}

func gitTreeEntryExact(root, commit, rel string) (mode, kind, object string, found bool, err error) {
	return gitTreeEntryExactWith(gitOutput, root, commit, rel)
}

func gitTreeEntryExactWith(git treeGitOutput, root, commit, rel string) (mode, kind, object string, found bool, err error) {
	out, err := git(root, "ls-tree", "-z", commit, "--", rel)
	if err != nil {
		return "", "", "", false, err
	}
	meta, name, ok := strings.Cut(strings.TrimSuffix(out, "\x00"), "\t")
	fields := strings.Fields(meta)
	if !ok || len(fields) != 3 || name != rel {
		if strings.TrimSpace(out) != "" {
			return "", "", "", false, fmt.Errorf("pose: the tree entry of %s could not be read", rel)
		}
		// Nothing at the path. That is absence only when every directory above it is a tree: a link,
		// a file or a submodule in the place of an ancestor hides what is below it, and Git then
		// answers with nothing for the whole path.
		for dir := path.Dir(rel); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
			parentOut, perr := git(root, "ls-tree", "-z", commit, "--", dir)
			if perr != nil {
				return "", "", "", false, perr
			}
			parentMeta, parentName, parentOK := strings.Cut(strings.TrimSuffix(parentOut, "\x00"), "\t")
			parentFields := strings.Fields(parentMeta)
			if strings.TrimSpace(parentOut) == "" {
				continue // this level is not there either: keep climbing to the first that is
			}
			if !parentOK || len(parentFields) != 3 || parentName != dir {
				return "", "", "", false, fmt.Errorf("pose: the tree entry of %s could not be read", dir)
			}
			if parentFields[1] != "tree" {
				return "", "", "", false, fmt.Errorf("pose: %s of the tagged tree is not a directory (mode %s), so %s cannot be proven absent", dir, parentFields[0], rel)
			}
			break
		}
		return "", "", "", false, nil
	}
	return fields[0], fields[1], fields[2], true, nil
}

// gitBlobAt reads one regular file of a commit's tree; a path the tree proves is not there is
// os.ErrNotExist, and a link, a submodule or a directory in its place is an error: the bytes of a
// link are not the content of a file.
func gitBlobAt(root, commit, rel string) ([]byte, error) {
	return (&releaseTree{root: root, commit: commit}).gitBlobAt(rel)
}

func (tree *releaseTree) gitBlobAt(rel string) ([]byte, error) {
	mode, kind, object, found, err := tree.gitTreeEntry(rel)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, os.ErrNotExist
	}
	if kind != "blob" || (mode != "100644" && mode != "100755") {
		return nil, fmt.Errorf("pose: %s of the tagged tree is not a regular file (mode %s)", rel, mode)
	}
	out, err := gitOutput(tree.root, "cat-file", "blob", object)
	if err != nil {
		return nil, fmt.Errorf("pose: git cat-file %s: %w", rel, err)
	}
	return []byte(out), nil
}

// gitTreeNames lists the entries of one directory of a commit's tree. A directory the tree proves is
// not there is exists=false, which is not an error: a release with no fragments leaves no
// directory, and Git cannot version an empty one. A tree that cannot be read, and an entry that is
// not a directory, are errors.
func gitTreeNames(root, commit, dir string) (names []string, exists bool, err error) {
	return (&releaseTree{root: root, commit: commit}).gitTreeNames(dir)
}

func (tree *releaseTree) gitTreeNames(dir string) (names []string, exists bool, err error) {
	// The directory is spelled in the tagged tree's declared layout (P2-N7).
	dir, err = tree.treeLayoutSpelling(dir)
	if err != nil {
		return nil, false, err
	}
	_, kind, _, found, err := gitTreeEntryExact(tree.root, tree.commit, dir)
	if err != nil {
		return nil, false, err
	}

	if !found {
		return nil, false, nil
	}
	if kind != "tree" {
		return nil, true, fmt.Errorf("pose: %s of the tagged tree is a %s, not a directory", dir, kind)
	}
	out, err := gitOutput(tree.root, "ls-tree", "--name-only", "-z", tree.commit+":"+dir)
	if err != nil {
		return nil, true, err
	}
	for _, name := range strings.Split(out, "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	return names, true, nil
}

// releasePolicyAt reads the release policy the tagged tree held: the policy the cut was made
// under, not the one the project has today.
func releasePolicyAt(root, commit string) (ReleasePolicy, string, error) {
	return (&releaseTree{root: root, commit: commit}).releasePolicyAt()
}

func (tree *releaseTree) releasePolicyAt() (ReleasePolicy, string, error) {
	for _, rel := range []string{InstanceRel(tree.root, "policy/release.json"), InstanceRel(tree.root, "release-policy.json")} {
		raw, err := tree.gitBlobAt(rel)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return ReleasePolicy{}, rel, err
		}
		var policy ReleasePolicy
		if err := json.Unmarshal(raw, &policy); err != nil {
			return ReleasePolicy{}, rel, fmt.Errorf("invalid release policy: %w", err)
		}
		if policy.SchemaVersion != 1 {
			return ReleasePolicy{}, rel, fmt.Errorf("invalid release policy: schema_version must be 1")
		}
		return policy, rel, nil
	}
	return ReleasePolicy{}, "", os.ErrNotExist
}

// TagHoldsAdoptedReleasePolicy reports that the tree of tag holds a release policy that adopted
// governed releases. A tree that holds none is false; one whose policy cannot be read is an error.
func TagHoldsAdoptedReleasePolicy(root, tag string) (bool, error) {
	commit, _, err := ResolveReleaseTag(root, tag)
	if err != nil {
		return false, err
	}
	return tagCommitHoldsAdoptedReleasePolicy(root, commit)
}

func tagCommitHoldsAdoptedReleasePolicy(root, commit string) (bool, error) {
	policy, _, err := releasePolicyAt(root, commit)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return policy.AdoptedAt != "", nil
}

// ReadReleaseSnapshot reads the release from the tree its tag points at, never from the
// working tree: manifest, notes and frozen fragments are blobs of the tagged commit. A tag whose
// tree holds no manifest is refused whatever the working tree holds. The projections the
// manifest repeats are recomposed from the fragment blobs and the policy blob of that tree,
// not trusted because they agree with each other. It does not compare the tagged commit with
// any other: a later commit, provider evidence or the next cycle cannot make a correct cut
// stale.
func ReadReleaseSnapshot(root, tag string) (ReleaseSnapshot, error) {
	commit, annotated, err := ResolveReleaseTag(root, tag)
	if err != nil {
		return ReleaseSnapshot{Tag: tag}, err
	}
	return readReleaseSnapshotAtCommit(root, tag, commit, annotated)
}

// releaseSnapshots holds, per process, the snapshot read for a tag at a
// commit: a commit names its tree by content, so the snapshot read from it
// never changes. Every review bundle a governance check prepares reads every
// archived release through here, one git process per blob (spec
// pose-federated-proof-reads-each-input-once). Only a snapshot read whole,
// or one the commit lacks, is kept: a failing git read is asked again. Each
// reader receives its own copy.
var releaseSnapshots = newKeptCache[releaseSnapshotEntry](10000)

type releaseSnapshotEntry struct {
	encoded []byte
	err     error
}

func readReleaseSnapshotAtCommit(root, tag, commit string, annotated bool) (ReleaseSnapshot, error) {
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%t", filepath.Clean(root), tag, commit, annotated)
	var fresh *ReleaseSnapshot
	entry := releaseSnapshots.get(key, func() (releaseSnapshotEntry, bool) {
		snap, err := readReleaseSnapshotAtCommitUncached(root, tag, commit, annotated)
		fresh = &snap
		encoded, merr := json.Marshal(snap)
		// Kept only when the read was whole: an intact snapshot, or a commit
		// that holds no manifest. A snapshot with gaps may record a failing
		// git read, and is read again (review round 1, F2).
		keep := merr == nil && commit != "" && (err == nil && snap.Intact() || errors.Is(err, ErrReleaseSnapshotMissing))
		return releaseSnapshotEntry{encoded: encoded, err: err}, keep
	})
	if fresh != nil {
		return *fresh, entry.err
	}
	var snap ReleaseSnapshot
	if err := json.Unmarshal(entry.encoded, &snap); err != nil {
		return readReleaseSnapshotAtCommitUncached(root, tag, commit, annotated)
	}
	return snap, entry.err
}

func readReleaseSnapshotAtCommitUncached(root, tag, commit string, annotated bool) (ReleaseSnapshot, error) {
	tree := releaseTree{root: root, commit: commit}
	if commit == "" {
		return ReleaseSnapshot{Tag: tag}, fmt.Errorf("pose: release tag %s has no captured commit", tag)
	}
	snap := ReleaseSnapshot{Tag: tag, Commit: commit, Annotated: annotated}
	manifestPath := InstanceRel(root, "releases/") + tag + "/manifest.json"
	raw, err := tree.gitBlobAt(manifestPath)
	if errors.Is(err, os.ErrNotExist) {
		return snap, fmt.Errorf("%w: %s has no %s at %s", ErrReleaseSnapshotMissing, tag, manifestPath, commit[:12])
	}
	if err != nil {
		return snap, err
	}
	manifest, issues := ValidateReleaseManifestBytes(raw, tag)
	snap.Manifest, snap.Issues = manifest, issues
	snap.ManifestDigest = ReleaseDigest(string(raw))
	if manifest == nil || manifest.SchemaVersion != ReleaseManifestSchemaVersion {
		return snap, nil
	}
	gap := func(format string, args ...any) { snap.Gaps = append(snap.Gaps, fmt.Sprintf(format, args...)) }
	// The policies the cut was made under: the release policy and the changelog policy of the tagged
	// tree, held to their own contracts. A policy of today is never applied to a cut of yesterday.
	policy, policyPath, perr := tree.releasePolicyAt()
	policyKnown := false
	switch {
	case errors.Is(perr, os.ErrNotExist):
		gap("the tagged tree holds no release policy, so the manifest's policy digest cannot be tied to the policy of the cut")
	case perr != nil:
		gap("the release policy of the tagged tree (%s) could not be read: %v", policyPath, perr)
	default:
		if verr := ValidateReleasePolicy(policy); verr != nil {
			gap("the release policy of the tagged tree (%s) does not satisfy its contract: %v", policyPath, verr)
		} else if ReleaseDigest(policy) != manifest.PolicyDigest {
			gap("the manifest's policy digest is not the digest of the release policy of the tagged tree (%s)", policyPath)
		} else {
			policyKnown = true
		}
	}
	changelog, clErr := tree.changelogPolicyAt()
	if clErr != nil {
		gap("the changelog policy of the tagged tree could not be read: %v", clErr)
	}
	// Frozen fragments: each is a blob of the tagged tree, with the identity, category,
	// breaking flag, references and body the manifest repeats, at a path nothing else uses.
	frozen := map[string]string{}
	specs := map[string]bool{}
	for _, f := range manifest.Fragments {
		if other, dup := frozen[f.Path]; dup {
			gap("fragments %s and %s share the file %s", other, f.Spec, f.Path)
		}
		frozen[f.Path] = f.Spec
		if specs[f.Spec] {
			gap("fragment spec %s is frozen more than once", f.Spec)
		}
		specs[f.Spec] = true
		if clErr == nil && !changelog.ValidCategories()[f.Category] {
			gap("fragment %s has category %q, which the changelog policy of the tagged tree does not accept", f.Spec, f.Category)
		}
		blob, ferr := tree.gitBlobAt(InstanceRel(root, "changelogs/") + tag + "/" + f.Path)
		switch {
		case errors.Is(ferr, os.ErrNotExist):
			gap("fragment %s is missing from the tagged tree", f.Spec)
			continue
		case ferr != nil:
			gap("fragment %s could not be read from the tagged tree: %v", f.Spec, ferr)
			continue
		case ReleaseDigest(string(blob)) != f.Digest:
			gap("fragment %s differs from the digest the manifest froze", f.Spec)
			continue
		}
		fm, body := SplitFrontmatter(string(blob))
		body = strings.TrimSpace(stripHTMLComments(body))
		switch {
		case strings.TrimSpace(fm["spec"]) != f.Spec:
			gap("fragment %s names spec %q in the tagged tree", f.Spec, strings.TrimSpace(fm["spec"]))
		case strings.TrimSpace(fm["category"]) == "" || strings.TrimSpace(fm["category"]) != f.Category:
			gap("fragment %s has category %q in the tagged tree, the manifest says %q", f.Spec, strings.TrimSpace(fm["category"]), f.Category)
		case (fm["breaking"] == "true") != f.Breaking:
			gap("fragment %s differs from the manifest in its breaking flag", f.Spec)
		case fm["refs"] != f.Refs:
			gap("fragment %s differs from the manifest in its references", f.Spec)
		case body == "":
			gap("fragment %s has no body in the tagged tree", f.Spec)
		case body != f.Body:
			gap("fragment %s differs from the manifest in its body", f.Spec)
		}
	}
	names, exists, lerr := tree.gitTreeNames(InstanceRel(root, "changelogs/") + tag)
	switch {
	case lerr != nil:
		gap("the fragments of the tagged tree could not be listed: %v", lerr)
	case !exists && len(manifest.Fragments) > 0:
		gap("the tagged tree holds no fragment directory, the manifest freezes %d", len(manifest.Fragments))
	default:
		sort.Strings(names)
		for _, name := range names {
			if _, ok := frozen[name]; !ok {
				gap("the tagged tree holds fragment %s that the manifest does not freeze", name)
			}
		}
	}
	// Notes: the blob is the rendering of the frozen fragments under the changelog policy of the
	// cut, not whatever text its digest was recomputed for.
	notes, err := tree.gitBlobAt(InstanceRel(root, "changelogs/") + tag + ".md")
	switch {
	case errors.Is(err, os.ErrNotExist):
		gap("canonical notes are missing from the tagged tree")
	case err != nil:
		gap("canonical notes could not be read from the tagged tree: %v", err)
	case ReleaseDigest(string(notes)) != manifest.NotesDigest:
		gap("canonical notes digest differs from the manifest in the tagged tree")
	case clErr == nil:
		if ok, limit := NotesAreTheRendering(string(notes), manifest.Version, manifest.Fragments, changelog); !ok {
			gap("the canonical notes of the tagged tree are not the rendering of the fragments the manifest froze")
		} else if limit != "" {
			snap.Limits = append(snap.Limits, limit)
		}
	}
	// Version evidence: the file of the tagged tree that holds the version, read the way the
	// policy of the cut says to read it.
	if g, limit := tree.snapshotVersionEvidence(manifest, policy, policyKnown); g != "" {
		snap.Gaps = append(snap.Gaps, g)
	} else if limit != "" {
		snap.Limits = append(snap.Limits, limit)
	}
	return snap, nil
}

func (tree *releaseTree) changelogPolicyAt() (ChangelogPolicy, error) {
	raw, err := tree.gitBlobAt(InstanceRel(tree.root, "policy/changelog.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		return ChangelogPolicy{SchemaVersion: 1, Categories: DefaultChangelogCategories()}, nil
	case err != nil:
		return ChangelogPolicy{}, err
	}
	return ParseChangelogPolicy(raw)
}

// snapshotVersionEvidence re-verifies the version a manifest recorded against the file of the
// tagged tree that holds it, read the way the release policy of that tree says to read it. The
// evidence must name the source and the kind the policy names (or the engine's own version file
// when the policy names none); the file must be there; a text or JSON source is read and must say
// the version of the release. What cannot be recomputed is a limit, and only that.
func (tree *releaseTree) snapshotVersionEvidence(manifest *ReleaseManifest, policy ReleasePolicy, policyKnown bool) (gap, limit string) {
	source, kind, value := manifest.VersionEvidence["source"], manifest.VersionEvidence["kind"], manifest.VersionEvidence["value"]
	if source == "" {
		return "the manifest records no version source", ""
	}
	if !policyKnown {
		return "", "the version evidence was not tied to the release policy of the cut, which could not be verified"
	}
	if policy.VersionSource != nil {
		if filepath.ToSlash(filepath.Clean(policy.VersionSource.Path)) != source || policy.VersionSource.Kind != kind {
			return "the version evidence names a source or kind other than the version_source of the release policy of the tagged tree", ""
		}
	} else if source != EngineVersionFile || kind != "" {
		return "the release policy of the tagged tree declares no version_source, and the version evidence names a source other than the engine's own version file", ""
	}
	raw, err := tree.gitBlobAt(source)
	if errors.Is(err, os.ErrNotExist) {
		return "version source " + source + " is missing from the tagged tree", ""
	}
	if err != nil {
		return "version source " + source + " could not be read from the tagged tree: " + err.Error(), ""
	}
	if policy.VersionSource == nil {
		// The engine's own version file is a Go source that holds the number in code.
		return "", "the version evidence is the engine's own version file: it exists in the tagged tree and its value was not re-read"
	}
	got, err := parseReleaseVersionSource(raw, *policy.VersionSource)
	if err != nil {
		return "version source " + source + " in the tagged tree is not readable: " + err.Error(), ""
	}
	if got != value || got != manifest.Version {
		return fmt.Sprintf("the tagged tree's version source says %s, the manifest recorded %s for %s", got, value, manifest.Version), ""
	}
	return "", ""
}

// gitCommandError keeps the exit status of a failed git command, so a caller can tell "there is
// no such thing" (an exit status Git documents) from "Git could not answer".
type gitCommandError struct {
	Op     string
	Stderr string
	Err    error
}

func (e *gitCommandError) Error() string {
	return "pose: git " + e.Op + ": " + strings.TrimSpace(e.Stderr+" "+e.Err.Error())
}
func (e *gitCommandError) Unwrap() error { return e.Err }
