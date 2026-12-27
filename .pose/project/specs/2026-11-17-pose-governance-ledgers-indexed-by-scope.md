---
slug: pose-governance-ledgers-indexed-by-scope
status: in-progress
created_at: 2026-11-17
completed_at:
supersedes:
depends_on: pose-spec-catalogue-indexed-by-identity, pose-review-ledger-is-read-once-per-operation, pose-index-generation-integrity, pose-evidence-ledgers-keyed-by-scope
priority: 1
components: pose-mcp
task_type: feature
delivers: capability:governance-ledgers-indexed-by-scope
---

# Spec: Ledgers de governança consultados por escopo e identidade

## 1. Intent

### Goal
Encontrar bundles, atestações e runs por escopo/ID sem reparsear todos os registros em cada verificação.

### Business value
Na medição de novembro de 2026, o corpus pose-dist tinha 1.752 arquivos de bundles, 1.671 de atestações e 402 de runs, somando cerca de 218 MiB. CurrentReviewBundle prepara o escopo e busca no ledger inteiro; arquivar apenas specs não elimina esse custo.
Consulte a [investigação de escalabilidade](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) para medições, limitações e inventário.

### Constraints
Medição de 2026-12-02 (`check --strict` no pose-dist, perfil de CPU): o custo dominante não era decodificar cabeçalhos entre filtros, e sim cada operação de escopo ler e auditar os transcripts de todos os runs. Isso foi entregue à parte, por decisão do mantenedor, em `pose-review-scope-reads-its-own-transcripts` (280 s para 229 s). O que sobra deste plano: atestações e bundles, cujos nomes de arquivo não dizem o bundle, ainda são lidos por inteiro em cada operação (cerca de um quarto da CPU do check).
Preserve os gates e os registros imutáveis existentes. O mantenedor aprovou o [contrato em memória](../adr/2026-12-18-select-governance-ledgers-in-memory.md) em 18/12/2026. A autorização exclui persistência e alterações das provas.

### Non-goals
Não reduza o rigor dos verifiers, não use status done como prova, não conceda autoridade por descoberta e não apague evidência. Não altere a policy de outro projeto nem o experimento anterior sem o tratar explicitamente no change set.

## 2. Requirements

- R1: When a verifier requests a scope or bundle identity, the ledger reader shall select candidates through a bounded derived index and verify their canonical records before accepting proof.
- R2: When an index omits a record, is stale, conflicts with the inventory or cannot establish completeness, the reader shall use an audited bounded fallback or return explicit coverage loss, never a clean truncated history.
- R3: When a scope has rejecting, failed, superseded or interrupted attempts, the selected history shall retain the same disclosure, rerun limits, findings and continuity as the complete reader.
- R4: When records are appended concurrently, the reader shall bind the consumed ledger generation and audit relevant inventory changes before certifying the result.
- R5: When cached results are reused, the engine shall isolate project, revision, producer and authorization context, bound bytes and return independent mutable values.
- R6: When rebuilding or removing a derived index, the engine shall leave immutable runs, transcripts, witnesses, bundles and attestations byte-for-byte unchanged.

- R7: Before functional start, the baseline shall use the current engine with its operation-scoped ledger memo and record distinct-filter header decodes, copies, source reads and end-to-end verdicts for N at least 8 and 32 and K=1,8,32; the candidate shall bound each record header decode to one per operation capture plus selected payload verification, without hiding capture or audit cost.
- R8: When any optional persistent ledger index is reused across operations, the engine shall replay the complete existing source closure before accepting cached parses and shall treat a new operation as new authorization and freshness evaluation.

- R9: Medir o custo residual sobre o layout 2 já agrupado por escopo antes de adicionar índice. Reutilizar a seleção nativa se cumprir as garantias e o orçamento. Exigir equivalência de perdas, ordem e identidade para a leitura de escopo e a auditoria global.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Comparar operações frias e quentes com e sem índice adicional. Manter a cobertura de registros sem bundle, nomes antigos e objetos realocados. O novo índice persistente permanece opcional.

### Affected areas
ReadReviewBundles, headers, CurrentReviewBundle, ReadReviewAttestations e ReadReviewRuns; replay/outcomes/doctor que têm scans próprios devem usar a seleção qualificada ou declarar a razão para o scan global.

### Approach
Construa projeções scope→bundles e bundle→attestations/runs com ordenação e critérios de latest idênticos aos atuais. Não armazene só a aprovação mais recente. Conserve a auditoria de inventário que demonstra completude; não faça o índice dizer que não há rejeições sem prova. Só inclua persistência se o baseline justificar; nesse caso, estenda a geração de forma versionada e publique com descriptor/CAS após replay do closure. Separe índice de seleção, payload imutável e verificação criptográfica; lookup rápido não é aprovação.

### Adopted contract: ledger-selection/v1
A entrega principal é seleção limitada por escopo. Use o mapa de diretórios do layout 2 como índice natural e complemente com índice reverso por operação apenas onde a medição justificar. Preserve os contratos done pose-review-ledger-is-read-once-per-operation (memo por produtor/raiz/filtro), pose-federated-source-proof-is-computed-once-per-operation (prova por identidade/pin) e pose-index-material-is-kept-per-repository-state (replay de closure entre operações). Esta spec acrescenta seleção entre filtros diferentes e redução de decodificação/cópia; não promete reduzir releitura obrigatória de bytes para provar frescor.

Limites: use no máximo 10.000 entradas por coleção e os limites de input/retido da operação pai, sem elevar tetos dos readers atuais. Guarde IDs, ordenação, owners atribuídos e perdas não atribuídas; o payload canônico e as assinaturas são sempre verificados. Enumeração parcial, índice desconhecido e orçamento esgotado são coverage loss/unavailable existentes, nunca coleção vazia. Persistência, se incluída, usa geração verificada e replay completo de bytes e diretórios antes do reuso; mtime/HEAD não substituem replay. Sem prova de benefício adicional no baseline com memo, entregue apenas o índice por operação.

### Non-functional acceptance
Para N registros e K filtros distintos, decodifique os N cabeçalhos no máximo uma vez na captura por produtor/projeto/operação; repetições do mesmo filtro não ampliam computação. Contabilize seleção, payloads, deep copies e auditoria separadamente. Fixe o baseline do motor atual antes de implementar e não derive alvo só do volume de bytes da pasta.

### Artifacts
- created: .pose/execution/starts/pose-governance-ledgers-indexed-by-scope.json
- created: pose-mcp/internal/pose/review_ledger_index.go
- created: pose-mcp/internal/pose/review_ledger_index_test.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/evidence_keyed.go
- created: .pose/project/adr/2026-12-18-select-governance-ledgers-in-memory.md
- modified: .pose/governance/validation-matrix.json

### API/contract changes
A ADR adota seleção interna. Permanecem as assinaturas, formatos de erro, CLI e MCP existentes.

### Technical risks
A auditoria de completude pode continuar O(N) em metadados por operação. O ganho pretendido é parar o parse/cópia O(Q×N); não prometer ausência de toda varredura.

### Delivery targets
- capability:governance-ledgers-indexed-by-scope module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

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
- Rationale: memo por filtro já foi entregue; a nova entrega deve reduzir o parse entre filtros distintos e preservar os custos de frescor que continuam obrigatórios.
- Consequences: não migrar nem ocultar artefatos nos projetos reais nesta fase.

## 6. Validation

### Strategy
Compare o leitor antigo com o novo em sequência de aprovação/rejeição, continuidade, recibos, legado sem reserva e história parcialmente ilegível. Acrescente registros no meio da leitura; remova ou adultere índices e arquivos; teste duplicatas e symlinks. Conte leituras de payload: múltiplas consultas ao mesmo escopo não podem parsear repetidamente payloads de escopos alheios. Verificações globais de história mantêm cobertura global.

### Deterministic checks
Execute `pose lint-spec pose-governance-ledgers-indexed-by-scope --strict --ready-check` para o planejamento. Antes de modificar código, execute `pose assess discover --if-stale --component pose-mcp`. Na implementação, execute `pose validate --strict --module pose-mcp --jobs 1`, `pose assess integrate`, `pose artifact-check --spec pose-governance-ledgers-indexed-by-scope --strict` e os casos de equivalência acima. A revisão de entrega exige preflight verde e bundle selado; uma task editorial de Opus não substitui esse gate.

### Known gaps
A aprovação de uma fixture com índice legado não garante frescor. A auditoria da fixture continua marcando a geração de entrada desconhecida, tanto antes quanto depois. O ensaio de seleção usa outra fixture, com Git temporário e auditoria completa.

### Requirement trace

- R1 [satisfied] test:TestLedgerSelectionDistinctFilters
- R2 [satisfied] test:TestLedgerSelectionCoverage
- R3 [satisfied] test:TestLedgerSelectionCoverage
- R4 [satisfied] test:TestLedgerSelectionAuditAndIsolation
- R5 [satisfied] test:TestReviewLedgerMemoAttributesEveryConsumingProducer
- R6 [satisfied] test:TestLedgerSelectionPreservesEvidence
- R7 [satisfied] commit:d06e216c6
- R8 [satisfied] test:TestReviewLedgerMemoIsNotServedAfterTheOperationEnds
- R9 [satisfied] commit:d06e216c6

## 7. Final Report

### Delivered scope

A [ADR de seleção](../adr/2026-12-18-select-governance-ledgers-in-memory.md) registra a linha de base. Em 18/12 a mesma instrumentação por overlay mediu 8, 32 e 256 decodificações no legado para N de 8, 32 e 256 respectivamente, em cada série de 1, 8 e 32 filtros. Para 256 registros e 32 filtros as decodificações caíram de 8.192 para 256 e as alocações de 12.617.032 para 4.854.688 bytes. Com um único filtro, as alocações cresceram de 4.311.000 para 4.727.480 bytes. Mantiveram-se N aberturas na captura, N na auditoria e K cópias de resultados por passagem. O layout 2 continuou resolvendo esses IDs ausentes sem abrir atestações. A segunda passagem não decodificou cabeçalhos. Os testes contam os pedidos de bytes acima da vista, para detectar trabalho repetido mesmo quando os bytes já estão em memória.

Em ensaio separado, populamos o memo de runs com N cópias de um run real de teste, cada uma com um bundle distinto. Cada filtro selecionou um registro. Para N de 8 e 32 e K de 1, 8 e 32, as cópias profundas caíram de N × K para K. A fixture de verificação manteve o veredito de aprovação e a ressalva de frescor descrita acima.

### Residual risks

A captura de atestações legadas tem custo inicial. A auditoria global ainda lê os registros canônicos, inclusive entradas sem dono. Nenhuma prova foi regravada. Nenhum índice novo persiste entre operações.

### Follow-ups

A revisão independente e o fechamento seguem pendentes.

### Execution log

2026-12-27 — d06e216c6 e 52f33b2c6. 11 testes normais e com detector de corridas. TestLedgerSelectionPreservesEvidence compara os arquivos antes e depois de duas operações em cada layout. R7 e R9 usam a medição da ADR de 2026-12-18. R8 é condicional, sem índice persistente.
