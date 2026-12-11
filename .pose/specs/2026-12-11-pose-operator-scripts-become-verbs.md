---
slug: pose-operator-scripts-become-verbs
status: in-progress
created_at: 2026-12-11
completed_at:
supersedes:
depends_on: pose-engine-diagnoses-operating-pitfalls
remediates:
priority: 3
components: pose-mcp
task_type: feature
delivers: capability:review-batch-triage-file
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
- R3: `pose review batch triage --from <arquivo>` aplica as disposições de um arquivo (slug, follow-up, disposição, motivo, separados por tab) numa única leitura do lote, validando todas antes de gravar qualquer uma, com um commit por spec, e só depois fecha as aprovações que elas liberam.
- R4: O lote não roda `pose close` numa spec aprovada cujas dependências não estão concluídas: diz por quais ela espera, e um run posterior a fecha quando estiverem; essa aprovação não impede o finish do lote.
- R5: Medir se um close depende do índice regenerado pelo close anterior; se não depender, regenerar o índice uma vez depois de uma série de closes.
- R6: `pose fixes start [--name <lane>]` abre (ou retoma) uma faixa de correção: um worktree num branch próprio, atualizado com o `origin/main` antes de qualquer edição, fora do checkout de quem está revisando ou fechando um lote.
- R7: `pose fixes commit` é o `pose commit` da R2 dentro da faixa: os caminhos são relativos ao módulo ou ao repositório, e uma spec fechada recebe o commit sem trailer.
- R8: `pose fixes publish` junta o `origin/main` na faixa, avança o checkout de publicação por fast-forward só quando nenhum lote está rodando nele (diz qual está, e não avança), reconstrói o binário e roda a sequência da R1 a partir dele.

## 3. Technical Plan

Verbos finos sobre os comandos existentes. O R3 lê o registro do lote uma vez e grava as disposições numa só escrita.

### Artifacts
- created: .pose/specs/2026-12-11-pose-operator-scripts-become-verbs.md
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_batch_triage.go
- created: pose-mcp/internal/cli/review_batch_triage_file_test.go
- created: pose-mcp/internal/cli/review_batch_close_waits_test.go
- modified: docs-site/docs/cli.md


### Delivery targets
- capability:review-batch-triage-file module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_closeout.go

## 4. Tasks

- [ ] `pose publish` (R1)
- [ ] `pose commit --spec` (R2)
- [x] Triagem por arquivo (R3)
- [x] Close espera as dependências sem rodar (R4)
- [ ] Um índice por série de closes (R5)

## 5. Decisions
- D1: Um verbo de publicação, e não um hook, porque o operador decide quando publicar.

## 6. Validation

### Strategy
Fixtures de repositório para cada verbo, incluindo a falha de cada passo do `publish`, o trailer de spec fechada no `commit` e um arquivo de triagem com uma linha inválida, que não grava nada.

### Requirement trace
- R3 [satisfied] test:TestATriageFileRecordsEveryDecisionOrNone
- R4 [satisfied] test:TestAnApprovalWhoseDependenciesAreOpenIsNotClosed

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-11: R3 e R4 adiantados a pedido do usuário, antes do fechamento da rodada 26. Medição da triagem da rodada: as decisões de uma spec são gravadas no mesmo segundo; o custo vinha do close disparado pela última decisão de cada spec aprovada (cerca de 6 minutos por close bem-sucedido, mais 2 da regeneração do índice) e de closes tentados sobre dependências abertas (2 minutos cada, para parar no passo de contexto).
- 2026-12-11: spec aberta a pedido do usuário, para que os scripts da sessão (verify_push, fixcommit, triagem por arquivo) deixem de ser conhecimento local.
