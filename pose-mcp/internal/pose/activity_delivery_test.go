package pose

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// R1: a declaration is refused when it could leak a credential or send in
// clear text.
func TestAnActivitySinkDeclarationIsChecked(t *testing.T) {
	ok := `[{"name":"conductor","url":"https://conductor.example/activity","token_env":"POSE_ACTIVITY_TOKEN_CONDUCTOR","kinds":["spec.closed"]}]`
	if _, err := settingapi.ParseActivitySinks(ok); err != nil {
		t.Fatalf("R1: a valid declaration was refused: %v", err)
	}
	for name, text := range map[string]string{
		"names another credential": `[{"name":"a","url":"https://x.example/","token_env":"GITHUB_TOKEN"}]`,
		"plain http to a host":     `[{"name":"a","url":"http://x.example/","token_env":"POSE_ACTIVITY_TOKEN_A"}]`,
		"a secret in the query":    `[{"name":"a","url":"https://x.example/?key=1","token_env":"POSE_ACTIVITY_TOKEN_A"}]`,
		"user information":         `[{"name":"a","url":"https://u:p@x.example/","token_env":"POSE_ACTIVITY_TOKEN_A"}]`,
		"an unknown kind":          `[{"name":"a","url":"https://x.example/","token_env":"POSE_ACTIVITY_TOKEN_A","kinds":["nope"]}]`,
		"a duplicate name":         `[{"name":"a","url":"https://x.example/","token_env":"POSE_ACTIVITY_TOKEN_A"},{"name":"a","url":"https://y.example/","token_env":"POSE_ACTIVITY_TOKEN_A"}]`,
		"an unknown field":         `[{"name":"a","url":"https://x.example/","token_env":"POSE_ACTIVITY_TOKEN_A","token":"inline"}]`,
	} {
		if _, err := settingapi.ParseActivitySinks(text); err == nil {
			t.Errorf("R1: a declaration with %s was accepted", name)
		}
	}
	if _, err := settingapi.ParseActivitySinks(`[{"name":"local","url":"http://127.0.0.1:8080/","token_env":"POSE_ACTIVITY_TOKEN_LOCAL"}]`); err != nil {
		t.Fatalf("R1: plain http to the local host was refused: %v", err)
	}
	def, _ := settingapi.LookupSetting(settingapi.SettingActivitySinks)
	if _, err := settingapi.ParseSettingValue(def, `[{"name":"a","url":"https://x.example/","token_env":"HOME"}]`); err == nil {
		t.Fatal("R1: pose settings accepted an invalid declaration")
	}
}

type activitySinkServer struct {
	mu       sync.Mutex
	batches  [][]ActivityEvent
	bodies   []map[string]json.RawMessage
	auth     []string
	status   int
	received int
}

func (s *activitySinkServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	var body map[string]json.RawMessage
	_ = json.Unmarshal(raw, &body)
	var events []ActivityEvent
	_ = json.Unmarshal(body["events"], &events)
	s.bodies = append(s.bodies, body)
	s.auth = append(s.auth, r.Header.Get("Authorization"))
	if s.status != 0 && s.status != http.StatusOK {
		w.WriteHeader(s.status)
		return
	}
	s.batches = append(s.batches, events)
	s.received += len(events)
}

func declareSinks(t *testing.T, root string, sinks string) {
	t.Helper()
	def, _ := settingapi.LookupSetting(settingapi.SettingActivitySinks)
	raw, err := settingapi.ParseSettingValue(def, sinks)
	if err != nil {
		t.Fatal(err)
	}
	if err := SettingsDisk(root).Replace(settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivitySinks: raw}}); err != nil {
		t.Fatal(err)
	}
}

// R2, R3, R5: the events reach the sink once, as recorded, with the token
// in the header only; a sink that fails keeps them pending, backs off, and
// takes them on the next flush without duplicates.
func TestActivityIsDeliveredOnceAndRetriedAfterAFailure(t *testing.T) {
	t.Setenv(ActivityDeliveryEnv, "")
	const token = "secret-sink-token-value"
	t.Setenv("POSE_ACTIVITY_TOKEN_TEST", token)
	root := activityRepo(t, "Dev Name")
	sink := &activitySinkServer{status: http.StatusServiceUnavailable}
	server := httptest.NewServer(sink)
	defer server.Close()
	t.Setenv("POSE_ACTIVITY_TOKEN_TEST_ORIGIN", server.URL)
	declareSinks(t, root, `[{"name":"test","url":"`+server.URL+`/activity","token_env":"POSE_ACTIVITY_TOKEN_TEST"}]`)
	s := ProjectRead{Root: root}
	for _, id := range []string{"one", "two"} {
		if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, id, nil, id); err != nil {
			t.Fatal(err)
		}
	}

	// R3: a failing sink keeps the events pending and records why, without
	// the token, and backs off.
	statuses, err := DeliverActivity(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 1 || statuses[0].Pending != 2 || statuses[0].LastError == "" || statuses[0].NextAttemptAt == "" {
		t.Fatalf("R3: a failed delivery: %+v", statuses)
	}
	raw, _ := json.Marshal(statuses)
	if strings.Contains(string(raw), token) {
		t.Fatal("R3: the token appears in the delivery status")
	}
	sink.mu.Lock()
	attempts := len(sink.auth)
	sink.status = http.StatusOK
	sink.mu.Unlock()
	if again, _ := DeliverActivity(context.Background(), root, false); again[0].Skipped == "" {
		t.Fatalf("R3: a delivery inside the backoff was attempted: %+v", again)
	}
	if len(sink.auth) != attempts {
		t.Fatal("R3: the backoff did not hold the next attempt")
	}

	// R3: flush ignores the backoff and delivers; R2: the cursor advances.
	statuses, err = DeliverActivity(context.Background(), root, true)
	if err != nil || statuses[0].Delivered != 2 || statuses[0].Pending != 0 || statuses[0].LastError != "" {
		t.Fatalf("R3: the flush did not deliver: %+v %v", statuses, err)
	}
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecClosed, "one", nil, "close"); err != nil {
		t.Fatal(err)
	}
	if statuses, _ = DeliverActivity(context.Background(), root, false); statuses[0].Delivered != 1 {
		t.Fatalf("R2: the next delivery resent or missed events: %+v", statuses)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.received != 3 {
		t.Fatalf("R2: the sink received %d events, want 3, each once", sink.received)
	}
	for i, auth := range sink.auth {
		if auth != "Bearer "+token {
			t.Fatalf("R5: request %d carried %q", i, auth)
		}
	}
	// R5: the body is the schema and the events as recorded, nothing more.
	for _, body := range sink.bodies {
		if len(body) != 2 || string(body["schema"]) != `"`+ActivitySchema+`"` {
			t.Fatalf("R5: the body carries more than the events: %v", body)
		}
	}
	recorded, _ := ReadActivity(root, ActivityFilter{Spec: "two"})
	if got := sink.batches[0]; len(got) != 2 || got[1].EventID != recorded[0].EventID || got[1].OccurredAt != recorded[0].OccurredAt || got[1].Actor != recorded[0].Actor {
		t.Fatalf("R5: the sink did not receive the recorded event: %+v", got)
	}
}

// R4: delivery never waits past its deadline, and off turns it off.
func TestActivityDeliveryKeepsItsDeadlineAndCanBeOff(t *testing.T) {
	t.Setenv("POSE_ACTIVITY_TOKEN_SLOW", "t")
	root := activityRepo(t, "Dev Name")
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)
	t.Setenv("POSE_ACTIVITY_TOKEN_SLOW_ORIGIN", server.URL)
	declareSinks(t, root, `[{"name":"slow","url":"`+server.URL+`","token_env":"POSE_ACTIVITY_TOKEN_SLOW"}]`)
	if err := Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "one", nil, "one"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(ActivityDeliveryEnv, "off")
	if statuses, err := DeliverActivity(context.Background(), root, true); err != nil || statuses != nil {
		t.Fatalf("R4: delivery ran while off: %+v %v", statuses, err)
	}
	t.Setenv(ActivityDeliveryEnv, "")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	statuses, err := DeliverActivity(ctx, root, false)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("R4: delivery took %v past a 200ms deadline", elapsed)
	}
	if err != nil || statuses[0].Pending != 1 || statuses[0].LastError == "" {
		t.Fatalf("R4: a sink past the deadline: %+v %v", statuses, err)
	}
}

// R1: a stored declaration pose settings would refuse is an error pose check
// reports.
func TestAnInvalidStoredSinkDeclarationIsAProblem(t *testing.T) {
	settings := settingapi.ProjectSettings{SchemaVersion: 1, Values: map[string]json.RawMessage{settingapi.SettingActivitySinks: json.RawMessage(`[{"name":"a","url":"http://x.example/","token_env":"GITHUB_TOKEN"}]`)}}
	if _, invalid := settings.Problems(); len(invalid) != 1 {
		t.Fatalf("R1: an invalid stored declaration was not a problem: %v", invalid)
	}
	settings.Values[settingapi.SettingActivitySinks] = json.RawMessage(`"[]"`)
	if _, invalid := settings.Problems(); len(invalid) != 1 {
		t.Fatalf("R1: a string holding the array was accepted: %v", invalid)
	}
}
