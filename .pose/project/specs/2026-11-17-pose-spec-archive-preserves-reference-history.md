---
slug: pose-spec-archive-preserves-reference-history
status: draft
created_at: 2026-11-17
completed_at:
supersedes:
depends_on: pose-spec-catalogue-indexed-by-identity, pose-spec-discovery-selects-active-work, pose-instance-layout-decision, pose-instance-layout-migrator, pose-instance-layout-switch
priority: 1
components: pose-mcp
task_type: feature
delivers: surface:spec-archive-preserves-reference-history
---

# Spec: Arquivo físico de specs preserva identidade e prova histórica

## 1. Intent

### Goal
Arquivar automaticamente a spec done após fechamento governado, com migração recuperável e resolução histórica independente do caminho físico.

### Business value
Mover uma spec done para fora da árvore reconhecida hoje torna GetSpec incapaz de resolvê-la e faz follow-ups sumirem sem perda de cobertura explícita. A prova federada compara revisões usando o caminho atual; a migração precisa preservar a localização em cada revisão.
Consulte a [investigação de escalabilidade](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) para medições, limitações e inventário.

### Constraints
Decisão do mantenedor (2026-12-02): o arquivamento é o comportamento padrão. Reancorado no layout: o destino e o journal de realocação são os da ADR `pose-instance-layout-decision`, e as instâncias existentes passam a arquivar pelo mesmo migrador (`pose-instance-layout-migrator`), para que nenhuma spec migre duas vezes. O layout 2 terá arquivamento por padrão após a qualificação dos leitores e da migração. A adoção de retenção de evidências continua separada.
Preserve os gates e os registros imutáveis existentes. Esta spec planeja funcionalidade futura; não há implementação nem aprovação de entrega implícita no draft. Submeta a [ADR proposta](../adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md) e os contratos da spec à revisão antes do start funcional.

### Non-goals
Não reduza o rigor dos verifiers, não use status done como prova, não conceda autoridade por descoberta e não apague evidência. Não altere a policy de outro projeto nem o experimento anterior sem o tratar explicitamente no change set.

## 2. Requirements

- R1: When the archive contract is qualified and enabled (by default on layout 2 after the compatibility gate) and a spec passes the existing close gate, close shall publish its done transition and recoverable archive operation into .pose/project/specs/archive without requiring an additional user command.
- R2: When a read resolves an archived spec by identity or pinned revision, the engine shall find its canonical content and original historical location without modifying sealed bundles, attestations, receipts or Git history.
- R3: When archive publication is interrupted or races with another writer, the engine shall expose an explicit pending or unavailable state, prevent duplicate executable identities and resume idempotently from a journal bound to expected inputs.
- R4: When migrating existing done specs, preview shall enumerate identities, source and destination digests, links, proof compatibility and engine consumers; apply shall require the preview digest and current project authority, and shall refuse changed inputs.
- R5: When restoring an archived spec to the active storage tree, the engine shall preserve status and completed_at and shall not reopen, reapprove or reassign authority as a side effect.
- R6: When a terminal spec has open follow-ups, release obligations, roadmap membership, remediations or external consumers, archiving shall preserve their visibility in the corresponding complete or referenced query.
- R7: When an archive candidate is a folder or split spec, the engine shall preserve its required sections and colocated assets, enforce containment and refuse conflicting identities, symlinks, unsafe paths or unsupported contracts.
- R8: When migrating an adopting instance, the engine shall verify the supported reader/writer deployment set and refuse automatic migration without its compatibility gate; it shall not claim that arbitrary legacy binaries recognize a new marker.
- R9: When archive-only movement changes neither reviewed commitment nor governing proof, supported readers shall preserve the prior proof verdict; semantic changes and missing or tampered evidence shall still invalidate it.
- R10: When archiving a flat or folder spec, the engine shall preserve its amendment journal, colocated assets and references, and create/new-spec/restore/transfer shall detect conflicting identities across both storage trees and declared frontmatter slugs.

- R11: When a spec is archived, restored, edited or corrupted in either tree, the specs input binding shall cover both storage trees and the relocation journal under a versioned schema; stale generations and historical cursors shall be rejected, including same-size/same-mtime mutations.
- R12: When an archive plan targets a source used by another project, migration shall require its declared deployment and consumer compatibility matrix: readers of the new archived revision shall be qualified, while consumers left on an old pin shall retain a matching old source tree; an unknown consumer deployment shall block migration and no consumer pin shall be changed as a side effect.
- R13: When close triggers archival, the engine shall follow the named filesystem durability and recovery phases in the proposed ADR, publish the spec-closed event with schema spec-close-record/v1 in the operation journal after durable lifecycle publication, without assuming an existing spec receipt, and attribute only verified relocation paths to a dedicated POSE-Relocation change set with the qualified lifecycle delta rather than attributing implementation or semantic changes through that marker.

- R14: When an artifact claim names the former path of a relocated spec, delivery-integrity shall satisfy existence and action semantics only through a verified relocation witness for the same identity/content, without rewriting the old claim or treating an arbitrary rename as deletion-proof.
- R15: When a workspace executor or embedded mirror reads another workspace, adoption shall require its own reader revision and fail-closed readiness qualification; an archived done target shall remain refused and an unknown/incomplete spec shall never be skipped as a legacy warning.
- R16: Before the first archive-related intent or move, adoption shall publish and verify a v2 generation with the actual empty or absent archive/journal inputs; adoption shall also verify Git ignore rules for durable journals/snapshots and transient lock/staging, refusing misconfiguration; operations shall refuse a v1 current generation and shall disclose staleness from their first controlled input write.
- R17: When close, archive, restore, start, creation, transfer or index maintenance can intersect an archive operation, writers shall use the project archive barrier and existing lifecycle locks in the specified order, and A5 shall refuse publication while another archive intent is unresolved.
- R18: When lifecycle change and relocation share one Git commit, the witness shall prove the committed pre-close blob, exact authorized lifecycle-only delta and post-close blob; a byte-identical rename from an already committed post-close blob shall also be supported, while all other source/destination deltas shall be refused.
- R19: When a crash occurs before or after C0, a durable archive-required marker shall identify the obligation before terminality can become visible; only validated outputs of the current operation may bypass its dirty-output guard, and subsequent lifecycle operations shall require the mandatory durable relocation artifacts defined below committed.

- R20: When preview/apply migrates multiple legacy done specs, one operation shall contain the ordered multi-identity plan and per-item states, resume item work idempotently and publish A5 once for the complete batch; automatic close shall remain a single-identity operation.
- R21: After A5 publishes a verified v2 generation containing the complete journal digest, the engine shall retain its immutable publication snapshot outside generation inputs and normal generation pruning; later unrelated index staleness shall not reopen the resolved archive operation.
- R22: When journals from branches/worktrees are merged, location selection shall be reconstructed deterministically from their causal chains; independent identities shall commute, divergent histories of one identity shall conflict, and a hand-merged derived manifest shall never override authoritative journals.

- R23: Mover apenas specs done para `.pose/project/specs/archive/` e preservar o ramo como coleção disjunta da descoberta ativa. Separar o evento spec-close-record/v1 do futuro spec-closure/v1. A realocação não inicia por si só um relógio de expiração de evidência.

## 3. Technical Plan

### Integração com retenção

Consulte a [ADR de ciclo de vida](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de dezembro](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Testar colisão entre arquivo e árvore ativa, emendas, follow-ups abertos, pins antigos e restore sem reabertura. Os comandos propostos continuam condicionados à qualificação de todos os consumidores.

### Affected areas
Transição real de close (CLI e domínio), journal de archive, leitores de ambas as árvores, binding de geração, cursores, normalização de claims e caminhos, follow-ups, criação/restauração e compatibilidade federada.

### Approach
Use .pose/project/specs/archive com o mesmo layout relativo da spec e um registro de relocação por identidade/revisão/digests. Preserve bytes da spec concluída ao mover. Aplique C0/A1–A5 e a atribuição qualificada da ADR: nenhum rename de vários arquivos é anunciado como transação atômica. Proponha spec-archive preview/apply/resume/status/restore com dry-run e seleção de projeto; nomes são parte desta spec, não comandos já entregues. Resolva caminhos antigos no commit selado; aliases são referências, nunca uma segunda spec executável. Migre links de Markdown e do site ou forneça resolução de links preservada. Qualifique writer/reader em todos os comandos que o inventário identifica; mantenha instâncias antigas no layout antigo até qualificação.

### Proposed contract: spec-relocation/v1
O close atual de spec não tem recibo: closeout_receipt.go só cobre milestone/roadmap, e o checkpoint de spec é removido no fim. Esta feature adiciona spec-close-record/v1 como evento no próprio .pose/project/relocations/operations/<id>.jsonl; não cria nem depende de um recibo antigo inexistente. O novo evento é governance, incluído no binding do journal e na exceção estrita de produtor/commit. Grave close-prepared antes da transição e spec-closed somente depois da publicação durável e verificada do lifecycle. A ausência de evento spec-closed após crash é pending, não done legado seguro.

O plano de operação contém kind (auto-close|legacy-migration|restore), operation_id, contexto/base_revision e items ordenados por identidade, com arquivos/layout, blobs pre/post, hashes e predecessor de localização. Auto-close tem um item; migração em lote tem M itens e um plano/digest, com A2–A4 idempotentes por item e um único A5 global. Commit obrigatório vale entre operações independentes, não entre itens do lote. Limites propostos: 10.000 identidades, 100.000 arquivos e 128 MiB de metadados observados, sempre subordinados a limites menores do pai; mova payloads em stream com orçamento, sem reter a árvore toda. Nenhum limite autoriza truncar o plano.

Para done legacy, use observação do commit/blob que já contém done e as evidências de review aplicáveis ao contrato histórico, sem inventar recibo v1 ou data antiga de close. A migração não cria spec-close-record de fechamento retrospectivo: seu evento é migration-source-observed. Compare o veredito original e preserve seus blockers/limitações; ausência de prova que o contrato exige continua bloqueio. Teste expressamente done legacy sem qualquer recibo/checkpoint de close. Registre fonte e data da observação atual, não uma aprovação nova.

A3 publica location-committed no journal por append/CAS de sequência; ele é a autoridade de localização. O mapa .pose/index/spec-locations.json é derivado dos journals, oitavo arquivo da geração v2, publicado por A5 com o descriptor por último. Não digira esse mapa como input specs-input/v2: isso seria ciclo. Binding cobre árvores de specs e journals canônicos; o mapa é output verificado contra eles. Catalogue usa o provider archive desta feature para resolver identidade/revisão, sem exigir a feature no gate anterior do catalogue.

A5 inclui no descriptor v2 archive_completions com operation_id e digest do journal complete, e retém uma cópia imutável desse descriptor verificado em .pose/index/relocation-publications/<generation-id>.json depois da publicação live confirmada. Essa cópia é output, não input de geração/journal/federated-material, e não segue a poda normal de generations. O histórico imutável verifica missing/rewritten. Estado resolved deriva dessa publicação histórica e do digest do journal, não de a geração corrente continuar fresh para sempre. Edição posterior de uma spec pode tornar o projeto stale sem reabrir a operação antiga. Não alegue que a snapshot histórica torna o índice atual current.

Se a publicação live ocorreu e a retenção da snapshot falhou, A5 continua pendente sob a barreira; resume confirma o descriptor live e retém a cópia ou publica nova geração verificada se a evidência antiga não estiver disponível. Nunca fabrique prova de publicação passada. O resultado só anuncia resolved depois da cópia durável/read-back; o journal complete continua imutável e não incorpora o futuro generation_id.

### Construção sem ciclo
A5 constrói o provider candidato diretamente dos journals capturados e dos arquivos, sob a posse da operação, sem depender do manifesto antigo pinado ou da snapshot de publicação ainda inexistente. Reutilize a regra entregue de que material de index não pergunta closeout. Snapshot/estado de acknowledgement de A5 não participa do payload ou input federated-material; é estado operacional, não prova de entrega da spec. Leitores públicos continuam mostrando pending/unknown até o contrato de publicação concluir; a visão interna de construção não concede autoridade para outro writer. Teste a construção fria do primeiro archive sem descriptor/snapshot de conclusão e rejeite recursão index→closeout→index.

### Conjunto fechado do commit POSE-Relocation
Obrigatórios no commit POSE-Relocation e verificados por conteúdo: fontes/destinos exatos do plano, journal único e snapshot exata relocation-publications/<generation-id>.json. R19 exige somente esses artefatos duráveis commitados antes do próximo lifecycle independente. Opcionais e derivados: os sete arquivos de IndexGenerationFiles, spec-locations.json e generation.json; se incluídos, devem formar geração v2 verificada cujo binding corresponda à árvore do próprio commit, não a inputs locais não commitados. Caso contrário, exclua-os desse commit e regenere em commit normal de índices. Uma regeneração entre A5b e o commit não invalida a publicação histórica retida. Conflitos de todos os índices derivados no merge são resolvidos por reconstrução, nunca escolhendo um lado como autoridade. Teste relocation-commit-with-unrelated-dirty-spec, index-regenerated-between-a5-and-commit e merge-two-relocation-branches-regenerates-indexes. Não permita lock/staging, checkpoints transitórios, código, specs fora do plano ou edits de semântica/final-report. O próprio journal é o novo close record: não há arquivo de recibo extra escondido no whitelist. Para flat/folder, C0 só muda status/completed_at do frontmatter; para split, o par pre/post de STATUS.md é autorizado pelo novo close record e todos os outros arquivos permanecem idênticos. Não trate STATUS.md como frontmatter inexistente.

### Merge e reconstrução
Cada item referencia o evento de localização predecessor por operation_id+digest; ordene por causalidade, não por relógio. Journals de identidades independentes comutam e recompõem spec-locations.json mesmo se o merge textual desse arquivo falhar. Duas pontas divergentes para a mesma identidade são relocation-identity-conflict, não last-writer-wins. Manifesto divergente dos journals é coverage loss/unavailable até reconstrução; não autoriza alias por ser JSON bem formado. Reconcile deve ter preview/digest/contexto e manter todos os journals; uma decisão material não é tomada pelo agente em nome do owner. Restore cria novo evento/operação, sem reescrever o journal completo anterior. Teste dois branches/worktrees com identidades distintas e, separadamente, dois moves concorrentes da mesma identidade.

### Paths, writer barrier e composição com executores
Use .pose/project/relocations/operations/<operation-id>.jsonl para os eventos autoritativos de classe governance. O manifesto .pose/index/spec-locations.json é derived-index reconstruível, não autoridade CAS paralela; A3 comita o evento no journal. Snapshots relocation-publications também são outputs derived-index, mas sua retenção é imutável e verificada pelo histórico. Journals e snapshots devem ser tracked no Git; staging e .project.lock devem ser ignorados. A adoção verifica com git check-ignore que journals e snapshots não são ignorados e lock/staging são; falha recusa adoção. O motor atual não gera .gitignore; qualifique as regras da própria instância e teste clone limpo do commit POSE-Relocation. O lock .pose/project/relocations/.project.lock é runtime derived-evidence, excluído explicitamente do binding. O specs-input/v2 digere os arquivos canônicos e ausência, recusando entradas desconhecidas/ilegíveis fora das classes de staging/lock reconhecidas.

A adoção qualifica geração v2 antes de criar qualquer prepare de close/arquivo. Os eventos close-prepared e spec-closed definidos na tabela da ADR registram archive_required, operation_id, committed_source_revision/path/blob, pre_close_digest, post_close_digest e delta lifecycle exato. A precondição de archive automático exige que cada arquivo pre-C0 corresponda ao blob commitado; se houver alteração operacional não commitada além do delta do próprio close, oriente commit antes do close, sem inventar prova. O verificador aceita parent blob igual ao post-close (rename puro), ou parent igual ao pre-close com o delta C0 exato; qualquer outro parent/blob/campo recusa a exceção.

O barrier por projeto é obtido antes dos locks atuais de lifecycle/transfer e do lock de geração. Operações multi-projeto seguem ordem canônica de project_id antes dos locks internos. Close/archive/restore/start/new-spec/spec-transfer e publicação de index devem consultar a barreira; o A5 do owner usa contexto de posse validado, não um bypass por variável pública. Falha deixa journal pendente mesmo após liberação/recovery do lock. Outro archive não inicia C0/A1 até resolver o anterior, e A5 revalida ausência de intents alheios. Não roube lock por idade. O produtor da operação corrente valida cada output contra seu journal/digest para a exceção estreita do dirty-check; antes do próximo lifecycle commit os artefatos obrigatórios duráveis definidos acima, sem isentar a árvore inteira por prefixo.

Na matriz de deployments, inclua executores que leem workspaces de terceiros, além do par fonte/consumidor federado. Para o Harness Harne8, a revisão própria é SYNC.json + build consumidor, não apenas o pin da fonte: readiness.go deve tratar unknown/not-found sem cobertura como bloqueio mesmo sem atomic-start adotado. Exija espelho archive-aware sincronizado, parity e os testes de alvo done arquivado e dependência arquivada antes de qualquer workspace desse executor adotar archive. Esse código consumidor pertence ao Harne8 e requer seu change set canônico; esta spec só declara o gate de composição, não autoriza editar o outro projeto ou declarar a correção entregue no motor. Um executor antigo ou desconhecido impede adoção nesse deployment. Não alegue contenção de um binário arbitrário executado fora do conjunto declarado.

### Existência das claims
Use o inventário spec-path-claims.tsv na migração. Uma spec que declara seu próprio arquivo e uma spec ativa que declara o arquivo de outra spec arquivada devem conservar claims, observed e veredito após relocação verificada. O journal resolve caminho/identidade/digest em cada revisão; não reescreva as claims originais nem ignore todo path de archive. Alteração semântica, delta lifecycle extra ou witness ausente permanece erro.

### Lotes e itens recusados
O preview lista inclusões e exclusões com motivo tipado e seu digest cobre ambos. Apply usa somente a seleção explicitamente aprovada. Se qualquer item selecionado divergir após A1, a operação fica blocked-item com estado por item preservado; não trunque o lote nem publique A5 parcial. Resume usa plan-amended com preview/digest e autoridade atuais conforme a ADR; só exclui item anterior a location-committed e preserva os já A3/A4. Item committed exige conclusão ou reparação específica, sem rollback implícito; teste um done legacy com blocker histórico e alteração no meio do lote.

### Non-functional acceptance
Inventarie uma vez por operação e mova O(M) arquivos/bytes do plano, mais a auditoria necessária; lookup histórico pós-captura não volta a percorrer N specs por slug. Pare e retome em cada fronteira C0/A1/A2/A3/A4/A5; compare provas e perdas, não apenas tempo.

### Artifacts
- modified: .gitignore
- created: pose-mcp/internal/pose/spec_archive.go
- created: pose-mcp/internal/pose/spec_archive_test.go
- created: pose-mcp/internal/cli/spec_archive.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/amendments.go
- modified: pose-mcp/internal/cli/scaffold.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: .pose/governance/validation-matrix.json

- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/index_federated_material.go
- modified: pose-mcp/internal/pose/followups_parse.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/recurrence_effect.go
- modified: pose-mcp/internal/cli/semantic_suggest.go
- modified: pose-mcp/internal/pose/remediation_lineage.go
- modified: pose-mcp/internal/mcpserver/pagination.go
- modified: pose-mcp/internal/pose/index_generation_test.go
- modified: pose-mcp/internal/mcpserver/pagination_test.go
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

- modified: pose-mcp/internal/cli/historycheck.go

### API/contract changes
Adote o contrato versionado da ADR proposta antes da implementação. Fixe schemas, erros, limites e comportamento legado antes do start funcional, usando os contratos propostos nesta spec; atualize help, catálogo MCP, goldens e scaffolds que a implementação efetivamente afetar antes de selar o sujeito.

### Technical risks
A elegibilidade inicial é apenas done. Não mova superseded/abandoned automaticamente nesta entrega. O resultado do close e o estado de arquivamento precisam distinguir terminalidade de falha operacional posterior; não faça rollback do lifecycle/novo close record já duráveis para ocultar falha de movimentação.

### Delivery targets
- surface:spec-archive-preserves-reference-history module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [ ] Qualificar o gate externo bloqueante Harne8 com SYNC/paridade e os três testes nomeados na Validation.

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
- Rationale: close durável e relocação recuperável têm estados e atribuição próprios; misturá-los com a implementação invalidaria provas ou ocultaria falhas.
- Consequences: não migrar nem ocultar artefatos nos projetos reais nesta fase.

## 6. Validation

### Strategy
Pare depois de cada fase e retome; concorra close, restore e migração; teste ENOSPC e durabilidade não confirmada. Compare review-check, closeout-check, history-check, artifact-check, followups e aceitação xref antes/depois em clones dos dois projetos. Teste pins antes e depois da migração e remediação do mesmo arquivo. Alterar conteúdo, quebrar a evidência histórica ou o novo close record, ou omitir arquivo deve continuar bloqueando. Exercite flat, dated, folder e split, com assets e links. O teste move-only atual deve perder lookup/follow-up; o contrato novo deve preservá-los.

### Deterministic checks
Execute `pose lint-spec pose-spec-archive-preserves-reference-history --strict --ready-check` para o planejamento. Antes de modificar código, execute `pose assess discover --if-stale --component pose-mcp`. Na implementação, execute `pose validate --strict --module pose-mcp --jobs 1`, `pose assess integrate`, `pose artifact-check --spec pose-spec-archive-preserves-reference-history --strict` e os casos de equivalência acima. A revisão de entrega exige preflight verde e bundle selado; uma task editorial de Opus não substitui esse gate.

### Gate externo bloqueante de composição
Antes da adoção em workspace executado pelo Harne8, exija change set canônico do espelho archive-aware e do readiness consumidor, sincronização SYNC.json/paridade e testes named: archived-done-target-is-refused, archived-dependency-resolves e incomplete-or-archive-workspace-not-found-is-not-skipped. Nenhum desses testes foi executado/entregue por este planejamento. Até isso existir, a adoção nesse deployment está bloqueada. Coverage incompleta ou workspace com archive/relocations presentes exige fail-closed; o comportamento legacy de not-found com cobertura completa em workspace sem archive não é alterado incidentalmente por esta spec. Registre xref ao draft Harne8 quando sua autoridade/gate permitir; não crie cópia local nem finja que o ready-check verificou o consumidor.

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
