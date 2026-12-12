package pose

import "testing"

// Batch round 31, N84: a Claude text block with a null or absent text is not
// a readable event, so the stream is incomplete rather than silent.
func TestATextBlockWithoutTextIsUnreadable(t *testing.T) {
	for _, part := range []map[string]any{{"type": "text", "text": nil}, {"type": "text"}} {
		e := map[string]any{"type": "assistant", "message": map[string]any{"content": []any{part}}}
		if delegationEventShapeReadable(e) {
			t.Fatalf("N84: %v was read", part)
		}
	}
	if !delegationEventShapeReadable(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": "ok"}}}}) {
		t.Fatal("N84: a text block with text is unreadable")
	}
}
