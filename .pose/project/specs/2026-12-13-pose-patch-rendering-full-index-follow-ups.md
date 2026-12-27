---
slug: pose-patch-rendering-full-index-follow-ups
status: in-progress
created_at: 2026-12-13
completed_at:
supersedes:
depends_on: pose-patch-rendering-full-index
remediates:
priority: 3
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:patch-rendering-full-index-follow-ups
---

# Spec: A identidade do change set é ligada ao patch e às entradas que o renderizam

## 1. Intent

### Goal

O id de um change set reaproveitado é conferido contra o patch, e não só contra os endpoints gravados. Um registro show/3 que já foi inseguro não volta a ser elegível. Um arquivo de atributos externo que aparece e some entre as amostras é detectado. O teste de stream que falha e o ADR passam a dizer o que o motor faz.

### Business value

A rodada 31 aprovou o `pose-patch-rendering-full-index` com dez follow-ups. Pelo mérito, cinco deles (Range15, Origin15, External15, Test15 e Docs15) valem a correção:
- Range15 deixa o artifact-check copiar um id que o index não deriva.
- Origin15 e External15 deixam um resultado "seguro" sem as entradas que o produziram.
- Test15 e Docs15 escondem esses casos.

Ficam numa spec própria para que a aprovação já revisada não volte à revisão.

### Constraints

As identidades fechadas não mudam (limite L1). Cada correção tem um teste que reprova sem ela.

### Non-goals

Reabrir as 538 substituições cobertas por L1, ou mudar a regra do show/2 coberta por L2.

## 2. Requirements

- R1: O id de um change set reaproveitado é verificado contra o patch e a lista que o derivam, e não só contra os endpoints gravados (Range15).
- R2: Um registro show/3 que já foi gravado como inseguro continua inelegível depois que a configuração que o tornou inseguro sai (Origin15).
- R3: Um arquivo de atributos externo, ou o diretório pai que falta, que aparece e some entre as amostras do host invalida o resultado. A coleta cobre a publicação (External15).
- R4: O teste do stream que falha exige o aborto com a geração antiga intacta, e não aceita um aborto precoce (Test15).
- R5: O ADR diz que a decisão 3 e o L2 retêm digests show/2 não verificados, em coerência com a decisão 5 (Docs15).

## 3. Technical Plan

As mudanças ficam em `cli/artifact_integrity.go`, no teste `index_show2_seeded_round28_test.go` e no ADR `2026-12-06-patch-rendering-full-index.md`.

### Artifacts

- created: .pose/execution/starts/pose-patch-rendering-full-index-follow-ups.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/adr/2026-12-06-patch-rendering-full-index.md
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/index_recorded_digests_test.go
- modified: pose-mcp/internal/cli/index_show2_seeded_round28_test.go
- created: pose-mcp/internal/cli/patch_inputs.go
- created: pose-mcp/internal/cli/patch_inputs_test.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/index_generation.go

### Delivery targets
- capability:patch-rendering-full-index-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4
- [x] R5

## 6. Validation

### Strategy
Um teste por requisito de código, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestTrailerRangeAndOrigin
- R2 [satisfied] test:TestTrailerRangeAndOrigin test:TestAFreshDigestReadUnderAnUnsafeRenderingIsNotReused
- R3 [satisfied] test:TestPatchExternalPublication test:TestTheReuseGuardStateSeesATransientAttributeFile
- R4 [satisfied] test:TestFailedShow3StreamPreservesGeneration
- R5 [satisfied] test:TestTheNoReuseCommandsKeepASeededShow2Set

## 7. Final Report

### Delivered scope

Base e ponta conferidas com os commits reais. Show/3 antigo requer verificação antes do reuso. Atributos externos observados até o commit da geração. Falha do stream show/3 preserva a geração. ADR ajustado para L2 e show/2.

### Residual risks

A detecção de alterações transitórias depende de metadados de diretório observáveis. A amostragem não serializa editores externos. Identidades históricas preservadas.

### Execution log

- 2026-12-13: aberta a partir dos follow-ups Range15, Origin15, External15, Test15 e Docs15 da rodada 31, julgados pelo mérito como correções que valem a pena.
- Rodada local 04. Base e ponta conferidas com os commits reais. Show/3 antigo requer verificação antes do reuso. Atributos externos observados até o commit da geração. Falha do stream show/3 preserva a geração. ADR ajustado para L2 e show/2.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
