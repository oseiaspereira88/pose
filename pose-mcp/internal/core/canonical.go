package core

import "encoding/json"

// CanonicalJSON is the byte form of a record written once and compared or
// digested later: two-space indentation and a final newline.
func CanonicalJSON(value any) []byte {
	raw, _ := json.MarshalIndent(value, "", "  ")
	return append(raw, '\n')
}
