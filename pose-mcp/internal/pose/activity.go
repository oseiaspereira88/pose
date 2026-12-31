package pose

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	cfg "github.com/harne8/pose-mcp/internal/settings"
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

// Activity journal limits.
const (
	activityJournalName        = "pose-activity.jsonl"
	activityJournalMaxBytes    = 4 << 20
	activityPayloadValueMaxLen = 128
)

// activityPayloadKeys are the only payload keys an event keeps: identifiers
// and states, never text (R1).
var activityPayloadKeys = map[string]bool{
	"run": true, "bundle": true, "decision": true, "status": true, "cause": true,
	"release_at": true, "batch": true, "group": true, "from": true, "to": true,
	"adapter": true, "scope": true, "outcome": true, "attempt": true,
	"family": true, "entry": true, "bytes": true,
	// A removal's own ID, so a replay after a commit is recognized (batch
	// round 36, reclaims K5).
	"removal": true,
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
var activityNow = engineEffects().Now

// RecordActivity appends an event of kind for spec to the journal. identity
// names what makes the operation the same one when it is repeated (a run id,
// a bundle id, a status transition): the event id is derived from it, the
// kind, the project, the spec and the head commit, so a repeated operation
// gives the same id (R1). The error, if any, is for the caller to warn
// about; it never fails the operation (R3). Outside a Git repository there
// is no journal and nothing is recorded.
func (s ActivityWriter) RecordActivity(kind, spec string, payload map[string]string, identity ...string) error {
	return s.recordActivityAt(kind, spec, "", payload, identity...)
}

// recordActivityAt records an event whose head is the operation's own when
// it has one (a sealed bundle's subject), not the checkout's: repeating it
// after an unrelated commit gives the same event (batch round 20,
// activity-events-journal N3).
func (s ActivityWriter) recordActivityAt(kind, spec, at string, payload map[string]string, identity ...string) error {
	dir, err := activityJournalDir(s.root)
	if err != nil {
		return fmt.Errorf("pose: activity not recorded: %w", err)
	}
	if dir == "" {
		return nil
	}
	head := at
	if head == "" {
		head = activityGit(s.root, "rev-parse", "--verify", "-q", "HEAD")
	}
	// A branch name follows the same privacy rule as the payload (J03).
	branch := activityGit(s.root, "symbolic-ref", "--short", "-q", "HEAD")
	if !activityValueKept(branch) {
		branch = ""
	}
	event := ActivityEvent{
		Schema: ActivitySchema, Kind: kind, ProjectID: activityProjectID(s.root, s.projectID, dir), Spec: spec,
		Branch: branch, Head: head,
		Actor: activityActor(s.root), OccurredAt: activityNow().UTC().Format(time.RFC3339Nano),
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
	noteActivityRecorded(s.root)
	return nil
}

// Called under the journal lock. Check both ends of a rotation before
// replacing a generation. An overgrown file is retained for inspection.
func prepareActivityGeneration(path string, length int) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || extraHardLinks(info) || !FileOwnedByCurrentUser(info) {
		return errors.New("unsafe activity generation")
	}
	if info.Size() < activityJournalMaxBytes-int64(length) {
		return nil
	}
	f, err := openActivityFile(path, os.O_RDONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := activityFileIsChecked(f, path); err != nil {
		return err
	}
	if !ExclusiveResidueFile(f) {
		return errors.New("unowned activity generation")
	}
	if info.Size() == activityJournalMaxBytes-int64(length) {
		if info.Size() == 0 {
			return nil
		}
		var last [1]byte
		if _, err := f.ReadAt(last[:], info.Size()-1); err != nil {
			return err
		}
		if last[0] == '\n' {
			return nil
		}
	}
	dest := path + ".1"
	if info.Size() > activityReadMaxBytes {
		dest = path + ".overgrown"
	}
	if old, err := os.Lstat(dest); err == nil {
		if dest != path+".1" || !old.Mode().IsRegular() || old.Size() > activityReadMaxBytes {
			return errors.New("protected prior activity generation")
		}
		prior, err := openActivityFile(dest, os.O_RDONLY, 0)
		if err != nil {
			return err
		}
		defer prior.Close()
		if activityFileIsChecked(prior, dest) != nil || !ExclusiveResidueFile(prior) {
			return errors.New("shared prior activity generation")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(path, dest)
}

// appendActivityLine appends one line under the journal lock, rotating the
// journal to one older generation when the line would pass the bound (R3).
// The append is bound to the regular file it checked (batch round 19, J02,
// J14).
func appendActivityLine(path string, line []byte) error {
	release, err := lockActivityJournal(path)
	if err != nil {
		return err
	}
	defer release()
	if len(line) > activityJournalMaxBytes {
		return errors.New("activity line exceeds generation limit")
	}
	if err := prepareActivityGeneration(path, len(line)); err != nil {
		return err
	}
	f, err := openActivityFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if err := activityFileIsChecked(f, path); err != nil {
		_ = f.Close()
		return err
	}
	// A partial append left a tail without its newline: the line starts on
	// a fresh one, so the tail stays one unreadable record and this one is
	// read (batch round 22, AJ4Tail).
	info, err := f.Stat()
	if err != nil || !ExclusiveResidueFile(f) {
		_ = f.Close()
		return errors.New("unverified activity writer")
	}
	if info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			_ = f.Close()
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	if err := activityFileIsChecked(f, path); err != nil {
		_ = f.Close()
		return err
	}
	if info.Size() > activityJournalMaxBytes-int64(len(line)) {
		_ = f.Close()
		return errors.New("activity generation changed during append")
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	return errors.Join(werr, cerr)
}

// activityFileIsChecked confirms that the opened file is the regular file at
// path, not one a link or a concurrent replacement put there.
func activityFileIsChecked(f *os.File, path string) error {
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	named, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !opened.Mode().IsRegular() || !named.Mode().IsRegular() || !os.SameFile(opened, named) || extraHardLinks(opened) || extraHardLinks(named) {
		return fmt.Errorf("%s is not the regular file that was checked", filepath.Base(path))
	}
	return nil
}

// activityLockWait bounds how long an append or a read waits for another
// writer of the journal.
const activityLockWait = 2 * time.Second

// lockActivityJournal takes the journal's lock, shared by every worktree of
// the repository, waiting a bounded time for another holder.
func lockActivityJournal(path string) (func(), error) {
	ctx, cancel := context.WithTimeout(context.Background(), activityLockWait)
	defer cancel()
	return lockActivityJournalContext(ctx, path)
}

func lockActivityJournalContext(ctx context.Context, path string) (func(), error) {
	for {
		release, err := lockActivityFile(path + ".lock")
		if err == nil {
			return release, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("the activity journal lock is held: %w", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// activityPayload keeps the allowed keys, bounded, and drops a value that
// looks like an email.
func activityPayload(in map[string]string) map[string]string {
	out := map[string]string{}
	for key, value := range in {
		if !activityPayloadKeys[key] || !activityValueKept(value) {
			continue
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// activityValueKept is the privacy and size rule of every recorded value:
// bounded, one line, never something that looks like an email (R5).
func activityValueKept(value string) bool {
	return value != "" && !strings.Contains(value, "@") && len(value) <= activityPayloadValueMaxLen && !strings.ContainsAny(value, "\n\r")
}

// activityActor names who acted, as activity.actor says (R5): the executing
// agent, or else the Git user name, never an email; or a pseudonym.
func activityActor(root string) string {
	if settings, err := SettingsReader(Store{Root: root}).Load(); err == nil {
		if value, err := settings.Resolve(cfg.SettingActivityActor); err == nil {
			if id, ok := strings.CutPrefix(value.Value, cfg.ActivityActorPseudonym); ok {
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

// activityCodexSession reports a Codex session by the markers Codex sets,
// the ones the delegation identity reads, not by any CODEX_ variable: an
// unrelated one (a user's CODEX_HOME, say) does not name the agent (batch
// round 24 of pose-activity-events-journal, AJ6Actor).
func activityCodexSession() bool {
	for _, name := range []string{"CODEX_THREAD_ID", "CODEX_SESSION_ID", "CODEX_SANDBOX", "CODEX_CI"} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}

// activityProjectID is the project an event belongs to: the federated or
// declared identity, or else one derived from the repository the journal
// belongs to, the same for every linked worktree (J09).
func activityProjectID(root, project, commonDir string) string {
	if project != "" {
		return project
	}
	if id, ok, err := ReadProjectFileIn(NativeFiles(), root); ok && err == nil {
		return id
	}
	repo := filepath.Clean(commonDir)
	if filepath.Base(repo) == ".git" {
		repo = filepath.Dir(repo)
	}
	return ProjectIDFor(filepath.Base(repo))
}

// activityGit runs a short Git query; "" when it fails.
func activityGit(root string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := engineEffects().Output(gitCommandContext(ctx, append([]string{"-C", root}, args...)...))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// activityJournalDir is the Git common directory of root, or "" outside a
// repository.
// A lookup that fails inside a repository is an error, not the absence of
// a journal (J06).
func activityJournalDir(root string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return activityJournalDirContext(ctx, root)
}

// activityJournalDirContext is activityJournalDir under the caller's
// deadline (batch round 19, S04).
func activityJournalDirContext(ctx context.Context, root string) (string, error) {
	out, err := engineEffects().Output(gitCommandContext(ctx, "-C", root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if err != nil {
		// Git's message is localized; whether root is inside a repository is
		// read from the file system instead.
		if !activityInsideRepository(root) {
			return "", nil
		}
		return "", fmt.Errorf("the Git directory of %s could not be read: %w", filepath.Base(root), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// activityInsideRepository reports whether root or a parent holds a .git
// entry.
func activityInsideRepository(root string) bool {
	dir, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// ActivityFilter selects events for ReadActivity.
type ActivityFilter struct {
	Spec  string
	Since time.Time
}

// activityReadMaxBytes bounds what one generation may hold when read: the
// writer rotates before the bound, so more is not a journal it wrote (J04).
const activityReadMaxBytes = activityJournalMaxBytes + (1 << 20)

// ReadActivity lists the journal's events, the most recent first, each event
// id once (R4). A line that is not an event of this schema is skipped. Both
// generations are read under the journal lock, as one snapshot (J02), each
// one a bounded regular file (J04); the order is by instant (J05).
func ReadActivity(root string, filter ActivityFilter) ([]ActivityEvent, error) {
	dir, err := activityJournalDir(root)
	if err != nil || dir == "" {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), activityLockWait)
	defer cancel()
	return readActivityContext(ctx, dir, filter)
}

// readActivityContext reads the journal in dir, waiting for its lock no
// longer than ctx allows.
func readActivityContext(ctx context.Context, dir string, filter ActivityFilter) ([]ActivityEvent, error) {
	path := filepath.Join(dir, activityJournalName)
	release, err := lockActivityJournalContext(ctx, path)
	if err != nil {
		return nil, err
	}
	defer release()
	type dated struct {
		event ActivityEvent
		at    time.Time
	}
	events := []dated{}
	seen := map[string]bool{}
	for _, name := range []string{path + ".1", path} {
		f, err := openActivityFile(name, os.O_RDONLY, 0)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := activityFileIsChecked(f, name); err != nil {
			f.Close()
			return nil, err
		}
		limited := &io.LimitedReader{R: f, N: activityReadMaxBytes + 1}
		scanner := bufio.NewScanner(limited)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for scanner.Scan() {
			var event ActivityEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Schema != ActivitySchema || event.EventID == "" || seen[event.EventID] {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, event.OccurredAt)
			if err != nil {
				continue
			}
			if filter.Spec != "" && event.Spec != filter.Spec {
				continue
			}
			if !filter.Since.IsZero() && at.Before(filter.Since) {
				continue
			}
			seen[event.EventID] = true
			events = append(events, dated{event, at})
		}
		err = scanner.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
		if limited.N <= 0 {
			return nil, fmt.Errorf("%s holds more than a journal generation", filepath.Base(name))
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].at.After(events[j].at) })
	out := make([]ActivityEvent, len(events))
	for i := range events {
		out[i] = events[i].event
	}
	return out, nil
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

type activityRecorder func(kind, spec, at string, payload map[string]string, identity ...string) error

// emitActivity records an event and hands a failure to the installed warning.
func emitActivity(record activityRecorder, kind, spec string, payload map[string]string, identity ...string) {
	emitActivityAt(record, kind, spec, "", payload, identity...)
}

// emitActivityAt is emitActivity at the operation's own head.
func emitActivityAt(record activityRecorder, kind, spec, at string, payload map[string]string, identity ...string) {
	if err := record(kind, spec, at, payload, identity...); err != nil {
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

// lockActivityFile takes the exclusive lock of the activity journal or of
// its delivery state: the lock file is opened without following a link and
// without blocking, and only a regular file is locked, so a link or a FIFO
// at the lock's place neither redirects nor stalls the lock (batch round 21,
// AJ301, AS309).
func lockActivityFile(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := openActivityFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		if err == nil {
			err = fmt.Errorf("pose: the activity lock %s is not a regular file", path)
		}
		return nil, err
	}
	release, err := lockSpecTransferFile(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { release(); _ = file.Close() }, nil
}
