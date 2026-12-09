---
slug: pose-follow-ups-judged-on-merit
status: done
created_at: 2026-12-06
completed_at: 2026-12-09
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:follow-ups-judged-on-merit
---

# Spec: Follow-ups são julgados pelo mérito, não descartados pela severidade

## 1. Intent

### Goal

Quem lê a conclusão de uma revisão, seja qual for o agente ou a sessão, é orientado pelo próprio POSE a julgar cada achado não bloqueante pelo mérito e a corrigir agora os que claramente valem a pena, mesmo baixos ou sem requisito citado; só o resto vira follow-up, com o motivo da espera.

### Business value

A regra de convergência das revisões em lote decide o que bloqueia, mas passou a ser lida como o que se implementa: achados corretos, pequenos e dentro do escopo iam para o backlog só por serem baixos ou por não citarem requisito (decisão do mantenedor, 2026-12-06).

### Constraints

A conclusão registrada não muda: a orientação acompanha a saída do comando, ao lado dos campos do registro, que mantêm nome e sentido. Nada passa a bloquear por causa dela.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose review conclude` e a conclusão automática de `pose delegate review` listam os follow-ups do rascunho do revisor (achados `follow-up`, com o limite que um deles cite) e, quando há algum, dizem para julgar cada um pelo mérito e corrigir agora os que claramente valem a pena; em JSON, como `follow_ups` e `follow_up_guidance`, ao lado dos campos do registro.
- R2: O workflow de revisão e as skills `pose-spec-closeout` e `pose-delegate`, distribuídos em inglês e pt-BR, dizem o mesmo: a revisão decide o que bloqueia, o implementador decide o que corrige agora.
- R3: Os follow-ups da rodada 6 da revisão em lote do pose-dist são revistos sob essa regra: os que valem a pena são corrigidos, e cada um que fica diz por que espera.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-06-pose-follow-ups-judged-on-merit.md
- modified: pose-mcp/internal/cli/review_conclude.go
- created: pose-mcp/internal/cli/review_follow_ups_test.go
- modified: .pose/workflows/review.md
- modified: locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/review.md
- modified: .agents/skills/pose-spec-closeout/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-spec-closeout/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-spec-closeout/SKILL.md
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go

### Delivery targets
- capability:follow-ups-judged-on-merit module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/review_conclude.go

## 4. Tasks

- [x] Orientação na conclusão (R1)
- [x] Workflow e skills, inglês e pt-BR (R2)
- [x] Revisão dos follow-ups da rodada 6 (R3)

## 5. Decisions
- D1: A orientação fica na saída do comando, não no registro assinado da conclusão: muda o que o leitor faz, não o que foi decidido, e não exige nova versão do registro.
- D2: Um follow-up que cita um limite aparece com o limite citado; se o limite é declarado é a conclusão que confere (rodada 12, N2).

## 6. Validation

### Strategy
Teste da conclusão em texto e JSON com um follow-up, um bloqueio e um achado dentro de limite; teste de cobertura de locale do scaffold para os documentos.

### Requirement trace
- R1 [satisfied] test:TestConclusionListsFollowUpsWithTheMeritGuidance test:TestTheDelegateDocumentListsTheFollowUps test:TestFollowUpTextIsEscaped test:TestARefusedConclusionListsUnverifiedFollowUps
- R2 [satisfied] test:TestLocaleCoverage
- R3 [satisfied] report:.pose/specs/2026-12-06-pose-follow-ups-judged-on-merit.md

## 7. Final Report

### Delivered scope
A orientação na conclusão e nos documentos distribuídos, e a revisão dos follow-ups da rodada 6 sob ela.

### Execution log
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): N1 — a conclusão automática do `pose delegate` lista os follow-ups como dicas no stderr, e o stdout fica com o documento único do comando sob `--json`; N2 — um follow-up que cita um limite aparece com o limite citado, em vez de sumir (D2 revista: se o limite é declarado é a conclusão que confere).
- 2026-12-06 (R3): os achados não bloqueantes da rodada 6 foram julgados um a um; o registro de cada spec diz o que foi corrigido e por que o resto espera. Corrigidos 49: parallel-spec 10 de 13, closeout-verdict 5 de 12, mais o N5 da spec de contratos de entrega, sobre o mesmo relatório, check-strict 7 de 9, settings 4 de 4, cli-main e shards 10 de 10 (cinco em cada; os espelhados foram corrigidos uma vez), machine-use 2 de 2, review-groups 2 de 3, index-batches 5 de 6, gitlinks 2 de 3, transcripts 1 de 4. Ficam com motivo os que pedem infraestrutura que o motor não tem (resolvedor de raiz de componente), reorganizam a contabilidade da visão de leitura sem caso que mude o veredito, ou abrem superfície nova. Não foram mexidas as specs já aprovadas (`pose-delivery-contracts-wait-localized`, N2–N4 e N6–N8, e `pose-check-index-regression-reads-structured-severity`, F1–F2, só de teste): mudar código ou spec delas torna a aprovação obsoleta, e nenhum desses achados muda comportamento; ficam para quando essas specs forem reabertas. A paridade de publicação da spec de leituras em lote foi medida: o mesmo motor com e sem as leituras em lote publica índices idênticos byte a byte.
- 2026-12-06: a nota da revisão em lote passou a pedir que o revisor diga quando um follow-up é pequeno e seguro de corrigir.
- 2026-12-06: R1 e R2 implementados.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos os três mediums e um low. delegate-json-fields: o documento de `pose delegate review --json` de uma revisão concluída traz follow_ups e follow_up_guidance, e stdout continua um único documento. limit-citation-label: a lista diz "cites limit", porque é a conclusão que decide se o limite se aplica. closeout-blocking-policy: a skill de closeout, nas duas línguas e nas cópias do scaffold, diz que o que bloqueia é decisão da revisão pela sua policy, como o workflow de review. finding-text-controls: o texto de um achado tem os caracteres de controle escapados antes de chegar ao terminal ou ao JSON. O resto espera, com o motivo abaixo.
- 2026-12-08 — follow-ups da rodada 14 adiantados: refusal-merit-guidance (uma conclusão recusada lista os follow-ups do rascunho como não verificados e não dá a orientação de mérito; teste) e limit-exclusion-comments (os comentários do código e do teste dizem a regra da spec).

### Follow-ups
- [open] File and summary can contain embedded newlines or terminal controls (batch review round 12, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Explicit conclude performs a separate ledger read, discards integrity losses and silently drops the follow-up list on a read error (batch review round 12, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The R1 test calls helpers directly and supplies a limit label without a bundle declaring it (batch review round 12, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Automatic conclusion prints merits guidance after a refused conclusion, including when the run's proof cannot be verified (batch review round 12, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The distributed closeout skill says severity and absence of a cited requirement decide what blocks (batch review round 12, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The conclusion reuses verified run data when the ledger loses findings and says so in a bounded diagnostic, and a journey runs delegate review --json with automatic conclusion and declared and undeclared limits (batch round 14, conclusion-ledger-loss, automatic-json-test-gap: lows the reviewer accepted, waiting for the next change to the conclusion path). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The comments at review_conclude.go and review_follow_ups_test.go name the limit rule as the spec states it (batch round 14, limit-exclusion-comments). Feito em 2026-12-08: os comentários dizem que um follow-up que cita um limite é listado com ele. (owner:@pose-maintainers crit:low review:2027-01-31)
