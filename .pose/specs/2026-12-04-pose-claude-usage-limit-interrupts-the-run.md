---
slug: pose-claude-usage-limit-interrupts-the-run
status: in-progress
created_at: 2026-12-04
completed_at:
supersedes:
depends_on:
remediates:
priority: 5
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:claude-usage-limit-interrupts-the-run
---

# Spec: O limite de uso do Claude interrompe o run em vez de falhá-lo

## 1. Intent

### Goal

Um run delegado do Claude que termina porque o limite de uso foi atingido fica registrado como interrompido por `usage-limit`, com o instante de reset, como acontece com o Codex.

### Business value

Na rodada 3 da revisão em lote (2026-12-04), os 15 runs do Sonnet 5.5 bateram no limite de cinco horas. Foram registrados como `failed`, e não como interrompidos e retomáveis: o roteamento não viu o limite e não indicou a espera pelo reset. O stream do Claude informa o limite num `rate_limit_event` rejeitado, que o parser de eventos já lê, mas a classificação só olhava os padrões `limit` do perfil, e os perfis Claude não declaram nenhum.

### Constraints

Uma falha comum, sem o evento de limite, continua sendo falha.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um run Claude cujo comando falha depois de o stream relatar um limite de uso rejeitado é interrompido por `usage-limit`, com o reset do evento; sem o evento, o run continua `failed`.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_continuity_test.go
- created: .pose/specs/2026-12-04-pose-claude-usage-limit-interrupts-the-run.md

### Delivery targets
- capability:claude-usage-limit-interrupts-the-run module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_dispatch.go

## 5. Decisions
- D1: A classificação usa os eventos normalizados do formato declarado pelo perfil (`claude-stream-json`), além dos padrões `limit`: o evento é a fonte do próprio adaptador e já traz o reset.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste de unidade da classificação com um stream Claude gravado e com uma falha comum.

### Requirement trace
- R1 [satisfied] test:TestRunContinuityReadsTheClaudeRateLimitEvent

### Execution log
- 2026-12-04: os 15 runs Sonnet da rodada 3 falharam com `rate_limit_event` rejeitado no stream; a classificação agora os interrompe por `usage-limit`.

## 7. Final Report

### Delivered scope
O limite de uso do Claude interrompe o run.

### Validation
Teste de unidade.
