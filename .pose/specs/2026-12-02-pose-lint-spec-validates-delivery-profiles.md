---
slug: pose-lint-spec-validates-delivery-profiles
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-ready-check-refuses-duplicate-trace
remediates:
priority: 47
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:lint-validates-delivery-targets
---

# Spec: O lint-spec recusa um perfil de entrega desconhecido

## 1. Intent

### Goal

O `lint-spec` (e o `--ready-check`) recusa um alvo de entrega cujo `profile:` o motor não conhece, com a mesma mensagem que o `pose index` dá.

### Business value

Em 2026-12-02 uma spec com `profile:governance-decision` passou no `lint-spec` e só falhou no `pose index`, depois de commitada e publicada, deixando a `main` com o índice desatualizado.

### Constraints

O conjunto de perfis válidos vem da mesma fonte que o índice usa.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O lint recusa um perfil desconhecido ou incompatível com o tipo do alvo, com a mensagem do índice.
- R2: Um teste prova que lint e índice concordam para o mesmo alvo.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/cli/lint_slug_path_test.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/cli/surface_check.go
- created: pose-mcp/internal/cli/lint_delivery_profiles_test.go

### Delivery targets
- capability:lint-validates-delivery-targets module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/lintspec.go

## 5. Decisions
- D1: O lint chama o mesmo `ValidateDeliveryTargets` e o mesmo carregador de perfis que o índice e o `surface-check`, em vez de manter uma lista própria.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Reprodução no pose-dist com o perfil que escapou; `lint-spec --all` antes e depois.

### Requirement trace
- R1 [satisfied] test:TestLintAndIndexAgreeOnDeliveryTargets
- R2 [satisfied] test:TestLintAndIndexAgreeOnDeliveryTargets

### Execution log
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-f3a396fc86ef3ad4): F1 — uma spec sem `slug:` é verificada pelo slug que o índice lhe dá (nome do arquivo ou do diretório, sem a data), e não pelo diretório pai, então os alvos de entrega resolvem (teste `TestLintUsesTheIndexSlugForASpecWithoutOne`); F2 — o relatório final lista os arquivos, sem o risco residual, e o follow-up do teste de fixture fica concluído.
- 2026-12-04 (revisão em lote, run rrn-fc4843440894d1e3): B1–B5 — o lint, a prontidão e o `pose index` checam os alvos pela mesma função (`collectDeliveryTargetsIn`), com o catálogo da matriz ou vazio sem ela, independentemente da política de entrega, e a prontidão checa antes do veredito; o teste compara as três saídas para perfil desconhecido e incompatível, com política ligada, desligada e sem matriz, e reprova sem a correção. O `lint-spec --all` do pose-dist dá os mesmos erros antes e depois.
- 2026-12-02: reproduzido: `profile:governance-decision` passava no lint e falhava no `pose index`. Com a mudança, o lint dá `incompatible profile "governance-decision"` e falha; com o perfil corrigido, passa. `lint-spec --all` não ganhou nenhum achado de alvo de entrega. A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
O lint valida módulo, entrypoint e perfil dos alvos de entrega como o índice.

### Files and modules changed
`pose-mcp/internal/cli/lintspec.go`, `pose-mcp/internal/cli/surface_check.go`, `pose-mcp/internal/pose/spec.go` e os testes `lint_delivery_profiles_test.go` e `lint_slug_path_test.go`.

### Validation executed
Reprodução e comparação no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
Nenhum conhecido: o teste de fixture compara o lint com o índice num perfil desconhecido.

### Follow-ups
- [done] Teste de fixture em que o lint e o índice concordam sobre um perfil desconhecido: `lint_delivery_profiles_test.go`. (owner:@pose-maintainers crit:low review:2027-01-31)
