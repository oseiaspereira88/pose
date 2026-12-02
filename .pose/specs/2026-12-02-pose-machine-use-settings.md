---
slug: pose-machine-use-settings
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
---

# Spec: Uso da máquina configurável e mais agressivo por padrão

## 1. Intent

### Goal

Os comandos que paralelizam (`pose validate`, as leituras paralelas do `check`, o `index`) leem o paralelismo de uma configuração de `pose settings`, e o padrão usa a máquina inteira, limitado pela memória disponível.

### Business value

Hoje o `pose validate` usa metade das CPUs, limitada pela memória: numa máquina com 16 threads e 30 GB, a matriz deixa núcleos ociosos enquanto a rodada leva cerca de 14 min. O mantenedor quer usar a máquina toda quando isso acelera o trabalho, e ajustar quando não quiser (2026-12-02).

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-settings-and-deferred-gates-mode`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma configuração `machine.jobs` (`auto` ou um inteiro ≥ 1) é registrada em `pose settings`; `auto` usa todas as CPUs lógicas, limitadas pela memória disponível por job.
- R2: `pose validate` usa `machine.jobs` quando `--jobs` não é dado; `--jobs` continua tendo precedência.
- R3: Os laços paralelos do `check` e do `index` usam o mesmo limite.
- R4: A saída diz o paralelismo efetivo e de onde ele veio (flag, configuração ou automático).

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
