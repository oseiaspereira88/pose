//go:build !linux

package pose

// batchProcessStart has no start time to read here.
func batchProcessStart(int) string { return "" }
