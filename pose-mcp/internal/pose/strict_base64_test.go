package pose

import (
	"encoding/base64"
	"strings"
	"testing"
)

// Spec pose-signed-encodings-decode-strictly: DecodeCanonicalBase64 accepts
// only the spelling its encoding writes for the decoded bytes. A source guard
// that every production decode goes through it is a follow-up of its own.

// The helper refuses every respelling of the same bytes, for the encodings
// the engine reads: nonzero padding bits (payloads and signatures whose
// length leaves them), a CR or LF anywhere, and changed padding (review round
// 7, N16).
func TestDecodeCanonicalBase64RefusesRespellings(t *testing.T) {
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.StdEncoding} {
		for n := 1; n <= 5; n++ {
			raw := []byte("payload!"[:n])
			canonical := enc.EncodeToString(raw)
			if got, err := DecodeCanonicalBase64(enc, canonical); err != nil || string(got) != string(raw) {
				t.Fatalf("%q: the canonical spelling was refused: %v", canonical, err)
			}
			respellings := []string{canonical[:1] + "\n" + canonical[1:], canonical + "\r\n"}
			if n%3 != 0 {
				// The last data character carries padding bits: set one.
				data := strings.TrimRight(canonical, "=")
				alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
				if enc == base64.RawURLEncoding {
					alphabet = base64URLAlphabet
				}
				last := strings.IndexByte(alphabet, data[len(data)-1])
				respellings = append(respellings, data[:len(data)-1]+string(alphabet[last|1])+canonical[len(data):])
				if enc == base64.StdEncoding {
					respellings = append(respellings, data)
				}
			}
			for _, s := range respellings {
				if _, err := DecodeCanonicalBase64(enc, s); err == nil {
					t.Errorf("%q (canonical %q): a respelling was accepted", s, canonical)
				}
			}
		}
	}
}
