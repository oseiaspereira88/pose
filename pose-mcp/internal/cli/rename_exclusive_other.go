//go:build !linux && !darwin && !windows

package cli

// renameExclusivePath has no one-step exclusive move here: the caller
// refuses the move rather than link and remove (batch round 33, N1503).
func renameExclusivePath(from, to string) (bool, error) { return false, nil }
