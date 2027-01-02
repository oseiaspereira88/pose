package cli

import "testing"

// Batch round 31, Config48 and Colon48: a labelled identifier after a colon
// is the session that expired, and a configuration noun after "invalid
// session" is not a session at all.
func TestOnlyTheResumedSessionItselfExpires(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"Session id: abc-123 not found":           true,
		"session identifier: 'abc' has expired":   true,
		"Unknown session":                         true,
		"unknown session: 4f2a-9c, start fresh":   true,
		"session id abc-123 has expired":          true,
		"Invalid session configuration":           false,
		"invalid session config: model not found": false,
		"Session setup failed: model not found":   false,
		// Batch round 32, Mask49 and Token49.
		"Unknown session: [private-session], start fresh": true,
		"session id: [private-session] not found":         true,
		"unknown session id: [private-session]":           true,
		"Invalid session_timeout_v2":                      false,
		"invalid session_timeout_v2: use a duration":      false,
		// Batch round 33, Colon50 and Bracket50.
		"Invalid session: model not found":  false,
		"Session [config] not found":        false,
		"Unknown session.":                  true,
		"invalid session id: abc123: retry": true,
		// Batch round 34, Typed51.
		"Invalid session: model-v2 not found": false,
		"session abc-123 not found":           true,
		"session: 'abc-123' not found":        true,
	} {
		if got := continuedSessionExpired.MatchString(text); got != want {
			t.Errorf("%q matched=%v, want %v", text, got, want)
		}
	}
}
