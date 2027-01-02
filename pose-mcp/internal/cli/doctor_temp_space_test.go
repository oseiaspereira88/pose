package cli

import (
	"strings"
	"testing"
)

// Spec pose-engine-diagnoses-operating-pitfalls R4: a temporary directory
// below what validation needs is a warning that says how to fix it.
func TestDoctorWarnsAboutASmallTemporaryDirectory(t *testing.T) {
	t.Parallel()
	free := func(n uint64, ok bool) func(string) (uint64, bool) {
		return func(string) (uint64, bool) { return n, ok }
	}
	if level, message, hint := doctorTempSpace("/tmp", free(1<<30, true), localeEN); level != "warn" || !strings.Contains(message, "1.0 GiB free") || !strings.Contains(hint, "TMPDIR") {
		t.Fatalf("small: %s %s %s", level, message, hint)
	}
	if level, _, _ := doctorTempSpace("/tmp", free(validationTempMinBytes, true), localeEN); level != "ok" {
		t.Fatalf("enough: %s", level)
	}
	if level, _, _ := doctorTempSpace("/tmp", free(0, false), localeEN); level != "" {
		t.Fatalf("unreadable: %s", level)
	}
	// Batch round 32, N407: TMPDIR is escaped in both messages.
	for _, n := range []uint64{1 << 30, validationTempMinBytes} {
		if _, message, _ := doctorTempSpace("/tmp/a\nwarn: forged", free(n, true), localeEN); strings.Contains(message, "\n") {
			t.Fatalf("N407: TMPDIR not escaped: %q", message)
		}
	}
}
