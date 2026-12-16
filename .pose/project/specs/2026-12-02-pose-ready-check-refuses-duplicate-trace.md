---
slug: pose-ready-check-refuses-duplicate-trace
status: done
created_at: 2026-12-02
completed_at: 2026-12-08
supersedes:
depends_on:
remediates:
priority: 9
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:ready-check-refuses-trace-errors
---

# Spec: O ready-check recusa trace duplicado

## 1. Intent

### Goal

O `lint-spec --ready-check` recusa uma spec cujo rastreio de requisitos tem mais de uma linha para o mesmo requisito, como o `pose close` já recusa.

### Business value

Hoje o trace duplicado passa no ready-check e só falha no `pose close`, depois de uma rodada inteira de revisão (lacuna anotada em 2026-12-01).

### Constraints

O ready-check já reunia as regras do DoR e retornava antes das checagens do trace, que o lint comum e o `close` aplicam. Implementada no modo de gates adiados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O ready-check recusa os erros de trace que o close recusa (entrada duplicada, disposição inválida, entrada malformada) e as entradas de requisitos não declarados, com as mensagens do parser do close.
- R2: Um teste prova que ready-check e close concordam para o mesmo documento.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/cli/lint_trace_diagnostic_test.go
- modified: pose-mcp/internal/cli/lintspec.go
- created: pose-mcp/internal/cli/ready_check_trace_test.go

### Delivery targets
- capability:ready-check-refuses-trace-errors module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/lintspec.go

## 5. Decisions
- D1: O ready-check usa o mesmo `ParseRequirementTrace` do close, sem exigir cobertura completa (que só vale no fechamento).

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste com trace duplicado, órfão e disposição inválida, e com trace limpo; `lint-spec --all --ready-check` no pose-dist antes e depois.

### Requirement trace
- R1 [satisfied] test:TestReadyCheckRefusesWhatTheCloseoutRefuses
- R2 [satisfied] test:TestReadyCheckRefusesWhatTheCloseoutRefuses

### Execution log
- 2026-12-04 (revisão em lote, rodada 3, run rrn-66e8dbd99cb9ced3): B1 — o diagnóstico do parser chega ao achado limitado a 300 caracteres e sem caracteres de controle, com o motivo e o requisito primeiro (teste).
- 2026-12-04 (revisão em lote, run rrn-fcb1c2509d704f0a): B1 — a prontidão passa ao parser o documento cru, como o fechamento, porque remover comentários duas vezes podia montar um que escondia uma entrada; B2 — o teste compara a prontidão com o portão real do fechamento (`RequirementTraceCloseoutBlockers`), inclusive com um trace malformado e o caso do comentário montado, que reprova sem a correção.
- 2026-12-02: reproduzido no pose-dist: um trace duplicado passava no `--ready-check` e falhava no lint comum. Depois da mudança, `lint-spec --all --ready-check` dá o mesmo resultado de antes (nenhuma spec existente passa a reprovar). A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
O ready-check recusa os erros de trace que o close recusa.

### Files and modules changed
`pose-mcp/internal/cli/lintspec.go` e o teste.

### Validation executed
O teste e a comparação no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
Nenhum conhecido.

### Follow-ups
