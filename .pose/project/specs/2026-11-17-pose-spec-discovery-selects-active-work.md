---
slug: pose-spec-discovery-selects-active-work
status: in-progress
created_at: 2026-11-17
completed_at:
supersedes:
depends_on: pose-spec-catalogue-indexed-by-identity
priority: 1
components: pose-mcp
task_type: feature
delivers: surface:spec-discovery-selects-active-work, contract:spec-discovery-selects-active-work
---

# Spec: Descoberta mostra trabalho ativo e oferece histórico explícito

## 1. Intent

### Goal
Mostrar trabalho pendente como visão padrão de descoberta CLI/MCP sem apagar specs terminais dos gates internos.

### Business value
No corpus observado, pose-dist tem 507 specs done e 22 draft; a apresentação padrão mistura trabalho e histórico. Filtrar por status depois de ler todos os corpos não elimina o custo de descoberta.
Consulte a [investigação de escalabilidade](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) para medições, limitações e inventário.

### Constraints
Preserve os gates e os registros imutáveis existentes. O mantenedor adotou a [ADR de descoberta](../adr/2026-12-18-spec-discovery-v2.md). A qualificação de R4 e R5 sobre material movido permanece vinculada à ativação do provider de arquivo. Esta entrega cobre o leitor de árvore e recusa conteúdo arquivado sem qualificação.

### Non-goals
Não reduza o rigor dos verifiers, não use status done como prova, não conceda autoridade por descoberta e não apague evidência. Não altere a policy de outro projeto nem o experimento anterior sem o tratar explicitamente no change set.

## 2. Requirements

- R1: When a user lists specs through the new CLI or an explicitly negotiated spec-discovery/v2 MCP call without historical selection, discovery shall return the active projection; text/envelope CLI and v2 MCP shall disclose scope, coverage and excluded terminal count when exact, while plain CLI --json preserves its documented array/exit-status compatibility.
- R2: When a caller uses the new CLI or negotiated spec-discovery/v2 MCP and supplies --visibility active|all|historical and --storage any|tree|archived, discovery shall apply the two independent axes defined below, reject contradictory selections and bind the normalized axes and statuses to the cursor.
- R3: When explicit visibility contradicts requested status, discovery shall return actionable selection-conflict; when CLI or negotiated spec-discovery/v2 MCP visibility is omitted, it shall infer historical/all/active from explicit status and temporal/storage flags using the precedence below, preserving documented terminal and recent-history queries.
- R4: When a caller resolves a known spec reference for context, dependencies, follow-ups, reviews or a write gate, the engine shall resolve archived identities without a discovery flag and apply the same authority and proof checks.
- R5: When a page cursor, cache or response is used across different visibility selections or catalogue generations, the engine shall reject or isolate it under the versioned discovery cursor contract, whose archive-aware generation binding is a prerequisite for enabling archive storage; a cursor issued under the old default shall not be reinterpreted under the new selection.
- R6: When validating roadmap membership, remediations, release history, follow-ups, attribution or historical evidence, internal consumers shall explicitly select the complete or referenced closure rather than inherit the user discovery default.
- R7: When an instance has not adopted physical archiving, discovery shall classify terminal legacy specs as historical for presentation without moving them, and shall keep blocked specs in the active projection.

- R8: When an MCP client omits discovery_contract or declares the legacy contract, the server shall preserve the existing complete listing and status-filter semantics and response shape on complete coverage; incomplete coverage shall return a tool error rather than a partial success, including legacy Conductor error fixtures; the v2 active default shall require an explicit acknowledged contract or a qualified client migration gate, including Conductor retrospective, gantt and metrics fixtures.

- R9: A projeção ativa mostra como consultar pendências de specs terminais sem promover essas specs a trabalho ativo. O acesso por identidade mantém o mesmo resultado antes e depois de uma movimentação comprovada.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Comparar listagem, follow-ups, contagens e paginação em ambos os modos de revisão com uma spec encerrada e uma obrigação ainda aberta.

### Affected areas
Entry points specs/pose_list_specs, paginação e cursor, help e clientes Harne8; mantenha as consultas internas de roadmaps, dívida e prova com universo completo explícito.

### Approach
Mantenha o contrato legado de ListSpecs("", "") até classificar seus consumidores. Use uma consulta tipada para projeção e visibilidade; mude o default apenas nos entrypoints de descoberta. Trate done, superseded e abandoned como histórico na apresentação; blocked continua ativo. Arquivado é condição de armazenamento independente do status. Aplique a matriz normativa de status/visibilidade/storage abaixo e a serialização normalizada no cursor. Atualize os scaffolds gerados correspondentes no mesmo change set antes da revisão.

### Adopted contract: spec-discovery/v2
O default da CLI nova é visibility=active, storage=any. Em MCP, o default ativo só vale com discovery_contract=spec-discovery/v2 explicitamente informado e reconhecido na resposta. Chamada legada sem contrato mantém all, filtros de status e shape existentes; não perde done em silêncio. APIs internas legadas sem seleção mantêm all. CLI usa --visibility e --storage; MCP usa strings visibility e storage com os mesmos enums. Não introduza os aliases ambíguos --include-archived/--archived-only desta primeira proposta. Na CLI, histórico é selecionado por --visibility explícito ou inferido de --status terminal/misto, --storage archived ou --recent/--since, conforme a precedência abaixo; no MCP v2 aplica-se a mesma inferência quando visibility é omitida; não exige flags em lookup por referência.

| visibility | storage=tree | storage=archived | storage=any |
|---|---|---|---|
| active | draft/in-progress/blocked na árvore ativa | erro de seleção incompatível: archive só aceita done | união ativa, equivalente a tree sob o contrato inicial |
| historical | done/superseded/abandoned ainda não movidas | done fisicamente arquivadas | ambos os conjuntos históricos |
| all | todos os status na árvore ativa | done fisicamente arquivadas | universo completo |

--status é interseção depois desses eixos. Conflito existe quando visibility foi explicitamente escolhido e contradiz o status (active com terminal, historical com ativo); uma combinação válida pode retornar zero com complete=true. Na CLI, se visibility foi omitido, infira primeiro de status: todos terminais → historical, todos ativos → active, mistos → all. Sem status, --storage archived implica historical; depois --recent/--since implicam all; sem nenhum desses, active. --components/--component só filtra componentes com OR atual e não muda visibilidade. O MCP v2 aplica a mesma inferência, inclusive status misto → all; o modo legado conserva a filtragem existente. Enum desconhecido, opção duplicada ou tipo errado no MCP é usage/argument error. A resposta acrescenta selection, coverage.complete, count_basis (exact|lower-bound) e storage.archived por item; excluídos só têm contagem exata em catálogo completo. Limite de página permanece o já contratado; cursores novos incluem spec-discovery/v2, eixos normalizados, filtro, sort, contexto e geração. Cursores legados não são aceitos como se a seleção tivesse mudado. Alteração do archive ou relocation journal deve invalidar a geração histórica, conforme archive R11.

### Transição CLI, ordenação e JSON
Preserve pose specs --status done sem novo flag por inferência historical; status mistos inferem all. Preserve --recent [N] e --since explícitos como intenção histórica quando não há status/visibility: inferem all. Com visibility explícito, a janela opera só sobre essa projeção. Aplique seleção e componentes/status, depois --since, depois CreatedAt desc/Slug asc e só então --recent (default 10), como o comando atual. --since usa CreatedAt, fallback CompletedAt quando CreatedAt vazio; não mude para data de fechamento sem decisão separada. Documente e teste combinações, inclusive --components com --recent e --status done.

CLI --json conserva o array existente nos resultados completos; não o substitua silenciosamente por envelope. Proponha --envelope opt-in (implica JSON envelope, inclusive quando usado com --json) para selection/coverage/count_basis; o array plain --json não contém esses metadados e sua seleção é a documentada pelos argumentos; na CLI JSON legada uma coverage incompleta é erro operacional, sem emitir um array parcial como sucesso completo. MCP legado também retorna tool error se a cobertura for incompleta, em vez de lista parcial que clientes ignorariam. MCP v2 pode expor partial com coverage explícita conforme seu contrato. Path é localização atual, não identidade; fixtures Conductor devem incluir done com path de archive. Acrescente changelog e documentação de default novo sem flags (active), inferência e envelope; históricos explícitos documentados continuam funcionando.

### Gate de clientes e estados de relocação
MCP anuncia spec-discovery/v2 no catálogo/capability e confirma discovery_contract e selection na resposta. visibility/storage sem contrato explícito são erro discovery-contract-required no servidor novo; o cliente v2 não presume negociação a partir de um servidor antigo que ignora argumentos. Falta de acknowledgement deve causar erro/compatibilidade declarada, nunca interpretar resultado legado como ativo. O modo legado continua devolvendo todas as identidades e campos usados hoje, com status filtering atual. Não mude a CLI usada por um script legado sem atualizar o script para pedir seu universo explicitamente.

Qualifique antes da mudança os consumidores listados em conductor/internal/workflows/retrospective.go, internal/api/gantt.go, internal/api/metrics.go e cmd/conductor/main.go no Harne8. Teste requests antigos sem seleção e com status terminal: totais, completed_at e identidades done devem permanecer iguais. Cliente de descoberta novo deve provar negociação antes de usar active/any; essa é mudança do contrato público novo, não alteração silenciosa do legado.

Durante C0/prepare–A2, discovery pode exibir a localização antiga com archive_state=pending e estado de negócio observado, mas coverage/currentness não certifica gate ou ausência. Pending operations aparecem também na atenção/contagem operacional, mesmo quando a spec done não entra na lista ativa. De A3 até A5b, continue mostrando pending operacional; enquanto existir a fonte física em A3–A4, deduplique o alias registrado por identidade e escolha somente a localização committed no filtro storage; bytes divergentes ou alias não registrado são conflito. Status manualmente não-done dentro do archive é archive-status-conflict/coverage loss, nunca uma spec ativa executável. A regra active+archived é erro no contrato inicial, não uma forma de esconder esse conflito.

### Non-functional acceptance
Depois da captura completa, materializar uma página ativa não lê corpos de H specs históricas irrelevantes; conte esses reads separadamente do custo frio O(A+H) e da auditoria. CLI e MCP devem produzir as mesmas identidades, ordem e perdas nos nove quadrantes da matriz.

### Artifacts
- modified: .pose/governance/validation-matrix.json
- created: .pose/project/adr/2026-12-18-spec-discovery-v2.md
- created: .pose/execution/starts/pose-spec-discovery-selects-active-work.json
- created: .pose/project/changelogs/unreleased/pose-spec-discovery-selects-active-work.md
- created: pose-mcp/internal/pose/spec_discovery_projection.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/mcpserver/testdata/tool-catalog.golden.json
- modified: docs-site/docs/mcp.md
- modified: pose-mcp/internal/cli/specs_cmd_test.go
- modified: pose-mcp/internal/cli/specs_cmd.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/mcpserver/server.go
- created: pose-mcp/internal/pose/spec_discovery_projection_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md

- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/mcpserver/spec_discovery_contract_test.go

### API/contract changes
Adote o contrato versionado da ADR proposta antes da implementação. Fixe schemas, erros, limites e comportamento legado antes do start funcional, usando os contratos propostos nesta spec; atualize help, catálogo MCP, goldens e scaffolds que a implementação efetivamente afetar antes de selar o sujeito.

### Technical risks
A mudança do default é contrato público. Conclua o inventário de consumidores externos e atualize catálogo/goldens MCP e documentação antes do start.

### Delivery targets
- surface:spec-discovery-selects-active-work module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go
- contract:spec-discovery-selects-active-work module:pose-mcp profile:api-contract entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Investigar problema e produzir proposta inicial.
- [x] Revisar a ADR proposta e completar contratos de implementação.
- [x] Executar assessment do módulo e ready-check antes do start.
- [x] Implementar com teste de regressão que falha no comportamento anterior.
- [ ] Executar matriz aplicável, equivalência semântica e verificação de segurança.
- [ ] Selar o sujeito e obter revisão independente Opus 5.5 via pose delegate.
- [ ] Fechar pelo gate POSE e registrar fragmento de changelog.

## 5. Decisions

### Decision D1
- Date: 2026-11-17
- Context: a exploração autorizada deve produzir specs executáveis sem fingir que o contrato proposto já foi adotado.
- Decision: manter a spec draft até a qualificação dos contratos e dependências; usar a ADR proposta como base da revisão.
- Rationale: visibilidade histórica e localização física são eixos distintos; o default ativo só muda a descoberta pública, sem retirar pré-requisitos dos gates.
- Consequences: não migrar nem ocultar artefatos nos projetos reais nesta fase.

### Decision D2
- Date: 2026-12-18
- Context: o catálogo já está implementado. As consultas legadas do Conductor foram exercitadas em stdio com e sem filtro, inclusive o erro por leitura incompleta.
- Decision: o mantenedor aprovou a CLI ativa com histórico explícito e a negociação opt-in no MCP. Consulte a ADR de descoberta para o inventário de consumidores e os formatos.
- Rationale: separar a escolha do que mostrar da localização dos bytes e da autoridade de leitura.
- Consequences: manter v1 e as leituras internas completas. A qualificação de dados realocados e do journal continua obrigatória antes de ativar arquivo físico.

## 6. Validation

### Strategy
MCP v2 com status terminal e visibility omitida segue a inferência CLI; teste status=done e status misto sem produzir vazio active silencioso. Os fixtures Conductor de retrospectiva/gantt/métricas também devem tratar explicitamente tool error por cobertura incompleta. Teste status=done → historical e status=[done,draft] → all com paridade CLI/MCP nos nove quadrantes.
CLI e MCP devem produzir a mesma projeção em corpus com todos os estados; identidades duplicadas não podem desaparecer pelo filtro. Teste flags conflitantes, status terminal sem flag, paginação, corpos arquivados referenciados, follow-up aberto em spec done e marco cujos membros são todos done. O teste de listagem padrão deve reprovar no comportamento atual; gates e histórico devem conservar o veredito.

### Deterministic checks
Execute `pose lint-spec pose-spec-discovery-selects-active-work --strict --ready-check` para o planejamento. Antes de modificar código, execute `pose assess discover --if-stale --component pose-mcp`. Na implementação, execute `pose validate --strict --module pose-mcp --jobs 1`, `pose assess integrate`, `pose artifact-check --spec pose-spec-discovery-selects-active-work --strict` e os casos de equivalência acima. A revisão de entrega exige preflight verde e bundle selado; uma task editorial de Opus não substitui esse gate.

### Known gaps
A revisão independente permanece adiada. A leitura de specs movidas, aliases em transição e invalidação via journal dependem da ativação futura do provider de arquivo.

### Requirement trace

- R1 [satisfied] test:TestSpecsDiscoveryV2
- R2 [satisfied] test:TestSpecDiscoveryProjectsCompleteSnapshot
- R3 [satisfied] test:TestSpecsDiscoveryV2
- R4 [deferred-integration: resolução de referências após arquivamento físico pendente]
- R5 [satisfied] test:TestSpecDiscoveryNegotiation
- R6 [satisfied] test:TestSpecDiscoveryProjectsCompleteSnapshot
- R7 [satisfied] test:TestSpecDiscoveryProjectsCompleteSnapshot
- R8 [satisfied] test:TestSpecDiscoveryConductorLegacy
- R9 [deferred-integration: conferir pendências de terminais após arquivamento físico]

## 7. Final Report

### Delivered scope
A CLI do POSE 8 abre com trabalho ativo. O MCP exige negociação explícita para a nova seleção. O histórico é consultável por status ou visibilidade. Nenhuma operação mudou a localização dos artefatos. O changelog registra a migração de scripts e os manuais e exemplos cobrem as duas interfaces.

O teste anterior à implementação exibiu uma spec done na visão padrão. Depois da mudança, a comparação com a captura anterior preservou a ordem das 706 identidades em `--visibility all --json`. A única alteração nos dados foi o início desta spec. As 101 ativas e 605 históricas recompuseram o conjunto sem sobreposição. Em instâncias sintéticas com os seis status e modos full e deferred, as nove combinações de visibilidade e armazenamento tiveram resultados equivalentes entre CLI e MCP stdio, inclusive a recusa de active com archived. Uma pendência de spec done continuou acessível nos dois modos.

### Residual risks
O custo da captura fria ainda acompanha o tamanho do catálogo. O teste de leitura não reabriu corpos históricos depois da captura. A negociação por cliente é obrigatória. Os testes reproduzem o contrato de leitura usado pelo Conductor e não alteram a implantação desse cliente.

### Follow-ups
Nenhum follow-up adicional nesta fase; o trabalho pendente está nos requisitos e tarefas desta spec.

### Execution log

2026-12-27 — 0b0464009, 224afbccc e b3f305e7c. 17 testes da engine, CLI e MCP aprovados. O arquivo físico depende de pose-spec-archive-preserves-reference-history.
