---
slug: pose-batch-review-checks-out-the-batch-head
status: in-progress
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-review-groups-share-a-session, pose-settings-and-deferred-gates-mode
remediates:
priority: 7
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:batch-review-checks-out-the-batch-head
---

# Spec: Revisão em lote no HEAD do lote

## 1. Intent

### Goal

No modo adiado, as specs acumuladas podem ser revisadas como lote: cada run faz o checkout no HEAD do lote, onde estão a validação única e o índice do lote, e revisa só o assunto da própria spec. Como revisar (lote ou por spec) e como formar os lotes são configurações.

### Business value

No lote de 2026-12-02, 23 dos 25 runs delegados falharam antes de o revisor começar com `sealed checkout blocked: [no passed structured validation evidence is attributed to the review scope]`: cada run fazia o checkout na cabeça do próprio change set, um commit anterior à validação do lote, e o bundle preparado nesse checkout não achava evidência. O motor só move o checkout para o HEAD quando tudo entre os dois é registro derivado, o que nunca vale num lote. Decisão do mantenedor em 2026-12-02 (opção A).

### Constraints

Emenda a regra da spec `pose-review-subject-includes-its-index` (checkout só sobre registros derivados) para o run em lote: o checkout pode passar por commits de outras specs, que o run grava e o brief lista. A independência e a procedência de cada run não mudam.

### Non-goals

Despacho automático das revisões (`pose-flow-automated-dispatch`). Mudar a identidade do bundle.

## 2. Requirements

- R1: `pose delegate review --batch-head` (sozinho ou com `--group`) faz o checkout do run no HEAD do repositório quando ele descende do commit de checkout do bundle; o run grava a base do checkout, os commits de outras specs entre os dois e as entradas do assunto que eles mudaram, e o brief os lista. Um HEAD fora do ramo é recusado antes de qualquer run; um grupo fixa um HEAD e confere todos os membros contra ele antes de iniciar o primeiro. Um run em lote no próprio commit do bundle também é gravado como do lote.
- R2: A evidência da validação do lote, no HEAD, é a que o bundle preparado no checkout do run encontra; a regra de atribuição de evidência ao escopo não muda.
- R3: `pose settings` registra `review.deferred_mode` (`batch`, `per-spec`, `auto`; padrão `auto`): em `auto`, o motor propõe o modo pelo tamanho do lote e o agente pede o aceite do usuário antes de despachar.
- R4: `pose settings` registra `review.batch_grouping` (`accumulation`, `auto`; padrão `auto`): em `accumulation`, o lote é o que acumulou até o teto, em grupos de no máximo seis, em ordem; em `auto`, os grupos vêm de `pose review groups`, julgados pelo agente.
- R5: O lote em andamento é revisado por esse caminho, e a medição de tempo e consumo é registrada (R5 de `pose-review-groups-share-a-session`).

## 3. Technical Plan

O checkout do lote é escolhido pelo run (`Store.WithBatchHead`, `batchHeadCheckout`), não selado no bundle (D1). As conferências que comparavam o commit do run com o do bundle passam por `runCheckoutMatches`, que aceita um descendente para um run em lote; as entradas que commits posteriores mudaram saem da comparação de materialização (`materialEntriesFor`). A seção do brief (`reviewBatchSection`) é derivada só dos campos gravados no run, e o verificador a reconstrói igual; a retomada e o handoff a levam adiante. As configurações entram no registro de `settings.go`, e o estado do modo adiado propõe o modo de revisão.

### Artifacts
- modified: pose-mcp/internal/pose/common_operation_test.go
- created: pose-mcp/internal/pose/review_batch_head.go
- created: pose-mcp/internal/cli/delegate_review_batch_head_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/settings_test.go
- modified: pose-mcp/internal/cli/delegate.go
- modified: pose-mcp/internal/cli/settings_cmd.go
- modified: pose-mcp/internal/cli/help_catalog.go
- created: pose-mcp/internal/pose/review_batch_head_test.go
- modified: docs-site/docs/cli.md
- modified: .pose/specs/2026-12-02-pose-batch-review-checks-out-the-batch-head.md
- created: pose-mcp/internal/pose/review_batch_head_round41_test.go

### Delivery targets
- capability:batch-review-checks-out-the-batch-head module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### Accepted limits
- L1: Num run em lote, uma entrada do assunto cujo conteúdo no HEAD do lote difere do selado aparece no checkout com o conteúdo do HEAD; ela é verificada pelos objetos do commit do bundle, sai da comparação com as árvores e o brief a nomeia. Aceito porque o selo lê o conteúdo da árvore de trabalho, então um bundle selado no HEAD do lote, como o lote sela, já guarda esse conteúdo, e um bundle mais antigo é recusado como substituído antes de despachar.
- L3: Um submódulo cujo gitlink um commit posterior mudou fica fora da materialização de gitlinks do checkout do lote. Aceito porque é o mesmo caso da L1 para um gitlink, e o checkout mostra o gitlink do HEAD do lote.
- L2: A lista de commits do brief é limitada a 400; o run grava todos até 2.000 commits no intervalo, e acima disso só os que mudaram entradas do assunto (D5). Aceito porque um lote maior que isso já passou do teto do modo adiado, e o que o revisor precisa de um intervalo longo é o que tocou o assunto.

## 5. Decisions

- D1: O checkout do lote é do run, não do bundle. A identidade do bundle é o conteúdo, e a verificação de um escopo casa o bundle selado com o preparado por esse conteúdo; gravar o HEAD do lote no bundle mudaria essa identidade ou a deixaria dependente de uma ref. No run, ele é como a sessão: diz onde e como a revisão foi feita, e a procedência o liga. Os bundles já selados do lote servem sem novo selo.
- D2: Um run em lote é aceito para o bundle quando o commit dele descende do commit de checkout do bundle; os commits no meio ficam gravados no run e são conferidos pela ancestralidade, não por classe de caminho como no checkout administrativo.
- D3: A proposta de `auto` é pelo tamanho: dois ou mais specs esperando compartilham a validação do HEAD do lote, então o motor propõe o lote; com um, por spec. A correlação entra na formação dos grupos (`review.batch_grouping`), não na escolha do modo.

- D4 (rodada 1 de revisão): cada entrada do assunto tem de guardar o conteúdo selado no commit do bundle ou no HEAD do lote, lido dos objetos do Git; as que diferem no HEAD ficam fora das comparações com as árvores (origem, checkout, gitlinks e verificação posterior) e são gravadas no run. O histórico é lido com enquadramento por NUL, o parser de trailers do motor e teto de 2.000 commits, sob o contexto do processo; um commit compartilhado com outra spec é mantido. O texto do repositório vai ao brief como JSON dentro de um bloco rotulado como dados, com assuntos cortados em fronteira de caractere. No modo de acúmulo, o motor materializa os grupos até o teto; sem specs esperando, não há proposta.
- D5 (decisão do mantenedor em 2026-12-14, emenda a D4): um intervalo acima do teto de 2.000 commits não é mais recusado. Na rodada 41, três specs estáveis ficaram sem revisão porque a cabeça do lote estava 2.099 commits à frente do checkout do bundle, e este projeto faz cerca de 2.000 commits em 12 dias. Acima do teto, o run grava o tamanho do intervalo (`batch_commits_range`) e só os commits de outras specs que mudaram entradas do assunto, os 2.000 mais novos deles; os caminhos vão pela entrada padrão, literais. O brief diz o corte. Abaixo do teto, nada muda no run nem no brief.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisar o lote por este caminho (R5)
- [ ] Revisão e fechamento

## 6. Validation

### Strategy
Teste de ponta a ponta com o agente falso de rodadas num repositório em que o HEAD está um commit de outra spec à frente do bundle; teste de procedência assinada de um run em lote; teste de unidade da proposta de modo. A R5 é o próprio lote.

### Requirement trace
- R1 [satisfied] test:TestDelegateReviewChecksOutTheBatchHead
- R2 [satisfied] test:TestRunProvenanceReplaysTheBatchHeadSection
- R3 [satisfied] test:TestDeferredReviewModeFollowsItsSetting
- R4 [satisfied] test:TestDeferredReviewModeFollowsItsSetting
- R5 [deferred-integration: medido na revisão em lote das specs em andamento, que usa este caminho]

### Execution log
- 2026-12-14: Rodada 41, mesmo caso no checkout: a conferência das entradas seladas contra o checkout passa a usar o bundle material, sem as entradas que o lote moveu, como as comparações de árvore já faziam; antes, uma entrada mostrada com o conteúdo do HEAD do lote reprovava o run com "sealed checkout inputs differ". Coberto pelos testes de batch head existentes e pelo run real do relocation-journal; não há teste de unidade isolado desta troca.
- 2026-12-14: Rodada 41, pré-voo do relocation-journal: uma entrada que outra spec apagou antes do commit de checkout do bundle, ausente na base e no HEAD do lote, passa a ser mostrada como mudada depois (ausente), não recusada; o selo já aceitou essa deleção como substituição. Uma entrada com outro conteúdo na base continua recusada. Teste `TestAnEntryDeletedBeforeTheCheckoutIsShownGone`; o mutante reprova.
- 2026-12-14: D5: acima do teto, o run grava o tamanho do intervalo e só os commits que mudaram entradas do assunto, sem recusar. Teste `TestARangePastTheBoundRecordsTheSubjectsCommits`, com um caminho que seria padrão (`[a].go`); três mutantes reprovam (sem `--literal-pathspecs`, sem o tamanho gravado e sem o corte).
- 2026-12-11: o `pose validate` reprovou `TestAPanicInAnInProcessCommandIsAFailedRunNotACrash` uma vez: o teste contava os slots globais de execução em processo sem esperar que outros runs do pacote devolvessem os seus. Ele passa a esperar, como o teste de abandono vizinho. A mutação que não devolve o slot continua reprovando o teste.
- 2026-12-04 (rodada 1): 11 bloqueios e 3 follow-ups, todos tratados em D4, exceto a R5, que é o próprio lote.
- 2026-12-04: implementação e testes; os testes de recusa e de réplica reprovam sem a correção.
- 2026-12-14: D5 (maintainer decision, amending D4): a range past 2000 commits is recorded, not refused; the run records its size and only the other specs' commits that changed the subject entries, the newest 2000, read with literal pathspecs from standard input; the brief says the cut.
- 2026-12-14: Round 41 relocation-journal preflight: an entry absent at both the bundle's checkout commit and the batch head, whose seal accepted another spec's deletion, is listed as changed later instead of refusing the whole group.
- 2026-12-14: Round 41 relocation-journal run: sealedInputsThatDiffer compares the material bundle, without the batch-touched entries, as the tree comparisons do.

## 7. Final Report

### Delivered scope
Em andamento.

### Validation
Em andamento.

### Follow-ups
