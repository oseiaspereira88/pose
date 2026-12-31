package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func layoutNow() string { return engineEffects().Now().UTC().Format(time.RFC3339) }

// The layout migrator moves a layout-1 instance to layout 2 with a plan a
// person previews, applies and resumes after an interruption (ADR
// instance-layout-by-purpose; spec pose-instance-layout-migrator). Every move
// is a directory or file rename recorded in the relocation journal; nothing
// sealed is rewritten, and layout_version 2 is published only after every
// destination is verified.
//
// The plan binds each move to a fingerprint of its source (every path, kind,
// size, mode and modification time under it, and a file's content),
// revalidated before the move is made; apply runs under the governance write
// guard; the checkpoint and the project file are published atomically; a
// resumed checkpoint is validated against the plan it names before anything
// moves (batch review F1-F6, F15).

// layoutV2ReadersReady says the engine's readers resolve every .pose/ path
// through the instance layout, so the migration is applied and new
// instances are installed in layout 2 (spec pose-instance-layout-switch R1).
// While it was false the preview alone worked.
var layoutV2ReadersReady = layoutV2ReadinessOverride == "ready"

// LayoutV2ReadersReady reports whether this build applies the layout
// migration.
func LayoutV2ReadersReady() bool { return layoutV2ReadersReady }

// layoutV2ReadinessOverride is "ready" by default since R1; a build made
// with -ldflags "-X .../internal/pose.layoutV2ReadinessOverride=not-ready"
// keeps the preview-only engine of before the switch, for a rehearsal that
// needs it.
var layoutV2ReadinessOverride = "ready"

// LayoutMove is one rename of the plan.
type LayoutMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	Dir  bool   `json:"dir"`
	// Input is the fingerprint of the source when the plan was made.
	Input string `json:"input"`
}

// LayoutPlan is the preview of a migration.
type LayoutPlan struct {
	// PendingCheckpoint is the digest of an interrupted migration's plan,
	// which an apply resumes; the preview's own digest is not the one to
	// apply then (batch round 27, N10-PreviewResumeAdvice).
	PendingCheckpoint string       `json:"pending_checkpoint,omitempty"`
	SchemaVersion     int          `json:"schema_version"`
	FromVersion       int          `json:"from_version"`
	ToVersion         int          `json:"to_version"`
	Moves             []LayoutMove `json:"moves"`
	Stays             []string     `json:"stays"`
	Unknown           []string     `json:"unknown"`
	Conflicts         []string     `json:"conflicts"`
	// Publication is the digest of the ignore rewrite and the layout-2
	// declaration the apply publishes: the approval binds them as it binds
	// the moves (batch round 26, N9PublicationInputs).
	Publication string `json:"publication,omitempty"`
	// IgnoreSource is the digest of the ignore file as the preview read it,
	// before any rewrite: a fresh apply admits only that input, so an edit
	// that already gives the final rules is not taken for the migration's
	// own rewrite; a resume reads the plan its checkpoint kept, and the
	// publication digest then admits the final bytes (batch round 28,
	// N11FreshPublication).
	IgnoreSource string `json:"ignore_source,omitempty"`
	Digest       string `json:"digest"`
}

// layoutPlanSchema 2 binds each move's input fingerprint; 3 binds the
// publication inputs too (batch round 26, N9PublicationInputs).
const layoutPlanSchema = 3

// layoutRootFixed stay at the root of .pose/ in every layout. review-private
// and private-evidence belong to this worktree only. Never enumerate or
// relocate their contents (ADR review-private-access-and-placement).
// .locks is the engine's own writer-lock directory outside Git: it stays
// where it is in both layouts (batch round 28, Cache13LockInventory).
var layoutRootFixed = map[string]bool{"project.json": true, "schema-version": true, "LICENSE": true, "NOTICE": true, "README.md": true, "migrations": true, "cache": true, "knowledge": true, "review-private": true, "private-evidence": true, ".locks": true}

// layoutJournalDir is where the layout-2 journal lives under root.
func layoutJournalDir(root string) string {
	return filepath.Join(root, filepath.FromSlash(instancePrefix+mapLayoutV2("relocations")))
}

// layoutFingerprint is the fingerprint of a source: for a file its mode, size
// and content digest; for a directory every entry's relative path, kind,
// mode, size and content digest, so it is the same after a rename and binds
// a content change that kept the size and the time (batch round 16 of
// pose-instance-layout-migrator, N1). A link anywhere is refused.
//
// family says which instance directory full is, by the move that names it,
// never by its base name: layoutFamilyJournal for the moved journal,
// layoutFamilyTransfers for the transfers directory, "" for anything else.
// Only those leave their own residue out (batch round 24, N7-FingerprintFamily).
func layoutFingerprint(full, family string) (string, error) {
	return layoutFingerprintSkipping(full, family, isSelfRelocationRecord)
}

// The instance directories whose fingerprint leaves out their own residue.
const (
	layoutFamilyJournal   = "journal"
	layoutFamilyTransfers = "transfers"
)

// layoutFamilyOf is the family of the move source from, named relative to
// the instance or with its instance directory: only a top-level entry has a
// family.
func layoutFamilyOf(from string) string {
	if dir := path.Dir(from); dir != "." && dir != path.Dir(layoutDeclarationRel) {
		return ""
	}
	switch path.Base(from) {
	case "relocations":
		return layoutFamilyJournal
	case "transfers":
		return layoutFamilyTransfers
	}
	return ""
}

// layoutFingerprintSkipping is layoutFingerprint leaving out the files skip
// names.
func layoutFingerprintSkipping(full, family string, skip func(string) bool) (string, error) {
	info, err := os.Lstat(full)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("pose: %s is a link; move it by hand", full)
	}
	h := sha256.New()
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("pose: %s is not a regular file", full)
		}
		// A file beyond the relocation content bound is refused before it
		// is read, not after (batch round 28, N11StandalonePreviewBound).
		if info.Size() > relocationContentMaxBytes {
			return "", fmt.Errorf("pose: %s exceeds %d bytes; move it by hand", full, relocationContentMaxBytes)
		}
		raw, err := ReadRegularFileBounded(full, info, relocationContentMaxBytes)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "file|%o|%d|%s", info.Mode().Perm(), len(raw), relocationDigest(raw))
		return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
	}
	err = filepath.WalkDir(full, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		entry, err := d.Info()
		if err != nil {
			return err
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("pose: %s is a link; move it by hand", p)
		}
		// The write guard's own lock, which the migration holds, is not
		// part of what it moves; a directory's entries stand for it, not
		// its modification time, which the lock changes.
		// Only the lock at its place, directly in the moved transfers
		// directory, is left out; a file of that name anywhere else is
		// content the plan moves (batch round 23, N6Fingerprint).
		if d.Name() == ".authority-transfer.lock" && filepath.Dir(p) == full && family == layoutFamilyTransfers {
			return nil
		}
		// The journal writer's staging file is residue of an interrupted
		// write, removed under the guard before the moves (N13).
		if staging, _ := filepath.Match(".relocation.*.tmp", d.Name()); staging && entry.Mode().IsRegular() && filepath.Dir(p) == full && family == layoutFamilyJournal {
			return nil
		}
		// The journal's record of its own move is written into its
		// destination after the move: it is not what the plan moved
		// (batch review round 3, F3).
		if !entry.IsDir() && filepath.Dir(p) == full && family == layoutFamilyJournal && skip(p) {
			return nil
		}
		rel, _ := filepath.Rel(full, p)
		if entry.IsDir() {
			fmt.Fprintf(h, "%q|dir|%o\n", filepath.ToSlash(rel), entry.Mode().Perm())
			return nil
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("pose: %s is not a regular file", p)
		}
		content, err := layoutFileDigest(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q|file|%o|%d|%s\n", filepath.ToSlash(rel), entry.Mode().Perm(), entry.Size(), content)
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// layoutFileDigest streams a file's content digest.
func layoutFileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// layoutAncestorsSafe refuses a destination whose ancestors under .pose/
// include a link (batch review F5).
func layoutAncestorsSafe(root, rel string) error {
	base := filepath.Join(root, ".pose")
	dir := filepath.Dir(filepath.Join(root, filepath.FromSlash(rel)))
	for dir != base && strings.HasPrefix(dir, base+string(filepath.Separator)) {
		info, err := os.Lstat(dir)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("pose: %s is a link; a destination cannot pass through it", dir)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		dir = filepath.Dir(dir)
	}
	return nil
}

// readProjectDocument reads .pose/project.json as a JSON object, before any
// move (batch review F6). An absent file is an empty object; any other read
// failure, or a document that is not an object, is an error.
//
// Members are kept as raw JSON, so the migration republishes every member it
// does not set byte for byte: a large integer is never rounded through a
// float (batch round 14, F13).
func readProjectDocument(root string) (map[string]json.RawMessage, error) {
	doc, _, err := layoutProjectInput(root)
	return doc, err
}

func layoutProjectInput(root string) (map[string]json.RawMessage, string, error) {
	// The declaration reader's own contract: a regular file of at most
	// 1 MiB (batch round 25, N8-Store).
	raw, err := readLayoutDeclaration(filepath.Join(root, ".pose", "project.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]json.RawMessage{}, "absent", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("pose: .pose/project.json cannot be read: %w", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, "", fmt.Errorf("pose: .pose/project.json is not a JSON object")
	}
	return doc, digestBytes(raw), nil
}

// PlanLayoutMigration previews the move of root to layout 2.
func (s LayoutMigrator) PlanLayoutMigration() (LayoutPlan, error) {
	plan := LayoutPlan{SchemaVersion: layoutPlanSchema, FromVersion: InstanceLayoutVersion(s.root), ToVersion: LayoutVersion2, Moves: []LayoutMove{}, Stays: []string{}, Unknown: []string{}, Conflicts: []string{}}
	if plan.FromVersion != LayoutVersion1 {
		return plan, fmt.Errorf("pose: the instance already declares layout version %d", plan.FromVersion)
	}
	if _, err := readProjectDocument(s.root); err != nil {
		return plan, err
	}
	base := filepath.Join(s.root, ".pose")
	if info, err := os.Lstat(base); err != nil || !info.IsDir() {
		return plan, fmt.Errorf("pose: %s is not the instance directory", base)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return plan, err
	}
	consider := func(rel string, entry fs.DirEntry) error {
		if layoutRootFixed[rel] {
			plan.Stays = append(plan.Stays, rel)
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			plan.Conflicts = append(plan.Conflicts, rel+" (a link; move it by hand)")
			return nil
		}
		to := mapLayoutV2(rel)
		if to == rel {
			plan.Unknown = append(plan.Unknown, rel)
			return nil
		}
		// Only a missing destination is free; one that exists or cannot be
		// inspected is not (batch review F15).
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(to))); err == nil {
			plan.Conflicts = append(plan.Conflicts, rel+" -> "+to+" (the destination exists)")
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("pose: the destination %s cannot be inspected: %w", to, err)
		}
		if err := layoutAncestorsSafe(s.root, instancePrefix+to); err != nil {
			plan.Conflicts = append(plan.Conflicts, rel+" -> "+to+" ("+err.Error()+")")
			return nil
		}
		input, err := layoutFingerprint(filepath.Join(base, filepath.FromSlash(rel)), layoutFamilyOf(rel))
		if err != nil {
			plan.Conflicts = append(plan.Conflicts, rel+" ("+err.Error()+")")
			return nil
		}
		plan.Moves = append(plan.Moves, LayoutMove{From: instancePrefix + rel, To: instancePrefix + to, Dir: entry.IsDir(), Input: input})
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		// transfers/ holds the write guard's lock, which the migration
		// holds: its other entries move one by one, the lock never does, and
		// a transfers/ with only the lock moves nothing, whether or not the
		// guard created it after the preview (batch review round 3 of
		// pose-instance-layout-migrator, F1, F2).
		if name == "transfers" && entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			children, err := os.ReadDir(filepath.Join(base, "transfers"))
			if err != nil {
				return plan, err
			}
			for _, child := range children {
				if child.Name() == ".authority-transfer.lock" {
					continue
				}
				if err := consider("transfers/"+child.Name(), child); err != nil {
					return plan, err
				}
			}
			continue
		}
		if name == "indexes" && entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			// indexes/ splits: editable inputs to governance, the published
			// set to index/.
			children, err := os.ReadDir(filepath.Join(base, "indexes"))
			if err != nil {
				return plan, err
			}
			for _, child := range children {
				if err := consider("indexes/"+child.Name(), child); err != nil {
					return plan, err
				}
			}
			continue
		}
		if err := consider(name, entry); err != nil {
			return plan, err
		}
	}
	if err := planRootReport(s.root, &plan); err != nil {
		plan.Conflicts = append(plan.Conflicts, err.Error())
	}
	// The journal moves first: every later move is recorded in its
	// destination.
	sort.Slice(plan.Moves, func(i, j int) bool {
		ri, rj := plan.Moves[i].From == ".pose/relocations", plan.Moves[j].From == ".pose/relocations"
		if ri != rj {
			return ri
		}
		return plan.Moves[i].From < plan.Moves[j].From
	})
	// What the apply checks before its first move is checked here too, so
	// the preview lists every incompatibility it can foresee: the journal
	// records, the ignore rewrite and the layout-2 declaration (batch round
	// 23, N6Preview). Each is read-only.
	if len(plan.Moves) > 0 {
		journal := layoutJournalDir(s.root)
		if err := preflightLayoutRecords(s.root, journal, plan.Moves); err != nil {
			plan.Conflicts = append(plan.Conflicts, "journal: "+err.Error())
		}
	}
	// The publication preflights run for a plan with no move too: the apply
	// rewrites the ignore rules and declares layout 2 whatever it moved
	// (batch round 24, N7-PreviewEmpty).
	if publication, err := layoutPublicationDigest(s.root, plan.Moves); err != nil {
		plan.Conflicts = append(plan.Conflicts, err.Error())
	} else {
		plan.Publication = publication
	}
	plan.IgnoreSource = "absent"
	if info, lerr := os.Lstat(filepath.Join(s.root, ".gitignore")); lerr == nil && info.Mode().IsRegular() {
		if raw, rerr := ReadRegularFileBounded(filepath.Join(s.root, ".gitignore"), info, ignoreFileMaxBytes); rerr == nil {
			plan.IgnoreSource = digestBytes(raw)
		} else {
			plan.Conflicts = append(plan.Conflicts, "ignore rules: "+rerr.Error())
		}
	} else if lerr == nil {
		plan.IgnoreSource = "kind:" + info.Mode().Type().String()
	}
	// The checkpoint is checked as apply checks it: a directory that is
	// not the instance's, or a checkpoint apply cannot resume, is a
	// conflict here too, and a checkpoint it can resume is named, since
	// apply resumes it and not this plan (batch round 26,
	// N9CheckpointPreview).
	if err := confineCheckpointDir(s.root); err != nil {
		plan.Conflicts = append(plan.Conflicts, "checkpoint: "+err.Error())
	} else if raw, err := readLayoutProgress(s.root); err == nil {
		var progress layoutProgress
		if jerr := json.Unmarshal(raw, &progress); jerr != nil {
			plan.Conflicts = append(plan.Conflicts, "checkpoint: it is not valid: "+jerr.Error())
		} else if verr := validateLayoutProgress(progress, progress.PlanDigest); verr != nil {
			plan.Conflicts = append(plan.Conflicts, "checkpoint: it cannot be resumed: "+verr.Error())
		} else {
			plan.Conflicts = append(plan.Conflicts, "checkpoint: an interrupted migration of plan "+progress.PlanDigest+" is in progress; apply resumes it with that digest")
			plan.PendingCheckpoint = progress.PlanDigest
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		plan.Conflicts = append(plan.Conflicts, "checkpoint: it cannot be read: "+err.Error())
	}
	sort.Strings(plan.Stays)
	sort.Strings(plan.Unknown)
	sort.Strings(plan.Conflicts)
	plan.Digest = layoutPlanDigest(plan)
	return plan, nil
}

// layoutPublication is what the apply publishes besides the moves: the
// ignore file's final bytes, whether they need a write, and the layout-2
// declaration, with their digest.
type layoutPublication struct {
	Ignore        []byte
	IgnoreRewrite bool
	Declaration   []byte
	Digest        string
}

// layoutPublicationCandidate reads the inputs once and derives what would
// be published from them; the apply compares its digest with the plan's
// and publishes these same bytes (batch round 27, N10-PublicationBinding).
// The digest binds the ignore file's final bytes, whether or not they still
// need a write, so a resumed apply whose rewrite already ran finds the same
// digest (N10-PublicationResume).
func layoutPublicationCandidate(root string, moves []LayoutMove) (layoutPublication, error) {
	content, changed, err := planIgnoreRewrite(root, moves)
	if err != nil {
		return layoutPublication{}, errors.New("ignore rules: " + err.Error())
	}
	out := layoutPublication{Ignore: content, IgnoreRewrite: len(changed) > 0}
	if !out.IgnoreRewrite {
		out.Ignore = nil
		path := filepath.Join(root, ".gitignore")
		if info, lerr := os.Lstat(path); lerr == nil && info.Mode().IsRegular() {
			if out.Ignore, err = ReadRegularFileBounded(path, info, ignoreFileMaxBytes); err != nil {
				return layoutPublication{}, errors.New("ignore rules: " + err.Error())
			}
		}
	}
	project, source, err := layoutProjectInput(root)
	if err != nil {
		return layoutPublication{}, errors.New("declaration: " + err.Error())
	}
	if out.Declaration, err = layoutDeclarationCandidate(project); err != nil {
		return layoutPublication{}, errors.New("declaration: " + err.Error())
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%d\x00", len(out.Ignore))
	h.Write(out.Ignore)
	h.Write(out.Declaration)
	// The declaration is the last rename. Until then its original bytes must still match.
	h.Write([]byte(source))
	out.Digest = "sha256:" + hex.EncodeToString(h.Sum(nil))
	return out, nil
}

// layoutPublicationDigest is the digest of layoutPublicationCandidate.
func layoutPublicationDigest(root string, moves []LayoutMove) (string, error) {
	c, err := layoutPublicationCandidate(root, moves)
	return c.Digest, err
}

func layoutPlanDigest(plan LayoutPlan) string {
	plan.Digest = ""
	raw, _ := json.Marshal(plan)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// layoutProgress is what an interrupted apply resumes from.
type layoutProgress struct {
	SchemaVersion int        `json:"schema_version"`
	PlanDigest    string     `json:"plan_digest"`
	Plan          LayoutPlan `json:"plan"`
	Done          []string   `json:"done"`
}

func layoutProgressPath(root string) string {
	return filepath.Join(root, ".pose", "migrations", "layout-2.json")
}

// ignoreFileMaxBytes bounds the .gitignore the migration reads and writes.
const ignoreFileMaxBytes = 1 << 20

// layoutProgressMaxBytes bounds the checkpoint: it lists the plan's moves.
const layoutProgressMaxBytes = 8 << 20

// readLayoutProgress reads the checkpoint through the confined directory
// handle: no link at any component, a regular file, within its bound (batch
// round 16 of pose-instance-layout-migrator, N3). A missing checkpoint is
// fs.ErrNotExist.
func readLayoutProgress(root string) ([]byte, error) {
	dir, err := OpenInstanceDir(root, ".pose/migrations", false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	raw, _, exists, err := ReadRegularIn(dir, "layout-2.json", layoutProgressMaxBytes)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fs.ErrNotExist
	}
	return raw, nil
}

// PendingLayoutMigration returns the digest of an interrupted migration's
// plan, or "" when none is recorded (batch review F10).
func PendingLayoutMigration(root string) (string, error) {
	raw, err := readLayoutProgress(root)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var progress layoutProgress
	if err := json.Unmarshal(raw, &progress); err != nil {
		return "", fmt.Errorf("pose: the migration checkpoint is not valid: %w", err)
	}
	// The checkpoint is validated as the apply validates it: a preview never
	// says it would resume one the apply refuses (batch round 28,
	// N11PendingUpdatePreview).
	if err := validateLayoutProgress(progress, progress.PlanDigest); err != nil {
		return "", fmt.Errorf("pose: the migration checkpoint is not valid: %w", err)
	}
	return progress.PlanDigest, nil
}

// validateLayoutProgress checks a checkpoint before anything moves: its
// schema, that its plan is the one its digest names, that every move is a
// canonical move the layout map makes, and that the completed moves are the
// plan's first moves, in order (batch review F4).
func validateLayoutProgress(progress layoutProgress, planDigest string) error {
	if progress.SchemaVersion != 1 || progress.PlanDigest != planDigest || progress.Plan.SchemaVersion != layoutPlanSchema {
		return errors.New("the checkpoint is not one this engine writes for that plan")
	}
	if layoutPlanDigest(progress.Plan) != planDigest || progress.Plan.Digest != planDigest {
		return errors.New("the checkpoint's plan does not have its digest")
	}
	if len(progress.Plan.Unknown) > 0 || len(progress.Plan.Conflicts) > 0 {
		return errors.New("the checkpoint's plan has unknown entries or conflicts")
	}
	for _, move := range progress.Plan.Moves {
		from, err := cleanRelocationPath(move.From)
		if err == nil && from == move.From && rootReportName(from) && !move.Dir && move.To == rootReportDestination(from) {
			continue
		}
		if err != nil || from != move.From || !strings.HasPrefix(from, instancePrefix) {
			return fmt.Errorf("move source %q is not canonical", move.From)
		}
		rel := strings.TrimPrefix(from, instancePrefix)
		if layoutRootFixed[rel] || instancePrefix+mapLayoutV2(rel) != move.To || move.To == move.From {
			return fmt.Errorf("move %s -> %s is not one the layout map makes", move.From, move.To)
		}
	}
	if len(progress.Done) > len(progress.Plan.Moves) {
		return errors.New("the checkpoint records more completed moves than its plan has")
	}
	for i, done := range progress.Done {
		if progress.Plan.Moves[i].From != done {
			return errors.New("the completed moves are not the plan's first moves, in order")
		}
	}
	return nil
}

// publishLayoutFile writes a migration record whole: a synced temporary file
// in the same directory, renamed over the target (batch review F3).
func publishLayoutFile(target string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if info, err := os.Lstat(target); err == nil {
		if !info.Mode().IsRegular() {
			tmp.Close()
			return fmt.Errorf("pose: %s is not a regular file", target)
		}
		if err := tmp.Chmod(info.Mode().Perm()); err != nil {
			tmp.Close()
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

// ErrLayoutReadersNotReady refuses an apply while engine readers would not
// find layout-2 paths.
var ErrLayoutReadersNotReady = errors.New("pose: this engine still reads some .pose/ paths outside the layout resolver; the layout 2 migration can be previewed but not applied yet")

// ApplyLayoutMigration applies the plan whose digest the person previewed,
// or resumes an interrupted apply of it, under the governance write guard,
// so no other governed writer of the instance runs meanwhile (batch review
// F2).
func (s LayoutMigrator) ApplyLayoutMigration(planDigest string) (LayoutPlan, error) {
	return s.ApplyLayoutMigrationUnder(planDigest, nil)
}

// ApplyLayoutMigrationUnder is ApplyLayoutMigration with a precondition
// checked under the writer lease, before anything moves: what a caller
// checked before taking it, such as a clean Git status, is checked again
// where no other writer can change it (batch round 16 of
// pose-instance-layout-migrator, N5).
func (s LayoutMigrator) ApplyLayoutMigrationUnder(planDigest string, precondition func() error) (LayoutPlan, error) {
	if !layoutV2ReadersReady {
		return LayoutPlan{}, ErrLayoutReadersNotReady
	}
	// The migration writes the native filesystem: a store that only
	// previews its writes cannot apply it (batch round 14, F14).
	if s.files.Preview() != nil {
		return LayoutPlan{}, errors.New("pose: a preview store cannot apply the layout migration; preview it with `pose migrate layout --dry-run`")
	}
	var plan LayoutPlan
	err := s.guard("layout.migrate", func(locked LayoutMigrator) error {
		if precondition != nil {
			if err := precondition(); err != nil {
				return err
			}
		}
		var err error
		plan, err = locked.applyLayoutMigration(planDigest)
		return err
	})
	if err != nil {
		return plan, err
	}
	// With layout 2 published, its writer lock is the one to take: the
	// barrier replaces the layout-1 directory paths, the layout-1 lock's
	// included, with barrier files (spec pose-instance-layout-switch R7,
	// R9). A barrier left partial is completed by `pose update`.
	err = s.guard("layout.barrier", func(LayoutMigrator) error {
		left, err := EnsureLayoutBarrier(s.root)
		if err == nil && len(left) > 0 {
			err = fmt.Errorf("pose: layout 2 is published, and %s still hold content at layout-1 paths, so no barrier was put there; move it into its layout-2 place and run pose update", strings.Join(left, ", "))
		}
		return err
	})
	return plan, err
}

func (s LayoutMigrator) applyLayoutMigration(planDigest string) (LayoutPlan, error) {
	var plan LayoutPlan
	// The checkpoint lives in .pose/migrations, which must be a directory of
	// the instance, never a link out of it (batch round 14, F4).
	if err := confineCheckpointDir(s.root); err != nil {
		return LayoutPlan{}, err
	}
	progress := layoutProgress{SchemaVersion: 1, Done: []string{}}
	project, err := readProjectDocument(s.root)
	if err != nil {
		return LayoutPlan{}, err
	}
	raw, readErr := readLayoutProgress(s.root)
	resumingPublication := false
	switch {
	case readErr == nil:
		if err := json.Unmarshal(raw, &progress); err != nil {
			return LayoutPlan{}, fmt.Errorf("pose: the migration checkpoint %s is not valid: %w", layoutProgressPath(s.root), err)
		}
		if err := validateLayoutProgress(progress, planDigest); err != nil {
			return LayoutPlan{}, fmt.Errorf("pose: the migration checkpoint %s cannot be resumed: %w", layoutProgressPath(s.root), err)
		}
		plan = progress.Plan
		resumingPublication = len(progress.Done) == len(plan.Moves)
		// The ignore rewrite can only have run after the last move was recorded.
		if len(progress.Done) < len(plan.Moves) {
			source := "absent"
			name := filepath.Join(s.root, ".gitignore")
			if info, err := os.Lstat(name); err == nil {
				raw, err := ReadRegularFileBounded(name, info, ignoreFileMaxBytes)
				if err != nil {
					return plan, err
				}
				source = digestBytes(raw)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return plan, err
			}
			if source != plan.IgnoreSource {
				return plan, errors.New("pose: .gitignore changed since the preview before all moves were recorded")
			}
		}
	case errors.Is(readErr, fs.ErrNotExist):
		fresh, err := s.PlanLayoutMigration()
		if err != nil {
			return LayoutPlan{}, err
		}
		if fresh.Digest != planDigest {
			return LayoutPlan{}, fmt.Errorf("pose: the instance changed since the preview (plan %s, now %s); preview again", planDigest, fresh.Digest)
		}
		if len(fresh.Unknown) > 0 || len(fresh.Conflicts) > 0 {
			return LayoutPlan{}, fmt.Errorf("pose: the plan has %d unknown entries and %d conflicts; resolve them and preview again", len(fresh.Unknown), len(fresh.Conflicts))
		}
		plan = fresh
		progress.PlanDigest, progress.Plan = plan.Digest, plan
	default:
		return LayoutPlan{}, fmt.Errorf("pose: the migration checkpoint cannot be read: %w", readErr)
	}
	journal := layoutJournalDir(s.root)
	save := func() error {
		raw, _ := json.MarshalIndent(progress, "", "  ")
		return publishLayoutFile(layoutProgressPath(s.root), append(raw, '\n'))
	}
	// What recording a move needs is checked before the first move: a born
	// HEAD to name the commit, and a journal directory inside the project.
	// A move whose recording still fails is credited only after it is
	// recorded, so a resume records it (batch review round 3,
	// migration-journal-preflight).
	if len(progress.Done) < len(plan.Moves) {
		if _, err := relocationCommit(s.root); err != nil {
			return plan, fmt.Errorf("pose: the migration records each move with its commit, and none can be named (%v); commit first, then apply", err)
		}
		// The journal's destination is not created here: the journal's own
		// move must find it absent.
		if _, err := os.Lstat(journal); err == nil {
			if err := confineRelocationDir(NativeFiles(), s.root, journal); err != nil {
				return plan, err
			}
		}
		// The record each remaining move will write is built and checked
		// now: a conflicting record or one past the entry bound stops the
		// migration before anything moves (batch round 16, N4).
		if err := preflightLayoutRecords(s.root, journal, plan.Moves[len(progress.Done):]); err != nil {
			return plan, err
		}
	}
	// What publication needs is checked before the first move too: the
	// ignore rewrite and the layout-2 declaration (batch round 16, N4, N8,
	// N15).
	if len(progress.Done) == 0 {
		if _, _, err := planIgnoreRewrite(s.root, plan.Moves); err != nil {
			return plan, err
		}
		if _, err := layoutDeclarationCandidate(project); err != nil {
			return plan, err
		}
	}
	// A journal write interrupted with the journal leaves its staging file
	// beside the entries; the migration holds the writer guard, so that
	// residue is no one's write in progress, and it is not an input of the
	// plan (batch round 16, N13).
	for _, dir := range []string{filepath.Join(s.root, ".pose", "relocations"), journal} {
		if err := removeJournalStagingResidue(dir); err != nil {
			return plan, err
		}
	}
	if err := save(); err != nil {
		return plan, err
	}
	for i, move := range plan.Moves {
		if i < len(progress.Done) {
			continue
		}
		from := filepath.Join(s.root, filepath.FromSlash(move.From))
		to := filepath.Join(s.root, filepath.FromSlash(move.To))
		if err := layoutAncestorsSafe(s.root, move.To); err != nil {
			return plan, err
		}
		_, fromErr := os.Lstat(from)
		_, toErr := os.Lstat(to)
		for _, probe := range []error{fromErr, toErr} {
			if probe != nil && !errors.Is(probe, fs.ErrNotExist) {
				return plan, fmt.Errorf("pose: %s or %s cannot be inspected: %w", move.From, move.To, probe)
			}
		}
		switch {
		case fromErr == nil && toErr == nil:
			return plan, fmt.Errorf("pose: both %s and %s exist; resolve by hand and resume", move.From, move.To)
		case fromErr == nil:
			// The source is still what the preview approved (batch review
			// F1).
			input, err := layoutFingerprint(from, layoutFamilyOf(move.From))
			if err != nil {
				return plan, err
			}
			if input != move.Input {
				if i > 0 || len(progress.Done) > 0 {
					return plan, fmt.Errorf("pose: %s changed since the preview, after %d of %d moves were made; restore it to what the preview approved and apply again to resume, or move the remaining entries by hand (the checkpoint %s lists what was done)", move.From, len(progress.Done), len(plan.Moves), layoutProgressPath(s.root))
				}
				// Nothing moved yet: the checkpoint written for this plan is
				// dropped, so a new preview's digest is accepted (batch round
				// 16, N11).
				if err := os.Remove(layoutProgressPath(s.root)); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return plan, fmt.Errorf("pose: %s changed since the preview and nothing was moved, but the checkpoint %s could not be removed (%v); remove it, then preview again", move.From, layoutProgressPath(s.root), err)
				}
				_ = os.Remove(filepath.Dir(layoutProgressPath(s.root)))
				return plan, fmt.Errorf("pose: %s changed since the preview; nothing was moved: preview again", move.From)
			}
			// A move into the cache goes into a cache that already ignores
			// itself, so nothing moved there is ever exposed to Git (batch
			// review round 3 of pose-instance-cache-family,
			// migration-creates-unignored-cache).
			if strings.HasPrefix(move.To, instancePrefix+mapLayoutV2("cache")+"/") {
				cache, handle, err := OpenInstanceCache(s.root)
				if err != nil {
					return plan, err
				}
				defer handle.Close()
				// Never recreate a discarded cache by pathname without its wildcard.
				if beforeCacheMove != nil {
					beforeCacheMove(cache)
				}
				if filepath.Dir(to) != cache {
					return plan, fmt.Errorf("pose: unexpected cache target %s", move.To)
				}
				held, herr := handle.Stat(".")
				named, nerr := os.Lstat(cache)
				raw, _, _, rerr := ReadRegularIn(handle, ".gitignore", int64(len(cacheIgnoreRule)))
				if herr != nil || nerr != nil || !os.SameFile(held, named) || rerr != nil || string(raw) != cacheIgnoreRule {
					return plan, errors.New("pose: cache disappeared or lost its ignore rule before the move")
				}
			} else if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return plan, err
			}
			if err := os.Rename(from, to); err != nil {
				return plan, err
			}
		case toErr != nil:
			return plan, fmt.Errorf("pose: neither %s nor %s exists", move.From, move.To)
		}
		// A move is credited only when the destination is the approved
		// source, moved: the same kind and fingerprint (batch review F15).
		info, err := os.Lstat(to)
		if err != nil || info.IsDir() != move.Dir {
			return plan, fmt.Errorf("pose: %s is not what the plan moves there", move.To)
		}
		if moved, err := layoutFingerprint(to, layoutFamilyOf(move.From)); err != nil || moved != move.Input {
			return plan, fmt.Errorf("pose: %s does not hold what %s held when the plan was made", move.To, move.From)
		}
		// The journal's own move goes into its destination too.
		if move.Dir {
			if err := recordDirectoryRelocationIn(journal, s.root, move.From, move.To, "layout-migration"); err != nil {
				return plan, err
			}
		} else if err := recordFileRelocationIn(journal, s.root, move.From, move.To, "layout-migration"); err != nil {
			return plan, err
		}
		progress.Done = append(progress.Done, move.From)
		if err := save(); err != nil {
			return plan, err
		}
	}
	// Before publishing, every move — the ones a previous run made too — is
	// verified again: the destination holds the approved source, of the same
	// kind, and the journal records the move (batch round 14, F3).
	recorded, err := readRelocationsIn(NativeFiles(), journal)
	if err != nil {
		return plan, err
	}
	// Each credited move has its record — the migration's, of the move's
	// kind, with the destination's digest for a file — and no other record
	// sends its source elsewhere; the journal's records from before the
	// migration survive unchanged (batch round 16 of
	// pose-instance-layout-migrator, N2).
	planned := map[string]bool{}
	for _, move := range plan.Moves {
		planned[move.From+"\x00"+move.To] = true
	}
	journaled := map[string]RelocationEntry{}
	for _, entry := range recorded {
		key := entry.From + "\x00" + entry.To
		if planned[key] && entry.Operation == "layout-migration" {
			journaled[key] = entry
		}
	}
	for _, entry := range recorded {
		for _, move := range plan.Moves {
			if entry.From == move.From && entry.To != move.To {
				return plan, fmt.Errorf("pose: the relocation journal also sends %s to %s, which conflicts with the migration's move to %s", entry.From, entry.To, move.To)
			}
			if entry.To == move.To && entry.From != move.From {
				return plan, fmt.Errorf("pose: the relocation journal also sends %s to %s, the destination of the migration's move of %s", entry.From, entry.To, move.From)
			}
		}
	}
	cachePrefix := instancePrefix + mapLayoutV2("cache") + "/"
	for _, move := range plan.Moves {
		to := filepath.Join(s.root, filepath.FromSlash(move.To))
		info, err := os.Lstat(to)
		// The cache may be deleted at any time, a migration's destination
		// in it too: its loss never stops the resume (batch round 14 of
		// pose-instance-cache-family, N8).
		if errors.Is(err, fs.ErrNotExist) && strings.HasPrefix(move.To, cachePrefix) {
			continue
		}
		if err != nil {
			return plan, fmt.Errorf("pose: %s is missing after the migration", move.To)
		}
		if info.IsDir() != move.Dir || info.Mode()&os.ModeSymlink != 0 {
			return plan, fmt.Errorf("pose: %s is not what the plan moved there", move.To)
		}
		// The journal also holds the records the migration wrote: without
		// them it holds exactly what it held when the plan was made.
		skip := isSelfRelocationRecord
		if to == journal {
			skip = func(p string) bool { return isMigrationRecordOf(p, planned) }
		}
		if moved, err := layoutFingerprintSkipping(to, layoutFamilyOf(move.From), skip); err != nil || moved != move.Input {
			return plan, fmt.Errorf("pose: %s no longer holds what %s held when the plan was made; restore it and apply again", move.To, move.From)
		}
		if _, ok := journaled[move.From+"\x00"+move.To]; !ok {
			return plan, fmt.Errorf("pose: the relocation journal does not record the move of %s to %s", move.From, move.To)
		}
		// Every record of the pair, not one chosen among them, agrees with
		// the move: its kind, and for a file the destination's digest
		// (batch round 20, MigrationJournalAllRecords).
		digest := ""
		if !move.Dir {
			if digest, err = digestConfined(NativeFiles(), s.root, move.To); err != nil {
				return plan, fmt.Errorf("pose: the digest of %s cannot be read: %w", move.To, err)
			}
		}
		for _, entry := range recorded {
			if entry.From != move.From || entry.To != move.To {
				continue
			}
			if (entry.Kind == "directory") != move.Dir {
				return plan, fmt.Errorf("pose: the relocation journal records the move of %s as the wrong kind", move.From)
			}
			if !move.Dir && digest != entry.Digest {
				return plan, fmt.Errorf("pose: the relocation journal's digest for %s is not the digest of %s", move.From, move.To)
			}
		}
		if _, err := os.Lstat(filepath.Join(s.root, filepath.FromSlash(move.From))); err == nil {
			return plan, fmt.Errorf("pose: %s still exists after the migration", move.From)
		}
	}
	// A directory the plan emptied (indexes/, split between governance and
	// index) goes too; os.Remove refuses one that is not empty.
	for _, move := range plan.Moves {
		parent := filepath.Dir(filepath.Join(s.root, filepath.FromSlash(move.From)))
		if strings.HasPrefix(move.From, ".pose/transfers/") {
			_ = os.Remove(parent)
		}
	}
	indexes := filepath.Join(s.root, ".pose", "indexes")
	if info, err := os.Lstat(indexes); err == nil && info.IsDir() {
		_ = os.Remove(indexes)
	}
	if resumingPublication {
		if err := removeLayoutResidue(filepath.Join(s.root, ".pose"), ".project.json.*.tmp"); err != nil {
			return plan, err
		}
	}
	// A legacy entry that appeared after the plan was made would be left
	// behind once layout 2 is published (batch round 14, F15).
	// Every live entry is reconciled, not only the mapped names: an unknown
	// one added after the checkpoint would be left behind too (batch round
	// 16, N12).
	unknown, err := unreconciledLayoutEntries(s.root)
	if err != nil {
		return plan, err
	}
	if len(unknown) > 0 {
		return plan, fmt.Errorf("pose: %s is not part of layout 2 and appeared after the plan was made; move it into its layout-2 place by hand, or remove it, and apply again", strings.Join(unknown, ", "))
	}
	if late := lateLegacyEntries(s.root, plan); len(late) > 0 {
		return plan, fmt.Errorf("pose: %s appeared after the plan was made and would be left behind by layout 2; move it into the layout-2 place by hand, or remove it, and apply again", strings.Join(late, ", "))
	}
	// What is published is what the plan approved: ignore rules and a
	// declaration changed since the preview stop the publication, and the
	// checkpoint keeps the moves (batch round 26, N9PublicationInputs).
	// The bytes compared are the bytes published: one candidate, read
	// once (batch round 27, N10-PublicationBinding).
	publication, err := layoutPublicationCandidate(s.root, plan.Moves)
	if err != nil {
		return plan, err
	}
	if publication.Digest != plan.Publication {
		return plan, fmt.Errorf("pose: .gitignore or .pose/project.json changed since the preview (publication %s, now %s); restore them and apply again", plan.Publication, publication.Digest)
	}
	// The project's ignore rules follow the moves before the layout is
	// published (F4).
	if publication.IgnoreRewrite {
		if err := publishLayoutFile(filepath.Join(s.root, ".gitignore"), publication.Ignore); err != nil {
			return plan, err
		}
	}
	declaration := publication.Declaration
	// Once layout 2 is declared, a writer finds the guard's lock at its
	// layout-2 path: the migration holds that lock too, from before the
	// publication until its cleanup is done, so there is one writer
	// throughout (batch round 16 of pose-instance-layout-migrator, N6).
	releaseNext, err := holdLayout2GuardLock(s.root)
	if err != nil {
		return plan, err
	}
	defer releaseNext()
	if layoutBeforePublish != nil {
		layoutBeforePublish()
	}
	if err := publishLayoutFile(filepath.Join(s.root, ".pose", "project.json"), declaration); err != nil {
		return plan, err
	}
	ForgetInstanceLayoutVersion(s.root)
	if err := os.Remove(layoutProgressPath(s.root)); err != nil {
		return plan, err
	}
	_ = os.Remove(filepath.Dir(layoutProgressPath(s.root)))
	return plan, nil
}

// isSelfRelocationRecord reports a journal entry recording the journal's own
// move.
// isMigrationRecordOf: path is a record the migration wrote for one of its
// planned moves.
func isMigrationRecordOf(path string, planned map[string]bool) bool {
	if !strings.HasSuffix(path, ".json") {
		return false
	}
	raw, err := readRelocationEntryBounded(NativeFiles(), path, relocationEntryMaxBytes)
	if err != nil {
		return false
	}
	var entry RelocationEntry
	return json.Unmarshal(raw, &entry) == nil && entry.Operation == "layout-migration" && planned[entry.From+"\x00"+entry.To]
}

func isSelfRelocationRecord(path string) bool {
	if !strings.HasSuffix(path, ".json") {
		return false
	}
	raw, err := readRelocationEntryBounded(NativeFiles(), path, relocationEntryMaxBytes)
	if err != nil {
		return false
	}
	var entry RelocationEntry
	return json.Unmarshal(raw, &entry) == nil && entry.From == ".pose/relocations"
}

// rewriteIgnoredLayoutPaths points the project's .gitignore rules that name a
// moved path at its destination, so ignored runtime data stays ignored after
// the move (batch review round 3, F4). It returns the rules it changed.
func rewriteIgnoredLayoutPaths(root string, moves []LayoutMove) ([]string, error) {
	content, changed, err := planIgnoreRewrite(root, moves)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	return changed, publishLayoutFile(filepath.Join(root, ".gitignore"), content)
}

// planIgnoreRewrite computes the rewritten .gitignore without writing it, so
// apply checks it before the first move (batch round 16 of
// pose-instance-layout-migrator, N4). A rule gaining a layout-2 spelling has
// it right after itself, so a later override keeps winning (N8), and a
// spelling already present is not added again (N17). A glob rule under
// .pose/ that could match a moved path is refused: rewriting it cannot keep
// what it ignores (N8).
func planIgnoreRewrite(root string, moves []LayoutMove) ([]byte, []string, error) {
	path := filepath.Join(root, ".gitignore")
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("pose: .gitignore is not a regular file")
	}
	raw, err := ReadRegularFileBounded(path, info, ignoreFileMaxBytes)
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(string(raw), "\n")
	present := map[string]bool{}
	for _, line := range lines {
		present[line] = true
	}
	out := make([]string, 0, len(lines))
	changed := []string{}
	for _, line := range lines {
		prefix, body := "", line
		if strings.HasPrefix(body, "!") {
			prefix, body = "!", body[1:]
		}
		if strings.HasPrefix(body, "/") {
			prefix, body = prefix+"/", body[1:]
		}
		if strings.ContainsAny(body, "*?[") && ignoreGlobMayMatchMove(strings.TrimSuffix(body, "/"), moves) {
			return nil, nil, fmt.Errorf("pose: the .gitignore rule %q is a pattern that may match a path the migration moves; rewrite it with the layout-2 paths (or as plain paths) and apply again", line)
		}
		best := ""
		for _, move := range moves {
			if (body == move.From || strings.HasPrefix(body, move.From+"/")) && len(move.From) > len(best) {
				best = move.From
			}
		}
		if best == "" {
			out = append(out, line)
			// A rule for a path no move carries, but which the engine writes
			// at its layout-2 spelling from now on (the guard's lock, the
			// runtime locks), gains that spelling right after it.
			if strings.HasPrefix(body, instancePrefix) {
				rest := strings.TrimPrefix(body, instancePrefix)
				if mapped := mapLayoutV2(strings.TrimSuffix(rest, "/")); mapped != strings.TrimSuffix(rest, "/") {
					extra := prefix + instancePrefix + mapped
					if strings.HasSuffix(rest, "/") {
						extra += "/"
					}
					// The cache ignores itself with its own wildcard rule; the
					// project's ignore file gains no cache spelling (batch
					// round 26, Cache11Ignore).
					if !inInstanceCache(mapped) && !present[extra] {
						present[extra] = true
						out = append(out, extra)
						changed = append(changed, line+" + "+extra)
					}
				}
			}
			continue
		}
		for _, move := range moves {
			if _, to, _ := strings.Cut(move.To, "/"); move.From == best && inInstanceCache(to) {
				// A path moved into the cache stays ignored by the cache's own
				// rule: the project's rule is left as written.
				out = append(out, line)
				break
			}
			if move.From == best {
				rewritten := prefix + move.To + strings.TrimPrefix(body, best)
				out = append(out, rewritten)
				changed = append(changed, line+" -> "+rewritten)
				break
			}
		}
	}
	if len(changed) == 0 {
		return nil, nil, nil
	}
	rewritten := []byte(strings.Join(out, "\n"))
	// The rewrite is read back under the same bound as its input: one that
	// outgrows it would not be readable by the apply that resumes after it
	// (batch round 28, N11IgnoreOutputBound).
	if len(rewritten) > ignoreFileMaxBytes {
		return nil, nil, fmt.Errorf("pose: the rewritten .gitignore would exceed %d bytes; shorten it and preview again", ignoreFileMaxBytes)
	}
	return rewritten, changed, nil
}

// inInstanceCache reports a path, relative to the instance directory, inside
// the instance cache of the target layout.
func inInstanceCache(p string) bool {
	cache := mapLayoutV2("cache")
	p = strings.TrimSuffix(p, "/")
	return p == cache || strings.HasPrefix(p, cache+"/")
}

// ignoreGlobMayMatchMove reports a glob rule that matches a moved path, a
// path inside one, or one of its ancestors.
func ignoreGlobMayMatchMove(body string, moves []LayoutMove) bool {
	first, _, _ := strings.Cut(body, "/")
	if match, _ := path.Match(first, ".pose"); !match && !strings.Contains(first, "**") {
		return false
	}
	// A name pattern at any depth (".pose/**/<name>" or "**/<name>") keeps
	// what it ignores when every move keeps its match: the moves stay under
	// .pose/, so only a renamed last segment could change it.
	for _, anyDepth := range []string{".pose/**/", "**/"} {
		if tail, ok := strings.CutPrefix(body, anyDepth); ok && !strings.Contains(tail, "/") && !strings.Contains(tail, "**") {
			for _, move := range moves {
				if inInstanceCache(strings.TrimPrefix(move.To, instancePrefix)) {
					continue
				}
				before, _ := path.Match(tail, path.Base(move.From))
				after, _ := path.Match(tail, path.Base(move.To))
				if before != after {
					return true
				}
			}
			return false
		}
	}
	segs := strings.Split(body, "/")
	literal := 0
	for literal < len(segs) && !strings.ContainsAny(segs[literal], "*?[") {
		literal++
	}
	for _, move := range moves {
		if inInstanceCache(strings.TrimPrefix(move.To, instancePrefix)) {
			continue
		}
		from := strings.Split(move.From, "/")
		// A pattern whose literal prefix holds the whole moved path only
		// matches inside it: rewriting that prefix keeps what it ignores.
		if literal >= len(from) && strings.Join(segs[:len(from)], "/") == move.From {
			continue
		}
		n := len(segs)
		if n > len(from) {
			n = len(from)
		}
		if strings.Contains(strings.Join(segs[:min(len(segs), len(from))], "/"), "**") {
			return true
		}
		if ok, _ := path.Match(strings.Join(segs[:n], "/"), strings.Join(from[:n], "/")); ok {
			return true
		}
	}
	return false
}

// layoutDeclarationCandidate is the project file layout 2 publishes, checked
// against the declaration reader's own bound and parser before any move
// (N15).
func layoutDeclarationCandidate(project map[string]json.RawMessage) ([]byte, error) {
	next := make(map[string]json.RawMessage, len(project)+1)
	for k, v := range project {
		next[k] = v
	}
	next["layout_version"] = json.RawMessage(strconv.Itoa(LayoutVersion2))
	// Schema 2 goes with layout 2, in the same write: an engine from before
	// layout 2 refuses it (spec pose-instance-layout-switch R7).
	next["schema_version"] = json.RawMessage(strconv.Itoa(SchemaVersionOfLayout(LayoutVersion2)))
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if len(raw) > 1<<20 {
		return nil, fmt.Errorf("pose: .pose/project.json would be %d bytes with layout_version 2, past the declaration reader's 1 MiB; shrink it and apply again", len(raw))
	}
	if parseLayoutVersion(raw) != LayoutVersion2 {
		return nil, errors.New("pose: .pose/project.json with layout_version 2 would not read as layout 2; fix the file and apply again")
	}
	return raw, nil
}

// removeJournalStagingResidue removes the journal writer's staging files
// (.relocation.*.tmp, regular files) from dir, a journal directory that is
// not a link. Call it only under the governance write guard.
func removeJournalStagingResidue(dir string) error {
	return removeLayoutResidue(dir, ".relocation.*.tmp")
}
func removeLayoutResidue(dir, pattern string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if ok, _ := filepath.Match(pattern, entry.Name()); !ok || !entry.Type().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("pose: the interrupted staging file %s could not be removed: %w", entry.Name(), err)
		}
	}
	return nil
}

// preflightLayoutRecords builds the journal record of each move and checks
// it as the journal's write will: valid, within the entry bound, and not in
// conflict with a record either journal place already holds.
func preflightLayoutRecords(root, journal string, moves []LayoutMove) error {
	existing := []RelocationEntry{}
	listed := 0
	places := []string{filepath.Join(root, ".pose", "relocations")}
	if filepath.Clean(journal) != filepath.Clean(places[0]) {
		places = append(places, journal)
	}
	for _, dir := range places {
		if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		entries, err := readRelocationsIn(NativeFiles(), dir)
		if err != nil {
			return fmt.Errorf("pose: the relocation journal cannot be read before the migration: %w", err)
		}
		existing = append(existing, entries...)
		names, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("pose: the relocation journal cannot be listed before the migration: %w", err)
		}
		listed += len(names)
	}
	// The journal takes every record the plan writes before the first move:
	// a journal that would pass its ceiling is refused here, not after a
	// file moved (batch round 28, MigrationCapacityPreflight). The count is
	// the writer's own: every name the directory lists, ignored ones
	// included, each record the plan adds (one already there identical is
	// kept, not written), and the one temporary file publishing the last
	// (batch round 30, J12Capacity).
	added := 0
	for _, move := range moves {
		held := false
		for _, prior := range existing {
			held = held || (prior.From == move.From && prior.To == move.To && prior.Operation == "layout-migration")
		}
		if !held {
			added++
		}
	}
	if listed+added+1 > relocationJournalMaxEntries {
		return fmt.Errorf("pose: the relocation journal lists %d names and the migration writes %d more records, past its ceiling of %d; archive or compact the journal first", listed, added, relocationJournalMaxEntries)
	}
	commit, err := relocationCommit(root)
	if err != nil {
		return err
	}
	at := engineEffects().Now().UTC().Format(time.RFC3339)
	for _, move := range moves {
		entry := RelocationEntry{SchemaVersion: relocationEntrySchema, From: move.From, To: move.To, Operation: "layout-migration", At: at, Commit: commit}
		if move.Dir {
			entry.Kind, entry.Digest = "directory", RelocationDirectoryDigest
		} else {
			digest, err := digestConfined(NativeFiles(), root, move.From)
			if err != nil {
				return fmt.Errorf("pose: %s cannot be read to build its journal record: %w", move.From, err)
			}
			entry.Digest = digest
		}
		if err := validateRelocationEntry(entry); err != nil {
			return fmt.Errorf("pose: the journal record of %s would be invalid: %w", move.From, err)
		}
		if body, _ := json.MarshalIndent(entry, "", "  "); int64(len(body))+1 > relocationEntryMaxBytes {
			return fmt.Errorf("pose: the journal record of %s would exceed %d bytes", move.From, relocationEntryMaxBytes)
		}
		for _, prior := range existing {
			// A record of the same pair by another operation is refused too:
			// the final verification accepts only layout-migration records,
			// so the preview lists it now (batch round 26,
			// N9ExistingOperation).
			if prior.From == entry.From && (prior.To != entry.To || prior.Digest != entry.Digest || prior.Kind != entry.Kind || prior.Operation != entry.Operation) {
				return fmt.Errorf("%w: %s already has a journal record to %s; resolve it before migrating", ErrRelocationConflict, entry.From, prior.To)
			}
			// A record of another source to this destination is refused by
			// the final verification; it is refused here first, so the
			// preview lists it (batch round 24, N7-PreviewIncoming).
			if prior.To == entry.To && prior.From != entry.From {
				return fmt.Errorf("%w: %s already receives %s in the journal; resolve it before migrating", ErrRelocationConflict, entry.To, prior.From)
			}
		}
	}
	return nil
}

// layoutBeforePublish is a test hook run after the layout-2 lock is held and
// before layout 2 is published.
var layoutBeforePublish func()

var beforeCacheMove func(string)

// holdLayout2GuardLock locks the governance writer lock at its layout-2
// path, creating its directories without following a link.
func holdLayout2GuardLock(root string) (func(), error) {
	guard := governanceGuardRoot{path: root, label: "layout migration"}
	dir := filepath.Join(root, ".pose")
	for _, part := range strings.Split(mapLayoutV2("transfers"), "/") {
		dir = filepath.Join(dir, part)
		if err := ensureGovernanceLockDirectory(guard, dir); err != nil {
			return nil, fmt.Errorf("pose: the layout-2 writer lock directory %s: %w", dir, err)
		}
	}
	path := filepath.Join(dir, ".authority-transfer.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("pose: the layout-2 writer lock cannot be opened: %w", err)
	}
	opened, statErr := file.Stat()
	current, lstatErr := os.Lstat(path)
	if statErr != nil || lstatErr != nil || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		file.Close()
		return nil, fmt.Errorf("pose: the layout-2 writer lock %s is not a regular file of the instance", path)
	}
	unlock, err := lockSpecTransferFile(file)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("pose: the layout-2 writer lock is held by another writer: %w", err)
	}
	return func() {
		unlock()
		file.Close()
	}, nil
}

// confineCheckpointDir refuses a .pose/migrations that is a link or not a
// directory (batch round 14, F4).
func confineCheckpointDir(root string) error {
	dir := filepath.Dir(layoutProgressPath(root))
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("pose: %s is not a directory of the instance; the migration checkpoint is written only there", dir)
	}
	return nil
}

// unreconciledLayoutEntries lists the live top-level entries of .pose/ that
// layout 2 has no place for: neither fixed, nor a layout-2 place, nor a
// legacy name (lateLegacyEntries names those). An entry that cannot be
// inspected is an error, not a pass.
func unreconciledLayoutEntries(root string) ([]string, error) {
	known := map[string]bool{"indexes": true, "transfers": true}
	for name := range layoutRootFixed {
		known[name] = true
	}
	for legacy, mapped := range layoutV2Map {
		known[strings.SplitN(legacy, "/", 2)[0]] = true
		known[strings.SplitN(mapped, "/", 2)[0]] = true
	}
	entries, err := os.ReadDir(filepath.Join(root, ".pose"))
	if err != nil {
		return nil, fmt.Errorf("pose: .pose cannot be listed to reconcile layout 2: %w", err)
	}
	unknown := []string{}
	for _, entry := range entries {
		if !known[entry.Name()] {
			unknown = append(unknown, instancePrefix+entry.Name())
		}
	}
	sort.Strings(unknown)
	return unknown, nil
}

// lateLegacyEntries lists layout-1 entries of .pose/ that exist although no
// move of the plan was for them: they appeared after the plan was made.
func lateLegacyEntries(root string, plan LayoutPlan) []string {
	planned := map[string]bool{}
	for _, move := range plan.Moves {
		planned[move.From] = true
	}
	late := []string{}
	for legacy, mapped := range layoutV2Map {
		if legacy == mapped || strings.HasPrefix(mapped, legacy+"/") {
			continue
		}
		rel := instancePrefix + legacy
		if planned[rel] {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Lstat(full); err != nil {
			continue
		}
		// The guard's lock stays in transfers/ through the migration.
		if legacy == "transfers" {
			children, _ := os.ReadDir(full)
			if len(children) == 1 && children[0].Name() == ".authority-transfer.lock" {
				continue
			}
		}
		late = append(late, rel)
	}
	sort.Strings(late)
	return late
}

type LayoutMigrator struct {
	root  string
	files Files
	guard func(string, func(LayoutMigrator) error) error
}

// LayoutFor resolves the writer lock on each acquisition because publishing
// layout 2 changes the lock path before the barrier is installed.
func LayoutFor[S readInput](input S) LayoutMigrator {
	s := projectRead(input)
	return LayoutMigrator{root: s.Root, files: FilesOrNative(s.FS),
		guard: func(op string, run func(LayoutMigrator) error) error {
			return WithSingleGovernanceWriteGuard(s, op, func(guarded ProjectRead) error { return run(LayoutFor(guarded)) })
		}}
}
