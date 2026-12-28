package release

import (
	"fmt"
	"maps"
)

// SelectCut preserves fragment order and the exact outside list used for the
// release binding. The caller resolves and authorizes membership first.
func SelectCut(queue []ReleaseFragment, whole bool, members map[string]bool) ([]ReleaseFragment, []ReleaseFragment, error) {
	wanted := maps.Clone(members)
	selected, excluded := []ReleaseFragment{}, []ReleaseFragment{}
	for _, f := range queue {
		if whole || wanted[f.Spec] {
			selected = append(selected, f)
			delete(wanted, f.Spec)
		} else {
			excluded = append(excluded, f)
		}
	}
	if !whole && (len(selected) == 0 || len(wanted) != 0) {
		return nil, nil, fmt.Errorf("scope requires one pending fragment per selected local member: %v", wanted)
	}
	return selected, excluded, nil
}
