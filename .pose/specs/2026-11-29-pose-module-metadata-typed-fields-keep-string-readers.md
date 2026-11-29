---
slug: pose-module-metadata-typed-fields-keep-string-readers
status: in-progress
created_at: 2026-11-29
completed_at:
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
  existing entry, typed fields included.
- R3: A document holding only string fields reads as before, and one the
  engine wrote is rewritten byte for byte as before; a hand-written entry keeps
  its field order instead of being sorted.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/module_metadata.go
- created: pose-mcp/internal/pose/module_metadata_test.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/stack_seed.go
- created: pose-mcp/internal/cli/module_metadata_typed_fields_test.go

One decoder in `internal/pose` reads the defaults and the modules field by
field and keeps the string values, so a typed field is skipped by the string
readers instead of failing the document. The four string readers use it. The
update's seed keeps each existing entry as the raw JSON it read and appends
the discovered entries, so nothing it does not write is lost.

### Delivery targets
- capability:module-metadata-typed-fields module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/index.go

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

## 6. Validation

### Strategy

A test per reader with a document that declares `selfContained` and
`dependsOn`, run before the change (each fails) and after it; the full
`go test ./...` of `pose-mcp`; `pose validate --carry`.

### Requirement trace
- R1 [satisfied] test:TestIndexModuleMetadataReadsStringsBesideTypedFields
- R1 [satisfied] test:TestComponentMetadataReadsStringsBesideTypedFields
- R1 [satisfied] test:TestDeliveryRootsDerivedBesideTypedFields
- R1 [satisfied] test:TestDoctorRecommendsExtensionBesideTypedFields
- R2 [satisfied] test:TestUpdateSeedKeepsTypedFieldsWhenItAddsAModule
- R3 [satisfied] test:TestUpdateSeedRewritesStringOnlyMetadataAsBefore

### Execution log
- 2026-11-29: found in the Harne8 adoption of `--carry`: `pose update --no-self --dry-run` reported "module metadata discovery: json: cannot unmarshal bool", and the index the adoption regenerated had `domain: unknown` and no owner or criticality for every module. With the five production changes reverted, the five reader tests fail and the string-only rewrite test passes; with them, all six pass.

## 7. Final Report
