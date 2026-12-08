---
slug: pose-activity-events-journal
status: draft
created_at: 2026-12-08
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:activity-journal
---

# Spec: O motor registra o que faz num diário de atividade

## 1. Intent

### Goal

Cada operação do motor que muda estado registra um evento `pose.activity/v1` num diário local, e `pose activity ls` o lê: quem iniciou, revisou, concluiu, aprovou ou fechou qual spec, em qual branch e commit, e quando.

### Business value

Um time vê o que está em andamento antes da integração: no board do Harne8, em outro painel ou na máquina de outro dev. Hoje isso só aparece depois do push no branch observado, ou lendo a árvore de um dev só (ADR `engine-emits-an-activity-feed`).

### Constraints

A identidade da entrega não muda: nada do diário entra em change set, selo, índice ou close. O diário não é commitado. Um evento nunca leva transcript, notas, texto de achado, credencial ou conteúdo de arquivo; o ator padrão é o agente executor ou o nome do usuário Git, nunca um e-mail.

### Non-goals

Enviar o diário a consumidores (spec `pose-activity-sink-delivery`). Reconstruir eventos de operações anteriores a esta spec.

## 2. Requirements

- R1: O esquema `pose.activity/v1` define `event_id` (estável para a mesma operação), `kind`, `project_id`, `spec` (quando há), `branch`, `head`, `actor`, `occurred_at` e um `payload` restrito a identificadores e estados (run, bundle, decisão, causa de interrupção, horário de liberação, lote).
- R2: Emitem eventos: transição de status de spec (`pose start`, `pose close`), selo de bundle, run de revisão despachado, interrompido, retomado e concluído, e `pose review batch prepare`, `run` e `finish`.
- R3: O diário é um arquivo append-only no diretório Git comum (compartilhado pelos worktrees, fora do índice), com tamanho limitado e rotação; uma falha ao gravar o evento é avisada e nunca falha a operação.
- R4: `pose activity ls [--spec <slug>] [--since <instante>] [--json]` lista os eventos, os mais recentes primeiro.
- R5: O ator vem da configuração `activity.actor` (`agent-or-git-name`, padrão; ou `pseudonym:<id>`); um e-mail nunca entra num evento.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-activity-events-journal.md
- created: .pose/adr/2026-12-08-engine-emits-an-activity-feed.md

### Delivery targets
- capability:activity-journal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Esquema e diário (R1, R3)
- [ ] Emissores (R2)
- [ ] `pose activity ls` (R4)
- [ ] Ator (R5)

## 5. Decisions
- D1: Segue a ADR `engine-emits-an-activity-feed`.
- D2: O diário fica no diretório Git comum, como o registro do lote de revisão: um worktree de lote e o checkout principal escrevem no mesmo diário.

## 6. Validation

Estratégia, a ser completada com o rastreio dos requisitos no start: fixture que inicia, sela, revisa, conclui e fecha uma spec gera um evento por operação, com o mesmo `event_id` quando a operação se repete; um diário sem permissão de escrita avisa e não falha a operação; nenhum evento contém e-mail, transcript ou nota.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
