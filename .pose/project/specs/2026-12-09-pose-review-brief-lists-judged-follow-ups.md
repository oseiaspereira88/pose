---
slug: pose-review-brief-lists-judged-follow-ups
status: done
created_at: 2026-12-09
completed_at: 2026-12-15
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-brief-judged-follow-ups
---

# Spec: O brief de revisão lista os follow-ups já julgados, com o motivo

## 1. Intent

### Goal

O revisor sabe quais achados a spec já julgou como follow-up e por quê. Ele não os devolve de novo como bloqueio, a não ser que conteste a coerência do motivo, e então diz por que o motivo não se sustenta.

### Business value

Na rodada 21 do lote do pose-dist, quase todos os 65 bloqueios repetiam follow-ups que a rodada 20 tinha adiado com motivo registrado na spec. O revisor não via esses motivos: o brief não os mostrava. Cada repetição custou uma nova triagem e manteve specs abertas sem achado novo.

### Constraints

O texto de uma versão publicada do brief nunca muda: a seção entra numa versão nova, e as anteriores continuam renderizando o que renderizavam. Um follow-up sem motivo não é listado como julgado. O revisor continua livre para contestar um motivo.

### Non-goals

Reclassificar automaticamente um achado repetido na conclusão.

## 2. Requirements

- R1: O plano de revisão e o bundle selado registram os follow-ups abertos da spec que dizem por que esperam (`waits because`, `waits with`, `waits for`, `espera porque`, `espera com`), cada um com um id `J<n>` (qualificado pela spec quando o escopo tem mais de uma).
- R2: O brief `review-brief/19` lista esses follow-ups numa seção própria, como dados a verificar, e diz que um achado que repete um deles não é reportado de novo; quem achar o motivo incoerente reporta um achado que o contesta, nomeando o id e dizendo por que o motivo não se sustenta, com severidade e disposição próprias.
- R3: As versões anteriores do brief renderizam o mesmo texto de quando foram publicadas.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-09-pose-review-brief-lists-judged-follow-ups.md
- created: pose-mcp/internal/pose/judged_follow_ups.go
- created: pose-mcp/internal/pose/judged_follow_ups_test.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_brief_versions_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go
- created: pose-mcp/internal/pose/judged_follow_ups_reason_test.go
- created: pose-mcp/internal/pose/judged_follow_ups_round28_test.go
- created: pose-mcp/internal/pose/judged_follow_ups_round30_test.go
- created: pose-mcp/internal/pose/judged_follow_ups_round31_test.go
- created: pose-mcp/internal/pose/judged_follow_ups_round39_test.go

### Delivery targets
- capability:review-brief-judged-follow-ups module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

## 4. Tasks

- [x] Ler os follow-ups julgados da spec e selá-los no plano e no bundle (R1)
- [x] Seção e regra no `review-brief/19` (R2, R3)

## 5. Decisions
- D1: Segue o desenho dos limites aceitos (`### Accepted limits`): dados selados no plano, seção no brief e a contestação como achado próprio. O revisor não precisa de campo novo no rascunho.
- D2: Um nome em maiúsculas ligado por hífen depois de uma espera (SIGTERM-triggered, EOF-triggered, API-first, UTF8-only) é lido do lado seguro: não conta como adiamento julgado, e o follow-up aparece ao revisor. Nenhuma leitura léxica separa um evento que o worker espera de uma palavra do motivo (rodadas 45 a 49: Event23, Mixed24, Signal25, Compound26, With26, Encoding27, Event27); errar para este lado só mostra a mais um adiamento válido, o outro esconde um relatório não julgado. Decidido pelo mantenedor em 2026-12-15.

## 6. Validation

### Strategy
Teste do parser sobre o formato dos follow-ups, teste do brief que mostra a seção e a regra, e o golden das versões do brief.

### Requirement trace
- R1 [satisfied] test:TestJudgedFollowUpsAreReadFromTheSpec test:TestASealedBundleCarriesTheJudgedFollowUps
- R2 [satisfied] test:TestTheBriefListsTheJudgedFollowUps
- R3 [satisfied] test:TestEveryReviewBriefTemplateVersionRendersWhatItRenderedWhenItWasPublished

## 7. Final Report

### Delivered scope

O plano e o bundle selam os follow-ups abertos que dizem por que esperam (`ParseJudgedFollowUps`, ids `J<n>`). O `review-brief/19` os lista na seção "Follow-ups already judged" e acrescenta a regra (o): um achado que repete um deles não é reportado de novo; quem contesta o motivo abre o `summary` com `disputes <id>:` e o achado é julgado por si. A versão /18 continua renderizando o mesmo texto.

### Execution log
- 2026-12-09: pedido do usuário depois da rodada 21, em que quase todos os 65 bloqueios repetiam adiamentos com motivo da rodada 20. Testes do parser, do selo e do brief; as mutações do parser, do plano, do bundle e da seção reprovam; o golden da /19 foi gravado sem reescrever as versões publicadas.
- 2026-12-10 (rodada 23): JParser — o leitor do brief passou a remover comentários HTML, juntar bullets quebrados em várias linhas e ler só o `### Follow-ups` do Final Report, como `followups_parse.go`. JReason — o corte de 1200 bytes preserva o motivo: corta a descrição antes dele. JRead — uma leitura que falha nas specs do escopo agora vira erro do plano, em vez de lista vazia. `TestJudgedFollowUpsReadLikeTheFollowUpReader` cobre os dois primeiros, e as mutações do comentário, da junção e do motivo reprovam.
- 2026-12-10 (rodada 24): N2Empty e N2Reason. Um marcador de espera sem palavra depois dele não torna o item julgado. O motivo ocupa todo o espaço que a descrição não precisa: um motivo que cabe em 1200 bytes não é cortado, e a descrição longa fica com pelo menos um quarto. Os goldens dos briefs não mudaram. Os dois mutantes reprovam o teste.
- 2026-12-11 (rodada 26, R4Reason): com uma descrição longa, a reserva da cabeça (um quarto do orçamento) cortava o fim de um motivo de 1000 bytes que cabia nos 1200, e um motivo maior que o orçamento era cortado e ainda listado como julgado. Agora a cabeça guarda só 120 bytes e o motivo nunca é cortado; o que não cabe inteiro não é listado, e o revisor pode reportar o item de novo. TestAJudgedReasonIsListedWholeOrNotAtAll, duas mutações mortas.
- 2026-12-11 (rodada 27, N5-ReasonCapacity): a reserva fixa de 120 bytes de cabeça descartava razões que cabiam ao lado de uma cabeça menor; a cabeça mínima passa a 32 bytes (TestAReasonThatFitsBesideAShortHeadIsListed; voltar a 120 reprova). Quando nenhum follow-up é listado, o brief dizia que a spec não registra nenhum, falso se todos tinham razão longa demais; o brief /22 diz que nenhum está listado como julgado e que um item fora da lista pode ser reportado. /21 continua como renderizava; o digest de /22 foi gravado.
- 2026-12-12: Round 28 N6MarkerContext: a wait marker counts only at the start of a clause (after . ; : , — – - or an opening parenthesis, or as 'It waits'), so 'the worker waits for a lease' is no reason. N6ReasonBoundary: the head is normalized before the reason is measured, and review-brief/23 says an unlisted open follow-up may be reported even when others are listed. N6CanonicalIDs: scope members are deduplicated by canonical spec identity.
- 2026-12-12: Round 30 N8Worker: after a comma only an explicit cause (because/porque) is a deferral, so a coordinated verb of the item is not. N8Missing: 'this follow-up', 'the item' and their Portuguese forms open a reason clause as its subject. N8Empty: only the reason's own clause counts for words, not the next sentence. Test TestAJudgedReasonIsTheItemsOwnClause; a mutation fails each.
- 2026-12-12: Round 31 N9Parenthesis and N9Subject: after a comma or an opening parenthesis only a named subject (it, this, the follow-up, o item) makes a wait marker a reason, and the determiner is found after the noun is stripped. Test TestAJudgedReasonNamesTheFollowUp; the round 30 case now names its subject (mutations: FAIL).
- 2026-12-13: Round 32 N10Marker, N10Cost (follow-ups triaged fix): the reason is the first marker that opens a clause and explains itself, so an empty marker before a complete reason no longer discards the item; a clause start reads only the last two fields from the end of the text and looks through at most two named subjects, so a long run of rejected markers is no longer quadratic. Tests TestAnEmptyMarkerBeforeAReasonKeepsTheItem, TestRejectedMarkersDoNotRescanTheText (mutations: FAIL).
- 2026-12-13: Round 32 blockers N10Pronoun and N10Comma (regressions of b04e08bf): a marker right after a comma is the item's deferral unless its clause continues the same series of verbs (', then', ', and', 'and then'), restoring 'Add cache metrics, waits because ...' while keeping the coordinated-worker negative; '(it waits' is the description's own subject and judges nothing, while '(this waits' still names the item. Test TestACommaDefersAndAParenthesizedPronounDoesNot (mutations: FAIL).
- 2026-12-13: Round 33 N11CommaSeries (medium, regression of 175b892b, fixed on merit): a marker right after a comma defers the item only when it states a cause (waits because, espera porque); 'Verify the worker connects, waits for a lease and exits.' is one more verb of the series and no longer reads as a judged follow-up. TestACommaDefersAndAParenthesizedPronounDoesNot extended; mutation fails.
- 2026-12-13: Batch round 34: N12Dependency (after a comma, waits with or for a follow-up named by its identifier defers the item again, in both languages; the worker's series still does not).
- 2026-12-13: Batch round 35 Signal13: after a comma, a wait with or for an identifier defers the item only when the identifier ends the clause or a reason follows it (because, since, until, as, porque, pois, até); 'waits for SIGUSR1 and exits' stays one verb of the worker's series.
- 2026-12-13: Batch round 36 brief Ate14 and Joint14: judgedDependencyRE accepts several identifiers joined by a comma, and or e before the terminator, and a reason word ends at whitespace or the end instead of an ASCII word boundary that never follows até; Signal13 (SIGUSR1 and exits) still does not defer.
- 2026-12-13: Batch round 36 follow-ups Signal14 and Names14 (fixed on merit): judgedIDPattern is one capital, lower-case letters, digits and an optional capitalized suffix, optionally qualified by a spec (cache#J2): waits for SIGUSR1. no longer defers, while waits with N12Dependency or cache#J2 does.
- 2026-12-14: Batch round 37 brief Case15 and Cause15: a clause defers when the narrow identifier closes it, or when any identifier (mixed case and acronyms such as BusyDiagnostic5 and BP209) is followed by a reason word, which may be followed by whitespace, a comma, semicolon or colon, or the end; a signal ending the sentence (SIGUSR1.) still does not defer.
- 2026-12-14: Batch round 38 brief Signal16 (regression of a275325b4): a name of two or more capitals followed by digits, such as BP209 or SIGUSR1, is ambiguous between an item and a signal, so it defers only with because, since, porque or pois; single-letter and mixed-case identifiers keep every reason word, until, as and até included. Tested beside BP209; mutant killed.
- 2026-12-14: Round 39 Joint17: a dependency list mixing identifier shapes, such as N1 and BP209, defers with a causal word in either order; a capital name in it still never defers with a word of time or manner.
- 2026-12-14: Round 39 Space17 (follow-up fixed now): "( it waits", a parenthesis set apart from the pronoun, reads as inside it, as "(it waits" does.
- 2026-12-14: Round 40 Events18: the Joint17 branch also took a worker's events (waits for Timer1 and IRQ2 because the device requires both) for a dependency; a list holding a name of capitals now defers only after waits with or espera com.
- 2026-12-14: Round 40 Prefix18 (follow-up fixed now): waits for N1, SIGUSR1 until shutdown no longer reads N1 as closing the clause, so the name of capitals keeps its own rule; Signal18 is answered by the Events18 change (9b89853ef), and both are tested.
- 2026-12-14: Round 41 Qualified19 and Comma19: a spec-qualified name of capitals (cache#BP209) is an item in every dependency branch; after an identifier's comma, any word of letters only is prose and closes the identifier, so only an identifier with digits keeps its own rule.
- 2026-12-14 — batch round 42, brief Signal20 and Version20: after an identifier's comma a word of capitals is prose only when a word in lower case, not of time or manner, follows it; a word in lower case with digits, such as v2, is prose. Test TestACapitalSignalOrVersionAfterTheCommaKeepsItsReading.
- 2026-12-14: round 43: Event21 and Prose21 fixed; names after the comma defer only before a prose word that is not of time or manner
- 2026-12-14: round 43 follow-up Wrap21 fixed: continuations gathered in a builder
- 2026-12-14: round 44: Joint22, Signal22 and Version22 fixed
- 2026-12-14: rodada 45, Dot23/Time23/Hyphen23/Event23 — regressões de e9bd88e10 corrigidas; mutantes d23, t23, h23 e e23 mortos; testes do brief passaram.
- 2026-12-15: rodada 46 Digit24, Mixed24, Prefix24 (regressões de 6dd90a0c); o nome de sinal com hífen continua recusado (Event23); mutantes b46a/b46b mortos
- 2026-12-15: rodada 47 Signal25 (regressão de d8aceabb): SIGTERM-triggered volta a ser sinal numa espera 'for'; em 'with', API-first segue prosa; mutantes s25a/s25b mortos
- 2026-12-15: rodada 48 Compound26 e With26 (regressões de cf5dbd8fb): sinal = SIG... ou maiúsculas com dígito, em 'for' e 'with'; API-first é prosa nos dois; mutantes c26a/c26b/c26c mortos
- 2026-12-15: rodada 49 Encoding27 e Event27; decisão do mantenedor 'Lado seguro' (D2): qualquer nome em maiúsculas ligado por hífen depois de uma espera não conta como adiamento; mutantes s1/s2 mortos

### Follow-ups
- [open] Classify in the conclusion a finding whose summary repeats a judged follow-up without `disputes <id>:` (spec pose-review-brief-lists-judged-follow-ups, non-goal): waits because the brief rule is the first step and round 22 is briefed with /18; measure how often round 23 re-raises before adding engine-side matching (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] List as judged the batch triage's wait decisions of earlier runs of the scope, whose reasons live in .pose/review-triage, not only the spec's follow-ups that say why they wait (spec pose-review-brief-lists-judged-follow-ups): waits because only 168 of the 639 open follow-ups of in-progress specs state a reason in the spec today; reading the triage records needs them sealed in the bundle as inputs (owner:@pose-maintainers crit:low review:2027-01-31)
