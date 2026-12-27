---
slug: pose-governance-git-reads-batched-by-commit
status: in-progress
created_at: 2026-11-10
completed_at:
supersedes:
depends_on: pose-governance-audit-skips-pure-git-reads
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:pose-governance-git-reads-batched-by-commit
---

# Spec: Leituras do Git da governança agrupadas por commit

## 1. Intent

### Goal

As cerca de 240 execuções de `git log -1 -- <path>` de um `review-check` viram uma leitura agrupada que dá, para cada caminho, o mesmo commit que a execução individual dá.

### Business value

Depois das specs de engine, o `review-check` leva cerca de 25 s e cerca de 14 s são esses `git log -1 -- <path>` (cerca de 57 ms cada num histórico de 2 800 commits). Agrupá-los muda a semântica da simplificação de histórico de merges, então a equivalência tem de ser provada, não suposta.

### Constraints

Rascunho escrito em 2026-11-10 a partir das pendências da sessão da B35; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

Medição de 2026-12-02 (`pose index` no pose-dist, com um `git` de fachada): as leituras `git log -1 --format=%H -- <path>` vêm de `federatedArtifactLastChange` (aceitação federada dos roadmaps), 488 chamadas para 244 caminhos distintos, cada um lido duas vezes. Uma memória durante o laço de roadmaps de `buildIndexFederatedMaterial` não pegou nenhuma repetição: a segunda leitura acontece fora desse laço. Ler o último commit de todas as specs e roadmaps de uma vez, em paralelo, leu ~950 caminhos e deixou o índice mais lento. Um único `git log` para vários caminhos não equivale a `git log -1 -- <path>` abaixo de um merge, porque a simplificação do histórico usa a união dos caminhos. O ganho possível no `index` é de ~14 s em 146 s; no `review-check`, a medição de 2026-11-10 dava ~14 s em 25 s.

## 2. Requirements

- R1: Uma leitura agrupada devolve, para cada caminho pedido, o commit que `git log -1 -- <path>` devolveria, provado por um teste de equivalência sobre um histórico com merges que tocam e revertem o caminho.
- R2: A leitura agrupada só é usada onde a equivalência vale; onde não, a individual.
- R3: A medição mostra o ganho no `review-check` com a saída idêntica.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-governance-git-reads-batched-by-commit.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- created: pose-mcp/internal/pose/governance_history_batch.go
- created: pose-mcp/internal/pose/governance_history_batch_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go

### Delivery targets

- capability:pose-governance-git-reads-batched-by-commit module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Implementar e testar localmente
- [ ] Revisão independente e fechamento

## 6. Validation

### Strategy

Testes Go localizados e comparação de comportamento em repositório Git.

### Requirement trace

- R1 [satisfied] test:TestGovernanceHistoryMergeEquivalence
- R2 [satisfied] test:TestGovernanceHistoryMergeEquivalence
- R3 [satisfied] test:TestGovernanceHistoryMergeEquivalence

## 7. Final Report

### Delivered scope

Histórico agrupado por raiz. Em f574f7123, review-check spec:pose-review-batch-runs-and-closes-follow-ups --json caiu de 32,793 s e 3211 processos Git para 16,240 s e 1367, com stdout e stderr idênticos e código 1 nos dois casos.

### Residual risks

Merges ambíguos e caminhos fora do formato conhecido usam a consulta individual.

### Execution log

Implementação e testes locais, sem fechamento.
- Rodada local 07. Histórico agrupado por raiz. Em f574f7123, review-check spec:pose-review-batch-runs-and-closes-follow-ups --json caiu de 32,793 s e 3211 processos Git para 16,240 s e 1367, com stdout e stderr idênticos e código 1 nos dois casos.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
