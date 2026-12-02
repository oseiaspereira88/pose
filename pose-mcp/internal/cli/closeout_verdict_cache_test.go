package cli

import (
	"os"
	"testing"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-closeout-verdict-reused-by-input-digest: the cache round-trips,
// shares items between scopes and is ignored under another context.
func TestCloseoutVerdictCacheRoundTripsAndBindsItsContext(t *testing.T) {
	root := t.TempDir()
	shared := pose.ReadClosureItem{Kind: "file", Path: "/x", Digest: "d1"}
	cache := loadCloseoutVerdictCache(root, "ctx")
	cache.record("spec:a", pose.ReadClosure{Items: []pose.ReadClosureItem{shared, {Kind: "file", Path: "/a", Digest: "da"}}})
	cache.record("spec:b", pose.ReadClosure{Items: []pose.ReadClosureItem{shared}})
	cache.record("spec:c", pose.ReadClosure{Items: []pose.ReadClosureItem{{Kind: "file", Path: "/c", Digest: "dc"}}})
	cache.forget("spec:c")
	cache.save(root)
	loaded := loadCloseoutVerdictCache(root, "ctx")
	if len(loaded.Scopes) != 2 || len(loaded.Items) != 2 {
		t.Fatalf("scopes %d items %d", len(loaded.Scopes), len(loaded.Items))
	}
	if other := loadCloseoutVerdictCache(root, "another"); len(other.Scopes) != 0 {
		t.Fatal("a cache of another context was used")
	}
	if err := os.WriteFile(closeoutVerdictCachePath(root), []byte(`{"schema_version":1,"context":"ctx","items":[],"scopes":{"spec:a":{"items":[3]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if bad := loadCloseoutVerdictCache(root, "ctx"); len(bad.Scopes) != 0 {
		t.Fatal("a cache naming a missing item was used")
	}
}
