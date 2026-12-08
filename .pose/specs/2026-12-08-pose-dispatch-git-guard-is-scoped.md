---
slug: pose-dispatch-git-guard-is-scoped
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

# Spec: A guarda de Git antigo do despacho olha só o que o despacho lê

## 1. Intent

### Goal

A guarda que impede um Git antigo de buscar objetos durante o despacho de uma revisão inspeciona só os repositórios que a operação lê, antes da primeira leitura de objeto, no relógio de setup compartilhado e com o executor limitado, e garante o no-fetch onde os objetos são lidos.

### Business value

A rodada 14 (N1, N2, N4, N10) mostrou que a guarda visita repositórios alheios ao escopo selado (e recusa o despacho por eles), roda probes sem limite de tempo nem de saída, e observa a configuração antes de outras leituras a reabrirem.

### Constraints

Nada muda para um Git que já respeita o no-fetch. O índice de um projeto sem submódulos não paga a guarda.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A guarda inspeciona só os repositórios do escopo selado e os que a operação lê, antes da primeira leitura de objeto deles.
- R2: Um marcador `.git` ausente é distinto de uma falha ao inspecioná-lo.
- R3: Cada probe roda no relógio de setup compartilhado, com o executor limitado (grupo de processos, captura de saída limitada), e a varredura de diretórios para no limite de entradas.
- R4: O no-fetch é imposto no comando que lê os objetos (ou o despacho exige um Git que o respeita), então uma mudança de configuração entre a guarda e a leitura não busca na origem.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-dispatch-git-guard-is-scoped.md
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/review_dispatch_gitlinks.go

### Delivery targets

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3
- [ ] R4

## 5. Decisions
- D1: D1: Impor o no-fetch onde se lê, em vez de confiar numa observação anterior da configuração.

## 6. Validation

### Strategy
Testes com um repositório parcial fora do escopo (o despacho segue), um probe que não termina (o setup expira), e uma configuração alterada entre guarda e leitura (nenhum fetch).

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
