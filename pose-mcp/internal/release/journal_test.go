package release

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRecordJournal(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"append", "replay", "invalid", "changed", "interrupted"} {
		failure := errors.New(mode)
		published := ""
		dup, err := Record([]byte("1\n"), []int{1}, 2, func(int) bool { return mode == "replay" || mode == "invalid" }, func(events []int) []string {
			if mode == "invalid" {
				return []string{"gap"}
			}
			if mode != "replay" && len(events) != 2 {
				t.Fatal(events)
			}
			return nil
		}, func() error {
			if mode == "changed" {
				return failure
			}
			return nil
		}, func(raw []byte) error {
			published = string(raw)
			if mode == "interrupted" {
				return failure
			}
			return nil
		})
		want := ""
		if mode == "append" || mode == "interrupted" {
			want = "1\n2\n"
		}
		if published != want || dup != (mode == "replay") || (err == nil) != (mode == "append" || mode == "replay") {
			t.Fatal(mode, dup, err, published)
		}
	}
}

func TestReadJournalInterruptedPublication(t *testing.T) {
	t.Parallel()
	decode := func(line []byte, e *int) error { return json.Unmarshal(line, e) }
	for _, tc := range []struct {
		suffix      string
		interrupted bool
	}{{"12", true}, {"invalid\n", false}, {"\n", false}} {
		events, fault := ReadJournal([]byte("3\n"+tc.suffix), decode)
		if events != nil || fault == nil || fault.Valid != 1 || fault.Offset != 2 || fault.Interrupted != tc.interrupted || string(fault.Bytes) != strings.TrimSuffix(tc.suffix, "\n") {
			t.Fatal(events, fault)
		}
	}
	for _, raw := range []string{"", "3\n12\n"} {
		events, fault := ReadJournal([]byte(raw), decode)
		if fault != nil || events == nil || len(events) != strings.Count(raw, "\n") {
			t.Fatal(events, fault)
		}
	}
}
