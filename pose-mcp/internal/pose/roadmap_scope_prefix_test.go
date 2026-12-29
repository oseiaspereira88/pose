package pose

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestBundleScopePrefixKeepsAmbiguityAndTruncation(t *testing.T) {
	for _, raw := range []string{`{"payload":{"scope":{"ref":"a"}}}`, `{"payload":{"scope":{"ref":"b","ref":"a"}}}`, `{"payload":{"scope":{"ref":"a"}`, `{"payload":[]}`, `{}`} {
		data := []byte(raw)
		value, found, ambiguous := sniffJSONString(data, "payload", "scope", "ref")
		for i := 0; i < 2; i++ {
			v, f, a := readBundleScopePrefix(data)
			if v != value || f != found || a != ambiguous {
				t.Fatal(raw, v, f, a)
			}
		}
	}
}

func TestLatestBundleScopesShareOnlyAuditedReads(t *testing.T) {
	store := newIndexStore(t)
	dir := reviewBundlesDir(store.Root)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(id, ref, at string) {
		t.Helper()
		data := `{"sealed_at":"` + at + `","payload":{"scope":{"ref":"` + ref + `"}}}`
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a", "spec:x", "2026-01-01T00:00:00Z")
	write("b", "spec:x", "2026-01-01T00:00:00Z")
	write("c", "spec:y", "invalid")
	counts := countLedgerComputations(t)
	base, view := store.beginGovernanceReadView()
	for _, producer := range []string{"closeout", "review"} {
		query := base.withGovernanceReadView(view, producer)
		for range 2 {
			got, err := reviewHistoryReaderFor(query).latestBundlesOf([]string{"spec:x"})
			if err != nil || !reflect.DeepEqual(got["spec:x"], []string{"a", "b"}) {
				t.Fatalf("%v %v", got, err)
			}
		}
		if _, err := reviewHistoryReaderFor(query).latestBundlesOf([]string{"spec:y"}); err == nil {
			t.Fatal("invalid seal accepted")
		}
	}
	if n := counts()["bundle-scope"]; n != 6 {
		t.Fatalf("computed %d prefixes", n)
	}
	write("a", "spec:z", "2026-01-01T00:00:00Z")
	if len(view.audit().ChangedPaths) == 0 {
		t.Fatal("audit missed a scope change")
	}
}
