---
slug: pose-approval-outlives-other-specs-changes
status: done
created_at: 2026-12-14
completed_at: 2026-12-15
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:approval-outlives-other-specs-changes
---

# Spec: Uma aprovação sobrevive às mudanças de outras specs e fecha antes das dependências

## 1. Intent

### Goal

Uma spec aprovada deixa de ser revisada de novo por causa de mudanças que outras specs fizeram, e fecha sem esperar dependências ainda em andamento. O sinal da dependência aberta continua no `pose check`, apontando para a spec que deve o trabalho.

### Business value

Entre 2026-12-10 e 2026-12-14, specs já aprovadas foram revisadas de novo até 15 vezes: parallelism-follows teve 15 aprovações em 17 runs, cache-family 14, path-resolver 13 e groups-fit 11. Cada revisão é uma sessão inteira de revisor, em tempo e tokens, e volta com follow-ups novos sobre código já aprovado.

Há duas causas, medidas na rodada 44:

- O carry da aprovação compara o plano campo a campo, e o plano sela os digests de conteúdo da estrutura (`structure.input_digest` e `structure.subject_digest`). Um commit de outra spec num arquivo compartilhado muda esses digests, e o carry recusa antes de chegar ao histórico que provaria que só outras specs mexeram. path-resolver, groups-fit e parallelism-follows foram seladas de novo só por isso.
- O close de uma spec aprovada espera as dependências, e enquanto espera ela continua em andamento e volta a cada rodada.

### Constraints

A aprovação continua presa ao change set da própria spec: um commit com o trailer dela, ou um commit sem trailer de outra spec conhecida nos caminhos dela, ainda derruba o carry. Uma spec sem aprovação continua sem fechar. A dependência que nunca chega a done não some: vira erro no `pose check`.

### Non-goals

Revisar só o delta de cada rodada (recusado pelo mantenedor: a rodada revisa a spec inteira). Mudar a regra de start do modo adiado, que continua aceitando dependências em andamento. Mudar o que o plano sela.

## 2. Requirements

- R1: O carry de uma aprovação compara o plano preparado com o aprovado sem os dois digests de conteúdo da estrutura (`structure.input_digest` e `structure.subject_digest`). Todo o resto do plano, do escopo, da atribuição, dos change sets, da base, das entradas consumidas, dos gates e dos contratos continua tendo de ser igual, e a caminhada do histórico continua decidindo se algum commit da própria spec, ou sem trailer de outra spec, mexeu nos caminhos dela (ADR `2026-12-14-an-approval-is-carried-over-the-changes-of-other-specs`).
- R2: Quando o `review batch prepare` sela de novo uma spec que tinha aprovação, a linha dela diz por que a aprovação não foi carregada.
- R3: O close de uma spec aprovada não espera dependências locais que não estão done, em nenhum modo: nem o passo de contexto do plano de closeout, nem o `review batch` (ADR `2026-12-14-an-approved-spec-closes-ahead-of-its-dependencies`, que substitui a regra de close de `pose-settings-and-deferred-gates-mode` R6). O plano de closeout registra, no passo de contexto, cada dependência local que não estava done, com o status dela.
- R4: O `pose check` avisa, para cada spec local que não está done e da qual uma spec done depende, quais specs done fecharam antes dela. Quando essa dependência está `abandoned` ou `superseded`, o `pose check` reporta um erro na spec done.
- R6: Quando o run que aprovou estava preso ao checkout que revisou (a cabeça do lote, ou o checkout que o bundle selou), o carry confere o conteúdo revisado nesse checkout, e não no head do change set. Sem checkout preso, o head do change set continua sendo a âncora e precisa conter o conteúdo revisado.
- R5: A documentação do modo adiado (`gates.mode`) e do close diz a regra nova.

## 3. Technical Plan

R1 muda só a comparação de `approvalCarries` em `review_bundle.go`: copia os dois planos, zera os dois digests da estrutura nas cópias e compara. O resto da função e a caminhada de `approvalCarriesHereWhy` ficam como estão.

R2 lê o motivo que `VerifyReviewBundle` já guarda nos avisos (`approval not carried: ...`) e o põe na razão do escopo selado no `review batch`.

R3 tira o bloqueio de `openSpecDependencies` no passo de contexto de `closeout_plan.go`, que passa a terminar com o detalhe das dependências abertas, e tira a espera de `closeWaitsOn` do close do `review batch`.

R2 só diz o motivo de uma spec que um lote terminado registrou aprovada, ou pulada por já estar aprovada. Uma spec que nunca foi aprovada não recebe motivo, porque não tinha o que carregar.

R6 vem do fechamento do lote 44: `pose-instance-cache-family` não fechava porque o carry conferia o conteúdo revisado no head do change set (o último commit próprio), que nunca teve as mudanças que outras specs fizeram depois nos arquivos compartilhados. O run revisou a cabeça do lote, que tem esse conteúdo, e a prova do run autentica esse checkout. A checagem passa para ele, e a caminhada do histórico começa ali.

R4 entra no bloco de dependências do `pose check`, que já monta o grafo local com o status de cada spec. O critério é durável e não precisa de registro novo: uma dependência sem `completed_at` nunca chegou a done. Se ela está aberta, é aviso. Se terminou `abandoned` ou `superseded` sem `completed_at`, é erro na spec done. Uma dependência concluída e depois substituída não deve nada.

Os testes de carry que usavam `depends_on: alpha` para manter beta aprovada sem fechar passam a usar um seam de teste (`batchCloseHeld`), que segura o close no mesmo ponto. Os dois testes que cobriam a espera por dependências no lote (`TestTheBatchPreflightReadsATypedLocalDependency` e `TestTheBatchPreflightWaitsOnAnOpenRoadmap`) saem com a função `closeWaitsOn`.

### Artifacts
- created: .pose/specs/2026-12-14-pose-approval-outlives-other-specs-changes.md
- created: .pose/adr/2026-12-14-an-approval-is-carried-over-the-changes-of-other-specs.md
- created: .pose/adr/2026-12-14-an-approved-spec-closes-ahead-of-its-dependencies.md
- created: .pose/starts/pose-approval-outlives-other-specs-changes.json
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/pose/settings.go
- modified: docs-site/docs/settings.md
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/pose/approval_outlives_other_specs_test.go
- created: pose-mcp/internal/cli/approval_outlives_other_specs_test.go
- created: pose-mcp/internal/pose/approval_carry_reviewed_checkout_test.go
- modified: pose-mcp/internal/pose/start_test.go
- modified: pose-mcp/internal/cli/review_batch_close_waits_test.go
- modified: pose-mcp/internal/cli/fixes_round28_test.go
- modified: pose-mcp/internal/cli/publish_round36_test.go
- modified: pose-mcp/internal/cli/review_approval_carry_test.go
- modified: pose-mcp/internal/cli/review_approval_carry_anchor_round30_test.go
- modified: pose-mcp/internal/cli/review_approval_carry_batch_round31_test.go
- modified: pose-mcp/internal/cli/review_approval_carry_live_round32_test.go

### Delivery targets
- capability:approval-outlives-other-specs-changes module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 5. Decisions

### Decision D1
- Basis: R3
- Minimal option: manter a espera do close pelas dependências
- Selected option: a spec aprovada fecha antes das dependências; o sinal vai para o `pose check`
- Rationale: decisão do mantenedor em 2026-12-14 (ADR `2026-12-14-an-approved-spec-closes-ahead-of-its-dependencies`)
- Consequences: substitui a regra de close de `pose-settings-and-deferred-gates-mode` R6 e o R4 de `pose-operator-scripts-become-verbs`, que estão done. O trace desta última aponta para `TestAnApprovalWhoseDependenciesAreOpenIsNotClosed`, que passa a se chamar `TestAnApprovedSpecClosesAheadOfItsDependencies`; numa spec done, `pose lint-spec` só avisa da ref, e o histórico não é reescrito.
- Falsifier: uma dependência que nunca chega a done sem que o `pose check` acuse

## 6. Validation

### Strategy
Cada requisito tem um teste que reprova antes da mudança: um carry com só os digests da estrutura diferentes passa, e com qualquer outro campo diferente não passa; um plano de closeout com dependência aberta chega ao passo seguinte e registra a dependência; o `pose check` avisa e dá erro conforme o status da dependência.

### Requirement trace
- R1 [satisfied] test:TestACarryIgnoresOnlyTheStructureDigests
- R2 [satisfied] test:TestASealedApprovalSaysWhyItWasNotCarried test:TestAnApprovalSentBackForAFixHeldAnApproval
- R3 [satisfied] test:TestAnApprovedSpecClosesAheadOfItsDependencies test:TestADependencyQualifiedWithThisProjectIsLocal
- R4 [satisfied] test:TestCheckPointsAtTheDependencyADoneSpecClosedAheadOf test:TestCheckFollowsAnXrefToThisProject
- R6 [satisfied] test:TestACarryIsAnchoredAtTheCheckoutTheRunReviewed
- R5 [satisfied] test:TestTheSettingsPageFollowsTheRegistry

## 7. Final Report

### Execution log
- 2026-12-14: spec escrita depois da rodada 44, com as duas ADRs, por decisão do mantenedor (direção "(a) + (b)", implementar já).
- 2026-12-14: R1–R5 implementados; testes das áreas de lote, carry, check, close e start passaram; mutantes c1, r2a, r2b, r3a, r4a, r4b e r4c mortos.
- 2026-12-14: R6 — o carry confere o conteúdo no checkout preso ao run (cabeça do lote), não no head do change set; destrava o close de pose-instance-cache-family no lote 44. Mutantes r6a e r6b mortos; testes de carry, âncora, proveniência e lote passaram (um flake EBADF conhecido passou 3/3 isolado).
- 2026-12-14: rodada 45, F1–F4 — dependências qualificadas com o id do próprio projeto (inclusive xref) contam no closeout e no pose check; uma aprovação enviada de volta para correção ainda conta como aprovação para o R2; a doc da CLI diz a regra nova. Mutantes f1a, f1b, f2 e f3 mortos.
- 2026-12-15: rodada 46 N1 (aresta local mesmo com ValidateGraph falhando) e N3 (sem run vinculado, o head do change set também precisa ter o conteúdo revisado); mutantes n1/n3 mortos
- 2026-12-15: rodada 47 Anchor3 (head do change set vem dos commits dos change sets aprovados no grafo, não de Subject.Head/CheckoutHead) e Reason3 (primeiro bloqueador da verificação, limitado, quando não há aviso de carry); mutantes a3a/a3b/r3a mortos, r3b equivalente (o escape já conserta UTF-8)
- 2026-12-15: rodada 48 Bound4 (prova do checkout separada de mover a caminhada) e Empty4 (sem bloqueador nem aviso, o estado da verificação explica a linha); mutantes b4/e4 mortos

### Follow-ups
