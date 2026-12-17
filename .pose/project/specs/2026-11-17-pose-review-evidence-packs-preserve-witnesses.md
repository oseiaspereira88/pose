---
slug: pose-review-evidence-packs-preserve-witnesses
status: draft
created_at: 2026-11-17
completed_at:
supersedes:
depends_on: pose-governance-ledgers-indexed-by-scope, pose-storage-evidence-portability, pose-storage-scale-benchmarks
priority: 2
components: pose-mcp
task_type: feature
delivers: surface:review-evidence-packs-preserve-witnesses
---

# Spec: Pacotes de evidência histórica preservam witnesses e rejeições

## 1. Intent

### Goal
Permitir compactação reversível e verificável de registros históricos sem expirar evidência nem reescrever a história auditável.

### Business value
A maior parte dos bytes acumulados está em registros de revisão, não nos aproximadamente 4,9 MB de specs. Uma política de armazenamento merece contrato separado do catálogo ativo; esconder evidência antiga não equivale a preservá-la.
Consulte a [investigação de escalabilidade](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) para medições, limitações e inventário.

### Constraints
Preserve os gates e os registros imutáveis existentes. Esta spec planeja funcionalidade futura; não há implementação nem aprovação de entrega implícita no draft. Submeta a [ADR proposta](../adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md) e os contratos da spec à revisão antes do start funcional.

### Non-goals
Não reduza o rigor dos verifiers, não use status done como prova, não conceda autoridade por descoberta e não apague evidência. Não altere a policy de outro projeto nem o experimento anterior sem o tratar explicitamente no change set.

## 2. Requirements

- R1: When an authorized maintainer previews historical evidence packing, the engine shall identify the complete transitive evidence closure, its digests, witnesses and external references and shall perform no deletion.
- R2: When a pack is published, the engine shall preserve original record identities, byte digests, rejecting attempts, transcript availability under the existing access policy and witnessed continuity.
- R3: When a reader verifies packed evidence, it shall enforce path containment, maximum expanded bytes, entry and depth limits and detect omitted, duplicate, reordered or altered records.
- R4: When packing or unpacking is interrupted, the engine shall resume from a digest-bound journal and preserve a readable verified predecessor until durable publication is confirmed.
- R5: When any supported reader or consuming project cannot resolve packs, migration shall remain disabled and the engine shall retain the original storage layout.
- R6: When evidence is packed, retention shall remain without automatic expiry and the engine shall neither prune Git history nor treat scope terminality as permission to discard records.

- R7: Publicar somente cópias verificáveis nesta etapa. Medir custo por busca, pico de disco, bytes de checkout e deltas do Git em pacotes imutáveis com tamanho limitado. Preservar cada falha, testemunho, reserva, continuação e recusa.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Usar como controle o ensaio de 13.500 arquivos do relatório. Comparar zlib por arquivo com o formato escolhido e incluir manifesto e índices na conta. A substituição física é exclusiva de pose-storage-pack-adoption.

### Affected areas
Resolução de payloads/witnesses/transcripts loose e packed, history-check e a nova manutenção de packs; não depende da movimentação de specs.

### Approach
Comece com manifesto e pacote verificável sem apagar os originais. Qualifique leitura, migração e restauração antes de qualquer substituição física; a adoção da substituição exige decisão específica de armazenamento e compatibilidade. Nunca empacote credenciais privadas ou chaves junto da evidência exportável. Preserve os bytes lógicos que history-check testemunha, a disponibilidade dos transcripts e o inventário de recusas. Evite compressão automática no close: use operação explícita de manutenção depois de qualificada.

### Proposed contract: evidence-pack/v1
Defina manifesto fechado e content-addressed com IDs, paths lógicos, tamanhos expandidos, SHA-256 e closure de witnesses/transcripts. A primeira operação é preview e cópia verificável; não inclui deleção de originais nem TTL. Use os limites existentes de registros/transcripts/inventário do verifier como teto também para a soma expandida do pacote, sem relaxá-los. Versão desconhecida, entrada ausente, duplicada ou fora do path permitido é unsupported/coverage loss; nunca ausência limpa. Lookup e restore mantêm a autorização original. Fixe formato de bytes, codec e disponibilidade offline na ADR específica de armazenamento antes do start; esses são gates explícitos pendentes, mesmo com ready-check estrutural verde.

### Non-functional acceptance
Meça bytes loose, pack e histórico Git separadamente; a leitura de uma prova não pode exigir expansão ilimitada do pacote inteiro. Use orçamento de bytes expandidos e contadores de entradas/seek, além de round-trip de todos os bytes lógicos. A spec continua draft condicionada à decisão de armazenamento, sem promessa de speedup ou redução de Git history.

### Artifacts
- created: pose-mcp/internal/pose/review_evidence_pack.go
- created: pose-mcp/internal/pose/review_evidence_pack_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/cli/historycheck.go
- created: pose-mcp/internal/cli/review_evidence_pack.go
- modified: .pose/governance/validation-matrix.json

### API/contract changes
Adote o contrato versionado da ADR proposta antes da implementação. Fixe schemas, erros, limites e comportamento legado antes do start funcional, usando os contratos propostos nesta spec; atualize help, catálogo MCP, goldens e scaffolds que a implementação efetivamente afetar antes de selar o sujeito.

### Technical risks
Este é planejamento condicionado à decisão do maintainer sobre armazenamento. Não altera retention_ttl_seconds:0, não autoriza deleção e não está no caminho crítico da primeira correção do doctor.

### Delivery targets
- surface:review-evidence-packs-preserve-witnesses module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Investigar problema e produzir proposta inicial.
- [ ] Revisar a ADR proposta e completar contratos de implementação.
- [ ] Executar assessment do módulo e ready-check antes do start.
- [ ] Implementar com teste de regressão que falha no comportamento anterior.
- [ ] Executar matriz aplicável, equivalência semântica e verificação de segurança.
- [ ] Selar o sujeito e obter revisão independente Opus 5.5 via pose delegate.
- [ ] Fechar pelo gate POSE e registrar fragmento de changelog.

## 5. Decisions

### Decision D1
- Date: 2026-11-17
- Context: a exploração autorizada deve produzir specs executáveis sem fingir que o contrato proposto já foi adotado.
- Decision: manter a spec draft até a qualificação dos contratos e dependências; usar a ADR proposta como base da revisão.
- Rationale: armazenamento de evidência tem riscos de disponibilidade e witnesses próprios; não depende de mover specs nem autoriza expirar provas.
- Consequences: não migrar nem ocultar artefatos nos projetos reais nesta fase.

## 6. Validation

### Strategy
Faça round-trip byte-for-byte; corrompa manifesto, remova uma rejeição, duplique IDs e omita transcript obrigatório; teste arquivo especial, path traversal, symlink, decompression bomb e limites. Verifique história antiga com leitor novo, pacote ausente, versão desconhecida, corrida de publicação e restauração. Meça tamanho/entradas antes/depois separando working tree, Git objects e tempo de verificação; a migração não deve alegar redução do histórico Git.

### Deterministic checks
Execute `pose lint-spec pose-review-evidence-packs-preserve-witnesses --strict --ready-check` para o planejamento. Antes de modificar código, execute `pose assess discover --if-stale --component pose-mcp`. Na implementação, execute `pose validate --strict --module pose-mcp --jobs 1`, `pose assess integrate`, `pose artifact-check --spec pose-review-evidence-packs-preserve-witnesses --strict` e os casos de equivalência acima. A revisão de entrega exige preflight verde e bundle selado; uma task editorial de Opus não substitui esse gate.

### Known gaps
O ready-check atesta estrutura documental, não aprovação da ADR, cumprimento das dependências nem prontidão funcional. Não execute start enquanto os contratos propostos e os gates explícitos não tiverem sido qualificados.
Os testes de implementação são critérios futuros e ainda não foram executados. O relatório registra as medidas exploratórias e as falhas preexistentes; não as confunda com qualificação da feature.

## 7. Final Report

### Delivered scope
Planejamento inicial; implementação pendente.

### Residual risks
A implementação e a qualificação permanecem pendentes; os riscos específicos estão em Technical risks.

### Follow-ups
Nenhum follow-up adicional nesta fase; o trabalho pendente está nos requisitos e tarefas desta spec.
