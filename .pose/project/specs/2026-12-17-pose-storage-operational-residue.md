---
slug: pose-storage-operational-residue
status: draft
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-review-private-placement, pose-reclaims-its-own-leftovers
priority: 7
components: pose-mcp
task_type: feature
delivers: capability:storage-operational-residue
surface: standard
---

# Spec: Resíduos de execução e privacidade local

## 1. Intent

### Goal
Identificar checkpoints terminais e resíduos privados elegíveis e impedir que novos fechamentos deixem lixo.

### Business value
Dois checkpoints continuam presentes depois do fechamento. A máquina também preserva logs e sessões cuja propriedade precisa ser demonstrada.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não remover uma sessão retomável, roubar locks pela idade, purgar tentativas ou incluir material privado em relatório compartilhado.

## 2. Requirements

- R1: Distinguir checkpoint em uso, retomável, inválido e terminal. Revalidar o fechamento sem depender da existência do checkpoint e verificar referências e proprietário sob trava.
- R2: Ao concluir, remover somente o checkpoint da própria operação verificada. Falha de limpeza mantém o veredito e apresenta uma ação de recuperação idempotente.
- R3: Aplicar limites de rotação de logs por bytes e término, protegendo processos vivos, sessões compartilhadas, continuações pendentes e itens de propriedade incerta. Reportar apenas totais de classes privadas.
- R4: Oferecer candidatos históricos ao planejador comum. Tratar os dois casos de outubro como fixtures sanitizadas sem modificar os registros reais.

## 3. Technical Plan

### Affected areas
Unificar sinais do closeout, do supervisor e do coletor de temporários com a decisão de posicionamento privado. Separar a remoção que pertence ao próprio produtor da triagem retrospectiva.

### Artifacts
- created: pose-mcp/internal/pose/storage_residue.go
- created: pose-mcp/internal/pose/storage_residue_test.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/review_run_continuity.go

### Delivery targets
- capability:storage-operational-residue module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Criar fixtures dos checkpoints e das sessões.
- [ ] Integrar finalização e detecção de sobras.
- [ ] Verificar que um crash não altera a conclusão.

## 5. Decisions

Somente o proprietário conhecido pode liberar um recurso. Inatividade aparente não comprova término.

## 6. Validation

### Strategy
Simular falha após o close, PID reutilizado, máquina remota, execução concorrente, sessão compartilhada e arquivo trocado por link. Comparar closeout-check e artifact-check antes e depois e confirmar a preservação do follow-up.

### Deterministic checks
Execute `pose lint-spec pose-storage-operational-residue --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
Proposta de trabalho. A aceitação depende dos critérios e ensaios acima.
