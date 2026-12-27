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

func TestRuntimeAffinityAndIOReadback(t *testing.T) {
	want := "8:0 rbps=10000 wiops=40"
	actual := "8:1 rbps=1\n8:0 rbps=10000 wbps=max riops=max wiops=40\n"
	if !controlMatches("io.max", want, actual) || controlMatches("io.max", want, "8:0 rbps=10000 wiops=max") || controlMatches("io.max", want, "8:1 rbps=10000 wiops=40") {
		t.Fatal("wrong device or limit")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for k, v := range map[string]string{"cpuset.cpus": "", "cpuset.cpus.effective": "1", "io.max": ""} {
		if err := root.WriteFile(k, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	flags := map[string]string{"cpus": "1-2", "io-max": want}
	if applyControls(root, flags) == nil {
		t.Fatal("partial CPU grant accepted")
	}
	if err := root.WriteFile("cpuset.cpus.effective", []byte("1-2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := applyControls(root, flags); err != nil {
		t.Fatal(err)
	}
}
