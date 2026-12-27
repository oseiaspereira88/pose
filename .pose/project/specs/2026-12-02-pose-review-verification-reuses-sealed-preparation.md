---
slug: pose-review-verification-reuses-sealed-preparation
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: 
remediates:
priority: 43
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-review-verification-reuses-sealed-preparation
---

# Spec: A verificação de revisão não reconstrói a preparação do bundle

## 1. Intent

### Goal

A verificação proporcional confere o bundle selado contra os insumos atuais sem refazer a preparação inteira do bundle.

### Business value

Reconstruir a preparação em cada escopo é ~17% da CPU do `check --strict`. Recomendação de desempenho de 2026-12-02, medida no pose-dist com `pose check --timings`, perfil de CPU e um `git` de fachada.

### Constraints

Nenhum veredito muda: um insumo diferente do selado continua invalidando.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A verificação compara os digests dos insumos selados com os atuais sem montar um bundle novo.
- R2: Um insumo alterado continua produzindo o mesmo achado de antes.
- R3: A medição mostra o ganho no `check --strict`.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-review-verification-reuses-sealed-preparation.json
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_bundle_test.go
- modified: pose-mcp/internal/pose/review_operation_view.go

### Delivery targets

- capability:pose-review-verification-reuses-sealed-preparation module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestSealedVerificationUsesCurrentInputs
- R2 [satisfied] test:TestReviewBundleSealIsAtomicIdempotentAndDetectsSubjectChange test:TestReviewTreeSnapshotRejectsDrift
- R3 [satisfied] test:TestReviewBundleSemanticProjectionAndDerivedChangesDoNotStale

## 7. Final Report

### Delivered scope

A verificação compara a identidade dos insumos atuais, preserva a linhagem e materializa a preparação em caso de divergência para explicar o delta. Compartilha o status do worktree com reconferência final. No Harne8 o check --strict passou de 65,555 s para 46,256 s na primeira comparação cumulativa, com os mesmos 126 erros após ordenação.

### Residual risks

Medição inclui as otimizações de histórico da frente. Não isola o efeito da separação de insumos. Ambos os comandos retornaram 1.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. A verificação compara a identidade dos insumos atuais, preserva a linhagem e materializa a preparação em caso de divergência para explicar o delta. Compartilha o status do worktree com reconferência final. No Harne8 o check --strict passou de 65,555 s para 46,256 s na primeira comparação cumulativa, com os mesmos 126 erros após ordenação.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
