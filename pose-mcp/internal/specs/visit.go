package specs

import (
	"crypto/sha256"
	"fmt"
	"reflect"
)

// SpecIdentityConflictError prevents arbitrary first-file wins inside one owner.
type SpecIdentityConflictError struct{ Slug string }

func (e SpecIdentityConflictError) Error() string {
	return fmt.Sprintf("conflicting artifact identity: spec:%s", e.Slug)
}

// Visit checks catalogue identity before calling the visitor and audits
// both metadata and body digests after the last callback.
func (r ListedReader) Visit(list func() ([]Spec, error), visit func(Spec) error) ([]Spec, error) {
	// A prior store snapshot is unsuitable for a new capture of current inputs.
	specs, err := list()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(specs))
	bodyDigests := make(map[string][32]byte, len(specs))
	for _, listed := range specs {
		if seen[listed.Slug] {
			return nil, SpecIdentityConflictError{Slug: listed.Slug}
		}
		seen[listed.Slug] = true
	}
	for _, listed := range specs {
		full, err := r.Read(listed, nil)
		if err != nil {
			return nil, err
		}
		metadata := *full
		metadata.Body = ""
		if !reflect.DeepEqual(listed, metadata) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s", listed.Slug)
		}
		bodyDigests[listed.Slug] = sha256.Sum256([]byte(full.Body))
		if err := visit(*full); err != nil {
			return nil, err
		}
	}
	current, err := list()
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(specs, current) {
		return nil, fmt.Errorf("pose: spec catalogue changed during read")
	}
	for _, listed := range current {
		full, err := r.Read(listed, nil)
		if err != nil {
			return nil, err
		}
		if bodyDigests[listed.Slug] != sha256.Sum256([]byte(full.Body)) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s body", listed.Slug)
		}
		full.Body = ""
		if !reflect.DeepEqual(listed, *full) {
			return nil, fmt.Errorf("pose: spec catalogue changed during read: %s", listed.Slug)
		}
	}
	return specs, nil
}
