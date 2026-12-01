package pose

import (
	"encoding/base64"
	"errors"
)

// DecodeCanonicalBase64 decodes s with enc and accepts only the spelling enc
// writes for the same bytes. Go's decoders read other spellings as the same
// bytes: a non-strict one accepts nonzero padding bits, and a strict one still
// skips CR and LF, so a signature, a key or a cursor would have several (spec
// pose-signed-encodings-decode-strictly). This is the engine's only base64
// decoder: a source test refuses the other decode forms it lists (L1) and pins
// this function's text, so a change here is reviewed with that test.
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
