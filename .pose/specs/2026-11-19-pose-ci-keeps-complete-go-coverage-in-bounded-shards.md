---
slug: pose-ci-keeps-complete-go-coverage-in-bounded-shards
status: done
created_at: 2026-11-19
components: pose-mcp
task_type: bugfix
surface: minimal
changelog: none
completed_at: 2026-12-07
---

# Spec: Preserve complete engine tests in bounded Go processes

## 1. Intent

### Goal

Run the complete package test suite within bounded Go processes. The
`internal/pose` suite timed out repeatedly under Go 1.26.11, including a
hosted run with package serialization.

### Constraints

Maintain the 10-minute Go deadline for each process. Preserve the set of
packages, tests, fuzz seeds and examples executed by the default invocation.
The maintainer approved changing the aggregate scheduling budget on 2026-11-19.

## 2. Requirements

- R1: The engine runner shall execute all other packages and two disjoint halves of the internal/pose suite.
- R2: The runner shall compare Go's selected inventory with the complete inventory and refuse a duplicate or missing test.
- R3: The hosted CI, local release verifier and engine validation matrix shall invoke the same runner.

## 3. Technical Plan

### Artifacts

- created: scripts/test-engine-go.sh
- modified: .github/workflows/ci.yml
- modified: .pose/indexes/validation-matrix.json
- modified: scripts/verify.sh
- modified: tests/hygiene/temp-cleanup.pins
- modified: pose-mcp/internal/version/release_harness_discovery_test.go

## 6. Validation

### Strategy

Run `bash scripts/test-engine-go.sh inventory`, the local verifier and
matrix coverage tests, and the hosted suite. The inventory command should
report equal union and total counts. Each executed shard should use 10m.

### Requirement trace

- R1 [satisfied] doc:scripts/test-engine-go.sh
- R2 [satisfied] doc:scripts/test-engine-go.sh
- R3 [satisfied] doc:.github/workflows/ci.yml

### Accepted limits
- L-win: O padrão `-run` de cada metade de `internal/pose` passa de 32.767 caracteres, o limite de linha de comando nativo do Windows. Aceito porque o runner é um script bash executado só em Linux, tanto no CI (`ubuntu-latest`) quanto na matriz de validação. A metade é conferida pelo próprio Go com `go test -list` (revisão em lote, rodada 3, F2).

### Execution log
- 2026-12-06: a pin de higiene de temporários foi refeita depois da mudança de comentário no `scripts/verify.sh`; o `mktemp -d` e o trap `EXIT` estão intactos. A falha apareceu na `validate` da rodada 7, e não antes do push, porque o verificador local de push não rodava a `validate`.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigido shard-verifier-platform-doc (o verificador diz que exige Linux ou macOS); shard-log-misclassified, shard-matrix-exact-cover e shard-parity-removal foram corrigidos nos commits da spec `pose-cli-main-takes-working-directory` (linha de resultado do Go, teste de cobertura exata da matriz, teste com controle de remoção da suíte nos dois pontos de entrada), e shard-json-inventory é resolvido pelo `GOENV=off`.
- 2026-12-06 (revisão em lote, rodada 6, run rrn-45efca99dd47d6b0): shard-saved-goflags-skip — corrigido no runner (commit da spec `pose-cli-main-takes-working-directory`, `GOENV=off`); os demais já são follow-ups da rodada 5.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-2930a27c5bee1365, sob a regra de convergência): shard-ambient-skip e shard-inventory-timeout — corrigidos no runner (commit da spec `pose-cli-main-takes-working-directory`): `GOFLAGS` é ignorado e o inventário tem prazo. Os baixos ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 4, run rrn-e20dbef0b8cca603): F1 — um inventário de `internal/pose` que falha não impede mais a lane dos outros pacotes, e o modo `all` falha no fim; F2 — o runner só roda em Linux e macOS, e recusa as outras plataformas (commit da spec `pose-cli-main-takes-working-directory`).
- 2026-12-04 (revisão em lote, rodada 3, run rrn-f519d4e5bb98b936): F1 — o modo padrão roda todas as lanes e falha no fim se alguma falhou; F3 — modo vazio explícito sai com 2; F2 aceito como L-win; F4 e F5 já estão nos follow-ups.
- 2026-12-04 (revisão em lote, run rrn-7ad92d9173e2c863): F1–F4 corrigidos em `scripts/test-engine-go.sh` (commit da spec `pose-cli-main-takes-working-directory`, que divide o script): fatias com o prazo de 10 minutos por processo, falhas de inventário e de exclusão propagadas, modo casado inteiro com decimais limitados. F5 e F6 ficam como follow-ups.

- 2026-12-02: `bash scripts/test-engine-go.sh inventory` reports `internal/pose inventory: 899 + 898 = 1797 tests, fuzz targets and examples`, the two Go-selected halves equal to the complete inventory. The hosted CI (`.github/workflows/ci.yml`), the local verifier (`scripts/verify.sh`) and the validation matrix call the same runner; the matrix now runs it in the finer `rest`, `cli-K-of-N` and `pose-K-of-N` slices added by `pose-cli-main-takes-working-directory`, which the runner checks the same way.

## 7. Final Report

### Delivered scope

`scripts/test-engine-go.sh` runs every package outside `internal/pose` and two disjoint halves of it, compares Go's selection with the complete inventory and refuses an overlap or an omission; CI, the local verifier and the matrix call it.

### Validation

The inventory check (1,797 tests split 899 + 898) and the engine suite through the runner. Hosted CI was not observed for this spec.

### Follow-ups
- [open] GOFLAGS=-json turns Go's inventory into JSON records, which the anchored text filter drops (batch review round 5, shard-json-inventory). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The substring check treats successful test output containing 'no tests to run' as an empty shard (batch review round 5, shard-log-misclassified). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The parity test stays green if the engine runner invocation is removed from both CI and the verifier (batch review round 5, shard-parity-removal). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The current matrix is an exact cover, but each shard verifies its own selection only (batch review round 5, shard-matrix-exact-cover). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The verifier's prerequisites omit that its required engine test step now supports Linux and macOS only (batch review round 5, shard-verifier-platform-doc). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Require the CI engine test invocation on both sides of the release harness parity test, with a removal negative control (batch review F5). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Check that the slice indices the validation matrix configures form an exact cover per package (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
