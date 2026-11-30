//go:build windows

package cli

// manifestOpenFlags: opening a file does not block on Windows.
const manifestOpenFlags = 0
