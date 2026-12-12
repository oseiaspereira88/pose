package pose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Activity sinks (spec pose-activity-sink-delivery; ADR
// engine-emits-an-activity-feed). A project declares, in activity.sinks, the
// consumers its journal is delivered to. Delivery is at least once: a sink
// deduplicates by event_id. It runs after the operation, under a short
// deadline, and never changes the operation's outcome.

// SettingActivitySinks names the sinks setting.
const SettingActivitySinks = "activity.sinks"

// SettingKindActivitySinks is a JSON array of sinks.
const SettingKindActivitySinks = "activity-sinks"

// ActivityDeliveryEnv set to "off" turns delivery off for a run (R4).
const ActivityDeliveryEnv = "POSE_ACTIVITY_DELIVERY"

// ActivityDeliveryDeadline bounds what delivery adds to an operation (R4).
const ActivityDeliveryDeadline = 2 * time.Second

const (
	activitySinksMax          = 8
	activityDeliveryBatchMax  = 500
	activityDeliveryDir       = "pose-activity-delivery"
	activityDeliveryBackoff   = 10 * time.Second
	activityDeliveryBackoffMx = time.Hour
	activityDeliveryErrorMax  = 200
)

// The token variable carries this prefix: a repository's configuration names
// the variable, so it must not be able to name an unrelated credential, such
// as GITHUB_TOKEN, and have it sent to the sink (D3).
const ActivityTokenEnvPrefix = "POSE_ACTIVITY_TOKEN_"

var (
	activitySinkName     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)
	activitySinkTokenEnv = regexp.MustCompile(`^` + ActivityTokenEnvPrefix + `[A-Z0-9_]{1,48}$`)
)

// ActivitySink is one declared consumer (R1).
type ActivitySink struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	TokenEnv string   `json:"token_env"`
	Kinds    []string `json:"kinds,omitempty"`
}

var activityKinds = map[string]bool{
	ActivitySpecStarted: true, ActivitySpecClosed: true, ActivityBundleSealed: true,
	ActivityRunDispatched: true, ActivityRunInterrupted: true, ActivityRunResumed: true, ActivityRunConcluded: true, ActivityReviewDecided: true,
	ActivityBatchPrepared: true, ActivityBatchRan: true, ActivityBatchFinished: true,
	ActivityLeftoverCollected: true,
}

// ParseActivitySinks reads and checks a sinks declaration (R1).
func ParseActivitySinks(text string) ([]ActivitySink, error) {
	var sinks []ActivitySink
	// null is not an array, and a repeated field would leave an ambiguous
	// URL or token reference (batch round 19, S12).
	if strings.TrimSpace(text) == "null" {
		return nil, fmt.Errorf("pose: %s must be one JSON array of {name, url, token_env, kinds}, not null", SettingActivitySinks)
	}
	if err := RejectDuplicateJSONKeys([]byte(text)); err != nil {
		return nil, fmt.Errorf("pose: %s: %v", SettingActivitySinks, err)
	}
	if err := DecodeStrictJSON([]byte(text), &sinks); err != nil {
		return nil, fmt.Errorf("pose: %s must be one JSON array of {name, url, token_env, kinds}: %v", SettingActivitySinks, err)
	}
	if len(sinks) > activitySinksMax {
		return nil, fmt.Errorf("pose: %s declares %d sinks; at most %d", SettingActivitySinks, len(sinks), activitySinksMax)
	}
	seen := map[string]bool{}
	for i, sink := range sinks {
		where := fmt.Sprintf("pose: %s[%d]", SettingActivitySinks, i)
		if !activitySinkName.MatchString(sink.Name) {
			return nil, fmt.Errorf("%s: name must be lower-case letters, digits, dots, dashes or underscores, at most 32", where)
		}
		if seen[sink.Name] {
			return nil, fmt.Errorf("%s: the name %s is declared twice", where, sink.Name)
		}
		seen[sink.Name] = true
		if err := checkActivitySinkURL(sink.URL); err != nil {
			return nil, fmt.Errorf("%s (%s): %v", where, sink.Name, err)
		}
		if !activitySinkTokenEnv.MatchString(sink.TokenEnv) {
			return nil, fmt.Errorf("%s (%s): token_env must name a variable %s<NAME> (upper-case letters, digits, underscores): the credential never lives in the repository, and the configuration cannot name another credential", where, sink.Name, ActivityTokenEnvPrefix)
		}
		for _, kind := range sink.Kinds {
			if !activityKinds[kind] {
				return nil, fmt.Errorf("%s (%s): unknown activity kind %q", where, sink.Name, boundedSettingText(kind))
			}
		}
	}
	if sinks == nil {
		sinks = []ActivitySink{}
	}
	return sinks, nil
}

// checkActivitySinkURL admits https, and plain http only to the local host;
// no user information, query or fragment, where a secret would end up in
// logs (constraint).
func checkActivitySinkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("url must be an absolute https URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("url must not carry user information, a query or a fragment")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return nil
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
			return nil
		}
		return errors.New("url must use https; plain http is allowed only to localhost")
	}
	return errors.New("url must be an absolute https URL")
}

// activitySinksText is the canonical text of a valid declaration.
func activitySinksText(sinks []ActivitySink) string {
	raw, _ := json.Marshal(sinks)
	return string(raw)
}

// ActivitySinks resolves the project's declared sinks.
func ActivitySinks(root string) ([]ActivitySink, error) {
	settings, err := LoadProjectSettings(root)
	if err != nil {
		return nil, err
	}
	value, err := settings.Resolve(SettingActivitySinks)
	if err != nil {
		return nil, err
	}
	return ParseActivitySinks(value.Value)
}

// activityRecordedRoots are the roots this process recorded an event in
// since delivery last looked: the CLI delivers each one's journal after the
// operation (R2; batch round 19, S05: a federated operation records in
// another repository than the one it was invoked in).
var activityRecordedRoots sync.Map

func noteActivityRecorded(root string) { activityRecordedRoots.Store(root, true) }

// TakeActivityRecorded returns and clears the roots an event was recorded in.
func TakeActivityRecorded() []string {
	var roots []string
	activityRecordedRoots.Range(func(key, _ any) bool {
		roots = append(roots, key.(string))
		activityRecordedRoots.Delete(key)
		return true
	})
	sort.Strings(roots)
	return roots
}

// activityDeliveryState is a sink's delivery cursor and its retry state, kept
// beside the journal (R2, R3).
type activityDeliveryState struct {
	Delivered     []string `json:"delivered"`
	Failures      int      `json:"failures,omitempty"`
	NextAttemptAt string   `json:"next_attempt_at,omitempty"`
	LastSuccessAt string   `json:"last_success_at,omitempty"`
	LastError     string   `json:"last_error,omitempty"`
}

// ActivitySinkStatus is what `pose activity status` reports of a sink (R3).
type ActivitySinkStatus struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	Pending       int    `json:"pending"`
	Delivered     int    `json:"delivered_now,omitempty"`
	Failures      int    `json:"failures,omitempty"`
	NextAttemptAt string `json:"next_attempt_at,omitempty"`
	LastSuccessAt string `json:"last_success_at,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	Skipped       string `json:"skipped,omitempty"`
	// SaveError says the cursor was not persisted, whatever the sink
	// answered (batch round 19, S09).
	SaveError string `json:"save_error,omitempty"`
	// StateError says the saved delivery state could not be trusted; the
	// sink was not delivered to (S10).
	StateError string `json:"state_error,omitempty"`
	// Rejected counts the journal's events outside the activity contract:
	// they are never sent and never hold back the valid ones (batch round
	// 21, AS310).
	Rejected int `json:"rejected,omitempty"`
}

// Failed reports whether the pass left the sink in a state an operator must
// act on.
func (s ActivitySinkStatus) Failed() bool {
	return s.SaveError != "" || s.StateError != "" || (s.LastError != "" && s.Pending > 0)
}

// activityHTTPClient is the client delivery posts with; tests replace it.
var activityHTTPClient = &http.Client{
	// A redirect could carry the bearer token to another host.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// DeliverActivity posts each sink's pending events, oldest first, in one
// batch per sink, until ctx ends. force ignores the retry backoff (flush).
// The result is per sink; an error is returned only when the sinks or the
// journal cannot be read at all. Delivery off (R4) returns nothing.
func DeliverActivity(ctx context.Context, root string, force bool) ([]ActivitySinkStatus, error) {
	if os.Getenv(ActivityDeliveryEnv) == "off" {
		return nil, nil
	}
	return activityDeliveryPass(ctx, root, force, true)
}

// ActivityDeliveryStatus reports each sink's state without delivering.
func ActivityDeliveryStatus(root string) ([]ActivitySinkStatus, error) {
	return activityDeliveryPass(context.Background(), root, false, false)
}

func activityDeliveryPass(ctx context.Context, root string, force, deliver bool) ([]ActivitySinkStatus, error) {
	sinks, err := ActivitySinks(root)
	if err != nil || len(sinks) == 0 {
		return nil, err
	}
	// Every step of the pass runs under the operation's deadline (S04).
	dir, err := activityJournalDirContext(ctx, root)
	if err != nil || dir == "" {
		return nil, err
	}
	stateDir := filepath.Join(dir, activityDeliveryDir)
	if deliver {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			return nil, err
		}
		// One deliverer at a time, by a lock that goes with its process;
		// another deliverer is not waited for (R4; S06).
		release, err := lockActivityFile(filepath.Join(stateDir, "lock"))
		if err != nil {
			// Another deliverer, or a lock that cannot be taken, is said,
			// not reported as no sinks (batch round 19, S16).
			return nil, &ActivityDeliveryBusy{Cause: err}
		}
		defer release()
	}
	events, err := readActivityContext(ctx, dir, ActivityFilter{})
	if err != nil {
		return nil, err
	}
	// Oldest first: a sink receives events in the order they happened here.
	sort.SliceStable(events, func(i, j int) bool { return activityInstant(events[i]).Before(activityInstant(events[j])) })
	now := activityNow().UTC()
	var out []ActivitySinkStatus
	for n, sink := range sinks {
		status := ActivitySinkStatus{Name: sink.Name, URL: sink.URL}
		state, err := readActivityDeliveryState(stateDir, sink)
		if err != nil {
			status.StateError = redactActivityError("the delivery state is unusable: "+err.Error(), sink)
			out = append(out, status)
			continue
		}
		delivered := map[string]bool{}
		for _, id := range state.Delivered {
			delivered[id] = true
		}
		kinds := map[string]bool{}
		for _, k := range sink.Kinds {
			kinds[k] = true
		}
		var pending []ActivityEvent
		present := map[string]bool{}
		for _, e := range events {
			present[e.EventID] = true
			if delivered[e.EventID] || (len(kinds) > 0 && !kinds[e.Kind]) {
				continue
			}
			if !outboundActivityEvent(e) {
				status.Rejected++
				continue
			}
			pending = append(pending, e)
		}
		status.Pending = len(pending)
		if deliver && len(pending) > 0 {
			due := true
			if at, err := time.Parse(time.RFC3339Nano, state.NextAttemptAt); err == nil && !force && now.Before(at) {
				due = false
				status.Skipped = "backoff until " + state.NextAttemptAt
			}
			if due && ctx.Err() != nil {
				due = false
				status.Skipped = "deadline reached"
			}
			if due {
				batch := pending
				if len(batch) > activityDeliveryBatchMax {
					batch = batch[:activityDeliveryBatchMax]
				}
				// Each sink gets its share of what is left of the deadline,
				// so a slow one does not starve the rest (S08).
				sinkCtx, cancel := activitySinkShare(ctx, len(sinks)-n)
				err := postActivity(sinkCtx, sink, batch)
				cancel()
				if err != nil {
					state.Failures++
					backoff := activityDeliveryBackoff << min(max(state.Failures-1, 0), 10)
					if backoff > activityDeliveryBackoffMx || backoff <= 0 {
						backoff = activityDeliveryBackoffMx
					}
					state.NextAttemptAt = now.Add(backoff).Format(time.RFC3339Nano)
					state.LastError = redactActivityError(err.Error(), sink)
				} else {
					for _, e := range batch {
						delivered[e.EventID] = true
					}
					state.Failures, state.NextAttemptAt, state.LastError = 0, "", ""
					state.LastSuccessAt = now.Format(time.RFC3339Nano)
					status.Delivered = len(batch)
					status.Pending -= len(batch)
				}
			}
		}
		if deliver {
			// The cursor keeps only ids the journal still holds: it stays
			// bounded as the journal rotates.
			state.Delivered = state.Delivered[:0]
			for id := range delivered {
				if present[id] {
					state.Delivered = append(state.Delivered, id)
				}
			}
			sort.Strings(state.Delivered)
			if err := writeActivityDeliveryState(stateDir, sink, state); err != nil {
				status.SaveError = redactActivityError("the delivery state was not saved: "+err.Error(), sink)
			}
		}
		status.Failures, status.NextAttemptAt, status.LastSuccessAt, status.LastError = state.Failures, state.NextAttemptAt, state.LastSuccessAt, state.LastError
		out = append(out, status)
	}
	return out, nil
}

// ActivityDeliveryBusy says the delivery lock could not be taken: another
// process delivers, or the lock is unusable.
type ActivityDeliveryBusy struct{ Cause error }

func (e *ActivityDeliveryBusy) Error() string {
	return "another delivery holds the activity delivery lock, or it cannot be taken: " + e.Cause.Error()
}

func (e *ActivityDeliveryBusy) Unwrap() error { return e.Cause }

// activitySinkShare bounds one sink's attempt to an equal share of what is
// left of ctx's deadline among the sinks still to go.
func activitySinkShare(ctx context.Context, left int) (context.Context, context.CancelFunc) {
	deadline, ok := ctx.Deadline()
	if !ok || left <= 1 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, time.Until(deadline)/time.Duration(left))
}

func activityInstant(e ActivityEvent) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, e.OccurredAt)
	return at
}

var activityEventID = regexp.MustCompile(`^act-[0-9a-f]{24}$`)

// outboundActivityEvent reports whether e meets the event contract a sink
// receives: the schema, a known kind, an instant, and only the identifiers
// and states the journal keeps (R5; batch round 19, S11).
func outboundActivityEvent(e ActivityEvent) bool {
	if e.Schema != ActivitySchema || !activityEventID.MatchString(e.EventID) || !activityKinds[e.Kind] || activityInstant(e).IsZero() || !activityValueKept(e.Actor) {
		return false
	}
	for _, v := range []string{e.ProjectID, e.Spec, e.Branch, e.Head} {
		if v != "" && !activityValueKept(v) {
			return false
		}
	}
	for k, v := range e.Payload {
		if !activityPayloadKeys[k] || !activityValueKept(v) {
			return false
		}
	}
	return true
}

// activitySinkOrigin is the scheme, host and port a sink URL posts to.
func activitySinkOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[strings.ToLower(u.Scheme)]
	}
	return strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(host, port)
}

// ActivityTokenOriginSuffix names the machine-side variable that binds a
// token to the one origin it may be sent to (S01).
const ActivityTokenOriginSuffix = "_ORIGIN"

// postActivity sends one batch: the journal's events as recorded, nothing
// added (R5). The token goes in the Authorization header only.
func postActivity(ctx context.Context, sink ActivitySink, batch []ActivityEvent) error {
	token := os.Getenv(sink.TokenEnv)
	if token == "" {
		return fmt.Errorf("%s is not set", sink.TokenEnv)
	}
	// The repository names the destination and the variable; only the
	// machine binds the credential to an origin. A token is sent only to the
	// origin its <token_env>_ORIGIN names (batch round 19, S01).
	bound := os.Getenv(sink.TokenEnv + ActivityTokenOriginSuffix)
	if bound == "" {
		return fmt.Errorf("%s%s is not set: the machine binds the token to the origin it may be sent to", sink.TokenEnv, ActivityTokenOriginSuffix)
	}
	if want := activitySinkOrigin(sink.URL); want == "" || activitySinkOrigin(bound) != want {
		return fmt.Errorf("%s%s does not authorize %s", sink.TokenEnv, ActivityTokenOriginSuffix, want)
	}
	for _, e := range batch {
		if !outboundActivityEvent(e) {
			return fmt.Errorf("the journal holds an event outside the activity contract (%s)", boundedSettingText(e.EventID))
		}
	}
	body, err := json.Marshal(map[string]any{"schema": ActivitySchema, "events": batch})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sink.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := activityHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("the sink answered %s", resp.Status)
	}
	return nil
}

// redactActivityError bounds an error and removes the token from it (R3).
func redactActivityError(text string, sink ActivitySink) string {
	if token := os.Getenv(sink.TokenEnv); token != "" {
		text = strings.ReplaceAll(text, token, "[token]")
	}
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > activityDeliveryErrorMax {
		text = text[:activityDeliveryErrorMax] + "…"
	}
	return text
}

// activityDeliveryStateMax bounds a sink's saved state.
const activityDeliveryStateMax = 8 << 20

// activityDeliveryStatePath keys a sink's state by its name and destination:
// a sink renamed onto another URL does not inherit the acknowledgements of
// the old one (batch round 19, S03).
func activityDeliveryStatePath(dir string, sink ActivitySink) string {
	sum := sha256.Sum256([]byte(sink.URL))
	return filepath.Join(dir, sink.Name+"-"+hex.EncodeToString(sum[:])[:16]+".json")
}

// readActivityDeliveryState reads a sink's state: a bounded regular file
// whose every field is valid; a missing one is a fresh state (S10).
func readActivityDeliveryState(dir string, sink ActivitySink) (activityDeliveryState, error) {
	var state activityDeliveryState
	path := activityDeliveryStatePath(dir, sink)
	f, err := openActivityFile(path, os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	defer f.Close()
	if err := activityFileIsChecked(f, path); err != nil {
		return state, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, activityDeliveryStateMax+1))
	if err != nil {
		return state, err
	}
	if len(raw) > activityDeliveryStateMax {
		return state, errors.New("the state is larger than any the engine writes")
	}
	if err := DecodeStrictJSON(raw, &state); err != nil {
		return activityDeliveryState{}, err
	}
	if state.Failures < 0 || state.Failures > 1<<20 {
		return activityDeliveryState{}, fmt.Errorf("failures %d is out of range", state.Failures)
	}
	for _, at := range []string{state.NextAttemptAt, state.LastSuccessAt} {
		if _, err := time.Parse(time.RFC3339Nano, at); at != "" && err != nil {
			return activityDeliveryState{}, fmt.Errorf("instant %q is not RFC 3339", boundedSettingText(at))
		}
	}
	for _, id := range state.Delivered {
		if !activityEventID.MatchString(id) {
			return activityDeliveryState{}, fmt.Errorf("delivered id %q is not an event id", boundedSettingText(id))
		}
	}
	return state, nil
}

func writeActivityDeliveryState(dir string, sink ActivitySink, state activityDeliveryState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+sink.Name+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	// A failed rename leaves no staging file behind (batch round 19, S14).
	if err := os.Rename(tmp.Name(), activityDeliveryStatePath(dir, sink)); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
