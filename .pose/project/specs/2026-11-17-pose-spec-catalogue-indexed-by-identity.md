---
slug: pose-spec-catalogue-indexed-by-identity
status: in-progress
created_at: 2026-11-17
completed_at:
supersedes:
depends_on: pose-governance-operation-performance, pose-index-generation-integrity, pose-governance-read-view-generation, pose-review-check-time-and-output-regression-test
priority: 1
components: pose-mcp
task_type: feature
delivers: capability:spec-catalogue-indexed-by-identity
---

# Spec: Catálogo de specs por identidade e revisão

## 1. Intent

### Goal
Resolver uma spec por identidade sem reabrir todas as specs a cada consulta e compartilhar o catálogo por projeto dentro da operação.

### Business value
O teste sintético da investigação fez 1.056 leituras em 32 consultas diretas e 64 com snapshot compartilhado. O perfil histórico do doctor com a operação compartilhada ainda atribuiu cerca de 209 s cumulativos a ListSpecs em 300 s de captura. O resolver federado precisa participar da mesma operação, sem conceder autoridade por cache.
Consulte a [investigação de escalabilidade](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) para medições, limitações e inventário.

### Constraints
Preserve os gates e os registros imutáveis existentes. A [ADR do catálogo](../adr/2026-12-17-scope-the-spec-catalogue-to-one-authorized-operation.md) qualifica somente o leitor de árvore e o fallback limitado. Demais contratos de descoberta e arquivo continuam em proposta.

### Non-goals
Não reduza o rigor dos verifiers, não use status done como prova, não conceda autoridade por descoberta e não apague evidência. Não altere a policy de outro projeto nem o experimento anterior sem o tratar explicitamente no change set.

## 2. Requirements

- R1: When Q lookups run over N supported spec files in one authorized capture, the catalogue shall open and interpret unrelated spec files at most once during capture, answer queries through the identity map and charge final-audit work separately.
- R2: When multiple consumers query the same authorized project within one read operation, the engine shall reuse one captured metadata catalogue and retain the existing final input audit.
- R3: When identities conflict, inputs change, bindings change or catalogue coverage is incomplete, the engine shall preserve the existing conflict, changed or unknown result and shall not certify an absent identity from partial coverage.
- R4: When a derived catalogue is absent or stale, the engine shall use a bounded authoritative fallback or return an explicit unavailable result; an index hit shall never authorize a project or replace current proof.
- R5: When flat, dated, folder or split layouts contain a spec, the engine shall resolve the same tree-layout identity, body and ambiguity as the complete valid-input reference reader, expose the location-provider boundary below, and report previously swallowed parse or inventory failures as explicit coverage losses; archived-location behavior is qualified by archive R2/R11/R14, not by this prerequisite spec.
- R6: When federated acceptance and doctor closeout queries resolve members, the engine shall share catalogues per project and operation without merging different roots, revisions, producers or authorization contexts.
- R7: When listing metadata or resolving one body, the engine shall bound retained bytes, entry count and concurrent work, copy mutable results before returning them and scope the primary catalogue to the current operation; any optional persistent parse cache shall use the existing complete input-closure replay contract before reuse and shall not claim to avoid those source reads.

- R8: When an enumerated candidate cannot be read, parsed or classified, the catalogue shall expose its path and loss reason; unowned losses shall prevent a clean absence or unique-identity claim in gates, while discovery shall disclose incomplete coverage rather than a complete count.
- R9: When the scaled flat-file fixture is captured, spec payload reads shall be at most N during capture and Q during queries, with a separately tested final-audit bound of N+Q; an over-budget capture shall never truncate the identity universe.

- R10: When inventory entries are auxiliary rather than canonical specs, the catalogue shall apply the explicit classification below; unsafe or unrecognized candidates shall remain coverage losses, and only a verified location-committed journal event with matching digests, projected into the derived map, may deduplicate physical aliases.

- R11: O provider de árvore identifica o prefixo reservado `project/specs/archive/` sem incorporá-lo como spec ativa. Sem provider qualificado, reporta a presença de material ali como perda de cobertura.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Testar a mesma identidade nos dois ramos, journals de emendas nos dois formatos, custo com 50 mil specs e lookup em revisão anterior ao layout 2.

### Affected areas
GetSpec/ListSpecs/VisitSpecs, ArtifactResolver e as capturas de review/closeout/doctor; o catálogo de metadados não substitui os verifiers de ledger ou o motor de índices.

### Approach
Introduza um catálogo de metadados com projeções explícitas (todas/ativas/arquivadas) e mapa de identidade para localização; mantenha leitura pontual do corpo. Preserve a identidade composta por projeto, kind e slug e o binding da captura à revisão do projeto; o provider de archive virá na spec de archive. Ligue o resolver à captura da operação; não use um singleton global. Separe o inventário que prova completude do payload dos corpos. Valide duplicatas antes de qualquer filtro de visibilidade. Use os limites desta spec e preserve as gerações existentes; a extensão para archive é requisito explícito da spec de archive. O experimento anterior em closeout_review_policy.go é insumo preservado, não implementação aprovada desta spec.

### Contrato aprovado catalogue/v1
Use identidade (project_id, kind=spec, slug), root autorizado e revisão/captura como chave. Retorne entries, by_identity, coverage.losses e complete. Limites: 10.000 entradas, 128 MiB de bytes brutos observados e 8 MiB de metadados retidos, sempre subordinados ao limite menor da operação pai; não cacheie corpos fora dos limites existentes. Use catalogue-incomplete, identity-conflict, inputs-changed e unsupported-catalogue-contract como razões tipadas no envelope existente; não altere seus códigos de execução incidentalmente. Discovery pode mostrar resultados parciais com complete=false e contagem inferior, nunca total certificada. Gates rejeitam perdas não atribuíveis que poderiam ocultar uma duplicata. A mudança em relação ao continue silencioso de listSpecs é correção explícita de cobertura: equivalência exata vale para entradas válidas; cenários antes engolidos recebem perdas/unknown esperados.

A entrega principal é captura em memória por operação, reutilizando reviewOperationView e o specSnapshot do resolver. As specs done pose-index-material-is-kept-per-repository-state, pose-review-ledger-is-read-once-per-operation e pose-federated-source-proof-is-computed-once-per-operation permanecem autoridades dos mecanismos existentes. Não reproponha memo de prova nem lifetime global. Persistência é opcional e só economiza parse depois de replay de todas as leituras relevantes, incluindo dirty edits e nomes novos; HEAD/mtime/tamanho não certificam frescor. Não é pré-requisito para entregar a captura por operação.

### Limite de qualificação do provider
Defina SpecLocationResolver por operação: identidade + revisão/captura → localização canônica/layout + aliases + coverage. A primeira entrega implementa e qualifica apenas o provider tree sobre todos os layouts atuais. Archive implementará o provider de journals/localizações e seus testes R2/R11/R14 depois; não é pré-condição para fechar esta spec. Um provider desconhecido ou sem cobertura é erro, nunca fallback que omite identidades. Valide contenção/autorização depois do provider; um callback não concede root nem autoridade. A taxonomia de pending/alias abaixo é contrato da interface, com testes de fake provider, não claim de archive físico entregue.

### Classes de inventário e transição
README.md conhecido é documentação, não identidade de spec. Sidecars *.amendments.jsonl válidos são journals, não uma segunda spec; observe-os pelo reader próprio e preserve erros de journal na closure pertinente. Assets associados ao layout de uma spec reconhecida não viram identidades; a migração deve preservá-los/verificá-los e recusar tipos inseguros. Um diretório comprovadamente vazio pode sobrar da passagem de uma spec para arquivo simples e não contém uma identidade. Um diretório candidato com conteúdo sem layout reconhecido não é descartado silenciosamente: registre unrecognized-layout até classificá-lo por regra explícita. Não deduza ausência de uma entrada que falhou em read/parse/containment.

Symlink de candidato que sai do root é perda path-escape, sem seguir o alvo. Link dentro do root mantém a checagem de unicidade: duas identidades físicas não são deduplicadas só por bytes iguais. Somente um alias previsto em evento autoritativo do journal e projetado no mapa derivado verificado pode apontar ao mesmo destino committed; arquivo divergente ou duplicata sem journal é conflito. Em C0/prepare–A2, não certifique currentness/ausência para a operação pendente; após A3, a localização lógica é o destino registrado. Arquivo fisicamente arquivado com status não-done editado manualmente é archive-status-conflict e não pode entrar como trabalho ativo.

### Artifacts
- created: .pose/project/adr/2026-12-17-scope-the-spec-catalogue-to-one-authorized-operation.md
- created: .pose/execution/starts/pose-spec-catalogue-indexed-by-identity.json
- created: pose-mcp/internal/pose/spec_catalogue.go
- created: pose-mcp/internal/pose/spec_catalogue_test.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_need.go
- modified: pose-mcp/internal/pose/followup_candidates.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- modified: pose-mcp/internal/pose/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: .pose/governance/validation-matrix.json

### API/contract changes
A adoção de catalogue/v1 é interna. Preserve a seleção padrão e o envelope existente. Para mudanças de contrato público, atualize help, catálogo MCP, goldens e scaffolds que a implementação efetivamente afetar antes de selar o sujeito.

### Technical risks
Não prometa O(1) para toda a auditoria: provar o inventário atual ainda pode custar O(N). A meta é uma passagem por operação e leitura pontual do corpo, preservando a cobertura.

### Delivery targets
- capability:spec-catalogue-indexed-by-identity module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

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
- Rationale: uma captura compartilhada remove redescoberta repetida sem prometer eliminar o replay de frescor nem cachear autoridade.
- Consequences: não migrar nem ocultar artefatos nos projetos reais nesta fase.

### Decision D2
- Date: 2026-12-17
- Context: a captura de 50 mil specs excede o teto de retenção.
- Decision: o mantenedor aprovou o [catálogo por operação e a leitura completa com memória limitada](../adr/2026-12-17-scope-the-spec-catalogue-to-one-authorized-operation.md). A revisão do contrato identificou o descarte silencioso de entradas no leitor atual. Acima de 10 mil identidades ou 8 MiB de metadados, não use prefixos como inventário completo.
- Rationale: preservar a resposta e as recusas sob os limites de memória. Consulte `knowledge:pose-instance-layout-and-migration` e `knowledge:adr-storage-lifecycle-review`.
- Consequences: listagem padrão, arquivo e exclusão não foram aprovados. O teste de tempo e saída da dependência já passou. A revisão independente continua devida pelo modo adiado.

## 6. Validation

### Strategy
Compare o leitor antigo e o catálogo para cada layout, slug ausente e duplicado; mutações entre captura/auditoria; dois projetos com mesmo slug; troca de root/configuração; erro e orçamento no fallback; cópia de resposta e concorrência com race detector. Instrumente Files para medir leituras: N consultas em corpus N não podem reabrir N cabeçalhos por consulta. Em doctor/federação, conte o catálogo por projeto/operação e compare todos os bloqueadores, inclusive ausência de roots e prova adulterada.

### Deterministic checks
Execute `pose lint-spec pose-spec-catalogue-indexed-by-identity --strict --ready-check` para o planejamento. Antes de modificar código, execute `pose assess discover --if-stale --component pose-mcp`. Na implementação, execute `pose validate --strict --module pose-mcp --jobs 1`, `pose assess integrate`, `pose artifact-check --spec pose-spec-catalogue-indexed-by-identity --strict` e os casos de equivalência acima. A revisão de entrega exige preflight verde e bundle selado; uma task editorial de Opus não substitui esse gate.

### Known gaps
O ready-check atesta estrutura documental. A decisão D2 e a ADR registram o recorte autorizado. O modo adiado mantém a revisão independente e a dependência de performance no gate de encerramento.

### Requirement trace

- R1 [satisfied] test:TestSpecCataloguePointLookupsDoNotScanSnapshots
- R2 [satisfied] test:TestDoctorResolverCatalogueIsSharedAndFresh
- R3 [satisfied] test:TestSpecCatalogueResolverRebindingAndConcurrentReads
- R4 [satisfied] test:TestSpecCatalogueFallbackRetainsNoPrefix
- R5 [satisfied] test:TestSpecCatalogueLocationsAndIndependentResults
- R6 [satisfied] test:TestDoctorResolverCataloguePreservesResolution
- R7 [satisfied] test:TestSpecCatalogueReadBudgetsAndAudit
- R8 [satisfied] test:TestSpecCataloguePartialDiscoveryNeverCertifiesIdentity
- R9 [satisfied] test:TestSpecCatalogueFiftyThousand
- R10 [satisfied] test:TestSpecCatalogueLocationsAndIndependentResults
- R11 [satisfied] test:TestSpecCatalogueReservedArchive

## 7. Final Report

### Delivered scope
O leitor de árvore compartilha metadados e posições por identidade dentro da captura. O resolvedor usa a mesma leitura para obter o corpo e calcular o digest. Repetir oito consultas sobre 32 specs copiava 256 registros. O teste de regressão passou sem percorrer o snapshot nessas consultas. A auditoria final confere os corpos consumidos e o inventário completo. A saída JSON das 705 specs válidas da instância permaneceu idêntica no comparativo local.

Consultas de pendências e de propriedade dos arquivos podem expor o que conseguiram ler, indicando a cobertura incompleta. Uma duplicata observada continua sendo um conflito mesmo com outra entrada ilegível. Nenhum resultado parcial certifica ausência ou unicidade. Uma alteração posterior à captura invalida a leitura.

Para qualificar a carga maior, execute `POSE_CATALOGUE_SCALE=1 go -C pose-mcp test ./internal/pose -run '^TestSpecCatalogueFiftyThousand$' -count=1`. O ensaio encontrou a última spec entre 50 mil e recusou a primeira identidade quando uma duplicata foi acrescentada no fim. O teste de cobertura recusa link externo, provider desconhecido, arquivo sem qualificação e frontmatter sem fechamento.

### Residual risks
Uma resposta completa ainda materializa a lista pedida. Acima do orçamento de retenção a resolução pontual percorre o inventário completo, possivelmente mais de uma vez. A captura pai continua impondo seus limites. O mecanismo não implementa armazenamento persistente, movimentação de specs nem leitura de arquivo histórico por journal.

### Follow-ups
Nenhum follow-up adicional nesta fase; o trabalho pendente está nos requisitos e tarefas desta spec.

### Execution log

2026-12-27 — b0ee27614 e 8aa781e6d. 14 testes aprovados, incluindo 50 mil entradas (4,54 s), e 13 com detector de corridas.
