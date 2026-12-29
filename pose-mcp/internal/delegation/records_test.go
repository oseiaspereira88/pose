package delegation

import (
	"errors"
	"reflect"
	"testing"
)

func TestPublishTaskCommitLast(t *testing.T) {
	if TaskID(nil) != "trn-e3b0c44298fc1c14" {
		t.Fatal(TaskID(nil))
	}
	for _, events := range [][]byte{nil, {}, []byte("events")} {
		want := []string{"id.prompt:p", "id.transcript:o", "id.stderr:e"}
		if events != nil {
			want = append(want, "id.events.ndjson:"+string(events))
		}
		want = append(want, "id.json:{}\n")
		for stop := 1; stop <= len(want)+1; stop++ {
			var got []string
			fault := errors.New("conflict")
			err := PublishTask("id", []byte("p"), []byte("o"), []byte("e"), events, []byte("{}"), func(name string, data []byte) error {
				got = append(got, name+":"+string(data))
				if len(got) == stop {
					return fault
				}
				return nil
			})
			if !reflect.DeepEqual(got, want[:min(stop, len(want))]) || (stop <= len(want)) != errors.Is(err, fault) {
				t.Fatalf("%v: %v", got, err)
			}
		}
	}
}
