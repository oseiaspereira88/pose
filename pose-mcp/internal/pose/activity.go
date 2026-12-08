package pose

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// Activity events (spec pose-activity-events-journal; ADR
// engine-emits-an-activity-feed). Each state-changing operation appends one
// event to a local journal in the Git common directory, shared by every
// worktree and never committed. An event says what happened, to which spec,
// where and by whom; it never carries a transcript, notes, finding text, a
// credential, file contents or an email. Nothing in the journal enters a
// change set, a seal, an index or a close.

// ActivitySchema names the event format.
const ActivitySchema = "pose.activity/v1"

// Activity kinds.
const (
	ActivitySpecStarted        = "spec.started"
	ActivitySpecClosed         = "spec.closed"
	ActivityBundleSealed       = "review.bundle.sealed"
	ActivityRunDispatched      = "review.run.dispatched"
	ActivityRunInterrupted     = "review.run.interrupted"
	ActivityRunResumed         = "review.run.resumed"
	ActivityRunConcluded       = "review.run.concluded"
	ActivityBatchPrepared      = "review.batch.prepared"
	ActivityBatchRan           = "review.batch.ran"
	ActivityBatchFinished      = "review.batch.finished"
	activityJournalName        = "pose-activity.jsonl"
	activityJournalMaxBytes    = 4 << 20
	activityPayloadValueMaxLen = 128
)

// activityPayloadKeys are the only payload keys an event keeps: identifiers
// and states, never text (R1).
var activityPayloadKeys = map[string]bool{
	"run": true, "bundle": true, "decision": true, "status": true, "cause": true,
	"release_at": true, "batch": true, "group": true, "from": true, "to": true,
	"adapter": true, "scope": true, "outcome": true,
}

// ActivityEvent is one line of the journal.
type ActivityEvent struct {
	Schema     string            `json:"schema"`
	EventID    string            `json:"event_id"`
	Kind       string            `json:"kind"`
	ProjectID  string            `json:"project_id,omitempty"`
	Spec       string            `json:"spec,omitempty"`
	Branch     string            `json:"branch,omitempty"`
	Head       string            `json:"head,omitempty"`
	Actor      string            `json:"actor"`
	OccurredAt string            `json:"occurred_at"`
	Payload    map[string]string `json:"payload,omitempty"`
}

// activityNow is the clock events are dated by; tests replace it.
var activityNow = time.Now

// RecordActivity appends an event of kind for spec to the journal. identity
// names what makes the operation the same one when it is repeated (a run id,
// a bundle id, a status transition): the event id is derived from it, the
// kind, the project, the spec and the head commit, so a repeated operation
// gives the same id (R1). The error, if any, is for the caller to warn
// about; it never fails the operation (R3). Outside a Git repository there
// is no journal and nothing is recorded.
func (s Store) RecordActivity(kind, spec string, payload map[string]string, identity ...string) error {
	dir, err := activityJournalDir(s.Root)
	if err != nil || dir == "" {
		return nil
	}
	head := activityGit(s.Root, "rev-parse", "--verify", "-q", "HEAD")
	event := ActivityEvent{
		Schema: ActivitySchema, Kind: kind, ProjectID: activityProjectID(s), Spec: spec,
		Branch: activityGit(s.Root, "symbolic-ref", "--short", "-q", "HEAD"), Head: head,
		Actor: activityActor(s.Root), OccurredAt: activityNow().UTC().Format(time.RFC3339Nano),
		Payload: activityPayload(payload),
	}
	h := sha256.New()
	for _, part := range append([]string{kind, event.ProjectID, spec, head}, identity...) {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	event.EventID = "act-" + hex.EncodeToString(h.Sum(nil))[:24]
	line, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("pose: activity not recorded: %w", err)
	}
	if err := appendActivityLine(filepath.Join(dir, activityJournalName), append(line, '\n')); err != nil {
		return fmt.Errorf("pose: activity not recorded: %w", err)
	}
	activityRecorded.Store(true)
	return nil
}

// appendActivityLine appends one line, rotating the journal to one older
// generation when the line would pass the bound (R3).
func appendActivityLine(path string, line []byte) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", filepath.Base(path))
		}
		if info.Size()+int64(len(line)) > activityJournalMaxBytes {
			if err := os.Rename(path, path+".1"); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	return errors.Join(werr, cerr)
}

// activityPayload keeps the allowed keys, bounded, and drops a value that
// looks like an email.
func activityPayload(in map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range in {
		if !activityPayloadKeys[key] || value == "" || strings.Contains(value, "@") || len(value) > activityPayloadValueMaxLen || strings.ContainsAny(value, "\n\r") {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// activityActor names who acted, as activity.actor says (R5): the executing
// agent, or else the Git user name, never an email; or a pseudonym.
func activityActor(root string) string {
	if settings, err := LoadProjectSettings(root); err == nil {
		if value, err := settings.Resolve(SettingActivityActor); err == nil {
			if id, ok := strings.CutPrefix(value.Value, ActivityActorPseudonym); ok {
				return id
			}
		}
	}
	switch {
	case os.Getenv("CLAUDECODE") != "":
		return "claude-code"
	case activityCodexSession():
		return "codex"
	}
	name := activityGit(root, "config", "--get", "user.name")
	if name == "" || strings.Contains(name, "@") || len(name) > activityPayloadValueMaxLen {
		return "unknown"
	}
	return name
}

func activityCodexSession() bool {
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "CODEX_") {
			return true
		}
	}
	return false
}

func activityProjectID(s Store) string {
	if s.FederatedProjectID != "" {
		return s.FederatedProjectID
	}
	return DefaultProjectID(s.Root)
}

// activityGit runs a short Git query; "" when it fails.
func activityGit(root string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := gitCommandContext(ctx, append([]string{"-C", root}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// activityJournalDir is the Git common directory of root, or "" outside a
// repository.
func activityJournalDir(root string) (string, error) {
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if dir == "" {
		return "", nil
	}
	return dir, nil
}

// ActivityFilter selects events for ReadActivity.
type ActivityFilter struct {
	Spec  string
	Since time.Time
}

// ReadActivity lists the journal's events, the most recent first, each event
// id once (R4). A line that is not an event of this schema is skipped.
func ReadActivity(root string, filter ActivityFilter) ([]ActivityEvent, error) {
	dir, err := activityJournalDir(root)
	if err != nil || dir == "" {
		return nil, err
	}
	events := []ActivityEvent{}
	seen := map[string]bool{}
	for _, name := range []string{activityJournalName + ".1", activityJournalName} {
		f, err := os.Open(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for scanner.Scan() {
			var event ActivityEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Schema != ActivitySchema || event.EventID == "" || seen[event.EventID] {
				continue
			}
			if filter.Spec != "" && event.Spec != filter.Spec {
				continue
			}
			if !filter.Since.IsZero() {
				at, err := time.Parse(time.RFC3339Nano, event.OccurredAt)
				if err != nil || at.Before(filter.Since) {
					continue
				}
			}
			seen[event.EventID] = true
			events = append(events, event)
		}
		err = scanner.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].OccurredAt > events[j].OccurredAt })
	return events, nil
}

// activityWarn receives the error of an event that could not be recorded;
// the CLI installs it once, to print a warning. The operation goes on (R3).
// It is set once per process and read by concurrent commands, so it is held
// atomically.
var activityWarn atomic.Pointer[func(error)]

// SetActivityWarn installs the receiver of activity failures.
func SetActivityWarn(warn func(error)) {
	activityWarn.Store(&warn)
}

// emitActivity records an event and hands a failure to the installed warning.
func (s Store) emitActivity(kind, spec string, payload map[string]string, identity ...string) {
	if err := s.RecordActivity(kind, spec, payload, identity...); err != nil {
		if warn := activityWarn.Load(); warn != nil && *warn != nil {
			(*warn)(err)
		}
	}
}

// activitySpecOf is the spec slug a scope ref names, or "".
func activitySpecOf(scope string) string {
	if slug, ok := strings.CutPrefix(scope, "spec:"); ok {
		return slug
	}
	return ""
}
