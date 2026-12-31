package cli

import (
	"errors"
	"os"

	"github.com/harne8/pose-mcp/internal/pose"
)

// A scratch handle owns one random 0600 file, never a directory or a
// successor at its path. A completed diagnostic has its own final name.
type resultScratch struct {
	closed   bool
	file     *os.File
	identity os.FileInfo
	output   pose.ProducerOutput
}

func newResultScratch(dir, pattern, owner string) (*resultScratch, error) {
	s := &resultScratch{output: pose.ProducerOutput{Class: "ephemeral", Owner: owner, Recovery: "rerun-command"}}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	s.file = f
	s.identity, err = f.Stat()
	if err != nil || !pose.ExclusiveResidueFile(f) {
		return nil, errors.Join(err, os.ErrPermission, f.Close())
	}
	return s, nil
}

func (s *resultScratch) current() bool {
	info, err := os.Lstat(s.file.Name())
	return err == nil && info.Mode().IsRegular() && os.SameFile(info, s.identity)
}

func (s *resultScratch) remove() error {
	if !s.current() {
		return pose.ErrInstanceFileChanged
	}
	return os.Remove(s.file.Name())
}

func (s *resultScratch) finish(writeErr error) error {
	if s.closed {
		return os.ErrClosed
	}
	s.closed = true
	info, err := s.file.Stat()
	if err == nil {
		s.output.Size = info.Size()
	}
	if !pose.ExclusiveResidueFile(s.file) || !s.current() {
		err = errors.Join(err, pose.ErrInstanceFileChanged)
	}
	err = errors.Join(writeErr, err, s.file.Close())
	s.output.Complete = err == nil
	return err
}
