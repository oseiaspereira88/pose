---
slug: pose-reviewer-independence-levels
status: done
created_at: 2026-12-10
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:reviewer-independence-levels
adr: .pose/adr/2026-12-10-reviewer-independence-levels.md
---

# Spec: Reviewer independence has three levels, a floor and a default

## 1. Intent

### Goal

A delegated review is accepted at the level the project allows — another vendor, another model, or
another session — with the floor set by policy, the default by `pose settings`, a per-dispatch
opt-in to a stronger level, and the session level proved against the seal's session.

### Business value

Developers with one vendor, or whose second vendor fails, still get an accepted review; agents stop
treating another vendor as the only option; the session level is proved, not assumed.

### Constraints

The floor is part of the protected review baseline. No level below the floor approves. Session
identifiers are stored only as digests.

### Non-goals

Comparing against every implementing session (ADR alternative, rejected).

## 2. Requirements

- R1: `review.json` declares the floor per scope kind as `vendor`, `model` or `session`; existing
  values map (`different-actor` → `model`, `same-actor-separate-execution` → `session`), and
  `delegated_review` no longer raises a declared `session` floor.
- R2: `pose settings` holds the default level, refused below the floor; `pose delegate review` and
  `pose review batch run` take `--independence` that raises it, and refuse a weaker one.
- R3: Routing dispatches the default level first and descends one level at a time down to the
  floor, never below it.
- R4: A review run records the digest of its reviewer session; at the session level the approval is
  refused when that digest equals the seal's execution digest or the seal has none.
- R5: The attestation and closeout state the achieved level; the brief states the required floor
  apart from the independence, since it is rendered before the reviewer runs and no level is achieved yet.
- R6: The engine states the levels where an agent decides: `pose delegate agents --json` and
  `pose review bundle --explain` show the floor, the default and the level each agent reaches; an
  unavailable preferred reviewer yields a `next_action` naming the next level the floor allows, not
  only a wait or an action request.
- R7: The docs and skills say it the same way: `review-and-trust.md` gets a levels table (level,
  what differs, how it is proved, when to use it), the `pose-delegate` skill gets a "choose the
  level" step saying another vendor is preferred, not required, `POSE.md` lists `--independence`
  and the settings key, and the AGENTS.md template gets one contract line; a docs test fails when a
  shipped doc calls another vendor mandatory, and when the levels table differs from the levels
  the engine defines (one source of truth, so an agent never has to interpret).

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-10-reviewer-independence-levels.md
- created: .pose/specs/2026-12-10-pose-reviewer-independence-levels.md
- created: pose-mcp/internal/pose/reviewer_levels.go
- created: pose-mcp/internal/pose/reviewer_levels_test.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/delegate_handoff.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/reviewer_independence_routing_test.go
- modified: pose-mcp/internal/pose/review_assurance.go
- modified: POSE.md
- modified: AGENTS.md
- modified: locales/pt-BR/POSE.md
- modified: locales/pt-BR/AGENTS.md
- modified: docs-site/docs/review-and-trust.md
- modified: .agents/skills/pose-delegate/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/AGENTS.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-delegate/SKILL.md
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/pose/delegated_review_adoption_test.go
- modified: pose-mcp/internal/pose/review_policy_baseline.go
- modified: pose-mcp/internal/cli/delegate_handoff_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- modified: pose-mcp/internal/cli/review_batch_test.go
- created: pose-mcp/internal/pose/reviewer_levels_floor_test.go
- created: pose-mcp/internal/cli/reviewer_independence_round30_test.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- created: pose-mcp/internal/cli/reviewer_independence_round31_test.go
- created: pose-mcp/internal/pose/review_attestation_level_round31_test.go
- modified: pose-mcp/internal/pose/review_draft_check.go
- created: pose-mcp/internal/cli/reviewer_independence_round32_test.go
- created: pose-mcp/internal/pose/review_attestation_level_round33_test.go

### Delivery targets
- capability:reviewer-independence-levels module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/reviewer_levels.go

## 4. Tasks

- [x] Floor in review.json and its mapping (R1)
- [x] Default in pose settings and --independence (R2)
- [x] Routing bounded by the floor (R3)
- [x] Session digest on the run and the seal comparison (R4)
- [x] Disclosure (R5): achieved level in attestation and closeout; required floor in brief /21
- [x] Levels in agents, explain and next_actions (R6)
- [x] Docs, skill, POSE.md, AGENTS.md template and the docs test (R7)

## 5. Decisions
- D1: Only the sealing session is compared (ADR decision 5): pair review across sessions is allowed.

## 6. Validation

### Strategy
Unit tests per requirement, and a dispatch fixture per level with a mutation proof of each refusal.

### Requirement trace
- R1 [satisfied] test:TestReviewIndependenceFloor
- R2 [satisfied] test:TestIndependenceDefaultAndOptIn
- R3 [satisfied] test:TestRoutingStopsAtTheFloor
- R4 [satisfied] test:TestSessionLevelIsProvedAgainstTheSeal
- R5 [satisfied] test:TestAchievedLevelIsDisclosed
- R6 [satisfied] test:TestAgentsShowTheLevels
- R7 [satisfied] test:TestDocsDoNotMandateAnotherVendor

R5 is whole since brief template /21: TestAchievedLevelIsDisclosed covers the assurance, and
TestReviewBriefIsRenderedFromTheBundleDeterministically requires the floor line in the brief.

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-10: R1 and R4. `reviewer_floor` in review.json (vendor, model, session) is sealed in the plan; a
  declared session floor no longer raises delegated review to different-actor; the review run's
  session digest is compared with the seal's execution digest (the same digest scheme), failing
  closed without either. Mutations of the session comparison, the floor mapping and the validation
  fail the tests.
- 2026-12-10: R3. Review dispatch and handoff mark ineligible every agent that cannot reach the
  plan's floor (a different-actor plan without a floor needs another vendor or model, closing the
  routing step that dispatched a same-model reviewer it would refuse). Mutations of the vendor
  floor and the legacy mapping fail the test.
- 2026-12-10: decisions from the maintainer — floor `model`, default `vendor` in pose-dist; only the
  sealing session is compared; no session trailer.
- 2026-12-10: R2.
- `review.independence_default` (vendor, model ou session; padrão vendor) é o nível que o roteamento tenta primeiro. `pose settings set` recusa um valor abaixo do piso mais forte que o `review.json` declara.
- `pose delegate review` e `pose review batch run` recebem `--independence`. A flag só eleva o nível: um valor mais fraco que o padrão é recusado. Quando dada, ela é também o piso daquele despacho, porque quem opta por um nível mais forte insiste nele.
- O roteamento (`routeByIndependence`, no despacho e no handoff) tenta os agentes que alcançam o nível de partida e desce um nível por vez até o piso do plano, nunca abaixo dele.
- Testes: `TestIndependenceDefaultAndOptIn` e `TestTheIndependenceDefaultIsRefusedBelowTheFloor`. As mutações da recusa nas configurações, da recusa do opt-in mais fraco e do piso elevado pelo opt-in reprovam.
- 2026-12-10: R5, parte 1. A garantia exibida em `review.assurance`, `closeout.review_assurance`, `review_verify.assurance` e na atenção do estado diz `reviewer level vendor|model|session`. O nível é derivado na renderização (`RunReviewerLevel`) dos campos que o registro já tem, e `ReviewRunAssurance` não ganhou campo: ele é serializado em registros persistidos, e um campo novo mudaria bytes que são derivados de novo. O nível session aparece com a ressalva da sua prova (R4). Falta o brief declarar o nível, e por isso a R5 ainda não está rastreada. Teste: `TestAchievedLevelIsDisclosed`.
- 2026-12-10: R6, parte 1.
- `pose delegate agents --json` traz `reviewer_levels`: os níveis do mais forte ao mais fraco, o padrão, o piso por tipo de escopo e a nota de que outro vendor é preferido, não obrigatório. Com `--lead`, cada agente traz o `reviewer_level` que alcança.
- A ação `handoff` de um run parado nomeia o agente e o nível que ele alcança. O roteamento desce até o piso, então um revisor preferido indisponível não fica só numa espera.
- Falta o `pose review bundle --explain`, e por isso a R6 ainda não está rastreada. Teste: `TestAgentsShowTheLevels`.
- 2026-12-10: R7.
- `review-and-trust.md` ganhou a tabela de níveis (nível, o que difere, como se prova, quando usar).
- A skill `pose-delegate` (en e pt-BR, raiz e scaffold) ganhou o passo de escolher o nível: outro vendor é preferido, não obrigatório, e o handoff segue para o próximo nível que o piso permite.
- O `POSE.md` (en e pt-BR, raiz e scaffold) ganhou o parágrafo dos níveis com `--independence` e `review.independence_default`, e a sinopse.
- O modelo do `AGENTS.md` ganhou uma linha de contrato (en e pt-BR).
- `TestDocsDoNotMandateAnotherVendor` falha quando um doc distribuído chama outro vendor de obrigatório e quando a tabela difere de `ReviewerLevels`. O teste reprovou as duas sondas, uma frase proibida na skill e uma linha da tabela trocada.
- 2026-12-10: R6, parte 2. O `pose review bundle --explain` imprime `review_bundle.reviewer_levels`, com o piso do plano, o padrão, os níveis e a nota de que outro vendor é preferido, não obrigatório. Com isso a R6 está inteira e rastreada em `TestAgentsShowTheLevels`, que também cobre a explicação do bundle.
- 2026-12-10: a linha `review_bundle.reviewer_levels` passou a ser impressa pelo renderer. Com o `Fprintf` direto, o teste `TestDirectPrintSitesOnlyShrink` falhava, e a validação do prepare da rodada 24 o pegou.
- 2026-12-10 (rodada 24): F1 (high), F2, F3, F4, F6 e F9. O baseline protegido aplica o piso do baseline e restaura um piso enfraquecido. O `same-actor-separate-execution` legado com revisão delegada vira o piso session, como a ADR diz (`EffectiveReviewerFloor`). Todo nível de revisor, inclusive session, é provado por run assinado; aprovação e assurance leem o mesmo predicado. Um `--agent` nomeado é checado contra o piso e o opt-in. Uma espera num nível mais forte não esconde um agente disponível num nível mais fraco permitido. O nível divulgado é só o verificado contra o bundle (senão `unproved`). `reviewer_floor` recusa tipos de escopo desconhecidos. Cada correção tem um mutante que reprova o seu teste.
- 2026-12-10 (rodada 24): F7, F8 e F10. O run registra o `--independence` do dispatch; continuação e handoff roteado ficam sob ele (o teste com um agente do mesmo vendor: sem opt-in o handoff vai para ele, com opt-in vendor é recusado; o mutante que passa "" reprova). `delegate agents` reporta o piso efetivo, inclusive o legado, e `review bundle --explain` lista o nível que cada agente alcança. O docs-site deixou de dizer que delegação sempre exige outro ator, e o teste de docs reprova o texto antigo.
- 2026-12-10 (rodada 24, F5): o template `review-brief/21` acrescenta `- reviewer floor: <nível>` ao cabeçalho. Assim, um piso vendor e um piso model não se leem mais iguais no brief. O `/20` continua renderizando como foi publicado (o golden do `/20` não mudou e o do `/21` foi registrado). Mutante sem a linha: reprova. Com isso o R5 fica completo (atestação, closeout e brief).
- 2026-12-10 (rodada 24, regressão local): `TestOnlyTheSigningGateIsReadFromLivePolicy` lê o corpo de `validateBundleAttestationWith` atrás das leituras ao vivo da política. O predicado compartilhado escondia `policy.DelegatedReview` dentro de outra função. Agora recebe o booleano do ponto de chamada, onde a leitura ao vivo fica visível. O validate pegou isso antes do push.
- 2026-12-11 (rodada 26, N38): o batch run aceitava qualquer valor de --independence e só o repassava a grupos novos. Agora um nível desconhecido é recusado antes de qualquer close, retomada ou despacho, como no pose delegate review. Coberto em TestAParallelismAboveTheCeilingIsRefusedBeforeAnyStep, mutação morta. A comparação com o padrão segue com o roteamento do despacho.
- 2026-12-11 (rodada 26, N32): pose delegate handoff --to <agente> só checava propósito e adapter; o --to auto respeitava o piso e o opt-in do despacho anterior. Agora um agente nomeado, numa continuação nova, passa pela mesma verificação (namedAgentReachesFloor com o opt-in do run anterior). TestAHandoffKeepsTheDispatchOptIn ganhou o caso, mutação morta.
- 2026-12-11 (rodada 26, N37): o roteamento nomeado e o automático só aplicavam o --independence quando a prova delegada era exigida; na delegação legada o pedido era gravado e não cumprido. Agora um opt-in explícito vale sempre. TestAnExplicitIndependenceIsEnforcedWithoutDelegatedProof, mutação morta; TestAHandoffKeepsTheDispatchOptIn passa a detectar a implementação (openai) para que o agente parado alcance o opt-in.
- 2026-12-11 (rodada 26, N35): PlanReviewerFloor devolvia session quando um piso declarado dizia session, mesmo com um perfil exigindo different-actor; o roteamento aceitava um agente que a verificação recusaria. O piso efetivo passa a ser o mais forte entre o declarado e o que a independência exige. TestADifferentActorPlanFloorIsAtLeastModel.
- 2026-12-11 (rodada 26, N31): no nível session, a ordem padrão de passos (other-model, wait, same-model) escolhia esperar o reset de um agente limitado e escondia um agente do mesmo modelo disponível agora. Em cada nível, um wait só fica quando nenhum agente do nível está disponível sem ele (withoutWaitStep). TestTheSessionTierRoutesAnAvailableAgentBeforeWaiting, mutação morta.
- 2026-12-11 (rodada 26): N34 — EffectiveReviewerFloor normalizava uma chave ausente como same-actor e devolvia session, então a delegação adotada sem declaração planejava session e o ramo de piso model (R1) nunca era alcançado; agora só uma independência declarada é mapeada. N33/N34 — PlannedReviewerFloor e GovernedReviewKinds (perfis, pisos e independências) resolvem o piso de cada tipo governado; a varredura de settings (StrongestPlannedReviewerFloor) e o JSON de agentes usam a mesma resolução. As instâncias pose-dist e Harne8 declaram same-actor explicitamente e não mudam. TestThePlannedFloorOfEveryGovernedKind, duas mutações mortas.
- 2026-12-11 (rodada 26, N39): o R5 pedia o nível alcançado no brief, mas o brief é renderizado antes do revisor rodar, quando nenhum nível foi alcançado; um nível de rodada anterior é de outro run e não aprova este. O R5 passa a exigir o nível alcançado na atestação e no closeout (TestAchievedLevelIsDisclosed) e, no brief, o piso exigido separado da independência (/21). Sem novo template.
- 2026-12-11 (rodada 27, N401, N402, N403): batch run recusa na entrada um --independence mais fraco que review.independence_default, antes de assentar aprovações ou retomar runs (antes só grupos novos o repassavam ao dispatch). EffectiveReviewerFloor devolve o mais forte entre o floor declarado e o que a independência do tipo exige, então settings e agents relatam model quando session convive com different-actor, como o planejamento faz. Um reviewer_floor sem delegated_review: true é recusado ao ler a política, porque nenhum dispatch o aplicaria. Os fixtures de floor passam a declarar uma política delegada válida e um POSE_ISSUER_HOME temporário (um deles passava a primeira asserção porque a política nem era lida). Testes em review_batch_test, TestAFloorIsReportedAsPlanningEnforcesIt e TestTheIndependenceDefaultIsRefusedBelowTheFloor; as três mutações reprovam.
- 2026-12-12: Round 28 N507: handoff routing keeps the predecessor's accepted opt-in as its floor without revalidating it against a default that rose; the default still leads the preference. N508: a plan whose floor is above session is routed by level whether or not delegated proof is adopted.
- 2026-12-12: Round 30 N701: an empty --independence given to pose review batch run is refused as no level, not run with the default. N702: retiring delegated review removes a declared reviewer_floor, which the policy refuses without delegated review, so adopt delegated-review --off works for floored policies. N704/N708: where the plan declares a floor, a same-model candidate is selected for the session level only when the seal records its execution digest and the agent captures its session, in automatic routing and for a named agent, so a reviewer verification would refuse is never dispatched. N706: a --independence weaker than the project's default is a usage error refused before availability, never a missing agent that opens a maintainer request. Tests TestAWeakerIndependenceIsRefusedBeforeAvailability, TestRetiringDelegatedReviewRemovesTheFloor, the N704/N708 cases of TestTheSessionTierRoutesAnAvailableAgentBeforeWaiting (whose same-model agent now captures its session under a seal with its digest) and the N701 case in review_batch_test.go; a mutation fails each.
- 2026-12-12: Round 31 N805: the adoption paragraph in both languages and scaffold copies says a run at the plan's reviewer floor is required (another vendor or model by default, a session where reviewer_floor declares it) and that a disabled decision is the other way to same-actor-separate-execution; TestDocsDoNotMandateAnotherVendor catches both former formulations and reads locales/pt-BR/AGENTS.md (mutations: FAIL).
- 2026-12-12: Round 31 N804: handoffAgentCheck applies sessionLevelUnprovable at a session floor, as a named dispatch does, so a same-model agent without session capture or a seal without its execution digest is refused before the handoff is planned. Test TestAHandoffRefusesAnUnprovableSessionLevel (mutation: FAIL).
- 2026-12-12: Round 31 N803: every auto-routed review goes through routeReviewByLevel, from the default level down to the plan's floor, so a legacy same-actor-separate-execution plan with prefer any takes an available other vendor before a listed twin. Test TestALegacyPlanTakesAnotherVendorFirst (mutation: FAIL).
- 2026-12-12: Round 31 N801: without --seal, review bundle --explain resolves the sealed bundle that governs the prepared content (Store.GoverningSealedReviewBundle, the seal's own lookup) and reports each agent's level against its implementation instead of unknown. TestTheLevelsReportTheEffectiveFloorAndEachAgent extended (mutation: FAIL).
- 2026-12-12: Round 31 N802: without --lead, delegate agents resolves the session's implementation as a seal does (SealingIdentity with the configured lead models) and sets reviewer_level on every row, or an explicit unknown naming --lead when no session is detected. Test TestEveryAgentRowCarriesAReviewerLevel (mutation: FAIL).
- 2026-12-12: Round 31 N807, by the maintainer's decision (a new schema_version): ReviewAttestationSchemaVersion is 2; a run-backed attestation states in its run reference the reviewer level its run's verified proof established (vendor, model, session or unproved), set by the conclusion and by every signing, preview and recording path, signed with the rest; verification refuses a stated level the proof does not establish. Schema 1 records, which state none, are still read, a schema 1 envelope keeps its signed schema, and futureSchema is per kind. Documented in the four POSE.md copies. Test TestARunBackedAttestationStatesItsVerifiedReviewerLevel (mutations of the verification and the schema rule: FAIL; removing the conclusion's assignment survives, the signing path states the same level).
- 2026-12-13: Round 32 blockers N901, N903 and N905: the conclusion signs, and verification compares, the level runLevelAgainstSeal derives from the run's session and the sealing session, so a same-model review in another signed session states session instead of being refused as unproved (N901; TestTheSignedLevelIsDerivedAgainstTheSeal covers the derivation; no fixture reaches a same-model signed conclusion, so the ordering itself has no test: its mutation survives); delegate agents --lead <vendor> resolves the model through SealingIdentity, as sealing does, so routing.lead_models applies to the level shown (N903, TestABareLeadVendorTakesItsConfiguredModel); a bundle sealed with a known lead and no implementing execution is refused before any agent launches, for a dispatch that requires delegated proof and for a handoff, under same-actor-separate-execution and different-actor (N905, TestASealWithoutExecutionIsRefusedBeforeLaunch). Mutations: FAIL, except the N901 ordering noted.
- 2026-12-13: Round 33 N1001 and N1002 (medium, regressions of 69587a5bc, fixed on merit): VerifyReviewRunProofForReading derives the reviewer level against the seal, as verification does, so review attest --run --run-proof --sign labels an unlabeled reference with the level that verifies (N1001; TestAnUnlabeledRunReferenceTakesTheLevelVerificationDerives checks the consistency on the vendor-level fixture, where the mutation survives: the same-model case needs a recorded reviewer session the fixture does not produce). The missing-execution refusal applies to review dispatch only; smoke and adjudication record no authority claim and are not refused (N1002; mutation fails).
- 2026-12-13: Batch round 34 follow-up N1104: when the settings or the review policy cannot be read, delegate agents --json reports reviewer_levels_error and exits 1 instead of leaving the levels out.

### Follow-ups
