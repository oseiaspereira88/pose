package pose

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 21, AS310: an event outside the activity contract is counted
// and never sent, and does not hold back the valid events behind it.
func TestAnInvalidEventDoesNotHoldBackTheValidOnes(t *testing.T) {
	t.Setenv(ActivityDeliveryEnv, "")
	t.Setenv("POSE_ACTIVITY_TOKEN_TEST", "secret-sink-token-value")
	root := activityRepo(t, "Dev Name")
	sink := &activitySinkServer{status: http.StatusOK}
	server := httptest.NewServer(sink)
	defer server.Close()
	t.Setenv("POSE_ACTIVITY_TOKEN_TEST_ORIGIN", server.URL)
	declareSinks(t, root, `[{"name":"test","url":"`+server.URL+`/activity","token_env":"POSE_ACTIVITY_TOKEN_TEST"}]`)
	s := ProjectRead{Root: root}
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, "one", nil, "one"); err != nil {
		t.Fatal(err)
	}
	dir, err := activityJournalDir(root)
	if err != nil || dir == "" {
		t.Fatal(dir, err)
	}
	f, err := os.OpenFile(filepath.Join(dir, activityJournalName), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"schema":"` + ActivitySchema + `","event_id":"not-an-id","occurred_at":"2026-12-09T00:00:00Z","kind":"spec.started"}` + "\n")
	f.Close()
	if err := Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecClosed, "one", nil, "close"); err != nil {
		t.Fatal(err)
	}
	statuses, err := DeliverActivity(context.Background(), root, true)
	if err != nil || len(statuses) != 1 || statuses[0].Delivered != 2 || statuses[0].Rejected != 1 || statuses[0].LastError != "" {
		t.Fatalf("AS310: an invalid event held back the valid ones: %+v %v", statuses, err)
	}
}
