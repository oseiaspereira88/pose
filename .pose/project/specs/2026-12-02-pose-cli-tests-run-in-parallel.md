---
slug: pose-cli-tests-run-in-parallel
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-validate-leaves-the-cli
remediates:
priority: 38
components: pose-mcp
task_type: refactor
---

# Spec: Testes da CLI rodam em paralelo dentro do pacote

## 1. Intent

### Goal

O `Main` da CLI recebe o diretório de trabalho e o ambiente, os testes de `internal/cli` deixam `t.Setenv` e estado global, e os que podem rodam com `t.Parallel()`.

### Business value

São 203 `t.Setenv` e estado global; as fatias da matriz contornam, mas uma execução local de `go test ./internal/cli` segue serial (~200 s). Proposta do briefing `knowledge:pose-dist-architecture-and-capability-map` (consolidado em 2026-12-02).

### Constraints

Sem mudança de comportamento da CLI.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `Main` recebe diretório e ambiente explícitos; nenhum caminho de produção lê `os.Getenv` direto para decisões de comando.
- R2: Os testes não usam `t.Setenv` nem `os.Chdir`.
- R3: O tempo de `go test ./internal/cli` cai, medido.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
