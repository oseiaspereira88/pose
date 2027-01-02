package cli

// Module-metadata seeding from discovered stacks (spec
// pose-stack-detection-consolidation, github.com/oseiaspereira88/pose
// issue #21). A fresh `pose install`/`pose init` previously left
// `.pose/indexes/module-metadata.json` at its neutral, empty template
// (spec pose-scaffold-index-template-neutralization) with no path forward
// to the target repository's actual modules — `scanModules` already
// discovers modules recursively into `repo-map.json` on every `pose
// index`, but nothing ever connected that discovery to module-metadata.json,
// which stayed static until hand-edited.
//
// This reuses discoverValidationModules (already recursive, already covers
// the node/go/rust/java/python/dotnet manifest union, already the source
// `pose init --wizard` uses for validation-matrix.json) rather than adding
// a fifth scanner — consolidating onto the widest-coverage existing walk
// instead of hand-rolling a new one.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// computedIndexFiles are the `.pose/indexes/*.json` files `cmdIndex` itself
// (re)computes from the target's own current state on every run. The
// embedded scaffold ships a neutral empty-shell placeholder for each
// (distpolicy.NeutralIndexTemplates) — the seed step below writes that
// placeholder when absent, purely so a consumer never sees a missing file;
// it is never the final content. See seedAbsentInstanceConfig.
var computedIndexFiles = map[string]bool{
	"repo-map.json":           true,
	"services.json":           true,
	"packages.json":           true,
	"spec-graph.json":         true,
	"roadmaps.json":           true,
	"delivery-integrity.json": true,
	"releases.json":           true,
}

// seedAbsentInstanceConfig seeds every engine-owned config file a fresh
// instance needs that is currently absent: `.pose/indexes/*.json`,
// module-metadata's discovered modules, and `.pose/policy`/`.pose/
// review-profiles`. Every step is additive-only — an existing file is never
// touched — so it is safe to call unconditionally on both `pose install`
// (always) and `pose update` (with or without --force): skipping it on a
// plain update was the root cause of an instance whose refreshed
// AGENTS.md/POSE.md already reference these subsystems while nothing had
// ever seeded them, so it reported "Result: SUCCESS" and then failed its own
// very next `pose check --strict` with broken references that `pose doctor`
// did not catch (spec pose-upgrade-path-audit-fixes).
func seedAbsentInstanceConfigIn(files posemodel.Files, dist fs.FS, target string, log func(english, portuguese string, a ...any)) {
	seededComputedIndex := false
	err := posemodel.WithSingleGovernanceWriteGuard(posemodel.ProjectRead{Root: target, FS: files}, "stack.seed", posemodel.GuardedFiles(func(root string, guarded posemodel.Files) error {
		seededComputedIndex = seedAbsentInstanceConfigGuardedIn(guarded, dist, root, log)
		return nil
	}))
	if err != nil {
		updatePhaseFailure(files, log, "stack configuration seeding", err)
		return
	}
	if seededComputedIndex {
		// Seeding can establish a previously undeclared project identity.
		// Index generation must select that current identity and acquire its
		// own exact material-root vector, after releasing the seeding lease.
		// Its normal capture, revalidation and publication protocol still runs.
		seedComputedIndexesIn(files, target, log)
	}
}

func seedAbsentInstanceConfigGuardedIn(files posemodel.Files, dist fs.FS, target string, log func(english, portuguese string, a ...any)) bool {
	idxEntries, _ := fs.ReadDir(dist, ".pose/indexes")
	_ = files.MkdirAll(posemodel.InstancePath(target, "indexes"), 0o755)
	seededComputedIndex := false
	for _, e := range idxEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		dst := filepath.Join(posemodel.InstancePath(target, "indexes"), e.Name())
		if _, err := files.Stat(dst); err == nil {
			continue
		}
		if err := copyFileIn(files, dist, ".pose/indexes/"+e.Name(), dst, 0o644); err == nil {
			log("index (seed): %s", "índice (semente): %s", e.Name())
			if computedIndexFiles[e.Name()] {
				seededComputedIndex = true
			}
		}
	}

	// Discover this repository's actual modules and merge them into
	// module-metadata.json (spec pose-stack-detection-consolidation) —
	// additive only, never overwrites an existing entry.
	seedModuleMetadataFromDiscoveryIn(files, target, log)

	// An instance installed before .pose/project.json existed already
	// declared its identity in .mcp.json or AGENTS.md; record that one, never
	// the directory name, which is only a fallback (spec
	// pose-project-identity-file).
	if id, source := declaredProjectIdentityIn(files, target); id != "" {
		if written, err := posemodel.WriteProjectFileIn(files, target, id, ""); err == nil && written {
			log("project identity (seed): %s from %s → .pose/project.json", "identidade do projeto (semente): %s de %s → .pose/project.json", id, source)
		}
	}

	// Seed governed configuration contracts for a fresh repository. These
	// are user-owned after installation, so reruns never overwrite them;
	// engine defaults still need to exist for direct adoption of review
	// bundles and the validation/delivery policies they consume.
	for _, dir := range []string{".pose/policy", ".pose/review-profiles"} {
		entries, _ := fs.ReadDir(dist, dir)
		_ = files.MkdirAll(filepath.Join(target, filepath.FromSlash(dir)), 0o755)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			dst := filepath.Join(target, filepath.FromSlash(dir), e.Name())
			if _, err := files.Stat(dst); err == nil {
				continue
			}
			if err := copyFileIn(files, dist, dir+"/"+e.Name(), dst, 0o644); err == nil {
				log("config (seed): %s/%s", "configuração (semente): %s/%s", dir, e.Name())
			}
		}
	}

	// Migrate existing review policy / profiles from v1 to v2 if present
	migrateInstanceReviewPolicyIn(files, dist, target, log)
	migrateDelegationPolicyIn(files, target, log)
	stampContractAdoptionIn(files, target, files.Now().UTC(), log)
	stampChangelogAdoptionIn(files, target, files.Now().UTC(), log)
	return seededComputedIndex
}

func seedComputedIndexesIn(files posemodel.Files, target string, log func(english, portuguese string, a ...any)) {
	// The neutral placeholders just seeded above for repo-map.json,
	// spec-graph.json, delivery-integrity.json etc. are honestly empty, not
	// this target's real state — cmdIndex is the one thing that computes
	// them correctly, and policy/review-profiles (just seeded) are what it
	// needs to do that. `pose install` already called cmdIndex again a few
	// steps after this either way; this closes the same gap for a plain
	// `pose update`, which never did (spec
	// pose-derived-index-self-referential-leak).
	var diagnostics bytes.Buffer
	boundedDiagnostics := &core.LimitedBuffer{Buf: &diagnostics, Limit: 8192}
	if code := cmdIndexIn(files, target, nil, io.Discard, boundedDiagnostics); code != 0 {
		issue := fmt.Sprintf("computed index seed failed (exit %d); run pose index for diagnostics", code)
		if reason := strings.TrimSpace(diagnostics.String()); reason != "" {
			issue += ": " + reason
		}
		if log != nil {
			log("warning: %s", "aviso: %s", issue)
		}
		if p := files.Preview(); p != nil {
			p.Incomplete(issue)
		}
	}
}

// seedAbsentInstanceConfig reads and writes the filesystem directly; seedAbsentInstanceConfigIn takes the
// operation's files.
func seedAbsentInstanceConfig(dist fs.FS, target string, log func(english, portuguese string, a ...any)) {
	seedAbsentInstanceConfigIn(posemodel.NativeFiles(), dist, target, log)
}

// seedModuleMetadataFromDiscovery merges newly-discovered module paths into
// target's module-metadata.json, leaving every existing entry (whether
// hand-authored or seeded by an earlier install) untouched. Safe to call on
// every install/update: additive only, per-entry, never destructive.
func seedModuleMetadataFromDiscoveryIn(files posemodel.Files, target string, log func(english, portuguese string, a ...any)) {
	path := posemodel.InstancePath(target, "indexes/module-metadata.json")
	raw, err := files.ReadFile(path)
	if err != nil {
		return // no module-metadata.json to merge into (e.g. --skip-mcp-only fixtures)
	}
	// The defaults and each existing entry that hold only strings are
	// rewritten sorted, as the map-of-strings seed rewrote them; one that
	// holds a typed field the engine documents (`dependsOn`, `selfContained`)
	// is kept as the JSON it was read as, and so is every top-level key the
	// seed does not write. A map of strings refused such a document and the
	// step was never evaluated (spec
	// pose-module-metadata-typed-fields-keep-string-readers, R2, R3).
	// A file holding only `null` is an empty document, as the map-of-strings
	// seed read it (review round 8). The file must be valid JSON first, and
	// only JSON whitespace is trimmed, so a malformed file is never read as
	// null (round 9).
	if json.Valid(raw) && string(bytes.Trim(raw, " \t\r\n")) == "null" {
		raw = []byte("{}")
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return // preserve a malformed instance file, but do not claim it was evaluated
	}
	// The keys are counted as written, before a map folds repeated ones, and
	// before any value is decoded, so a repeated header is reported with its
	// remedy rather than as the type error of one of its values (review
	// rounds 2-4 and 8, N2, N6, N12). A key repeated in any object leaves
	// which value a reader takes to the order of the file, and a rewrite
	// would keep one of them, so the document is reported and left as it was
	// (D3).
	keys, err := topLevelKeysAsWritten(raw)
	if err != nil {
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return
	}
	headers := map[string]int{}
	for _, key := range keys {
		if header := seedHeaderKey(key); header != "" {
			headers[header]++
			if headers[header] > 1 {
				updatePhaseFailure(files, log, "module metadata discovery", fmt.Errorf("two top-level keys name the %q field (keys match it in any case); keep one", header))
				return
			}
		}
	}
	if where, err := firstRepeatedJSONKey(raw); err != nil || where != "" {
		if err == nil {
			err = fmt.Errorf("the key %s appears twice in its object; keep one", where)
		}
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return
	}
	var doc struct {
		SchemaVersion int                        `json:"schemaVersion"`
		Defaults      json.RawMessage            `json:"defaults"`
		Modules       map[string]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		// A type error can quote a whole literal; the warning is bounded
		// (round 9).
		updatePhaseFailure(files, log, "module metadata discovery", errors.New(boundedSeedDiagnostic(err.Error())))
		return // preserve a malformed instance file, but do not claim it was evaluated
	}
	if _, _, err := posemodel.DecodeModuleMetadataStrings(raw); err != nil {
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return // a module that is not an object is malformed, as it was
	}
	if doc.Defaults == nil {
		doc.Defaults = json.RawMessage("null")
	}
	if doc.Modules == nil {
		doc.Modules = map[string]json.RawMessage{}
	}
	discovered, err := discoverValidationModulesIn(files, target)
	if err != nil {
		updatePhaseFailure(files, log, "source module discovery", err)
		return
	}
	// A pre-existing entry keyed by the project directory's own name (e.g.
	// a repository at .../acme installed with a curated "acme" entry),
	// when that key does not resolve to a real subdirectory, is the
	// common hand-curation
	// convention for aliasing the project root — discovering "." fresh
	// would otherwise add a second entry for the exact same physical
	// directory under a different key. This heuristic is deliberately
	// narrow (an exact name-of-the-root match, not "any orphaned key") to
	// avoid mistaking genuinely stale entries for root aliases (spec
	// pose-discovery-gitignore-and-root-alias-fix).
	rootAlreadyAliased := false
	if rootAlias := filepath.Base(target); doc.Modules[rootAlias] != nil && string(doc.Modules[rootAlias]) != "null" {
		if _, err := files.Stat(filepath.Join(target, rootAlias)); err != nil {
			rootAlreadyAliased = true
		}
	}

	added := []string{}
	for _, m := range discovered {
		if _, exists := doc.Modules[m.Rel]; exists {
			continue
		}
		if m.Rel == "." && rootAlreadyAliased {
			continue
		}
		entry, err := json.Marshal(map[string]string{
			"criticality":       "medium",
			"domain":            m.Stack,
			"validationProfile": "baseline",
		})
		if err != nil {
			return
		}
		doc.Modules[m.Rel] = entry
		added = append(added, m.Rel)
	}
	if len(added) == 0 {
		return
	}
	sort.Strings(added)
	out, err := marshalSeededModuleMetadata(doc.SchemaVersion, doc.Defaults, doc.Modules, top)
	if err != nil {
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return
	}
	out = append(out, '\n')
	// A write that fails is reported, so the discovered modules are never
	// missing without a cause (review round 2, N4).
	if err := writeAtomicIn(files, path, out, 0o644); err != nil {
		updatePhaseFailure(files, log, "module metadata discovery", err)
		return
	}
	if log != nil {
		for _, rel := range added {
			log("module-metadata (discovered): %s", "module-metadata (descoberto): %s", rel)
		}
	}
}

// stringObjectSorted rewrites an object holding only string values sorted,
// as decoding into a map of strings and encoding it did; any other value,
// an object with a null, list, boolean or number among its values included,
// is returned as it was read (review round 2, N1).
func stringObjectSorted(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if string(raw) == "null" || json.Unmarshal(raw, &fields) != nil {
		return raw, nil
	}
	sorted := make(map[string]string, len(fields))
	for key, value := range fields {
		if len(value) == 0 || value[0] != '"' {
			return raw, nil
		}
		var s string
		if err := json.Unmarshal(value, &s); err != nil {
			return raw, nil
		}
		sorted[key] = s
	}
	return json.Marshal(sorted)
}

// topLevelKeysAsWritten lists the keys of a JSON object in document order,
// repeated ones included.
func topLevelKeysAsWritten(raw []byte) ([]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("module metadata is not a JSON object")
	}
	var keys []string
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("module metadata has a key that is not a string")
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// boundedSeedDiagnostic keeps a decoding error to maxRepeatedKeyPathBytes,
// cut on a character boundary.
func boundedSeedDiagnostic(s string) string {
	if len(s) <= maxRepeatedKeyPathBytes {
		return s
	}
	n := maxRepeatedKeyPathBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}

// maxRepeatedKeyPathBytes bounds the path a repeated-key diagnostic names.
const maxRepeatedKeyPathBytes = 256

// firstRepeatedJSONKey names, as a path of keys, the first key that appears
// twice in one object anywhere in the document, or returns "" when none does.
// Numbers are read as written, never converted, so a valid number outside
// the range of a float64 is no error (review round 5, N17); the path is kept
// as a stack of segments and formatted, bounded, only for the diagnostic
// (N18).
func firstRepeatedJSONKey(raw []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var path []string
	// The repeated key is always named; its ancestors are shortened first,
	// and nothing is cut inside a UTF-8 character (review round 6, N21).
	clip := func(s string, n int) string {
		if len(s) <= n {
			return s
		}
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		return s[:n] + "..."
	}
	format := func() string {
		last := clip(path[len(path)-1], maxRepeatedKeyPathBytes/2)
		return clip(strings.Join(path[:len(path)-1], ""), maxRepeatedKeyPathBytes-len(last)) + last
	}
	var walk func() (string, error)
	walk = func() (string, error) {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch tok {
		case json.Delim('{'):
			seen := map[string]bool{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return "", err
				}
				key, _ := keyTok.(string)
				path = append(path, "/"+strconv.Quote(key))
				if seen[key] {
					return format(), nil
				}
				seen[key] = true
				if where, err := walk(); err != nil || where != "" {
					return where, err
				}
				path = path[:len(path)-1]
			}
			_, err := dec.Token()
			return "", err
		case json.Delim('['):
			for i := 0; dec.More(); i++ {
				path = append(path, "["+strconv.Itoa(i)+"]")
				if where, err := walk(); err != nil || where != "" {
					return where, err
				}
				path = path[:len(path)-1]
			}
			_, err := dec.Token()
			return "", err
		}
		return "", nil
	}
	return walk()
}

// seedHeaderKey names the header field a top-level key decodes into. Go
// matches field names without regard to case, so `Modules` is the modules
// field too (review round 2, N2).
func seedHeaderKey(key string) string {
	for _, header := range []string{"schemaVersion", "defaults", "modules"} {
		if strings.EqualFold(key, header) {
			return header
		}
	}
	return ""
}

// marshalSeededModuleMetadata writes the header, the defaults and the
// modules in the order the seed always wrote them, then every other
// top-level key of the document it read, sorted.
func marshalSeededModuleMetadata(schemaVersion int, defaults json.RawMessage, modules map[string]json.RawMessage, top map[string]json.RawMessage) ([]byte, error) {
	var buf bytes.Buffer
	field := func(key string, value []byte) {
		if buf.Len() > 1 {
			buf.WriteByte(',')
		}
		name, _ := json.Marshal(key)
		buf.Write(name)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('{')
	version, err := json.Marshal(schemaVersion)
	if err != nil {
		return nil, err
	}
	field("schemaVersion", version)
	sortedDefaults, err := stringObjectSorted(defaults)
	if err != nil {
		return nil, err
	}
	field("defaults", sortedDefaults)
	entries := make(map[string]json.RawMessage, len(modules))
	for path, entry := range modules {
		if entries[path], err = stringObjectSorted(entry); err != nil {
			return nil, err
		}
	}
	encodedModules, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	field("modules", encodedModules)
	extra := make([]string, 0, len(top))
	for key := range top {
		if seedHeaderKey(key) == "" {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		field(key, top[key])
	}
	buf.WriteByte('}')
	return json.MarshalIndent(json.RawMessage(buf.Bytes()), "", "  ")
}

// seedModuleMetadataFromDiscovery reads and writes the filesystem directly; seedModuleMetadataFromDiscoveryIn takes the
// operation's files.
func seedModuleMetadataFromDiscovery(target string, log func(english, portuguese string, a ...any)) {
	seedModuleMetadataFromDiscoveryIn(posemodel.NativeFiles(), target, log)
}

// stampChangelogAdoption records the date this instance received the changelog
// contract, in its own policy (spec pose-changelog-adoption-is-the-instances).
//
// The shipped policy used to carry this repository's own adoption date, and
// every instance inherited it. For a project starting today that reads as "gate
// everything", which is harmless by accident; for a project migrating in with a
// history of specs, it silently exempts every spec completed before a date that
// belongs to someone else.
//
// Stamping is what the review contracts already do, and it is the only answer
// that is true: the engine cannot know when a project adopted the contract, but
// it can know when it first put the policy there.
func stampChangelogAdoptionIn(files posemodel.Files, target string, now time.Time, log func(english, portuguese string, a ...any)) {
	path := posemodel.InstancePath(target, "policy/changelog.json")
	raw, err := files.ReadFile(path)
	if err != nil {
		return
	}
	// Through the raw document, so a key the engine does not model survives the
	// write — the same reason stampContractAdoption does.
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		updatePhaseFailure(files, log, "changelog adoption stamp", err)
		return
	}
	if adopted, ok := doc["adopted_at"].(string); !ok || strings.TrimSpace(adopted) != "" {
		return
	}
	doc["adopted_at"] = now.Format(time.DateOnly)
	updated, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	if writeAtomicIn(files, path, append(updated, '\n'), 0o644) == nil && log != nil {
		log("policy (changelog adoption): adopted_at=%s — specs completed before today keep their exemption",
			"política (adoção do changelog): adopted_at=%s — specs concluídas antes de hoje mantêm sua isenção",
			now.Format(time.DateOnly))
	}
}

// stampChangelogAdoption reads and writes the filesystem directly; stampChangelogAdoptionIn takes the
// operation's files.
func stampChangelogAdoption(target string, now time.Time, log func(english, portuguese string, a ...any)) {
	stampChangelogAdoptionIn(posemodel.NativeFiles(), target, now, log)
}

// stampContractAdoption records, in an instance's own review policy, the date
// it received each governance contract that judges work retroactively.
//
// `.pose/policy/` is not machinery, so an update delivers the engine but never
// the policy: an instance receives a stricter rule and no statement of when it
// arrived, and every closeout recorded under the previous contract fails. In
// POSE's own repository that was 106 of them, and the only reason it did not
// happen here is that the date was added by hand in the same change.
//
// The contracts come from posemodel.ReviewContracts, so a future one is stamped
// by adding it there rather than by teaching this function about it.
//
// Today is the honest date, not `adopted_at`: work reviewed between adopting
// POSE and receiving a contract was reviewed under the previous one. The stamp
// is additive — a date the instance already recorded, in the map or in the
// legacy field, is never touched, and neither is one deliberately cleared.
func stampContractAdoptionIn(files posemodel.Files, target string, now time.Time, log func(english, portuguese string, a ...any)) {
	policyPath := posemodel.InstancePath(target, "policy/review.json")
	raw, err := files.ReadFile(policyPath)
	if err != nil {
		return
	}
	var policy posemodel.ReviewPolicy
	if json.Unmarshal(raw, &policy) != nil {
		return // don't fight a hand-edited or malformed file
	}
	// Round-tripping through the typed struct would drop any key the engine
	// does not model, so the write goes through the raw document.
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return
	}
	adoptions, _ := doc["contract_adoptions"].(map[string]any)
	if adoptions == nil {
		adoptions = map[string]any{}
	}
	stamped := []string{}
	for _, contract := range posemodel.ReviewContracts() {
		if policy.ContractAdoptionRecorded(contract.ID) {
			continue
		}
		// An explicitly empty value — in the map or in the legacy field — is a
		// decision, not an absence: the instance is saying to judge its whole
		// history by the current contract. The typed policy renders both as "",
		// so the raw document is the only place that distinction survives, and
		// stamping over it would reverse the choice on every update.
		if _, present := adoptions[contract.ID]; present {
			continue
		}
		if legacy := posemodel.LegacyContractField(contract.ID); legacy != "" {
			if _, present := doc[legacy]; present {
				continue
			}
		}
		// Prefer the legacy key where the contract has one. An engine older
		// than the registry rejects a review policy carrying `contract_adoptions`
		// outright — the policy decoder disallows unknown fields — so stamping
		// the map would make this repository unreadable to any binary still on
		// the previous release: a developer who has not updated, a pinned CI.
		// The legacy field says the same thing to both.
		if legacy := posemodel.LegacyContractField(contract.ID); legacy != "" {
			doc[legacy] = now.Format(time.DateOnly)
		} else {
			adoptions[contract.ID] = now.Format(time.DateOnly)
		}
		stamped = append(stamped, contract.ID)
	}
	// The policy's own `adopted_at` is the same statement one level up: review is
	// required for a spec created on or after it, so an absent value gates the
	// instance's whole history and a value from another repository exempts a
	// slice of it. The contracts above cover the registry; this covers the file.
	// Absent means stamp, explicitly empty stays a decision — the same rule.
	if _, present := doc["adopted_at"]; !present {
		doc["adopted_at"] = now.Format(time.DateOnly)
		stamped = append(stamped, "review-policy")
	}
	if len(stamped) == 0 {
		return
	}
	sort.Strings(stamped)
	if len(adoptions) > 0 {
		doc["contract_adoptions"] = adoptions
	}
	updated, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	if writeAtomicIn(files, policyPath, append(updated, '\n'), 0o644) == nil && log != nil {
		for _, id := range stamped {
			log("policy (contract adoption): %s=%s — closeouts reviewed before today keep their approval",
				"política (adoção de contrato): %s=%s — closeouts revisados antes de hoje mantêm sua aprovação",
				id, now.Format(time.DateOnly))
		}
	}
}

// stampContractAdoption reads and writes the filesystem directly; stampContractAdoptionIn takes the
// operation's files.
func stampContractAdoption(target string, now time.Time, log func(english, portuguese string, a ...any)) {
	stampContractAdoptionIn(posemodel.NativeFiles(), target, now, log)
}

// shippedProfileIsCurrentSchema reports whether the profile the distribution
// carries is already at the schema an instance is being migrated to. When it is
// not, replacing the instance's file with it migrates nothing, and the honest
// path is the explicit rewrite below rather than a log line.
func shippedProfileIsCurrentSchema(raw []byte) bool {
	var profile struct {
		SchemaVersion int `json:"schema_version"`
	}
	return json.Unmarshal(raw, &profile) == nil && profile.SchemaVersion == posemodel.ReviewPolicySchemaVersion
}

// migrateInstanceReviewPolicy upgrades existing schema-v1 review policies and
// review profiles to schema-v2 in an idempotent manner.
func migrateInstanceReviewPolicyIn(files posemodel.Files, dist fs.FS, target string, log func(english, portuguese string, a ...any)) {
	store := posemodel.ProjectRead{Root: target, FS: files}
	if _, active := posemodel.ActiveGovernanceLease(store); active {
		migrateInstanceReviewPolicyGuardedIn(store.FS, dist, store.Root, log)
		return
	}
	err := posemodel.WithSingleGovernanceWriteGuard(store, "stack.review-policy.migrate", posemodel.GuardedFiles(func(root string, guarded posemodel.Files) error {
		migrateInstanceReviewPolicyGuardedIn(guarded, dist, root, log)
		return nil
	}))
	if err != nil {
		updatePhaseFailure(files, log, "review policy migration", err)
	}
}

func migrateInstanceReviewPolicyGuardedIn(files posemodel.Files, dist fs.FS, target string, log func(english, portuguese string, a ...any)) {
	policyPath := posemodel.InstancePath(target, "policy/review.json")
	if raw, err := files.ReadFile(policyPath); err == nil {
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			updatePhaseFailure(files, log, "review policy migration", err)
		} else {
			v, _ := p["schema_version"].(float64)
			if int(v) == 1 {
				p["schema_version"] = 2
				if _, ok := p["component_aware"]; !ok {
					p["component_aware"] = true
				}
				if caa, _ := p["component_aware_adopted_at"].(string); caa == "" {
					if adopted, _ := p["adopted_at"].(string); adopted != "" {
						p["component_aware_adopted_at"] = adopted
					} else {
						p["component_aware_adopted_at"] = "2026-08-13"
					}
				}
				if ucb, _ := p["unmapped_component_behavior"].(string); ucb == "" {
					p["unmapped_component_behavior"] = "warning"
				}
				if _, ok := p["review_bundles"]; !ok {
					p["review_bundles"] = true
				}
				if rba, _ := p["review_bundles_adopted_at"].(string); rba == "" {
					if adopted, _ := p["adopted_at"].(string); adopted != "" {
						p["review_bundles_adopted_at"] = adopted
					} else {
						p["review_bundles_adopted_at"] = "2026-08-14"
					}
				}
				if _, ok := p["allow_criterion_reuse"]; !ok {
					p["allow_criterion_reuse"] = true
				}
				if profiles, ok := p["profiles"].(map[string]any); ok {
					if _, hasMilestone := profiles["milestone"]; !hasMilestone {
						profiles["milestone"] = "milestone-integration@1"
					}
					if _, hasRoadmap := profiles["roadmap"]; !hasRoadmap {
						profiles["roadmap"] = "roadmap-outcome@1"
					}
				}
				if _, ok := p["reviewer_independence"]; !ok {
					p["reviewer_independence"] = map[string]any{
						"spec":      "same-actor-separate-execution",
						"milestone": "same-actor-separate-execution",
						"roadmap":   "same-actor-separate-execution",
					}
				}
				if _, ok := p["overlay_profiles"]; !ok {
					p["overlay_profiles"] = []any{"backend-review@1", "frontend-review@1"}
				}

				if updatedRaw, err := json.MarshalIndent(p, "", "  "); err == nil {
					if err := writeAtomicIn(files, policyPath, append(updatedRaw, '\n'), 0o644); err != nil {
						if log != nil {
							log("warning: review policy migration: %v", "aviso: migração da política de review: %v", err)
						}
					} else if log != nil {
						log("policy (migrated): .pose/policy/review.json (v1 -> v2)", "política (migrada): .pose/policy/review.json (v1 -> v2)")
					}
				}
			}
		}
	}

	// Upgrade review-profiles in target if they are schema v1
	profEntries, _ := files.ReadDir(posemodel.InstancePath(target, "review-profiles"))
	for _, e := range profEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		profPath := filepath.Join(posemodel.InstancePath(target, "review-profiles"), e.Name())
		if raw, err := files.ReadFile(profPath); err == nil {
			var prof map[string]any
			if err := json.Unmarshal(raw, &prof); err != nil {
				updatePhaseFailure(files, log, "review profile migration ("+profPath+")", err)
			} else {
				sv, _ := prof["schema_version"].(float64)
				if int(sv) == 1 {
					distProfPath := ".pose/review-profiles/" + e.Name()
					// Only claim the migration if the file that replaces it is
					// actually v2. Two shipped profiles were themselves v1, so
					// this branch copied a v1 file over a v1 file and logged a
					// migration that never happened — on every `pose update`,
					// forever, with the operator told it had succeeded (spec
					// pose-shipped-review-profiles-are-schema-v2).
					if distRaw, err := fs.ReadFile(dist, distProfPath); err == nil && shippedProfileIsCurrentSchema(distRaw) {
						if err := writeAtomicIn(files, profPath, distRaw, 0o644); err != nil {
							if log != nil {
								log("warning: review profile migration: %v", "aviso: migração do perfil de review: %v", err)
							}
						} else if log != nil {
							log("review-profile (migrated): %s (v1 -> v2)", "perfil de review (migrado): %s (v1 -> v2)", e.Name())
						}
					} else {
						prof["schema_version"] = 2
						if updatedRaw, err := json.MarshalIndent(prof, "", "  "); err == nil {
							if err := writeAtomicIn(files, profPath, append(updatedRaw, '\n'), 0o644); err != nil {
								if log != nil {
									log("warning: review profile migration: %v", "aviso: migração do perfil de review: %v", err)
								}
							} else if log != nil {
								log("review-profile (migrated): %s (v1 -> v2)", "perfil de review (migrado): %s (v1 -> v2)", e.Name())
							}
						}
					}
				}
			}
		}
	}
}

// migrateInstanceReviewPolicy reads and writes the filesystem directly; migrateInstanceReviewPolicyIn takes the
// operation's files.
func migrateInstanceReviewPolicy(dist fs.FS, target string, log func(english, portuguese string, a ...any)) {
	migrateInstanceReviewPolicyIn(posemodel.NativeFiles(), dist, target, log)
}

// declaredProjectIdentity returns the project id an instance already declared,
// and where: the MCP binding first, then the project name stamped in
// AGENTS.md. It returns "" when neither declares one, so a directory name is
// never promoted to a declaration.
func declaredProjectIdentityIn(files posemodel.Files, target string) (string, string) {
	agents, agentsErr := files.ReadFile(filepath.Join(target, "AGENTS.md"))
	name, id := detectProjectIdentityIn(files, string(agents), target)
	if raw, err := files.ReadFile(filepath.Join(target, ".mcp.json")); err == nil && strings.Contains(string(raw), "\"POSE_DEFAULT_PROJECT_ID\": \""+id+"\"") && posemodel.ValidateSlug(id) == nil {
		return id, ".mcp.json"
	}
	if agentsErr != nil {
		return "", ""
	}
	stamped := false
	for _, marker := range []string{"POSE is the operating standard for agent work in **", "POSE é o padrão operacional de trabalho com agentes em **", "# AGENTS.md — "} {
		stamped = stamped || strings.Contains(string(agents), marker)
	}
	if !stamped {
		return "", ""
	}
	if derived := posemodel.ProjectIDFor(name); posemodel.ValidateSlug(derived) == nil {
		return derived, "AGENTS.md"
	}
	return "", ""
}

// declaredProjectIdentity reads and writes the filesystem directly; declaredProjectIdentityIn takes the
// operation's files.
func declaredProjectIdentity(target string) (string, string) {
	return declaredProjectIdentityIn(posemodel.NativeFiles(), target)
}

// migrateDelegationPolicyIn converts reviewers.json (schema 1) into
// delegation.json (schema 2) deterministically and removes the old file (spec
// pose-delegation-surface R7). The preview of pose update shows both paths.
func migrateDelegationPolicyIn(files posemodel.Files, target string, log func(english, portuguese string, a ...any)) {
	store := posemodel.ProjectRead{Root: target, FS: files}
	if _, active := posemodel.ActiveGovernanceLease(store); active {
		migrateDelegationPolicyGuardedIn(store.FS, store.Root, log)
		return
	}
	err := posemodel.WithSingleGovernanceWriteGuard(store, "stack.delegation-policy.migrate", posemodel.GuardedFiles(func(root string, guarded posemodel.Files) error {
		migrateDelegationPolicyGuardedIn(guarded, root, log)
		return nil
	}))
	if err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
	}
}

func migrateDelegationPolicyGuardedIn(files posemodel.Files, target string, log func(english, portuguese string, a ...any)) {
	out, ok, err := posemodel.MigrateReviewersPolicyFile(files, target)
	if err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	if !ok {
		return
	}
	legacy := posemodel.InstancePath(target, "policy/reviewers.json")
	raw, err := files.ReadFile(legacy)
	if err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	// The converted file is archived outside .pose/policy: runs recorded before
	// the conversion keep their policy baseline through it (spec D7).
	archive := filepath.Join(target, filepath.FromSlash(posemodel.DelegationArchivePath()))
	if err := files.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	if err := files.WriteFile(archive, raw, 0o644); err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	dst := posemodel.InstancePath(target, "policy/delegation.json")
	if err := files.WriteFile(dst, out, 0o644); err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	if err := files.Remove(legacy); err != nil {
		updatePhaseFailure(files, log, "delegation policy migration", err)
		return
	}
	log("delegation policy: .pose/policy/reviewers.json (schema 1) → .pose/policy/delegation.json (schema 2)", "policy de delegação: .pose/policy/reviewers.json (schema 1) → .pose/policy/delegation.json (schema 2)")
}
