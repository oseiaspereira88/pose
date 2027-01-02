---
slug: pose-storage-operational-residue
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-review-private-placement, pose-reclaims-its-own-leftovers
priority: 7
components: pose-mcp
task_type: feature
delivers: capability:storage-operational-residue
surface: standard
---

# Spec: Resíduos de execução e privacidade local

## 1. Intent

### Goal
Identificar checkpoints terminais e resíduos privados elegíveis e impedir que novos fechamentos deixem lixo.

### Business value
Dois checkpoints continuam presentes depois do fechamento. A máquina também preserva logs e sessões cuja propriedade precisa ser demonstrada.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não remover uma sessão retomável, roubar locks pela idade, purgar tentativas ou incluir material privado em relatório compartilhado.

## 2. Requirements

- R1: Distinguir checkpoint em uso, retomável, inválido e terminal. Revalidar o fechamento sem depender da existência do checkpoint e verificar referências e proprietário sob trava.
- R2: Ao concluir, remover somente o checkpoint da própria operação verificada. Falha de limpeza mantém o veredito e apresenta uma ação de recuperação idempotente.
- R3: Aplicar limites de rotação de logs por bytes e término, protegendo processos vivos, sessões compartilhadas, continuações pendentes e itens de propriedade incerta. Reportar apenas totais de classes privadas.
- R4: Oferecer candidatos históricos ao planejador comum. Tratar os dois casos de outubro como fixtures sanitizadas sem modificar os registros reais.

## 3. Technical Plan

### Affected areas
Unificar sinais do closeout, do supervisor e do coletor de temporários com a decisão de posicionamento privado. Separar a remoção que pertence ao próprio produtor da triagem retrospectiva.

### Artifacts
- modified: docs-site/docs/cli.md
- modified: pose-mcp/internal/pose/storage_references.go
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/closeout_unstable_inputs_test.go
- modified: pose-mcp/internal/cli/storage_cleanup.go
- modified: pose-mcp/internal/cli/storage_cleanup_test.go
- modified: pose-mcp/internal/pose/housekeeping.go
- modified: pose-mcp/internal/pose/housekeeping_round36_linux_test.go
- modified: pose-mcp/internal/pose/housekeeping_round38_test.go
- modified: pose-mcp/internal/pose/storage_maintenance.go
- modified: pose-mcp/internal/pose/storage_maintenance_test.go
- modified: pose-mcp/internal/pose/activity.go
- modified: pose-mcp/internal/pose/activity_test.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/storage_test.go
- modified: pose-mcp/internal/pose/storage_cleanup.go
- modified: pose-mcp/internal/cli/help_catalog.go
- created: pose-mcp/internal/pose/residue_owner_unix.go
- created: pose-mcp/internal/pose/residue_owner_windows.go
- created: pose-mcp/internal/pose/residue_owner_other.go
- created: .pose/execution/starts/pose-storage-operational-residue.json
- created: pose-mcp/internal/pose/storage_residue.go
- created: pose-mcp/internal/pose/storage_residue_test.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/delegate.go
- created: pose-mcp/internal/cli/supervisor_log.go
- created: pose-mcp/internal/cli/supervisor_log_test.go

### Delivery targets
- capability:storage-operational-residue module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Criar fixtures dos checkpoints e das sessões.
- [x] Integrar finalização e detecção de sobras.
- [x] Verificar que um crash não altera a conclusão.

## 5. Decisions

Somente o proprietário conhecido pode liberar um recurso. Inatividade aparente não comprova término.

## 6. Validation

### Strategy
Simular falha após o close, PID reutilizado, máquina remota, execução concorrente, sessão compartilhada e arquivo trocado por link. Comparar closeout-check e artifact-check antes e depois e confirmar a preservação do follow-up.

### Deterministic checks
Execute `pose lint-spec pose-storage-operational-residue --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageResidueCheckpoint
- R2 [deferred-integration: falta execução nativa Windows da recuperação e da sincronização de diretórios] test:TestStorageResidueCheckpoint test:TestStorageResidueRecovery test:TestStorageResiduePublishFailure test:TestStorageResidueProcessInterruption test:TestStorageResidueQuarantineProcessInterruption test:TestStorageResidueConcurrentRecovery test:TestStorageResidueIdenticalReplacement test:TestStorageResidueUnstableStopPreservesSharedRecord test:TestStorageResidueReplayAfterRevisionChange
- R3 [deferred-integration: falta execução nativa Windows e macOS] test:TestDetachedRunHandsBackOnce test:TestADetachedRunThatCannotHandBackDoesNotRun test:TestADetachedRunReadsTheCallersFiles test:TestSupervisorLogRotation test:TestSupervisorLogReplacedWhileBuffered test:TestSupervisorLogSharedFile test:TestSupervisorLogNoUnsafeFallback test:TestSupervisorLogExactLimit test:TestValidationScratchRotation test:TestValidationScratchReplacedDuringRotation test:TestValidationScratchPrivateUntilFinish test:TestActivityRotationCountsSeparator test:TestActivityRotationProtectsPriorGeneration test:TestStorageCleanupDiagnosticConflict test:TestMaintenanceDiagnosticShared test:TestStorageResidueSessionOwner test:TestStorageResiduePendingContinuation test:TestAContinuedRoundKeepsThePredecessorsRuntime test:TestStorageInventoryCensus test:TestStorageReadOnlyCLI test:TestReviewPrivatePlacement
- R4 [satisfied] test:TestStorageResidueCleanupPreview test:TestStorageCleanupTerminalCheckpoint test:TestStorageResidueOctoberEquivalence test:TestStorageResiduePlannedRecovery test:TestStorageResidueRestore

### Execution log

2027-01-01 · R3. Os três testes de despacho destacado passaram em Linux com a cadeia de diretórios pertencente ao usuário, inclusive TestADetachedRunReadsTheCallersFiles, que a qualificação da 11.07 não pôde rodar. Restam Windows e macOS.

2026-12-31 · Qualificação da 11.07. O check da matriz passou em 59 testes. Passaram as seleções de 90 testes com e sem -race, de 64 testes de manutenção, atividade e arquitetura e duas rodadas adicionais com -race nas fixtures de outubro. Há sobreposição entre as seleções. Passaram go vet ./..., build Linux, lint estrito com --ready-check e compilação dos testes de pose e cli para windows/amd64 e darwin/amd64. TestDetachedRunHandsBackOnce e TestADetachedRunThatCannotHandBackDoesNotRun passaram. TestADetachedRunReadsTheCallersFiles recusou o ancestral / pertencente a outro usuário. O teste nativo requer diretórios confiáveis.

2026-12-31 · Continuidade 15 sobre 373192af1. R1 e R2. A troca por arquivo de bytes idênticos durante a verificação reproduziu uma remoção indevida. O produtor mantém o descritor original aberto e confere a identidade novamente antes da remoção sob trava. Um segundo processo encontrou a trava ocupada. Após liberação, duas chamadas com o mesmo plano concluíram sem repetir o efeito. Uma parada por instabilidade preserva o registro compartilhado. A CLI orienta a prévia de recuperação quando o checkpoint já é terminal.

2026-12-31 · R3. Reproduzidos truncamento prematuro, escrita direta em log compartilhado, diagnóstico publicado após perder privacidade, substituição de geração compartilhada, excesso de um byte ao separar linha parcial e conclusão atrasada sobre diagnóstico de outro produtor. A fixture de identidade reteve sessões de máquina desconhecida ou divergente. Uma continuação pendente em runtime de 120 horas era coletada após 72 horas. Agora a varredura e a remoção sob trava conferem a pendência. O check storage-operational-residue-integration registra a seleção de regressão na matriz.

2026-12-31 · R4. Em repositórios temporários para 12 e 23 de outubro, a prévia identificou candidatos distintos. Antes e após a quarentena, closeout-check confirmou o término e artifact-check estrito verificou o mesmo conjunto de mudanças. Digest do escopo, digest do diff e bytes da spec com o follow-up permaneceram iguais. A autorização para expurgar dados reais não integra R4. Nenhum checkpoint histórico real foi movido.

2026-12-28 · Continuidade 13. O diário de atividades rejeita vínculos físicos adicionais detectáveis antes da rotação e no descritor aberto. Reconferência de identidade antes do append. Testes Activity e LogRotat passaram, incluindo tamanhos normal, de rotação e excessivo. Cobertura nativa Windows pendente. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. Reproduzida a escrita no descritor deslocado em dois produtores após rename. O supervisor e a validação conferem nome, privacidade e identidade antes da escrita. O checkpoint terminal permanece recuperável com falha antes da publicação ou perda da confirmação. Evidências em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. TestStorageResidueRestore simula interrupção após persistência no destino, antes da retirada do recibo. Uma nova prévia finish-restore exige os mesmos bytes e referências. A aplicação mantém arquivo e data de modificação, recusa conteúdo divergente e libera a vaga.

2026-12-28 — knowledge:pose-continuation-09. R2–4. A recuperação aceita nova autorização após virada UTC apenas para o mesmo objeto e entradas. A publicação de validação divide saídas extensas em segmentos privados de 1 MiB. TestValidationScratchRotation confirma recomposição integral em falha, término com sucesso e recusa de vínculo compartilhado. Não há expurgo de diagnósticos antigos.

2026-12-28 — knowledge:pose-continuation-08. R2 e R4. A recuperação de um checkpoint terminal selecionado exige o digest do plano e a trava de governança. TestStorageResiduePlannedRecovery cobre falha de remoção, repetição após sucesso, vínculo físico e substituição. TestStorageCleanupTerminalCheckpoint exercita a CLI. Nenhum registro histórico real foi movido.

2026-12-28 — R4. A prévia do planejador comum antes recusava ambos os checkpoints de outubro. A seleção explícita reconhece a identidade terminal pela mesma função da observação sob trava, sem criar uma trava na simulação. O plano mantém o arquivo e contabiliza zero recuperação. Referências divergentes bloqueiam o candidato. Nenhuma remoção histórica habilitada.

2026-12-28 — R3. TestSupervisorLogSharedFile reproduziu a aceitação de um log com dois nomes. A rotação agora verifica os dois descritores na entrada, o prefixo antes da escrita e a cauda antes da publicação. Os dois testes de supervisor passaram no Linux. O pacote de testes da engine compilou para Windows amd64, sem execução nativa.

2026-12-28 — R2, knowledge:pose-continuation-07. TestStorageResidueRecovery reproduziu a classificação terminal e a remoção do nome de um checkpoint com dois vínculos. O produtor e a observação sob trava agora exigem titularidade e vínculo único antes e depois de planejar. O teste injeta recusa na remoção, preserva o registro compartilhado e repete a recuperação duas vezes após desfazer o vínculo adicional. Digest terminal idêntico no Linux. A leitura ordinária continua disponível.

2026-12-27 — 14 testes de checkpoint passaram com e sem detector de corridas. Build e vet da engine e CLI passaram. O produtor confere escopo, registro, referências e verificação terminal sob trava. Sem remoção retrospectiva.

2026-12-27 — 46dddad8b limita a saída do supervisor a 1 MiB por invocação. O prefixo permanece disponível e a cauda circular é gravada ao término. Exige ambos os descritores vinculados ao mesmo log novo privado, sem tocar registros antigos. Seis testes com e sem race em diretório privado. As duas fixtures sintéticas de outubro oferecem identidade de candidato ao planejador somente após confirmação terminal, sem autorizar remoção.

## 7. Final Report

### Delivered scope
A observação, a recuperação, a quarentena e a restauração de checkpoints compartilham a verificação de término. O registro privado permanece local. O inventário mostra apenas totais por classe.

| Produtor | Limite e término |
|---|---|
| Supervisor destacado | 1 MiB por invocação. Preserva o prefixo e publica a cauda no término sob identidade exclusiva. |
| Validação de publicação | Segmentos privados de 1 MiB. Mantém a saída completa em falha e remove os segmentos próprios no sucesso. |
| Atividade local | Rotação sob trava a 4 MiB incluindo a quebra de linha de recuperação. Protege a geração anterior compartilhada e preserva material excedente para inspeção. |
| Limpeza e manutenção | Um diagnóstico de até 4 KiB por produtor. Escrita condicional, com verificação de propriedade e recusa de vínculos compartilhados. |

O histórico de uso mensal, os vereditos, as trilhas de auditoria, as transcrições e os recibos possuem contratos próprios de leitura e preservação. Não são descartados como logs de diagnóstico. O nome legado pose-validate.log permanece protegido. A operação local não autoriza expurgo retrospectivo. As garantias de concorrência exigem cooperação com as travas. A qualificação nativa e a revisão independente permanecem pendentes.
