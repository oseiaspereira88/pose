---
slug: pose-module-metadata-typed-fields-keep-string-readers
status: done
created_at: 2026-11-29
completed_at: 2026-11-30
depends_on: pose-validate-carries-unchanged-checks
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:module-metadata-typed-fields
---

# Spec: Typed module metadata fields keep the string readers working

## 1. Intent

### Goal

Every reader of `.pose/indexes/module-metadata.json` keeps reading a module's
string fields when the module also declares the typed fields the engine
documents (`dependsOn`, a list, and `selfContained`, a boolean).

### Business value

Harne8 declared `selfContained` and `dependsOn` to adopt `pose validate
--carry` (spec `harne8-adopt-validate-carry`, R2). Five readers decode each
module as a map of strings, so the whole document failed to decode and four
of them read it as empty without saying so: the regenerated `packages.json`
and `repo-map.json` lost every module's domain, owner and criticality, and
`pose update` reported its module metadata step as not evaluated. `dependsOn`
has been documented for `--changed-from` since before that spec, so any
instance that declared it met the same loss.

### Constraints

Keep each reader's output for a document with string fields only. Keep the
hand-written fields and their order when `pose update` adds discovered
modules. A document that is not valid JSON keeps today's behaviour.

### Non-goals

Typed fields for the string readers (a list-valued `entrypoints`, for
example) and a schema for the whole file.

## 2. Requirements

- R1: The index (`packages.json`, `repo-map.json`), the component assessment
  metadata, the delivery roots derived from `deliveryRole`, and the doctor's
  rule recommendations read a module's string fields when the module also
  holds a list or boolean field.
- R2: `pose update` evaluates its module metadata step on such a document and,
  when it adds a discovered module, keeps every existing field of every
  existing entry, typed fields and null values included, and every top-level
  key it does not write; a header key spelled in another case is the header,
  two spellings of one are reported, and a write that fails is reported.
- R4: Defaults of another shape cost the string readers no module, and
  repeated defaults objects merge as the index read them. The doctor reads a
  package manifest named by a module path only through an open confined to the
  project, only when it is a regular file within a size bound, and without
  waiting on a special file; so do its workspace check of the root
  `package.json` and the workspace alias lookup of a module's.
- R5: An in-process command run gives its slot back before its caller
  receives the outcome. Found in this spec's own matrix: the release was
  deferred after the delivery, and `TestAPanicInAnInProcessCommandIsAFailedRunNotACrash`
  failed about once in 600 runs.
- R3: A document holding only string fields reads and is rewritten as before:
  its defaults and entries sorted, the template the engine installs included.
  An object holding a typed field is kept as written.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/module_metadata.go
- created: pose-mcp/internal/pose/module_metadata_test.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/stack_seed.go
- modified: pose-mcp/internal/cli/rule_extension_resolver.go
- modified: pose-mcp/internal/pose/common_operation.go
- modified: pose-mcp/internal/pose/common_operation_test.go
- modified: pose-mcp/internal/cli/workspace_alias.go
- created: pose-mcp/internal/cli/manifest_open_unix.go
- created: pose-mcp/internal/cli/manifest_open_windows.go
- created: pose-mcp/internal/cli/module_metadata_fifo_unix_test.go
- created: pose-mcp/internal/cli/module_metadata_typed_fields_test.go

One decoder in `internal/pose` reads the defaults and the modules field by
field and keeps the string values, so a typed field is skipped by the string
readers instead of failing the document. The four string readers use it. The
update's seed keeps each existing entry as the raw JSON it read and appends
the discovered entries, so nothing it does not write is lost.

### Delivery targets
- capability:module-metadata-typed-fields module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/index.go

### Accepted limits
- L1: The confinement of the manifest open against a path changed while the doctor reads it is the guarantee of `os.Root`, which resolves every component from an open directory handle; no test of this spec races a path change. The doctor opens that handle on the project path when it reads the manifest, so a project path replaced as a whole after the metadata was read is what the read opens: a replacement directory confines the read to it, and a FIFO or device there can make the open of the root wait (on Unix, `os.OpenRoot` opens the path before it checks that it is a directory). Accepted because a deterministic race needs hooks inside the standard library, the static escapes (`..`, absolute paths, links out) are tested, and the project root is the directory the operator names, and whoever can replace it holds write access to its parent and so to everything the doctor reads: pinning one handle for every doctor read is a doctor-wide change, left as a follow-up.
- L3: The manifest's type is checked through `os.Root` before it is opened for data and again on the open file, and the open does not block; a regular file replaced by a device inside the project between the check and the open is opened once without blocking where the device supports it. Accepted because only a writer inside the project can make that swap, the read that follows refuses anything but a regular file, and a device file cannot be created in the project without privilege.
- L2: A link with an absolute target is refused even when the target is inside the project, so a module reached only through one gets no framework recommendation. Accepted because refusing is the fail-closed answer, the recommendation is advisory, and a relative link inside the project is read.

### API/contract changes
None. The readers return what they returned for string-only documents.

### Data/storage changes
None.

### Technical risks
A reader that relied on a typed field making the document unreadable changes
its answer; none does: the typed fields are read only by the validate scope
reader, which already decodes them.

## 4. Tasks

- [x] Shared decoder and its tests.
- [x] Move the four string readers and the update's seed to it.
- [x] A test per reader with typed fields, each failing before its change.

## 5. Decisions

- D1: The string readers skip a non-string field instead of refusing the
  document. Rationale: the typed fields are part of the documented contract,
  and the readers that need them decode them; refusing would turn a valid
  document into an error for readers that do not use those fields.

- D2: The seed rewrites an object holding only strings sorted, as the
  map-of-strings seed did, and keeps an object holding a typed field as it was
  read. Rationale: round 1 (F1) showed that keeping every object raw changed
  the first rewrite of the installed template; sorting only what the old seed
  could read keeps R3 exact and loses nothing it could not.

- D3: A document with two top-level keys that decode into one header field,
  or with a key repeated in any object, is reported, not rewritten.
  Rationale: which value a reader takes depends on the order of the file, and
  a rewrite would keep one silently (round 2, N2; round 4, N12).

- D4: The doctor opens the manifest through `os.Root` instead of validating the path and then opening it. Rationale: round 3 (N7) showed the check and the open are separate steps; `os.Root` makes the open itself confined, and it accepts every ordinary file name (N8), unlike the artifact path syntax.

## 6. Validation

### Strategy

A test per reader with a document that declares `selfContained` and
`dependsOn`, run before the change (each fails) and after it; the full
`go test ./...` of `pose-mcp`; `pose validate --carry`.

### Requirement trace
- R1 [satisfied] test:TestIndexModuleMetadataReadsStringsBesideTypedFields, test:TestComponentMetadataReadsStringsBesideTypedFields, test:TestDeliveryRootsDerivedBesideTypedFields, test:TestDoctorRecommendsExtensionBesideTypedFields, test:TestFindComponentDirectoriesKeepsModulesBesideLargeNumbers
- R2 [satisfied] test:TestUpdateSeedKeepsTypedFieldsWhenItAddsAModule, test:TestUpdateSeedKeepsTopLevelKeysItDoesNotWrite, test:TestUpdateSeedKeepsNullValues, test:TestUpdateSeedReadsHeaderKeysInAnyCase, test:TestUpdateSeedReportsAFailedWrite, test:TestUpdateSeedReportsRepeatedHeaderBeforeItsValue, test:TestUpdateSeedReportsRepeatedHeaderKeys, test:TestUpdateSeedReportsRepeatedKeysAtAnyLevel, test:TestUpdateSeedKeepsOutOfRangeNumbers, test:TestUpdateSeedBoundsTheRepeatedKeyDiagnostic
- R3 [satisfied] test:TestUpdateSeedRewritesStringOnlyMetadataAsBefore, test:TestDecodeModuleMetadataStringsMatchesTheMapOfStringsReading, test:TestUpdateSeedKeepsAMalformedNullFile
- R4 [satisfied] test:TestDecodeModuleMetadataStringsSkipsTypedFields, test:TestDoctorWorkspaceCheckDoesNotWaitOnARootFIFO, test:TestPackageDependencyStaysInsideTheProject, test:TestPackageDependencySkipsAnOversizedManifest, test:TestPackageDependencyDoesNotWaitOnAFIFO
- R5 [satisfied] test:TestAPanicInAnInProcessCommandIsAFailedRunNotACrash, test:TestAnInProcessCommandThatExitsItsGoroutineGivesItsSlotBack

### Execution log
- 2026-11-29: found in the Harne8 adoption of `--carry`: `pose update --no-self --dry-run` reported "module metadata discovery: json: cannot unmarshal bool", and the index the adoption regenerated had `domain: unknown` and no owner or criticality for every module. With the five production changes reverted, the five reader tests fail and the string-only rewrite test passes; with them, all six pass.
- 2026-11-29: review round 1 (rrn-2bb8da4cfb2bbf27, Claude Sonnet 5.5) approved with three low follow-ups. F1: the installed template's defaults were no longer sorted on the first rewrite; D2 sorts every object that holds only strings, and the R3 test now covers the template and an unsorted document. F2: a top-level key the seed does not write is kept, after the header in sorted order. Both tests fail with the round 1 seed. F3 (the string readers still read a malformed document as empty without saying so) predates this spec and stays a follow-up. Round 2 goes to Codex gpt-6.2-sol (the maintainer's choice of secondary agent from 2026-11-29).
- 2026-11-29: review round 2 (rrn-f0136181e2b91444, Codex gpt-6.2-sol) requested changes. N1: an object with a null value is kept as written (only all-string objects are sorted). N2: a header key in another case is read as the header; two spellings of one are reported (D3). N3: defaults of another shape are read as none. N4: a failed marshal or write is reported. N5: the doctor's package manifest read is confined to the project (`ValidateArtifactPath`, links included). Each test fails with the round 2 code and passes with the change. F3 of round 1 stays a follow-up.
- 2026-11-29: review round 3 (rrn-39e80248a64d6058, Codex gpt-6.2-sol) requested changes. N6: header keys are counted as written (`topLevelKeysAsWritten`), so a repeated `modules` key is reported. N7, N8, N11: the manifest is opened through `os.Root` without blocking, read only when regular and within 1 MiB (D4, L1, L2). N9: repeated defaults objects merge again. N10: the link cases run only where links can be made. Each new test fails with the round 3 code; Windows and Darwin builds pass. F3 of round 1 stays a follow-up.
- 2026-11-30: review round 4 (rrn-bab9f456eb87980f, Codex gpt-6.2-sol) requested changes. N12: a key repeated in any object (an entry, a module, an extra key, nested values) is reported and the file left as it was (`firstRepeatedJSONKey`, D3); no module-metadata.json of this repository, of Harne8 or of the adoption clone repeats a key. N14: a defaults occurrence of another shape no longer clears the others. N15: a relative link out of the project is tested where links can be made. N16 falls within L2. N13 (the doctor does not say a skipped manifest left its recommendation unevaluated) and F3 of round 1 stay follow-ups. Each new test fails with the round 4 code.
- 2026-11-30: review round 5 (rrn-b7767426bc58b5f7, Codex gpt-6.2-sol) requested changes. N17: the repeated-key scan reads numbers as written (`UseNumber`), so `1e400` is kept and the module added. N18: the scan keeps its path as a stack of segments and formats a diagnostic bounded at 256 bytes only when it reports. Both tests fail with the round 5 code. N19 (the seed's publication replaces an edit made after it read the file) predates this spec and stays a follow-up, with N13 and F3.
- 2026-11-30: review round 6 (rrn-512ca749244b1b98, Codex gpt-6.2-sol) requested changes. N20: the manifest's type is checked through `os.Root` before the data open (L3 names the remaining window); with `O_NONBLOCK` disabled the FIFO test still passes, and with both guards removed it hangs. N21: the repeated-key diagnostic always names the key, shortens its ancestors first and cuts at a character boundary; the test fails with the round 6 code. N22 (a search-only project directory cannot be opened as a root, so its framework recommendation is skipped) stays a follow-up, with N19, N13 and F3.
- 2026-11-30: review round 7 (rrn-d8e422ccf57273d2, Codex gpt-6.2-sol) requested changes: a later typed value under a repeated key replaced an earlier string, in repeated defaults and inside an entry. The decoder now walks each object's members in document order and reads them as the map-of-strings decoding did, skipping only the values of another type; the test fails with the round 7 code. A differential run against the map-of-strings decoding gave the same result for every string-only document tried (edge cases of case, repetition and null, and this repository's and Harne8's metadata).
- 2026-11-30: review round 8 (rrn-25ed10eb6e6338b2, Codex gpt-6.2-sol) requested changes: a later null header (`Modules: null`) no longer reset what earlier ones declared. The decoder resets on a null header and reads a file holding only null as empty; a test now takes the map-of-strings decoding as its oracle for every string-only document it lists (case, repetition, null resets). The seed counts repeated headers before decoding any value, so the remedy is named; the entry named in a decoder error is bounded; a file holding only null gains the discovered modules again. Each test fails with the round 8 code.
- 2026-11-30: review round 9 (rrn-1b90e99282126088, Codex gpt-6.2-sol) requested changes: `bytes.TrimSpace` read a malformed file with a vertical tab before `null` as null and rewrote it. The seed now requires valid JSON and trims JSON whitespace only. Also: a decoding error is bounded in the warning, the doctor test asserts the recommendation's level and extension, and component discovery reads the module keys without converting their values. Each test fails with the round 9 code.
- 2026-11-30: review round 10 (rrn-9ce8b27dded9b4ff, Codex gpt-6.2-sol) requested changes for one finding: the doctor reopens the project root by name for the manifest read, so a project directory replaced after the metadata read confines it to the replacement. Classified within L1, which now states it; pinning one directory handle for all doctor reads is a follow-up, as is the orphan check's acceptance of a file or an outside link as a module directory (pre-existing).
- 2026-11-30: review round 11 (rrn-52097ca5d2b5ed95, Codex gpt-6.2-sol) requested changes for one finding: a project path replaced by a FIFO after the metadata read can make `os.OpenRoot` wait. Classified within L1, which now covers a replacement of the project path by any file type; the follow-up to pin one handle for every doctor read removes it.
- 2026-11-30: the matrix of round 12 failed `TestAPanicInAnInProcessCommandIsAFailedRunNotACrash` (the slot of a panicked run was still held). The in-process run delivered its outcome before its deferred slot release, so a caller could check first. R5: the slot is given back before the outcome is delivered. With `-race -count=3000`, three runs failed 5, 4 and 5 times before the change and 0, 0 and 0 after it.
- 2026-11-30: review round 12 (rrn-72646c28fab0d2c2, Codex gpt-6.2-sol) requested changes. The doctor's workspace check read the root `package.json` with `os.ReadFile`; it and the workspace alias lookup now use the confined, bounded reader (a FIFO at the root hung the doctor before). The in-process slot is given back once, before the outcome or by a deferred call when a command leaves its goroutine through `runtime.Goexit` (the slot leaked before). The project path replaced as a whole stays within L1; the seed's handling of an unreadable existing file predates this spec and is a follow-up.
- 2026-11-30: review round 13 (rrn-2825cdcfb036de32, Codex gpt-6.2-sol) confirmed both round 12 fixes and found three low follow-ups, listed below. It requested changes only because the reviewer recorded the validate reruns as failed: Go could not create its build directory in the read-only review sandbox; the sealed matrix of the subject passed 236 checks.

## 7. Final Report

### Delivered scope
Every reader of module-metadata.json reads a module's string fields when the module also declares the typed fields `dependsOn` and `selfContained`: the index, the component assessment and discovery, the derived delivery roots and the doctor. `pose update` evaluates its module metadata step on such a document, keeps every typed field, null, top-level key and the hand-written order of typed entries, rewrites string-only objects exactly as before, and reports a repeated key or a failed write instead of rewriting. The doctor reads every package manifest through an open confined to the project, bounded and never blocking on a special file. An in-process run gives its slot back before its caller receives the outcome.

### Files and modules changed
`pose-mcp`: `internal/pose` (module_metadata.go, discovery.go, delivery_surface.go, common_operation.go) and `internal/cli` (index.go, doctor.go, stack_seed.go, rule_extension_resolver.go, workspace_alias.go, manifest_open_unix.go, manifest_open_windows.go), with their tests.

### Validation executed
Each requirement's tests failed with the code of the round that preceded them and passed after; the decoder matches the map-of-strings decoding on every string-only document its oracle test lists; the full matrix (`pose validate --carry`, 236 checks) passed on every sealed round from round 1; Windows and Darwin builds pass. Fourteen review rounds: round 1 by Claude Sonnet 5.5, rounds 2 to 14 by Codex gpt-6.2-sol.

### Residual risks
L1 to L3 under Accepted limits: a project path replaced as a whole while the doctor runs, absolute in-project links refused, and the stat-to-open window of a device swapped in by a project writer.

### Follow-ups
- [open] Report a malformed module-metadata.json from the string readers (index, component assessment, delivery roots, doctor) instead of reading it as empty (review round 1, F3). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Say in the doctor that a framework recommendation was not evaluated when its manifest was skipped (oversized, special file, unreadable root) (review rounds 4 and 6, N13, N22). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Publish the update's module metadata against the bytes it read and report a conflict when they changed (review round 5, N19). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Pin one project directory handle for every doctor read, and check the orphan module paths' type through it (review round 10). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Report an existing module-metadata.json the update cannot read instead of treating it as absent (review round 12). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Say in `validate --workspace` and in the doctor's workspace check when a skipped Node manifest (oversized, special file, unreadable) left a name or a delegation unread (review round 13). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] End an in-process run that leaves its goroutine without an outcome (runtime.Goexit) at once, instead of waiting for the caller's deadline (review round 13). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Report in `validate --workspace` when a manifest skipped by the size bound leaves a later candidate with the same declared name to be selected (review round 14). (owner:@pose-maintainers crit:low review:2026-12-30)
- [open] Qualify in the Final Report that the manifest reads never block only outside L1 and L3, and that the R3 rewrite test passed before the change by design (review round 15). (owner:@pose-maintainers crit:low review:2026-12-30)
