package pose

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 27 of pose-instance-path-resolver, N1: equivalent spellings
// count by their parsed value, and comments do not count.
func TestPythonLiteralsCountByParsedValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.py")
	body := "# '.pose/in-a-comment'\n" +
		"a = '.pose/a'\n" +
		"b = \"./.pose/b\"\n" +
		"c = '.pose//c'\n" +
		"d = r\"\"\".pose\"\"\"\n" +
		"e = 'elsewhere/.pose'\n" +
		"f = b'.pose/f'\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := pythonPosePathLiteralCount(t, path); n != 5 {
		t.Fatalf("N1, Resolver11PythonBytes: counted %d, want 5", n)
	}
}
