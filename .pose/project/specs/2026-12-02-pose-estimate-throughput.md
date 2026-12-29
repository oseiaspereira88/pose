---
slug: pose-estimate-throughput
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-spec-phase-events
remediates:
priority: 21
components: pose-mcp
task_type: feature
delivers: surface:estimate-throughput
surface: standard
---

# Spec: Previsão de prazo por ritmo, com rodadas de revisão modeladas

## 1. Intent

### Goal

`pose estimate <escopo>` dá P50 e P85 para implementação pronta e para entrega aceita, por Monte Carlo sobre o ritmo histórico, modelando o número de rodadas de revisão pela distribuição medida do projeto.

### Business value

No pose-dist, o número de rodadas (1 a 26 por escopo) move a data mais que o tamanho da spec. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Mostra amostra, cobertura e o que mudou desde a previsão anterior; uma spec sem histórico comparável usa a distribuição do projeto e é sinalizada. Simulação por grafo e pergunta inversa ficam fora.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose estimate` aceita projeto, roadmap e milestone, e usa o trabalho comprometido e suas dependências como recorte padrão.
- R2: O resultado traz P50 e P85 para os dois marcos, a data de referência, o tamanho da amostra e a cobertura.
- R3: Uma calibração retroativa recria previsões passadas e compara os percentis com as entregas observadas.
- R4: A saída diz o que mudou desde a previsão anterior por escopo, ritmo ou rodadas.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-estimate-throughput.json
- created: pose-mcp/internal/pose/estimate.go
- created: pose-mcp/internal/pose/estimate_test.go
- created: pose-mcp/internal/cli/estimate.go
- created: pose-mcp/internal/cli/estimate_test.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md

### Delivery targets
- surface:estimate-throughput module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy

R1 cobre recorte do projeto, roadmap, milestone e dependências. R2 compara amostras semanais incluindo semanas sem entregas, cobertura ausente e distribuição empírica de rodadas. R3 usa recorte temporal sem dados futuros. R4 compara apenas resumos compatíveis fornecidos pelo operador. As fixtures não publicam previsões.

### Execution log

2026-12-28 · Continuidade 13. Teste com dois checkouts troca um membro mantendo o tamanho do roadmap e do marco e impede pontuar o substituto na previsão original. Estimate e Calibration passaram. De 6f39abff2 a 3a97c048f houve 19/91 implementações observadas no projeto e 0/13 no roadmap de capacidades e no marco thin-adapters, sem aceitações observadas. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Cada uma das 12 origens é classificada como comparável, sem observação ou sem previsão válida. A CLI expõe os denominadores em texto e JSON. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. TestCalibrationWeeklyOrigins cobre origens semanais, períodos ociosos e observações futuras. Na base 6f39abff2, estimate project observou 601 specs históricas, 369 amostras de implementação e 138 de aceitação. Foram avaliadas 11 e seis origens, respectivamente. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. R3 e R4. A opção
--previous-checkout permite reconstruir o recorte sem JSON salvo.
Exige checkout limpo, projeto declarado, ancestral verificado e relógio
do commit. Confere as duas revisões ao terminar. TestEstimateFromCheckout
reproduz entrada de trabalho depois do corte e recusa árvore alterada.
Datas ausentes continuam desconhecidas. A história local sobrevivente
pode omitir eventos e incluir correções retrospectivas.

2026-12-28 — R3 e R4. A previsão anterior fornecida preserva o conjunto de
membros. O JSON só compara percentis com todas as datas observadas até o
corte. Ainda faltam cortes sem captura prévia. Reproduzida perda de
distribuições distintas com médias iguais. Digests dos multiconjuntos
semanais e de rodadas preservam frequências e semanas ociosas. Arquivos
legados continuam comparáveis pelas médias.

2026-12-27 — Estimador semanal com semanas vazias, 1000 simulações, capacidade
de revisão em rodadas e distribuição do projeto explicitada. O escopo project
usa in-progress e dependências. Marcos explícitos também incluem drafts.
Primeira execução em roadmap real expôs after com referência a spec misturada
a marcos locais. Corrigido e coberto por fixture. Não há projeção por grafo.
Os cortes retrospectivos usam o histórico sobrevivente e a próxima observação,
não a composição integral de cada fila histórica. A previsão anterior é
fornecida explicitamente, sem persistência oculta.

### Requirement trace

- R1 [satisfied] test:TestEstimateCommitted test:TestEstimateMilestoneAfter
- R2 [satisfied] test:TestEstimateWeekly
- R3 [deferred-integration: falta reconstruir a composição histórica do escopo] test:TestEstimateWeekly test:TestEstimatePriorComposition
- R4 [deferred-integration: falta verificar séries históricas sem digests] test:TestEstimatePrevious test:TestEstimateDistributionShape

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
