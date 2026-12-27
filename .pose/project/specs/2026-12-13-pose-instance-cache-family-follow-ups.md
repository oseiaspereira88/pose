---
slug: pose-instance-cache-family-follow-ups
status: in-progress
created_at: 2026-12-13
completed_at:
supersedes:
depends_on: pose-instance-cache-family
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:pose-instance-cache-family-follow-ups
---

# Spec: A família cache/ fica robusta a corrida, timeout e aliases

## 1. Intent

### Goal

Corrigir os follow-ups que a rodada 32 deixou na aprovação de `pose-instance-cache-family`, sem reabrir a spec aprovada.

### Business value

A rodada 32 aprovou `pose-instance-cache-family` com 7 follow-ups (Lock17, Glob17, Migration17, View17, Recreate17, Trace17 e Timeout17). Julgados pelo mérito, todos valem a correção em a família `cache/`: são defeitos de correção, de diagnóstico ou de cobertura. Ficam numa spec própria para que a aprovação já revisada não volte à revisão.

### Constraints

Cada correção tem um teste que reprova sem ela.

### Non-goals

Mudar os requisitos já aprovados de `pose-instance-cache-family`.

## 2. Requirements

- R1: Um alias do projeto fora do worktree não esconde o `.git` físico: a descoberta do Git que falha não autoriza um lock local paralelo ao lock comum de um escritor saudável (Lock17).
- R2: O padrão `.pose/bi[n]/` não bloqueia a prévia antes da isenção do cache quando só `bin` muda (Glob17).
- R3: O build de prontidão que publica o layout 2 inclui no inventário o relatório rastreado da raiz, para a leitura seguinte da policy não recusá-lo (Migration17).
- R4: Um subdiretório de entrega com link para a governança não passa pela confinação do projeto nem pelo prefixo léxico (View17).
- R5: Apagar o cache entre a inicialização e o `MkdirAll` não o recria sem o curinga, e o rename não expõe `bin` ao Git antes do checkpoint (Recreate17).
- R6: Os testes de rastreio do R4 provam o mapeamento positivo, `results` incluído (Trace17).
- R7: A sonda do diretório comum roda com prazo, para um Git travado não impedir a espera de 30 s pelo lock nem o diagnóstico (Timeout17).

## 3. Technical Plan

As mudanças ficam no código citado por cada follow-up, com os testes ao lado.

### Artifacts

- created: .pose/execution/starts/pose-instance-cache-family-follow-ups.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- created: pose-mcp/internal/pose/cache_followups_test.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/layout_migration.go
- created: pose-mcp/internal/pose/layout_report.go
- modified: pose-mcp/internal/pose/relocation_journal.go

### Delivery targets
- capability:pose-instance-cache-family-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4
- [x] R5
- [x] R6
- [x] R7

## 6. Validation

### Strategy
Um teste por requisito de código, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestLockThroughExternalProjectAlias
- R2 [satisfied] test:TestCacheOnlyGlobMigration
- R3 [satisfied] test:TestTrackedRootReportMigration
- R4 [satisfied] test:TestDeliveryResultsViewConfinement
- R5 [satisfied] test:TestMigrationCacheDisappearsBeforeRename
- R6 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout test:TestDeliveryResultsAreNeverInTheCache
- R7 [satisfied] test:TestCommonDirectoryProbeDeadline

## 7. Final Report

### Delivered scope

Descoberta física e limitada do Git, glob do cache, migração do relatório rastreado da raiz, confinação na visão da operação, revalidação antes do rename e rastreio positivo de results. Nove testes focais passaram.

### Residual risks

Relatório regular da raiz com destino livre. Havendo um movimento da pasta results inteira, a prévia orienta a incorporar o arquivo antes de migrar. A sonda do Git tem prazo de três segundos.

### Execution log

- 2026-12-13: aberta a partir dos follow-ups Lock17, Glob17, Migration17, View17, Recreate17, Trace17 e Timeout17 da rodada 32, julgados pelo mérito como correções que valem a pena.
- Rodada local 05. Descoberta física e limitada do Git, glob do cache, migração do relatório rastreado da raiz, confinação na visão da operação, revalidação antes do rename e rastreio positivo de results. Nove testes focais passaram.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
