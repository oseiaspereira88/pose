package pose

import "testing"

// Batch review round 5 of pose-review-dispatch-materializes-sealed-gitlinks,
// no-fetch-version-floor: the releases whose promisor path honors
// GIT_NO_LAZY_FETCH are 2.44.1, 2.45.1 and 2.46 on.
func TestTheNoLazyFetchVersionFloor(t *testing.T) {
	for out, want := range map[string]bool{
		"git version 2.43.0":             false,
		"git version 2.44.0":             false,
		"git version 2.44.1":             true,
		"git version 2.45.0":             false,
		"git version 2.45.1":             true,
		"git version 2.46.0":             true,
		"git version 2.56.0":             true,
		"git version 3.0.0":              true,
		"git version 2.39.5 (Apple Git)": false,
		"nonsense":                       false,
	} {
		if got := gitVersionHonorsNoLazyFetch(out); got != want {
			t.Errorf("%q: %v, want %v", out, got, want)
		}
	}
}
