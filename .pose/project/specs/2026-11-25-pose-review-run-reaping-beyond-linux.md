---
slug: pose-review-run-reaping-beyond-linux
status: in-progress
created_at: 2026-11-25
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on: pose-review-run-reaps-lingering-reviewer-processes
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority: 3
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:pose-review-run-reaping-beyond-linux
---

# Spec: pose-review-run-reaping-beyond-linux

## 1. Intent

### Goal
Carry the guarantees `pose-review-run-reaps-lingering-reviewer-processes` gives on Linux (through the review run shim) and on Windows (through a job object) to the remaining cases: other Unix platforms, the identities of what Windows and Unix group kills ended, and the environment-search fallback of an embedder without the shim.

### Business value
Review rounds 13 and 14 of that spec found these gaps; by the maintainer's decision on 2026-11-25 they were moved here so that spec could close on its declared scope (Linux and Windows termination).

### Constraints
No new guarantee is claimed before it is enforced and tested on the platform it names.

### Non-goals
Changing the Linux shim or the Windows job object.

## 2. Requirements

### Functional
- R1: On Unix platforms other than Linux, after the process-group kill the dispatch shall wait, within a bound, until the group is proven empty, and leave the cleanup incomplete otherwise (round 14, N2).
- R2: When the Windows job object or a Unix group kill ends processes, the run record shall name them, as the Linux shim's report does (round 14, N3).
- R3: The environment-search fallback of an embedder without the shim shall not end a process it cannot prove belongs to the run, for example by constraining it to the run's descendants (round 14, N1; limit L6 of the parent spec).
- R4: Each requirement shall have a test on the platform it concerns, run in CI where that platform is available.

### Non-functional
Existing behaviour outside the stated requirements is unchanged.

### Security
No new input crosses a trust boundary without the existing confinement.

### Compatibility
Records written by earlier engines keep their meaning.

## 3. Technical Plan

### Affected areas
`pose-mcp` review dispatch, its platform files and the manual.

### Artifacts
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- created: .pose/execution/starts/pose-review-run-reaping-beyond-linux.json
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_dispatch_unix.go
- modified: pose-mcp/internal/pose/review_tree_windows.go
- modified: pose-mcp/internal/pose/review_tree_windows_test.go
- modified: pose-mcp/internal/pose/review_reap_linux.go
- modified: pose-mcp/internal/pose/review_reap_linux_test.go
- created: pose-mcp/internal/pose/review_termination.go
- created: pose-mcp/internal/pose/review_termination_unix_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:pose-review-run-reaping-beyond-linux module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

### API/contract changes
Report numeric identities through existing safety limitations.

### Data/storage changes
Keep the current record format.

### Technical risks
A process can exit during enumeration. Refuse unproven ownership and bound the empty-group probe.

## 4. Tasks

### Planning
- [x] Confirm CI availability for macOS and Windows before starting.

macOS and Windows runners only verify package channels on manual dispatch. Native Go test runs remain pending.

### Implementation
- [ ] Implement each requirement with a test that fails before it.

### Validation
- [ ] `pose validate --carry` and `pose check --strict`.

## 5. Decisions

## 6. Validation

### Strategy
Each requirement gets a regression test on its platform.

### Deterministic checks

#### Test
- Command: `go test ./...` (in `pose-mcp`), then `pose validate --carry`.

### Execution log

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. No fallback Linux a varredura distingue processos encerrados de PIDs vivos ilegíveis. Uma nova leitura completa usa o mesmo prazo. TestCheckoutRescanAfterTransientOpacity e TestANonInspectableProcessStartedDuringTheRunFailsTheScan cobrem a recusa. Sem qualificação nativa de outras plataformas. Verificações e limites em knowledge:pose-continuation-12.
- 2026-12-12: lint --all failed on its skeletal final report.

- 2026-12-27. R1 and R2 added platform fixtures and bounded probes. A pre-termination snapshot can differ from actual membership at signal delivery. The record describes only observed PIDs. R3 reproduced termination of an unrelated marked fixture before the fix. With the fix, ownership uncertainty prevents cleanup. An overlapping sandbox process interfered with the opaque inventory test and the fixture needed to wait for /proc to expose its environment. Isolated rerun passed.

### Results summary

12 Linux tests passed with and without -race, go vet ./internal/pose and CLI build passed. Test binaries compiled for darwin/amd64 and windows/amd64. Native runs and workflow integration pending.

### Requirement trace

- R1 [deferred-integration: native non-Linux Unix test pending] test:TestReviewGroupRequiresProofOfExit, test:TestReviewGroupProbeFailsClosed
- R2 [deferred-integration: native macOS and Windows tests pending] test:TestReviewTerminationListsLiveGroupMembers, test:TestTheReviewersJobEndsItsDescendants
- R3 [satisfied] test:TestReviewFallbackRejectsCopiedCheckout, test:TestAPidThatLostTheRunsEntryIsNotKilled
- R4 [deferred-integration: only Linux runs available locally] test:TestReviewGroupRequiresProofOfExit, test:TestTheReviewersJobEndsItsDescendants, test:TestReviewFallbackRejectsCopiedCheckout

### Known gaps

## 7. Final Report

### Delivered scope

Implementation in progress. See the execution log for measured coverage.

### Files and modules changed

### Validation executed

### Residual risks

### Follow-ups
