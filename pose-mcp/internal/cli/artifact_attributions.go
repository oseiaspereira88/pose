package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

const attributionNamespace = "pose-retroactive-attribution"

type attributionManifest struct {
	SchemaVersion int                 `json:"schema_version"`
	Project       string              `json:"project"`
	Signer        string              `json:"signer"`
	Baseline      string              `json:"baseline"`
	Records       []attributionRecord `json:"records"`
}

type attributionRecord struct {
	Spec     string                 `json:"spec"`
	Base     string                 `json:"base"`
	Head     string                 `json:"head"`
	Witness  string                 `json:"witness"`
	Observed posemodel.ObservedPath `json:"observed"`
	// WitnessAction, when set, is the action the witness commit made on the
	// path, where the range folds it into another (a path deleted and
	// recreated reads as modified over the range) (batch review F6).
	WitnessAction string `json:"witness_action,omitempty"`
	Reason        string `json:"reason"`
}

type attributionKey struct {
	spec, base, head string
	observed         posemodel.ObservedPath
}

// applyArtifactAttributions changes the disposition of one exact finding.
// Keep claims, observed changes and the sealed provenance digest intact.
func applyArtifactAttributions(files posemodel.Files, root string, specs []posemodel.Spec, graph *posemodel.DeliveryIntegrityGraph) error {
	name := posemodel.ArtifactAttributionManifest
	raw, err := posemodel.ReadArtifactAttributionFileIn(files, root, false)
	if errors.Is(err, os.ErrNotExist) {
		absent, proofErr := posemodel.ProvenAbsentIn(files, filepath.Join(root, name))
		if proofErr == nil && absent {
			absent, proofErr = posemodel.ProvenAbsentIn(files, filepath.Join(root, name+".sig"))
			if proofErr == nil && absent {
				return nil
			}
			return fmt.Errorf("retroactive attribution: manifest missing beside signature")
		}
	}
	if err != nil {
		return fmt.Errorf("retroactive attribution: read manifest: %w", err)
	}
	sig, err := posemodel.ReadArtifactAttributionFileIn(files, root, true)
	if err != nil {
		return fmt.Errorf("retroactive attribution: read signature: %w", err)
	}
	var manifest attributionManifest
	if err := posemodel.DecodeStrictJSON(raw, &manifest); err != nil {
		return fmt.Errorf("retroactive attribution: invalid manifest: %w", err)
	}
	project, err := (posemodel.Store{Root: root, FS: files}).WriteProjectID()
	if err != nil || manifest.SchemaVersion != 1 || manifest.Project != project || !fullAttributionCommit(manifest.Baseline) || len(manifest.Records) == 0 || len(manifest.Records) > 128 {
		return fmt.Errorf("retroactive attribution: invalid project, baseline, schema or record count")
	}
	policy, err := posemodel.LoadActionPolicyIn(files, root)
	if err != nil {
		return fmt.Errorf("retroactive attribution: read maintainer policy: %w", err)
	}
	if !strings.HasPrefix(manifest.Signer, "human:") || !slices.Contains(policy.RolesOf(manifest.Signer), "maintainer") {
		return fmt.Errorf("retroactive attribution: signer must be an explicit human maintainer")
	}
	signature, err := posemodel.VerifySSHSignature(string(sig), attributionNamespace, raw)
	if err != nil {
		return fmt.Errorf("retroactive attribution: %w", err)
	}
	owner, registered := policy.KeyOwner(signature.Key.Fingerprint())
	if !registered || owner != manifest.Signer {
		return fmt.Errorf("retroactive attribution: signing key is not registered to the maintainer")
	}
	records, err := verifyAttributionHistory(files, root, specs, manifest)
	if err != nil {
		return err
	}
	sets := make(map[string]posemodel.ChangeSet, len(graph.ChangeSets))
	for _, set := range graph.ChangeSets {
		sets[set.ID] = set
	}
	for i, finding := range graph.Findings {
		if finding.Code != "undeclared" {
			continue
		}
		set := sets[finding.ChangeSet]
		var match posemodel.ObservedPath
		count := 0
		for _, observed := range set.Paths {
			if firstObservedCLIPath(observed) == finding.Path {
				match = observed
				count++
			}
		}
		// The graph finding stores the first path. An ambiguous first path
		// cannot identify the exact action the maintainer authorized.
		key := attributionKey{set.Spec, set.ResolvedBase, set.ResolvedHead, match}
		if record, ok := records[key]; ok && count == 1 {
			graph.Findings[i] = posemodel.NewDeliveryIntegrityFinding(
				"retroactive-attribution", "info", finding.Spec, finding.Path, finding.ChangeSet,
				fmt.Sprintf("historical attribution signed by %s (%s), witness %s: %s", manifest.Signer, signature.Key.Fingerprint(), record.Witness, record.Reason),
				"see "+name,
			)
		}
	}
	sort.Slice(graph.Findings, func(i, j int) bool { return graph.Findings[i].ID < graph.Findings[j].ID })
	input := fmt.Sprintf("%s\x00%x\x00%x", graph.InputDigest, sha256.Sum256(raw), sha256.Sum256(sig))
	graph.InputDigest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(input)))
	return nil
}

func verifyAttributionHistory(files posemodel.Files, root string, specs []posemodel.Spec, manifest attributionManifest) (map[attributionKey]attributionRecord, error) {
	if _, err := gitOutputBoundedIn(files, root, 4096, "merge-base", "--is-ancestor", manifest.Baseline, "HEAD"); err != nil {
		return nil, fmt.Errorf("retroactive attribution: baseline is outside current Git history: %w", err)
	}
	known := make(map[string]bool, len(specs))
	for _, spec := range specs {
		known[spec.Slug] = spec.Status == "done"
	}
	records := make(map[attributionKey]attributionRecord, len(manifest.Records))
	ranges := map[[2]string][]string{}
	witnesses := map[string][]posemodel.ObservedPath{}
	for index, record := range manifest.Records {
		key := attributionKey{record.Spec, record.Base, record.Head, record.Observed}
		_, duplicate := records[key]
		// Each failure names its record and field (batch review F5).
		field := ""
		switch {
		case !known[record.Spec]:
			field = "spec (not a done spec)"
		case duplicate:
			field = "observed (a duplicate record)"
		case !fullAttributionCommit(record.Base):
			field = "base (not a full commit id)"
		case !fullAttributionCommit(record.Head):
			field = "head (not a full commit id)"
		case !fullAttributionCommit(record.Witness):
			field = "witness (not a full commit id)"
		case strings.TrimSpace(record.Reason) == "" || len(record.Reason) > 1024:
			field = "reason (empty or longer than 1024 bytes)"
		case strings.IndexFunc(record.Reason, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0:
			// Control characters, CR and LF included, are refused (batch
			// review F4).
			field = "reason (holds a control character)"
		case record.WitnessAction != "" && record.WitnessAction != "added" && record.WitnessAction != "deleted" && record.WitnessAction != "modified":
			field = "witness_action (not added, deleted or modified)"
		}
		if field != "" {
			return nil, &attributionRecordError{Index: index, Spec: boundedAttributionText(record.Spec), Field: field}
		}
		bounds := [2]string{record.Base, record.Head}
		commits, present := ranges[bounds]
		if !present {
			if _, err := gitOutputBoundedIn(files, root, 4096, "merge-base", "--is-ancestor", record.Head, manifest.Baseline); err != nil {
				return nil, fmt.Errorf("retroactive attribution: range is outside baseline: %w", err)
			}
			raw, err := gitOutputBoundedIn(files, root, 4*1024*1024, "rev-list", posemodel.ChangeSetRange(record.Base, record.Head), "--")
			if err != nil {
				return nil, fmt.Errorf("retroactive attribution: read historical range: %w", err)
			}
			commits = strings.Fields(string(raw))
			ranges[bounds] = commits
		}
		if !slices.Contains(commits, record.Witness) {
			return nil, fmt.Errorf("retroactive attribution: witness is outside range for %s", record.Spec)
		}
		paths, present := witnesses[record.Witness]
		if !present {
			raw, err := gitOutputBoundedIn(files, root, 4*1024*1024, "diff-tree", "--root", "-m", "--no-commit-id", "--name-status", "-z", "-M", "-r", record.Witness, "--")
			if err != nil {
				return nil, fmt.Errorf("retroactive attribution: read witness: %w", err)
			}
			paths, err = parseGitNameStatusNUL(raw)
			if err != nil {
				return nil, fmt.Errorf("retroactive attribution: invalid witness diff: %w", err)
			}
			witnesses[record.Witness] = paths
		}
		witnessed := record.Observed
		if record.WitnessAction != "" {
			witnessed = posemodel.ObservedPath{Action: record.WitnessAction, Path: record.Observed.Path}
		}
		if !slices.Contains(paths, witnessed) {
			return nil, fmt.Errorf("retroactive attribution: witness did not make the exact action and path for %s", record.Spec)
		}
		records[key] = record
	}
	return records, nil
}

func fullAttributionCommit(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// attributionRecordError names the manifest record and field that are not
// valid, with bounded context (batch review F5).
type attributionRecordError struct {
	Index int    `json:"record"`
	Spec  string `json:"spec"`
	Field string `json:"field"`
}

func (e *attributionRecordError) Error() string {
	return fmt.Sprintf("retroactive attribution: record %d (spec %q) is not valid: %s", e.Index, e.Spec, e.Field)
}

func boundedAttributionText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '?'
		}
		return r
	}, s)
	if len(s) > 128 {
		s = s[:128]
	}
	return s
}
