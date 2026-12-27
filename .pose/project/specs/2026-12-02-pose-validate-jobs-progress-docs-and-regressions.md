---
slug: pose-validate-jobs-progress-docs-and-regressions
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 8
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-validate-jobs-progress-docs-and-regressions
---

# Spec: Progresso ao vivo, documentação e regressões do `validate --jobs`

## 1. Intent

### Goal

O `pose validate` paralelo mostra o progresso dos checks em andamento, documenta o `--jobs` e ganha os testes de regressão pedidos na revisão.

### Business value

Com o paralelismo maior (`pose-machine-use-settings`), uma matriz com vários checks simultâneos fica opaca; o follow-up F3/F4 de `pose-validate-concurrent-steps` pede progresso, documentação e regressões.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-validate-concurrent-steps`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Em terminal, o validate mostra os checks em andamento e o tempo de cada; fora de terminal, nada muda.
- R2: A saída diz que `jobs` é um máximo, o que conta como executado quando um check é cancelado antes de começar, e o que `wall_seconds` cobre.
- R3: O site documenta `--jobs`.
- R4: Regressões cobrem cancelamento perto de slots e barreiras, limites de saída concorrente e a comparação com a saída serial.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-validate-jobs-progress-docs-and-regressions.json
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_concurrent_test.go
- created: pose-mcp/internal/cli/validate_jobs_progress_test.go
- created: pose-mcp/internal/cli/validate_progress.go

### Delivery targets

- capability:pose-validate-jobs-progress-docs-and-regressions module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestValidationConcurrentOutputLimits
- R2 [satisfied] test:TestValidateCancelStopsRunningChecks
- R3 [satisfied] test:TestValidateJobsFlagRefusesBadValues
- R4 [satisfied] test:TestValidateCancelStopsRunningChecks test:TestValidationConcurrentOutputLimits test:TestValidateKeepsMatrixOrderAndOutcomes

## 7. Final Report

### Delivered scope

Progresso dos checks concorrentes no terminal, explicação das métricas, documentação de --jobs e regressões de cancelamento e limites.

### Residual risks

O status é emitido no início, a cada cinco segundos e no fim. Fora do terminal a saída mantém o contrato anterior.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. Progresso dos checks concorrentes no terminal, explicação das métricas, documentação de --jobs e regressões de cancelamento e limites.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
