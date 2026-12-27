package release

import (
	"testing"
	"testing/fstest"
)

func TestChangelogReadPort(t *testing.T) {
	files := fstest.MapFS{"log/v1.0.0.md": {Data: []byte("version")}, "log/unreleased/one.md": {Data: []byte("body")}}
	parse := func(raw string) (map[string]string, string) { return map[string]string{"spec": "one"}, raw }
	log, err := GetChangelog(files, "log", "v1.0.0", parse)
	if err != nil || log.VersionBody != "version" || len(log.Unreleased) != 1 || log.Unreleased[0].Body != "body" {
		t.Fatal(log, err)
	}
	if _, err := GetChangelog(files, "log", "../other", parse); err == nil {
		t.Fatal("escaped changelog directory")
	}
}
