//go:build linux

package pose

// batchProcessStart is the start time that tells pid's life from a later
// one, or "" when it cannot be read.
func batchProcessStart(pid int) string {
	start, err := processStartTime(pid)
	if err != nil {
		return ""
	}
	return start
}
