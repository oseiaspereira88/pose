package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSupervisorLogRotation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(delegateHandback, filepath.Join(dir, "one.handback"))
	path := filepath.Join(dir, "one.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if ownedSupervisorLog(f, os.Stderr) != nil {
		t.Fatal("foreign stream")
	}
	log := ownedSupervisorLog(f, f)
	if log == nil {
		t.Fatal("owner not recognized")
	}
	prefix := bytes.Repeat([]byte("a"), supervisorLogLimit/2)
	_, _ = log.Write(prefix)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { _, _ = log.Write(bytes.Repeat([]byte("b"), supervisorLogLimit)) })
	}
	group.Wait()
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, prefix) {
		t.Fatal("active prefix changed", err)
	}
	_, _ = io.WriteString(log, "end")
	log.finish()
	log.finish()
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) != supervisorLogLimit || !bytes.HasPrefix(raw, prefix) || !bytes.Contains(raw, []byte(supervisorGap)) || !bytes.HasSuffix(raw, []byte("bbbend")) {
		t.Fatal("wrong rotation", len(raw), err)
	}
	if ownedSupervisorLog(f, f) != nil {
		t.Fatal("reopened a previous run")
	}
	if _, err := log.Write(prefix); err != io.ErrClosedPipe {
		t.Fatal(err)
	}
}
