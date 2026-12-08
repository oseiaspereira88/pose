---
slug: pose-inventory-reads-share-one-allowance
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

# Spec: As leituras de inventário dividem um único orçamento

## 1. Intent

### Goal

Toda leitura do inventário de revisão numa operação (ledger, tentativas, recibos, continuações, proveniência, transcripts, memo de replay) é cobrada de um único orçamento compartilhado, e uma leitura repetida do mesmo objeto não paga de novo.

### Business value

A rodada 14 mostrou orçamentos paralelos: o histórico começa um novo de 256 MiB para recibos (ledger F1), continuação e proveniência ainda usam 32 MiB (F2), transcripts são lidos duas vezes com orçamentos independentes (N710), a relocação faz hash antes da admissão (N704) e o memo de replay retém diretórios sem cobrar (verdict N18). O total pode passar do limite declarado, e um leitor menor pode reportar histórico incompleto abaixo dele.

### Constraints

O limite total não aumenta. O resultado de uma operação dentro do limite é o mesmo de hoje.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma operação tem um contador de bytes de inventário, criado pelo coordenador e passado a todo leitor; nenhum leitor cria orçamento próprio.
- R2: Um objeto já lido na operação é servido do memo sem nova cobrança, e o memo cobra o que retém.
- R3: Um leitor que esgota o orçamento reporta histórico incompleto com o mesmo sentinela tipado, inclusive em erro fatal de inventário.
- R4: Testes com orçamento reduzido mostram que a soma das leituras de uma operação não passa do limite e que nenhum leitor recusa abaixo dele.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-inventory-reads-share-one-allowance.md
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/read_closure.go

### Delivery targets

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3
- [ ] R4

## 5. Decisions
- D1: D1: O contador vive na visão governada da operação, como o relógio de horizonte.

## 6. Validation

### Strategy
Teste com orçamento reduzido sobre um ledger sintético: soma das leituras ≤ limite e mesmos achados que a leitura sem limite.

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
