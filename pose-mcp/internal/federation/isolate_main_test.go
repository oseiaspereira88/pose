package federation

import (
	"fmt"
	"os"
	"testing"

	"github.com/harne8/pose-mcp/internal/testgit"
)

func TestMain(m *testing.M) {
	cleanup, err := testgit.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}
