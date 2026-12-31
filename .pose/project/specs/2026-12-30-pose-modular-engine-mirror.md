---
slug: pose-modular-engine-mirror
status: in-progress
created_at: 2026-12-30
completed_at:
supersedes:
depends_on:
priority: 1
components: pose-mcp
task_type: refactor
surface: minimal
changelog: none
delivers: governance:modular-engine-mirror
---

# Spec: Modular engine mirror

## 1. Intent
### Goal
Keep the Harness mirror compilable across the Store retirement.
### Business value
Consumers can verify the exact pinned engine without reverting the domain services.
### Constraints
Preserve upstream bytes and the gitlink as the authority.
### Non-goals
No change to the CLI, MCP, or sealed evidence.

## 2. Requirements
### Functional
- R1: Require an explicit transitive inventory of production imports across build tags.
- R2: Compare mirrored sources and module metadata to the pinned revision and exercise the mirror in the Harness.
### Non-functional
- Keep the consumer build independent of the submodule checkout.
### Security
- Reject missing, extra and changed sources.
### Compatibility
- Replace only the single-package assumption of pose-engine-package-stays-mirrorable. Keep the engine version binding and all domain packages.

## 3. Technical Plan
### Affected areas
- pose-mcp
### Artifacts
- created: pose-mcp/mirror.mod
- created: pose-mcp/mirror.sum
- created: pose-mcp/mirror-packages.txt
- modified: pose-mcp/internal/pose/package_boundary_test.go
- created: .pose/project/adr/2026-12-30-modular-engine-mirror.md

### Delivery targets
- governance:modular-engine-mirror module:pose-mcp profile:backend-go entrypoint:pose-mcp/internal/pose/package_boundary_test.go

### API/contract changes
- The local Go module replaces the old copy of one package.
### Data/storage changes
- SYNC.json records relative paths of the complete inventory.
### Technical risks
- A stale dependency inventory must fail before adoption.

## 4. Tasks
- [x] Identify production dependencies and the consumer boundary.
- [x] Verify the pinned consumer and negative drift cases.

## 5. Decisions
- ADR 2026-12-30-modular-engine-mirror documents the local module.

## 6. Validation
### Strategy
Compare production bytes and compile the independent consumer.
### Deterministic checks
#### Test
- go test ./...
#### Lint
- go vet ./...
#### Build
- go build ./...
#### Security / Contract
- python3 scripts/check-pose-mirror-parity.py --self-test
### Execution log
2026-12-30 · The mirror module builds offline with only goldmark and x/sys. The full server module pulled an unrelated local mcp-enforce replacement into module enumeration.
2026-12-30 · The previous boundary rejected 65 imports. The candidate keeps the Store method count at zero.
2026-12-30 · Harne8 used the pinned POSE revision 6f52b8b9a81e0e604144ea844e0fc97c943b4063. The upstream tests passed with 400 files overlaid across 11 packages. All 12 drift controls were detected. The independent Harness build, vet and offline tests passed with the contract samples present. The dedicated MCP test accepted a started spec and refused the edited body.

### Requirement trace
- R1 [satisfied] test:TestProductionMirrorPackages test:TestProductionMirrorModule
- R2 [satisfied] check:pose-mirror-parity

### Known gaps
- The historical Harne8 strict gate requires valid federated indexes. The upstream index rebuild refused show/3 for pose-clean-activation-evidence. The original evidence was preserved.

## 7. Final Report
### Delivered scope
- The package inventory, reduced module metadata and production boundary tests allow the consumer to keep the original imports.
### Residual risks
- Adoption depends on the pinned module and consumer landing together.
### Follow-ups
