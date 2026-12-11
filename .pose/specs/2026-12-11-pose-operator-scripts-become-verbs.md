---
slug: pose-operator-scripts-become-verbs
status: draft
created_at: 2026-12-11
completed_at:
supersedes:
depends_on: pose-engine-diagnoses-operating-pitfalls
remediates:
priority: 3
components: pose-mcp
task_type: feature
---

# Spec: Os scripts recorrentes de operação viram verbos do motor

## 1. Intent

### Goal

Os três scripts que a operação diária repete viram verbos do POSE: publicar com todos os gates, commitar sob uma spec registrando no execution log, e triar um lote a partir de um arquivo.

### Business value

Os scripts carregam conhecimento que não está no motor: a ordem build, validação, index, check e push; o trailer contíguo e o registro no execution log; a triagem em massa sem reler o lote a cada chamada (triar 27 follow-ups levou mais de 10 minutos em 2026-12-11). Outro agente não tem esses scripts.

### Constraints

Cada verbo mostra o plano antes de agir e não esconde passos com efeito externo: o push continua pedindo o mesmo consentimento. Os verbos reusam os comandos existentes, sem nova regra de gate.

### Non-goals

Orquestrar o lote inteiro num verbo só. CI remoto.

## 2. Requirements

- R1: `pose publish [--spec <slug>]` roda, em ordem, build, `pose validate --strict`, `pose lint-spec` da spec, o commit do index, `pose check --strict` e o push, e para no primeiro passo que falha, dizendo qual.
- R2: `pose commit --spec <slug> -m <mensagem> [--log <texto>] <caminhos>` commita os caminhos com o bloco de trailers contíguo, recusa o trailer de uma spec já fechada, e acrescenta o texto ao execution log da spec no mesmo commit.
- R3: `pose review batch triage --from <arquivo>` aplica as disposições de um arquivo (slug, follow-up, disposição, motivo) numa única leitura do lote, validando todas antes de gravar qualquer uma.

## 3. Technical Plan

Verbos finos sobre os comandos existentes. O R3 lê o registro do lote uma vez e grava as disposições numa só escrita.

### Artifacts
- created: .pose/specs/2026-12-11-pose-operator-scripts-become-verbs.md

## 4. Tasks

- [ ] `pose publish` (R1)
- [ ] `pose commit --spec` (R2)
- [ ] Triagem por arquivo (R3)

## 5. Decisions
- D1: Um verbo de publicação, e não um hook, porque o operador decide quando publicar.

## 6. Validation

### Strategy
Fixtures de repositório para cada verbo, incluindo a falha de cada passo do `publish`, o trailer de spec fechada no `commit` e um arquivo de triagem com uma linha inválida, que não grava nada.

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-11: spec aberta a pedido do usuário, para que os scripts da sessão (verify_push, fixcommit, triagem por arquivo) deixem de ser conhecimento local.
