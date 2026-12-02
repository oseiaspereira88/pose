---
slug: pose-attention-read-under-a-second
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 7
components: pose-mcp
task_type: feature
---

# Spec: A leitura do Attention perto de 1 s no corpus do Harne8

## 1. Intent

### Goal

A projeção de Attention responde perto da meta de 1 s registrada em `pose-obligation-projection`, no corpus do Harne8.

### Business value

Hoje cada leitura do Attention leva de 30 a 37 s no Harne8 (follow-up de `harne8-adopt-agency-readiness`), o que torna a superfície impraticável.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `harne8-adopt-agency-readiness`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A medição localiza onde vão os 30 a 37 s.
- R2: A leitura no corpus do Harne8 fica abaixo de 3 s, com a meta de 1 s registrada como próxima etapa se não for atingida.
- R3: A saída da projeção é idêntica antes e depois.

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
