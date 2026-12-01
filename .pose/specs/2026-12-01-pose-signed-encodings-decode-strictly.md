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
seeds and pins) has one spelling: `DecodeCanonicalBase64` decodes strictly and
accepts only the text the encoding writes for the decoded bytes, refusing
nonzero padding bits and the CR and LF Go's decoders skip.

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

- R1: Every base64 decoding in the engine's production code goes through `DecodeCanonicalBase64`, and a test fails when any production package of the module selects a decoding method of `base64.Encoding` (called, stored or named) or uses `base64.NewDecoder` outside the helper's pinned file.
- R2: A cursor whose payload or signature is respelled (padding bits, line breaks) is refused as malformed, and the hostile-cursor test alters a signature in a way that always changes its bytes. An SSH signature's armor folding stays accepted: its body is joined before the canonical decoding.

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
- created: pose-mcp/internal/pose/canonical_base64.go

### Delivery targets
- capability:signed-encodings-decode-strictly module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/generation_query.go

### Accepted limits
- L1: The guard sees what the type checker sees: a decoder reached through reflection or `unsafe`, or in code outside the module's production packages (tests, other modules), is not reported. Accepted because the engine's production code uses neither for decoding, and the runtime guarantee is the helper's re-encoding comparison, which no form bypasses.

### API/contract changes
A base64 value that is not its encoding's own spelling of its bytes (nonzero padding bits, a CR or LF inside an unarmored field) is refused where it was read as its canonical twin. An armored SSH signature keeps its line folding: its body is joined before the canonical decoding.

### Data/storage changes
None. A scan of 936 stored signatures, public keys and seeds in this repository and in Harne8 found every one canonical.

### Technical risks
A value written by another tool with nonzero padding bits, or wrapped over lines outside an SSH armor, is refused; ssh-keygen and the engine write canonical values.

## 4. Tasks
- [x] Decode strictly at every site; guard; deterministic cursor alteration and a respelled-signature case.

## 5. Decisions
- D1: The guard type-checks every production package of the module for each operating system the engine ships for (linux, darwin, windows; listed by `go list`, imported through the source importer; a type error fails the guard) and reports any selection of `Decode`, `DecodeString` or `AppendDecode` of encoding/base64's `Encoding`, any such method of an interface that `*base64.Encoding` implements, and any use of `base64.NewDecoder`, outside the helper's physical file (a `//line` directive does not move a position into it). Rationale: nine review rounds found spellings a syntactic scan missed (aliases, several aliases, line breaks, variables, parameters, other files, conversions, method expressions and values); types make the spelling irrelevant. The check takes about 32 s.
- D3: The helper file is pinned: the whole file printed without comments (package clause, import paths and names, and `DecodeCanonicalBase64`) must equal the reviewed text, and any change fails the guard until reviewed with it. Rationale: the type check exempts the helper's file; pinning makes that exemption cover exactly the reviewed decode.
- D2: Canonical means the encoding's own output for the decoded bytes. Rationale: `Strict()` refuses nonzero padding bits but still skips CR and LF (review round 1).

## 6. Validation

### Strategy
The guard and the respelled-signature case fail with the non-strict decoding and pass with it strict; the hostile-cursor test runs 200 times without a failure.

### Requirement trace
- R1 [satisfied] test:TestEngineDecodesBase64Canonically, test:TestCanonicalBase64GuardFindsEveryForm, test:TestCanonicalHelperFileIsPinned, test:TestCanonicalBase64GuardIgnoresLineDirectives
- R2 [satisfied] test:TestHostileCursorsAreRefusedNotCoerced, test:TestDecodeCanonicalBase64RefusesRespellings

### Execution log
- 2026-12-01: with `generation_query.go` restored, the respelled signature is accepted and the guard names its three decodes; with the change both pass, and the hostile-cursor test passed 200 runs. 936 stored base64 values (signatures, public keys, seeds) in pose-dist and Harne8 are canonical.

- 2026-12-01: review round 1 (Codex gpt-6.2-sol) requested changes: the line-based guard missed aliases, line breaks and indirection, and `Strict()` still skipped CR and LF. `DecodeCanonicalBase64` re-encodes and compares; every site uses it; the guard parses the module's production files and is tested against eight non-canonical forms and four allowed ones. With the helper reduced to `Strict()`, the two line-break cursor cases are accepted and the guard reports the reduced decode. The issuer pin error no longer echoes the submitted key. Reporting a malformed issuer key before the trust check is a follow-up.

- 2026-12-01: review round 2 (Codex gpt-6.2-sol) requested changes: the guard missed a dot import, trusted any function named like the helper and exempted every file of its name. D3 closes each; with the round 2 rules the dot-import and impostor cases are not reported, with D3 they are. The contract and risk subsections name the CR/LF refusal and the SSH folding. An unbounded issuer name in the action claim trust diagnostic predates this spec and is a follow-up.

- 2026-12-01: review round 3 (Codex gpt-6.2-sol) requested changes: another directory declaring package pose could satisfy the bare-call rule, and the whole helper file was exempt. D3 now scopes the bare call to `internal/pose`, exempts only the helper's own decode, and refuses a decode call on any receiver that is not another imported package (a decoder passed as a parameter included); parentheses are normalized. Run against the round 3 guard, the other-package-pose case is not reported; with D3 every listed form is. L1 states what a syntactic guard cannot see.

- 2026-12-01: review round 4 (Codex gpt-6.2-sol) requested changes: the helper exemption admitted any decode inside the helper, and the `base64.Encoding` type was allowed even in a method expression. The exemption is one `enc.Strict().DecodeString` call; the type is allowed only as a type. Run against the round 4 guard, a second decode in the helper, a loose decode in it and a method expression on the type are not reported; with this change they are. An indirect method value called through a function variable is within L1.

- 2026-12-01: review round 5 (Codex gpt-6.2-sol) requested changes: the helper exemption did not check its receiver or that the helper is the top-level function, and a `Decode` through a conversion to the base64 type was not seen. Both are now checked; the method-expression fixtures no longer pass for an unrelated reason; the helper comment separates what strict decoding refuses from what it skips. Run against the round 5 guard, a method named like the helper, a conversion and another receiver in the helper are not reported; with this change they are. L1 now lists the recognized forms.

- 2026-12-01: review round 6 (Codex gpt-6.2-sol) requested changes: inside the helper, a shadowing local of the parameter's name and a direct `Decode` on the parameter passed the exemption. The exemption is replaced by pinning the helper's text (D3, `TestCanonicalHelperFileIsPinned`: a shadowed receiver, a direct decode, a second function and an extra variable fail; the file as written passes). Outside the helper a `Decode` on a variable or parameter declared with the base64 type is refused, bound by object; run against the round 6 guard, the parameter and variable cases are not reported. The helper comment states the guard's boundary.

- 2026-12-01: review round 7 (Codex gpt-6.2-sol) requested changes: the pin compared the function only, so an import-only change to the helper file passed. The whole file is now compared, imports included; a blank import and a renamed import are fixtures. The shadowing fixture is valid Go; `TestDecodeCanonicalBase64RefusesRespellings` covers padding-bit, CR/LF and padding respellings for both encodings the engine reads, which is the payload's path too (the cursor payload of the fixture leaves no padding bits); the guard comments describe the current boundary.

- 2026-12-01: review round 8 (Codex gpt-6.2-sol) found no code defect; it requested changes because the validate tools cannot run in the read-only review sandbox (the sealed matrix of the subject passed) and listed low follow-ups. The Final Report's residual risks now name L1 and external non-canonical values; the other low findings are follow-ups.

- 2026-12-01: review round 9 (Codex gpt-6.2-sol) requested changes: two aliases of the base64 package in one file and a package variable of its type declared in another file escaped the syntactic guard. The guard now type-checks every production package (D1) and reports any decoding method selection of `base64.Encoding` and any `base64.NewDecoder` outside the pinned helper file; its fixture test covers fourteen forms (two aliases, a dot import, another file, a conversion, a method expression, a method value, an embedded encoding among them) and five non-decoding uses. A method value of `DecodeString` stored under an alias in a new file is reported; with it removed the guard passes. L1 narrows to reflection, `unsafe` and code outside the production packages.

- 2026-12-01: review round 10 (Codex gpt-6.2-sol) requested changes: the helper exemption compared the line-adjusted file name, the guard read only the files of the current build context, and a decoder reached through an interface was not reported. The exemption compares the physical file (`TestCanonicalBase64GuardIgnoresLineDirectives`), the guard runs for linux, darwin and windows, and an interface decoding method that `*base64.Encoding` implements is reported (an interface fixture, and one whose method it does not implement). The validate tools cannot run in the read-only review sandbox; the sealed matrix passed.

## 7. Final Report

### Delivered scope
Every base64 decoding in the engine accepts only the canonical spelling, through one pinned helper guarded by a type-checked test; the hostile-cursor test no longer passes or fails by chance.

### Files and modules changed
`pose-mcp/internal/pose` (cursor, SSH signature, issuer key, review bundle, legacy ledger, action resolution, run provenance) and `pose-mcp/internal/cli/issuer.go`, with the guard and the cursor test.

### Validation executed
Focused tests before and after the change, 200 runs of the cursor test, the stored-value scan; the full matrix runs in the review round.

### Residual risks
L1: the source guard type-checks the production packages and does not see reflection or `unsafe`; the runtime guarantee is the helper's re-encoding comparison. A base64 value another tool writes with nonzero padding bits, or wrapped over lines outside an SSH armor, is now refused; ssh-keygen and the engine write canonical values, and the 936 stored values scanned are canonical.

### Follow-ups
- [open] Decode and validate an issuer's public key once, before the trust check, so action claims and run proofs report a malformed key as malformed rather than untrusted (review round 1). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Bound and escape the issuer name the action claim trust diagnostic prints (review round 2). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Add a cursor test whose payload length leaves padding bits, and give the renamed-import pin fixture only the import change (review round 8). (owner:@pose-maintainers crit:low review:2026-12-31)
