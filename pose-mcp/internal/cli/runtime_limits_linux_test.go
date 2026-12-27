package cli

import (
	"os"
	"reflect"
	"testing"
)

func TestRuntimeControlValues(t *testing.T) {
	values := map[string]string{"cpu-millis": "1500", "memory-mib": "128"}
	want := map[string]string{"cpu.max": "150000 100000", "memory.max": "134217728"}
	if got := controlValues(values); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if applyControls(root, values) == nil {
		t.Fatal("missing controller accepted")
	}
	for name := range want {
		if err := root.WriteFile(name, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyControls(root, values); err != nil {
		t.Fatal(err)
	}
}
