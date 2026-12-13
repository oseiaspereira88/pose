---
slug: pose-check-workers-fit-memory
status: done
created_at: 2026-12-13
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:check-workers-fit-memory
---

# Spec: Os workers do check cabem na memória disponível

## 1. Intent

### Goal

Por padrão, `pose check` usa quantos workers a memória disponível comporta, e não sempre um por núcleo.

### Business value

Em 2026-12-13, no pose-dist, o `check --strict` do verify_push encheu a memória de uma máquina de 31 GB, e o sistema matou o processo. O padrão do check é um worker por núcleo (16), e cada worker roda uma operação de closeout por spec in-progress (29). Cada operação lê o ledger de review que julga (cerca de 1 GB de registros) e mantém esses bytes enquanto dura.

Um perfil de heap e a RSS medida mostraram cerca de 1,6 GB por worker: 25 GB com 16 workers e 6,4 GB com 4. Não há vazamento: a memória volta ao fim do processo. O pico é o produto do paralelismo pelo que cada escopo retém. O `pose validate` já limita os seus jobs pela memória; o check não.

### Constraints

Uma escolha explícita continua valendo como dada: `POSE_CHECK_WORKERS` e um número em `machine.jobs`. A leitura dos recursos é a mesma do validate (núcleos, `MemAvailable` e limites de cgroup).

### Non-goals

Reduzir o que cada escopo retém. Isso é a correção estrutural da Fase B: a spec `pose-governance-ledgers-indexed-by-scope` e a decisão D12 da ADR `governance-reads-use-bounded-operation-scoped-views`.

## 2. Requirements

- R1: Sem escolha explícita, o check usa os núcleos limitados à memória disponível, a cerca de 2 GiB por worker, mas nunca menos de 8 workers (ou o número de núcleos, se for menor). Quando o orçamento de memória não pode ser estabelecido (cgroup não resolvido ou plataforma sem leitura), usa esse piso.
- R2: `POSE_CHECK_WORKERS` e um número em `machine.jobs` continuam sendo usados como dados, acima desse limite.
- R3: A referência da setting `machine.jobs` descreve o novo padrão do check.

## 3. Technical Plan

`checkWorkerChoice` passa a chamar `memoryBoundCheckWorkers(checkResources())`, que reusa `effectiveValidationResources` do validate. A constante `checkWorkerMemory` (2 GiB) registra a medição. O texto da setting e a página `settings.md` são regenerados.

### Artifacts
- created: .pose/specs/2026-12-13-pose-check-workers-fit-memory.md
- created: pose-mcp/internal/cli/check_workers_memory_test.go
- modified: pose-mcp/internal/cli/check_parallel.go
- modified: pose-mcp/internal/cli/check_workers_test.go
- modified: pose-mcp/internal/pose/settings.go
- modified: docs-site/docs/settings.md
- created: .pose/starts/pose-check-workers-fit-memory.json
- modified: pose-mcp/internal/cli/instance_cache_journey_test.go
- modified: pose-mcp/internal/cli/update_preview_test.go
- modified: pose-mcp/internal/cli/setup_test.go

### Delivery targets
- capability:check-workers-fit-memory module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/check_parallel.go

## 5. Decisions

- D1: 2 GiB por worker, e não 1,5 GiB como no validate. A medição deu cerca de 1,6 GB por worker, e o ledger cresce a cada rodada de review. A folga vale até a correção estrutural.
- D3: Piso de 8 workers, por decisão do operador em 2026-12-13 ("Põe pelo menos 8 workers"): abaixo disso o check fica lento demais (792 s com 4 workers), e 8 workers mediram cerca de 13 GB no pose-dist. Numa máquina com pouca memória, o piso pode passar do orçamento; quem precisa de menos usa `POSE_CHECK_WORKERS` ou um número em `machine.jobs`.
- D2: Uma escolha explícita não é limitada. Quem fixa um número assume a memória que ele exige, como no validate com `--jobs`.

## 6. Validation

### Strategy

Testes unitários com recursos simulados para cada caso de R1 e R2, mais uma mutação que remove o limite por memória e outra que ignora o `machine.jobs` fixo.

### Requirement trace
- R1 [satisfied] test:TestTheCheckWorkersFitTheAvailableMemory
- R2 [satisfied] test:TestAnExplicitCheckWorkerChoiceIsKept
- R3 [satisfied] test:TestTheSettingsPageFollowsTheRegistry

## 7. Final Report

### Execution log

- 2026-12-13: Aberta e implementada por decisão do operador ("Ambos, em etapas"): esta é a etapa imediata, e a estrutural fica para a Fase B. Medição: o `check --strict` no pose-dist chegou a 25 GB de RSS com 16 workers e a 6,4 GB com 4 workers (792 s, `POSE_CHECK_WORKERS=4`). O perfil de heap aponta `governanceReadView.readFile` e a leitura dos runs de review por escopo. Mutações: as duas falham nos testes.
- 2026-12-13: Piso de 8 workers a pedido do operador (D3); também se aplica quando o orçamento de memória é desconhecido. Mutação que remove o piso: FAIL.
- 2026-12-13: Opened and started at the operator's decision (both, in stages). check --strict on pose-dist peaked at 25 GB resident with sixteen workers and the machine ran out of memory; each closeout scope keeps the review ledger it judges, about 1.6 GB a worker. The default pool is now every core bounded at 2 GiB a worker of available memory (the validation's own reading, cgroups included), at most 4 when the budget is unknown; POSE_CHECK_WORKERS and a fixed machine.jobs are kept as given. Mutations of the bound and of the fixed choice fail the tests.
- 2026-12-13: Operator decision (D3): the memory-bound default never goes below 8 workers, or the core count where fewer; an unknown memory budget gets that floor. Mutation removing the floor fails TestTheCheckWorkersFitTheAvailableMemory.
- 2026-12-13: The batch seal refused the spec: its changed roots had no delivery declaration. Declares capability:check-workers-fit-memory with its entrypoint.
- 2026-12-13: The start record line had fallen under Delivery targets; lint-spec now passes.
- 2026-12-13: The cache journey compares three check --json outputs byte for byte; since the worker count follows available memory, two runs reported 12 and 11 workers under the full suite. The test fixes POSE_CHECK_WORKERS so the comparison covers only what the cache could change. Caught by the full suite in verify_push.
- 2026-12-13: The install final gate states the check's worker count, which follows available memory; under load preview and apply worded it 14 and 13 and the parity test failed intermittently (force-pt, force-stale). The test fixes POSE_CHECK_WORKERS. Not fixed globally in TestMain because the variable outranks machine.jobs, which other tests exercise. Reproduced with 8 concurrent copies (4 of 40 runs failed); after the fix 8 concurrent copies of every update, preview, install, gate and journey test pass 4 times each.
- 2026-12-13: TestUpdatePreviewPreservesPartialDeliveryAtFailureBoundaries failed in the round 34 prepare for the same cause as the parity test: the final gate states a worker count that follows available memory. The fixed count moves into olderInstance, which every update, setup and install fixture builds on, and the parity test's own setting is removed. Checked by a local sabotage, reverted before this commit: with the default count randomized per call, the whole cli package fails only the unit tests of the count itself.
- 2026-12-13: Batch round 34 follow-ups: F1 (the source names the floor whenever it raised the count, with its value), F2 (the reference says the unknown-memory floor is 8 or the cores where fewer; settings page regenerated), F3 (the ample-memory fixture scales with the host's cores).

### Follow-ups

- [covered: pose-governance-ledgers-indexed-by-scope] Reduzir o que cada escopo de closeout retém do ledger de review, para que a memória por worker não cresça com o ledger.
