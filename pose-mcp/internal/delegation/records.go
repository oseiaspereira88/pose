package delegation

import (
	"crypto/sha256"
	"fmt"
)

// TaskID binds a task to the canonical record before path assignment.
func TaskID(identity []byte) string {
	sum := sha256.Sum256(identity)
	return fmt.Sprintf("trn-%x", sum[:8])
}

// PublishTask publishes the record last. A reader discovering a JSON file
// must be able to read every attachment referenced by it.
func PublishTask(id string, prompt, stdout, stderr, events, record []byte, create func(string, []byte) error) error {
	for _, file := range []struct {
		name string
		data []byte
	}{
		{".prompt", prompt}, {".transcript", stdout}, {".stderr", stderr}, {".events.ndjson", events},
	} {
		if file.name == ".events.ndjson" && events == nil {
			continue
		}
		if err := create(id+file.name, file.data); err != nil {
			return err
		}
	}
	return create(id+".json", append(record, '\n'))
}
