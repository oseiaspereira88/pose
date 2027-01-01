---
slug: pose-storage-housekeeping
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-cleanup-plans, pose-storage-scale-benchmarks
priority: 16
components: pose-mcp
task_type: feature
delivers: capability:storage-housekeeping
surface: standard
---

# Spec: Manutenção automática limitada e observável

## 1. Intent

### Goal
Executar manutenção de baixo risco nos pontos em que o motor conhece o fim do trabalho, sem exigir um serviço residente.

### Business value
Uma instalação de longa duração não deve depender de lembretes manuais para limitar caches e temporários.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não agendar expurgo de evidência, submeter mudanças ao Git, fazer rede implícita ou atrasar comandos de leitura.

## 2. Requirements

- R1: Usar o planejador comum apenas para temporários e caches locais comprovadamente descartáveis. Respeitar modos off, proven e retention do mecanismo existente e permitir execução manual independente.
- R2: Executar após fronteiras de término comprovadas. Impor tetos configuráveis de tempo, bytes, entradas e frequência. Retomar com cursor validado e impedir dois coletores simultâneos.
- R3: Isolar falhas da manutenção do resultado da tarefa. Reportar execução parcial, causa, custo, bytes efetivamente recuperados e próxima ação no doctor. Degradar para nenhuma escrita se a política não puder ser resolvida.
- R4: Conservar trilha operacional limitada por rotação sem ciclos de geração de relatórios. Permitir desligar imediatamente novas rodadas sem abandonar uma operação já iniciada.

## 3. Technical Plan

### Affected areas
Integrar os pontos de término já usados pelo cleanup de lotes e a gestão de cache. Sob pressão de espaço, respeitar os mesmos limites de segurança. Usar travas do produtor e controle de cadência por instância.

### Artifacts
- modified: pose-mcp/internal/pose/housekeeping_test.go
- created: .pose/execution/starts/pose-storage-housekeeping.json
- created: pose-mcp/internal/pose/storage_maintenance.go
- created: pose-mcp/internal/pose/storage_maintenance_test.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/storage_cleanup_batch.go
- modified: pose-mcp/internal/cli/storage_cleanup_batch_test.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/trailer_patch_digest_cache.go
- modified: pose-mcp/internal/pose/storage_cleanup.go
- modified: pose-mcp/internal/pose/storage_cleanup_batch.go
- modified: pose-mcp/internal/pose/storage_blocks_unix.go
- modified: pose-mcp/internal/pose/storage_blocks_other.go
- modified: docs-site/docs/cli.md
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: .pose/project/changelogs/unreleased/pose-storage-housekeeping.md

### Delivery targets
- capability:storage-housekeeping module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Medir custo e fixar orçamentos de varredura.
- [x] Conectar fronteiras de término e rotação.
- [x] Exercitar modo desligado e falhas recuperáveis.

## 5. Decisions

Automação restrita aos itens de menor risco. A manutenção de dados compartilhados continua uma operação governada.

### Decision D1
- Basis: R2, R4
- Uma leitura bloqueada não pode ser cancelada, então a varredura roda à parte e é abandonada no prazo. Ela só lê, e nada do que fizer depois tem efeito. Uma remoção iniciada sempre vai até o fim.

### Decision D2
- Basis: R1
- Só os dois caches que o leitor seguinte recalcula entram no plano, por seleção própria. Apagá-los em todo lote custaria o recálculo. Sobras do TMPDIR aparecem no plano, e quem as remove é o coletor que já confere dono e trava.

## 6. Validation

### Execution log

- self-review: at=2027-01-01T14:22:57Z session=same passes=1 findings=2 fixed=2 stop=clean

2027-01-01 · R1 a R3. Medição do custo: uma rodada sobre 2.000 diretórios levou 2 ms e parou em 22, porque o teto de 128 somava os arquivos de todas as árvores. Com isso um runtime de revisão com mais de 128 arquivos nunca era recolhido. `POSE_MAINTENANCE_TREE_ENTRIES` separa esse teto, com padrão de 32.768. A varredura bloqueada não segura mais o comando além do prazo, e a espera pela trava de outro coletor também respeita o prazo. O doctor informa os bytes liberados em disco, sem contar arquivo que outro nome ainda mantém. A revisão própria também fez a prévia relatar remoção interrompida no cache.

2026-12-28 · Continuidade 13. Uma travessia por árvore na inspeção manual mede idade e tamanho e mantém a árvore quando a leitura fica incompleta. Reconferência sob trava preservada. Leftover, Housekeeping, Maintenance e AutoCleanup passaram. Outros caches e E/S bloqueante continuam pendentes. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. A reconferência após mover respeita o prazo e o censo admitido. A consulta de delegações ocorre apenas quando há candidato de revisão. Evidências em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. R1–3. A manutenção automática compacta apenas as reservas vencidas da fila, sob trava e com gravação condicional. TestMaintenanceQueueCache confere preservação das reservas vivas. TestMaintenanceFreeSpace confere sinal e indisponibilidade. O doctor separa a variação observada de espaço no volume dos bytes lógicos. Outros escritores e descritores abertos impedem atribuição exata. A rodada reconfere o prazo depois da intenção e antes de iniciar a remoção.

2026-12-28 — knowledge:pose-continuation-08. R2. POSE_MAINTENANCE_LISTING_ENTRIES aceita de 1 a 100.000 nomes por listagem superior, com padrão de 32.768. Lotes de até 64 incluem nomes alheios ao POSE. Uma leitura adicional distingue o limite exato de uma lista truncada. Se o diretório exceder o teto, a rodada automática preserva o cursor e não coleta. O operador pode ajustar o teto ou fazer o censo manual. TestMaintenanceListingCeiling cobre ordenação, limite, prazo e censo manual. O prazo não interrompe uma chamada de E/S já bloqueada.

2026-12-28 — R2. TestMaintenanceNestedBudget reproduziu admissão de árvore com dois arquivos sob limite de uma entrada. TestMaintenanceInvalidCursor reproduziu a aceitação de cursor malformado. A rodada automática usa o limite de entradas também como teto separado para a soma dos descendentes inspecionados. Lê diretórios internos em lotes de até 64, até 64 níveis, verifica prazo entre leituras e conserva a árvore incompleta. Uma passagem calcula tamanho lógico e mudança mais recente. Preservadas execução manual e revalidação na remoção. O diretório superior, as travas e uma chamada de IO em andamento ainda podem exceder o prazo.

2026-12-27 — A coleta após lote conserva os critérios de ScanLeftoversFor,
as intenções antes do efeito e o journal. A execução manual permanece separada.
POSE_MAINTENANCE_MS, POSE_MAINTENANCE_ENTRIES e POSE_MAINTENANCE_BYTES limitam
a admissão de itens (2000 ms, 128 candidatos e 1 GiB lógico por padrão).
POSE_MAINTENANCE_INTERVAL_SECONDS opcional espaça rodadas, sem espera no comando.
A trava é por instância. O cursor só reorganiza a varredura, sem autorizar exclusão.
Um diagnóstico substitui o anterior. O tempo é cooperativo entre itens.
Não há garantia de teto durante leitura de diretório, travas e remoção em curso.

### Requirement trace

- R1 [satisfied] test:TestAutoCollectFollowsTheSetting test:TestMaintenanceCachesJoinTheCleanupPlan
- R2 [satisfied] test:TestMaintenanceLimits test:TestMaintenanceNestedBudget test:TestMaintenanceCollectsALargeTree test:TestMaintenanceInvalidCursor test:TestMaintenanceListingCeiling test:TestMaintenanceRecheck test:TestMaintenanceBlockedScan
- R3 [satisfied] test:TestMaintenancePolicyRefusal test:TestMaintenanceReleasedBytes test:TestMaintenanceFreeSpace
- R4 [satisfied] test:TestMaintenanceLimits test:TestAPendingAsideWaitsForItsOwnRemoval


### Strategy
Rodar dois lotes concorrentes, modo off, relógio deslocado, falha após retomada e leitor lento. Verificar tempo máximo, parada, veredito original e crescimento limitado do log.

### Deterministic checks
Execute `pose lint-spec pose-storage-housekeeping --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

## 7. Final Report

### Delivered scope
A manutenção automática recolhe as sobras do próprio motor dentro de tetos de tempo, arquivos, bytes e frequência, sem alterar o resultado do lote. A prévia de limpeza mostra também caches e sobras do TMPDIR.

### Residual risk
No Windows o sistema não informa os blocos por esta via, e o doctor omite os bytes liberados em disco. Uma remoção já iniciada pode passar do prazo.
