//go:build !unix && !windows

package pose

// pathIdentity is "" where the platform gives no identity: nothing is
// bound by it, so nothing it would authorize is done.
func pathIdentity(string) string { return "" }
