package pose

import "testing"

// Batch round 26, Round9MaterialIdentity: the validation consumers classify
// by the declared layout; an instance that declares none is layout 1 and
// keeps its own spelling's class.
func TestAdministrativePathAtFollowsTheDeclaredLayout(t *testing.T) {
	root := t.TempDir()
	checked := 0
	for from, to := range layoutV2Map {
		if from == to {
			continue
		}
		shaped := ".pose/" + to + "/record.json"
		if isAdministrativePathIn(2, shaped) != isAdministrativePathIn(1, shaped) {
			checked++
			if IsAdministrativePathAt(root, shaped) != isAdministrativePathIn(1, shaped) {
				t.Fatalf("Round9MaterialIdentity: a layout-1 instance classified %s as layout 2 does", shaped)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no layout-2-shaped path is classified differently; the test proves nothing")
	}
}
