package delegation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type ReviewRunProofClaim struct {
	SchemaVersion    int    `json:"schema_version"`
	Project          string `json:"project"`
	Audience         string `json:"audience"`
	RunID            string `json:"run_id"`
	RecordDigest     string `json:"record_digest"`
	BundleDigest     string `json:"bundle_digest"`
	Scope            string `json:"scope"`
	Kind             string `json:"kind"`
	AttemptID        string `json:"attempt_id"`
	Resumes          string `json:"resumes,omitempty"`
	TranscriptDigest string `json:"transcript_digest"`
	OutputDigest     string `json:"output_digest"`
	ProvenanceDigest string `json:"provenance_digest"`
	IssuedAt         string `json:"issued_at"`
	ExpiresAt        string `json:"expires_at,omitempty"`
}
type ReviewRunProof struct {
	SchemaVersion int                 `json:"schema_version"`
	ProofID       string              `json:"proof_id,omitempty"`
	Issuer        string              `json:"issuer"`
	Algorithm     string              `json:"algorithm"`
	PublicKey     string              `json:"public_key"`
	Signature     string              `json:"signature,omitempty"`
	Claim         ReviewRunProofClaim `json:"claim"`
}

func SigningBytes(proof ReviewRunProof) []byte {
	proof.ProofID, proof.Signature = "", ""
	raw, _ := json.Marshal(proof)
	return raw
}
func ProofIdentity(proof ReviewRunProof) string {
	proof.ProofID = ""
	raw, _ := json.Marshal(proof)
	sum := sha256.Sum256(raw)
	return "rrp-" + hex.EncodeToString(sum[:])
}
