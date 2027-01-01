package pose

import (
	"path"
	"regexp"
	"slices"
	"strconv"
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
	{"project", "authoring", "specs roadmaps adr changelogs project/vision.json"},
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
	// PublishIn writes .<target>.<uint64>.tmp next to its destination.
	// A matching name alone never establishes ownership or a dead writer.
	file := path.Base(rel)
	if strings.HasSuffix(file, ".tmp") {
		if !strings.HasPrefix(file, ".") {
			return unknownStorage, ""
		}
		stem := strings.TrimSuffix(file[1:], ".tmp")
		i := strings.LastIndexByte(stem, '.')
		if i > 0 && path.Clean(rel) == rel && stem[:i] != "." && stem[:i] != ".." {
			if _, err := strconv.ParseUint(stem[i+1:], 10, 64); err == nil {
				dest, _ := storageTarget(layout, path.Join(path.Dir(rel), stem[:i]))
				if dest != unknownStorage && dest != privateStorage && dest.Custody() != localRecord {
					return StorageKind{dest.Family, "publication-staging", dest.Producer}, ""
				}
			}
		}
		return unknownStorage, ""
	}
	return storageTarget(layout, rel)
}

func storageTarget(layout int, rel string) (StorageKind, string) {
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
	if first == "review-private" || first == "private-evidence" {
		return privateStorage, ""
	}
	if strings.HasSuffix(name, ".lock") || strings.Contains("/"+name+"/", "/.locks/") {
		return StorageKind{"private", "live-lock", "local"}, ""
	}
	if strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key") {
		return StorageKind{"private", "personal-key", "local"}, ""
	}
	if first == "reports" && strings.HasPrefix(rest, "history/") {
		return StorageKind{"knowledge", "report-history", "workflow"}, ""
	}
	switch first {
	case ".locks", "locks", "keys", ".local":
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
	if path.Base(name) == ".gitkeep" {
		// Keeps a collection in Git. Anywhere else the name says nothing.
		if k, ok := storageKinds[first]; ok && nested && !strings.Contains(first, ".") {
			return StorageKind{k.Family, "placeholder", "install"}, ""
		}
		return unknownStorage, ""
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

// StorageClass describes the producer's initial promise. None of these
// values alone demonstrates that an artifact can be removed.
type StorageClass string

const (
	StoragePermanent   StorageClass = "permanent"
	StorageProbative   StorageClass = "probative"
	StorageOperational StorageClass = "operational"
	StorageTemporary   StorageClass = "temporary"
	StorageDerived     StorageClass = "derived"
	StorageUnknown     StorageClass = "unknown"
)

// StorageCustody is descriptive. Producer and allowed family are on StorageKind.
// The source, readers and retention event concern the type, never file mtime.
type StorageCustody struct {
	Class            StorageClass `json:"class"`
	Source           string       `json:"source"`
	Sensitivity      string       `json:"sensitivity"`
	Consumers        string       `json:"consumers"`
	Git              string       `json:"git"`
	Promotion        string       `json:"promotion"`
	Clock            string       `json:"clock"`
	ReleaseCondition string       `json:"release_condition"`
}

var (
	durableRecord    = StorageCustody{StoragePermanent, "canonical-record", "project", "discovery,review,history", "tracked", "already-durable", "none", "preserve-identity-and-revisions"}
	proofRecord      = StorageCustody{StorageProbative, "original-evidence", "sensitive", "review,closeout,history", "tracked", "already-evidence", "none", "preserve-original-guarantee"}
	checkpointRecord = StorageCustody{StorageOperational, "operation", "sensitive", "resume,diagnostics", "producer-policy", "before-evidence-reference", "confirmed-terminal-event", "terminal-unreferenced-no-owner-or-resume"}
	localRecord      = StorageCustody{StorageOperational, "local-owner", "private", "owner", "local-only", "never-export", "none", "outside-collection"}
	projectionRecord = StorageCustody{StorageDerived, "generation-inputs", "project", "discovery,verification", "generation-policy", "before-evidence-reference", "superseded-generation", "reproducible-and-no-pins-or-readers"}
	cacheRecord      = StorageCustody{StorageDerived, "canonical-inputs", "private", "local-reader", "local-only", "never-export", "superseded-entry", "reproducible-and-no-reader"}
	stagingRecord    = StorageCustody{StorageTemporary, "writer", "private", "publisher", "local-only", "publish-as-target", "writer-terminated", "verified-writer-and-no-reader"}
	unknownRecord    = StorageCustody{StorageUnknown, "unresolved", "private", "unknown", "preserve", "unresolved", "none", "outside-collection"}
)

// One entry per producer type. Keep explicit membership: adding a writer
// to a family with a different lifetime must fail the catalogue test.
func (k StorageKind) Custody() StorageCustody {
	switch k.Type {
	case "layout-barrier", "schema-version", "LICENSE", "NOTICE", "README.md", "project.json",
		"placeholder", "vision.json", "specs", "spec-amendments", "roadmaps", "adr", "changelogs", "archive", "relocations",
		"policy", "rules", "workflows", "templates", "review-profiles", "docs.json", "audit-redaction.yaml",
		"validation-matrix.json", "module-metadata.json", "extensions.lock.json", "task-map.json",
		"transfers", "migrations", "knowledge", "contributions", "feedback", "actions", "releases", "public":
		return durableRecord
	case "starts", "review-attempts", "review-bundles", "review-attestations", "review-conclusions",
		"review-runs", "review-run-ledger", "review-run-proofs", "review-attribution-supplements",
		"review-ledgers", "reviews", "review-closeouts", "review-triage", "adjudications", "events", "parity",
		"docs-review.jsonl", "capability-history", "assessments", "generation.json", "report-history",
		"bundle", "attestation", "conclusion", "transcript", "events.ndjson", "record.json", "witness.json", "proof":
		return proofRecord
	case "closeout-plans", "review-continuations", "delegate-runs", "investigations", "reports", "results", "state", "continuous-closeout.json", "pose-validate.log":
		return checkpointRecord
	case "telemetry.json", "restricted", "live-lock", "personal-key":
		return localRecord
	case "cache", "bin":
		return cacheRecord
	case "capabilities":
		v := projectionRecord
		v.Source = "assessment"
		return v
	case "publication-staging":
		return stagingRecord
	}
	if k.Producer == "index" && slices.Contains(IndexGenerationFiles, strings.TrimPrefix(k.Type, "snapshot-")) {
		v := projectionRecord
		if strings.HasPrefix(k.Type, "snapshot-") {
			v.Git = "local-generation"
		}
		return v
	}
	return unknownRecord
}

// BeforeEvidenceReference determines the obligation the publisher must
// satisfy before sealing a link. An inventory observation is never a seal.
// The caller must preserve the promoted record before publishing the link.
func (k StorageKind) BeforeEvidenceReference() (StorageCustody, bool) {
	c := k.Custody()
	switch c.Promotion {
	case "already-evidence", "already-durable":
		return c, true
	case "before-evidence-reference":
		return proofRecord, true
	}
	return c, false
}
