package pose

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/harne8/pose-mcp/internal/core"
	specapi "github.com/harne8/pose-mcp/internal/specs"
)

// What a source read lost is described in internal/core.
type (
	SourceLoss      = core.SourceLoss
	SourceExclusion = core.SourceExclusion
	SourceCoverage  = core.SourceCoverage
)

const (
	LossReadError      = core.LossReadError
	LossParseError     = core.LossParseError
	LossInvalid        = core.LossInvalid
	LossScanIncomplete = core.LossScanIncomplete
	LossUnsupported    = core.LossUnsupported
)

func specSlugFromPath(path string) string { return specapi.SlugFromPath(path) }

// sniffJSONString reads the readable prefix of a JSON record that may be truncated and
// returns the string at path (object keys from the top level), if the prefix has it
// exactly once. found is false when the prefix never reaches it and ambiguous is true
// when it appears more than once or the path crosses an array: a prefix that does not
// settle the answer attributes nothing. A key elsewhere in the record (a nested
// "bundle_id" in some metadata) is not at the path and proves nothing.
func sniffJSONString(raw []byte, path ...string) (value string, found, ambiguous bool) {
	type frame struct {
		object    bool
		key       string
		expectKey bool
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	var stack []frame
	seen := make([]int, len(path))
	at := func() bool {
		if len(stack) != len(path) {
			return false
		}
		for i, f := range stack {
			if !f.object || !strings.EqualFold(f.key, path[i]) {
				return false
			}
		}
		return true
	}
	ancestorsOK := func(n int) bool {
		for i := 0; i < n; i++ {
			if !stack[i].object || !strings.EqualFold(stack[i].key, path[i]) {
				return false
			}
		}
		return true
	}
	valueDone := func() {
		if n := len(stack); n > 0 && stack[n-1].object {
			stack[n-1].expectKey = true
		}
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case json.Delim:
			switch t {
			case '{':
				stack = append(stack, frame{object: true, expectKey: true})
			case '[':
				stack = append(stack, frame{})
			default:
				stack = stack[:len(stack)-1]
				valueDone()
			}
		case string:
			if n := len(stack); n > 0 && stack[n-1].object && stack[n-1].expectKey {
				stack[n-1].key, stack[n-1].expectKey = t, false
				// A name on the path seen twice at its own level makes the record
				// ambiguous as soon as the name is read, whatever follows it (a null, a
				// number, a string cut short): the decoder of the whole record would
				// keep the last one, so the first proves nothing.
				if n-1 < len(path) && strings.EqualFold(t, path[n-1]) && ancestorsOK(n-1) {
					seen[n-1]++
					if seen[n-1] > 1 {
						return "", false, true
					}
				}
				continue
			}
			// A string value. The path names the keys of the objects above it, and the
			// last key is the one this value belongs to.
			if len(stack) == len(path) && at() {
				if found {
					return "", false, true
				}
				value, found = t, true
			}
			valueDone()
		default:
			valueDone()
		}
	}
	return value, found, false
}
