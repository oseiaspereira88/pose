---
slug: pose-instance-layout-migrator-follow-ups
status: in-progress
created_at: 2026-12-12
completed_at:
supersedes:
depends_on: pose-instance-layout-migrator
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:instance-layout-migrator-follow-ups
---

# Spec: O migrador de layout cobre os casos que a rodada 31 apontou

## 1. Intent

### Goal

A migração de layout mantém o modo dos arquivos que reescreve, cobre as regras de ignore com glob de colchetes, conclui com um diretório `indexes` vazio, reconcilia o temporário de uma declaração que caiu no meio, trata a inclusão de `layout_version` como mudança do plano e, ao retomar, compara a origem e não só os bytes finais.

### Business value

A rodada 31 aprovou o `pose-instance-layout-migrator` com treze follow-ups. Seis deles (M14Mode, M14Glob, M14Empty, M14Temp, M14Project e M14Source) são defeitos que um projeto comum encontra ao migrar, sem nenhum processo concorrente: permissões perdidas, cobertura perdida, publicação interrompida, resíduo recusado, plano desatualizado e edição sobrescrita. Pelo mérito, valem a correção. Ficam numa spec própria para que a aprovação do migrador já revisado não volte à revisão.

### Constraints

O formato do plano e do checkpoint continua o de hoje. Cada correção tem um teste que reprova sem ela.

### Non-goals

As corridas com outro processo do mesmo usuário (M14Rename, M14Open e M14Journal), que dependem de algo plantado dentro de `.pose` durante a execução do próprio operador.

## 2. Requirements

- R1: `project.json` e o `.gitignore` reescritos mantêm o modo que tinham (M14Mode).
- R2: Uma regra de ignore com glob de colchetes, como `/[.]pose/review-runs/`, conta para a cobertura dos arquivos movidos (M14Glob).
- R3: Um diretório `indexes` vazio é limpo, e a publicação não para nele (M14Empty).
- R4: Um `.project.json.*.tmp` deixado por uma queda antes do rename da declaração é reconciliado, e não recusado (M14Temp).
- R5: Acrescentar `layout_version: 1` a uma declaração existente muda a entrada do plano (M14Project).
- R6: Ao retomar, a migração compara a origem de cada movimento além dos bytes finais e recusa uma edição que coincida com o resultado aprovado (M14Source).

## 3. Technical Plan

As mudanças ficam em `pose-mcp/internal/pose/layout_migration.go`.

### Artifacts

- created: .pose/execution/starts/pose-instance-layout-migrator-follow-ups.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- created: pose-mcp/internal/pose/layout_followups_test.go
- modified: pose-mcp/internal/pose/layout_migration.go

### Delivery targets
- capability:instance-layout-migrator-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4
- [x] R5
- [x] R6

## 6. Validation

### Strategy
Um teste por requisito, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestMigrationPublicationModes
- R2 [satisfied] test:TestMigrationBracketIgnore
- R3 [satisfied] test:TestMigrationEmptyIndexes
- R4 [satisfied] test:TestMigrationDeclarationResidue
- R5 [satisfied] test:TestMigrationExplicitVersionInput
- R6 [satisfied] test:TestMigrationResumeIgnoreSource

## 7. Final Report

### Delivered scope

Preservação de permissões, detecção de padrões de ignore, limpeza de indexes vazio e temporários da publicação, vínculo à declaração original e verificação do ignore ao retomar movimentos. 23 testes locais passaram.

### Residual risks

A retomada após todos os movimentos aceita o ignore final da própria publicação. Concorrência externa fora do escopo.

### Execution log

- 2026-12-12: aberta a partir dos follow-ups M14Mode, M14Glob, M14Empty, M14Temp, M14Project e M14Source da rodada 31, julgados pelo mérito como correções que valem a pena.
- Rodada local 05. Preservação de permissões, detecção de padrões de ignore, limpeza de indexes vazio e temporários da publicação, vínculo à declaração original e verificação do ignore ao retomar movimentos. 23 testes locais passaram.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
