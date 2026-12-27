package pose

import "testing"

func TestBundleScopePrefixKeepsAmbiguityAndTruncation(t *testing.T) {
	for _, raw := range []string{`{"payload":{"scope":{"ref":"a"}}}`, `{"payload":{"scope":{"ref":"b","ref":"a"}}}`, `{"payload":{"scope":{"ref":"a"}`, `{"payload":[]}`, `{}`} {
		data := []byte(raw)
		value, found, ambiguous := sniffJSONString(data, "payload", "scope", "ref")
		for i := 0; i < 2; i++ {
			v, f, a := readBundleScopePrefix(data)
			if v != value || f != found || a != ambiguous {
				t.Fatal(raw, v, f, a)
			}
		}
	}
}
