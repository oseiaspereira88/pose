package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/harne8/pose-mcp/internal/core/jsoncheck"
	"net"
	"net/url"
	"regexp"
	"strings"
)

const (
	ActivitySpecStarted       = "spec.started"
	ActivitySpecClosed        = "spec.closed"
	ActivityBundleSealed      = "review.bundle.sealed"
	ActivityRunDispatched     = "review.run.dispatched"
	ActivityRunInterrupted    = "review.run.interrupted"
	ActivityRunResumed        = "review.run.resumed"
	ActivityRunConcluded      = "review.run.concluded"
	ActivityReviewDecided     = "review.decision.recorded"
	ActivityBatchPrepared     = "review.batch.prepared"
	ActivityBatchRan          = "review.batch.ran"
	ActivityBatchFinished     = "review.batch.finished"
	ActivityLeftoverCollected = "housekeeping.leftover.collected"
	activitySinksMax          = 8
)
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
	if err := jsoncheck.RejectDuplicateKeys([]byte(text), true, false); err != nil {
		return nil, fmt.Errorf("pose: %s: %v", SettingActivitySinks, err)
	}
	if err := jsoncheck.DecodeStrictJSON([]byte(text), &sinks); err != nil {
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
				return nil, fmt.Errorf("%s (%s): unknown activity kind %q", where, sink.Name, BoundedSettingText(kind))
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

func KnownActivity(kind string) bool { return activityKinds[kind] }

const ActivityTokenOriginSuffix = "_ORIGIN"
