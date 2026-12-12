---
slug: pose-review-convergence-rule-in-the-flow
status: draft
created_at: 2026-12-12
completed_at:
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers:
---

# Spec: A regra de convergência das revisões vive no fluxo do POSE

## 1. Intent

### Goal

O que bloqueia uma aprovação, o que vira risco aceito e o dever de julgar cada follow-up pelo mérito passam a ser ditos pelo próprio POSE: no brief do revisor, nas settings do projeto, na próxima ação do lote e nos manuais. Nenhum agente precisa trazer essa regra da memória de uma sessão anterior.

### Business value

Na rodada 30 do lote do pose-dist, o `pose-instance-layout-migrator` e o `pose-instance-cache-family` voltaram como `changes-requested` sem nenhum bloqueante. A política só aceitava follow-ups `low` como risco aceito, e a regra (i) do brief proíbe aprovar com outro achado aberto. A regra de convergência que o operador fixou em 2026-12-05 (bloqueiam só os highs e os mediums que quebram requisito ou contrato) existia apenas na memória do agente e nas notas de cada sessão. Por isso o revisor não podia segui-la, e um agente novo, em outro projeto, não a conheceria. O operador também observou que o julgamento por mérito não pode depender de ser lembrado a cada sessão.

### Constraints

A regra é do projeto e configurável. O padrão preserva o comportamento atual de quem não a adota. O texto do brief continua versionado, e um brief novo leva uma versão nova das regras. O julgamento por mérito nunca vira dispensa: um follow-up que não bloqueia continua pedindo uma decisão `fix` ou `wait` com motivo próprio.

### Non-goals

Mudar quem decide a aprovação, que continua sendo o revisor independente. Reclassificar achados automaticamente.

## 2. Requirements

- R1: Uma setting declara o que bloqueia uma aprovação: as severidades que bloqueiam sempre e se um medium que quebra um requisito declarado ou um contrato público, com cenário concreto, também bloqueia. As severidades aceitas como risco vêm da mesma fonte ou são validadas contra ela, e uma combinação contraditória é recusada por `pose settings` e por `pose check`.
- R2: O brief do revisor declara essa regra a partir da setting e pede, para cada follow-up, a ação sugerida e se ela é pequena e está dentro do escopo, para alimentar o julgamento por mérito do lead.
- R3: `pose review batch status` e a `next_action` lembram o lead de reclassificar a saída do revisor pela regra e de julgar cada follow-up pelo mérito. Isso vale também para as specs aprovadas e para as que pediram mudanças sem nenhum bloqueante, e estas últimas são nomeadas como uma inconsistência entre o veredito e a regra.
- R4: Os quatro `POSE.md` (raiz, `locales/pt-BR` e as duas cópias do scaffold) e as skills e workflows de revisão dizem a mesma regra, gerada ou verificada a partir da mesma fonte.

## 3. Technical Plan

Primeiro, medir: nas conclusões das rodadas 25 a 30, contar os vereditos `changes-requested` sem bloqueante e os follow-ups medium que a política impedia de aceitar.

A setting fica em `pose settings` (`review.blocking_rule`), ou deriva de `accepted_risk_severities` da política de revisão. A escolha é a primeira decisão desta spec. O texto do brief ganha uma versão nova (`briefRulesTextV6`), e a guidance de follow-ups em `review_conclude.go` passa a citar a regra.

### Artifacts
- created: .pose/specs/2026-12-12-pose-review-convergence-rule-in-the-flow.md

### Delivery targets

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da mudança: um brief sem a regra, um status que não nomeia um `changes-requested` sem bloqueante, uma combinação contraditória aceita e um manual divergente.

## 7. Final Report

### Execution log

- 2026-12-12: aberta como rascunho a pedido do operador, durante a rodada 30, depois de achar que `accepted_risk_severities: ["low"]` contradizia a regra de convergência.
- 2026-12-12: Opened as a draft at the operator's request during round 30: the rule that decides what blocks an approval lived only in agent memory and contradicted accepted_risk_severities.
