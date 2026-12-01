package pose

import (
	"encoding/base64"
	"errors"
)

// DecodeCanonicalBase64 decodes s with enc and accepts only the spelling enc
// writes for the same bytes. Go's decoders, strict ones included, read other
// spellings as the same bytes (nonzero padding bits; CR and LF anywhere), so a
// signature, a key or a cursor would have several (spec
// pose-signed-encodings-decode-strictly). This is the engine's only base64
// decoder; a source test refuses any other.
func DecodeCanonicalBase64(enc *base64.Encoding, s string) ([]byte, error) {
	b, err := enc.Strict().DecodeString(s)
	if err != nil {
		return nil, err
	}
	if enc.EncodeToString(b) != s {
		return nil, errors.New("base64: not the canonical spelling of its bytes")
	}
	return b, nil
}
