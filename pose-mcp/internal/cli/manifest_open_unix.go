//go:build !windows

package cli

import "syscall"

// manifestOpenFlags opens without blocking, so a FIFO where a manifest is
// expected never hangs the doctor (spec
// pose-module-metadata-typed-fields-keep-string-readers, review round 3, N11).
const manifestOpenFlags = syscall.O_NONBLOCK
