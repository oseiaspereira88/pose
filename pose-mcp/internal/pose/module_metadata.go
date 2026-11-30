package pose

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// DecodeModuleMetadataStrings reads a module-metadata.json document and
// returns, for the defaults and for each module, the fields whose value is a
// JSON string. A field of another type, such as the `dependsOn` list and the
// `selfContained` boolean that validate's scope selection reads, is skipped
// rather than making the whole document unreadable for readers that use only
// string fields (spec pose-module-metadata-typed-fields-keep-string-readers).
//
// The document is read as the map-of-strings decoding read it, except that a
// value of another type is skipped instead of failing the document: keys
// match `defaults` and `modules` in any case; repeated defaults objects merge
// and a defaults value that is not an object is skipped (review rounds 2-4,
// N3, N9, N14); a null field reads as the empty string; and a later value
// that is not a string never replaces an earlier string under the same key
// (review round 7); a null header resets what earlier ones of its name
// declared, and a document holding only null is empty (round 8). A document that is not valid JSON, or whose modules are
// not objects, is an error, as it was. Both maps are non-nil when err is nil.
func DecodeModuleMetadataStrings(raw []byte) (map[string]string, map[string]map[string]string, error) {
	if !json.Valid(raw) {
		var probe any
		return nil, nil, json.Unmarshal(raw, &probe)
	}
	defaults := map[string]string{}
	modules := map[string]map[string]string{}
	if string(bytes.TrimSpace(raw)) == "null" {
		return defaults, modules, nil
	}
	top, ok, err := moduleMetadataObjectMembers(raw)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, fmt.Errorf("pose: module metadata is not a JSON object")
	}
	for _, member := range top {
		switch {
		case strings.EqualFold(member.key, "defaults"):
			// A null header resets what earlier ones declared, as decoding
			// null into a map did (review round 8).
			if string(member.value) == "null" {
				defaults = map[string]string{}
				continue
			}
			fields, isObject, err := moduleMetadataObjectMembers(member.value)
			if err != nil {
				return nil, nil, err
			}
			if isObject {
				mergeModuleMetadataStrings(defaults, fields)
			}
		case strings.EqualFold(member.key, "modules"):
			if string(member.value) == "null" {
				modules = map[string]map[string]string{}
				continue
			}
			entries, isObject, err := moduleMetadataObjectMembers(member.value)
			if err != nil {
				return nil, nil, err
			}
			if !isObject {
				return nil, nil, fmt.Errorf("pose: module metadata modules is not an object")
			}
			for _, entry := range entries {
				// A repeated module replaces the earlier one, as decoding
				// into a map element did.
				fields := map[string]string{}
				if string(entry.value) != "null" {
					members, isObject, err := moduleMetadataObjectMembers(entry.value)
					if err != nil {
						return nil, nil, err
					}
					if !isObject {
						return nil, nil, fmt.Errorf("pose: module metadata entry %.64q is not an object", entry.key)
					}
					mergeModuleMetadataStrings(fields, members)
				}
				modules[entry.key] = fields
			}
		}
	}
	return defaults, modules, nil
}

type moduleMetadataMember struct {
	key   string
	value json.RawMessage
}

// moduleMetadataObjectMembers lists an object's members in document order,
// repeated keys included; ok is false when the value is not an object.
func moduleMetadataObjectMembers(raw json.RawMessage) ([]moduleMetadataMember, bool, error) {
	trimmed := bytes.TrimLeft(raw, " \t\r\n")
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil {
		return nil, false, err
	}
	var members []moduleMetadataMember
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false, err
		}
		key, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false, err
		}
		members = append(members, moduleMetadataMember{key: key, value: value})
	}
	return members, true, nil
}

// mergeModuleMetadataStrings sets the string and null members of an object
// in document order; a member of another type is skipped and leaves an
// earlier value of its key in place.
func mergeModuleMetadataStrings(into map[string]string, members []moduleMetadataMember) {
	for _, member := range members {
		if string(member.value) == "null" {
			into[member.key] = ""
			continue
		}
		var s string
		if len(member.value) > 0 && member.value[0] == '"' && json.Unmarshal(member.value, &s) == nil {
			into[member.key] = s
		}
	}
}
