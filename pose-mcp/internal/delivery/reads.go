package delivery

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// Repository is where a delivery's facts are read: its root, the reads of the
// operation, and what the engine's other parts answer about it.
type Repository struct {
	Root string
	// Reads is the operation's read view. Nil runs Git itself.
	Reads Reads
	Host  Host
}

// ReadKind says what a read may cost the operation.
type ReadKind int

const (
	// Observed is an input of the operation.
	Observed ReadKind = iota
	// Ahead is a path list read before it is needed. One the shared budget
	// cannot hold gives back what it took and is no failure.
	Ahead
	// Batch is a read that smaller reads replace when it is cut. It leaves the
	// shared budget what those reads need.
	Batch
)

// Reads runs the bounded Git reads and file observations of an operation.
type Reads interface {
	Output(kind ReadKind, limit int, args ...string) ([]byte, error)
	// Stream writes the output to sink without keeping it.
	Stream(kind ReadKind, limit int, sink io.Writer, args ...string) error
	Lstat(path string) (fs.FileInfo, error)
}

// Host is what the rest of the engine answers about the repository.
type Host struct {
	// Policy is the artifact policy.
	Policy func() (ArtifactPolicy, error)
	// Catalogue is the policy, the specs and their artifact claims.
	Catalogue func() (Catalogue, error)
	// RequireObjects refuses a repository whose Git would fetch a missing
	// object of the claims from a promisor remote.
	RequireObjects func([]ArtifactClaim) error
	// PartialClone says that the clone may lack objects.
	PartialClone func() bool
	// RecordedChangeSets are those of the report history, and what of it
	// could not be read.
	RecordedChangeSets func() ([]ChangeSet, string)
	// PublishedIndex is the published delivery index. NotPublished is the error
	// of a repository where no index can be read.
	PublishedIndex func() ([]byte, error)
	// Material digests the entries a change set names.
	Material func(MaterialInputs, map[string]TreeEntry) string
	// InstanceRel is where the instance keeps a layout-1 path.
	InstanceRel func(string) string
	// Digests is the local cache of patch digests. Nil keeps none.
	Digests *DigestStore
	// NoReuse says that every patch must be read again.
	NoReuse func() bool
}

// Catalogue is the declared side of the delivery graph.
type Catalogue struct {
	Policy ArtifactPolicy
	Specs  []SpecNode
	Claims []ArtifactClaim
}

// NotPublished is the error of an index that has no readable publication.
type NotPublished struct{ Err error }

func (e *NotPublished) Error() string { return e.Err.Error() }
func (e *NotPublished) Unwrap() error { return e.Err }

// gitReadTimeout bounds one Git child; a variable, so its test need not wait.
var gitReadTimeout = 2 * time.Minute

// direct runs Git itself, outside any read view.
type direct struct{ root string }

func (r Repository) direct() direct { return direct{r.Root} }

func (r Repository) reads() Reads {
	if r.Reads != nil {
		return r.Reads
	}
	return r.direct()
}

func (r Repository) noReuse() bool { return r.Host.NoReuse != nil && r.Host.NoReuse() }

func (r Repository) output(limit int, args ...string) ([]byte, error) {
	return r.reads().Output(Observed, limit, args...)
}

// gitOutput and gitStream are the two bounded reads, as functions. The
// governance read view keeps a streamed read's digest, not its bytes, so
// patches go through a stream rather than through a capture, whose bytes count
// against the view's budget.
type (
	gitOutput func(limit int, args ...string) ([]byte, error)
	gitStream func(limit int, sink io.Writer, args ...string) error
)

// What a batch must leave of the shared budget, so the reads that replace it
// when it is cut still fit.
const (
	BatchOutputReserve = batchedReadMaxBytes
	BatchStreamReserve = trailerPatchStreamLimit
)

// batchOutput captures a batch as a speculative read: one cut by its own
// limit or by the shared budget gives back what it took and leaves its
// commits to the per-commit reads, which see the budget a sequential run
// would (spec pose-index-batched-reads-keep-the-individual-allowance R2, R3).
func (r Repository) batchOutput(limit int, args ...string) ([]byte, error) {
	return r.reads().Output(Batch, limit, args...)
}

func (r Repository) stream(limit int, sink io.Writer, args ...string) error {
	return r.reads().Stream(Observed, limit, sink, args...)
}

// streamBatch streams a batch that a per-commit read replaces, which gives
// back its budget when cut.
func (r Repository) streamBatch(limit int, sink io.Writer, args ...string) error {
	return r.reads().Stream(Batch, limit, sink, args...)
}

// history prepares Git on raw object history, so the change sets a later
// removal is judged on are the ones it judges (review round 3 of spec
// pose-delivery-later-removal, LR-R3-01).
func (d direct) history(ctx context.Context, args ...string) *exec.Cmd {
	return core.Native{}.Git(ctx, append([]string{"--no-replace-objects", "-C", d.root}, args...)...)
}

func (d direct) Lstat(path string) (fs.FileInfo, error) { return os.Lstat(path) }

// DirectOutput reads root's raw history without a read view.
func DirectOutput(root string, limit int, args ...string) ([]byte, error) {
	return direct{root}.Output(Observed, limit, args...)
}

func (d direct) Output(_ ReadKind, limit int, args ...string) ([]byte, error) {
	var stdout bytes.Buffer
	if err := d.run(args, &core.LimitedBuffer{Buf: &stdout, Limit: limit}, nil); err != nil {
		return nil, err
	}
	return stdout.Bytes(), nil
}

// Stream is bounded like Output and keeps nothing.
func (d direct) Stream(_ ReadKind, limit int, sink io.Writer, args ...string) error {
	through := &streamThrough{limit: limit, sink: sink}
	return d.run(args, through, func() error {
		if through.over {
			return core.ErrStreamReadLimit
		}
		return nil
	})
}

func (d direct) run(args []string, stdout io.Writer, refused func() error) error {
	ctx, cancel := context.WithTimeout(context.Background(), gitReadTimeout)
	defer cancel()
	cmd := d.history(ctx, args...)
	cmd.WaitDelay = 2 * time.Second
	var stderr bytes.Buffer
	cmd.Stdout = stdout
	cmd.Stderr = &core.LimitedBuffer{Buf: &stderr, Limit: 64 * 1024}
	err := core.SystemProcesses().Run(cmd)
	if err == nil {
		return nil
	}
	if refused != nil {
		if why := refused(); why != nil {
			return fmt.Errorf("git %s failed: %w", args[0], why)
		}
	}
	if ctx.Err() != nil {
		return fmt.Errorf("git %s failed: %w", args[0], ctx.Err())
	}
	return fmt.Errorf("git %s failed: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
}

// streamThrough counts the bytes against the limit, keeping none, and
// forwards them to sink.
type streamThrough struct {
	limit   int
	sink    io.Writer
	written int
	over    bool
}

func (w *streamThrough) Write(data []byte) (int, error) {
	if w.written+len(data) > w.limit {
		w.over = true
		return 0, fmt.Errorf("bounded Git output exceeded %d bytes", w.limit)
	}
	w.written += len(data)
	return w.sink.Write(data)
}

// nonEmptyLines are the lines of text that are not blank, trimmed.
func nonEmptyLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

var safeGitRevision = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/~^+-]{0,127}$`)

func validateGitRevision(value string) error {
	if !safeGitRevision.MatchString(value) || strings.Contains(value, "..") || strings.Contains(value, "@{") || strings.HasPrefix(value, "-") {
		return fmt.Errorf("unsafe Git revision %q", value)
	}
	return nil
}

// fullCommitID is a commit named by its full object id.
var fullCommitID = regexp.MustCompile(`^[0-9a-f]{40}$`)
