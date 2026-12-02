---
slug: pose-parallel-spec-execution
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
---

# Spec: Specs independentes executadas em paralelo

## 1. Intent

### Goal

O motor diz quais specs abertas podem ser implementadas ao mesmo tempo e prepara um worktree para cada uma, até um máximo configurável.

### Business value

No modo de gates adiados as specs se acumulam e são independentes na maior parte; implementá-las uma por vez desperdiça a máquina e o tempo do mantenedor (2026-12-02).

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-settings-and-deferred-gates-mode`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma configuração `work.max_parallel_specs` (inteiro ≥ 1, padrão 1) é registrada em `pose settings`.
- R2: `pose specs parallel-plan [--json]` agrupa as specs prontas em lotes que podem rodar juntos: duas specs são independentes quando os artefatos declarados não se sobrepõem e nenhuma depende da outra (`depends_on`); um lote tem no máximo `work.max_parallel_specs` specs.
- R3: `pose specs worktree <slug> --apply` cria um worktree por spec a partir da `main`, e `pose specs worktree --list` mostra os existentes; o merge de volta continua manual.
- R4: Duas specs com sobreposição nunca vão para o mesmo lote, provado por teste.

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
