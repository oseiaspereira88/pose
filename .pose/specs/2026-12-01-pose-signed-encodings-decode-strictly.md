---
slug: pose-signed-encodings-decode-strictly
status: in-progress
created_at: 2026-12-01
completed_at:
depends_on:
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:signed-encodings-decode-strictly
---

# Spec: Signed encodings decode strictly

## 1. Intent

### Goal

Every base64 value the engine decodes (generation cursors, review and action
envelopes, run proofs, the legacy ledger, SSH signatures and keys, issuer
seeds and pins) has one spelling: the strict decoding refuses nonzero padding
bits.

### Business value

Harne8's matrix failed `TestHostileCursorsAreRefusedNotCoerced` ("altered
signature: accepted"): the test replaced the last two characters of a cursor's
signature with "AA", and the non-strict decoding read the same bytes whenever
only padding bits differed. No signature can be forged that way, but a signed
value then has several spellings, which makes any comparison of the encoded
form unreliable and the test flaky.

### Constraints

Values the engine writes are canonical; reading them does not change.

### Non-goals

Changing any encoding the engine writes.

## 2. Requirements

- R1: Every base64 decoding in the engine's non-test code is strict, and a test fails when a non-strict one is added.
- R2: A cursor whose signature is respelled through padding bits is refused as malformed, and the hostile-cursor test alters a signature in a way that always changes its bytes.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/generation_query.go
- modified: pose-mcp/internal/pose/generation_query_test.go
- modified: pose-mcp/internal/pose/sshsig.go
- modified: pose-mcp/internal/pose/issuer_key.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/legacy_ledger.go
- modified: pose-mcp/internal/pose/action_resolution.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/cli/issuer.go
- created: pose-mcp/internal/pose/strict_base64_test.go

### Delivery targets
- capability:signed-encodings-decode-strictly module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/generation_query.go

### API/contract changes
A base64 value with nonzero padding bits is refused where it was read as its canonical twin.

### Data/storage changes
None. A scan of 936 stored signatures, public keys and seeds in this repository and in Harne8 found every one canonical.

### Technical risks
A value written by another tool with nonzero padding bits is refused; ssh-keygen and the engine write canonical values.

## 4. Tasks
- [x] Decode strictly at every site; guard; deterministic cursor alteration and a respelled-signature case.

## 5. Decisions
- D1: The guard scans the source of `internal/pose`, `internal/cli` and `internal/mcpserver` for a base64 `DecodeString` without `Strict()`. Rationale: the defect is a call shape; a scan catches a new site that no fixture would.

## 6. Validation

### Strategy
The guard and the respelled-signature case fail with the non-strict decoding and pass with it strict; the hostile-cursor test runs 200 times without a failure.

### Requirement trace
- R1 [satisfied] test:TestEngineDecodesBase64Strictly
- R2 [satisfied] test:TestHostileCursorsAreRefusedNotCoerced

### Execution log
- 2026-12-01: with `generation_query.go` restored, the respelled signature is accepted and the guard names its three decodes; with the change both pass, and the hostile-cursor test passed 200 runs. 936 stored base64 values (signatures, public keys, seeds) in pose-dist and Harne8 are canonical.

## 7. Final Report

### Delivered scope
Every base64 decoding in the engine is strict, guarded by a source test; the hostile-cursor test no longer passes or fails by chance.

### Files and modules changed
`pose-mcp/internal/pose` (cursor, SSH signature, issuer key, review bundle, legacy ledger, action resolution, run provenance) and `pose-mcp/internal/cli/issuer.go`, with the guard and the cursor test.

### Validation executed
Focused tests before and after the change, 200 runs of the cursor test, the stored-value scan; the full matrix runs in the review round.

### Residual risks
None known.

### Follow-ups
