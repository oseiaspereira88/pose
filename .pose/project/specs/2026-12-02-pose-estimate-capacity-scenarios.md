---
slug: pose-estimate-capacity-scenarios
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-estimate-throughput, pose-flow-policy-settings
remediates:
priority: 39
components: pose-mcp
task_type: feature
delivers: surface:estimate-capacity-scenarios
surface: standard
---

# Spec: Cenários de capacidade e pergunta inversa no pose estimate

## 1. Intent

### Goal

`pose estimate` simula o grafo de entrega com vagas por papel (implementadores, revisores), dependências e a política de fluxo, e responde à pergunta inversa ("que capacidade reduz o prazo em N%").

### Business value

O PO quer saber onde vale acrescentar capacidade. Proposta do briefing `.pose/reports/2026-11-30-pose-delivery-scale-briefing.md` (consolidado em 2026-12-02).

### Constraints

Só depois de calibrada a previsão por ritmo; cenários com concorrência sem histórico são marcados como cenário, não previsão.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `--implementers` e `--reviewers` simulam o grafo restante com as rodadas modeladas.
- R2: `--reduce-by <N%>` busca a menor capacidade adicional que atinge a meta no mesmo percentil, ou diz que não há.
- R3: A saída aponta as atividades que mais frequentemente determinam a data.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-estimate-capacity-scenarios.json
- created: pose-mcp/internal/forecast/capacity.go
- created: pose-mcp/internal/forecast/capacity_test.go
- created: pose-mcp/internal/forecast/search.go
- modified: pose-mcp/mirror-packages.txt
- created: pose-mcp/internal/forecast/README.md
- modified: pose-mcp/ARCHITECTURE.md
- modified: README.md
- created: pose-mcp/internal/pose/estimate_capacity.go
- created: pose-mcp/internal/pose/estimate_capacity_test.go
- modified: pose-mcp/internal/pose/estimate.go
- modified: pose-mcp/internal/pose/estimate_test.go
- modified: pose-mcp/internal/pose/flow_operations.go
- modified: pose-mcp/internal/pose/spec_phases.go
- modified: pose-mcp/internal/cli/estimate.go
- modified: pose-mcp/internal/cli/estimate_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/project/changelogs/unreleased/pose-estimate-capacity-scenarios.md

### Delivery targets
- surface:estimate-capacity-scenarios module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 5. Decisions

### Decision D1
- Basis: R1
- Uma capacidade é chamada de previsão só se o projeto manteve aquela concorrência por ao menos um vigésimo do tempo ocupado nas últimas 52 semanas. O pico de um instante não conta, nem correções simultâneas, que podem ser só espera. Fora disso a saída diz cenário.

### Decision D2
- Basis: R1
- As durações são tempo corrido dos registros, com ociosidade, e a correção ocupa a vaga de implementador do fim de uma rodada até o começo da seguinte. Uma revisão em grupo ocupa na simulação uma vaga por spec. As duas escolhas puxam a data para mais tarde.

### Decision D3
- Basis: R2
- A busca supõe que uma vaga a mais nunca atrasa o percentil, e toda resposta é uma capacidade que foi simulada. Todas as capacidades veem os mesmos sorteios.

## 6. Validation

### Strategy

R1 confere a simulação com durações fixas, em que a data se calcula à mão, para dependências, vagas, rodadas e cada política de fluxo. R2 compara a busca com a enumeração de todas as capacidades em casos pequenos, e cobre a meta inalcançável. R3 confere a cadeia que determina a data em casos de resposta conhecida. A CLI e o JSON são exercitados sobre uma instância sintética, e o resultado é lido neste repositório.

### Execution log

- self-review: at=2027-01-02T02:39:54Z session=same passes=2 findings=3 fixed=3 stop=clean

2027-01-02 — A autorrevisão corrigiu três pontos. O pico de concorrência
chegava a 41 implementadores porque contava correções paradas. Uma spec aceita
e ainda não fechada voltava para revisão na simulação. A busca devolvia uma
capacidade sem simulá-la antes.

2027-01-02 — Neste repositório, com duas vagas de implementação e uma de
revisão, o aceite sai em 2027-04-07 no P50 e 2027-04-20 no P85. A previsão
semanal dá 2027-02-13 e 2027-03-20. Um implementador a mais corta 30%. As
correções decidem a data, e a espera é quase toda por implementador. A
calibração feita antes mostrou a previsão semanal otimista no aceite.

2027-01-02 — A suíte completa passou, exceto TestProductionMirrorPackages, que
pedia o pacote novo em mirror-packages.txt. A lista foi corrigida e o teste
passou.

### Requirement trace

- R1 [satisfied] test:TestSimulateByHand
- R2 [satisfied] test:TestReduceMatchesEnumeration
- R3 [satisfied] test:TestDriversNameTheChain

## 7. Final Report

### Delivered scope
`pose estimate` simula o grafo restante com vagas por papel, procura a menor capacidade adicional para uma meta e nomeia as atividades que mais decidem a data.

### Residual risk
O modelo por grafo não tem calibração própria contra o passado. A saída traz a previsão semanal ao lado para comparação.
