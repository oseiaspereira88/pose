---
slug: pose-review-convergence-rule-in-the-flow
status: done
created_at: 2026-12-12
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-convergence-rule-in-the-flow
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
- created: pose-mcp/internal/pose/review_convergence_flow_test.go
- created: pose-mcp/internal/cli/review_convergence_flow_test.go
- modified: pose-mcp/internal/pose/review_convergence.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: .pose/workflows/review.md
- modified: locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/review.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/review.md
- modified: pose-mcp/internal/cli/cli_test.go
- modified: .agents/skills/pose-review/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-review/SKILL.md
- modified: pose-mcp/internal/cli/review_batch_triage.go
- modified: pose-mcp/internal/cli/review_policy_adoption_test.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- created: pose-mcp/internal/pose/review_convergence_round33_test.go
- created: pose-mcp/internal/cli/review_convergence_round33_test.go

### Delivery targets
- capability:review-convergence-rule-in-the-flow module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_convergence.go

## 4. Tasks

- [x] Contradição entre `convergence.blocks` e `accepted_risk_severities` recusada pelo `pose check` (R1)
- [x] Linha de mérito na nota de convergência do brief (R2)
- [x] `pose review batch status` nomeia o `changes-requested` sem bloqueante, em texto e JSON (R3)
- [x] Parágrafo da regra nos quatro `POSE.md` e a regra no passo 13 das quatro cópias do workflow de revisão (R4)

## 5. Decisions
- D1: A regra fica onde já estava, no `convergence` da política de revisão (spec pose-review-convergence-is-policy), e não numa setting nova. A contradição é recusada pelo `pose check` e pelo `pose settings list`, que lê a política só para isso, como pede o R1 (rodada 33 do lote, N5). Carregar a política continua aceitando a combinação, para não parar todos os comandos de um projeto que a adotou antes desta verificação.
- D2: Com `high-or-contract` ou `high`, `low` e `medium` precisam ser aceitos como risco. Com `any`, `low` precisa ser aceito, porque o brief torna todo achado low um follow-up (rodada 32, Flow3). O `pose check` só recomenda remédios que desfazem a contradição.
- D3: A regra no brief segue na nota de convergência, já registrada em cada run, em vez de uma versão nova do texto de regras: o brief de um run continua verificado como foi dado.
- D4: Um membro que a triagem devolveu de uma aprovação, ou cuja conclusão não pôde ser lida, não é nomeado como veredito sem bloqueante.

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da mudança: um brief sem a regra, um status que não nomeia um `changes-requested` sem bloqueante, uma combinação contraditória aceita e um manual divergente.

### Requirement trace
- R1 [satisfied] test:TestAConvergenceRuleNeedsItsFollowUpsAccepted test:TestCheckRefusesAContradictoryConvergenceRule
- R2 [satisfied] test:TestTheConvergenceNoteAsksForTheMeritOfEachFollowUp
- R3 [satisfied] test:TestAChangesRequestedWithoutBlockerIsNamed
- R4 [satisfied] test:TestTheManualsStateTheConvergenceRule

## 7. Final Report

### Execution log

- 2026-12-12: aberta como rascunho a pedido do operador, durante a rodada 30, depois de achar que `accepted_risk_severities: ["low"]` contradizia a regra de convergência.
- 2026-12-12: Opened as a draft at the operator's request during round 30: the rule that decides what blocks an approval lived only in agent memory and contradicted accepted_risk_severities.
- 2026-12-12: Opened from draft and implemented. R1: pose check refuses a convergence rule (high-or-contract or high) whose follow-up severities, low and medium, are not accepted as risk. R2: the brief's convergence note asks, for each follow-up, the change suggested and whether it is small and within the scope, for the lead's merit judgment. R3: pose review batch status names, in text and JSON, a member whose review asked for changes with no blocker. R4: the four POSE.md state the rule and the review workflow's step 13 cites it in its four copies. Decisions D1-D4 record why the rule stays in the review policy and the note stays the vehicle. A mutation fails each requirement's test.
- 2026-12-12: lint-spec: one trace line per requirement and the delivers frontmatter matching the Delivery targets.
- 2026-12-13: Round 32 Flow6 (follow-up triaged fix): checkReviewConvergence reports a review policy that cannot be read, other than a missing one, since the closeout precheck reads only its adoption fields; a convergence.blocks of the wrong type is now said instead of passing silently. TestCheckRefusesAContradictoryConvergenceRule extended (mutation: FAIL). The install test's customization duplicated the review_bundles field, an invalid policy check now reports; it changes the seeded value instead.
- 2026-12-13: Round 32 blockers Flow1-Flow5: the next action names a changes-requested member without a blocker as a verdict to recheck against the convergence rule, not as unspecified changes, and the triage advice asks to recheck the reviewer's dispositions against the rule (Flow1); the four pose-review skill copies state the rule, and a test checks the skills' parity and the manuals' severity requirements against the engine in both languages (Flow2); any needs low accepted, since its brief makes every low a follow-up, and check recommends only remedies that clear the contradiction, D2 updated (Flow3); the high-or-contract note asks for the concrete scenario with the citation (Flow4); the manuals say the rule is opt-in, absent from the shipped policy, and what its default is once declared (Flow5). Tests TestTheSkillsAndManualsFollowTheCheckedRule, TestTheRuleAsksForTheBreakingScenario and the extended TestAChangesRequestedWithoutBlockerIsNamed (mutations: FAIL).
- 2026-12-13: Full suite after the round 32 fixes: TestUpdateKeepsRecordedAdoption wrote overlay_profiles without the overlay the policy dates, an invalid policy that check now reports since Flow6; the fixture keeps every dated overlay beside backend-review@1 and the assertion counts them.
- 2026-12-13: Round 33 N1, N2, N4 and N5 (medium, fixed on merit): a rule that can confirm needs medium accepted as risk whatever blocks says, and is no longer offered blocks=any as a remedy (N1); pose settings list refuses a contradictory rule as check does, D1 updated (N5); when blockers remain, the next action asks to recheck each named blocker and to judge every follow-up on its merit before fixing (N2); the convergence rule is cited, and a verdict without a blocker called inconsistent with it, only where the project's review policy adopted the rule (N4). Tests TestAConfirmingRuleNeedsMediumAccepted, TestTheNextActionRechecksBlockersByTheAdoptedRule, TestCheckRefusesAContradictoryConvergenceRule extended; mutations fail.
- 2026-12-13: Round 33 N3 (medium, fixed on merit): step 13 of the review workflow, in both languages and both scaffold copies, states the convergence rule as the skills and the brief do: it applies when the project declares it, and a medium blocks with a concrete scenario. TestTheManualsStateTheConvergenceRule requires both clauses in every copy.
- 2026-12-13: The round 32 Flow1 assertion expected the convergence-rule wording in a fixture with no worktree, so no adopted rule; since convergence N2 (8eaf3dda6) that wording is conditional on adoption. The assertion now expects the unadopted wording and no rule citation; the adopted wording stays covered by TestTheNextActionRechecksBlockersByTheAdoptedRule. Caught by the full suite in verify_push.
- 2026-12-13: Batch round 34: NTriage and NStatus (the triage advice cites the rule only when adopted, and there names a verdict without blocker; JSON says whether it is against the rule), NManual (the four manuals state that confirmation_after_round needs low and medium under any rule), NParity (one table of rule cases checked against the engine, both locales' manuals and skills).
- 2026-12-13: Batch round 35: Mixed4 (a changes-requested verdict without blockers under an adopted rule is said beside the run, limit or close instruction even when every follow-up is decided) and Parity4 (the review workflows and their scaffold copies in both locales are checked for the blocking condition, the no-deferral-by-severity clause and the merit guidance).
- 2026-12-13: Batch round 36 convergence Mixed5: the inconsistency note is appended whenever the triage advice says anything, the unreadable-conclusion recovery alone included; a scope whose conclusion is unreadable stays out of it (D4). Tested with alpha changes-requested without blockers, every decision wait and beta unreadable.
- 2026-12-13: Batch round 36 convergence Manual5: both locales' manuals and review skills (and their scaffold copies) now say the workflows' non-deferral clause; one shared set of clauses (the default blocking condition, the non-deferral, the merit judgment) is checked in the manuals, the skills and the workflows of each locale, so reversing the medium condition or dropping the merit judgment in a manual fails.
