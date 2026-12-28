package delivery

import "testing"

func TestDeliveryChangeFraming(t *testing.T) {
	paths, err := ParseGitNameStatusNUL([]byte("R100\x00a\nb\x00c\x00M\x00z\x00"))
	if err != nil || len(paths) != 2 || paths[0].Action != "modified" || paths[1].OldPath != "a\nb" || paths[1].NewPath != "c" {
		t.Fatal(paths, err)
	}
	for _, raw := range []string{"M\x00a", "R101\x00a\x00b\x00", "R100\x00a\x00", "M\x00\xff\x00"} {
		if _, err := ParseGitNameStatusNUL([]byte(raw)); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	if _, err := ParseGitTrackedPaths([]byte("path\x00\x00")); err == nil {
		t.Fatal("accepted empty path")
	}
}
func TestDeliverySelectionPreservesGraph(t *testing.T) {
	all := []DeliveryIntegrityFinding{{Path: "a"}, {Path: "b"}}
	reverse, one := SelectPath(map[string][]string{"b": {"spec"}}, all, "./b")
	if len(reverse) != 1 || reverse["b"][0] != "spec" || len(one) != 1 || one[0].Path != "b" {
		t.Fatal(reverse, one)
	}
	one[0].Path = "other"
	if all[0].Path != "a" || all[1].Path != "b" {
		t.Fatal(all)
	}
	_, none := SelectPath(nil, all, "missing")
	if none == nil || len(none) != 0 {
		t.Fatal(none)
	}
}
