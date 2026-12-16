---
slug: pose-codex-limit-reset-is-read
status: done
created_at: 2026-12-06
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:codex-limit-reset
---

# Spec: O instante de liberação do limite do Codex é lido

## 1. Intent

### Goal

Um run interrompido pelo limite de uso do Codex registra quando o limite libera, então `pose delegate resume --wait-until-reset` e o roteamento sabem quando retomar.

### Business value

Na rodada 8 da revisão em lote do pose-dist, 24 runs pararam no limite do Codex com a mensagem "try again at 12:06 PM", e nenhum registrou `reset_at`: o roteamento ficou em "limite sem liberação conhecida" e a retomada teve de ser agendada à mão.

### Constraints

O instante vem do texto do vendor, na hora local da máquina; um texto sem instante continua sem `reset_at`.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um evento de limite cujo texto diz "try again at <hora>" — só a hora, ou data e hora — leva como `reset_at` esse instante na hora local: a próxima ocorrência da hora, ou o instante datado quando ainda está à frente.
- R2: Um texto sem instante, ou com um instante já passado, não inventa liberação.
- R3: Um limite reconhecido pelos padrões do perfil, sem evento de limite, também lê o instante do texto do run.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-06-pose-codex-limit-reset-is-read.md
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/review_run_continuity_test.go
- created: pose-mcp/internal/pose/delegation_retry_at_test.go
- created: pose-mcp/internal/pose/retry_at_clock_test.go
- created: pose-mcp/internal/pose/retry_at_zone_test.go
- created: pose-mcp/internal/pose/enclosing_lines_test.go
- created: pose-mcp/internal/pose/limit_lines_test.go

### Delivery targets
- capability:codex-limit-reset module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/delegation_events.go

## 4. Tasks

- [x] Ler o instante no texto do limite (R1, R2)

## 5. Decisions
- D1: A hora sem data é a próxima ocorrência depois do momento da classificação, que acontece logo ao fim do run.

## 6. Validation

### Strategy
Teste com relógio fixo: hora no mesmo dia, hora que já passou (dia seguinte), data e hora, texto sem instante, e o evento de limite com `reset_at`.

### Requirement trace
- R1 [satisfied] test:TestRetryAtIsReadFromTheVendorText test:TestTheResetClockIsReadExactly test:TestAMatchedLimitReadsTheDecodedEvent
- R2 [satisfied] test:TestRetryAtIsReadFromTheVendorText test:TestTheResetClockIsReadExactly test:TestTheResetComesFromTheVendorNotice
- R3 [satisfied] test:TestALimitFoundByPatternReadsItsResetFromTheText test:TestTheResetComesFromTheVendorNotice

## 7. Final Report

### Delivered scope
O `reset_at` dos limites do Codex.

### Execution log
- 2026-12-06 (R3): na rodada 9 os runs do Codex pararam sem `reset_at`: o limite foi reconhecido pelos padrões do perfil, e o instante só era procurado nos eventos quando os padrões não o achavam. A classificação passa a ler o "try again at" dos canais que o run guardou.
- 2026-12-06: R1 e R2 implementados no leitor de eventos (`limitOrError`), que serve aos dois vendors.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos os quatro mediums. N1: o reset é lido só da linha que o padrão de limite do perfil casou, ou, sem padrão, dos canais do fornecedor da última linha para trás, nunca de uma mensagem anterior do agente. N2: um limite que o perfil já casou ainda lê o evento decodificado, cujo reset é o do fornecedor. N3: um horário local que não existe (horário de verão) nunca vira outra hora; um datado é recusado, um sem data passa ao dia seguinte; um horário repetido (fim do horário de verão) é a primeira ocorrência depois de agora. N4: só um token inteiro é horário, hora 0 e minuto acima de 59 são recusados e o AM/PM é lido em qualquer caixa. Cada teste reprova sem a correção.
- 2026-12-08 — mediums N8 e N11 da rodada 15 corrigidos: um horário seguido de offset ou zona não é lido como hora local, e um padrão que termina no fim de linha não alcança o horário da linha seguinte (TestARetryClockWithAZoneIsRefused, TestASpanEndingAtANewlineStaysOnItsLine, que reprovam sem a correção).
- 2026-12-08 — medium N9 da rodada 15 corrigido: uma linha com muitos matches de padrão de limite é guardada uma vez e a varredura é linear (TestALimitLineWithManyMatchesIsReadOnce: 0,06s; sem a correção, passa de 60s). N6 fica em espera: pede que o horário da linha seguinte conte, o que o N11 desta mesma rodada proíbe; um perfil pode cobrir as duas linhas no próprio padrão.
- 2026-12-10 (rodada 23): Reset7 — os padrões de limite do perfil e o evento de limite passaram a ler os eventos do vendor decodificados sem o limite de exibição de 4096 bytes. Assim, um marcador ou um horário de retry além desse ponto ainda é lido. A exibição continua limitada. `TestALimitMarkerPastTheDisplayBoundIsRead` cobre o caso, e a mutação reprova.

### Follow-ups

- [open] Take a fallback reset only from lines tied to the limit diagnostic (batch round 20, Reset4Source): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Associate a retry line with a multi-line vendor notice (batch round 20, Reset4Multiline): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Decode structured task stderr before reading a reset (batch round 20, Reset4Stderr): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Refuse or honour every zone suffix instead of ignoring lowercase or IANA zones (batch round 20, Reset4Zone): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Require a word boundary after AM/PM (batch round 20, Reset4Token): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep a later nonoverlapping match that starts within a covered line (batch round 20, Reset4Overlap): waits because the reviewer in use (Codex) has no usage window and Claude is the lead, so no run reaches this classification today; the parsing hardening is batched into one limit-classification spec (owner:@pose-maintainers crit:medium review:2027-01-31)
