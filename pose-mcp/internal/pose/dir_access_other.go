//go:build !windows

package pose

// DirWritableByOthers is "" outside Windows: there the publication checks
// the staging directory's owner and mode itself (batch round 46,
// relocation Stage25).
func DirWritableByOthers(string) (string, error) { return "", nil }
