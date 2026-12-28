package release

import "testing"

func TestReleaseCutMembership(t *testing.T) {
	q := []ReleaseFragment{{Spec: "b"}, {Spec: "c"}, {Spec: "a"}}
	members := map[string]bool{"a": true, "b": true}
	cut, out, err := SelectCut(q, false, members)
	if err != nil || len(cut) != 2 || cut[0].Spec != "b" || cut[1].Spec != "a" || len(out) != 1 || out[0].Spec != "c" || len(members) != 2 {
		t.Fatal(cut, out, err, members)
	}
	members["d"] = true
	if cut, out, err = SelectCut(q, false, members); err == nil || cut != nil || out != nil || err.Error() != "scope requires one pending fragment per selected local member: map[d:true]" {
		t.Fatal(cut, out, err)
	}
	if cut, out, err = SelectCut(q, true, nil); err != nil || len(cut) != 3 || out == nil || len(out) != 0 {
		t.Fatal(cut, out, err)
	}
}
