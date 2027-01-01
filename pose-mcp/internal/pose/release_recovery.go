package pose

import "github.com/harne8/pose-mcp/internal/core"

import (
	relcap "github.com/harne8/pose-mcp/internal/release"

	"bytes"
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

func releaseRead(projectRoot string, sourceFS Files, path string) ([]byte, error) {
	rel, err := filepath.Rel(projectRoot, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("outside project: %s", path)
	}
	cur := projectRoot
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		st, err := sourceFS.Lstat(cur)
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
	return readBoundedRegularIn(sourceFS, path, 64<<20)
}
func releaseResult(op, v string, s ReleaseWriter, fn func(ReleaseWriter, *OperationResult) error) OperationResult {
	r := core.NewOperationResult(op, v)
	r.Step = "preflight"
	err := ValidateReleaseVersion(v)
	if err == nil {
		err = s.guard(op, func(g ReleaseWriter) error { return fn(g, &r) })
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
func releasePublish(sourceFS Files, r *OperationResult, step, path string, old, data []byte, checks ...func() error) error {
	r.Step = step
	if err := sourceFS.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if _, err := publishProof(sourceFS, "release-"+step, path, data, proofInputs(checks).bind(ExpectBytes(old, old != nil))); err != nil {
		r.Unconfirmed = append(r.Unconfirmed, OperationUncertain{Step: step, Reason: err.Error()})
		return err
	}
	r.Effects = append(r.Effects, OperationEffect{Step: step, Effect: "published", Ref: path})
	return nil
}

func (s ReleaseWriter) PrepareRelease(v string, allow bool, expected string) OperationResult {
	return s.PrepareReleaseScope(v, allow, expected, "queue")
}
func (s ReleaseWriter) PrepareReleaseScope(v string, allow bool, expected, scope string) OperationResult {
	return releaseResult("release.prepare", v, s, func(g ReleaseWriter, r *OperationResult) error {
		return g.freezeRelease(r, v, allow, expected, false, releaseScope(scope))
	})
}
func (s ReleaseWriter) freezeRelease(r *OperationResult, v string, allow bool, expected string, inspect bool, scope string) error {
	dir := InstancePath(s.root, "releases")
	intent := filepath.Join(dir, ".prepare-"+v+".json")
	receipt := intent + ".receipt"
	manifest := filepath.Join(dir, v, "manifest.json")
	base := InstancePath(s.root, "changelogs")
	archive := filepath.Join(base, v)
	notes := archive + ".md"
	raw, err := releaseRead(s.root, s.files, intent)
	if err != nil {
		return err
	}
	done, err := releaseRead(s.root, s.files, receipt)
	if err != nil {
		return err
	}
	mr, err := releaseRead(s.root, s.files, manifest)
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	nr, err := releaseRead(s.root, s.files, notes)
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
		if _, err := s.files.Lstat(archive); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("archive already exists without matching manifest or cannot be inspected: %s", archive)
		}
		p, err := s.plan(v, allow, scope)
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
		in = releaseIntent{1, p.Binding, allow, p.freezeManifest(engineEffects().Now().UTC().Format(time.RFC3339), LoadChangelogPolicy(s.root))}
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
	plan, err := relcap.InspectInventory(s.files, func(path string) ([]byte, error) { return releaseRead(s.root, s.files, path) }, base, archive, m.Fragments, nr != nil)
	if err != nil {
		return err
	}
	// Replayed phases may have lost the acknowledgement of either sync.
	// Bind each new reference to the actual contents of its prerequisites.
	var inputs proofInputs
	pinArchive := func() error {
		if err := inputs.pin(s.files, intent, CanonicalJSON(in)); err != nil {
			return err
		}
		for _, fragment := range m.Fragments {
			name := filepath.Join(archive, fragment.Path)
			data, err := releaseRead(s.root, s.files, name)
			if err != nil || data == nil || ReleaseDigest(string(data)) != fragment.Digest {
				return fmt.Errorf("archive changed: %s", name)
			}
			if err := inputs.pin(s.files, name, data); err != nil {
				return err
			}
		}
		return nil
	}
	if done != nil {
		if ReleaseDigest(string(nr)) != m.NotesDigest {
			return errors.New("immutable notes changed")
		}
		if !inspect {
			if err := pinArchive(); err != nil {
				return err
			}
			for _, item := range []relcap.Artifact{{Path: notes, Data: nr}, {Path: manifest, Data: mb}, {Path: receipt, Data: rb}} {
				if err := inputs.pin(s.files, item.Path, item.Data); err != nil {
					return err
				}
			}
			if err := inputs.verify(); err != nil {
				return err
			}
		}
		r.Outcome = OutcomeAlreadySatisfied
		return nil
	}
	recheck := func() error {
		if _, _, err := ResolveReleaseTag(s.root, v); !errors.Is(err, ErrReleaseTagMissing) {
			return fmt.Errorf("immutable or unreadable tag %s", v)
		}
		policy, q, prev, ev, err := releaseInputs(s.root, v, true)
		if err != nil {
			return err
		}
		for _, f := range m.Fragments {
			if _, ok := plan.Pending[f.Path]; !ok {
				q = append(q, f)
			}
		}
		sort.Slice(q, func(i, j int) bool { return q[i].Spec < q[j].Spec })
		p, err := s.selectCut(v, q, prev, policy, ev, allow, scope)
		if err != nil {
			return err
		}
		if ReleaseDigest(p.freezeManifest(m.PreparedAt, LoadChangelogPolicy(s.root))) != ReleaseDigest(m) || p.Binding != in.Plan || len(p.Blockers) > 0 || p.Digest != m.ReleaseInputDigest {
			return fmt.Errorf("stale release plan: %v", p.Blockers)
		}
		return nil
	}
	if err := recheck(); err != nil {
		return err
	}
	nb := []byte(RenderReleaseNotes(v, m.Fragments, LoadChangelogPolicy(s.root)))
	if nr != nil && !bytes.Equal(nr, nb) {
		return errors.New("immutable notes changed")
	}
	if inspect {
		r.Outcome = OutcomeWaiting
		r.NextAction = "Retry release prepare with the same version, scope and flags"
		return nil
	}
	record, err := RelocationRecordable(s.root)
	if err != nil {
		return err
	}

	cut := relcap.Cut{
		Intent: relcap.Artifact{Path: intent, Data: CanonicalJSON(in)}, Notes: relcap.Artifact{Path: notes, Data: nb},
		Manifest: relcap.Artifact{Path: manifest, Data: mb}, Receipt: relcap.Artifact{Path: receipt, Data: rb},
		IntentExists: raw != nil, NotesExists: nr != nil, ManifestExists: mr != nil,
	}
	ops := relcap.Preparation{
		Files: s.files, Read: func(path string) ([]byte, error) { return releaseRead(s.root, s.files, path) }, RenameNoReplace: RenameNoReplace, Recheck: recheck,
		Begin: func() { r.Resumable = true }, Step: func(step string) { r.Step = step },
		Effect: func(effect, ref string) {
			r.Effects = append(r.Effects, OperationEffect{Step: r.Step, Effect: effect, Ref: ref})
		},
		Publish: func(step, path string, data []byte) error {
			if step != "intent" && len(inputs) == 0 {
				if err := pinArchive(); err != nil {
					return err
				}
			}
			if step == "manifest" || step == "receipt" {
				if err := inputs.pin(s.files, notes, nb); err != nil {
					return err
				}
			}
			if step == "receipt" {
				if err := inputs.pin(s.files, manifest, mb); err != nil {
					return err
				}
			}
			return releasePublish(s.files, r, step, path, nil, data, inputs...)
		},
		Gaps: func() []string { gaps, _ := ReleaseCandidateGapsIn(s.files, s.root, v, &m); return gaps },
	}
	if record {
		ops.Relocate = func(source, target string) (bool, error) {
			from, _ := filepath.Rel(s.root, source)
			to, _ := filepath.Rel(s.root, target)
			_, undo, err := s.relocate(filepath.ToSlash(from), filepath.ToSlash(to), "release-archive", false)
			return undo != nil, err
		}
	}
	if err := plan.Commit(cut, ops); err != nil {
		return err
	}
	r.Resumable = false
	return nil
}

func decodeReleaseJournal(path string, raw []byte) ([]ReleaseEvent, error) {
	events, fault := relcap.ReadJournal(raw, func(line []byte, e *ReleaseEvent) error {
		if err := rejectDuplicateJSONKeys(line, false, true); err != nil {
			return err
		}
		return DecodeStrictJSON(line, e)
	})
	if fault == nil {
		return events, nil
	}
	kind := JournalCorrupt
	if fault.Interrupted {
		kind = JournalInterruptedTail
	}
	return nil, &ActionJournalError{Path: path, Kind: kind, Line: fault.Valid + 1, Offset: fault.Offset, Length: len(fault.Bytes), SHA256: digestHex(fault.Bytes), ValidEvents: fault.Valid, Reason: fault.Reason, RepairProposal: "Preserve the original bytes and reconcile the suffix against the event producer before retry."}
}

// The immutable journal entry is also the receipt for (version,state,evidence).
func (s ReleaseWriter) RecordReleaseEvent(v, state, source string) OperationResult {
	return releaseResult("release.record", v, s, func(g ReleaseWriter, r *OperationResult) error {
		path := filepath.Join(InstancePath(g.root, "releases"), v, "events.jsonl")
		full, err := ConfinedProjectPathIn(g.files, g.root, source)
		if err != nil {
			return err
		}
		raw, err := releaseRead(g.root, g.files, full)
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
		m, err := LoadReleaseManifestIn(g.files, g.root, v)
		if err != nil {
			return fmt.Errorf("prepared manifest required: %w", err)
		}
		intent := filepath.Join(InstancePath(g.root, "releases"), ".prepare-"+v+".json")
		if data, err := releaseRead(g.root, g.files, intent); err != nil {
			return err
		} else if data != nil {
			var in releaseIntent
			if DecodeStrictJSON(data, &in) != nil || !bytes.Equal(data, CanonicalJSON(in)) || ReleaseDigest(in.Manifest) != ReleaseDigest(m) {
				return errors.New("invalid prepare intent")
			}
			receipt, err := releaseRead(g.root, g.files, intent+".receipt")
			if err != nil || !bytes.Equal(receipt, CanonicalJSON(releaseReceipt{ReleaseDigest(in), v})) {
				return errors.New("prepare receipt missing or invalid")
			}
		}
		old, err := releaseRead(g.root, g.files, path)
		if err != nil {
			return err
		}
		events, err := decodeReleaseJournal(path, old)
		if err != nil {
			return err
		}
		commit, _, err := ResolveReleaseTag(g.root, v)
		if err != nil && !errors.Is(err, ErrReleaseTagMissing) {
			return err
		}
		if state == "tagged" || state == "published" || state == "verified" {
			if commit == "" || commit != e.Commit {
				return errors.New("evidence commit does not match the immutable Git tag")
			}
		}
		if commit != "" {
			snap, err := ReadReleaseSnapshot(g.root, v)
			if err != nil || !snap.Intact() || snap.Commit != commit {
				return fmt.Errorf("the tag does not hold an intact release snapshot: %v %v", err, snap.Gaps)
			}
			if gaps := TaggedReleaseWorktreeGapsIn(g.files, g.root, v, m, snap); len(gaps) > 0 {
				return fmt.Errorf("the working tree is not the cut the tag holds: %v", gaps)
			}
		}
		candidate := NewReleaseEvent(v, state, e, engineEffects().Now())
		r.Data = releaseReceipt{ReleaseDigest([]string{v, state, candidate.EvidenceDigest}), v}
		duplicate, err := relcap.Record(old, events, candidate, func(event ReleaseEvent) bool {
			return event.State == state && event.EvidenceDigest == candidate.EvidenceDigest
		}, func(events []ReleaseEvent) []string {
			projection := ProjectRelease(m, events)
			if commit != "" {
				projection = ProjectReleaseAtTag(g.root, m, events, commit)
			}
			return projection.Gaps
		}, func() error {
			latest, _, err := ResolveReleaseTag(g.root, v)
			if latest != commit || err != nil && !errors.Is(err, ErrReleaseTagMissing) {
				return errors.New("tag changed")
			}
			current, err := releaseRead(g.root, g.files, full)
			if err != nil || !bytes.Equal(current, raw) {
				return errors.New("evidence changed")
			}
			now, err := LoadReleaseManifestIn(g.files, g.root, v)
			if err != nil || ReleaseDigest(now) != ReleaseDigest(m) {
				return errors.New("manifest changed")
			}
			return nil
		}, func(data []byte) error {
			r.Resumable = true
			var inputs proofInputs
			if err := inputs.pin(g.files, full, raw); err != nil {
				return err
			}
			if err := releasePublish(g.files, r, "event", path, old, data, inputs...); err != nil {
				return err
			}
			r.Resumable = false
			return nil
		})
		if duplicate {
			r.Outcome = OutcomeAlreadySatisfied
		}
		return err
	})
}

type releaseFreezer func(result *OperationResult, version string, allow bool, expected string, inspect bool, scope string) error

// Inspect an interrupted operation without acquiring a writer lease or advancing it.
func releaseRecoveryStatus(projectRoot string, sourceFS Files, freeze releaseFreezer, v string) *OperationResult {
	path := filepath.Join(InstancePath(projectRoot, "releases"), ".prepare-"+v+".json")
	r := core.NewOperationResult("release.prepare", v)
	var in releaseIntent
	raw, err := releaseRead(projectRoot, sourceFS, path)
	if err == nil {
		err = DecodeStrictJSON(raw, &in)
	}
	if err == nil {
		err = freeze(&r, v, in.AllowMoved, in.Plan, true, "")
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
func (s ReleasePlanner) ReleasePreparationGap(v string) string {
	if err := ValidateReleaseVersion(v); err != nil {
		return err.Error()
	}
	path := filepath.Join(InstancePath(s.root, "releases"), ".prepare-"+v+".json")
	raw, err := releaseRead(s.root, s.files, path)
	if err != nil {
		return err.Error()
	}
	if raw == nil {
		return ""
	}
	if r := releaseRecoveryStatus(s.root, s.files, s.freeze, v); r != nil {
		if r.Error != nil {
			return r.Error.Message
		}
		return "prepare incomplete: " + r.NextAction
	}
	return ""
}
