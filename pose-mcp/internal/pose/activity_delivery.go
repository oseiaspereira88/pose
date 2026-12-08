package pose

import (
	"bytes"
	"context"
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
	"sync/atomic"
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
	ActivityRunDispatched: true, ActivityRunInterrupted: true, ActivityRunResumed: true, ActivityRunConcluded: true,
	ActivityBatchPrepared: true, ActivityBatchRan: true, ActivityBatchFinished: true,
}

// ParseActivitySinks reads and checks a sinks declaration (R1).
func ParseActivitySinks(text string) ([]ActivitySink, error) {
	var sinks []ActivitySink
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

// activityRecorded says this process recorded an event since delivery last
// looked: the CLI delivers after such an operation only (R2).
var activityRecorded atomic.Bool

// TakeActivityRecorded reports and clears whether an event was recorded.
func TakeActivityRecorded() bool { return activityRecorded.Swap(false) }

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
	dir, err := activityJournalDir(root)
	if err != nil || dir == "" {
		return nil, err
	}
	events, err := ReadActivity(root, ActivityFilter{})
	if err != nil {
		return nil, err
	}
	// Oldest first: a sink receives events in the order they happened here.
	sort.SliceStable(events, func(i, j int) bool { return events[i].OccurredAt < events[j].OccurredAt })
	stateDir := filepath.Join(dir, activityDeliveryDir)
	var release func()
	if deliver {
		if err := os.MkdirAll(stateDir, 0o700); err != nil {
			return nil, err
		}
		// One deliverer at a time; another process delivering is not waited
		// for (R4).
		release = lockActivityDelivery(stateDir)
		if release == nil {
			return nil, nil
		}
		defer release()
	}
	now := activityNow().UTC()
	var out []ActivitySinkStatus
	for _, sink := range sinks {
		state := readActivityDeliveryState(stateDir, sink.Name)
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
			pending = append(pending, e)
		}
		status := ActivitySinkStatus{Name: sink.Name, URL: sink.URL, Pending: len(pending)}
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
				if err := postActivity(ctx, sink, batch); err != nil {
					state.Failures++
					backoff := activityDeliveryBackoff << min(state.Failures-1, 10)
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
			if err := writeActivityDeliveryState(stateDir, sink.Name, state); err != nil {
				status.LastError = redactActivityError("the delivery state was not saved: "+err.Error(), sink)
			}
		}
		status.Failures, status.NextAttemptAt, status.LastSuccessAt = state.Failures, state.NextAttemptAt, state.LastSuccessAt
		if status.LastError == "" {
			status.LastError = state.LastError
		}
		out = append(out, status)
	}
	return out, nil
}

// postActivity sends one batch: the journal's events as recorded, nothing
// added (R5). The token goes in the Authorization header only.
func postActivity(ctx context.Context, sink ActivitySink, batch []ActivityEvent) error {
	token := os.Getenv(sink.TokenEnv)
	if token == "" {
		return fmt.Errorf("%s is not set", sink.TokenEnv)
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

func readActivityDeliveryState(dir, name string) activityDeliveryState {
	var state activityDeliveryState
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err == nil {
		_ = json.Unmarshal(raw, &state)
	}
	return state
}

func writeActivityDeliveryState(dir, name string, state activityDeliveryState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+name+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name+".json"))
}

// lockActivityDelivery takes the delivery lock without waiting; nil when
// another process holds it. A lock older than a minute is from a process
// that did not finish and is taken over.
func lockActivityDelivery(dir string) func() {
	path := filepath.Join(dir, "lock")
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			f.Close()
			return func() { os.Remove(path) }
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil
		}
		info, statErr := os.Lstat(path)
		if statErr != nil || time.Since(info.ModTime()) < time.Minute {
			return nil
		}
		os.Remove(path)
	}
	return nil
}
