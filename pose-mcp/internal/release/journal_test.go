package release

import (
	"errors"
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
