package pose

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestTheChangeTimeBuildsOnA32BitLinux compiles the package for linux/386,
// whose Stat_t holds 32-bit time fields: the change time is widened before it
// is scaled (review round 31, N1202).
func TestTheChangeTimeBuildsOnA32BitLinux(t *testing.T) {
	if testing.Short() {
		t.Skip("cross-compiles the package")
	}
	cmd := exec.Command("go", "build", "-o", os.DevNull, ".")
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=386", "CGO_ENABLED=0", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("linux/386 build failed: %v\n%s", err, strings.TrimSpace(string(out)))
	}
}
