package core

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestCoreAuditBudget(t *testing.T) {
	t.Parallel()
	dirs, err := fs.ReadDir(fstest.MapFS{"file": {Data: []byte("x")}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	initial := AuditBudget{RecordsLeft: 2, MetadataLeft: DirectoryMetadataBytes(dirs) + 2, BytesLeft: 4}
	b := initial
	if b.Reserve(-1) || b.ReserveInput(-1) || b.ReserveInput(5) || b.Reserve(initial.MetadataLeft+1) || b != initial {
		t.Fatal(b)
	}
	if !b.Reserve(2) || !b.ReserveInput(4) || !b.ReserveDirectory(dirs) || b != (AuditBudget{}) {
		t.Fatal(b)
	}
	if b.Reserve(0) || b.ReserveInput(1) || b.ReserveDirectory(dirs) {
		t.Fatal(b)
	}
	b = initial
	b.MetadataLeft = 0
	if b.ReserveDirectory(dirs) || b.RecordsLeft != 2 {
		t.Fatal(b)
	}
}
