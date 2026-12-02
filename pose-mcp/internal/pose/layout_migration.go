package pose

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func layoutNow() string { return time.Now().UTC().Format(time.RFC3339) }

// The layout migrator moves a layout-1 instance to layout 2 with a plan a
// person previews, applies and resumes after an interruption (ADR
// instance-layout-by-purpose; spec pose-instance-layout-migrator). Every move
// is a directory or file rename recorded in the relocation journal; nothing
// sealed is rewritten, and layout_version 2 is published only after every
// destination is verified.

// layoutV2ReadersReady is false while engine readers still spell layout-1
// paths outside the resolver (the literal ratchet of
// pose-instance-path-resolver): applying the migration then would leave
// them reading paths that no longer exist. The preview works regardless.
var layoutV2ReadersReady = layoutV2ReadinessOverride == "ready"

// layoutV2ReadinessOverride lets a build made for the readiness dogfood
// (go build -ldflags "-X .../internal/pose.layoutV2ReadinessOverride=ready")
// apply the migration to a disposable copy before the readers are ready.
var layoutV2ReadinessOverride = ""

// LayoutMove is one rename of the plan.
type LayoutMove struct {
	From string `json:"from"`
	To   string `json:"to"`
	Dir  bool   `json:"dir"`
}

// LayoutPlan is the preview of a migration.
type LayoutPlan struct {
	SchemaVersion int          `json:"schema_version"`
	FromVersion   int          `json:"from_version"`
	ToVersion     int          `json:"to_version"`
	Moves         []LayoutMove `json:"moves"`
	Stays         []string     `json:"stays"`
	Unknown       []string     `json:"unknown"`
	Conflicts     []string     `json:"conflicts"`
	Digest        string       `json:"digest"`
}

// layoutRootFixed stay at the root of .pose/ in every layout.
var layoutRootFixed = map[string]bool{"project.json": true, "schema-version": true, "LICENSE": true, "NOTICE": true, "README.md": true, "migrations": true, "cache": true, "knowledge": true}

// PlanLayoutMigration previews the move of root to layout 2.
func (s Store) PlanLayoutMigration() (LayoutPlan, error) {
	plan := LayoutPlan{SchemaVersion: 1, FromVersion: InstanceLayoutVersion(s.Root), ToVersion: LayoutVersion2, Moves: []LayoutMove{}, Stays: []string{}, Unknown: []string{}, Conflicts: []string{}}
	if plan.FromVersion != LayoutVersion1 {
		return plan, fmt.Errorf("pose: the instance already declares layout version %d", plan.FromVersion)
	}
	base := filepath.Join(s.Root, ".pose")
	entries, err := os.ReadDir(base)
	if err != nil {
		return plan, err
	}
	consider := func(rel string, isDir bool) {
		if layoutRootFixed[rel] {
			plan.Stays = append(plan.Stays, rel)
			return
		}
		to := mapLayoutV2(rel)
		if to == rel {
			plan.Unknown = append(plan.Unknown, rel)
			return
		}
		if _, err := os.Lstat(filepath.Join(base, filepath.FromSlash(to))); err == nil {
			plan.Conflicts = append(plan.Conflicts, rel+" -> "+to+" (the destination exists)")
			return
		}
		plan.Moves = append(plan.Moves, LayoutMove{From: ".pose/" + rel, To: ".pose/" + to, Dir: isDir})
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.Type()&os.ModeSymlink != 0 {
			plan.Conflicts = append(plan.Conflicts, name+" (a link; move it by hand)")
			continue
		}
		if name == "indexes" && entry.IsDir() {
			// indexes/ splits: editable inputs to governance, the published
			// set to index/, the generation history to cache.
			children, err := os.ReadDir(filepath.Join(base, "indexes"))
			if err != nil {
				return plan, err
			}
			for _, child := range children {
				consider("indexes/"+child.Name(), child.IsDir())
			}
			continue
		}
		consider(name, entry.IsDir())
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
	sort.Strings(plan.Stays)
	sort.Strings(plan.Unknown)
	sort.Strings(plan.Conflicts)
	plan.Digest = layoutPlanDigest(plan)
	return plan, nil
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

// ErrLayoutReadersNotReady refuses an apply while engine readers would not
// find layout-2 paths.
var ErrLayoutReadersNotReady = errors.New("pose: this engine still reads some .pose/ paths outside the layout resolver; the layout 2 migration can be previewed but not applied yet")

// ApplyLayoutMigration applies the plan whose digest the person previewed,
// or resumes an interrupted apply of it.
func (s Store) ApplyLayoutMigration(planDigest string) (LayoutPlan, error) {
	if !layoutV2ReadersReady {
		return LayoutPlan{}, ErrLayoutReadersNotReady
	}
	var plan LayoutPlan
	progress := layoutProgress{SchemaVersion: 1, Done: []string{}}
	if raw, err := os.ReadFile(layoutProgressPath(s.Root)); err == nil {
		if err := json.Unmarshal(raw, &progress); err != nil || progress.PlanDigest != planDigest {
			return LayoutPlan{}, fmt.Errorf("pose: an interrupted migration of another plan is recorded in %s", layoutProgressPath(s.Root))
		}
		plan = progress.Plan
	} else {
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
	}
	journal := filepath.Join(s.Root, filepath.FromSlash(".pose/"+mapLayoutV2("relocations")))
	done := map[string]bool{}
	for _, d := range progress.Done {
		done[d] = true
	}
	save := func() error {
		raw, _ := json.MarshalIndent(progress, "", "  ")
		if err := os.MkdirAll(filepath.Dir(layoutProgressPath(s.Root)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(layoutProgressPath(s.Root), append(raw, '\n'), 0o644)
	}
	if err := save(); err != nil {
		return plan, err
	}
	for _, move := range plan.Moves {
		if done[move.From] {
			continue
		}
		from := filepath.Join(s.Root, filepath.FromSlash(move.From))
		to := filepath.Join(s.Root, filepath.FromSlash(move.To))
		_, fromErr := os.Lstat(from)
		_, toErr := os.Lstat(to)
		switch {
		case fromErr == nil && toErr == nil:
			return plan, fmt.Errorf("pose: both %s and %s exist; resolve by hand and resume", move.From, move.To)
		case fromErr == nil:
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return plan, err
			}
			if err := os.Rename(from, to); err != nil {
				return plan, err
			}
		case toErr != nil:
			return plan, fmt.Errorf("pose: neither %s nor %s exists", move.From, move.To)
		}
		// The journal's own move goes into its destination too.
		if move.Dir {
			if err := recordDirectoryRelocationIn(journal, move.From, move.To, "layout-migration"); err != nil {
				return plan, err
			}
		} else if err := recordFileRelocationIn(journal, s.Root, move.From, move.To, "layout-migration"); err != nil {
			return plan, err
		}
		progress.Done = append(progress.Done, move.From)
		if err := save(); err != nil {
			return plan, err
		}
	}
	for _, move := range plan.Moves {
		if _, err := os.Lstat(filepath.Join(s.Root, filepath.FromSlash(move.To))); err != nil {
			return plan, fmt.Errorf("pose: %s is missing after the migration", move.To)
		}
		if _, err := os.Lstat(filepath.Join(s.Root, filepath.FromSlash(move.From))); err == nil {
			return plan, fmt.Errorf("pose: %s still exists after the migration", move.From)
		}
	}
	// A directory the plan emptied (indexes/, split between governance and
	// index) goes too; os.Remove refuses one that is not empty.
	for _, move := range plan.Moves {
		parent := filepath.Dir(filepath.Join(s.Root, filepath.FromSlash(move.From)))
		if filepath.Base(parent) != ".pose" {
			_ = os.Remove(parent)
		}
	}
	if err := writeLayoutVersion(s.Root, LayoutVersion2); err != nil {
		return plan, err
	}
	ForgetInstanceLayoutVersion(s.Root)
	if err := os.Remove(layoutProgressPath(s.Root)); err != nil {
		return plan, err
	}
	_ = os.Remove(filepath.Dir(layoutProgressPath(s.Root)))
	return plan, nil
}

func recordFileRelocationIn(dir, root, from, to, operation string) error {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(to)))
	if err != nil {
		return err
	}
	entry := RelocationEntry{SchemaVersion: 1, From: from, To: to, Digest: relocationDigest(raw), Operation: operation, At: layoutNow()}
	key := relocationDigest([]byte(from + "\x00" + to + "\x00" + entry.Digest))
	body, _ := json.MarshalIndent(entry, "", "  ")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, strings.TrimPrefix(key, "sha256:")[:24]+".json"), append(body, '\n'), 0o644)
}

func writeLayoutVersion(root string, version int) error {
	path := filepath.Join(root, ".pose", "project.json")
	doc := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("pose: .pose/project.json is not JSON: %w", err)
		}
	}
	doc["layout_version"] = version
	raw, _ := json.MarshalIndent(doc, "", "  ")
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
