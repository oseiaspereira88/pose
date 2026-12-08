package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-closeout-verdict-reused-by-input-digest: the cache round-trips,
// shares items between scopes and is ignored under another context.
func TestCloseoutVerdictCacheRoundTripsAndBindsItsContext(t *testing.T) {
	// The authentication key lives in the user's configuration directory.
	isolateCloseoutVerdictKey(t)
	root := t.TempDir()
	shared := pose.ReadClosureItem{Kind: "file", Path: "/x", Digest: "d1"}
	cache := loadCloseoutVerdictCache(root, "ctx")
	cache.record("spec:a", pose.ReadClosure{Items: []pose.ReadClosureItem{shared, {Kind: "file", Path: "/a", Digest: "da"}}}, time.Now())
	cache.record("spec:b", pose.ReadClosure{Items: []pose.ReadClosureItem{shared}}, time.Now())
	cache.record("spec:c", pose.ReadClosure{Items: []pose.ReadClosureItem{{Kind: "file", Path: "/c", Digest: "dc"}}}, time.Now())
	cache.forget("spec:c")
	cache.save(root)
	loaded := loadCloseoutVerdictCache(root, "ctx")
	if len(loaded.Scopes) != 2 || len(loaded.Items) != 2 {
		t.Fatalf("scopes %d items %d", len(loaded.Scopes), len(loaded.Items))
	}
	if other := loadCloseoutVerdictCache(root, "another"); len(other.Scopes) != 0 {
		t.Fatal("a cache of another context was used")
	}
	// A well-formed record edited in the checkout is not authenticated, and
	// is a miss (batch review cache-authority).
	raw, _ := os.ReadFile(closeoutVerdictCachePath(root))
	if err := os.WriteFile(closeoutVerdictCachePath(root), []byte(strings.Replace(string(raw), `"spec:b"`, `"spec:forged"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if forged := loadCloseoutVerdictCache(root, "ctx"); len(forged.Scopes) != 0 {
		t.Fatal("an edited record was trusted")
	}
	// An empty context, from an unreadable input, neither reuses nor
	// publishes (batch review context-on-error).
	empty := loadCloseoutVerdictCache(root, "")
	empty.record("spec:z", pose.ReadClosure{Items: []pose.ReadClosureItem{shared}}, time.Now())
	empty.save(root)
	if after, _ := os.ReadFile(closeoutVerdictCachePath(root)); strings.Contains(string(after), "spec:z") {
		t.Fatal("a cache without a context was published")
	}
	if err := os.WriteFile(closeoutVerdictCachePath(root), []byte(`{"schema_version":1,"context":"ctx","items":[],"scopes":{"spec:a":{"items":[3]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if bad := loadCloseoutVerdictCache(root, "ctx"); len(bad.Scopes) != 0 {
		t.Fatal("a cache naming a missing item was used")
	}
}
