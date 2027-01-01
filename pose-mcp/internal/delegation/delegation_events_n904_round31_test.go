package delegation

import "testing"

// Batch round 31, N904: an empty nested discriminator, a Codex item type or
// a Claude content type, makes the event unreadable.
func TestAnEmptyNestedDiscriminatorIsUnreadable(t *testing.T) {
	for _, e := range []map[string]any{
		{"type": "item.started", "item": map[string]any{"type": "", "command": "rm -rf x"}},
		{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "", "name": "Bash"}}}},
	} {
		if delegationEventShapeReadable(e) {
			t.Fatalf("N904: %v was read", e)
		}
	}
}
