package core

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// DigestBytes is the canonical textual digest of a byte string.
func DigestBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// IsSHA256 reports whether value is written in the form DigestBytes returns.
func IsSHA256(value string) bool {
	digest, ok := strings.CutPrefix(value, "sha256:")
	if !ok || len(digest) != 64 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}
