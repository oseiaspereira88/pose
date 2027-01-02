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

func TestSupervisorLogSharedFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(delegateHandback, filepath.Join(dir, "one.handback"))
	path := filepath.Join(dir, "one.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	log := ownedSupervisorLog(f, f)
	if log == nil {
		t.Fatal("private owner not recognized")
	}
	buffered := ownedSupervisorLog(f, f)
	if buffered == nil {
		t.Fatal("private stream unavailable")
	}
	buffered.prefix = 0
	if _, err := buffered.Write([]byte("pending")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if ownedSupervisorLog(f, f) != nil {
		t.Fatal("shared log treated as exclusive")
	}
	if n, err := log.Write([]byte("new")); n != 0 || err != os.ErrPermission {
		t.Fatal("wrote prefix after link", n, err)
	}
	buffered.finish()
	if st, err := f.Stat(); err != nil || st.Size() != 0 {
		t.Fatal("flushed into shared log", err)
	}
}

func TestSupervisorLogReplacedWhileBuffered(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		dir := t.TempDir()
		name := filepath.Join(dir, "one.log")
		t.Setenv(delegateHandback, filepath.Join(dir, "one.handback"))
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		log := ownedSupervisorLog(f, f)
		if log == nil {
			t.Fatal("missing owner")
		}
		if buffered {
			log.prefix = 0
			if _, err := log.Write([]byte("private diagnostic")); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Rename(name, name+".old"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("another run"), 0600); err != nil {
			t.Fatal(err)
		}
		if !buffered {
			if n, err := log.Write([]byte("prefix")); n != 0 || err != os.ErrPermission {
				t.Errorf("wrote to displaced log: %d %v", n, err)
			}
		}
		log.finish()
		if st, err := f.Stat(); err != nil || st.Size() != 0 {
			t.Fatal("changed displaced file", err)
		}
		if data, err := os.ReadFile(name); err != nil || string(data) != "another run" {
			t.Fatal(string(data), err)
		}
	}
}

func TestSupervisorLogExactLimit(t *testing.T) {
	for _, size := range []int{supervisorLogLimit - 1, supervisorLogLimit, supervisorLogLimit + 1} {
		dir := t.TempDir()
		t.Setenv(delegateHandback, filepath.Join(dir, "one.handback"))
		name := filepath.Join(dir, "one.log")
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		l := ownedSupervisorLog(f, f)
		data := bytes.Repeat([]byte("abCDE123"), size/8+1)[:size]
		for start := 0; start < size; start += 7919 {
			if _, err := l.Write(data[start:min(start+7919, size)]); err != nil {
				t.Fatal(err)
			}
		}
		l.finish()
		got, err := os.ReadFile(name)
		want := data
		if size > supervisorLogLimit {
			want = append(append(bytes.Clone(data[:supervisorLogLimit/2]), supervisorGap...), data[size-supervisorLogLimit/2+len(supervisorGap):]...)
		}
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("size %d inconsistent rotation %d %v", size, len(got), err)
		}
	}
}

func TestSupervisorLogNoUnsafeFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(delegateHandback, filepath.Join(dir, "one.handback"))
	name := filepath.Join(dir, "one.log")
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := os.Link(name, name+".other"); err != nil {
		t.Fatal(err)
	}
	processInvocation().cmdDelegate(dir, []string{"unknown-private-command"}, f, f)
	if st, err := f.Stat(); err != nil || st.Size() != 0 {
		t.Fatal("wrote unowned log", st, err)
	}
}
