---
slug: pose-storage-cleanup-plans
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-retention-profiles, pose-storage-operational-residue, pose-storage-producer-lifetimes
priority: 14
components: pose-mcp
task_type: feature
delivers: surface:storage-cleanup-plans
surface: standard
---

# Spec: Prévia e aplicação segura da limpeza operacional

## 1. Intent

### Goal
Listar o destino de cada candidato e aplicar somente a seleção operacional previamente verificada.

### Business value
As regras de relatórios, conhecimento, eventos e temporários têm relógios e comportamentos diferentes. A seleção por data não basta.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Excluir deste fluxo substituição de pacotes, evidência imutável, poda do Git e operações em outro projeto sem autoridade própria.

## 2. Requirements

- R1: Oferecer `pose storage cleanup --dry-run` por padrão sem escrita, nem mkdir. Exibir manter, arquivar, consolidar, remover ou bloquear com razão, cobertura, classe e bytes líquidos. Não somar arquivo movido como espaço liberado.
- R2: Exigir `--apply --expect-plan <digest>` vinculado à seleção, autoridade, revisão, relógio, política e objetos. Sob trava, conferir novamente identidade, proprietário, digest, dependentes e retenção explícita.
- R3: Usar journal recuperável com estado por item e quarentena limitada para conteúdo recuperável. Falhas e concorrência não removem conteúdo novo nem ocultam remoção parcial. Recusar links e caminhos fora da instância.
- R4: Respeitar as salvaguardas dos comandos existentes e o histórico JSONL. Tornar listagens e simulações livres de efeitos, inclusive quando archive não existe. Compatibilizar a documentação de events-housekeeping com seu parser real.
- R5: Registrar motivo, versão de política, intervalo, itens, erros e resultado sem copiar conteúdo sensível. Limitar a retenção do próprio log operacional e preservar recibos necessários.

## 3. Technical Plan

### Affected areas
Compor os provedores de manutenção em um planejador por classe. Separar simulação, preparação, confirmação, quarentena, restauração e liberação. A falta de suporte a uma fase bloqueia aquela ação.

### Artifacts

- modified: pose-mcp/internal/pose/storage_residue_test.go
- created: .pose/execution/starts/pose-storage-cleanup-plans.json
- modified: docs-site/docs/cli.md
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/storage.go
- created: pose-mcp/internal/pose/storage_cleanup.go
- created: pose-mcp/internal/pose/storage_cleanup_test.go
- created: pose-mcp/internal/cli/storage_cleanup.go
- created: pose-mcp/internal/cli/storage_cleanup_batch.go
- created: pose-mcp/internal/cli/storage_cleanup_batch_test.go
- created: pose-mcp/internal/pose/storage_cleanup_batch.go
- modified: pose-mcp/internal/pose/storage_classes.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/pose/storage_residue.go
- modified: pose-mcp/internal/cli/knowledge_purge_round32_test.go
- created: .pose/project/changelogs/unreleased/pose-storage-cleanup-plans.md
- created: pose-mcp/internal/cli/storage_cleanup_test.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/dora_events.go
- modified: pose-mcp/internal/pose/storage_references.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- surface:storage-cleanup-plans module:pose-mcp profile:cli-surface entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Especificar seleção, quarentena e erro por item.
- [x] Integrar os provedores com testes de simulação sem escrita.
- [x] Ensaiar restauração e reconciliação.

- [x] Registrar o check `storage-cleanup-safety` na matriz e produzir resultado estruturado com proveniência da revisão candidata.

## 5. Decisions

O relatório de uma simulação não é credencial. Cada escrita revalida a autoridade e a seleção.

### Decision D1
- Basis: R1, R3
- Só relatório arquivado há mais de 365 dias pode ser removido, e apenas se o commit do plano guarda os mesmos bytes. O Git já é a quarentena desse conteúdo, e outra cópia local não liberaria espaço. Notas são registros permanentes e não saem do arquivo.

### Decision D2
- Basis: R2
- Uma lacuna ligada a um escopo bloqueia só o que depende dele, como manda a R3 de spec:pose-storage-reference-closure. Lacuna sem escopo bloqueia todo efeito. A remoção exige que não haja lacuna alguma.

### Decision D3
- Basis: R1
- Consolidar aparece no plano sem aplicação. O destino é escolha de uma pessoa, em `pose storage disposition`. Caches e temporários continuam com a coleta automática até spec:pose-storage-housekeeping.

## 6. Validation
### Execution log

- self-review: at=2027-01-01T14:15:50Z session=same passes=1 findings=3 fixed=3 stop=clean

2027-01-01 · R1, R2, R3 e R5. Sem `--select`, a prévia reúne notas, relatórios, checkpoints e investigações, e cada item tem o digest da sua prévia individual. O lote para no primeiro item não confirmado e registra o estado de cada um. Medição neste repositório em 11 s: 139 itens com ação, 209 mantidos. A limpeza segue bloqueada no ambiente desta execução por 11 referências ao projeto Harne8, que não está acessível nele. A revisão própria corrigiu três pontos: item mantido aparecia como bloqueado por cobertura, a prévia conferia o fechamento de cada checkpoint mesmo sem poder agir (27 s) e os arquivos `.gitkeep` e `vision.json` não tinham produtor, o que bloqueava tudo.

2026-12-31 · A validação da integração detectou a referência gerada desatualizada. Os dois manuais e suas cópias distribuídas voltaram a listar --restore conforme o parser e a ajuda de storage cleanup. python3 docs-site/reference.py passou após a regeneração.

2026-12-28 · Continuidade 13. Subprocessos encerrados com código 74 antes e depois da remoção do checkpoint sob trava. TestStorageResidue e TestStorageCleanup passaram, inclusive repetição sem alterar o recibo e restauração integral. Outros provedores ainda sem autorização de descarte. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Quarentena e restauração de checkpoints registram diagnóstico por item. A repetição confere a revisão, política e identidade terminal. Evidências em knowledge:pose-continuation-12.

2026-12-28 · Continuidade 12, a partir de knowledge:pose-continuation-11. A recuperação e a restauração verificam cancelamento antes e depois da aquisição da trava. TestStorageResiduePlannedRecovery e TestStorageResidueRestore exercitam a interrupção antes da escrita. Verificações e limites em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. TestStorageResidueRestore simula interrupção após persistência no destino, antes da retirada do recibo. Uma nova prévia finish-restore exige os mesmos bytes e referências. A aplicação mantém arquivo e data de modificação, recusa conteúdo divergente e libera a vaga.

2026-12-28 — knowledge:pose-continuation-09. R1–3. --restore possui prévia e autorização exclusivas. Reconstitui a entrada ausente no censo anterior, verifica a conclusão e referências, exige destino ausente e confere a publicação antes de retirar a cópia privada. TestStorageResidueRestore detectou divergência no censo pela própria retirada do checkpoint. Correção e repetição na engine e CLI aprovadas. Nenhuma limpeza retrospectiva.

2026-12-28 — knowledge:pose-continuation-08. R1–3. O provedor de checkpoints mantém uma vaga de quarentena no cache com plano e bytes originais, conferidos antes da remoção e na repetição. A vaga ocupada por outro objeto bloqueia o plano. Sem liberação física declarada. Restam recuperação operacional entre dias, rotação, diagnóstico geral e outros provedores.

2026-12-28 — R1–3 e R5. TestStorageCleanupSharedDocument reproduziu a seleção de documento com vínculo físico. A prévia e suas repetições sob trava agora bloqueiam esse caso. TestStorageCleanupAfterEffects injetou troca após mover e após registrar a realocação. Ambas as fixtures preservaram o original e a substituição. O diagnóstico rotativo agora inclui digest do item, estado e código de erro sem nomes ou caminhos. O journal continua sendo a autoridade. Quarentena geral e demais provedores pendentes.

2026-12-27 — Seleção individual de conhecimento vencido ou relatório antigo.
O movimento conserva o original no arquivo e usa o journal de realocação.
O diagnóstico rotativo não autoriza replay. Em fixtures, 17 testes locais
passaram, 16 também com race. Vet e build passaram. Check cadastrado na matriz,
sem resultado selado. Faltam ensaios de interrupção e falta de espaço.

### Requirement trace

- R1 [satisfied] test:TestStorageCleanupSafety test:TestStorageCleanupBatchPlansEveryProvider
- R2 [satisfied] test:TestStorageCleanupReplacement test:TestStorageCleanupSharedDocument test:TestStorageCleanupBatchStopsAtTheFirstUnconfirmedItem test:TestStorageCleanupRemovalKeepsWhatItCannotProve test:TestStorageCleanupGapReachesItsScopes
- R3 [satisfied] test:TestStorageCleanupConfined test:TestStorageCleanupAfterEffects test:TestStorageCleanupBatchStopsAtTheFirstUnconfirmedItem test:TestStorageCleanupRemovalAfterTheClaim test:TestStorageCleanupTerminalCheckpoint
- R4 [satisfied] test:TestStorageCleanupListingsCreateNothing
- R5 [satisfied] test:TestStorageCleanupSafety test:TestStorageCleanupAfterEffects test:TestStorageCleanupTerminalCheckpoint test:TestStorageCleanupBatchStopsAtTheFirstUnconfirmedItem test:TestStorageCleanupDiagnosticConflict test:TestStorageResidueReplayAfterRevisionChange


### Strategy
Testar diretório ausente, simulação repetida, arquivo trocado, processo vivo, falta de espaço, digest vencido e crash após cada efeito. Repetir cada aplicação e provar que uma segunda execução não duplica remoções.

### Deterministic checks
Execute `pose lint-spec pose-storage-cleanup-plans --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
`pose storage cleanup` planeja todos os candidatos de uma vez e aplica em lote arquivamentos e remoções verificadas, com estado por item.

### Residual risk
A limpeza real de um projeto com referências federadas só foi ensaiada em fixtures. Falta executá-la onde os projetos referenciados estejam acessíveis.
