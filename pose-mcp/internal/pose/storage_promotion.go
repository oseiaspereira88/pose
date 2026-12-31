package pose

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// ProducerOutput binds a publication to its producer's exact bytes. The
// payload stays with its producer until publication returns successfully.
type ProducerOutput struct {
	Class    string `json:"class"`
	Owner    string `json:"owner"`
	Size     int64  `json:"bytes"`
	Digest   string `json:"digest"`
	Complete bool   `json:"complete"`
	Recovery string `json:"recovery"`
}

func ValidationOutput(data []byte, canonical bool) ProducerOutput {
	class, recovery := "diagnostic", "regenerate-export"
	if canonical {
		class, recovery = "proof", "retry-with-original-inputs"
	}
	return describeOutput(class, "validate", recovery, data)
}

// PromoteValidation uses the existing held-directory publisher. It already
// verifies identity and bytes after rename, syncs and restores on conflict.
// No successful proof descriptor is returned on an uncertain publication.
func (o ProducerOutput) PromoteValidation(files Files, dir *os.Root, target string, data []byte) (ProducerOutput, error) {
	if o != ValidationOutput(data, true) {
		return o, errors.New("validation payload or custody changed before publication")
	}
	if err := PublishThroughHeldDir(files, dir, target, data, 0644); err != nil {
		return o, err
	}
	if _, native := files.(heldDirPublisher); !native {
		got, err := readBoundedRegularIn(files, target, o.Size)
		if err != nil || sha256Prefixed(got) != o.Digest {
			return o, &PublishDurabilityError{Path: target, Err: ErrInstanceFileChanged}
		}
	}
	o.Complete = true
	return o, nil
}

type FindingsDisposition struct {
	Schema            int    `json:"schema_version"`
	Choice            string `json:"choice"`
	FindingsDigest    string `json:"findings_digest"`
	Destination       string `json:"destination,omitempty"`
	DestinationDigest string `json:"destination_digest,omitempty"`
	PreserveOriginal  bool   `json:"preserve_original"`
}

// PlanFindingsDisposition describes a proposed disposition only. A backlink
// or matching summary never discharges a claim on the original bytes.
func PlanFindingsDisposition(root, source, choice, destination string) (FindingsDisposition, error) {
	var zero FindingsDisposition
	invalid := errors.New("invalid disposition or unavailable project document")
	if choice != "keep" && choice != "triage" && choice != "consolidate" || (choice == "consolidate") != (destination != "") {
		return zero, invalid
	}
	var original os.FileInfo
	read := func(rel string, source bool) (string, error) {
		if path.Clean(rel) != rel || strings.ContainsAny(rel, "\\\x00\r\n") || !strings.HasSuffix(rel, ".md") {
			return "", invalid
		}
		if source {
			rest, ok := strings.CutPrefix(rel, InstanceRel(root, "investigations/"))
			parts := strings.Split(rest, "/")
			if !ok || len(parts) != 2 || ValidateSlug(parts[0]) != nil || !strings.HasSuffix(parts[1], "-findings.md") {
				return "", invalid
			}
		} else {
			allowed := false
			for _, family := range []string{"knowledge/", "reports/", "specs/", "rules/", "adr/"} {
				if strings.HasPrefix(rel, InstanceRel(root, family)) {
					allowed = true
					break
				}
			}
			if !allowed {
				return "", invalid
			}
		}
		d, err := OpenInstanceDir(root, path.Dir(rel), false)
		if err != nil {
			return "", invalid
		}
		defer d.Close()
		b, info, exists, err := ReadRegularIn(d, path.Base(rel), 8<<20)
		if err != nil || !exists || len(bytes.TrimSpace(b)) == 0 || !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return "", invalid
		}
		if source {
			original = info
		} else if os.SameFile(original, info) {
			return "", invalid
		}
		return sha256Prefixed(b), nil
	}
	plan := FindingsDisposition{Schema: 1, Choice: choice, Destination: destination, PreserveOriginal: true}
	var err error
	if plan.FindingsDigest, err = read(source, true); err != nil {
		return zero, err
	}
	if destination != "" {
		if plan.DestinationDigest, err = read(destination, false); err != nil {
			return zero, err
		}
	}
	for _, isSource := range []bool{true, false} {
		name, want := destination, plan.DestinationDigest
		if isSource {
			name, want = source, plan.FindingsDigest
		}
		if name != "" {
			if got, err := read(name, isSource); err != nil || got != want {
				return zero, fmt.Errorf("disposition inputs changed")
			}
		}
	}
	return plan, nil
}

// ExportDiagnostic keeps the user's explicit export path separate from
// delivery policy. Completing an export never upgrades it to proof.
func (o *ProducerOutput) ExportDiagnostic(root, target string, data []byte) error {
	if *o != ValidationOutput(data, false) {
		return errors.New("diagnostic payload or custody changed")
	}
	dir, err := resultDirectory(root, target)
	if err != nil {
		return err
	}
	defer dir.Close()
	err = replaceResult(dir, filepath.Base(target), data, 0644, PublishExpectation{})
	o.Complete = err == nil
	return err
}

// publishProof binds the producer's intended bytes before the durable
// publication. A successful write alone is insufficient for a later seal,
// receipt or manifest to refer to the result.
func publishProof(files Files, owner, target string, data []byte, expect PublishExpectation) (ProducerOutput, error) {
	return publishVerifiedOutput(files, "proof", owner, target, data, 0644, expect)
}

func publishPrivateProof(owner, target string, data []byte) error {
	_, err := publishVerifiedOutput(NativeFiles(), "proof", owner, target, data, 0600, PublishExpectation{Mode: ExpectAbsent})
	return err
}

func publishVerifiedOutput(files Files, class, owner, target string, data []byte, perm os.FileMode, expect PublishExpectation) (ProducerOutput, error) {
	output := describeOutput(class, owner, "inspect-before-retry", data)
	if class == "proof" {
		proof := &proofPublication{digest: output.Digest}
		if expect.proof != nil {
			proof.verify = expect.proof.verify
		}
		expect.proof = proof
		if err := expect.checkProof(data); err != nil {
			return output, err
		}
	}
	if err := files.Publish(target, data, perm, PublishAuthoritative, expect); err != nil {
		return output, err
	}
	got, err := readBoundedRegularIn(files, target, output.Size)
	if err != nil || int64(len(got)) != output.Size || sha256Prefixed(got) != output.Digest {
		return output, &PublishDurabilityError{Path: target, Err: ErrInstanceFileChanged}
	}
	if expect.proof != nil && expect.proof.installed != nil {
		info, err := os.Lstat(layoutPath(target))
		if err != nil || !os.SameFile(info, expect.proof.installed) {
			return output, &PublishDurabilityError{Path: target, Err: ErrInstanceFileChanged}
		}
	}
	output.Complete = true
	return output, nil
}
