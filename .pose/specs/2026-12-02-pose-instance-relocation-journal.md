---
slug: pose-instance-relocation-journal
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 23
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-relocation-journal
---

# Spec: Journal de realocação único da instância

## 1. Intent

### Goal

Um journal versionado registra cada artefato movido (caminho antigo, caminho novo, digest do conteúdo, operação, commit), e a verificação histórica resolve por ele qualquer caminho gravado num registro selado.

### Business value

Bundles e runs selados guardam caminhos que os digests cobrem; arquivamento de specs e migração de layout precisam movê-los sem reescrever os registros. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Um único journal para arquivamento e migração; append-only, um arquivo por entrada nomeado pelo digest dela, para ramos diferentes se combinarem sem conflito. No layout 1 ele fica em `.pose/relocations/`; o resolvedor de caminhos o leva para `project/relocations/` no layout 2.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Toda realocação feita pelo motor grava uma entrada com identidade, caminho antigo e novo, digest e operação.
- R2: A verificação de um bundle, run ou atestação resolve um caminho antigo pelo journal quando o arquivo não está mais nele, e recusa quando o digest diverge.
- R3: Duas cópias do journal de ramos diferentes se combinam sem conflito quando tratam identidades diferentes, e conflitam quando divergem sobre a mesma.
- R4: O índice cobre o journal como insumo.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/pose/relocation_journal_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/review_bundle.go

### Delivery targets
- capability:instance-relocation-journal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/relocation_journal.go

## 5. Decisions
- D1: Uma entrada por arquivo, nomeada pelo digest de origem, destino e conteúdo: movimentos de artefatos diferentes comutam; o mesmo artefato movido para dois lugares é conflito, no registro e na resolução.
- D2: A resolução só segue o journal quando o caminho gravado não existe mais, e confere o digest do conteúdo no destino.
- D3: O primeiro leitor ligado é a conferência de transcripts de runs; os demais caminhos selados (subject de bundles, relatórios de evidência) entram pelo resolvedor de caminhos (`pose-instance-path-resolver`).
- D4: `.pose/relocations/` é classificado como governança no sujeito de revisão, como `transfers/`.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes de resolução (direta, em cadeia, conteúdo adulterado, caminho nunca movido), de conflito (registro e entrada divergente vinda de outro ramo) e da entrada do índice.

### Requirement trace
- R1 [satisfied] test:TestRelocatedPathsResolveThroughTheJournal
- R2 [satisfied] test:TestRelocatedPathsResolveThroughTheJournal
- R3 [satisfied] test:TestRelocationJournalFindsDivergentMoves
- R4 [satisfied] test:TestRelocationsAreAnIndexInput

### Execution log
- 2026-12-02: implementada no modo de gates adiados; a classificação de `.pose/relocations/` foi exigida pelo teste de diretórios do motor. A revisão e o fechamento aguardam o lote.

## 7. Final Report

### Delivered scope
O journal de realocação, sua resolução com conferência de digest e conflito, a conferência de transcripts movidos e a entrada `relocations` do índice.

### Files and modules changed
`pose-mcp/internal/pose` (journal, transcripts, índice, classificação).

### Validation executed
Os testes do journal e a suíte. Revisão e fechamento aguardam o lote.

### Residual risks
Só a conferência de transcripts resolve caminhos movidos por enquanto; os demais leitores entram pelo resolvedor de caminhos.

### Follow-ups
