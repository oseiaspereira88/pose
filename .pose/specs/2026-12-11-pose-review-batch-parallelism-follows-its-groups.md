---
slug: pose-review-batch-parallelism-follows-its-groups
status: done
created_at: 2026-12-11
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-batch-runs-groups-in-parallel
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:review-batch-parallelism-follows-groups
---

# Spec: O paralelismo do lote pode seguir o número de grupos

## 1. Intent

### Goal

`review.batch_parallel_groups` aceita também o valor `groups`: o run despacha todos os grupos em que o lote foi dividido ao mesmo tempo, sem que alguém precise escolher um número fixo.

### Business value

O número de grupos muda a cada rodada, conforme a divisão do lote. Um teto fixo ou deixa grupos esperando ou fica acima do necessário. O usuário pediu, em 2026-12-11, que o teto pudesse acompanhar a divisão.

### Constraints

`--parallel <n>` continua só reduzindo o teto. Um teto acima do número de grupos despacha todos e termina, sem falha. Um lote sem grupos despacha um por vez. Nenhuma outra palavra é aceita.

### Non-goals

Limitar o paralelismo pela cota do revisor. O motor já para de despachar ao primeiro limite de uso.

## 2. Requirements

- R1: Com `review.batch_parallel_groups=groups`, `pose review batch run` despacha até o número de grupos do lote ao mesmo tempo, no mínimo um; `--parallel` reduz esse número; outra palavra é recusada pelo `pose settings set`.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-11-pose-review-batch-parallelism-follows-its-groups.md
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/parallel_specs.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_parallel.go
- modified: pose-mcp/internal/cli/review_batch_parallel_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/pose/settings_enum_or_int_test.go
- modified: pose-mcp/internal/cli/validate_machine_jobs_test.go
- created: pose-mcp/internal/pose/settings_null_round28_test.go
- created: pose-mcp/internal/cli/review_batch_parallel_groups_run_test.go

### Delivery targets
- capability:review-batch-parallelism-follows-groups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [x] Valor `groups` na setting e resolução pelo número de grupos (R1)
- [x] Manual, tradução e referência da CLI

## 5. Decisions
- D1: O valor é resolvido no run, com o número de grupos do lote preparado, e não na preparação.

## 6. Validation

### Strategy
O teste da setting cobre `groups` com 7 grupos, com nenhum grupo, reduzido por `--parallel` e uma palavra recusada. A mutação que ignora o número de grupos reprova o teste.

### Requirement trace
- R1 [satisfied] test:TestTheBatchParallelismIsBoundedByTheSetting test:TestBatchGroupsAreDispatchedUpToTheParallelism

## 7. Final Report

### Delivered scope
2026-12-11: `review.batch_parallel_groups` aceita `groups`.

### Execution log
- 2026-12-11: caso de teto maior que os grupos (8 vagas, 3 grupos) coberto, a pedido do usuário.
- 2026-12-11: spec aberta a pedido do usuário, junto com a subida do teto de 4 para 8 na rodada 26.
- 2026-12-11 (rodada 27, F1): review.batch_parallel_groups era um inteiro JSON, e quem o lia recusava número entre aspas; ao virar enum-ou-inteiro, uma string "3" passava. A leitura de um enum-ou-inteiro aceita string só para as palavras permitidas e número só como número JSON (o escritor já grava assim). TestAnEnumOrIntSettingRefusesAQuotedNumber; a mutação que aceita qualquer string reprova.
- 2026-12-11: a suíte completa reprovou TestValidateAppliesMachineJobsFromTheProject, que ainda esperava " 2 " aceito como 2; desde F1 (rodada 27) um número dentro de string é recusado e o valor é posto de lado. A expectativa segue a decisão.
- 2026-12-12: Round 28 GroupsMachineJobsCompatibility: the quoted-number refusal of enum-or-int settings no longer applies to machine.jobs, whose earlier contract read " 2 " as two workers; review.batch_parallel_groups still refuses it. The validate fixture asserts the earlier success again.
- 2026-12-12: Round 28 GroupsNullDiagnostic: settingText reports JSON null as null instead of letting it decode into an empty string.
- 2026-12-12: Round 28 GroupsRunCoverage: a command-level run with review.batch_parallel_groups=groups and one member per group records a parallelism equal to its groups, and --parallel 1 lowers it; passing a wrong count at the run's call site fails the test.
- 2026-12-13: Batch round 34 follow-up N801Isolation: the lowered subtest no longer leaves reviewBatchParallel at 1 for later runs in the binary.
