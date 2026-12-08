---
slug: pose-index-batched-reads-keep-the-individual-allowance
status: draft
created_at: 2026-12-08
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: 
---

# Spec: As leituras em lote do índice preservam a reserva das leituras individuais

## 1. Intent

### Goal

A leitura em lote dos commits com trailer, a pré-busca de listas de caminhos e o retorno às leituras individuais dividem o teto compartilhado sem que um consuma a reserva de que o outro depende, e uma falha de uma spec nunca vira falha global de orçamento.

### Business value

A rodada 14 (N1 a N4) mostrou que, perto do teto, um lote grande ou uma pré-busca especulativa pode esgotar o orçamento e fazer o índice falhar onde a leitura sequencial passaria.

### Constraints

O teto total não aumenta. A saída do índice é idêntica à leitura sequencial.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A leitura em lote reserva, antes de começar, a parte do teto que as leituras individuais de reserva precisam, e só usa o resto.
- R2: A pré-busca de listas de caminhos fica dentro do que o resolvedor sequencial usaria, e leituras especulativas contam no bloco corrente.
- R3: Uma falha de leitura de uma spec é reportada para essa spec, nunca como falha de orçamento do índice.
- R4: Com um teto reduzido, o coletor real produz a mesma publicação que a leitura sequencial, inclusive depois de uma falha por spec.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-index-batched-reads-keep-the-individual-allowance.md
- modified: pose-mcp/internal/cli/index_batched_reads.go
- modified: pose-mcp/internal/cli/artifact_integrity.go

### Delivery targets

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3
- [ ] R4

## 5. Decisions
- D1: D1: Reserva explícita no orçamento, em vez de prioridade implícita por ordem de chamada.

## 6. Validation

### Strategy
Teste com o coletor real sob teto reduzido: lote grande seguido de retorno às individuais, e paridade da publicação depois de uma falha por spec.

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
