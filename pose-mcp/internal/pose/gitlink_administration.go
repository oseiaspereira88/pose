package pose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Keep the smaller, separate control limits. In addition, bind the entire
// private administration, including refs, indexes and packed objects. This
// walk never invokes Git on an adapter's output.
func (s *reviewGitlinkSetup) administration(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitlinkControlMaxDuration)
	defer cancel()
	result := map[string]string{}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(s.metadata)
	if os.IsNotExist(err) && s.metadataOwned == nil {
		return result, nil
	}
	if err != nil || !info.IsDir() || s.metadataOwned == nil || !os.SameFile(info, s.metadataOwned) {
		return nil, fmt.Errorf("private gitlink metadata identity changed")
	}
	root, err := os.OpenRoot(s.metadata)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	remaining := s.metadataEntries
	bytesLeft := gitSnapshotBudget(s.metadataBytes + s.committedBytes)
	buf := make([]byte, 64<<10)
	var walk func(string, int) error
	walk = func(dir string, depth int) error {
		if depth > reviewCleanupMaxDepth {
			return fmt.Errorf("private gitlink administration exceeds cleanup depth")
		}
		d, err := root.Open(dir)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, err := d.ReadDir(128)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if err := ctx.Err(); err != nil {
					return err
				}
				remaining--
				if remaining < 0 {
					return fmt.Errorf("private gitlink administration exceeds admitted entry count")
				}
				rel := filepath.Join(dir, entry.Name())
				st, err := root.Lstat(rel)
				if err != nil {
					return err
				}
				if st.IsDir() {
					result[rel] = st.Mode().String()
					if err := walk(rel, depth+1); err != nil {
						return err
					}
					continue
				}
				if !st.Mode().IsRegular() || st.Size() > bytesLeft {
					return fmt.Errorf("unbounded or nonregular private gitlink file %q", rel)
				}
				f, err := root.Open(rel)
				if err != nil {
					return err
				}
				h := sha256.New()
				n, readErr := io.CopyBuffer(h, io.LimitReader(contextStoreReader{ctx, f}, bytesLeft+1), buf)
				closeErr := f.Close()
				if readErr != nil {
					return readErr
				}
				if closeErr != nil {
					return closeErr
				}
				if n != st.Size() || n > bytesLeft {
					return fmt.Errorf("private gitlink file %q changed during inventory", rel)
				}
				bytesLeft -= n
				result[rel] = st.Mode().String() + ":" + hex.EncodeToString(h.Sum(nil))
			}
		}
	}
	if err := walk(".", 0); err != nil {
		return nil, err
	}
	if _, err := gitlinkStoreControlsContext(ctx, s.metadata); err != nil {
		return nil, err
	}
	return result, ctx.Err()
}

type contextStoreReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextStoreReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
