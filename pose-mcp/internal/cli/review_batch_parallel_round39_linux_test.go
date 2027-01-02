package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"github.com/harne8/pose-mcp/internal/testgit"
)

// Batch round 39, runs N142: an ended dispatch's record that cannot be
// removed is an error, not a reason to list the directory again for ever.
func TestAnEndedRecordThatStaysIsAnError(t *testing.T) {
	t.Parallel()
	testgit.SkipUnlessModesBind(t)
	root, dir := round38ChildrenDir(t)
	dead := round38Dead(t)
	raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1"})
	if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(dead)+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	done := make(chan error, 1)
	go func() {
		_, err := liveBatchChildren(root)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("N142: a record that could not be removed counted as removed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("N142: the listing repeats for ever over a record it cannot remove")
	}
}

// Batch round 39, runs N146: a child record that is a FIFO or too large is
// refused without blocking or reading it whole.
func TestAChildRecordIsReadBounded(t *testing.T) {
	t.Parallel()
	root, dir := round38ChildrenDir(t)
	fifo := filepath.Join(dir, "4242.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip("no FIFO here")
	}
	done := make(chan error, 1)
	go func() {
		_, err := liveBatchChildren(root)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("N146: a FIFO record was read")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("N146: a FIFO record blocked the listing")
	}
	os.Remove(fifo)
	dead := round38Dead(t)
	raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1"})
	raw = append(raw, bytes.Repeat([]byte(" "), posemodel.BatchChildRecordMaxBytes)...)
	os.WriteFile(filepath.Join(dir, strconv.Itoa(dead)+".json"), raw, 0o644)
	if _, err := liveBatchChildren(root); err == nil {
		t.Fatal("N146: an oversized record was read")
	}
}
