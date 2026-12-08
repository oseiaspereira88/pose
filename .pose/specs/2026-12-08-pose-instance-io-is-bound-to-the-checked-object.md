---
slug: pose-instance-io-is-bound-to-the-checked-object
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

# Spec: O que o motor verifica é o que ele lê e escreve

## 1. Intent

### Goal

Leituras e escritas da instância que hoje validam um caminho e depois o reabrem passam a operar sobre o objeto verificado: diretório aberto por descritor (os.Root) e abertura sem bloqueio, comparada com o stat do mesmo descritor.

### Business value

A rodada 14 levantou a mesma classe de corrida em quatro specs (cache de veredito N10, N11, N25, N26; settings N502, N503, N505, N512; transcripts N713, N714; worktree paralelo N06): entre a verificação e o uso, uma troca do diretório ou do arquivo pode redirecionar a operação. Corrigir cada ponto isoladamente repetiria o mesmo código; um helper compartilhado fecha a classe.

### Constraints

Sem mudança de formato nem de saída. Plataformas sem os.Root ou sem O_NOFOLLOW por componente mantêm a checagem atual e dizem que a garantia é menor.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um helper compartilhado abre um diretório da instância a partir da raiz do projeto, componente por componente, sem seguir links, e devolve o handle confinado usado em todas as leituras, stagings e renames seguintes.
- R2: A abertura de um arquivo é sem bloqueio e o tipo e a identidade vêm do stat do descritor aberto, não de um stat anterior do caminho.
- R3: O cache de veredito, as settings, a verificação de transcripts e o pai do worktree paralelo usam o helper.
- R4: Testes trocam o diretório ou o arquivo entre a verificação e o uso e mostram que a operação recusa ou atua sobre o objeto verificado.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-instance-io-is-bound-to-the-checked-object.md
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/read_closure.go

### Delivery targets

## 4. Tasks

- [ ] R1
- [ ] R2
- [ ] R3
- [ ] R4

## 5. Decisions
- D1: D1: os.Root (Go 1.24+) é a base; onde não há equivalente, a operação diz que a garantia é a verificação por caminho.

## 6. Validation

### Strategy
Testes de corrida determinísticos (troca injetada entre verificação e uso) para cada consumidor; cada um reprova sem o helper.

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
