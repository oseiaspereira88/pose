---
slug: pose-release-package
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-engine-core-package-and-import-rule
remediates:
priority: 33
components: pose-mcp
task_type: refactor
delivers: capability:release-package
surface: standard
---

# Spec: Pacote de release e changelog

## 1. Intent

### Goal

Release, changelog, manifestos de pacote e publicação formam um pacote próprio.

### Business value

Release soma ~2,3 mil linhas no `Store` e mais em `internal/cli`. Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento: saídas da CLI e do MCP, índices e bundles re-selados ficam idênticos byte a byte aos do motor anterior, comparados no pose-dist.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A lógica de release e changelog mora no pacote, fora de `internal/cli`.
- R2: A CLI e o MCP usam os casos de uso tipados.
- R3: O teste de imports cobre o pacote.

## 3. Technical Plan

### Artifacts

- modified: pose-mcp/internal/cli/release_lifecycle.go
- created: pose-mcp/internal/release/check.go
- created: pose-mcp/internal/release/prepare.go
- created: pose-mcp/internal/release/prepare_test.go
- modified: pose-mcp/internal/pose/release_recovery.go
- created: pose-mcp/internal/release/journal.go
- created: pose-mcp/internal/release/journal_test.go
- created: pose-mcp/internal/release/cut.go
- created: pose-mcp/internal/release/cut_test.go
- modified: pose-mcp/internal/pose/release_selection.go
- created: .pose/execution/starts/pose-release-package.json
- modified: pose-mcp/internal/pose/changelogs.go
- modified: pose-mcp/internal/pose/changelog_policy.go
- modified: pose-mcp/internal/pose/release_lifecycle.go
- modified: pose-mcp/internal/cli/changelog_fill.go
- modified: pose-mcp/internal/cli/release_manifests.go
- created: pose-mcp/internal/release/changelog.go
- created: pose-mcp/internal/release/notes.go
- created: pose-mcp/internal/release/manifests.go
- created: pose-mcp/internal/release/release_test.go
- created: pose-mcp/internal/release/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md

### Delivery targets
- capability:release-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 cobre política de categorias, formatação, notas, versões, checksums e manifestos de pacote sem publicar releases. R2 compara leituras pela CLI e MCP e testa os adaptadores. R3 executa a guarda de imports.

### Execution log

2026-12-28 · Continuidade 13. A leitura integral do diário de eventos passou a release. TestReadJournalInterruptedPublication verifica deslocamento, linha vazia, corrupção e cauda sem terminador sem expor histórico parcial. Passaram release com race e testes de eventos e recuperação em pose. Permanecem no adaptador a validação estrita e os efeitos do corte. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. InspectInventory, Inventory.Commit e Check.Gaps centralizam a retomada, o recibo e a escolha entre corte preparado e tag histórica. TestCutResume e TestCheckReleaseInputs passaram sob race em fixtures locais. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. Record coordena deduplicação, projeção, revalidação e publicação do diário de eventos. TestRecordJournal cobre repetição, conflito e falha na publicação com dados sintéticos. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — R1 e R2. SelectCut separa a fila mantendo a ordem e os
fragmentos externos que entram no digest. O adaptador resolve e autoriza
os membros antes da seleção. Quatro testes passaram. Cinco comparações
com 1b6ee1223 em fixture Git isolada de dois fragmentos. O plano da fila,
de uma spec e das duas retornou 0 nas duas versões. Membro ausente e
duplicata retornaram 1. Saídas e erros idênticos, árvore limpa ao final.
Nenhuma preparação ou publicação.

Extraídos precedência semântica, digest e notas com contratos declarados,
política de categorias, fragmentos, checksums e renderização Homebrew/WinGet.
A leitura MCP de changelog já entra pelo Store e agora usa o tipo e a
projeção do pacote. As sessões stdio antes e depois coincidiram nos 307195
bytes de initialize, tools/list e pose_get_changelog. Sem release. O corte,
a verificação de tags e a publicação ainda passam pelos adaptadores.

### Requirement trace

- R1 [deferred-integration: faltam integração da seleção de entradas e operações de tag] test:TestReleaseRendering test:TestReleaseCutMembership test:TestCutResume test:TestCheckReleaseInputs
- R2 [deferred-integration: restam adaptadores de plano e tag] test:TestGetChangelogUnreleasedAndReleases
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
