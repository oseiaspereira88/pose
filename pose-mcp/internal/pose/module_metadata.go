package pose

import "encoding/json"

// DecodeModuleMetadataStrings reads a module-metadata.json document and
// returns, for the defaults and for each module, the fields whose value is a
// JSON string. A field of another type, such as the `dependsOn` list and the
// `selfContained` boolean that validate's scope selection reads, is skipped
// rather than making the whole document unreadable for readers that use only
// string fields (spec pose-module-metadata-typed-fields-keep-string-readers).
// A document that is not valid JSON, or whose modules are not objects, is an
// error, as it was; defaults that are not an object are read as none. Both
// maps are non-nil when err is nil.
func DecodeModuleMetadataStrings(raw []byte) (map[string]string, map[string]map[string]string, error) {
	var doc struct {
		Modules map[string]map[string]json.RawMessage `json:"modules"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, err
	}
	// Defaults that are not an object are read as none, so their shape does
	// not cost the readers the modules (review round 2, N3). They are decoded
	// into a map, so repeated defaults objects merge as they did for the
	// index (review round 3, N9).
	var withDefaults struct {
		Defaults map[string]json.RawMessage `json:"defaults"`
	}
	// A defaults occurrence of another shape is skipped and the objects
	// decoded around it are kept (review round 4, N14): encoding/json
	// completes the decoding after a type error, and the document is known
	// to be valid JSON here.
	_ = json.Unmarshal(raw, &withDefaults)
	defaults := moduleMetadataStringFields(withDefaults.Defaults)
	modules := make(map[string]map[string]string, len(doc.Modules))
	for path, fields := range doc.Modules {
		modules[path] = moduleMetadataStringFields(fields)
	}
	return defaults, modules, nil
}

func moduleMetadataStringFields(fields map[string]json.RawMessage) map[string]string {
	out := make(map[string]string, len(fields))
	for key, value := range fields {
		// A null field reads as the empty string, as decoding into a map of
		// strings read it.
		var s string
		if json.Unmarshal(value, &s) == nil && (value[0] == '"' || string(value) == "null") {
			out[key] = s
		}
	}
	return out
}
