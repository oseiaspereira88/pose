package pose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// CleanupBatchLimit bounds the items one batch applies, and with them the
// size of its diagnostic. The next preview takes the ones left out.
const CleanupBatchLimit = 64

// reportPurgeDays is the age at which an archived report may be removed.
const reportPurgeDays = 365

// How an item's action is authorized. A consolidation has no writer: it needs
// the destination a person chooses in `pose storage disposition`.
const (
	CleanupByBatch       = "batch"
	CleanupBySelection   = "selection"
	CleanupByDisposition = "disposition"
	// The engine's leftovers under TMPDIR are collected by `pose cleanup`.
	CleanupByCollector = "pose cleanup"
)

// CleanupItem is one candidate of the joint plan. Its digest is the one a
// preview of that selection alone returns.
type CleanupItem struct {
	Selection string       `json:"selection"`
	Class     StorageClass `json:"class"`
	Complete  bool         `json:"complete"`
	Action    string       `json:"action"`
	Reason    string       `json:"reason"`
	Apply     string       `json:"apply,omitempty"`
	Bytes     int64        `json:"logical_bytes"`
	Recovered int64        `json:"net_recovered_bytes"`
	Object    string       `json:"object_digest,omitempty"`
	Digest    string       `json:"plan_digest,omitempty"`
}

// CleanupBatch plans every provider at once. The totals of a class count
// everything stored in it: what is not an item has no provider and is kept.
type CleanupBatch struct {
	CleanupPlan
	Gaps    map[string]int      `json:"coverage_gaps,omitempty"`
	Classes []StorageClassTotal `json:"classes"`
	Items   []CleanupItem       `json:"items"`
	// LeftoversPartial says the scan of TMPDIR did not reach its end.
	LeftoversPartial bool `json:"leftovers_partial,omitempty"`
	base             cleanupBase
}

// The reproducible files of the instance cache. Whatever else lies there, such
// as the checkpoint quarantine, a lock or a diagnostic, is never offered.
const (
	CloseoutVerdictCache = "closeout-verdicts.json"
	TrailerDigestCache   = "trailer-patch-digests.json"
)

// cleanupBase is the observation every item of a plan shares.
type cleanupBase struct {
	plan     CleanupPlan
	graph    *storageReferences
	declared bool
}

func observeCleanup(ctx context.Context, root string, now time.Time) (cleanupBase, error) {
	g, err := storageReferenceView(ctx, root)
	if err != nil {
		return cleanupBase{}, err
	}
	b := cleanupBase{graph: g, declared: g.declared, plan: CleanupPlan{
		Schema: 1, Project: g.project, Day: now.UTC().Format(time.DateOnly), Policy: g.policy, References: g.cleanupInputs,
		Class: StorageUnknown, Complete: g.covers(""), Action: "keep", Reason: "no-selection", Bytes: g.inventory.Logical.Bytes,
	}}
	if g.inventory.Git != nil {
		b.plan.Revision = g.inventory.Git.Head.Commit
	}
	return b, nil
}

// covers says nothing unresolved can protect scope: neither a gap of the whole
// observation nor one on an identity that reaches it. A gap bound to another
// scope leaves this one decided (spec pose-storage-reference-closure R3).
func (g *storageReferences) covers(scope string) bool {
	if scope == "" {
		for pin := range g.pins[""] {
			if pin.kind == "coverage" {
				return false
			}
		}
		return true
	}
	reasons, complete := g.explain(scope)
	return complete && !slices.ContainsFunc(reasons, func(r StorageReason) bool { return r.Kind == "coverage" })
}

// finish binds the plan to the identity of what it selects. A gap blocks an
// effect; a document the plan keeps anyway stays kept.
func (p *CleanupPlan) finish(root, binding string) {
	if (!p.Complete || p.Revision == "") && (p.Action != "keep" || p.Selection == "") {
		p.Action, p.Reason, p.Recovered = "block", "incomplete-coverage", 0
	}
	p.Digest = storageDigest([]any{"storage-cleanup/v1", *p, binding})
	if p.Action == "quarantine" && !p.checkpointSlotAvailable(root) {
		p.Action, p.Reason, p.Digest = "block", "occupied-quarantine", ""
		p.Digest = storageDigest([]any{"storage-cleanup/v1", *p, binding})
	}
}

func (b cleanupBase) checkpoint(root, selection string) (CleanupPlan, error) {
	p := b.plan
	p.Selection = selection
	ref := "spec:" + strings.TrimSuffix(strings.TrimPrefix(path.Base(selection), "spec-"), ".json")
	p.Complete = p.Complete && b.graph.covers(ref)
	binding, err := p.previewCheckpoint(root)
	if err != nil {
		return CleanupPlan{}, err
	}
	if b.declared {
		p.Action, p.Reason = "block", "shared-protections"
	}
	p.finish(root, binding)
	return p, nil
}

// document plans one note or report. Each preview reads the held entry again,
// both of them under lock included.
func (b cleanupBase) document(ctx context.Context, root, selection string, now time.Time) (CleanupPlan, error) {
	var empty CleanupPlan
	family, name := path.Dir(selection), path.Base(selection)
	notes := family == InstanceRel(root, "knowledge")
	archived := family == InstanceRel(root, "reports")+"/archive"
	if !notes && !archived && family != InstanceRel(root, "reports") || path.Clean(selection) != selection || strings.ContainsAny(selection, "\\\r\n") || !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md") || ValidateArtifactPathSyntax(selection) != nil {
		return empty, errors.New("select one project knowledge note or report")
	}
	p := b.plan
	p.Selection = selection
	p.Class = StorageArtifact(b.graph.inventory.Layout, selection).Custody().Class
	dir, err := OpenInstanceDir(root, family, false)
	if err != nil {
		return empty, errors.New("unavailable document directory")
	}
	defer dir.Close()
	data, info, exists, err := ReadRegularIn(dir, name, storageRecordLimit)
	if err != nil || !exists || !ownedByCurrentUser(path.Join(root, selection), info) || fileIdentity(info) == "" {
		return empty, errors.New("selected document unavailable or unowned")
	}
	p.Bytes = info.Size()
	p.Object = sha256Prefixed(data)
	p.Reason = "retained"
	older := func(days int) bool {
		if len(name) <= 11 || name[10] != '-' {
			return false
		}
		date, err := time.Parse(time.DateOnly, name[:10])
		return err == nil && date.Before(now.UTC().AddDate(0, 0, -days))
	}
	switch {
	case archived:
		// The plan never removes what the whole observation leaves in doubt.
		p.Complete = p.Complete && len(b.graph.losses) == 0
		if older(reportPurgeDays) {
			p.removal(ctx, root, data)
		}
	case notes:
		fm, _ := SplitFrontmatter(string(data))
		expires, e := time.Parse(time.DateOnly, fm["expires_at"])
		if e == nil && expires.Before(now.UTC()) {
			p.Action, p.Reason = "archive", "expired-note"
		}
	case older(120):
		p.Action, p.Reason = "archive", "stale-report"
	}
	// Another name could still expose the same bytes afterwards.
	f, current, _, openErr := OpenRegularIn(dir, name, storageRecordLimit)
	if openErr != nil || f == nil {
		return empty, errors.New("selected document no longer available")
	}
	defer f.Close()
	if !os.SameFile(info, current) || !ExclusiveResidueFile(f) {
		p.Action, p.Reason = "block", "shared-document"
	}
	if b.declared {
		p.Action, p.Reason = "block", "shared-protections"
	}
	if !archived {
		if arc, e := OpenInstanceDir(root, family+"/archive", false); e == nil {
			_, e = arc.Lstat(name)
			arc.Close()
			if !os.IsNotExist(e) {
				p.Action, p.Reason = "block", "occupied-archive"
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return empty, errors.New("unsafe archive directory")
		}
	}
	if p.Action != "remove" {
		p.Recovered = 0
	}
	p.finish(root, fileIdentity(info))
	return p, nil
}

// cache plans one reproducible cache file. No reference can protect it, so a
// gap in them does not hold it, and the next reader computes it again.
func (b cleanupBase) cache(root, selection string) (CleanupPlan, error) {
	name := path.Base(selection)
	if name != CloseoutVerdictCache && name != TrailerDigestCache || path.Clean(selection) != selection {
		return CleanupPlan{}, errors.New("select one reproducible cache file")
	}
	dir, err := OpenInstanceDir(root, path.Dir(selection), false)
	if err != nil {
		return CleanupPlan{}, errors.New("unavailable cache directory")
	}
	defer dir.Close()
	f, info, exists, err := OpenRegularIn(dir, name, storageReadLimit)
	if err != nil || !exists || !ownedByCurrentUser(path.Join(root, selection), info) || fileIdentity(info) == "" {
		return CleanupPlan{}, errors.New("selected cache unavailable or unowned")
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, io.LimitReader(f, info.Size()+1)); err != nil || n != info.Size() {
		return CleanupPlan{}, ErrInstanceFileChanged
	}
	p := b.plan
	p.Selection, p.Class, p.Complete = selection, StorageDerived, true
	p.Bytes, p.Recovered = info.Size(), info.Size()
	p.Object = "sha256:" + hex.EncodeToString(h.Sum(nil))
	p.Action, p.Reason = "remove", "reproducible-cache"
	if !ExclusiveResidueFile(f) {
		p.Action, p.Reason, p.Recovered = "block", "shared-document", 0
	}
	p.finish(root, fileIdentity(info))
	return p, nil
}

// leftovers lists what `pose cleanup` would collect, within the limits of a
// maintenance round. They come and go with other runs, so they are not part of
// the plan's digest, and the plan never applies them.
func (b *CleanupBatch) leftovers(root string, now time.Time) {
	retention, err := HousekeepingRetentionHours(root)
	if err != nil {
		return
	}
	round := &MaintenanceRound{deadline: engineEffects().Now().Add(2 * time.Second), entries: 10000, listingLimit: 100000, treeLimit: 1000000, remaining: 1 << 40}
	scan, err := round.scanWithin(func(r *MaintenanceRound) (LeftoverScan, error) {
		return scanMaintenance(root, "", retention, now, r)
	})
	b.LeftoversPartial = err != nil || round.report.Partial != "" || len(scan.Problems) > 0
	for _, e := range scan.Entries {
		if e.Decision == LeftoverCollect {
			b.Items = append(b.Items, CleanupItem{Selection: filepath.Base(e.Path), Class: StorageTemporary, Complete: true, Action: "remove", Reason: e.Basis, Apply: CleanupByCollector, Bytes: e.Bytes, Recovered: e.Bytes})
		}
	}
}

// removal offers a removal only for bytes the bound commit holds: Git is the
// quarantine, and `git restore` takes the report back.
func (p *CleanupPlan) removal(ctx context.Context, root string, data []byte) {
	if _, err := os.Lstat(filepath.Join(root, path.Dir(p.Selection), ArchiveGuardName(path.Base(p.Selection)))); !os.IsNotExist(err) {
		p.Action, p.Reason = "block", "unrecorded-move"
		return
	}
	if held, _ := JournalHolds(root, p.Selection); held {
		p.Reason = "cited-by-journal"
		return
	}
	blob, err := storageGitRead(ctx, root, "cat-file", "blob", p.Revision+":"+p.Selection)
	if err != nil || p.Revision == "" || !bytes.Equal(blob, data) {
		p.Action, p.Reason = "block", "not-in-revision"
		return
	}
	p.Action, p.Reason, p.Recovered = "remove", "expired-report", p.Bytes
}

// PlanStorageCleanupBatch previews every provider from one observation.
func PlanStorageCleanupBatch(ctx context.Context, root string, now time.Time) (CleanupBatch, error) {
	base, err := observeCleanup(ctx, root, now)
	if err != nil {
		return CleanupBatch{}, err
	}
	b := CleanupBatch{CleanupPlan: base.plan, Gaps: base.graph.losses, Classes: base.graph.inventory.Classes, Items: []CleanupItem{}, base: base}
	b.Reason = "no-candidate"
	add := func(selection, apply string, p CleanupPlan, err error) {
		item := CleanupItem{Selection: selection, Class: StorageArtifact(base.graph.inventory.Layout, selection).Custody().Class, Action: "block", Reason: "unavailable", Complete: base.plan.Complete}
		if err == nil {
			item = CleanupItem{Selection: selection, Class: p.Class, Complete: p.Complete, Action: p.Action, Reason: p.Reason, Bytes: p.Bytes, Recovered: p.Recovered, Object: p.Object, Digest: p.Digest}
			if p.Action != "keep" && p.Action != "block" {
				item.Apply = apply
			}
		}
		b.Items = append(b.Items, item)
	}
	reports, notes := InstanceRel(root, "reports"), InstanceRel(root, "knowledge")
	for _, family := range []string{notes, notes + "/archive", reports, reports + "/archive"} {
		names, err := cleanupNames(root, family)
		if err != nil {
			return b, err
		}
		for _, name := range names {
			selection := family + "/" + name
			switch {
			case strings.HasPrefix(name, ".pose-archiving-"):
				// A move or removal stopped between its claim and its end. The
				// original is under this name.
				add(selection, "", CleanupPlan{Class: StorageUnknown, Complete: base.plan.Complete, Action: "block", Reason: "interrupted-operation"}, nil)
			case !strings.HasSuffix(name, ".md") || strings.EqualFold(name, "README.md"):
			case family == notes+"/archive":
				add(selection, "", CleanupPlan{Class: StoragePermanent, Complete: base.plan.Complete, Action: "keep", Reason: "permanent-record"}, nil)
			default:
				p, err := base.document(ctx, root, selection, now)
				add(selection, CleanupByBatch, p, err)
			}
		}
	}
	checkpoints := InstanceRel(root, closeoutCheckpointDir)
	names, err := cleanupNames(root, checkpoints)
	if err != nil {
		return b, err
	}
	for _, name := range names {
		if strings.HasPrefix(name, "spec-") && strings.HasSuffix(name, ".json") {
			p, err := base.plan, error(nil)
			p.Class, p.Action, p.Reason, p.Bytes = StorageOperational, "block", "incomplete-coverage", 0
			if p.Complete {
				// Judging one verifies its whole closeout: not worth it when
				// the observation already blocks every effect.
				p, err = base.checkpoint(root, checkpoints+"/"+name)
			}
			add(checkpoints+"/"+name, CleanupBySelection, p, err)
		}
	}
	caches := InstanceRel(root, "cache")
	names, err = cleanupNames(root, caches)
	if err != nil {
		return b, err
	}
	for _, name := range names {
		if name == CloseoutVerdictCache || name == TrailerDigestCache {
			p, err := base.cache(root, caches+"/"+name)
			add(caches+"/"+name, CleanupBySelection, p, err)
		} else if strings.HasPrefix(name, ".pose-archiving-") {
			add(caches+"/"+name, "", CleanupPlan{Class: StorageDerived, Complete: true, Action: "block", Reason: "interrupted-operation"}, nil)
		}
	}
	investigations := InstanceRel(root, "investigations")
	scopes, err := cleanupNames(root, investigations)
	if err != nil {
		return b, err
	}
	for _, scope := range scopes {
		names, err := cleanupNames(root, investigations+"/"+scope)
		if err != nil {
			return b, err
		}
		for _, name := range names {
			if strings.HasSuffix(name, "-findings.md") {
				selection := investigations + "/" + scope + "/" + name
				plan, err := PlanFindingsDisposition(root, selection, "keep", "")
				add(selection, CleanupByDisposition, CleanupPlan{Class: StorageOperational, Complete: base.plan.Complete, Action: "consolidate", Reason: "disposition-required", Object: plan.FindingsDigest}, err)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return b, err
	}
	taken := 0
	for i := range b.Items {
		item := &b.Items[i]
		if item.Apply != CleanupByBatch {
			continue
		}
		if taken == CleanupBatchLimit {
			item.Action, item.Reason, item.Apply, item.Recovered = "keep", "next-batch", "", 0
			continue
		}
		taken++
		b.Recovered += item.Recovered
	}
	if taken > 0 {
		b.Action, b.Reason = "batch", "applicable-items"
	}
	if !b.Complete || b.Revision == "" {
		b.Action, b.Reason = "block", "incomplete-coverage"
	}
	b.Digest = storageDigest([]any{"storage-cleanup-batch/v1", b.CleanupPlan, b.Gaps, b.Items})
	b.leftovers(root, now)
	return b, nil
}

// cleanupNames lists one directory in name order. An absent one is empty, and
// one that cannot be listed whole stops the plan.
func cleanupNames(root, family string) ([]string, error) {
	dir, err := OpenInstanceDir(root, family, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("unavailable directory " + family)
	}
	defer dir.Close()
	f, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	names, err := f.Readdirnames(storageMaxEntries + 1)
	if err != nil && err != io.EOF || len(names) > storageMaxEntries {
		return nil, errors.New("directory not listed whole: " + family)
	}
	slices.Sort(names)
	return names, nil
}

// Confirm judges one item again, under the lock its effect holds: the same
// document, owner, dependents, commit and day, and no protection declared
// since. The items before it changed the census, which is not compared.
func (b CleanupBatch) Confirm(ctx context.Context, root string, item CleanupItem, now time.Time) error {
	changed := errors.New("cleanup inputs changed under lock")
	if now.UTC().Format(time.DateOnly) != b.Day || storageHead(ctx, root) != b.Revision {
		return changed
	}
	if _, err := os.Lstat(filepath.Join(root, InstanceRel(root, "policy/storage-retention.json"))); !os.IsNotExist(err) {
		return changed
	}
	p, err := b.base.document(ctx, root, item.Selection, now)
	if err != nil || p.Digest != item.Digest || p.Action != item.Action {
		return changed
	}
	return nil
}

// ArchiveGuardName is the purge guard of an archived name: a fixed-length
// name a purge never lists, written before a move into the archive and
// removed once the move is recorded or undone, so an original an
// interrupted or failed move leaves unjournaled in the archive is never
// purged (batch round 41, knowledge Protection11).
func ArchiveGuardName(base string) string {
	sum := sha256.Sum256([]byte(base))
	return ".pose-purge-guard-" + hex.EncodeToString(sum[:16])
}

// journalResolved memoizes, per journal content, the paths the relocation
// journal resolves a recorded path to: each candidate reads the journal
// once, and its chains are resolved once per content, not once per
// candidate (batch round 32, N6).
var journalResolved struct {
	sync.Mutex
	key      string
	resolved map[string]bool
}

// JournalHolds reports an archived file the relocation journal names as a
// destination, or resolves a recorded path to through later moves, such as
// its archive directory moved after it (batch round 31, Chain), with why it
// is held. rel is relative to the project, with slashes.
func JournalHolds(root, rel string) (bool, string) {
	store := Store{Root: root}
	entries, err := Evidence(store).ReadRelocations()
	if err != nil {
		// An unreadable journal cannot rule a citation out.
		return true, "the relocation journal cannot be read, so whether a recorded path resolves to it is unknown: " + err.Error()
	}
	raw, _ := json.Marshal(entries)
	sum := sha256.Sum256(raw)
	key := filepath.Clean(root) + "\x00" + hex.EncodeToString(sum[:])
	journalResolved.Lock()
	defer journalResolved.Unlock()
	if journalResolved.key != key {
		resolved := map[string]bool{}
		for _, e := range entries {
			resolved[e.To] = true
			if r, err := Evidence(store).ResolveRelocatedPath(e.From); err == nil {
				resolved[filepath.ToSlash(r)] = true
			}
		}
		journalResolved.key, journalResolved.resolved = key, resolved
	}
	// A directory the journal moved carries its children: a file under a
	// recorded or resolved directory is held as the directory is, so an
	// archive moved before the journal named its files is not purged
	// (batch round 32, N1).
	for p := rel; p != ""; {
		if journalResolved.resolved[p] {
			if p == rel {
				return true, "the relocation journal resolves a recorded path to it"
			}
			return true, "the relocation journal moved its directory " + p
		}
		i := strings.LastIndex(p, "/")
		if i < 0 {
			break
		}
		p = p[:i]
	}
	return false, ""
}
