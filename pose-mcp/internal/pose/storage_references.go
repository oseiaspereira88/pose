package pose

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Only canonical, structured references are edges. Free text never starts
// a traversal. A claim can add protection, never release another claim.
const (
	storageMaxEdges   = 250000
	storageMaxRemote  = 256
	storageMaxDepth   = 64
	storageMaxReasons = 512
)

type StorageReason struct {
	Kind   string   `json:"kind"`
	Source string   `json:"source"`
	Count  int      `json:"count"`
	Chain  []string `json:"chain,omitempty"`
}

type storageClock struct {
	status, closed string
	logs           []time.Time
}
type storagePin struct{ kind, source string }
type storageReferences struct {
	cleanupInputs  string
	declared       bool
	project        string
	inventory      StorageReport
	digest, policy string
	scopes         map[string]*storageClock
	pins           map[string]map[storagePin]int
	links          map[string][]string
	losses         map[string]int
	remote         map[string]ArtifactResolution
	edges          int
}

func newStorageReferences(project string) *storageReferences {
	return &storageReferences{project: project, scopes: map[string]*storageClock{}, pins: map[string]map[storagePin]int{}, links: map[string][]string{}, losses: map[string]int{}, remote: map[string]ArtifactResolution{}}
}

func (g *storageReferences) pin(scope, kind, source string) {
	if g.pins[scope] == nil && scope != "" && len(g.pins) >= storageMaxEntries {
		g.loss("", "pin-limit")
		return
	}
	if g.pins[scope] == nil {
		g.pins[scope] = map[storagePin]int{}
	}
	g.pins[scope][storagePin{kind, source}]++
}
func (g *storageReferences) loss(scope, code string) {
	g.losses[code]++
	g.pin(scope, "coverage", code)
}

func (g *storageReferences) local(ref ArtifactRef) string {
	if ref.Project == g.project {
		ref.Project = ""
	}
	return ref.String()
}

func (g *storageReferences) link(from, target string) {
	if g.edges >= storageMaxEdges {
		g.loss("", "edge-limit")
		return
	}
	ref, err := ParseArtifactRef(target)
	if err != nil {
		g.loss(from, "invalid-reference")
		return
	}
	g.links[from] = append(g.links[from], g.local(ref))
	g.edges++
}

// Resolve only qualified identities reached from canonical sources. The
// resolver checks project authority before opening a remote project.
func (g *storageReferences) resolve(ctx context.Context, resolver ArtifactResolver) {
	resolver = resolver.WithSpecSnapshots()
	state := map[string]uint8{}
	var visit func(string, int)
	visit = func(id string, depth int) {
		if state[id] == 2 {
			return
		}
		if state[id] == 1 {
			g.loss(id, "reference-cycle")
			return
		}
		if depth > storageMaxDepth || ctx.Err() != nil {
			g.loss("", "traversal-limit")
			return
		}
		state[id] = 1
		defer func() { state[id] = 2 }()
		if strings.HasPrefix(id, "xref:") {
			if len(g.remote) >= storageMaxRemote || resolver.Roots == nil {
				g.loss("", "remote-limit")
				return
			}
			r := resolver.Resolve(g.project, id)
			g.remote[id] = r
			if !r.Resolved || r.Revision == "" || r.Digest == "" || r.Identity.String() != id {
				g.loss("", "remote-unavailable")
				return
			}
			if r.CanonicalIdentity != nil && r.CanonicalIdentity.String() != id {
				g.link(id, r.CanonicalIdentity.String())
			}
			for _, dep := range r.Dependencies {
				if dep.Project == "" {
					dep.Project = r.Identity.Project
				}
				g.link(id, dep.String())
			}
		} else if _, known := g.scopes[id]; !known && id != "" {
			g.loss(id, "missing-identity")
		}
		sort.Strings(g.links[id])
		g.links[id] = slices.Compact(g.links[id])
		for _, target := range g.links[id] {
			visit(target, depth+1)
		}
	}
	keys := make([]string, 0, len(g.links)+len(g.pins))
	for k := range g.links {
		keys = append(keys, k)
	}
	for k := range g.pins {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		visit(k, 0)
	}
}

// explain walks backwards once from the requested identity. Preserve all
// distinct causes, using a deterministic shortest witness for each root.
// No path, transcript, free-text follow-up or remote identity is published.
func (g *storageReferences) explain(scope string) ([]StorageReason, bool) {
	parents := map[string][]string{}
	for from, targets := range g.links {
		for _, to := range targets {
			parents[to] = append(parents[to], from)
		}
	}
	for id := range parents {
		sort.Strings(parents[id])
	}
	queue := []string{scope}
	next := map[string]string{scope: ""}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		for _, p := range parents[id] {
			if _, ok := next[p]; !ok {
				next[p] = id
				queue = append(queue, p)
			}
		}
	}
	if scope != "" {
		queue = append(queue, "")
	}
	out := []StorageReason{}
	for _, id := range queue {
		if len(g.pins[id]) == 0 {
			continue
		}
		var chain []string
		for cur := id; cur != ""; cur = next[cur] {
			if len(chain) >= storageMaxDepth+1 {
				return out, false
			}
			if _, ok := g.scopes[cur]; ok {
				chain = append(chain, cur)
			} else {
				chain = append(chain, "external-or-unresolved")
			}
		}
		var causes []StorageReason
		for pin, n := range g.pins[id] {
			causes = append(causes, StorageReason{pin.kind, pin.source, n, chain})
		}
		sort.Slice(causes, func(i, j int) bool {
			if causes[i].Kind != causes[j].Kind {
				return causes[i].Kind < causes[j].Kind
			}
			return causes[i].Source < causes[j].Source
		})
		for _, reason := range causes {
			if len(out) >= storageMaxReasons {
				return out, false
			}
			out = append(out, reason)
		}
	}
	return out, true
}

func storageDigest(value any) string {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(value); err != nil {
		return ""
	}
	return fmt.Sprintf("sha256:%x", h.Sum(nil))
}

// The digest describes one observation, never an authorization. Repeating
// the complete capture is required before trusting a previous preview.
func storageReferenceView(ctx context.Context, root string) (*storageReferences, error) {
	return captureStorageReferences(ctx, root, nil)
}

func captureStorageReferences(ctx context.Context, root string, restore *checkpointQuarantine) (*storageReferences, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resolver, project, err := EnvironmentArtifactResolver(root, "")
	if err != nil {
		return nil, fmt.Errorf("storage: conflicting or unavailable project binding")
	}
	g := newStorageReferences(project)
	src := newStorageSources(root, g)
	g.inventory, err = inventoryStorage(ctx, root, StorageOptions{}, src)
	if err != nil {
		return nil, err
	}
	for _, issue := range g.inventory.Issues {
		g.loss("", "inventory-"+issue.Code)
	}
	if g.inventory.Skipped != 0 || g.inventory.Unique == nil {
		g.loss("", "unverified-files")
	}
	src.finish()
	g.resolve(ctx, resolver)
	revision := storageHead(ctx, root)
	if g.inventory.Git == nil || revision == "" || revision != g.inventory.Git.Head.Commit {
		g.loss("", "revision-unavailable")
	}
	if ctx.Err() != nil {
		g.loss("", "deadline")
	}
	g.policy = storageDigest(src.policies)
	// Local locks and scratch usage vary on acquisition. Bind reviewed inputs, not private byte totals.
	g.cleanupInputs = storageDigest([]any{"storage-cleanup-inputs/v1", g.project, revision, g.inventory.Layout, g.policy, src.digests, g.remote, g.losses})
	g.digest = storageDigest([]any{"storage-references/v1", g.project, revision, g.inventory.Layout, g.policy, src.digests, g.remote, g.losses, g.inventory.Unique})
	if restore != nil {
		// Removing a checkpoint changes the reference census. Reconstruct
		// only that original entry and compare every other input exactly.
		name := restore.Plan.Selection
		if _, exists := src.digests[name]; exists {
			return nil, ErrInstanceFileChanged
		}
		src.digests[name] = sha256Prefixed(restore.Data)
		prior := storageDigest([]any{"storage-cleanup-inputs/v1", g.project, revision, g.inventory.Layout, g.policy, src.digests, g.remote, g.losses})
		if prior != restore.Plan.References {
			return nil, ErrInstanceFileChanged
		}
	}
	return g, nil
}

func (g *storageReferences) revalidate(ctx context.Context, root string) error {
	if len(g.losses) > 0 || g.digest == "" {
		return fmt.Errorf("storage: incomplete coverage")
	}
	current, err := storageReferenceView(ctx, root)
	if err != nil || current.digest != g.digest || len(current.losses) > 0 {
		return fmt.Errorf("storage: inputs changed, restart the preview")
	}
	return nil
}
