//go:build !darwin && !windows

package cli

import "os"

// heldImageChangedSinceStart is uncertain where no start time of the
// process is read: the held image is not compared (batch round 48, cost
// N2). Linux reads /proc/self/exe and never holds one.
func heldImageChangedSinceStart(os.FileInfo) bool { return true }
