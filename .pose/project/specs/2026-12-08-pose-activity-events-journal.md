---
slug: pose-activity-events-journal
status: done
created_at: 2026-12-08
completed_at: 2026-12-10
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
- R2: Emitem eventos: transição de status de spec (`pose start`, `pose close`), selo de bundle, run de revisão despachado, interrompido, retomado e concluído, decisão de revisão registrada, e `pose review batch prepare`, `run` e `finish`.
- R3: O diário é um arquivo append-only no diretório Git comum (compartilhado pelos worktrees, fora do índice), com tamanho limitado e rotação; uma falha ao gravar o evento é avisada e nunca falha a operação.
- R4: `pose activity ls [--spec <slug>] [--since <instante>] [--json]` lista os eventos, os mais recentes primeiro.
- R5: O ator vem da configuração `activity.actor` (`agent-or-git-name`, padrão; ou `pseudonym:<id>`); um e-mail nunca entra num evento.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-activity-events-journal.md
- created: .pose/adr/2026-12-08-engine-emits-an-activity-feed.md
- created: pose-mcp/internal/pose/activity.go
- created: pose-mcp/internal/pose/activity_test.go
- created: pose-mcp/internal/cli/activity.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/cli/usage.go
- created: pose-mcp/internal/pose/activity_journal_round19_test.go
- modified: pose-mcp/internal/cli/review_batch_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/activity_open_unix.go
- created: pose-mcp/internal/pose/activity_open_windows.go
- created: pose-mcp/internal/pose/activity_fifo_round20_test.go
- created: pose-mcp/internal/pose/activity_lock_round21_unix_test.go
- modified: pose-mcp/internal/cli/operation_results_test.go
- created: pose-mcp/internal/pose/activity_actor_round24_test.go

### Delivery targets
- capability:activity-journal module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Esquema e diário (R1, R3): `activity.go` define `pose.activity/v1`; o `event_id` é o hash de tipo, projeto, spec, head e da identidade da operação, então a mesma operação repetida tem o mesmo id; o payload só guarda chaves de uma lista fechada, sem `@` e sem quebra de linha, até 128 caracteres. O diário `pose-activity.jsonl` fica no diretório Git comum, é limitado a 4 MiB e roda para uma geração `.1`; uma falha de escrita volta como erro que o CLI imprime como aviso (`ActivityWarn`).
- [x] Emissores (R2): `ApplyStart` (spec.started), `sealReviewBundle` (review.bundle.sealed), `RunReviewDispatchContext` depois da admissão, pela tentativa (review.run.dispatched ou review.run.resumed), `recordReviewRun` (review.run.concluded ou review.run.interrupted, com causa e horário de liberação), `pose close` de spec (spec.closed) e `pose review batch prepare`, `run` e `finish`.
- [x] `pose activity ls` (R4): filtros `--spec` e `--since`, saída `--json`, mais recentes primeiro, cada `event_id` uma vez.
- [x] Ator (R5): setting `activity.actor` (`agent-or-git-name` ou `pseudonym:<id>`); o padrão nomeia `claude-code` ou `codex` pela sessão, senão o `user.name` do Git, e um nome com `@` vira `unknown`.

## 5. Decisions
- D1: Segue a ADR `engine-emits-an-activity-feed`.
- D2: O diário fica no diretório Git comum, como o registro do lote de revisão: um worktree de lote e o checkout principal escrevem no mesmo diário.

## 6. Validation

`TestActivityEventsAreStableBoundedAndCarryNoEmail` cobre R1, R3, R4 e R5: um selo repetido tem um `event_id` e aparece uma vez; nenhum evento tem e-mail ou texto livre; os filtros funcionam; o diário cheio roda; um diário que não pode ser escrito volta como erro; um `user.name` com e-mail vira `unknown` e o pseudônimo é usado. `TestASealedAndReviewedSpecLeavesItsActivity` cobre R2 com o despacho real: selo, run despachado e conclusão do run, com spec e status.

### Requirement trace

- R1 [satisfied] test:TestActivityEventsAreStableBoundedAndCarryNoEmail test:TestAnEventAtItsOwnHeadKeepsItsIDAcrossCommits
- R2 [satisfied] test:TestASealedAndReviewedSpecLeavesItsActivity test:TestARecordedDecisionLeavesItsActivity test:TestBatchActivityStateFollowsTheMembers
- R3 [satisfied] test:TestActivityEventsAreStableBoundedAndCarryNoEmail test:TestConcurrentActivityWritersShareTheJournal test:TestTheActivityJournalIsABoundedRegularFile
- R4 [satisfied] test:TestActivityEventsAreStableBoundedAndCarryNoEmail test:TestActivityIsListedByInstant
- R5 [satisfied] test:TestActivityEventsAreStableBoundedAndCarryNoEmail

## 7. Final Report

### Execution log
- 2026-12-10 (rodada 23): o close do lote recusou a spec aprovada por falta de `### Requirement trace`. A seção liga cada requisito aos testes já citados na estratégia e no log; a edição é material, então a spec volta à revisão.
- 2026-12-09 (lows da rodada 19): J11 — `--spec` vazio ou só `spec:` é erro de uso (teste `TestAnEmptySpecFilterIsAUsageError`, entregue no commit do sink, que muda o mesmo arquivo). J12, J13 e J15 ficam follow-ups.
- 2026-12-09 (rodada 19): J01/J08 — o despacho é evento depois da admissão, com o `attempt` no payload e na identidade (sem relógio), e o evento terminal leva o mesmo `attempt`; um retomado diz de que run (`from`). J02 — gravação, rotação e leitura tomam o lock do diário (`pose-activity.jsonl.lock`, compartilhado pelos worktrees), com espera limitada; a leitura é um retrato das duas gerações. J03 — o branch segue a regra de privacidade do payload. J04/J14 — a gravação e a leitura conferem que o arquivo aberto é o regular verificado, e a leitura limita cada geração. J05 — a ordem é pelo instante. J06 — uma consulta Git que falha dentro de um repositório é avisada (o fora-de-repositório é lido do sistema de arquivos, não da mensagem localizada do Git). J07 — o evento de lote tem a identidade do estado que o verbo deixou. J09 — sem `project.json`, o projeto vem do repositório, igual em todos os worktrees. J10 — a decisão registrada é o evento `review.decision.recorded`. Testes em `activity_journal_round19_test.go`; mutantes provados para J02, J03, J04, J05, J06, J09 e J10 (a conferência do arquivo aberto na gravação só é exercitada por corrida, com a recusa do link coberta pela conferência anterior).
- 2026-12-09 (rodada 20): corrigidos N1, N2 e N3. O journal é aberto sem bloquear e sem seguir link (`O_NONBLOCK|O_NOFOLLOW`, `openActivityFile`): um FIFO ou device no lugar dele é recusado na hora pela leitura e pelo append, e não esperado (`TestAJournalFIFOIsRefusedWithoutBlocking`). O evento de selo usa o HEAD do sujeito do bundle e não o do checkout (`emitActivityAt`), então selar de novo o mesmo bundle depois de um commit sem relação dá o mesmo evento (`TestAnEventAtItsOwnHeadKeepsItsIDAcrossCommits`). As mutações reprovam.
- 2026-12-09 (rodada 21): AJ301 — a trava do journal abre o arquivo sem seguir link e sem bloquear, e só trava arquivo regular (`lockActivityFile`). AJ302 — uma geração maior que o limite de leitura é posta de lado como `.overgrown`, não promovida a `.1`, e os eventos seguintes continuam legíveis. AJ303 — selo, decisão e dispatch usam `activitySpecOf` sobre a ref do escopo, então um roadmap não vira spec. Testes: `TestTheActivityLockTakesOnlyARegularFile` e `TestAnOvergrownJournalIsSetAsideNotPromoted`; as mutações reprovam.
- 2026-12-10 (rodada 22, AJ4Tail): quando o journal termina sem quebra de linha, deixada por um append parcial, a linha seguinte começa numa linha nova. A cauda continua sendo um registro ilegível e o registro novo é lido (`TestAPartialTailDoesNotSwallowTheNextRecord`; a mutação reprova).
- 2026-12-10 (rodada 24, AJ6StartRecovery): o `ResumeStart` concluído emite `spec.started` sob o mesmo digest de plano que o apply usaria. Um start interrompido depois de mover a spec e retomado pelo comando anunciado registra exatamente um evento. Mutante sem a emissão: zero eventos, reprova.
- 2026-12-10 (follow-up AJ6Actor da rodada 24): o ator `codex` passa a sair só dos marcadores de sessão que a identidade de delegação lê (CODEX_THREAD_ID, CODEX_SESSION_ID, CODEX_SANDBOX, CODEX_CI), não de qualquer variável CODEX_. Um CODEX_HOME do usuário não nomeia mais o agente. Há teste para os dois casos.

### Delivered scope
Rascunho: nada entregue ainda.

### Follow-ups
- [open] Say in the manuals where the journal lives, what rotation keeps and how to set activity.actor (batch round 19, J12): waits because `pose settings list` and the help describe the setting; the manuals carry the command. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Extend the lifecycle fixture to interruption, resume, start, close, batch events, shared-worktree rotation and the CLI output contract (batch round 19, J13): waits because each emitter is covered by its own round-19 test; the end-to-end fixture is coverage, not behavior. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Emit no seal event when sealing returns an existing bundle (batch round 19, J15): waits because the repeated row has the same event id, is listed once and delivered once; only retention pays for it. (owner:@pose-maintainers crit:low review:2027-01-31)
