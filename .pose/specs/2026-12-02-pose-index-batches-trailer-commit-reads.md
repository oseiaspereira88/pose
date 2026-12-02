---
slug: pose-index-batches-trailer-commit-reads
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 3
components: pose-mcp
task_type: feature
---

# Spec: O `pose index` agrupa as leituras dos commits com trailer

## 1. Intent

### Goal

As leituras `git show --binary` e `git diff-tree` que o `pose index` faz por commit com trailer `POSE-Spec:` (1.517 de cada por execução no pose-dist) viram leituras agrupadas que produzem os mesmos change sets.

### Business value

O `pose index` leva de 4 a 6 min por rodada e essas leituras são o maior custo de Git restante (follow-up de `pose-check-spawns-fewer-git-processes`). Toda rodada de revisão indexa várias vezes.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-check-spawns-fewer-git-processes`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma leitura agrupada (por exemplo um único `git log --raw`/`--binary` sobre o intervalo) produz, para cada commit com trailer, os mesmos caminhos e conteúdos que as leituras individuais, provado por teste de equivalência com merges, renomeações e binários.
- R2: A geração publicada pelo `pose index` é byte a byte igual à de antes.
- R3: A medição no pose-dist mostra o tempo antes e depois.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

---

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
