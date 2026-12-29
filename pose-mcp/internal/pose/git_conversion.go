package pose

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// A private Git directory excludes the source's config and info/attributes.
// Its only input from the source is the object database. No writing command
// targets that database. The real worktree index is never used for attributes.
type conversionTree struct{ dir, objects string }

func conversionCommand(ctx context.Context, args ...string) *exec.Cmd {
	cmd := gitCommandContext(ctx, append([]string{"-c", "core.autocrlf=false", "-c", "core.eol=native", "-c", "core.safecrlf=false", "-c", "core.attributesFile=" + os.DevNull, "-c", "core.hooksPath=" + os.DevNull}, args...)...)
	clean := cmd.Env[:0]
	for _, kv := range cmd.Env {
		if !strings.HasPrefix(kv, "GIT_") {
			clean = append(clean, kv)
		}
	}
	cmd.Env = append(clean, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_ATTR_NOSYSTEM=1", "GIT_NO_LAZY_FETCH=1", "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+os.DevNull, "GIT_OPTIONAL_LOCKS=0")
	return cmd
}
func (t conversionTree) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := conversionCommand(ctx, append([]string{"-C", t.dir}, args...)...)
	cmd.Env = append(cmd.Env, "GIT_OBJECT_DIRECTORY="+t.objects)
	return cmd
}
func (t conversionTree) close() { os.RemoveAll(t.dir) }
func newConversionTree(ctx context.Context, root string) (conversionTree, error) {
	var t conversionTree
	raw, err := snapshotGitContext(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", "objects", "--show-object-format")
	if err != nil {
		return t, err
	}
	objects, format, ok := strings.Cut(strings.TrimSuffix(string(raw), "\n"), "\n")
	if !ok || !filepath.IsAbs(objects) || (format != "sha1" && format != "sha256") {
		return t, fmt.Errorf("invalid Git object source")
	}
	t.objects = objects
	t.dir, err = os.MkdirTemp("", "pose-conversion-")
	if err != nil {
		return t, err
	}
	if err := engineEffects().Run(conversionCommand(ctx, "-C", t.dir, "init", "-q", "--template=", "--object-format="+format)); err != nil {
		t.close()
		return conversionTree{}, err
	}
	return t, nil
}
func (t conversionTree) loadAttributes(ctx context.Context, commit string, listing []byte) error {
	if err := engineEffects().Run(t.command(ctx, "read-tree", commit)); err != nil {
		return err
	}
	var paths bytes.Buffer
	for _, record := range bytes.Split(listing, []byte{0}) {
		meta, name, ok := bytes.Cut(record, []byte("\t"))
		if ok && filepath.Base(string(name)) == ".gitattributes" && bytes.HasPrefix(meta, []byte("100")) {
			paths.Write(name)
			paths.WriteByte(0)
		}
	}
	if paths.Len() == 0 {
		return nil
	}
	cmd := t.command(ctx, "checkout-index", "-z", "--stdin")
	cmd.Stdin = &paths
	return engineEffects().Run(cmd)
}

// The linked worktree was just registered with --no-checkout. Populate its
// files from an empty private index and install its actual index separately.
func checkoutReviewTree(ctx context.Context, root, commit string) error {
	t, err := newConversionTree(ctx, root)
	if err != nil {
		return err
	}
	defer t.close()
	if err := engineEffects().Run(t.command(ctx, "--work-tree="+root, "read-tree", "-m", "-u", commit)); err != nil {
		return fmt.Errorf("materialize review tree: %w", err)
	}
	return engineEffects().Run(conversionCommand(ctx, "-C", root, "read-tree", commit))
}
