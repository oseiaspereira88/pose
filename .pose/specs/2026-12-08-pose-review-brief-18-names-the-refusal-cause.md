---
slug: pose-review-brief-18-names-the-refusal-cause
status: done
created_at: 2026-12-08
completed_at: 2026-12-11
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:review-brief-18
---

# Spec: A versão 18 do brief diz ao revisor a causa de uma recusa

## 1. Intent

### Goal

Uma nova versão do brief de revisão (`review-brief/18`) separa, para a ferramenta `validate`, uma recusa por disposição ou por citação de uma recusa por evidência ausente, e diz quais regras de conclusão ainda recusam um rascunho; os goldens cobrem a nova versão e os modelos de adjudicação e smoke.

### Business value

Na rodada 14 do lote, um revisor registrou a ferramenta `validate` como `failed` por "evidência ausente" quando o `draft-check` recusava só a citação; a conclusão perdia uma aprovação válida. As mudanças de texto do brief ficam juntas numa versão, porque cada versão é selada nas revisões e não muda depois.

### Constraints

As versões 1 a 17 continuam renderizando os mesmos bytes (golden). A versão nova só vale para revisões preparadas depois dela.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: O brief 18, na família de recusa da `validate`, diz que uma recusa que nomeia a disposição ou a citação da ferramenta se corrige refazendo a disposição ou a citação, e que só uma recusa que diz que a evidência está ausente leva a ferramenta a `failed` com o `rationale` que nomeia o resultado ausente.
- R2: O brief 18 liga as mensagens de pré-verificação às demais regras que recusam uma conclusão (mapeamentos de causalidade, decisão de achado, reuso), como já faz para a forma do rascunho.
- R3: Um golden por versão cobre o brief 18 com uma ferramenta `validate` com precondições e marcador de produtor sem check, e os modelos de adjudicação e smoke, renderizados de um script fixo, para que qualquer edição de texto exija versão nova.
- R4: O brief 18, na regra (n), diz que uma ferramenta `validate` sem classe de evidência respondida com `check:validate` só passa com um resultado aprovado e selado do seu componente (contrato `validate-sealed-result`, rodada 15 em lote de `pose-review-validate-answered-by-sealed-results`, N1), e o teste de ligação da pré-verificação passa a exigir essa frase em vez da isenção.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-review-brief-18-names-the-refusal-cause.md
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_brief_versions_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- modified: pose-mcp/internal/pose/review_brief_preflight_tie_test.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/review_brief_empty_round21_test.go

### Delivery targets
- capability:review-brief-18 module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

## 4. Tasks

- [x] R1: regra (n) do `review-brief/18` separa a recusa da disposição ou citação da recusa por evidência ausente.
- [x] R2: o passo do `draft-check` liga cada razão à regra que recusa.
- [x] R3: golden do `review-brief/18` com a fixture `validateBriefBundle` (ferramenta `validate` com precondição e sem cobertura de produtor, e outra sem classe), e goldens de `adjudication-brief/2` e `smoke-brief/2` de um roteiro fixo; os digests anteriores não mudaram.
- [x] R4: regra (n) diz que `check:validate` só passa com resultado aprovado e selado do componente; o teste de ligação da pré-verificação exige a frase em vez da isenção.

## 5. Decisions
- D1: D1: A versão 18 reúne todas as mudanças de texto pendentes; spec que precise mudar o brief depois desta entra na versão 19, não edita a 18.

## 6. Validation

### Strategy
Golden das versões antigas inalterado; teste em que o `draft-check` recusa só a citação e o brief 18 instrui a corrigi-la; golden novo que reprova com qualquer edição do texto.

### Requirement trace
- R1 [satisfied] test:TestTheBriefAnswersValidateWithTheSealedEvidence
- R2 [satisfied] test:TestEveryMessageThePreflightCanRefuseWithIsStatedByTheBriefOrExempt
- R3 [satisfied] test:TestEveryReviewBriefTemplateVersionRendersWhatItRenderedWhenItWasPublished
- R4 [satisfied] test:TestTheCurrentBriefNamesMissingProducerCoverage

## 7. Final Report

### Delivered scope
`review-brief/18` publicado como template corrente (ver o log de execução); a rodada 25 aprovou a spec, e o rastreio dos requisitos foi declarado para o fechamento.

### Execution log
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: `review-brief/18` publicado como template corrente; `/17` entra nos templates anteriores e renderiza os mesmos bytes; os manuais deixam de nomear a versão corrente e descrevem o que muda do `/18` em diante.
- 2026-12-09 (rodada 20): corrigidos BR18-AdjudicationGolden e BR18-SmokeSurfaceGolden. Cada tipo renderiza no golden com a forma de argumento do seu despacho: adjudicação sem script de smoke, e smoke com uma superfície e com nenhuma. Os digests gravados de `adjudication-brief/2` e `smoke-brief/2` foram regravados uma vez, porque cobriam uma renderização sem essas seções; o texto dos templates não mudou. Um teste afirma as seções (`TestTheKindGoldensRenderTheirSections`), e editar a instrução de veredito ou a linha da superfície reprova o golden.
- 2026-12-09 (rodada 21, BR18-EmptyKindBranches): as frases de adjudicação sem perguntas e de smoke sem requisitos são verificadas por `TestTheKindBriefsNameAnEmptyList`, fora dos goldens publicados; as duas mutações reprovam.
- 2026-12-10 (rodada 22, N3-BR18-ExactEmptyText): o teste confere que cada frase de lista vazia é a linha inteira, não uma substring. Um texto acrescentado reprova (`TestTheEmptyListSentencesAreWholeLines`; a mutação reprova).
- 2026-12-10 (rodada 23): N4-BR18-WholeRendering — o teste passou a fixar o sha256 da renderização inteira de cada ramo vazio (adjudicação e smoke), e não só a linha da frase. Uma linha nova em qualquer ponto desses ramos agora muda o digest testado (`TestTheEmptyKindBriefsArePinnedWhole`).
- 2026-12-10 (rodada 25, aprovada; close parado por falta de rastreio): declarado o `### Requirement trace` com os testes que já cobrem cada requisito, para o fechamento.
