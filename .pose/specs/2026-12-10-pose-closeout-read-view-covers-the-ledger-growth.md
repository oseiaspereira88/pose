---
slug: pose-closeout-read-view-covers-the-ledger-growth
status: done
created_at: 2026-12-10
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:closeout-read-view-covers-the-ledger-growth
completed_at: 2026-12-10
---

# Spec: Manter o plano de fechamento auditável com o ledger de revisão atual

## 1. Intent

### Goal
Permitir que o plano de fechamento leia a instância pose-dist inteira com frescor `current`, com limites explícitos por operação.

### Business value
Na rodada 23, os 11 escopos aprovados sem outro bloqueio não fecharam. O plano de cada um esgotou as 50.000 observações e leu frescor `unknown`, e o close passou a esperar um revisor para uma aprovação que `pose review verify` dava como `ready-to-close`. O ledger tem 2.453 runs, a instância tem 13.705 arquivos, e o plano precisa de 50.945 observações.

### Constraints
Preservar a cobertura da árvore, o orçamento total entre roots, os limites independentes de bytes e o bloqueio de operações com insumos desconhecidos.

### Non-goals
Limitar o crescimento do ledger, que é o trabalho da spec 17 (ledgers de evidência por escopo).

## 2. Requirements

- R1: Captura, auditoria e reverificação admitem até 150.000 observações por operação, contando entradas de diretório retidas, e 48 MiB de metadados.
- R2: Uma operação acima de qualquer limite mantém o frescor `unknown` e não autoriza transição.
- R3: Os planos de fechamento da rodada 23 leem frescor `current` contra a instância medida, sem pular checagens de árvore, política ou insumos federados.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-10-pose-closeout-read-view-covers-the-ledger-growth.md
- created: .pose/reports/closeout-read-view-ledger-growth.json
- modified: .pose/adr/2026-11-03-governance-reads-use-bounded-operation-scoped-views.md
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/governance_read_view_integration_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:closeout-read-view-covers-the-ledger-growth module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

A captura, a auditoria e a verificação de provas usam a mesma constante. Uma listagem de diretório repetida na mesma operação é servida da primeira e não é cobrada de novo.

## 5. Decisions

### Decision D1
- Date: 2026-12-10
- Basis: R1, R2, R3
- Decision: Recalibrar o teto para 150.000 observações e 48 MiB de metadados na emenda de 2026-12-10 da ADR governance-reads-use-bounded-operation-scoped-views.
- Rationale: A medição dá 50.945 observações. O novo teto é cerca de três vezes isso, e o de metadados cresce na mesma proporção (7,3 MiB em 50.000 observações).
- Consequences: Uma operação pode reter até 100.000 registros a mais. O teto não acompanha o crescimento do ledger; quem limita o que um escopo lê é a spec 17.

## 6. Validation

### Strategy

| Cenário | Comando ou check | Resultado esperado |
| --- | --- | --- |
| Fronteira da captura e da auditoria | `go test ./internal/pose -run TestGovernanceReadViewObservationLimit -count=1` | A observação do limite entra e a seguinte é recusada. |
| Corpus real | `pose close spec:pose-machine-use-settings --plan --json` no worktree do lote 23 | Read view `current`, com 50.945 observações. |

### Requirement trace

- R1 [satisfied] test:TestGovernanceReadViewObservationLimit
- R2 [satisfied] test:TestGovernanceReadViewObservationLimit
- R3 [satisfied] evidence:manual <Medição registrada em .pose/reports/closeout-read-view-ledger-growth.json.>

### Known gaps
O teto não prediz o volume de rodadas futuras: o ledger continua crescendo até a spec 17.

## 7. Final Report

### Execution log
- 2026-12-10: medido no worktree do lote 23 e corrigido. A memoização da listagem de diretórios por operação entra junto e não muda a contagem medida.
- 2026-12-10 (rodada 24, R3Corpus): o relatório passou a registrar os 11 escopos, com o corpus fixado (lote 20261210T034142-619bc682, base 3525b24c e head 14cba159) e o commit de close de cada um. A equivalência é que um close só transiciona quando o plano lê frescor `current` (R2: acima de qualquer limite fica `unknown` e não autoriza), e o passo de close roda as checagens de árvore, política e insumos federados. Cada commit de close prova um plano `current` contra a instância medida. As duas medições diretas de antes continuam no relatório.

### Follow-ups
- [open] Bound what one scope's closeout reads by keying evidence ledgers by scope: waits for spec 17, which owns it (owner:@pose-maintainers crit:medium review:2027-01-31)
