---
slug: pose-implementer-self-review
status: in-progress
created_at: 2026-12-31
completed_at:
supersedes:
depends_on:
remediates:
priority:
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:implementer-self-review
---

# Spec: O implementador revisa o próprio trabalho antes da revisão independente

## 1. Intent

### Goal

Orientar o agente implementador a revisar a própria implementação contra cada requisito e critério, corrigir o que encontrar e repetir até uma passada completa ficar limpa, antes de selar e a cada correção pedida pela revisão independente. O comportamento é uma configuração ligada por padrão.

### Business value

Reduzir as rodadas independentes gastas com pontos que o próprio implementador resolveria. Levantamento de 2026-12-31 em `.pose/evidence/spec`, nas 138 specs com atestação ligada a uma execução delegada:

| Medida | Valor |
|---|---:|
| Primeira rodada com pedido de mudanças | 99 de 138 (72%) |
| Rodadas até a aprovação | mediana 3, média 5,8, máximo 45 |
| Rodadas com pedido de mudanças | 711, das quais 612 (86%) após a primeira |
| Tempo de revisor nessas 711 rodadas | cerca de 104 h de 143 h |

A maior parte do custo vem depois da primeira correção, por isso o ciclo também vale para as correções. Os dados não dizem quantas rodadas seriam evitadas. A amostra só tem specs que terminaram aprovadas.

### Constraints

- A autorrevisão é preparação. Não aprova, não gera atestação e não altera o piso de independência de `review.json`.
- A chave fica em `pose settings` porque não muda o veredito de nenhum gate, conforme a ADR `2026-12-27-settings-and-policy-boundaries`.
- O acúmulo de specs à espera de revisão independente é proposital. Esta spec não muda `gates.mode` nem o despacho.

### Non-goals

- Exigir autorrevisão para selar ou fechar. Isso seria policy e depende dos dados do piloto.
- Aceitar a autorrevisão no lugar da revisão independente.
- Executar o agente a partir do motor. O POSE entrega o roteiro e o agente da sessão o executa.
- Autorrevisão de milestones e roadmaps.

## 2. Requirements

### Functional

- R1: `pose settings` registra `review.self_review` com os valores `until-clean` (padrão) e `off`. Outro valor é recusado. A página de referência gerada descreve valores, interações e quando mudar.
- R2: `pose review self <spec>` mostra o roteiro sem exigir bundle selado e sem escrever: requisitos da spec, critérios e regras do plano de revisão, arquivos do conjunto de mudanças e bloqueios de selagem já conhecidos. Oferece `--json`.
- R3: O roteiro pede, para cada requisito e critério, uma conclusão com evidência (arquivo e linha, teste ou comando). Pede também a busca pelas classes recorrentes: requisito atendido em parte, erro engolido, teste que não exercita o caminho real e documentação divergente.
- R4: Com `until-clean`, os workflows e skills de feature, bugfix e refactor (este só workflow) orientam o ciclo implementar, validar, autorrevisar e corrigir antes do selo ou, em modo adiado, antes de deixar a spec à espera do lote. Com `off`, orientam a pular a etapa.
- R5: Quando a revisão independente pede mudanças, o ciclo recomeça antes do novo selo. A passada cobre os achados, a correção e o que ela afeta. A última passada antes do selo cobre a spec inteira.
- R6: O ciclo termina quando uma passada completa não encontra nada que valha corrigir. Se o mesmo achado voltar após uma correção, ou se duas passadas seguidas não reduzirem os achados abertos, o agente para e apresenta o impasse à pessoa. Não há limite fixo de passadas.
- R7: O agente registra no `Execution log` da spec, por ciclo, o número de passadas, os achados, as correções, o motivo da parada e o tipo de sessão, em um formato que o motor lê. O tipo é `same` (a sessão que implementou), `new` (sessão nova) ou `unknown`. Sem como saber, vale `unknown`. Uma linha malformada é apontada, nunca contada. Registrar isso não muda o digest do assunto da revisão.
- R8: O brief da revisão independente não inclui o resultado da autorrevisão, para não influenciar o revisor.
- R9: Um relatório compara as specs por grupo (`same`, `new`, `unknown` e `none`, sem registro) e mostra também o total das que têm registro. Uma spec com ciclos de tipos diferentes aparece como `mixed`. Uma spec cuja autorrevisão só foi registrada depois da primeira rodada aparece como `after-first-round`, fora do total, porque o registro não antecede a rodada comparada. As medidas são três: aprovação na primeira rodada, rodadas até aprovar e achados bloqueantes. Declara o tamanho de cada grupo e não atribui causa.

### Non-functional

- R10: O roteiro é proporcional ao plano. Uma spec com um requisito e um componente não recebe critérios de componentes que não tocou.

### Security

- R11: Nenhum caminho de aprovação, selagem ou fechamento aceita o registro de autorrevisão como evidência. Um teste adversarial tenta usá-lo assim e é recusado.

### Compatibility

- R12: Specs sem registro continuam válidas e são contadas como "sem registro". Atualizar uma instância não altera uma chave já gravada. A nota de versão informa que o padrão ligado muda a orientação dada aos agentes.

## 3. Technical Plan

### Affected areas

Registro de settings, comandos de `pose review`, workflows, skills, documentação e suas cópias em `locales` e no scaffold.

### Artifacts

- created: .pose/project/specs/2026-12-31-pose-implementer-self-review.md
- modified: .agents/skills/pose-bugfix/SKILL.md
- modified: .agents/skills/pose-feature/SKILL.md
- modified: .pose/governance/workflows/bugfix.md
- modified: .pose/governance/workflows/feature.md
- modified: .pose/governance/workflows/refactor.md
- modified: POSE.md
- modified: docs-site/docs/cli.md
- modified: docs-site/docs/review-and-trust.md
- modified: docs-site/docs/settings-inventory.md
- modified: docs-site/docs/settings.md
- modified: locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: locales/pt-BR/.pose/workflows/bugfix.md
- modified: locales/pt-BR/.pose/workflows/feature.md
- modified: locales/pt-BR/.pose/workflows/refactor.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/adversarial_corpus_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/testdata/adversarial/README.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/.pose/workflows/refactor.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-bugfix/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.agents/skills/pose-feature/SKILL.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/bugfix.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/feature.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/.pose/workflows/refactor.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/settings/registry.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_plan.go
- created: .pose/execution/starts/pose-implementer-self-review.json
- created: .pose/project/changelogs/unreleased/pose-implementer-self-review.md
- created: pose-mcp/internal/cli/review_self.go
- created: pose-mcp/internal/cli/review_self_test.go
- created: pose-mcp/internal/pose/self_review.go
- created: pose-mcp/internal/pose/self_review_test.go

### Delivery targets
- capability:implementer-self-review module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

### API/contract changes

Nova chave `review.self_review` e novo subcomando `pose review self`. Nenhum contrato existente muda.

### Data/storage changes

Nenhum ledger novo. O registro fica na própria spec (D3).

### Technical risks

- **Ok de fachada:** o agente pode declarar tudo certo sem revisar. A evidência por critério reduz o risco e não o elimina.
- **Mesmo ponto cego:** quem entendeu mal o requisito tende a repetir o erro na revisão.
- **Custo deslocado:** as passadas consomem tokens do implementador e podem superar a economia.

## 4. Tasks

### Planning
- [x] Definir o formato do registro de R7
- [ ] Rodar `pose assess discover --if-stale --component pose-mcp`

### Implementation
- [x] Registrar a chave e gerar a referência (R1)
- [x] Gerar o roteiro antes do selo (R2, R3, R10)
- [x] Atualizar workflows, skills e manuais (R4, R5, R6)
- [x] Ler o registro e gerar a comparação (R7, R9)
- [x] Cobrir brief e caminhos de aprovação (R8, R11)

### Validation
- [x] Executar os checks da matriz para `pose-mcp`
- [ ] Rodar o piloto: parte das specs acumuladas para a sessão nova, próximas specs para a mesma sessão

## 5. Decisions

### Assumption A1
- Claim: parte relevante dos achados independentes seria encontrada pelo próprio implementador
- Status: unverified
- Evidence: leitura de 30 achados de primeira rodada em 2026-12-31, sem classificação formal
- Scope: specs deste repositório com revisão delegada
- Affects: R4, R5

### Decision D1
- Basis: R1, R11
- Minimal option: só orientar nas skills, sem configuração
- Selected option: configuração ligada por padrão, sem gate
- Rationale: o operador pode desligar e nenhum veredito muda
- Consequences: o cumprimento depende do agente e só o registro o mostra
- Falsifier: piloto sem diferença nas rodadas até aprovar

### Decision D2
- Basis: R5, A1
- Minimal option: autorrevisar só antes da primeira revisão independente
- Selected option: autorrevisar também após cada correção
- Rationale: 86% das rodadas com pedido de mudanças ocorrem depois da primeira
- Consequences: mais passadas por spec
- Falsifier: piloto em que as passadas após correção não encontram achados

### Decision D3
- Basis: R7
- Minimal option: não registrar
- Selected option: registrar no `Execution log` da spec
- Rationale: permite medir sem criar um novo tipo de evidência a reter
- Consequences: o registro é declaração do agente, não prova
- Falsifier: registro que altere o digest do assunto da revisão

### Decision D4
- Basis: R7, R9
- Minimal option: deixar o relatório comparativo para uma spec seguinte
- Selected option: incluir o relatório nesta entrega
- Rationale: decisão do mantenedor em 2026-12-31
- Consequences: a entrega cresce e o piloto já começa com a medição disponível
- Falsifier: registro de R7 insuficiente para separar os grupos comparados

### Decision D5
- Basis: R7, R9, A1
- Minimal option: contar toda autorrevisão em um só grupo
- Selected option: separar por tipo de sessão e mostrar também o total
- Rationale: decisão do mantenedor em 2026-12-31; as specs acumuladas seriam quase todas revisadas em sessão nova, e os grupos podem ser somados depois, mas não separados
- Consequences: grupos menores e um campo a mais no registro
- Falsifier: grupos com resultados equivalentes no piloto

## 6. Validation

### Strategy

Testes unitários da chave, do roteiro e da leitura do registro. Teste de integração do roteiro em spec sem bundle selado. Teste adversarial para R11. Piloto para A1.

### Deterministic checks

#### Test
- Command: `pose validate --strict --module pose-mcp --report`
- Scope: pose-mcp
- Expected: nenhum check obrigatório falha

#### Security / Contract
- Command: `pose assess integrate`
- Scope: CLI e settings
- Expected: nenhuma quebra de contrato existente

### Requirement trace

- R1 [satisfied] test:TestTheSettingsPageFollowsTheRegistry, test:TestSelfReviewGuideNeedsNoSealedBundle
- R2 [satisfied] test:TestSelfReviewGuideNeedsNoSealedBundle, test:TestReviewSelfReadsAndWritesNothing, test:TestReviewSelfFollowsAQualifiedReference
- R3 [satisfied] test:TestSelfReviewGuideNeedsNoSealedBundle
- R4 [satisfied] test:TestReviewSelfIsNamedByTheFlowThatAsksForIt
- R5 [satisfied] test:TestReviewSelfIsNamedByTheFlowThatAsksForIt
- R6 [satisfied] test:TestReviewSelfIsNamedByTheFlowThatAsksForIt
- R7 [satisfied] test:TestSelfReviewRecordsAreReadStrictly, test:TestSelfReviewRecordStaysOutOfTheReviewSubject
- R8 [satisfied] test:TestSelfReviewRecordStaysOutOfTheReviewSubject
- R9 [satisfied] test:TestSelfReviewGroups, test:TestSelfReviewMeasures, test:TestSelfReviewReportReadsTheLedger
- R10 [satisfied] test:TestSelfReviewGuideNeedsNoSealedBundle
- R11 [satisfied] test:TestAdversarialCorpus, test:TestSelfReviewRecordClearsNoSealBlocker
- R12 [satisfied] test:TestSelfReviewReportReadsTheLedger

### Execution log

2026-12-31 · Primeira entrega. `pose review self --report` neste repositório conta 138 specs sem registro, 39 aprovadas na primeira rodada, mediana de 3 rodadas até aprovar e média de 5,8. Os números repetem o levantamento manual que motivou a spec.

2026-12-31 · Autorrevisão na sessão que implementou. Oito achados, todos corrigidos: vocabulário que a suíte proíbe nos documentos, título traduzido do Execution log ignorado, chave com maiúscula ignorada, registro fora do Execution log perdido sem aviso, linha malformada ausente do roteiro, falta de teste de R11 na selagem, falta de teste do caminho `xref` e roteiro que falhava em projeto sem política de revisão.

2026-12-31 · Checks em contêiner com Git 2.51. Passaram `go vet ./...` e `go test ./...` em todos os pacotes. Os testes que dependem de permissões de arquivo são pulados como root e passaram à parte, sem `CAP_DAC_OVERRIDE`. `pose assess integrate` terminou sem erro e apontou três rotas HTTP sem consumidor observado, nenhuma desta entrega. Não rodaram `pose validate --strict --module pose-mcp --report`. `pose index` e `pose artifact-check` recusaram o conjunto publicado de pose-clean-activation-evidence, que contém um GIF e não reproduz o digest neste contêiner. Por isso o roteiro desta spec ainda não lista os arquivos, e a autorrevisão usou o diff.

- self-review: at=2026-12-31T23:44:58Z session=same passes=3 findings=8 fixed=8 stop=clean

2027-01-01 · `pose index` e `pose artifact-check --spec pose-implementer-self-review` passaram neste contêiner com a zlib-ng 2.3.3, que reproduz o digest do conjunto com GIF (report:2027-01-01-patch-digest-compression-library). São 42 artefatos declarados e 42 observados. Com o roteiro completo, um segundo ciclo achou e corrigiu um defeito: os arquivos da instância apareciam com o caminho do layout 1, que não existe aqui.

- self-review: at=2027-01-01T00:22:42Z session=same passes=2 findings=1 fixed=1 stop=clean

2027-01-01 · `pose validate --strict --module pose-mcp --report` sobre 324173cfd: 252 checks, 252 aprovados. O contêiner usou Git 2.51, zlib-ng 2.3.3, `ssh-keygen` e processo sem `CAP_DAC_OVERRIDE`. Uma rodada anterior, sem os dois últimos, teve duas falhas de ambiente. O resultado canônico da política de entrega não foi atualizado: isso fica para a validação do lote.

### Known gaps

- O brief não cita a autorrevisão, mas o revisor lê o repositório e pode abrir a linha no Execution log.
- O roteiro só lista arquivos depois de um `pose index` bem-sucedido.

- O piloto dá indícios, não prova: as specs diferem em tamanho e risco, e os grupos serão pequenos.
- O tipo de sessão é declarado pelo agente, salvo onde o motor puder observá-lo.

## 7. Final Report

### Delivered scope

Entregues a chave `review.self_review`, o comando `pose review self` com roteiro e comparação, e a orientação nos workflows, skills e manuais em inglês e português. O piloto de A1 e a revisão separada continuam pendentes.

### Follow-ups
