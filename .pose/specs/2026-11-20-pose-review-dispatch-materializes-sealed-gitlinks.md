---
slug: pose-review-dispatch-materializes-sealed-gitlinks
status: in-progress
created_at: 2026-11-20
started_at: 2026-11-20
depends_on: pose-review-subject-submodule-classification
priority: 1
components: pose-mcp
delivers: capability:review-dispatch-materializes-sealed-gitlinks
---

# Spec: Materialize sealed gitlinks during review dispatch

## 1. Intent

### Goal

Allow a governed review to reach the reviewer when its sealed subject includes a materialized gitlink. A detached checkout of the parent commit currently leaves an empty directory at the gitlink and fails worktree identity verification.

### Business value

Harne8 can obtain native governed approval for changes that include a pose-dist pin.

### Constraints

Keep the selected origin, sealed commit, setup deadline, checkout verifiers, process containment and resource cleanup authoritative.

### Non-goals

Initialize unrelated submodules, resolve a remote URL or review changes inside a submodule.

## 2. Requirements

- R1: Materialize each scoped gitlink at the commit recorded in the sealed parent tree and bound to the subject digest. Use only committed objects already available in the selected local origin, including nested gitlinks required to verify the scoped repository.
- R2: Keep Git metadata private to the run and give equivalent repeated checkouts the same snapshot. Preserve origin files and Git metadata.
- R3: Fail before running the adapter when needed objects are unavailable or the pin, source worktree or resulting checkout fails verification. Apply the existing setup process, capture and cleanup limits. Check each sealed child tree against the committed byte ceiling before transfer. Account for the populated worktree and its private object stores in their own cleanup inventories.

## 3. Technical Plan

### Approach

Use the validated origin's local submodule and stage a standalone detached checkout inside the private review worktree. Keep its private Git directory adjacent to that worktree. See the [ADR](../adr/2026-11-20-materialize-review-gitlinks-from-the-sealed-local-origin.md).

### Artifacts
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- created: pose-mcp/internal/pose/git_no_lazy_fetch_test.go
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/index_partial_clone_test.go

- created: .pose/specs/2026-11-20-pose-review-dispatch-materializes-sealed-gitlinks.md
- created: .pose/adr/2026-11-20-materialize-review-gitlinks-from-the-sealed-local-origin.md
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/git_snapshot_budget_test.go
- modified: pose-mcp/internal/pose/review_adapter_containment.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- created: pose-mcp/internal/pose/review_dispatch_gitlinks.go
- modified: pose-mcp/internal/cli/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/cli/review_dispatch_test.go

### Delivery targets

- capability:review-dispatch-materializes-sealed-gitlinks module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Materialize the sealed scoped Git repositories under the existing setup budget.
- [x] Exercise success and rejection through native dispatch.
- [ ] Qualify the candidate against the engine gates and a real Harne8 review.

## 5. Decisions

Use local shallow object transfer with private Git administration and stable relative markers. The ADR records the trust boundary and lifecycle.

Batch review of 2026-12-04 (run rrn-f3ecb55ef61135a1): every engine and setup Git command runs with `GIT_NO_LAZY_FETCH=1`, so a missing object fails without fetching from a promisor remote (F1); the checkout tree's exact size and entry count are kept at capture, and a gitlink is never added to a tree of unknown size (F2); the source identity is read by the setup's bounded runner (F3); aggregate entries and depth are checked against the cleanup's bounds before any write (F4); the private store budget includes the pinned commit object, refused above 1 MiB, its trees and Git's own files (F5). Keeping the setup's stderr apart from the tree output is left as a follow-up (F6).

## 6. Validation

Run the CLI regression against the parent first. It must reach sealing and fail before the adapter with the empty submodule identity error. After the fix, assert the exact scoped revision and nested payload, absence of unrelated checkouts, skipped hooks, unchanged origin and worktree cleanup. Exercise repeat dispatch for a stable tree digest and hidden-worktree changes for rejection before execution. Run existing dispatch, containment and snapshot tests, then CI and the native Harne8 review.

### Requirement trace

- R1 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks
- R2 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks
- R3 [satisfied] test:TestReviewDispatchMaterializesSealedGitlinks test:TestReviewCleanupCoversLargePrivateGitlinkStore test:TestReviewGitlinkSetupChecksAvailabilityAndSizeBeforeFetch test:TestEngineGitNeverFetchesLazily

### Execution log
- 2026-12-06 (revisão em lote, rodada 6, run rrn-fd0e7c57493ed017, sob a regra de convergência): standalone-partial-gitlink-not-guarded — a checagem inclui os gitlinks com diretório Git próprio; origin-preflight-runs-after-verification — a exigência é conferida no início da execução, antes de verificar a origem; gitlink-preflight-outside-setup-limits — a travessia tem limite de entradas e as sondas têm prazo. Os não bloqueantes ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-7563c88fddfbf76f, sob a regra de convergência do mantenedor): no-fetch-version-floor — o Git só conta como seguro a partir de 2.44.1, 2.45.1 e 2.46 (teste dos casos de borda); partial-origin-guard-coverage — a exigência de não buscar objetos é conferida antes do primeiro objeto lido, no planejamento do dispatch e na coleta do índice, na origem e nos repositórios de submódulo; promisor-config-detection — um `partialclonefilter` também caracteriza promisor. unlisted-tree-object-budget e gitlink-setup-capture ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 4, run rrn-becf2cb5a978fa94): F1 — um Git anterior ao 2.44, que ignora `GIT_NO_LAZY_FETCH`, faz o dispatch recusar uma origem que é clone parcial antes de qualquer leitura; F2 — a mensagem do índice e a referência do CLI mandam buscar o histórico sem o filtro do clone, ou usar um clone sem `--filter`; F3 — o promisor é lido como booleano do Git (`yes` conta; um remote com `true` no nome e promisor falso, não) (teste); F4 — o armazenamento privado de cada gitlink é admitido com o checkout contra o teto da limpeza antes de qualquer transferência.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-036c3f30f692a1f4): F1 — os gitlinks que a verificação do worktree exige são os mesmos que o checkout materializa, então num batch head um gitlink que difere do checkout não é exigido (a reprodução do revisor fica para a próxima rodada); F2 — num clone parcial em que o motor não consegue ler o histórico sem buscar, a coleta para com o remédio em vez de publicar change sets vazios, e a referência do CLI documenta isso (teste `TestAPartialCloneIsRecognizedAndNotFetched`); F3–F5 já são riscos aceitos.

## 7. Final Report

The CLI fixture reached the empty gitlink identity error on the parent commit and passed after local materialization. Harne8 reached its real Opus review and confirmed cleanup on the adopted engine fixture. The focused engine review reproduced retained private metadata above 128 MiB. The correction checks tree sizes before transfer and inventories the private Git stores separately. Candidate qualification is pending.

### Follow-ups
- [open] Budget serialized tree objects or apply an independently bounded store inventory before transfer (batch review round 5, unlisted-tree-object-budget). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Separate bounded stdout and stderr and return sanitized failure categories (batch review round 5, gitlink-setup-capture). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Document the exact patch-level version floor and the full-clone alternative (batch review round 5, gitlink-cli-version-floor). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The admission check treats the length of a recursive leaf listing as an upper bound on tree-object storage (batch review round 5, unlisted-tree-object-budget). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The same capture receives tree records and stderr (batch review round 5, gitlink-setup-capture). (owner:@pose-maintainers crit:low review:2027-01-31)

- [open] Keep the gitlink setup's stderr apart from the NUL-delimited tree output and return bounded, sanitized failure categories (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
