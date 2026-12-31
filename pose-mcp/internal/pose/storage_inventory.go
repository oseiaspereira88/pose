package pose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	storageMaxEntries   = 250000
	storageMaxNames     = 48 << 20
	storageMaxHeaders   = 64 << 20
	storageHeaderLimit  = 16 << 10
	storageResultLimit  = 1 << 20
	storageResultBudget = 16 << 20
)

type StorageOptions struct {
	Analyze         bool
	Limit           int
	Cursor, Compare string
}

type StorageGroup struct {
	StorageKind
	Scope  string `json:"scope,omitempty"`
	Cohort string `json:"cohort,omitempty"`
}

type StorageRow struct {
	StorageGroup
	Custody *StorageCustody `json:"custody,omitempty"`
	Logical StorageBytes    `json:"logical"`
}

type StorageIssue struct {
	Code   string `json:"code"`
	Action string `json:"action"`
}

type StorageClassTotal struct {
	Class   StorageClass `json:"class"`
	Logical StorageBytes `json:"logical"`
}

type StorageReport struct {
	UnresolvedResults    map[string]StorageBytes `json:"unresolved_results,omitempty"`
	ProtectedOutputs     map[string]StorageBytes `json:"protected_outputs,omitempty"`
	Classes              []StorageClassTotal     `json:"classes"`
	ProtectedUnique      *StorageBytes           `json:"protected_unique,omitempty"`
	EstimatedReclaimable *int64                  `json:"estimated_reclaimable_bytes"`
	Schema               int                     `json:"schema_version"`
	Revision             string                  `json:"revision"`
	AsOf                 string                  `json:"as_of_utc"`
	Layout               int                     `json:"layout"`
	Complete             bool                    `json:"complete"`
	Issues               []StorageIssue          `json:"issues,omitempty"`
	Sources              map[string]string       `json:"sources"`
	Logical              StorageBytes            `json:"logical"`
	Direct               StorageBytes            `json:"root_direct"`
	Unique               *StorageBytes           `json:"unique,omitempty"`
	Allocated            *int64                  `json:"allocated_bytes,omitempty"`
	Skipped              int                     `json:"non_regular_skipped"`
	Git                  *StorageGit             `json:"git,omitempty"`
	Families             []StorageRow            `json:"families"`
	Details              []StorageRow            `json:"details,omitempty"`
	Groups               int                     `json:"groups"`
	Next                 string                  `json:"next_cursor,omitempty"`
}

var storageActions = map[string]string{
	"git-unavailable":        "Run from a Git worktree with a local HEAD and Git supporting --no-lazy-fetch.",
	"git-tree":               "Check local Git objects and the 32 MiB tree output limit.",
	"git-status":             "Check Git access and the 32 MiB status output limit.",
	"comparison-unavailable": "Supply a complete commit ID available locally.",
	"access":                 "Check instance permissions and retry from the project root.",
	"layout":                 "Check the project declaration and use a supported layout.",
	"relocation":             "Check the delivery results path and relocation journal before retrying.",
	"deadline":               "Retry on a local, idle checkout.",
	"limit":                  "Check the entry, depth, name and frontmatter budgets. Use a smaller isolated copy.",
	"concurrent-change":      "Retry with writers stopped.",
}

func (s *storageScan) issue(code string) {
	s.report.Complete = false
	for _, i := range s.report.Issues {
		if i.Code == code {
			return
		}
	}
	s.report.Issues = append(s.report.Issues, StorageIssue{code, storageActions[code]})
}

type storageFile struct {
	kind        StorageKind
	scope, id   string
	size, mtime int64
	header      *storageHeader
	result      *storageResultObservation
	reference   *[32]byte
}

// Only the public owner headers affect cohort assignment. Their proofs
// never enter the report or its cursor.
type storageHeader struct {
	n      int
	digest [32]byte
}

type storageScan struct {
	resultBytes     int64
	resultLinks     map[string]bool
	evidence        resultEvidence
	policyDigest    string
	recordedResult  string
	declaredResult  string
	relocatedResult string
	sources         *storageSources
	report          StorageReport
	files           map[string]storageFile
	// Only a declared spec or roadmap can give a join key a public name.
	cohorts                 map[string]string
	ids                     map[string]bool
	entries, names, headers int
	stopped                 bool
	checking                bool
	verified                int
}

func (s *storageScan) header(dir *os.Root, name string, owner *storageFile, info os.FileInfo) {
	if s.headers >= storageMaxHeaders {
		s.issue("limit")
		return
	}
	f, opened, _, err := OpenRegularIn(dir, name, info.Size())
	if err != nil || f == nil {
		s.issue("access")
		return
	}
	defer f.Close()
	if !os.SameFile(info, opened) {
		s.issue("concurrent-change")
		return
	}
	// Verify exactly the bytes consumed for the cohort. Metadata alone
	// cannot detect an in-place rewrite with the same size and timestamp.
	remaining := storageMaxHeaders - s.headers
	if s.checking {
		proof := owner.header
		if proof.n > remaining {
			s.issue("limit")
			return
		}
		raw := make([]byte, proof.n)
		n, err := io.ReadFull(f, raw)
		s.headers += n
		if err != nil || sha256.Sum256(raw) != proof.digest {
			s.issue("concurrent-change")
		}
		return
	}
	budget := min(storageHeaderLimit, remaining)
	reader := &io.LimitedReader{R: f, N: int64(budget)}
	raw, err := ReadFrontmatterFrom(reader)
	s.headers += budget - int(reader.N)
	if err != nil {
		s.issue("access")
		return
	}
	if reader.N == 0 {
		s.issue("limit")
		return
	}
	owner.header = &storageHeader{len(raw), sha256.Sum256(raw)}
	scope := owner.scope
	fm, _ := SplitFrontmatter(string(raw))
	slug := fm["slug"]
	_, expected, _ := strings.Cut(scope, ":")
	if len(slug) > 180 || ValidateSlug(slug) != nil || expected != slug ||
		len(FrontmatterRepeats(string(raw), "slug", "status", "completed_at")) != 0 {
		return
	}
	cohort := "unknown"
	if _, dup := s.cohorts[scope]; dup {
		s.cohorts[scope] = "unknown"
		return
	}
	switch fm["status"] {
	case "active", "in-progress", "draft", "ready", "blocked":
		cohort = "open"
	case "done":
		closed, e := time.Parse(time.DateOnly, fm["completed_at"])
		today, _ := time.Parse(time.DateOnly, s.report.AsOf)
		if e == nil && !closed.After(today) {
			switch days := int(today.Sub(closed).Hours() / 24); {
			case days < 30:
				cohort = "0-29d"
			case days < 90:
				cohort = "30-89d"
			case days < 365:
				cohort = "90-364d"
			default:
				cohort = "365d+"
			}
		}
	}
	s.cohorts[scope] = cohort
}

func (s *storageScan) observe(dir *os.Root, rel, name string, info os.FileInfo) {
	if rel == SpellInLayout(deliveryPolicyRecord, s.report.Layout) {
		raw, opened, exists, err := ReadRegularIn(dir, name, 1<<20)
		if err != nil || !exists || !os.SameFile(info, opened) {
			s.issue("access")
		} else if s.checking {
			if sha256Prefixed(raw) != s.policyDigest {
				s.issue("concurrent-change")
			}
		} else {
			s.policyDigest = sha256Prefixed(raw)
			var policy DeliveryPolicy
			if rejectDuplicateJSONKeys(raw, false, true) == nil && json.Unmarshal(raw, &policy) == nil &&
				policy.SchemaVersion == DeliveryIntegritySchemaVersion && strings.HasPrefix(policy.ResultsPath, instancePrefix) &&
				path.Clean(policy.ResultsPath) == policy.ResultsPath {
				s.recordedResult = policy.ResultsPath
				s.declaredResult = SpellInLayout(policy.ResultsPath, s.report.Layout)
			}
		}
	}
	id := fileIdentity(info)
	if s.sources != nil {
		s.sources.observe(dir, rel, name, info, s.report.Layout, s.checking)
	}
	if s.checking {
		f, found := s.files[rel]
		if !found || f.id != id || f.size != info.Size() || f.mtime != info.ModTime().UnixNano() {
			s.issue("concurrent-change")
		} else if f.result != nil {
			raw, opened, exists, err := ReadRegularIn(dir, name, f.size)
			if err != nil || !exists || !os.SameFile(opened, info) || sha256.Sum256(raw) != f.result.digest {
				s.issue("concurrent-change")
				f.result = nil
				s.files[rel] = f
			}
		} else if f.header != nil {
			s.header(dir, name, &f, info)
		}
		if found && f.size == info.Size() {
			s.observeResultSource(dir, rel, name, info, &f)
		}
		s.verified++
		return
	}
	k, scope := storageArtifact(s.report.Layout, rel)
	record := storageFile{kind: k, scope: scope, id: id, size: info.Size(), mtime: info.ModTime().UnixNano()}
	s.report.Logical.add(info.Size())
	if path.Dir(rel) == storageRoot {
		s.report.Direct.add(info.Size())
	}
	if id == "" {
		s.report.Unique = nil
		s.report.Allocated = nil
	}
	if s.report.Unique != nil && !s.ids[id] {
		s.ids[id] = true
		s.report.Unique.add(info.Size())
		if blocks, ok := storageBlocks(info); !ok {
			s.report.Allocated = nil
		} else if s.report.Allocated != nil {
			*s.report.Allocated += blocks
		}
	}
	if k.Type == "specs" || k.Type == "roadmaps" {
		logical := LayoutV1Name(rel)
		if scope != "" && (strings.Count(logical, "/") == 1 || (name == "spec.md" && strings.Count(logical, "/") == 2)) {
			s.header(dir, name, &record, info)
		}
	}
	s.observeResultSource(dir, rel, name, info, &record)
	if k.Type == "results" && info.Size() > 0 && info.Size() <= storageResultLimit {
		s.resultBytes += info.Size()
		// Classify the cohort as a whole or leave it unresolved. Enumeration
		// order must not decide which reports receive a contract label.
		if s.resultBytes > storageResultBudget {
			s.files[rel] = record
			return
		}
		raw, opened, exists, err := ReadRegularIn(dir, name, info.Size())
		if err != nil || !exists || !os.SameFile(info, opened) || int64(len(raw)) != info.Size() {
			s.issue("access")
		} else {
			record.result = &storageResultObservation{digest: sha256.Sum256(raw)}
			switch strings.ToLower(path.Ext(name)) {
			case ".json":
				record.result.group, record.result.reason = inspectResultJSON(raw, rel, s)
			case ".jsonl", ".txt":
				record.result.group = legacyLogGroup(raw, path.Ext(name))
			case ".md", ".log":
				if strings.EqualFold(path.Ext(name), ".md") {
					s.authoredLinks(rel, "results", raw)
				}
				record.result.group = legacyTextGroup(raw)
				if record.result.group == "" {
					record.result.group = legacyLogGroup(raw, path.Ext(name))
				}
			}
		}
	}
	s.files[rel] = record
}

func (s *storageScan) walk(ctx context.Context, dir *os.Root, prefix string, depth int) {
	d, err := dir.Open(".")
	if err != nil {
		s.issue("access")
		return
	}
	defer d.Close()
	before, err := d.Stat()
	if err != nil {
		s.issue("access")
		return
	}
	for !s.stopped {
		entries, readErr := d.ReadDir(128)
		for _, entry := range entries {
			if s.stopped {
				return
			}
			if ctx.Err() != nil {
				s.issue("deadline")
				s.stopped = true
				return
			}
			name := entry.Name()
			rel := prefix + "/" + name
			s.entries++
			s.names += len(rel)
			if s.entries > storageMaxEntries || s.names > storageMaxNames || depth > 48 {
				s.issue("limit")
				s.stopped = true
				return
			}
			info, e := dir.Lstat(name)
			if e != nil {
				s.issue("access")
				continue
			}
			switch {
			case info.Mode().IsRegular():
				s.observe(dir, rel, name, info)
			case info.IsDir():
				child, e := dir.OpenRoot(name)
				if e != nil {
					s.issue("access")
					continue
				}
				opened, e := child.Stat(".")
				if e != nil || !os.SameFile(info, opened) {
					s.issue("concurrent-change")
				} else {
					s.walk(ctx, child, rel, depth+1)
				}
				child.Close()
			default:
				if !s.checking {
					s.report.Skipped++
				}
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				s.issue("access")
			}
			break
		}
	}
	if after, e := d.Stat(); e != nil || !before.ModTime().Equal(after.ModTime()) {
		s.issue("concurrent-change")
	}
}

// A refreshed validation result can differ from the bytes first moved.
// Follow the same writable journal as delivery, and only label an inventoried
// path. An uncertain destination never releases any original or auxiliary.
func (s *storageScan) resolveResult(root string) string {
	if s.recordedResult == "" {
		return ""
	}
	rel, err := Evidence((Store{Root: root})).ResolveRelocatedWritablePath(s.recordedResult)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.issue("relocation")
		}
		return ""
	}
	if _, ok := s.files[rel]; !ok || rel == s.declaredResult {
		return ""
	}
	return rel
}

func storageRows(counts map[StorageGroup]StorageBytes) []StorageRow {
	rows := make([]StorageRow, 0, len(counts))
	for k, c := range counts {
		row := StorageRow{StorageGroup: k, Logical: c}
		if k.Type != "" {
			custody := k.Custody()
			row.Custody = &custody
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b StorageRow) int {
		if a.Logical.Bytes > b.Logical.Bytes {
			return -1
		}
		if a.Logical.Bytes < b.Logical.Bytes {
			return 1
		}
		return strings.Compare(a.Family+"/"+a.Type+"/"+a.Producer+"/"+a.Scope+"/"+a.Cohort, b.Family+"/"+b.Type+"/"+b.Producer+"/"+b.Scope+"/"+b.Cohort)
	})
	return rows
}

func (s *storageScan) aggregate(opt StorageOptions) (StorageReport, error) {
	if s.resultBytes > storageResultBudget && s.report.Sources != nil {
		s.report.Sources["results"] = "classification budget exceeded; undeclared results and auxiliaries stay unresolved and protected"
	}
	if s.evidence.limited && s.report.Sources != nil {
		s.report.Sources["result_references"] = "reference budget exceeded; auxiliary links withheld"
	}
	if s.sources != nil {
		if s.evidence.limited || s.resultBytes > storageResultBudget || !s.report.Complete {
			s.sources.g.loss("", "result-coverage")
		} else {
			s.sources.resultEdges = s.evidence.edges
			for rel, f := range s.files {
				var observed *[32]byte
				if f.result != nil {
					observed = &f.result.digest
				} else {
					observed = f.reference
				}
				if observed != nil && s.sources.digests[rel] != fmt.Sprintf("sha256:%x", *observed) {
					s.sources.g.loss("", "inputs-changed")
					s.sources.resultEdges = nil
					break
				}
			}
		}
	}
	families := map[StorageGroup]StorageBytes{}
	details := map[StorageGroup]StorageBytes{}
	// Keep the literal declaration distinct from a journal destination.
	// Neither classification is proof of dispensability.
	for rel, f := range s.files {
		group, reason := s.protectedOutput(rel, f)
		if reason != "" {
			if s.report.UnresolvedResults == nil {
				s.report.UnresolvedResults = map[string]StorageBytes{}
			}
			count := s.report.UnresolvedResults[reason]
			count.add(f.size)
			s.report.UnresolvedResults[reason] = count
		}
		if group != "" {
			if s.report.ProtectedOutputs == nil {
				s.report.ProtectedOutputs = map[string]StorageBytes{}
			}
			count := s.report.ProtectedOutputs[group]
			count.add(f.size)
			s.report.ProtectedOutputs[group] = count
		}
		family := StorageGroup{StorageKind: StorageKind{Family: f.kind.Family}}
		c := families[family]
		c.add(f.size)
		families[family] = c
		g := StorageGroup{StorageKind: f.kind, Cohort: "unknown"}
		key := f.scope
		if strings.HasPrefix(key, "milestone:") {
			parent, _, _ := strings.Cut(strings.TrimPrefix(key, "milestone:"), "/")
			if _, ok := s.cohorts["roadmap:"+parent]; ok {
				g.Scope = key
			}
		} else if cohort, ok := s.cohorts[key]; ok {
			g.Scope = key
			g.Cohort = cohort
		}
		c = details[g]
		c.add(f.size)
		details[g] = c
	}
	r := s.report
	r.Families = storageRows(families)
	r.Groups = len(details)
	rows := storageRows(details)
	totals := map[StorageClass]StorageBytes{}
	for _, row := range rows {
		class := row.Custody.Class
		count := totals[class]
		count.Files += row.Logical.Files
		count.Bytes += row.Logical.Bytes
		totals[class] = count
	}
	for _, class := range []StorageClass{StoragePermanent, StorageProbative, StorageOperational, StorageTemporary, StorageDerived, StorageUnknown} {
		r.Classes = append(r.Classes, StorageClassTotal{class, totals[class]})
	}
	// Logical class totals partition names. An inode shared between classes
	// is protected once. Reclaimable space needs a complete reference graph.
	r.ProtectedUnique = r.Unique
	// Bind pagination to all redacted facts, including off-page groups. No
	// paths, inode numbers or hashes of private contents enter the token.
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(r); err != nil {
		return StorageReport{}, err
	}
	if err := enc.Encode(rows); err != nil {
		return StorageReport{}, err
	}
	r.Revision = fmt.Sprintf("%x", h.Sum(nil))
	if opt.Analyze {
		start := 0
		if opt.Cursor != "" {
			rev, pos, ok := strings.Cut(opt.Cursor, ":")
			n, e := strconv.Atoi(pos)
			if !ok || e != nil || rev != r.Revision || n <= 0 || n >= len(rows) {
				return StorageReport{}, fmt.Errorf("invalid or stale cursor; restart storage analyze")
			}
			start = n
		}
		end := min(start+opt.Limit, len(rows))
		r.Details = rows[start:end]
		if end < len(rows) {
			r.Next = r.Revision + ":" + strconv.Itoa(end)
		}
	}
	return r, nil
}

func InventoryStorage(ctx context.Context, root string, opt StorageOptions) (StorageReport, error) {
	return inventoryStorage(ctx, root, opt, nil)
}

func inventoryStorage(ctx context.Context, root string, opt StorageOptions, sources *storageSources) (StorageReport, error) {
	if opt.Limit == 0 {
		opt.Limit = 50
	}
	if opt.Limit < 1 || opt.Limit > 500 || (!opt.Analyze && opt.Cursor != "") || (opt.Compare != "" &&
		!storageCommitID.MatchString(opt.Compare)) {
		return StorageReport{}, fmt.Errorf("expected a limit of 1..500 and a full lowercase commit ID for comparison")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s := storageScan{sources: sources, files: map[string]storageFile{}, cohorts: map[string]string{}, ids: map[string]bool{}}
	s.report = StorageReport{Schema: 1, Complete: true, Layout: 1, AsOf: engineEffects().Now().UTC().Format(time.DateOnly), Unique: &StorageBytes{}, Allocated: new(int64), Sources: map[string]string{
		"logical":   "lstat bytes per regular path, including hardlinks",
		"unique":    "one size per filesystem identity; allocated bytes from 512-byte blocks when available",
		"git":       "ls-tree regular blobs per path; porcelain status counts current changed and untracked files separately from ignored paths",
		"cohort":    "public scope completed_at, UTC days; unknown without an unambiguous event",
		"retention": "initial producer class per path, all objects protected; reclaimable space not assessed",
	}}
	dir, err := OpenInstanceDir(root, storageRoot, false)
	if err != nil {
		s.issue("access")
		return s.aggregate(opt)
	}
	defer dir.Close()
	raw, _, present, e := ReadRegularIn(dir, path.Base(layoutDeclarationRel), 1<<20)
	if e != nil {
		s.issue("layout")
		return s.aggregate(opt)
	}
	if present {
		s.report.Layout = parseLayoutVersion(raw)
	}
	if s.report.Layout != 1 && s.report.Layout != 2 {
		s.issue("layout")
		return s.aggregate(opt)
	}
	s.walk(ctx, dir, storageRoot, 0)
	if !s.stopped {
		s.relocatedResult = s.resolveResult(root)
		s.readGit(ctx, root, opt.Compare)
		s.checking = true
		s.entries = 0
		s.names = 0
		s.walk(ctx, dir, storageRoot, 0)
		if s.relocatedResult != s.resolveResult(root) {
			s.issue("concurrent-change")
			s.relocatedResult = ""
		}
		declaration, _, stillPresent, readErr := ReadRegularIn(dir, path.Base(layoutDeclarationRel), 1<<20)
		if readErr != nil || present != stillPresent || !bytes.Equal(raw, declaration) || s.verified != len(s.files) {
			s.issue("concurrent-change")
		}
	}
	if ctx.Err() != nil {
		s.issue("deadline")
	}
	return s.aggregate(opt)
}

// Classification is descriptive only. Unrecognized, ambiguous or oversized
// results stay protected together with reproduction auxiliaries.
type storageResultObservation struct {
	group, reason string
	digest        [32]byte
}

func legacyValidationContract(raw []byte, relative string) bool {
	var run struct {
		Generated string `json:"generated_at"`
		Mode      string `json:"mode"`
		Checks    []struct {
			ID       string `json:"id"`
			Severity string `json:"severity"`
			Outcome  string `json:"outcome"`
		} `json:"checks"`
	}
	if json.Unmarshal(raw, &run) != nil || len(run.Checks) == 0 || (run.Mode != "strict" && run.Mode != "tolerant") {
		return false
	}
	if _, err := time.Parse(time.RFC3339, run.Generated); err != nil {
		return false
	}
	seen := map[string]bool{}
	for _, check := range run.Checks {
		if strings.TrimSpace(check.ID) == "" || seen[check.ID] || (check.Severity != "required" && check.Severity != "optional") {
			return false
		}
		seen[check.ID] = true
		switch check.Outcome {
		case "pass", "fail", "error", "skipped":
		default:
			return false
		}
	}
	_, err := ParseDeliveryValidationRun(raw, relative)
	return err == nil
}

// A recorded review check identifies a protected report only. It neither
// authenticates the decision nor authorizes reuse, promotion or deletion.
func legacyResultGroup(raw []byte, rel string) string {
	group, _ := inspectResultJSON(raw, rel, nil)
	return group
}

func inspectResultJSON(raw []byte, rel string, s *storageScan) (string, string) {
	if !utf8.Valid(raw) || rejectDuplicateJSONKeys(raw, false, true) != nil {
		return "", "invalid-or-ambiguous-json"
	}
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		if group := legacyToolArray(raw); group != "" {
			return group, ""
		}
		return "", "unrecognized-json-shape"
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil || envelope == nil {
		return "", "unrecognized-json-shape"
	}
	if v := envelope["schema_version"]; v != nil && string(v) != "1" && string(v) != "2" {
		return "", "unsupported-version"
	}
	if ambiguousLegacyEnvelope(envelope) {
		return "", "invalid-or-ambiguous-json"
	}
	if s != nil {
		s.observeResultLinks(raw, rel)
	}
	if envelope["checks"] != nil && (envelope["mode"] != nil || envelope["generated_at"] != nil &&
		envelope["decision"] == nil && envelope["source_head"] == nil) {
		if envelope["reviewer"] == nil && envelope["mutations"] == nil && envelope["current"] == nil &&
			envelope["steps"] == nil && legacyValidationContract(raw, rel) {
			return "legacy-validation-reports", ""
		}
		return "", "incompatible-validation"
	}
	if legacyReviewCheck(raw) {
		return "legacy-review-checks", ""
	}
	if group := legacyExtraGroup(raw, envelope); group != "" {
		return group, ""
	}
	if group := legacyReportGroup(raw, envelope); group != "" {
		return group, ""
	}
	return "", "unrecognized-json-contract"
}

func legacyReviewCheck(raw []byte) bool {
	var report ReviewEvaluation
	if DecodeStrictJSON(raw, &report) != nil || report.Current == nil {
		return false
	}
	attempt := report.Current
	if attempt.SchemaVersion != 1 || attempt.ReviewID == "" || attempt.Decision == "" {
		return false
	}
	if _, err := time.Parse(time.RFC3339, attempt.ReviewedAt); err != nil {
		return false
	}
	if !isSHA256(report.ScopeDigest) || report.ScopeDigest != report.BundleDigest || !isSHA256(report.PlanDigest) ||
		report.BundleID != "rvb-"+strings.TrimPrefix(report.BundleDigest, "sha256:")[:16] {
		return false
	}
	if report.Scope == "" || report.Scope != report.Current.Scope || report.ScopeDigest != report.Current.ScopeDigest ||
		report.PlanDigest != report.Current.PlanDigest || report.Profile == "" || report.Profile != report.Current.Profile {
		return false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return false
	}
	for _, key := range []string{"required", "fresh", "approved", "policy_enabled"} {
		if raw := string(fields[key]); raw != "true" && raw != "false" {
			return false
		}
	}
	if fields["blockers"] == nil {
		return false
	}
	return true
}
