package pose

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 19 of pose-activity-sink-delivery.

func sinkRepo(t *testing.T, sinks string, events ...string) (string, *activitySinkServer, *httptest.Server) {
	t.Helper()
	t.Setenv(ActivityDeliveryEnv, "")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19", "r19-token")
	root := activityRepo(t, "Dev")
	sink := &activitySinkServer{status: http.StatusOK}
	server := httptest.NewServer(sink)
	t.Cleanup(server.Close)
	declareSinks(t, root, strings.ReplaceAll(sinks, "SERVER", server.URL))
	for _, id := range events {
		if err := Activities(Store{Root: root}).RecordActivity(settingapi.ActivitySpecStarted, id, nil, id); err != nil {
			t.Fatal(err)
		}
	}
	return root, sink, server
}

const oneSink = `[{"name":"r19","url":"SERVER/a","token_env":"POSE_ACTIVITY_TOKEN_R19"}]`

// S01: a token is sent only to the origin the machine bound it to.
func TestATokenGoesOnlyToTheOriginTheMachineBoundIt(t *testing.T) {
	root, sink, server := sinkRepo(t, oneSink, "one")
	for _, bound := range []string{"", "https://elsewhere.example"} {
		t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", bound)
		statuses, err := DeliverActivity(context.Background(), root, true)
		if err != nil || statuses[0].Delivered != 0 || !strings.Contains(statuses[0].LastError, "_ORIGIN") {
			t.Fatalf("S01: bound %q: %+v %v", bound, statuses, err)
		}
	}
	if len(sink.auth) != 0 {
		t.Fatal("S01: the token reached an unbound destination")
	}
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL+"/")
	if statuses, _ := DeliverActivity(context.Background(), root, true); statuses[0].Delivered != 1 {
		t.Fatalf("S01: the bound origin was refused: %+v", statuses)
	}
}

// S03: a sink pointed at another destination does not inherit the
// acknowledgements of the old one.
func TestASinkMovedToAnotherURLStartsAgain(t *testing.T) {
	root, _, server := sinkRepo(t, oneSink, "one")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	if statuses, _ := DeliverActivity(context.Background(), root, true); statuses[0].Delivered != 1 {
		t.Fatalf("%+v", statuses)
	}
	declareSinks(t, root, `[{"name":"r19","url":"`+server.URL+`/b","token_env":"POSE_ACTIVITY_TOKEN_R19"}]`)
	if statuses, _ := ActivityDeliveryStatus(root); statuses[0].Pending != 1 {
		t.Fatalf("S03: the new destination inherited the old cursor: %+v", statuses)
	}
}

// S05: the roots an event was recorded in are the ones delivered.
func TestTheRecordedRootsAreTaken(t *testing.T) {
	TakeActivityRecorded()
	a, b := activityRepo(t, "Dev"), activityRepo(t, "Dev")
	Activities(Store{Root: a}).RecordActivity(settingapi.ActivitySpecStarted, "x", nil, "x")
	Activities(Store{Root: b}).RecordActivity(settingapi.ActivitySpecStarted, "y", nil, "y")
	roots := TakeActivityRecorded()
	if len(roots) != 2 || len(TakeActivityRecorded()) != 0 {
		t.Fatalf("S05: %v", roots)
	}
}

// S06: a deliverer holding the lock keeps another out.
func TestOneDelivererAtATime(t *testing.T) {
	root, sink, server := sinkRepo(t, oneSink, "one")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	release, err := LockExclusive(filepath.Join(dir, activityDeliveryDir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	var busy *ActivityDeliveryBusy
	if statuses, err := DeliverActivity(context.Background(), root, true); !errors.As(err, &busy) || statuses != nil || len(sink.auth) != 0 {
		t.Fatalf("S06: a second deliverer ran: %+v %v", statuses, err)
	}
}

// S08: a slow first sink does not starve a healthy second one.
func TestASlowSinkDoesNotStarveTheNext(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)
	root, sink, server := sinkRepo(t, `[{"name":"slow","url":"`+slow.URL+`","token_env":"POSE_ACTIVITY_TOKEN_R19S"},{"name":"r19","url":"SERVER/a","token_env":"POSE_ACTIVITY_TOKEN_R19"}]`, "one")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19S", "s")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19S_ORIGIN", slow.URL)
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	statuses, err := DeliverActivity(ctx, root, true)
	if err != nil || len(statuses) != 2 || statuses[1].Delivered != 1 || len(sink.auth) != 1 {
		t.Fatalf("S08: %+v %v", statuses, err)
	}
}

// S09: a cursor that was not saved is reported after a successful post.
func TestAnUnsavedCursorIsReported(t *testing.T) {
	root, _, server := sinkRepo(t, oneSink, "one")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	if statuses, _ := DeliverActivity(context.Background(), root, true); statuses[0].Delivered != 1 {
		t.Fatalf("%+v", statuses)
	}
	Activities(Store{Root: root}).RecordActivity(settingapi.ActivitySpecStarted, "two", nil, "two")
	dir := filepath.Join(activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir"), activityDeliveryDir)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o700)
	if f, err := os.CreateTemp(dir, "probe"); err == nil {
		f.Close()
		os.Remove(f.Name())
		t.Skip("the directory stays writable here")
	}
	statuses, _ := DeliverActivity(context.Background(), root, true)
	if len(statuses) != 1 || statuses[0].SaveError == "" || !statuses[0].Failed() {
		t.Fatalf("S09: %+v", statuses)
	}
}

// S10: a corrupt delivery state is refused before any post, without panic.
func TestACorruptDeliveryStateIsRefused(t *testing.T) {
	root, sink, server := sinkRepo(t, oneSink, "one")
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	dir := filepath.Join(activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir"), activityDeliveryDir)
	os.MkdirAll(dir, 0o700)
	sinks, _ := ActivitySinks(root)
	os.WriteFile(activityDeliveryStatePath(dir, sinks[0]), []byte(`{"delivered":[],"failures":-5}`), 0o600)
	sink.status = http.StatusServiceUnavailable
	statuses, err := DeliverActivity(context.Background(), root, true)
	if err != nil || statuses[0].StateError == "" || len(sink.auth) != 0 {
		t.Fatalf("S10: %+v %v", statuses, err)
	}
}

// S11: an event outside the contract is never sent.
func TestAnEventOutsideTheContractIsNotSent(t *testing.T) {
	root, sink, server := sinkRepo(t, oneSink)
	t.Setenv("POSE_ACTIVITY_TOKEN_R19_ORIGIN", server.URL)
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	line := `{"schema":"pose.activity/v1","event_id":"act-000000000000000000000001","kind":"spec.started","actor":"x","occurred_at":"2026-12-09T00:00:00Z","payload":{"notes":"free text"}}` + "\n"
	os.WriteFile(filepath.Join(dir, activityJournalName), []byte(line), 0o600)
	statuses, _ := DeliverActivity(context.Background(), root, true)
	if len(sink.auth) != 0 || statuses[0].Delivered != 0 {
		t.Fatalf("S11: %+v", statuses)
	}
}

// S12: null and a repeated field are refused at declaration.
func TestASinkDeclarationRefusesNullAndRepeatedFields(t *testing.T) {
	if _, err := settingapi.ParseActivitySinks("null"); err == nil {
		t.Fatal("S12: null was accepted")
	}
	if _, err := settingapi.ParseActivitySinks(`[{"name":"a","url":"https://a.example","url":"https://b.example","token_env":"POSE_ACTIVITY_TOKEN_A"}]`); err == nil {
		t.Fatal("S12: a repeated url was accepted")
	}
}
