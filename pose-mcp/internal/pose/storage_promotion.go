package pose

import (
	"errors"
	"os"
	"path/filepath"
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
