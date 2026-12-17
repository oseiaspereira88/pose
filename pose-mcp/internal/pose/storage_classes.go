package pose

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// StorageKind describes an observation, never permission to move or remove a
// file. The producer is the subsystem responsible for the format, independent
// of which frontend invoked it. Only catalogue literals reach the report.
type StorageKind struct {
	Family   string `json:"family"`
	Type     string `json:"type"`
	Producer string `json:"producer"`
}

type storageRule struct {
	family, producer, names string
}

// Names use the logical (layout 1) vocabulary. An exact filename wins over
// its collection. New collections have to opt in, including new layout moves.
var storageRules = []storageRule{
	{"instance", "install", "project.json schema-version LICENSE NOTICE README.md"},
	{"project", "authoring", "specs roadmaps adr changelogs"},
	{"project", "assessment", "capabilities assessments"},
	{"project", "archive", "archive relocations"},
	{"governance", "install", "policy rules workflows templates review-profiles docs.json audit-redaction.yaml indexes/validation-matrix.json indexes/module-metadata.json indexes/extensions.lock.json"},
	{"execution", "workflow", "starts actions investigations transfers closeout-plans"},
	{"execution", "review", "review-attempts review-continuations"},
	{"execution", "delegate", "delegate-runs"},
	{"evidence", "review", "review-bundles review-attestations review-conclusions review-runs review-run-ledger review-run-proofs review-attribution-supplements review-ledgers reviews review-closeouts review-triage adjudications"},
	{"evidence", "audit", "events parity docs-review.jsonl"},
	{"delivery", "release", "releases public"},
	{"delivery", "validation", "results"},
	{"knowledge", "knowledge", "reports feedback contributions knowledge state"},
	{"index", "index", "indexes/generation.json"},
	{"index", "task-map", "indexes/task-map.json"},
	{"cache", "install", "bin"},
	{"cache", "cache", "cache"},
	{"instance", "migration", "migrations"},
	{"instance", "runtime", "telemetry.json continuous-closeout.json pose-validate.log"},
}

func buildStorageKinds(rules []storageRule) (map[string]StorageKind, bool) {
	m := make(map[string]StorageKind)
	for _, r := range rules {
		for _, name := range strings.Fields(r.names) {
			if _, ok := m[name]; ok {
				return nil, false
			}
			m[name] = StorageKind{r.family, path.Base(name), r.producer}
		}
	}
	return m, true
}

var storageKinds, _ = buildStorageKinds(storageRules)
var unknownStorage = StorageKind{"unknown", "unknown", "unknown"}
var privateStorage = StorageKind{"private", "restricted", "local"}
var storageBundleRE = regexp.MustCompile(`^rvb-[0-9a-f]{16}$`)
var storageRunRE = regexp.MustCompile(`^rrn-[0-9a-f]{16}$`)
var storageGenerationRE = regexp.MustCompile(`^gen-[0-9a-f]{16}$`)

// StorageArtifact accepts a project-relative regular file. The scanner
// filters special entries before classification. Scope is joined internally
// to a public spec, never taken verbatim from an arbitrary directory.
func StorageArtifact(layout int, rel string) StorageKind {
	k, _ := storageArtifact(layout, rel)
	return k
}

func storageArtifact(layout int, rel string) (StorageKind, string) {
	if (layout != 1 && layout != 2) || path.Clean(rel) != rel || strings.Contains(rel, "\\") || !strings.HasPrefix(rel, storageRoot+"/") {
		return unknownStorage, ""
	}
	if layout == 2 && !strings.Contains(strings.TrimPrefix(rel, storageRoot+"/"), "/") && isLayoutMarkerPath(rel) {
		return StorageKind{"instance", "layout-barrier", "migration"}, ""
	}
	if SpellInLayout(rel, layout) != rel {
		return unknownStorage, ""
	}
	name := LayoutV1Name(rel)
	first, rest, nested := strings.Cut(name, "/")
	switch first {
	case "review-private", "private-evidence", ".locks", "locks", "keys", ".local":
		return privateStorage, ""
	case "evidence":
		return storageEvidence(strings.Split(rest, "/"))
	case "indexes":
		parts := strings.Split(rest, "/")
		if len(parts) == 1 && slices.Contains(IndexGenerationFiles, rest) {
			return StorageKind{"index", rest, "index"}, ""
		}
		if len(parts) == 3 && parts[0] == "generations" && storageGenerationRE.MatchString(parts[1]) && slices.Contains(IndexGenerationFiles, parts[2]) {
			return StorageKind{"index", "snapshot-" + parts[2], "index"}, ""
		}
	}
	if k, ok := storageKinds[name]; ok && (strings.Contains(path.Base(name), ".") || k.Family == "instance") {
		return k, ""
	}
	k, ok := storageKinds[first]
	if !ok || !nested || strings.Contains(first, ".") {
		return unknownStorage, ""
	}
	if first == "specs" {
		if slug, ok := strings.CutSuffix(rest, ".amendments.jsonl"); ok && !strings.Contains(slug, "/") {
			k.Type = "spec-amendments"
			return k, "spec:" + specFilenameSlug(slug)
		}
		if slug, ok := strings.CutSuffix(rest, "/amendments.jsonl"); ok && !strings.Contains(slug, "/") {
			k.Type = "spec-amendments"
			return k, "spec:" + specFilenameSlug(slug)
		}
		if !strings.HasSuffix(rest, ".md") {
			return unknownStorage, ""
		}
		return k, "spec:" + specFilenameSlug(strings.TrimSuffix(strings.SplitN(rest, "/", 2)[0], ".md"))
	}
	if first == "roadmaps" && !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".md") {
		return k, "roadmap:" + strings.TrimSuffix(rest, ".md")
	}
	if first == "knowledge" && !strings.HasSuffix(rest, ".md") {
		return unknownStorage, ""
	}
	if first == "capabilities" && rest == "history.jsonl" {
		k.Type = "capability-history"
	}
	return k, ""
}

// Evidence keyed by scope has no layout-1 counterpart. Never use the
// basename as a kind: a session can contain arbitrary operator filenames.
func storageEvidence(p []string) (StorageKind, string) {
	if len(p) < 4 {
		return unknownStorage, ""
	}
	scope := ""
	switch p[0] {
	case "spec", "roadmap":
		scope = p[0] + ":" + p[1]
		p = p[2:]
	case "milestone":
		if len(p) < 5 || ValidateSlug(p[2]) != nil {
			return unknownStorage, ""
		}
		scope = "milestone:" + p[1] + "/" + p[2]
		p = p[3:]
	default:
		return unknownStorage, ""
	}
	if !storageBundleRE.MatchString(p[0]) {
		return unknownStorage, ""
	}
	kind := ""
	switch {
	case len(p) == 2 && p[1] == "bundle.json":
		kind = "bundle"
	case len(p) == 3 && p[1] == "attestations" && strings.HasPrefix(p[2], "rva-") && strings.HasSuffix(p[2], ".json"):
		kind = "attestation"
	case len(p) == 3 && p[1] == "conclusions" && strings.HasSuffix(p[2], ".json") && storageRunRE.MatchString(strings.TrimSuffix(p[2], ".json")):
		kind = "conclusion"
	case len(p) >= 4 && p[1] == "runs" && storageRunRE.MatchString(p[2]):
		if len(p) == 4 {
			switch p[3] {
			case "transcript", "events.ndjson", "record.json", "witness.json":
				kind = p[3]
			}
		} else if len(p) == 5 && p[3] == "proofs" && strings.HasPrefix(p[4], "rrp-") && strings.HasSuffix(p[4], ".json") {
			kind = "proof"
		}
	}
	if kind == "" {
		return unknownStorage, ""
	}
	return StorageKind{"evidence", kind, "review"}, scope
}

var storageRoot = path.Dir(layoutDeclarationRel)
