package delivery

import (
	"path"
	"strings"
)

// Relocation is one record of the journal, with its paths already in the
// vocabulary of the claims.
type Relocation struct {
	From, To, Digest string
	// Directory is a whole directory moved at once. Keyed moves no one path:
	// each record of the ledger From went where its id puts it.
	Directory, Keyed bool
	// Untrusted is a record the graph does not resolve through, and Why says so
	// when the content of its destination is the reason. It still counts when
	// two records move one source to two places (batch round 30, J12Conflict).
	Untrusted bool
	Why       string
}

// RelocationReader checks where a chain of moves ends. Verify compares the
// worktree file with the digest its first file move carried. Committed reads
// the file in the commit the records are pinned to: its digest when HEAD holds
// it as a regular blob (batch round 33, N1501). Keyed finds a record of a keyed
// ledger. A nil function checks nothing.
type RelocationReader struct {
	Verify    func(path, digest string) bool
	Committed func(path string) (string, bool)
	Keyed     func(path string) (string, bool)
}

// Relocations is the journal read once for a graph: each source's
// destination and the digest its move carried, the sources moved to two
// places, and the directory moves (batch round 28, GraphRepeatedScan).
type Relocations struct {
	bySource  map[string]string
	digest    map[string]string
	ambiguous map[string]bool
	dirs      []Relocation
	// blocked are sources whose own file record is not resolved through:
	// a directory move containing them never stands in for it (batch
	// round 31, J13Fallback).
	blocked map[string]bool
	read    RelocationReader
	// destinationProblem says, for a source whose own move is not resolved
	// through because of its destination's content, where it went and why
	// (batch round 31, J13Reason).
	destinationProblem map[string]string
	// keyed are the ledger directories whose records the keyed migration
	// moved, each by its id into its bundle's directory; RelocationReader.Keyed
	// is that rule (spec pose-evidence-ledgers-keyed-by-scope R5).
	keyed map[string]bool
}

// NewRelocations reads the journal for a graph.
func NewRelocations(moves []Relocation, read RelocationReader) Relocations {
	idx := Relocations{read: read, bySource: map[string]string{}, digest: map[string]string{}, ambiguous: map[string]bool{}, blocked: map[string]bool{}, destinationProblem: map[string]string{}, keyed: map[string]bool{}}
	every := map[string]string{}
	for _, m := range moves {
		if m.Keyed {
			idx.keyed[m.From] = true
			continue
		}
		if have, seen := every[m.From]; seen && have != m.To {
			idx.ambiguous[m.From] = true
		}
		every[m.From] = m.To
		if m.Untrusted {
			if !m.Directory {
				idx.blocked[m.From] = true
				if m.Why != "" {
					idx.destinationProblem[m.From] = "the relocation journal moved it to " + m.To + ", which " + m.Why
				}
			}
			continue
		}
		if m.Directory {
			idx.dirs = append(idx.dirs, Relocation{From: strings.TrimSuffix(m.From, "/"), To: strings.TrimSuffix(m.To, "/")})
		} else {
			idx.digest[m.From] = m.Digest
		}
		idx.bySource[m.From] = m.To
	}
	return idx
}

// next is where the journal moved path: its own entry, or the entry of the
// nearest directory move that contains it.
func (idx Relocations) next(name string) (string, bool) {
	if idx.ambiguous[name] || idx.blocked[name] {
		return "", false
	}
	if to, ok := idx.bySource[name]; ok {
		return to, true
	}
	if idx.read.Keyed != nil {
		dir := path.Dir(name)
		if idx.keyed[dir] || idx.keyed[path.Dir(dir)] {
			return idx.read.Keyed(name)
		}
	}
	best := Relocation{}
	for _, d := range idx.dirs {
		if strings.HasPrefix(name, d.From+"/") && len(d.From) > len(best.From) {
			best = d
		}
	}
	if best.From == "" || idx.ambiguous[best.From] {
		return "", false
	}
	return best.To + strings.TrimPrefix(name, best.From), true
}

// Destination follows path's chain in the journal to a tracked
// destination. A source the journal moves to two places, a chain longer
// than the journal, or a file hop that carried other bytes than the first
// file move of the chain resolves nothing (batch round 30, J12Chain).
func (idx Relocations) Destination(path string, tracked func(string) bool) (string, bool) {
	limit := len(idx.bySource) + len(idx.dirs)
	carried := ""
	for hops := 0; hops <= limit; hops++ {
		if d, ok := idx.digest[path]; ok {
			if carried == "" {
				carried = d
			} else if d != carried {
				return "", false
			}
		}
		to, ok := idx.next(path)
		if !ok {
			return "", false
		}
		if tracked(to) {
			// The tracked destination must be in the worktree, a regular
			// file with the bytes the chain's first file move carried: an
			// index name over a deleted file, or a directory hop to other
			// bytes, is no destination (batch round 31, J13Inherited and
			// J13Snapshot).
			if carried != "" && idx.read.Verify != nil && !idx.read.Verify(to, carried) {
				return "", false
			}
			// The stopping file itself is read in the pinned commit, with or
			// without a digest carried: a file only staged at the end of a
			// directory move, or an intermediate staged name, is no
			// destination (batch round 33, N1501).
			if idx.read.Committed != nil {
				got, ok := idx.read.Committed(to)
				if !ok || (carried != "" && got != carried) {
					return "", false
				}
			}
			return to, true
		}
		path = to
	}
	return "", false
}
