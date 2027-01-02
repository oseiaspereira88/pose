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
- modified: pose-mcp/internal/cli/changelog_fill_test.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/release_lifecycle_test.go
- removed: pose-mcp/internal/cli/release_restore_round33_test.go
- modified: pose-mcp/internal/cli/release_review_regression_test.go
- removed: pose-mcp/internal/cli/release_rollback_retract_test.go
- modified: pose-mcp/internal/cli/release_surface_coverage_test.go
- modified: pose-mcp/internal/cli/release_withdraw.go
- modified: pose-mcp/internal/cli/release_withdraw_test.go
- removed: pose-mcp/internal/cli/rename_exclusive_darwin.go
- removed: pose-mcp/internal/cli/rename_exclusive_linux.go
- removed: pose-mcp/internal/cli/rename_exclusive_other.go
- removed: pose-mcp/internal/cli/rename_exclusive_windows.go
- modified: pose-mcp/internal/cli/update_preview_composition_test.go
- modified: pose-mcp/internal/core/README.md
- created: pose-mcp/internal/core/residual.go
- modified: pose-mcp/internal/pose/followup_routing.go
- modified: pose-mcp/internal/pose/release_candidate.go
- created: pose-mcp/internal/pose/release_check.go
- modified: pose-mcp/internal/pose/release_evidence_replay.go
- modified: pose-mcp/internal/pose/release_manifest_integrity.go
- modified: pose-mcp/internal/pose/release_sufficiency.go
- modified: pose-mcp/internal/pose/release_version_source.go
- modified: pose-mcp/internal/pose/release_version_source_test.go
- modified: pose-mcp/internal/pose/residual_dimensions.go
- modified: pose-mcp/internal/pose/strict_json_test.go
- created: pose-mcp/internal/release/audit.go
- created: pose-mcp/internal/release/audit_test.go
- created: pose-mcp/internal/release/candidate.go
- created: pose-mcp/internal/release/cycle.go
- created: pose-mcp/internal/release/fragments.go
- created: pose-mcp/internal/release/fragments_test.go
- created: pose-mcp/internal/release/manifest.go
- created: pose-mcp/internal/release/model.go
- created: pose-mcp/internal/release/model_test.go
- created: pose-mcp/internal/release/preview.go
- created: pose-mcp/internal/release/replay.go
- created: pose-mcp/internal/release/version_source.go
- created: pose-mcp/internal/release/withdraw.go
- modified: README.md
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json

### Delivery targets
- capability:release-package module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R1, R2
- `internal/release` guarda o modelo, as regras e a ordem dos diagnósticos; `internal/pose` liga esses casos de uso a Git, arquivos governados e chaves SSH em `ReleaseChecks`, `ReleasePlans`, `ReleaseWrites` e `ReleaseHistory`. A seleção de membros do corte segue no adaptador porque consulta specs, roadmaps, fechamento e federação, que são de outros pacotes.

### Decision D2
- Basis: R1
- `ResidualDimensions` e `FollowupRoute` foram para `internal/core`: o manifesto os congela e um pacote de capacidade não importa outro nem o adaptador.

## 6. Validation

### Strategy

R1 cobre política de categorias, formatação, notas, versões, checksums e manifestos de pacote sem publicar releases. R2 compara leituras pela CLI e MCP e testa os adaptadores. R3 executa a guarda de imports.

### Execution log

- self-review: at=2027-01-01T15:29:09Z session=same passes=2 findings=3 fixed=3 stop=clean

2027-01-01 · A CLI deixou de decidir sobre releases. `ReleaseChecks` responde a check, notas,
retirada, backfill e auditoria; `OpenNext` responde ao próximo ciclo. O pacote ganhou a auditoria
dos cortes e tags (`Audit`), a testemunha de adoção (`Adoption`), a retirada, o ciclo, o livro de
fragmentos devidos, a prévia das notas, o modelo, a validação do manifesto, o replay dos eventos com
porta de chaves, a fonte de versão e o julgamento do candidato. Saíram da CLI funções de rollback e
de renomeação exclusiva que só os testes chamavam: o preparo do corte usa `RenameNoReplace` e
TestCutResume desde a continuidade 12. Achados da autorrevisão, corrigidos: a exceção do leitor JSON
estrito ainda apontava o arquivo antigo; o modelo usava literal posicional de um tipo que mudou de
pacote; a primeira fixture de comparação tinha política inválida e não chegava a preparar o corte.

2027-01-01 · Comparação do binário de 8a697dd3e com o novo em duas fixtures Git gêmeas: 173
comandos, 0 diferenças, normalizados hora, caminho da fixture e hashes que derivam da hora. Cobrem
fila pendente, preparo, corte ultrapassado, retirada, tag, notas alteradas, inventário perdido,
política perdida, sem Git, e o ciclo são de tagged a verified com open-next.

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

- R1 [satisfied] test:TestAuditJudgesCutsAndTags test:TestAdoptionWitness test:TestWithdrawalBar test:TestNextCycleAndBackfill test:TestFragmentsOwing test:TestPreviewNotes test:TestManifestHoldsItsOwnDigest test:TestCandidateGaps test:TestReplayHoldsRolesToTheirKeys test:TestReleaseRendering test:TestReleaseCutMembership test:TestCutResume test:TestCheckReleaseInputs
- R2 [satisfied] test:TestGetChangelogUnreleasedAndReleases test:TestReleaseCheckAnswersForAPreparedSnapshotAndRefusesUnderStrict test:TestAPassedCutCanBeWithdrawnOnce test:TestChangelogFillWritesWhatTheCheckWarnsAbout
- R3 [satisfied] test:TestCoreDirection

## 7. Final Report

### Delivered scope
Regras, modelo e diagnósticos de release e changelog em `internal/release`; CLI e MCP entram por casos de uso tipados. Sem mudança de saída. Falta a revisão e o fechamento em lote.
