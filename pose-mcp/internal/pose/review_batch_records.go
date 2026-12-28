package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// BatchChildRecordMaxBytes bounds a batch child record, both when it is
// written and when it is read: a record its writer published is always
// one its reader accepts (batch round 40, runs N153).
const BatchChildRecordMaxBytes = 1 << 20

// batchRecordsLock is the lock beside a batch children directory, outside
// its listing, that orders every publication, retirement and removal of a record: a record
// is removed only while it still names the life that was judged, and an
// earlier life is retired only together with the publication that
// replaces it (batch round 40, runs N151 and N152).
func batchRecordsLock(dir string) string {
	return filepath.Join(filepath.Dir(dir), filepath.Base(dir)+".lock")
}

// batchRecordsLockWait bounds the wait for another holder: every holder
// keeps it only for a few file operations.
var batchRecordsLockWait = 30 * time.Second

// LockBatchRecords takes dir's record lock. Where the platform has no file
// lock, the records go unordered, as before.
func LockBatchRecords(dir string) (func(), error) {
	// The records directory is the batch's: a missing one is never made
	// here, so a dispatch whose batch is gone is refused (batch round 32,
	// runs N1).
	if info, err := os.Lstat(dir); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	deadline := engineEffects().Now().Add(batchRecordsLockWait)
	for {
		release, err := LockExclusive(batchRecordsLock(dir))
		switch {
		case err == nil:
			return release, nil
		case errors.Is(err, errFileLockUnsupported):
			return func() {}, nil
		case !lockContended(err) || engineEffects().Now().After(deadline):
			return nil, fmt.Errorf("the batch children records in %s cannot be locked: %w", dir, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// ReadBatchRecord reads a batch child record: a regular file, bounded,
// opened without waiting on a FIFO, so a record put there by anyone never
// blocks its reader or exhausts its memory (batch round 39, runs N146;
// batch round 40, runs N158). A record gone meanwhile reads as not
// existing.
func ReadBatchRecord(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return ReadRegularFileBounded(path, info, BatchChildRecordMaxBytes)
}

// batchRecordStart reads the start of the life path's record names; ok is
// false when there is no record, err when one cannot be read.
func batchRecordStart(path string) (start string, ok bool, err error) {
	raw, err := ReadBatchRecord(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", true, err
	}
	var rec batchHoldRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return "", true, err
	}
	return rec.Start, true, nil
}

// PublishBatchRecord writes raw as pid's record in dir, under the record
// lock. A record already there is replaced only when it names the same
// life, start: another life's record, or one that cannot be read, stands,
// and the publication is refused (batch round 40, runs N151).
func PublishBatchRecord(dir string, pid int, start string, raw []byte) error {
	if len(raw) > BatchChildRecordMaxBytes {
		return fmt.Errorf("the record of %d exceeds %d bytes", pid, BatchChildRecordMaxBytes)
	}
	unlock, err := LockBatchRecords(dir)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	earlier, exists, err := batchRecordStart(path)
	if err != nil {
		return fmt.Errorf("the record %s cannot be read: %w; check that process and remove the record", path, err)
	}
	if exists && (start == "" || earlier != start) {
		return fmt.Errorf("the record %s of another life of pid %d stands; check that process and remove the record", path, pid)
	}
	return WriteFileAtomic(path, raw, 0o644)
}

// RemoveBatchRecordOf removes pid's record in dir, under the record lock,
// only while it still names the life that started at start, and with it,
// when cleaned is set, that life's cleanup confirmation: a record or
// confirmation a later life published meanwhile stays (batch round 40,
// runs N152). No record is no error.
func RemoveBatchRecordOf(dir string, pid int, start string, cleaned bool) error {
	unlock, err := LockBatchRecords(dir)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(dir, strconv.Itoa(pid)+".json")
	recorded, exists, err := batchRecordStart(path)
	if err != nil {
		return fmt.Errorf("the record %s cannot be read: %w", path, err)
	}
	if exists && recorded == start {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if cleaned && BatchShimCleanedFor(dir, pid, start) {
		if err := os.Remove(filepath.Join(dir, BatchShimCleanedName(pid))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
