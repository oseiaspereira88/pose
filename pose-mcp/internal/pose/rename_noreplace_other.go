//go:build !linux

package pose

// renameNoReplacePath renames from to to only when to is absent; outside
// Linux the check precedes the rename.
func renameNoReplacePath(from, to string) error { return renameIfAbsent(from, to) }
