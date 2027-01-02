package cli

import "testing"

// Batch round 31, Operand: a results path that starts with a dash is quoted
// as ./-path, so the suggested --json-out takes it as a value.
func TestAShellOperandIsNeverAnOption(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"--results.json":                         "./--results.json",
		"-r.json":                                "./-r.json",
		".pose/results/delivery-validation.json": ".pose/results/delivery-validation.json",
		"has space.json":                         "'has space.json'",
	} {
		if got := shellOperand(in); got != want {
			t.Errorf("shellOperand(%q) = %q, want %q", in, got, want)
		}
	}
}
