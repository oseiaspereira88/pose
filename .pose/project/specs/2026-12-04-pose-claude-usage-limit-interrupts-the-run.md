---
slug: pose-claude-usage-limit-interrupts-the-run
status: done
created_at: 2026-12-04
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 5
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:claude-usage-limit-interrupts-the-run
---

# Spec: O limite de uso do Claude interrompe o run em vez de falhá-lo

## 1. Intent

### Goal

Um run delegado do Claude que termina porque o limite de uso foi atingido fica registrado como interrompido por `usage-limit`, com o instante de reset, como acontece com o Codex.

### Business value

Na rodada 3 da revisão em lote (2026-12-04), os 15 runs do Sonnet 5.5 bateram no limite de cinco horas. Foram registrados como `failed`, e não como interrompidos e retomáveis: o roteamento não viu o limite e não indicou a espera pelo reset. O stream do Claude informa o limite num `rate_limit_event` rejeitado, que o parser de eventos já lê, mas a classificação só olhava os padrões `limit` do perfil, e os perfis Claude não declaram nenhum.

### Constraints

Uma falha comum, sem o evento de limite, continua sendo falha.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um run Claude cujo comando falha depois de o stream relatar um limite de uso rejeitado é interrompido por `usage-limit`, com o reset do evento; sem o evento, o run continua `failed`.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_continuity_test.go
- created: .pose/specs/2026-12-04-pose-claude-usage-limit-interrupts-the-run.md
- modified: POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/pose/delegation_events.go
- created: pose-mcp/internal/pose/unix_instant_round24_test.go
- modified: locales/pt-BR/POSE.md

### Delivery targets
- capability:claude-usage-limit-interrupts-the-run module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_dispatch.go

## 5. Decisions
- D1: A classificação usa os eventos normalizados do formato declarado pelo perfil (`claude-stream-json`), além dos padrões `limit`: o evento é a fonte do próprio adaptador e já traz o reset.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste de unidade da classificação com um stream Claude gravado e com uma falha comum.

### Requirement trace
- R1 [satisfied] test:TestRunContinuityReadsTheClaudeRateLimitEvent

### Execution log
- 2026-12-08 (rodada 14 do lote): a revisão desta própria spec terminou com código 0 e rascunho completo, mas foi registrada como interrompida por limite: o padrão de limite do perfil Codex casou com a saída de um `git show` que o revisor leu (o texto do fixture de teste) e com a mensagem dele que o citava. Com stream estruturado, o padrão agora casa só com o que o fornecedor diz (eventos de erro e de limite, linhas fora do JSON), nunca com a saída de comandos nem com as mensagens do agente.
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-04: os 15 runs Sonnet da rodada 3 falharam com `rate_limit_event` rejeitado no stream; a classificação agora os interrompe por `usage-limit`.
- 2026-12-08 — medium N10 da rodada 15 resolvido no contrato: o manual (EN, cópia do scaffold e pt-BR) passa a dizer que, num adaptador com stream estruturado, os padrões de limite leem o que o fornecedor diz e não {output}, que é a mensagem final do agente; e nomeia a única forma de vocabulário do fornecedor que o motor lê (codex-limit-reset N10). N13 já estava contido: o reset só é lido dos canais do fornecedor.
- 2026-12-10 (rodada 23, Claude8Dispute): o achado procede. Num perfil que declara os próprios padrões de limite (o Codex), um evento de uso decodificado da redação de uma falha deixa de marcar o run como limitado. Só o `rate_limit_event` estruturado (`structured`) ou o padrão do perfil decidem. Sem padrões declarados (os perfis Claude), a redação continua sendo o sinal. O teste `TestAWordedRateLimitDoesNotOverruleTheProfilesPatterns` cobre o caso, e a mutação reprova.
- 2026-12-10 (rodada 24, N9-Generic): no stream Claude, o sinal de limite é o `rate_limit_event` rejeitado. Uma falha cujo `result` só menciona "rate limit" continua falha, mesmo sem padrões de limite no perfil (R1). Teste: a falha só redigida fica failed, e o evento rejeitado interrompe. Mutante sem a exceção do Claude: reprova.
- 2026-12-10 (follow-up N9-Range da rodada 24): `unixInstant` passa a descartar um `resetsAt` fora dos anos que o RFC 3339 escreve (até 9999-12-31), assim como NaN e infinito. Antes um valor positivo enorme virava um instante sem forma RFC 3339 e quebrava a captura da interrupção. O teste cobre os valores fora da faixa e um válido.
- 2026-12-10 (follow-up N9-Docs da rodada 24): o manual, em inglês e pt-BR, e o espelho do scaffold ganharam um parágrafo sobre como o limite de uso é reconhecido. Ele cobre o `rate_limit_event` `rejected` como sinal do stream Claude com ou sem padrões, a falha Claude sem esse evento continuando falha, o limite redigido só sem padrões `limit` nos outros streams, a precedência do reset (padrão do perfil, senão `resetsAt` do evento) e o descarte do reset fora da faixa.

## 7. Final Report

### Delivered scope
O limite de uso do Claude interrompe o run.

### Validation
Teste de unidade.

### Follow-ups
- [open] R1: A rejected rate_limit_event with a valid resetsAt followed by an is_error result saying “usage limit reached” loses the event reset (batch review round 12, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: An ordinary Claude failure with an is_error result containing “rate limit” is classified as interrupted even without a rejected rate_limit_event (batch review round 12, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: An otherwise valid Claude profile with limit.exit_codes containing 1 skips event parsing on exit 1 (batch review round 12, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: A Claude profile selecting claude-stream-json with all three optional continuity fields omitted records a rejected event as unknown and drops its reset (batch review round 12, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The operational manual describes exit codes and output patterns as the limit-recognition path and says the engine does not infer vendor vocabulary (batch review round 12, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A rejected event with an out-of-range positive numeric resetsAt can produce a year outside RFC3339 (for example 253402300800 produces year 10000) (batch review round 12, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1: The shared classifier parses only the primary transcript (batch review round 12, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Require a configured match before reclassifying generic normalized usage-limit events (batch round 20, Claude5Generic): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Prefer a valid structured reset over a configured capture (batch round 20, Claude5ResetPriority): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep the event reset for event-format-only Claude profiles (batch round 20, Claude5NoContinuity): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Normalize task stderr for rejection detection (batch round 20, Claude5Stderr): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep timeout, cancellation and process-lost causes over a matched limit (batch round 20, Claude5Supervisor): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Classify a complete bounded stream whose final message exceeds the preview (batch round 20, Claude5Capture): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Match output_patterns against a separate adapter output file when structured events exist, or migrate the contract (batch round 20, Claude5Output): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Match output_patterns beyond the 4096-byte preview (batch round 20, Claude5Preview): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Take a fallback reset only from text tied to the rejection (batch round 20, Claude5Retry): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Prove exact resets, text-only failures, cancellation and production routing in tests (batch round 20, Claude5Tests): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
