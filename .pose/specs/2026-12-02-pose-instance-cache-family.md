---
slug: pose-instance-cache-family
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-path-resolver
remediates:
priority: 25
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-cache-family
---

# Spec: Família cache/ fora do Git

## 1. Intent

### Goal

Gerações de índice, projeções regeneráveis, resultados de validação não canônicos, memos do runtime e o veredito reaproveitado ficam em `.pose/cache/`, ignorado pelo Git, e as entradas editáveis de `indexes/` vão para `governance/`.

### Business value

Hoje `indexes/` mistura entradas do operador com projeções regeneráveis (45 MiB só em `generations/`), e regenerar o diretório apaga configuração. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nada em `cache/` é autoridade: apagar a família inteira só custa recomputar.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A pasta de cache se mantém fora do Git em qualquer projeto, por um `.gitignore` próprio com `*` criado com ela, sem editar o `.gitignore` do projeto.
- R2: `validation-matrix.json`, `module-metadata.json` e `extensions.lock.json` são lidos de `governance/` no layout novo, e o conjunto publicado do índice de `index/` (ADR `instance-layout-by-purpose`).
- R3: Apagar `.pose/cache/` e rodar `pose index` e `pose check` dá o mesmo resultado.
- R4: Resultados de validação citados por selos (`results_path`) continuam versionados em `delivery/`.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/wizard.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json

### Delivery targets
- capability:instance-cache-family module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/instance_layout.go

## 5. Decisions
- D1: A pasta se ignora a si mesma, como `review-private` já faz, em vez de o scaffold e o update editarem o `.gitignore` do projeto.
- D2: O primeiro escritor é o registro do veredito reaproveitado; os demais (histórico de gerações, results não canônicos, memos) passam a usar `EnsureInstanceCache` quando migrarem para o layout 2.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste da pasta fora do `git status`; a medição de `pose-closeout-verdict-reused-by-input-digest` (apagar o cache leva ao resultado do oráculo); a resolução das entradas editáveis para `governance/` no layout 2.

### Requirement trace
- R1 [satisfied] test:TestTheInstanceCacheIsUntracked
- R2 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout
- R3 [satisfied] check:test
- R4 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout

### Execution log
- 2026-12-02: as leituras de `validation-matrix.json` e `module-metadata.json` que restavam como literais (validate carry, wizard, entradas do índice) passaram pelo resolvedor; a trava caiu para 351 literais. A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
`EnsureInstanceCache`, o registro do veredito nela, e as entradas editáveis do índice resolvidas para `governance/` no layout 2.

### Files and modules changed
`pose-mcp/internal` (resolvedor, cache, validate carry, wizard, índice).

### Validation executed
Testes do resolvedor e da pasta de cache. Revisão e fechamento aguardam o lote.

### Residual risks
Nenhum conhecido.

### Follow-ups
