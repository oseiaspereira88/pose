package pose

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Spec pose-signed-encodings-decode-strictly: every base64 the engine decodes
// is decoded strictly, so a signature, a key or a cursor has one spelling;
// a non-strict decoding accepts nonzero padding bits and gives the same bytes
// a second spelling. This guard fails when one comes back.
func TestEngineDecodesBase64Strictly(t *testing.T) {
	loose := regexp.MustCompile(`base64\.\w+Encoding\.DecodeString\(`)
	var found []string
	for _, dir := range []string{".", "../cli", "../mcpserver"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range strings.Split(string(raw), "\n") {
				if loose.MatchString(line) {
					found = append(found, filepath.ToSlash(file)+":"+itoaLine(i+1))
				}
			}
		}
	}
	if len(found) != 0 {
		t.Fatalf("base64 decoded without Strict(): %v", found)
	}
}

func itoaLine(n int) string {
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
