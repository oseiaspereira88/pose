package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func TestDispatchTriggers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "specs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(slug, head, trace string) {
		t.Helper()
		body := "---\nslug: " + slug + "\nstatus: in-progress\ncreated_at: 2026-12-10\n" + head + "---\n# Spec: " + slug + "\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n" + trace + "\n"
		if err := os.WriteFile(filepath.Join(dir, slug+".md"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("done-a", "priority: 7\n", "- R1 [satisfied] test:TestA")
	write("done-b", "", "- R1 [satisfied] test:TestB")
	write("unfinished", "priority: 0\n", "")
	for _, c := range []struct {
		name     string
		values   map[string]string
		day      int
		held     map[string]string
		ready    []string
		triggers []string
	}{
		{"sequential never asks", nil, 30, nil, []string{"done-a", "done-b"}, []string{}},
		{"batched below every trigger", map[string]string{"flow.policy": `"batched"`}, 17, nil, []string{"done-a", "done-b"}, []string{}},
		// Three are open, and the unfinished one does not fill the batch.
		{"ceiling above the finished", map[string]string{"flow.policy": `"batched"`, "gates.batch_ceiling": "3"}, 17, nil, []string{"done-a", "done-b"}, []string{}},
		{"ceiling", map[string]string{"flow.policy": `"batched"`, "gates.batch_ceiling": "2"}, 17, nil, []string{"done-a", "done-b"}, []string{DispatchByCeiling}},
		{"age", map[string]string{"flow.policy": `"batched"`}, 18, nil, []string{"done-a", "done-b"}, []string{DispatchByAge}},
		{"priority", map[string]string{"flow.policy": `"batched"`, "flow.dispatch_priority": "7"}, 17, nil, []string{"done-a", "done-b"}, []string{DispatchByPriority}},
		{"a held spec triggers nothing", map[string]string{"flow.policy": `"batched"`, "flow.dispatch_priority": "7"}, 17, map[string]string{"done-a": "reviewed"}, []string{"done-b"}, []string{}},
		{"continuous", map[string]string{"flow.policy": `"continuous"`}, 10, nil, []string{"done-a", "done-b"}, []string{DispatchByQueue}},
		{"continuous with nothing left", map[string]string{"flow.policy": `"continuous"`}, 30, map[string]string{"done-a": "x", "done-b": "y"}, []string{}, []string{}},
	} {
		settings := settingapi.ProjectSettings{}
		for key, value := range c.values {
			settings = settings.WithValue(key, json.RawMessage(value))
		}
		var asked []string
		got, err := FlowFor(Store{Root: root}).DispatchTrigger(settings, time.Date(2026, 12, c.day, 0, 0, 0, 0, time.UTC), func(slugs []string, _ RunLedger) (map[string]string, error) {
			asked = slugs
			return c.held, nil
		})
		if err != nil || !reflect.DeepEqual(asked, []string{"done-a", "done-b"}) || !reflect.DeepEqual(got.Ready, c.ready) || !reflect.DeepEqual(got.Triggers, c.triggers) || got.Due != (len(c.triggers) > 0) {
			t.Errorf("%s: %+v %v %v", c.name, got, asked, err)
		}
	}
	lost := errors.New("ledger lost")
	if got, err := FlowFor(Store{Root: root}).DispatchTrigger(settingapi.ProjectSettings{}, time.Now(), func([]string, RunLedger) (map[string]string, error) { return nil, lost }); !errors.Is(err, lost) || got.Due {
		t.Fatal(got, err)
	}
	if got, err := FlowFor(Store{Root: t.TempDir()}).DispatchTrigger(settingapi.ProjectSettings{}, time.Now(), nil); err != nil || got.Due {
		t.Fatal(got, err)
	}
}
