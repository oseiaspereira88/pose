package pose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/delivery"
)

// DeliveryRepository gives internal/delivery root, read through files. Nil
// files run Git outside any read view.
func DeliveryRepository(files Files, root string) delivery.Repository {
	repo := delivery.Repository{Root: root}
	if files != nil {
		repo.Reads = operationReads{files: files, root: root}
	}
	host := FilesOrNative(files)
	policy := func() (ArtifactPolicy, error) { return LoadArtifactPolicyIn(host, root) }
	repo.Host = delivery.Host{
		Policy: policy,
		Catalogue: func() (delivery.Catalogue, error) {
			catalogue, _, err := ReadDeliveryCatalogue(host, root)
			return catalogue, err
		},
		RequireObjects: func(claims []ArtifactClaim) error {
			return RequireIndexNoLazyFetch(root, claims)
		},
		PartialClone: func() bool { return RepositoryIsPartialClone(root) },
		RecordedChangeSets: func() ([]ChangeSet, string) {
			return LoadRecordedChangeSetsIn(host, root)
		},
		PublishedIndex: func() ([]byte, error) {
			raw, err := ReadPublishedIndexFileIn(files, root, "delivery-integrity.json")
			if errors.Is(err, ErrIndexGenerationUnavailable) {
				err = &delivery.NotPublished{Err: err}
			}
			return raw, err
		},
		Material: func(in MaterialInputs, tree map[string]TreeEntry) string {
			return MaterialSetDigestIn(InstanceLayoutVersion(root), in, tree)
		},
		InstanceRel: func(path string) string { return InstanceRel(root, path) },
	}
	return repo
}

// ReadDeliveryCatalogue reads the specs once for their claims and for the
// callers that need the specs themselves.
func ReadDeliveryCatalogue(files Files, root string) (delivery.Catalogue, []Spec, error) {
	var catalogue delivery.Catalogue
	policy, err := LoadArtifactPolicyIn(files, root)
	if err != nil {
		return catalogue, nil, err
	}
	catalogue.Policy, catalogue.Claims = policy, []ArtifactClaim{}
	_, initialSpecsErr := files.Stat(InstancePath(root, "specs"))
	specs, err := Specs(Store{Root: root, FS: files}).Visit(func(full Spec) error {
		parsed, _, err := ParseArtifactClaims(full, policy)
		if err != nil {
			return err
		}
		catalogue.Claims = append(catalogue.Claims, parsed...)
		return nil
	})
	if err != nil {
		_, currentSpecsErr := files.Stat(InstancePath(root, "specs"))
		// Only an initially absent catalogue is an empty input. A disappearing
		// directory after callbacks is a failed capture, never partial success.
		if !errors.Is(initialSpecsErr, os.ErrNotExist) || !errors.Is(currentSpecsErr, os.ErrNotExist) || !errors.Is(err, os.ErrNotExist) || len(catalogue.Claims) != 0 {
			return catalogue, nil, err
		}
		specs = []Spec{}
	}
	for _, spec := range specs {
		catalogue.Specs = append(catalogue.Specs, delivery.SpecNode{Slug: spec.Slug, Status: spec.Status})
	}
	return catalogue, specs, nil
}

// operationReads runs the collection's reads through an operation's files and,
// when they carry one, its read view.
type operationReads struct {
	files Files
	root  string
}

func (r operationReads) Lstat(path string) (fs.FileInfo, error) { return r.files.Lstat(path) }

func (r operationReads) Output(kind delivery.ReadKind, limit int, args ...string) ([]byte, error) {
	return captureDeliveryGit(r.files, speculation(kind, delivery.BatchOutputReserve), r.root, limit, args...)
}

func (r operationReads) Stream(kind delivery.ReadKind, limit int, sink io.Writer, args ...string) error {
	ctx, cancel := context.WithTimeout(speculation(kind, delivery.BatchStreamReserve), 2*time.Minute)
	defer cancel()
	return withGitStderr(StreamGovernanceRawHistoryGitIn(r.files, ctx, r.root, "index.delivery-integrity", int64(limit), sink, args...))
}

// speculation marks a read that gives back its budget when it is cut (spec
// pose-index-batched-reads-keep-the-individual-allowance).
func speculation(kind delivery.ReadKind, reserve int64) context.Context {
	switch kind {
	case delivery.Ahead:
		return WithSpeculativeRead(context.Background())
	case delivery.Batch:
		return WithSpeculativeFallback(context.Background(), reserve)
	}
	return context.Background()
}

// withGitStderr keeps the bounded stderr an ExitError carries as the cause of a
// failed history read, in collection gaps as well as in the typed unknown
// error. The read is never retried outside the view, nor its partial stdout
// used.
func withGitStderr(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if detail := strings.TrimSpace(string(exit.Stderr)); detail != "" {
			return fmt.Errorf("%w: %s", err, detail)
		}
	}
	return err
}

// DeliveryGit reads raw object history through an operation's read view when
// files carries one.
func DeliveryGit(files Files, root string, limit int, args ...string) ([]byte, error) {
	return captureDeliveryGit(files, context.Background(), root, limit, args...)
}

func captureDeliveryGit(files Files, parent context.Context, root string, limit int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	out, err := CaptureGovernanceRawHistoryGitContextIn(files, ctx, root, "index.delivery-integrity", int64(limit), args...)
	return out, withGitStderr(err)
}

// DeclaredDeliveryGraph is the graph of what was collected, before its
// validation evidence. removals reads the history of later removals.
func DeclaredDeliveryGraph(files Files, root string, c delivery.Collection, removals delivery.Repository) DeliveryIntegrityGraph {
	archived := LoadArchivedFragmentsIn(files, root)
	removed := removals.Removals(c.Claims, c.ChangeSets, c.Tracked, c.Gaps)
	return delivery.BuildIntegrity(DeliveryGraphInput(c.Specs, c.Claims, c.ChangeSets, c.Tracked, c.Policy, archived, removed, LoadRelocationsIn(files, root)))
}

// DeliveryDigestStore is the local cache of patch digests of root's instance.
func DeliveryDigestStore(root string) *delivery.DigestStore {
	return &delivery.DigestStore{
		Path:   InstancePath(root, "cache/"+TrailerDigestCache),
		Ensure: func() (string, error) { return EnsureInstanceCache(root) },
		Read:   ReadRegularFileBounded,
	}
}
