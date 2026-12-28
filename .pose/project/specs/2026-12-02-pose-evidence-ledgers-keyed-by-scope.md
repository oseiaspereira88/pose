---
slug: pose-evidence-ledgers-keyed-by-scope
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision, pose-instance-layout-migrator
remediates:
priority: 17
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-evidence-kept-by-scope
---

# Spec: Evidências de revisão agrupadas por escopo e bundle

## 1. Intent

### Goal

Bundles, atestações, conclusões e runs ficam num caminho derivado do escopo e do bundle, e cada operação de escopo abre só os seus registros.

### Business value

Hoje cada operação de escopo abre as 1.782 atestações e os 1.890 bundles do pose-dist para achar os seus; no `check --strict` isso é ~um quarto da CPU (medido em 2026-12-02). O mantenedor aprovou a mudança com migração em 2026-12-02.

### Constraints

Os leitores aceitam os dois layouts durante a transição; registros selados não são reescritos; o registro de run separa o registro (consultado sempre) do transcript e dos eventos (consultados para verificar integridade). Decisão do usuário de 2026-12-16: os registros existentes migram por regra (id → bundle → diretório), com uma entrada de journal por diretório de bundle, não por arquivo. Medido em 2026-12-16 no pose-dist (`check --strict`, 8 workers): 462 s; a auditoria da read view leva 25% da CPU, os cabeçalhos de bundles 15%, os runs 12% e as atestações 11%, todos proporcionais ao total de registros e não aos do escopo. O layout 2 ainda não saiu em release (v7.4.1 é anterior), então a evidência por bundle entra nele sem barreira nova.

### Non-goals

O índice derivado em memória de `pose-governance-ledgers-indexed-by-scope` (fica para depois, se a medição pós-migração ainda justificar); `reviews/`, `review-triage/`, `parity/` e os demais registros sem bundle, que ficam em `evidence/<nome>/`.

## 2. Requirements

- R1: Numa instância do layout 2, os escritores gravam cada registro de revisão sob `.pose/evidence/<kind>/<slug>/<bundle-id>/`, onde `<kind>:<slug>` é o escopo do bundle (o de milestone ocupa dois segmentos, roadmap e milestone, cada um um slug validado): `bundle.json`, `attestations/<id>.json`, `conclusions/<run-id>.json` e `runs/<run-id>/` com `record.json`, `transcript`, `events.ndjson`, `witness.json` e `proofs/`.
- R2: A leitura de um escopo abre só o diretório do escopo; a de um bundle, só o diretório do bundle, achado por listagem de diretórios sem ler arquivos; uma leitura global continua cobrindo todos os registros.
- R3: Enquanto existirem, os diretórios antigos continuam lidos e verificados como hoje; um registro cujo cabeçalho não confere com o diretório em que está é perda de cobertura, nunca registro de outro escopo.
- R4: `pose migrate evidence --dry-run [--json] | --apply --plan-digest <digest> [--commit --spec <slug>]` move os registros antigos para o caminho por bundle, com uma entrada de journal por diretório de ledger (tipo `keyed`; decisão do usuário em 2026-12-16); um registro cujo bundle não existe aparece no plano e fica onde está; uma aplicação interrompida é retomada com o mesmo digest; com `--commit` o próprio verbo faz o commit estrutural, sem trailer de spec, e o registra no log da spec. Uma instância do layout 1 migra em dois passos, cada um com seu plano: `pose migrate layout`, que ao terminar aponta o próximo, e `pose migrate evidence` (emenda de 2026-12-17, decisão do usuário).
- R5: Um caminho antigo gravado num registro selado (o `path` da atestação, o `transcript_path` do run) é resolvido pela regra: o id leva ao diretório do bundle, cujo movimento o journal registra; nenhum selo é reescrito.
- R6: O pose-dist migra num commit próprio e, medido, os achados do `check --strict` são os mesmos e o tempo e a CPU caem.

## 3. Technical Plan

`evidence_keyed.go` tem a regra de caminho (escopo → diretório; milestone em dois segmentos) e o índice por operação (listagem de `evidence/<kind>/<slug>/<bundle-id>/`, memorizada como os ledgers). Os leitores de bundles, atestações, conclusões, runs, witnesses e provas leem o diretório por bundle e os diretórios antigos que existirem; os escritores gravam no diretório por bundle quando a instância declara o layout 2. `evidence_migration.go` planeja e aplica a migração, com checkpoint e journal, no molde de `layout_migration.go`; `resolveRelocated` ganha o passo da regra para caminhos antigos de evidência. `pose migrate evidence` fica em `cli/migrate_evidence.go`.

### Artifacts
- created: pose-mcp/internal/pose/evidence_keyed.go
- created: pose-mcp/internal/pose/evidence_keyed_test.go
- created: pose-mcp/internal/pose/evidence_migration.go
- created: pose-mcp/internal/pose/evidence_migration_test.go
- created: pose-mcp/internal/cli/migrate_evidence.go
- created: pose-mcp/internal/cli/migrate_evidence_test.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/layout_migration.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- created: .pose/execution/starts/pose-evidence-ledgers-keyed-by-scope.json
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/review_subject_classes.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/delegation_hook.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- created: pose-mcp/internal/pose/evidence_keyed_runs_test.go
- modified: pose-mcp/internal/cli/close_commit.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/pose/governance_outcomes.go
- modified: pose-mcp/internal/pose/governance_replay.go
- modified: pose-mcp/internal/pose/layout_stage.go
- modified: pose-mcp/internal/pose/review_reuse_provenance.go
- modified: pose-mcp/internal/pose/roadmaps.go
- created: pose-mcp/internal/cli/evidence_keyed_consumers_test.go
- created: pose-mcp/internal/pose/evidence_keyed_consumers_test.go
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: tests/journeys/install-and-upgrade.sh
- modified: pose-mcp/internal/pose/git_worktree_reads_test.go
- modified: pose-mcp/internal/cli/commit.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/spec.go

### Delivery targets
- capability:review-evidence-kept-by-scope module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/migrate_dryrun.go

## 4. Tasks

- [x] R1-R3: regra de caminho, índice, leitores e escritores
- [x] R4-R5: migração e resolução pela regra
- [x] R6: migrar o pose-dist e medir
- [ ] Revisão e fechamento em lote

## 5. Decisions
- D1: Os registros de antes migram pela regra (o id leva ao diretório do bundle), com uma entrada de journal por diretório de ledger, e nenhum selo é reescrito. Decidido pelo usuário em 2026-12-16.
- D2: Uma migração estrutural é commitada pelo próprio verbo (`--commit --spec`), sem trailer de spec, e registrada no log da spec. Decidido pelo usuário em 2026-12-16.
- D3: Uma instância do layout 1 migra em dois passos, layout e depois evidência, cada um com seu plano e digest. Decidido pelo usuário em 2026-12-17.

## 6. Validation

### Strategy

Cada requisito tem um teste que falha sem a mudança, e os mutantes da regra, do filtro por escopo, da perda de cobertura e da resolução morrem. R6 é medido no pose-dist, com o mesmo motor antes e depois da migração e o mesmo número de workers.

### Requirement trace

- R1 [satisfied] layout-2 writers keep every review record under its bundle's directory, published in d81a20fb2 and d637b355f; check:test (TestEvidenceRecordOfNamesEveryRecordAndNothingElse, TestTheReadersOfEveryRecordReadThoseKeptByScope)
- R2 [satisfied] a scope read lists only its own directory, a read by id uses an index built per operation from listings, and a scope judges only its own continuations (3f8db9563); check:test (TestTheReadersOfEveryRecordReadThoseKeptByScope, TestAScopeJudgesOnlyItsOwnContinuations)
- R3 [satisfied] the ledger directories of before are still read and verified; a record under another scope or bundle is a coverage loss; check:test (TestTheReadersOfEveryRecordReadThoseKeptByScope)
- R4 [satisfied] pose migrate evidence previews, applies by digest, resumes, lists and leaves an unplaced record, journals once per ledger, commits itself with --commit, and the layout apply names this second step; check:test (TestTheKeyedMigrationMovesResumesAndKeepsTheApproval, TestAnUnplacedRecordStaysAndIsListed, TestTheKeyedMigrationNeedsLayoutTwo, TestMigrateEvidencePreviewsAppliesAndLeavesTheUnplaced, TestTheLayoutApplyNamesTheEvidenceStep)
- R5 [satisfied] a path a sealed record recorded resolves by the rule once the journal holds its ledger's move, also in the delivery graph; no seal is rewritten; check:test (TestTheRuleWaitsForTheJournalAndAResumeRecordsOnce, TestAKeyedEntryLeadsOnlyIntoTheKeyedTree, TestTheKeyedMigrationMovesResumesAndKeepsTheApproval)
- R6 [satisfied] pose-dist migrated in 7744a35f0 (12782 records, 1 left, 6 journal entries), logged in d8343cb68; check --strict --no-reuse with 8 workers and the same engine: 1382 s and 2717 s CPU before, 997 s and 1198 s CPU after, both SUCCESS with the same single warning; history-check SUCCESS in 9.9 s; check:measure (pose check --strict --no-reuse --cpu-profile)

## 7. Final Report


### Delivered scope
Rascunho: nada entregue ainda.

### Execution log
- 2026-12-16: started — baseline check --strict on pose-dist 462 s (8 workers); read-view audit 25% of CPU, bundle headers 15%, runs 12%, attestations 11%, all proportional to the whole ledger. User decision: existing records migrate by rule, one journal entry per bundle directory.
- 2026-12-16: R1-R3 for bundles and attestations — readers take .pose/evidence/<kind>/<slug>/<bundle-id>/ beside the ledger directories of before (a scope read lists its own directory; a read by id uses an index built per operation from directory listings); a record kept under another scope or bundle, a stray entry and a bundle under two scopes are losses; a new bundle starts its keyed directory behind keyedEvidenceWrites (off until every path consumer knows the layout) and an attestation goes where its bundle is; keyed evidence is classified derived-evidence. Fixed on the way: approvalAnchorPrecedesRecord found the record's addition only under its current path, so after the layout migration it read the migration commit (07ebcf7d8) as every old bundle's addition; it now takes the oldest addition under every spelling. go test pose, cli, mcpserver green; mutants 10/10 killed.
- 2026-12-16: Runs (record, transcript, events, witness, proofs) and conclusions are kept in the directory of their bundle; a scope reads only its own runs, and the provenance of a run no longer reads every run. pose history-check takes recorded moves and the keyed spelling: on pose-dist it went from 8824 false violations to 0. The keyed migration (PlanEvidenceMigration/ApplyEvidenceMigration) moves every record by its id into its bundle's directory, with a checkpoint that resumes, leaves and lists records whose bundle is unknown, and records one keyed journal entry per ledger directory; a path a sealed record recorded resolves by the rule once the journal holds its ledger's move. Keyed writes stay off until every path consumer knows the layout. Mutants: 17 killed; 2 removed as redundant (a destination Lstat the resolution already does, a journal check the idempotent publication already does).
- 2026-12-16: Every consumer of an evidence path reads the records kept by scope: the close (record paths, inventory, own outputs, checkpoint validation, verdict cache catalogue), governance stats and replay, roadmap latest bundles (now reading only the wanted scopes' keyed bundles), reuse reservations, doctor, review batch sealing steps, history-check and delegate. EvidenceRecordOf classifies a path in either layout; an attestation is found by id through an index built once per operation instead of one Lstat per bundle. New bundles of a layout-2 instance are now kept by scope. pose migrate evidence --dry-run|--apply --plan-digest previews and applies the keyed migration; layout staging lists sources in groups of 512 instead of one git process per move. Mutants: 18 killed.
- 2026-12-16: The publish validation of d81a20fb2 failed twice: the embedded dist had drifted from POSE.md, and the install journey committed the onboarding attestation from the attestations ledger while a layout-2 instance now keeps it with its bundle. The journey adds whichever exists; POSE.md names the evidence tree without a literal path a fresh install does not have yet, and its witness and proof passages name where a run's records are kept now; the scaffold is regenerated. POSE_JOURNEYS=1 journey and the embedded-dist test pass.
- 2026-12-16: Publish validation of d637b355f failed once on TestReadOnlyIndexToleratesAnAtomicallyReplacedIndex: TempDir cleanup found .git not empty because the goroutine replacing the index was signalled to stop but not waited for, and could write its swap file while the directory was removed. The test now waits for it. It passed 30 runs before the change and 10 after; the failure is a race in the test, unrelated to the evidence layout.
- 2026-12-16: pose migrate evidence committed 7744a35f0d45 (plan sha256:80cb64148b160476580d4e6c6fe88e36f740c410862f93356d6b4797b21b46cc): 12782 record(s) moved, 1 left where they are, 6 journal entr(ies)
- 2026-12-17: slice 4: keyed scan cache (deadlock-free), migrate evidence --commit; a scope judges only its own continuations; the delivery graph follows the keyed rule; pose-dist check --strict --no-reuse 1382s -> 997s, both SUCCESS
- 2026-12-17: R4 amended by user decision: a layout-1 instance migrates in two steps, and the layout apply names pose migrate evidence; requirement trace R1-R6, decisions D1-D3 and delivery target recorded

2026-12-27 — 25 testes localizados aprovados também com detector de corridas para R1–R5. R6 mantém a medição histórica de d8343cb68. Nenhum repositório real foi migrado nesta validação.
