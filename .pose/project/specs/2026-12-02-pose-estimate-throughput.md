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
- created: pose-mcp/internal/pose/estimate_replay.go
- modified: pose-mcp/internal/pose/flow_operations.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/project/changelogs/unreleased/pose-estimate-throughput.md

### Delivery targets
- surface:estimate-throughput module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R3
- A calibração lê specs e roadmaps da revisão que a linha principal tinha em cada semana, direto do Git. Exigir um checkout por semana passada impedia repetir doze cortes. O `--previous-checkout` continua para comparar com um ponto escolhido.

### Decision D2
- Basis: R3
- Um percentil só é pontuado quando o intervalo possível da conclusão cai todo de um lado dele. Assim um membro sem data não vira acerto nem erro, e um membro ainda aberto depois do prazo conta como atraso.

## 6. Validation

### Strategy

R1 cobre recorte do projeto, roadmap, milestone e dependências. R2 compara amostras semanais incluindo semanas sem entregas, cobertura ausente e distribuição empírica de rodadas. R3 usa recorte temporal sem dados futuros. R4 compara apenas resumos compatíveis fornecidos pelo operador. As fixtures não publicam previsões.

### Execution log

- self-review: at=2027-01-01T12:49:24Z session=same passes=2 findings=2 fixed=2 stop=clean

2027-01-01 · R3. `--calibrate` refaz a previsão do escopo inteiro em doze origens semanais, com os membros que o Git tinha em cada uma e treino só até aquela data. Cobre os dois layouts da instância e specs divididas.

2027-01-01 · R4. Uma previsão salva sem digests é comparada pela distribuição quando a evidência de hoje reproduz amostra, semanas e média dela. Se não reproduz, a comparação usa médias e `comparison` diz isso.

2027-01-01 · R2. Uma spec com rastreio concluído e sem data de implementação contava como trabalho restante. Não conta mais na previsão atual.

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
- R3 [satisfied] test:TestEstimateCalibrationReplaysTheCatalogue test:TestScoreReplay test:TestCalibrationWeeklyOrigins test:TestEstimatePriorComposition
- R4 [satisfied] test:TestEstimatePrevious test:TestEstimateDistributionShape test:TestEstimateRestoresMissingDigests test:TestEstimateHistoricalScopeReplacement

## 7. Final Report

### Delivered scope
`pose estimate` dá P50 e P85 para implementação e aceite. Diz o que mudou desde a previsão anterior e, com `--calibrate`, quanto as previsões passadas do mesmo escopo acertaram.

### Residual risk
As amostras dependem das datas que sobreviveram no histórico, e o último commit da spec antes da revisão data a implementação na falta de evento próprio. Neste repositório, a calibração de 2027-01-01 mostra previsões otimistas: 4 de 7 implementações dentro do P50 e 5 de 7 dentro do P85, e nenhum aceite dentro dos percentis, com as revisões separadas adiadas de propósito.
