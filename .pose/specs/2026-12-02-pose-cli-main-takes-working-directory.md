---
slug: pose-cli-main-takes-working-directory
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on:
remediates:
priority: 4
components: pose-mcp
task_type: feature
---

# Spec: O `Main` da CLI recebe o diretório de trabalho e os testes rodam em paralelo

## 1. Intent

### Goal

O ponto de entrada da CLI recebe o diretório de trabalho em vez de ler o do processo, e os testes de `internal/cli` deixam de trocar o diretório do processo e passam a rodar com `t.Parallel()`.

### Business value

A suíte de `internal/cli` leva cerca de 200 s e roda serial porque os testes mudam o diretório do processo (follow-up de `pose-cli-test-wall-time`). Ela roda em toda validação.

### Constraints

Rascunho escrito em 2026-12-02 a partir de `pose-cli-test-wall-time`, na sequência do modo de gates adiados; a spec é completada (artefatos, alvos de entrega, tarefas, validação) antes do start.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `Main` e os comandos resolvem a raiz do projeto a partir de um diretório recebido; nenhum caminho de produção chama `os.Chdir`.
- R2: Os testes de `internal/cli` não chamam `os.Chdir`/`t.Chdir` e os que não dependem de estado global rodam em paralelo.
- R3: O tempo da suíte cai, medido antes e depois na mesma máquina.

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
