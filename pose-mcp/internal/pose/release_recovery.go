package pose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The intent fixes all preimages and postimages. A phase is confirmed by
// inspecting its actual postimage, never by trusting a mutable cursor.
type releaseIntent struct {
	Schema     int             `json:"schema"`
	Plan       string          `json:"plan"`
	AllowMoved bool            `json:"allow_moved"`
	Manifest   ReleaseManifest `json:"manifest"`
}
type releaseReceipt struct {
	ID      string `json:"operation_id"`
	Version string `json:"version"`
}

func (s Store) releaseRead(path string) ([]byte, error) {
	rel, err := filepath.Rel(s.Root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("outside project: %s", path)
	}
	cur := s.Root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		st, err := s.fsys().Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink %s", cur)
		}
	}
	return readBoundedRegularIn(s.fsys(), path, 64<<20)
}
func releaseResult(op, v string, s Store, fn func(Store, *OperationResult) error) OperationResult {
	r := NewOperationResult(op, v)
	r.Step = "preflight"
	err := ValidateReleaseVersion(v)
	if err == nil {
		err = s.withGovernanceWriteGuard(op, func(g Store) error { return fn(g, &r) })
	}
	if err != nil {
		outcome := OutcomeConflict
		if len(r.Unconfirmed) > 0 {
			outcome = OutcomeInconclusive
		}
		r.Fail(outcome, r.Step, "release", err.Error())
		r.NextAction = "Reconcile the reported resource and retry with identical inputs. Preserve all existing copies."
		var j *ActionJournalError
		if errors.As(err, &j) {
			r.Data = j
		}
	} else if r.Outcome == "" {
		r.Outcome = OutcomeCompleted
	}
	return r
}
func (s Store) releasePublish(r *OperationResult, step, path string, old, data []byte) error {
	r.Step = step
	if err := s.fsys().MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := s.fsys().Publish(path, data, 0644, PublishAuthoritative, ExpectBytes(old, old != nil)); err != nil {
		r.Unconfirmed = append(r.Unconfirmed, OperationUncertain{Step: step, Reason: err.Error()})
		return err
	}
	r.Effects = append(r.Effects, OperationEffect{Step: step, Effect: "published", Ref: path})
	return nil
}

func (s Store) PrepareRelease(v string, allow bool, expected string) OperationResult {
	return s.PrepareReleaseScope(v, allow, expected, "queue")
}
func (s Store) PrepareReleaseScope(v string, allow bool, expected, scope string) OperationResult {
	return releaseResult("release.prepare", v, s, func(g Store, r *OperationResult) error {
		return g.freezeRelease(r, v, allow, expected, false, releaseScope(scope))
	})
}
func (s Store) freezeRelease(r *OperationResult, v string, allow bool, expected string, inspect bool, scope string) error {
	dir := InstancePath(s.Root, "releases")
	intent := filepath.Join(dir, ".prepare-"+v+".json")
	receipt := intent + ".receipt"
	manifest := filepath.Join(dir, v, "manifest.json")
	base := InstancePath(s.Root, "changelogs")
	archive := filepath.Join(base, v)
	notes := archive + ".md"
	raw, err := s.releaseRead(intent)
	if err != nil {
		return err
	}
	done, err := s.releaseRead(receipt)
	if err != nil {
		return err
	}
	mr, err := s.releaseRead(manifest)
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	nr, err := s.releaseRead(notes)
	if err != nil {
		return err
	}
	var in releaseIntent
	if raw == nil {
		if inspect {
			return errors.New("missing intent")
		}
		if mr != nil || done != nil {
			return fmt.Errorf("immutable manifest or receipt already exists without matching intent")
		}
		if nr != nil {
			return fmt.Errorf("notes already exist without intent")
		}
		if _, err := s.fsys().Lstat(archive); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("archive already exists without matching manifest or cannot be inspected: %s", archive)
		}
		p, err := s.PlanReleaseScope(v, allow, scope)
		if err != nil {
			return err
		}
		r.Data = p
		if expected != "" && expected != p.Binding {
			return errors.New("stale release plan")
		}
		if len(p.Blockers) > 0 {
			return errors.New(strings.Join(p.Blockers, "; "))
		}
		in = releaseIntent{1, p.Binding, allow, p.freezeManifest(time.Now().UTC().Format(time.RFC3339), LoadChangelogPolicy(s.Root))}
	} else if DecodeStrictJSON(raw, &in) != nil || !bytes.Equal(raw, CanonicalJSON(in)) || in.Schema != 1 || in.Manifest.Version != v || in.AllowMoved != allow {
		return fmt.Errorf("invalid or conflicting immutable prepare intent %s", intent)
	}
	if expected != "" && in.Plan != expected {
		return errors.New("stale release plan")
	}
	m := in.Manifest
	original := "queue"
	if m.Selection != nil {
		original = m.Selection.Scope
	}
	if !inspect && scope != original {
		return errors.New("immutable prepare scope differs")
	}
	scope = original
	mb := CanonicalJSON(m)
	if _, issues := ValidateReleaseManifestBytes(mb, v); len(issues) > 0 {
		return fmt.Errorf("invalid intent manifest: %v", issues)
	}
	id := releaseReceipt{ReleaseDigest(in), v}
	rb := CanonicalJSON(id)
	r.Data = struct {
		Receipt   releaseReceipt    `json:"receipt"`
		Scope     string            `json:"scope"`
		Inventory []ReleaseFragment `json:"inventory"`
	}{id, scope, m.Fragments}
	r.Resumable = raw != nil && done == nil
	if done != nil && !bytes.Equal(done, rb) || mr != nil && !bytes.Equal(mr, mb) || mr != nil && nr == nil || done != nil && mr == nil {
		return fmt.Errorf("immutable manifest, notes or receipt diverged for %s", v)
	}
	if st, err := s.fsys().Lstat(archive); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("unsafe archive %s", archive)
		}
		entries, err := s.fsys().ReadDir(archive)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, f := range m.Fragments {
			known[f.Path] = true
		}
		for _, e := range entries {
			if !known[e.Name()] {
				return fmt.Errorf("unexpected archive entry %s", e.Name())
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	type move struct {
		from, to string
		pending  bool
		digest   string
	}
	var moves []move
	pending := map[string]string{}
	for _, f := range m.Fragments {
		if filepath.Base(f.Path) != f.Path {
			return fmt.Errorf("invalid fragment path %s", f.Path)
		}
		from, to := filepath.Join(base, "unreleased", f.Path), filepath.Join(archive, f.Path)
		a, err := s.releaseRead(from)
		if err != nil {
			return err
		}
		b, err := s.releaseRead(to)
		if err != nil {
			return err
		}
		if (a == nil) == (b == nil) || a != nil && (nr != nil || ReleaseDigest(string(a)) != f.Digest) || b != nil && ReleaseDigest(string(b)) != f.Digest {
			return fmt.Errorf("fragment inventory conflict: %s / %s", from, to)
		}
		if a != nil {
			pending[f.Path] = f.Digest
		}
		moves = append(moves, move{from, to, a != nil, f.Digest})
	}
	if done != nil {
		if ReleaseDigest(string(nr)) != m.NotesDigest {
			return errors.New("immutable notes changed")
		}
		r.Outcome = OutcomeAlreadySatisfied
		return nil
	}
	recheck := func() error {
		if _, _, err := ResolveReleaseTag(s.Root, v); !errors.Is(err, ErrReleaseTagMissing) {
			return fmt.Errorf("immutable or unreadable tag %s", v)
		}
		policy, q, prev, ev, err := s.releaseInputs(v, true)
		if err != nil {
			return err
		}
		for _, f := range m.Fragments {
			if _, ok := pending[f.Path]; !ok {
				q = append(q, f)
			}
		}
		sort.Slice(q, func(i, j int) bool { return q[i].Spec < q[j].Spec })
		p, err := s.selectCut(v, q, prev, policy, ev, allow, scope)
		if err != nil {
			return err
		}
		if ReleaseDigest(p.freezeManifest(m.PreparedAt, LoadChangelogPolicy(s.Root))) != ReleaseDigest(m) || p.Binding != in.Plan || len(p.Blockers) > 0 || p.Digest != m.ReleaseInputDigest {
			return fmt.Errorf("stale release plan: %v", p.Blockers)
		}
		return nil
	}
	if err := recheck(); err != nil {
		return err
	}
	nb := []byte(RenderReleaseNotes(v, m.Fragments, LoadChangelogPolicy(s.Root)))
	if nr != nil && !bytes.Equal(nr, nb) {
		return errors.New("immutable notes changed")
	}
	if inspect {
		r.Outcome = OutcomeWaiting
		r.NextAction = "Retry release prepare with the same version, scope and flags"
		return nil
	}
	record, err := RelocationRecordable(s.Root)
	if err != nil {
		return err
	}
	if raw == nil {
		r.Resumable = true
		if err := s.releasePublish(r, "intent", intent, nil, CanonicalJSON(in)); err != nil {
			return err
		}
	}
	if err := s.fsys().MkdirAll(archive, 0755); err != nil {
		return err
	}
	for _, mv := range moves {
		if mv.pending {
			r.Step = "archive"
			data, err := s.releaseRead(mv.from)
			if err != nil || ReleaseDigest(string(data)) != mv.digest {
				return fmt.Errorf("source changed %s: %v", mv.from, err)
			}
			if err := RenameNoReplace(mv.from, mv.to); err != nil {
				return fmt.Errorf("preserved inventory %s / %s: %w", mv.from, mv.to, err)
			}
			delete(pending, filepath.Base(mv.from))
			r.Effects = append(r.Effects, OperationEffect{Step: r.Step, Effect: "archived", Ref: mv.to})
		}
		data, err := s.releaseRead(mv.to)
		if err != nil || ReleaseDigest(string(data)) != mv.digest {
			return fmt.Errorf("archive changed %s: %v", mv.to, err)
		}
		if record {
			r.Step = "relocation"
			from, _ := filepath.Rel(s.Root, mv.from)
			to, _ := filepath.Rel(s.Root, mv.to)
			_, undo, err := s.RecordRelocationUndoable(filepath.ToSlash(from), filepath.ToSlash(to), "release-archive", false)
			if err != nil {
				return err
			}
			if undo != nil {
				r.Effects = append(r.Effects, OperationEffect{Step: r.Step, Effect: "recorded", Ref: mv.to})
			}
		}
	}
	if err := recheck(); err != nil {
		return err
	}
	if nr == nil {
		if err := s.releasePublish(r, "notes", notes, nil, nb); err != nil {
			return err
		}
	}
	if mr == nil {
		if err := s.releasePublish(r, "manifest", manifest, nil, mb); err != nil {
			return err
		}
	}
	r.Step = "snapshot"
	actual, err := s.releaseRead(manifest)
	if err != nil || !bytes.Equal(actual, mb) {
		return errors.New("immutable manifest changed")
	}
	if gaps, _ := ReleaseCandidateGapsIn(s.fsys(), s.Root, v, &m); len(gaps) > 0 {
		return fmt.Errorf("incomplete snapshot: %v", gaps)
	}
	if err := s.releasePublish(r, "receipt", receipt, nil, rb); err != nil {
		return err
	}
	r.Resumable = false
	return nil
}

func decodeReleaseJournal(path string, raw []byte) ([]ReleaseEvent, error) {
	events := []ReleaseEvent{}
	for off := 0; off < len(raw); {
		line, _, ok := bytes.Cut(raw[off:], []byte("\n"))
		bad := func(kind, why string) error {
			return &ActionJournalError{Path: path, Kind: kind, Line: len(events) + 1, Offset: off, Length: len(line), SHA256: digestHex(line), ValidEvents: len(events), Reason: why, RepairProposal: "Preserve the original bytes and reconcile the suffix against the event producer before retry."}
		}
		if !ok {
			return nil, bad(JournalInterruptedTail, "missing newline")
		}
		var e ReleaseEvent
		if err := rejectDuplicateJSONKeys(line, false, true); err != nil {
			return nil, bad(JournalCorrupt, err.Error())
		}
		if err := DecodeStrictJSON(line, &e); err != nil {
			return nil, bad(JournalCorrupt, err.Error())
		}
		events = append(events, e)
		off += len(line) + 1
	}
	return events, nil
}

// The immutable journal entry is also the receipt for (version,state,evidence).
func (s Store) RecordReleaseEvent(v, state, source string) OperationResult {
	return releaseResult("release.record", v, s, func(g Store, r *OperationResult) error {
		path := filepath.Join(InstancePath(g.Root, "releases"), v, "events.jsonl")
		full, err := ConfinedProjectPathIn(g.fsys(), g.Root, source)
		if err != nil {
			return err
		}
		raw, err := g.releaseRead(full)
		if err != nil {
			return err
		}
		var e ReleaseEvidence
		if err := rejectDuplicateJSONKeys(raw, false, true); err != nil {
			return err
		}
		if err := DecodeStrictJSON(raw, &e); err != nil {
			return err
		}
		if err := ValidateReleaseEvidence(state, v, e); err != nil {
			return err
		}
		m, err := LoadReleaseManifestIn(g.fsys(), g.Root, v)
		if err != nil {
			return fmt.Errorf("prepared manifest required: %w", err)
		}
		intent := filepath.Join(InstancePath(g.Root, "releases"), ".prepare-"+v+".json")
		if data, err := g.releaseRead(intent); err != nil {
			return err
		} else if data != nil {
			var in releaseIntent
			if DecodeStrictJSON(data, &in) != nil || !bytes.Equal(data, CanonicalJSON(in)) || ReleaseDigest(in.Manifest) != ReleaseDigest(m) {
				return errors.New("invalid prepare intent")
			}
			receipt, err := g.releaseRead(intent + ".receipt")
			if err != nil || !bytes.Equal(receipt, CanonicalJSON(releaseReceipt{ReleaseDigest(in), v})) {
				return errors.New("prepare receipt missing or invalid")
			}
		}
		old, err := g.releaseRead(path)
		if err != nil {
			return err
		}
		events, err := decodeReleaseJournal(path, old)
		if err != nil {
			return err
		}
		commit, _, err := ResolveReleaseTag(g.Root, v)
		if err != nil && !errors.Is(err, ErrReleaseTagMissing) {
			return err
		}
		if state == "tagged" || state == "published" || state == "verified" {
			if commit == "" || commit != e.Commit {
				return errors.New("evidence commit does not match the immutable Git tag")
			}
		}
		if commit != "" {
			snap, err := ReadReleaseSnapshot(g.Root, v)
			if err != nil || !snap.Intact() || snap.Commit != commit {
				return fmt.Errorf("the tag does not hold an intact release snapshot: %v %v", err, snap.Gaps)
			}
			if gaps := TaggedReleaseWorktreeGapsIn(g.fsys(), g.Root, v, m, snap); len(gaps) > 0 {
				return fmt.Errorf("the working tree is not the cut the tag holds: %v", gaps)
			}
		}
		candidate := NewReleaseEvent(v, state, e, time.Now())
		r.Data = releaseReceipt{ReleaseDigest([]string{v, state, candidate.EvidenceDigest}), v}
		duplicate := false
		for _, event := range events {
			if event.State == state && event.EvidenceDigest == candidate.EvidenceDigest {
				duplicate = true
			}
		}
		if !duplicate {
			events = append(events, candidate)
		}
		projection := ProjectRelease(m, events)
		if commit != "" {
			projection = ProjectReleaseAtTag(g.Root, m, events, commit)
		}
		if len(projection.Gaps) > 0 {
			return fmt.Errorf("illegal transition: %v", projection.Gaps)
		}
		if duplicate {
			r.Outcome = OutcomeAlreadySatisfied
			return nil
		}
		line, err := json.Marshal(candidate)
		if err != nil {
			return err
		}
		latest, _, err := ResolveReleaseTag(g.Root, v)
		if latest != commit || err != nil && !errors.Is(err, ErrReleaseTagMissing) {
			return errors.New("tag changed")
		}
		current, err := g.releaseRead(full)
		if err != nil || !bytes.Equal(current, raw) {
			return errors.New("evidence changed")
		}
		now, err := LoadReleaseManifestIn(g.fsys(), g.Root, v)
		if err != nil || ReleaseDigest(now) != ReleaseDigest(m) {
			return errors.New("manifest changed")
		}
		r.Resumable = true
		if err := g.releasePublish(r, "event", path, old, append(append(bytes.Clone(old), line...), '\n')); err != nil {
			return err
		}
		r.Resumable = false
		return nil
	})
}

// Inspect an interrupted operation without acquiring a writer lease or advancing it.
func (s Store) releaseRecoveryStatus(v string) *OperationResult {
	path := filepath.Join(InstancePath(s.Root, "releases"), ".prepare-"+v+".json")
	r := NewOperationResult("release.prepare", v)
	var in releaseIntent
	raw, err := s.releaseRead(path)
	if err == nil {
		err = DecodeStrictJSON(raw, &in)
	}
	if err == nil {
		err = s.freezeRelease(&r, v, in.AllowMoved, in.Plan, true, "")
	}
	if err != nil {
		r.Fail(OutcomeConflict, "inventory", "release", err.Error())
		r.NextAction = "Reconcile " + path + " against retained copies"
	}
	if r.Outcome == OutcomeAlreadySatisfied {
		return nil
	}
	return &r
}

// ReleasePreparationGap keeps an unconfirmed prepare out of consumers even
// when its manifest was the last successfully installed postimage.
func (s Store) ReleasePreparationGap(v string) string {
	if err := ValidateReleaseVersion(v); err != nil {
		return err.Error()
	}
	path := filepath.Join(InstancePath(s.Root, "releases"), ".prepare-"+v+".json")
	raw, err := s.releaseRead(path)
	if err != nil {
		return err.Error()
	}
	if raw == nil {
		return ""
	}
	if r := s.releaseRecoveryStatus(v); r != nil {
		if r.Error != nil {
			return r.Error.Message
		}
		return "prepare incomplete: " + r.NextAction
	}
	return ""
}
