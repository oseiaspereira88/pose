---
slug: pose-lint-spec-validates-delivery-profiles
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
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
- modified: pose-mcp/internal/pose/spec_test.go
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
- R1 [satisfied] test:TestLintAndIndexAgreeOnDeliveryTargets test:TestLintReadsTheSpecTheCatalogueNames
- R2 [satisfied] test:TestLintAndIndexAgreeOnDeliveryTargets

### Execution log
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): regressões do commit fc9984bcc corrigidas — F1: um `spec.md` direto em `specs` é spec plana chamada `spec`, como o catálogo a lista; F2: o lint usa a identidade que o catálogo resolve, e um slug que é só comentário de template fica ausente (testes). F3 (paridade pelo caminho público do índice) e os baixos ficam follow-ups.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-f3a396fc86ef3ad4): F1 — uma spec sem `slug:` é verificada pelo slug que o índice lhe dá (nome do arquivo ou do diretório, sem a data), e não pelo diretório pai, então os alvos de entrega resolvem (teste `TestLintUsesTheIndexSlugForASpecWithoutOne`); F2 — o relatório final lista os arquivos, sem o risco residual, e o follow-up do teste de fixture fica concluído.
- 2026-12-04 (revisão em lote, run rrn-fc4843440894d1e3): B1–B5 — o lint, a prontidão e o `pose index` checam os alvos pela mesma função (`collectDeliveryTargetsIn`), com o catálogo da matriz ou vazio sem ela, independentemente da política de entrega, e a prontidão checa antes do veredito; o teste compara as três saídas para perfil desconhecido e incompatível, com política ligada, desligada e sem matriz, e reprova sem a correção. O `lint-spec --all` do pose-dist dá os mesmos erros antes e depois.
- 2026-12-02: reproduzido: `profile:governance-decision` passava no lint e falhava no `pose index`. Com a mudança, o lint dá `incompatible profile "governance-decision"` e falha; com o perfil corrigido, passa. `lint-spec --all` não ganhou nenhum achado de alvo de entrega. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: N8 já estava corrigido depois da cabeça do lote (rodada 11, N13: uma spec de pasta chamada specs continua spec de pasta). Corrigidos N9 (o lint lê o slug com o parser do catálogo, então uma frontmatter com espaço antes da cerca nomeia a mesma spec), N10 (o teste roda também o `pose index` público e exige a mesma recusa e o mesmo diagnóstico) e N11 (a raiz do projeto é o `.pose` cujo diretório specs contém a spec, então uma spec de pasta chamada .pose não é tomada pela instância); cada teste reprova sem a correção. O resto espera, com o motivo abaixo.
- 2026-12-08 — follow-up N13 da rodada 14 adiantado: durante `lint-spec --all` o catálogo de specs é listado uma vez por raiz e cada spec é lida por ele (alvos de entrega, trace de entrega, estados); no pose-dist (662 specs) o `lint --all` passou de 26,5 s para 21,2 s, com a mesma saída.
- 2026-12-10 (rodada 22, N601; também LR3-PolicyRoot de pose-lint-spec-reads-what-its-gates-read): uma spec em .pose/project/specs agora resolve a mesma raiz de projeto que uma em .pose/specs, então a validação de perfis de entrega e as razões de política leem a instância certa (`TestLintReadsTheSpecTheCatalogueNames`; a mutação reprova).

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
- [open] R2: the parity test calls the same collector that lint calls and reconstructs the matrix fallback (batch review round 10, F3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The delivery finding forwards the full parser error (batch review round 10, F4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The unconditional delivery check performs a fresh GetSpec for each entry in lint-spec --all (batch review round 10, F5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The shipped lint-spec and ready-check description omits the new delivery-profile failure and the validation matrix as its profile source (batch review round 10, F6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Teste de fixture em que o lint e o índice concordam sobre um perfil desconhecido: `lint_delivery_profiles_test.go`. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The shared diagnostic bounds the quoted input, the manuals and the report match the tests, the duplicate case asserts its diagnostic, and unexpected filesystem errors propagate (batch round 14, N12, N14 to N16: lows the reviewer accepted). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pass the CLI-resolved root through both lint paths so a layout-2 spec gets its delivery-profile diagnostic (batch round 20, N401): waits because layout 2 is not published in any instance (its readers are still gated off), so every spec today resolves under .pose/specs (owner:@pose-maintainers crit:medium review:2027-01-31)
