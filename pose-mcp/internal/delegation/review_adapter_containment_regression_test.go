package delegation

import "testing"

func TestAdapterContainmentOverlappingSessionDoesNotExposeCredentialSuffix(t *testing.T) {
	session := "fixture-session-ref"
	secret := session + "-secret-suffix-123456"
	raw := []byte(session + " " + secret)
	retained, err := RedactReviewCapture(raw, []string{secret}, session, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if string(retained) != "[private-session] [credential]" {
		t.Fatal("overlapping session prevented complete credential redaction", string(retained))
	}
}
