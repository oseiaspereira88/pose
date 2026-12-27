---
slug: pose-review-gitlink-stores-are-bounded-at-admission
status: in-progress
created_at: 2026-12-11
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components: pose-mcp # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type: bugfix # optional: feature | bugfix | refactor — a key of taskTypes in .pose/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface: minimal # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: Stores privados de gitlink limitados na admissão

## 1. Intent

### Goal
Cada limite dos stores privados de gitlink (bytes de tree, entradas de metadados, integridade dos controles) é cobrado na admissão, antes da verificação recursiva, e os fixtures exercitam o caminho real.

### Business value
A rodada 26 deixou limites cobrados tarde ou só em parte: a listagem de folhas não limita os bytes de trees sem folhas, o teto de entradas de metadados privados não é cobrado na admissão, a integridade da administração privada é conferida só em parte antes da verificação recursiva, e a guarda de índice do Git antigo inspeciona repositórios aninhados não relacionados. Esses achados foram adiados na rodada 26 com motivo próprio; esta spec os reúne para que não fiquem só como follow-ups.

### Constraints
Nenhum contrato público muda; os limites e prazos existentes continuam valendo.

### Non-goals
Mudar o formato dos stores privados.

## 2. Requirements

- R1: A listagem de folhas limita os bytes serializados de trees sem folhas (GL14-TreeBytes).
- R2: O teto de entradas de metadados privados é cobrado na admissão (GL14-StoreEntries, GL14-Duplicate).
- R3: A integridade completa da administração privada é estabelecida antes da verificação recursiva (GL14-StoreControls).
- R4: A guarda de índice do Git antigo inspeciona só os repositórios aninhados que o sujeito sela (GL14-IndexScope).
- R5: Fixtures exercitam o remédio do índice e a preservação da geração, o lançamento do adaptador (não só a reserva) e a diferença entre tamanho por stat e bytes lidos (GL14-IndexFixture, GL14-LaunchFixture, GL14-InventoryFixture).

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-review-gitlink-stores-are-bounded-at-admission.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/git_snapshot_integrity_test.go
- modified: pose-mcp/internal/pose/git_no_lazy_fetch_guard_test.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- created: pose-mcp/internal/pose/gitlink_administration.go
- modified: pose-mcp/internal/pose/gitlink_store_admission_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_dispatch_gitlinks.go

### Delivery targets

## 6. Validation

### Strategy

Testes locais em repositórios Git temporários.

### Requirement trace

- R1 [satisfied] test:TestGitlinkLeaflessTreeAdmission test:TestALeaflessSubtreeIsCounted
- R2 [satisfied] test:TestAPrivateStoreIsChargedBeforeTransfer test:TestGitlinkAdministration
- R3 [satisfied] test:TestGitlinkAdministration test:TestReviewDispatchMaterializesSealedGitlinks
- R4 [satisfied] test:TestNoLazyFetchGuardFollowsNestedGitlinksAndFailsClosed
- R5 [satisfied] test:TestIndexInAPartialCloneStopsWithItsRemedy test:TestAnExpiredSetupNeverLaunchesTheReviewer test:TestAControlFileIsChargedByTheBytesRead

## 7. Final Report

### Delivered scope

Exercitados os limites de admissão já existentes com trees sem folhas e objetos reais. Recusa de duplicatas antes de transferência e inventário completo da administração privada antes de verificar o checkout. Inspeção do índice limitada aos gitlinks declarados e seus descendentes.

### Residual risks

A verificação compara observações antes e depois do adaptador. Não autentica processos sob o mesmo usuário. O comportamento de Git antigo foi simulado pela guarda de versão.

### Execution log

- 2026-12-11: aberta como rascunho a partir do rejulgamento por mérito dos follow-ups da rodada 26.
- Rodada local 04. Exercitados os limites de admissão já existentes com trees sem folhas e objetos reais. Recusa de duplicatas antes de transferência e inventário completo da administração privada antes de verificar o checkout. Inspeção do índice limitada aos gitlinks declarados e seus descendentes.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
