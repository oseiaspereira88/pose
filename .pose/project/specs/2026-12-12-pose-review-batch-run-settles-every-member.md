---
slug: pose-review-batch-run-settles-every-member
status: in-progress
created_at: 2026-12-12
completed_at:
supersedes:
depends_on: pose-review-batch-runs-and-closes
remediates:
priority: 2
components: pose-mcp
task_type: fix
surface: minimal
delivers: capability:review-batch-run-settles-every-member
---

# Spec: O `pose review batch run` assenta cada membro antes de fechar ou seguir

## 1. Intent

### Goal

Cada membro de um grupo despachado pelo `pose review batch run` termina com o estado que o seu run determina. Nenhum grupo fica `done` com um membro sem conclusão, nenhum registro de um membro concluído fica fora do histórico quando outro membro fecha, e um relatório de grupo cortado nunca vira "nenhum membro rodou".

### Business value

A rodada 31 do lote do pose-dist aprovou o `pose-review-batch-runs-and-closes` com quatro follow-ups medium do revisor independente (N1001 a N1004). Cada um descreve um estado do lote que o operador encontra numa sessão comum: um status que manda finalizar sem conclusão registrada, um close bloqueado pelos registros de outro membro, um despacho repetido depois de um run concluído e uma recomendação de `run` que repete a espera de uma dependência. Pelo mérito, valem a correção. Ficam numa spec própria para que a aprovação do comportamento já revisado não volte à revisão.

### Constraints

Os estados e o formato do registro do lote continuam os de hoje. Cada correção tem um teste que reprova sem ela.

### Non-goals

Mudar a política de retry de runs não engajados, que é da spec `pose-review-batch-retries-an-unengaged-run`.

## 2. Requirements

- R1: Uma conclusão recusada deixa o grupo do membro não concluído, e o `status` não aconselha `finish` enquanto um membro não tem conclusão registrada (N1001).
- R2: Com dois membros concluídos num grupo, os registros de ambos são commitados antes de qualquer close, e nenhum outro grupo começa enquanto um close espera por eles (N1002).
- R3: Um relatório de grupo cortado no limite de captura não é lido como "nenhum membro". Os membros cujo run o ledger registra são assentados por esse run, e os outros ficam esperando, sem novo despacho (N1003).
- R4: Uma aprovação que espera uma dependência com `changes-requested` recebe a próxima ação dessa dependência, e não um `run` que repetiria a espera (N1004 e List13).

## 3. Technical Plan

Os pontos de mudança estão em `pose-mcp/internal/cli/review_batch.go`: o assentamento do grupo, o commit dos registros por membro, a leitura do relatório do despacho e a recomendação da próxima ação.

### Artifacts

- created: .pose/execution/starts/pose-review-batch-run-settles-every-member.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_parallel.go
- modified: pose-mcp/internal/cli/review_batch_refused_round21_test.go
- created: pose-mcp/internal/cli/review_batch_settlement_test.go

### Delivery targets
- capability:review-batch-run-settles-every-member module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1
- [x] R2
- [x] R3
- [x] R4

## 6. Validation

### Strategy
Um teste por requisito, cada um reprovado por uma mutação que desfaz a correção.

### Requirement trace

- R1 [satisfied] test:TestARefusedConclusionIsCommitted
- R2 [satisfied] test:TestSerialGroupCommitsBeforeFirstClose
- R3 [satisfied] test:TestTruncatedGroupUsesItsLedger
- R4 [satisfied] test:TestHeldApprovalNamesDependencyFix

## 7. Final Report

### Delivered scope

Conclusões recusadas mantêm o grupo pendente. O lote serial grava os registros antes de tentar fechar, recupera o relatório cortado pelo ledger e indica a correção da dependência. Sete testes locais passaram.

### Residual risks

Grupos já iniciados em paralelo terminam antes do assentamento. A regra de dependência cobre lotes legados.

### Execution log

- 2026-12-12: aberta a partir dos follow-ups N1001 a N1004 e List13 da rodada 31, julgados pelo mérito como correções que valem a pena.
- Rodada local 06. Conclusões recusadas mantêm o grupo pendente. O lote serial grava os registros antes de tentar fechar, recupera o relatório cortado pelo ledger e indica a correção da dependência. Sete testes locais passaram.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
