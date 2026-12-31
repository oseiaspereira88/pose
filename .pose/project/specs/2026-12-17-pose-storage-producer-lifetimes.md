---
slug: pose-storage-producer-lifetimes
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-reference-closure, pose-knowledge-archive-records-its-moves
priority: 8
components: pose-mcp
task_type: feature
delivers: capability:storage-producer-lifetimes
surface: standard
---

# Spec: Produção, promoção e destino de resultados e investigações

## 1. Intent

### Goal
Evitar que saídas incidentais de testes, investigação e validação nasçam como arquivos permanentes.

### Business value
O censo identificou 260 resultados heterogêneos e dois findings com obrigações distintas. Mesmo um relatório antigo pode sustentar uma decisão.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não mover automaticamente resultados antigos nem retirar a proteção de history, releases ou journal.

## 2. Requirements

- R1: Classificar na criação saída efêmera, diagnóstico compartilhável e prova. Usar área local confinada para material transitório e explicitar tamanho, dono, conclusão e recuperação.
- R2: Antes de criar uma claim, selo ou referência externa, promover o objeto com verificação de digest e durabilidade. Uma falha impede publicar referências quebradas e preserva o original.
- R3: Oferecer ao encerrar investigação as disposições manter, consolidar com referência ao destino ou encaminhar à triagem. Proteger o findings original quando houver claim que exija os bytes.
- R4: Inventariar resultados legados por contrato e manter todos os indeterminados. Proteger results_path, arquivos auxiliares de reprodução e dados históricos de recorrência. Impedir a entrada de logs temporários em staging automático.

## 3. Technical Plan

### Affected areas
Conectar a produção de resultados ao escritor de evidência, ao journal e à manutenção de relatórios. Consolidar uma conclusão em spec, regra ou ADR com vínculo explícito antes de propor descarte.

O R4 separa três verificações. Primeiro, validar estrutura, versão e coerência dos relatórios com limites de leitura. Em seguida, conferir referências e proteger as entradas de reprodução e recorrência nos dois layouts. Por último, testar o staging real e comparar o inventário com os mesmos 260 arquivos. O relatório agregado não expõe nomes privados nem autoriza descarte.

O R3 mantém o planejamento somente leitura definido no manual. Conferir a identidade e o conteúdo dos dois documentos, admitir mudanças de caminho com vínculo verificável e oferecer a revalidação explícita de uma escolha. Usar o grafo para explicar a proteção por declaração, release, selo ou dependência. A ausência de vínculo não permite descartar os achados.

### Artifacts

- created: pose-mcp/internal/pose/storage_findings.go
- created: pose-mcp/internal/pose/storage_findings_test.go

- created: pose-mcp/internal/pose/storage_legacy_reports.go
- created: pose-mcp/internal/pose/storage_legacy_logs.go
- created: pose-mcp/internal/pose/storage_result_links.go
- created: pose-mcp/internal/pose/storage_legacy_inventory_test.go
- modified: pose-mcp/internal/cli/review_batch.go
- modified: pose-mcp/internal/cli/close_commit.go

- modified: pose-mcp/internal/pose/review_bundle_attest.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/pose/proof_install_other.go
- created: pose-mcp/internal/pose/proof_install_unix.go
- created: pose-mcp/internal/pose/proof_install_windows.go
- created: pose-mcp/internal/pose/proof_move_darwin.go
- created: pose-mcp/internal/pose/proof_move_linux.go
- created: pose-mcp/internal/pose/proof_move_other.go
- created: pose-mcp/internal/pose/proof_publication.go
- created: pose-mcp/internal/pose/proof_publication_test.go
- created: pose-mcp/internal/pose/proof_references.go
- created: pose-mcp/internal/pose/proof_references_test.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/pose/storage_reference_sources.go
- modified: pose-mcp/internal/pose/storage_references_test.go
- modified: pose-mcp/internal/pose/review_bundle_seal.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/release_recovery.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_output_alias_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: docs-site/docs/cli.md
- created: pose-mcp/internal/pose/storage_promotion.go
- created: pose-mcp/internal/pose/storage_promotion_test.go
- created: .pose/execution/starts/pose-storage-producer-lifetimes.json
- modified: pose-mcp/internal/cli/validate_results.go
- modified: pose-mcp/internal/pose/storage_inventory.go
- modified: pose-mcp/internal/cli/storage.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/storage_test.go
- modified: pose-mcp/internal/cli/publish.go
- modified: .pose/governance/validation-matrix.json
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/delegation_events.go
- modified: pose-mcp/internal/pose/delegation_task.go
- modified: pose-mcp/internal/pose/publish_held_dir.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/writer_publication.go
- created: pose-mcp/internal/pose/storage_legacy.go
- created: pose-mcp/internal/pose/storage_lifecycle_test.go
- modified: pose-mcp/internal/cli/assess.go
- modified: pose-mcp/internal/cli/capability_triggers.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/cli/docs_review.go
- modified: pose-mcp/internal/cli/doctor_commit_graph.go
- modified: pose-mcp/internal/cli/harness_evidence.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/output.go
- modified: pose-mcp/internal/cli/portfolio_projection.go
- modified: pose-mcp/internal/cli/recurrence_effect.go
- modified: pose-mcp/internal/cli/release_lifecycle.go
- modified: pose-mcp/internal/cli/report.go
- modified: pose-mcp/internal/cli/report_limitation.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/semantic_suggest.go
- modified: pose-mcp/internal/cli/validate_derive.go
- modified: pose-mcp/internal/pose/delegation_live.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/integration.go
- modified: pose-mcp/internal/pose/review_draft_check.go
- modified: pose-mcp/internal/pose/techdebt.go
- modified: pose-mcp/internal/validate/dispatch.go
- modified: pose-mcp/internal/validate/execute.go
- modified: pose-mcp/internal/validate/validate_test.go
- modified: scripts/test-engine-go.sh
- created: pose-mcp/internal/cli/result_scratch.go
- created: pose-mcp/internal/cli/storage_producers_test.go
- created: pose-mcp/internal/pose/storage_producers.go
- created: pose-mcp/internal/pose/storage_producers_test.go
- modified: pose-mcp/internal/pose/delegation_active.go
- modified: pose-mcp/internal/cli/testdata/direct-print-sites.json

### Delivery targets
- capability:storage-producer-lifetimes module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] Qualificar o planejamento e os vínculos dos originais de investigações (R3).

- [x] Especificar a transição de temporário para prova.
- [x] Integrar ao ciclo de vida os produtores de resultados controlados pelo POSE (R1).
- [x] Completar o inventário retroativo (R4).
- [x] Testar promoção concorrente, limpeza e rollback.

## 5. Decisions

Cada tentativa de publicação recebe um arquivo privado na área Git local. O produtor mede os segmentos ao fechá-los. Sucesso remove apenas os segmentos próprios. Falha mantém diagnóstico e interrupção não autoriza coleta. Exportações explícitas continuam diagnósticas. A prova recebe dono, tamanho e digest antes da escrita. A confirmação depende da sincronização e da leitura dos bytes publicados. Uma repetição imutável exige os mesmos bytes e nova barreira de durabilidade. Conflito preserva o vencedor. Ao substituir uma validação, manter a geração anterior até confirmar a nova. Nenhuma dessas transições promove o histórico retroativamente.

Promover antes da referência evita que uma política de cache decida a disponibilidade de uma prova.

R2. O produtor sincroniza a prova inteira em área privada. A criação imutável exige instalação exclusiva. Quando o nome já existe, só se confirma a repetição após conferir os bytes e refazer as barreiras de durabilidade. Uma atualização condicionada reconfere a geração anterior sob a coordenação do escritor. Se o volume recusar o hard link, o escritor guarda uma cópia exclusiva, sincronizada e verificada antes da troca. Uma falha recuperável restaura a versão anterior sem substituir o resultado de terceiros.

O registro da tentativa permite detectar uma interrupção. Ele não comprova conclusão. O escritor confere a identidade e o digest dos arquivos citados antes da instalação da referência e novamente depois da sincronização. A auditoria negativa sem assinatura pode registrar o nível `unproved`. Esse registro não concede aprovação nem recupera uma conclusão assinada. Uma interrupção pode deixar arquivos privados e uma geração completa sem confirmação. A recuperação exige conferir o conteúdo e repetir com as mesmas entradas. Não se apagam sobras por inferência.

## 6. Validation

### Strategy
Reproduzir um resultado citado apenas por release, outro por digest, uma investigação sem backlink, falha entre gravação e publicação e dois produtores com o mesmo nome. Ler a prova em clone sem cache.

### Deterministic checks
Execute `pose lint-spec pose-storage-producer-lifetimes --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Requirement trace

- R1 [satisfied] test:TestStorageProducerContracts test:TestStorageProducerConfinement test:TestStorageProducerLive test:TestLiveEventsNeverFollowALink test:TestReviewPrivatePlacementConcurrent test:TestStorageProducerWriters test:TestStorageProducerReport test:TestStorageProducerExports test:TestStorageProducerScratch test:TestStorageProducerInterruption test:TestStorageProducerRecords test:TestStorageProducerExternalListing test:TestStorageProducerLocalCache test:TestStorageProducerRecordDirectoryReplacement test:TestStorageAutomaticOutputs test:TestValidationScratchRotation test:TestValidationScratchIsolated test:TestValidateKeepsDiagnosticsOffCanonicalResult
- R2 [satisfied] test:TestStorageProofRecovery test:TestStorageConcurrentProof test:TestStorageProcessInterruption test:TestStorageValidationRollback test:TestStoragePromotion test:TestStoragePromotionIndependentClone test:TestStorageConclusionReplacement test:TestStorageProofNativeRecovery test:TestStorageProofLastCheck test:TestStorageProofRetrySync test:TestStorageProofPreview test:TestStorageProofReviewBarrier test:TestStorageProofValidationSeal test:TestStorageProofSealedClone test:TestStorageProofReleaseBarrier test:TestStorageProofSignedClaim test:TestStorageProofSignedReference test:TestStorageProofInputSync
- R3 [satisfied] test:TestStorageDisposition test:TestStorageDispositionRevalidation test:TestStorageFindingsPlans test:TestStorageFindingsPlansLayouts test:TestStorageFindingsPlansRecheck test:TestStorageFindingsPlansConfinement test:TestStorageFindingsPlansClaims test:TestStorageFindingsPlansSealedInputs test:TestStorageFindingsPlansArchiveClone
- R4 [satisfied] test:TestStorageLegacyInventoryContracts test:TestStorageLegacyMachineLogs test:TestStorageLegacyInventoryProtection test:TestStorageLegacyReleaseDependencies test:TestStorageLegacyReferenceRecheck test:TestStorageLegacySealedLinks test:TestStorageLegacyCanonicalLinks test:TestStorageLegacySharedValidation test:TestStorageAutomaticOutputsBatch test:TestStorageLegacyContracts test:TestStorageLegacyText test:TestStorageDependencies test:TestStorageProtectedOutputs test:TestStorageRelocatedResult test:TestStorageLegacyValidationContract test:TestStorageLegacyResultRecheck test:TestStorageReferencesReleaseClaims

## 7. Final Report

### Delivered scope
Separação de saídas da validação, promoção verificada, plano de disposição de investigações e inventário retroativo implementados. Permanecem abertas a revisão independente e a conclusão formal da spec.

### Execution log

2026-12-31 · Continuidade 17, R3 sobre 4f40c5db8. O censo de 914 escopos encontrou dois originais com 6.108 bytes. Uma spec concluída declara a investigação de redação da saída delegada. As menções nas exclusões de dois selos ficam fora dos dados consumidos. A investigação de uso contém uma resolução no próprio documento. A presença da spec correspondente na release v6.2.0 não substitui uma declaração do arquivo. O censo mantém as perdas globais já registradas em R4. A ausência de declaração nunca autoriza remover o original. Considere também knowledge:pose-continuation-13 para a continuidade da 11.08.

A prévia de `storage disposition` oferece manter, encaminhar à triagem ou consolidar. O parâmetro opcional `--expect-plan` verifica o digest da escolha, caminhos solicitados e resolvidos e bytes observados. O plano não grava uma decisão, não cria uma triagem e não move os achados. O conteúdo da consolidação exige avaliação humana. Um link de retorno é opcional. Uma referência antiga só pode seguir movimentos de arquivo com o mesmo digest, dentro das famílias aceitas. A proteção cobre declarações ativas e históricas, releases, entradas consumidas em selos e referências por caminho e digest em resultados.

Passaram os testes de integração, `go vet ./...` e o lint estrito da spec. As fixtures exercitam os dois layouts, instâncias sem adoção, clone independente, doze consultas concorrentes, alteração e substituição durante a leitura, aliases e o limite de 8 MiB por documento. Um plano sobre dois documentos de 64 KiB levou cerca de 0,50 ms no Linux do Cloud. A verificação de dependências reproduziu GO-2026-7051 em golang.org/x/net v0.60.0 na base e na candidata. O caminho indicado pelo scanner fica fora do R3.

2026-12-31 · R4 sobre a504bc859. A comparação de `pose storage status --json` com a rodada anterior cobre 260 arquivos e 15.909.197 bytes. A classificação passou de 131 para 240, sem regressão para indeterminado. Um arquivo é o destino declarado, 210 seguem contratos de produção e 29 têm referências por caminho ou digest. Há vínculo para 24 dos 25 scripts. Os 112 arquivos de histórico de recorrência são protegidos separadamente. Toda classificação é descritiva. Nenhum arquivo foi removido, migrado ou liberado para descarte.

Os 20 indeterminados somam 5.225.216 bytes. Quatro JSON incluem uma revisão acima de 1 MiB, outra com chaves ambíguas e duas com revisão abreviada. Doze logs incluem dois vazios, avisos avulsos de gravação ou fechamento, listas de bloqueios sem marcador final, relatos em prosa e uma varredura incompleta. Três Markdown contêm prosa ou linhas de matriz sem revisão. Um script consta nas exclusões de um selo, fora do payload coberto pelo digest. Uma exclusão não comprova uso na reprodução. Os motivos agregados ficam em `unresolved_results`, sem caminhos ou conteúdo. O limite é de 16 MiB para a coorte de resultados elegíveis. As fontes de referências têm limite próprio de 256 KiB por documento e 16 MiB ao todo, com nova leitura e comparação.

O censo com `POSE_STORAGE_REFERENCES_REAL=1` encontrou 129 vínculos históricos, 22 de release, 594 de selos e 125 dependências de resultados. Essas contagens por escopo e caminho podem se sobrepor. Filtrar digests sem resultado correspondente eliminou a perda por limite de arestas. O ensaio de mil arquivos em ciclo levou cerca de 6,7 ms por travessia no Linux do Cloud. Persistem perdas globais de referências externas, identidades, ciclos, follow-ups e produtores desconhecidos. O R4 preserva os originais sob essas condições. A dependência pose-storage-reference-closure continua em andamento. O teste de staging em Git confirma que um log incidental interrompe o lote antes de alterar o índice do operador.

2026-12-31 · R2. Passaram 268 casos em cada execução da seleção de integração nos pacotes pose, cli e delegation, com e sem `-race`. A seleção inclui a verificação da matriz para 11.08, os casos de troca no diretório aberto, publicação imutável, revisão, proveniência, vereditos e recuperação de release. Passaram o build de `./cmd/pose`, `go vet ./...`, a análise estática de `./internal/pose` para Windows e Darwin amd64 e o lint estrito da spec. Os 260 SHA-256 da área de resultados históricos conferem com a base da rodada.

2026-12-31 · R2 sobre d828d1f25. A publicação passou a bloquear troca da transcrição, dos eventos, do relatório de validação, do selo, da prova assinada e dos arquivos de release durante a escrita da referência. TestStorageProofSealedClone versionou somente o selo e a atestação sintéticos, clonou com `--no-local` e verificou os dois pelo leitor de evidências. O teste de preview não gravou no disco.

2026-12-31 · R2 em FAT32. Compilei o pacote `./internal/pose` com `CGO_ENABLED=0 go test -c` e executei o binário em QEMU com Linux 6.12.117 amd64. Para reproduzir em um volume de teste VFAT montado em `/fat` com `quiet,dmask=0077,fmask=0177`, execute `POSE_TEST_NO_LINK_ROOT=/fat ./pose.test -test.v -test.run '^TestStorageProofNativeRecovery$'`. O driver recusou `os.Link` com EPERM. Passaram 12 subtestes, incluindo cinco saídas de subprocesso sem executar a limpeza, duas disputas de nome e a restauração da versão anterior após falha. A medição cobre interrupção de processo. Não simula perda de alimentação nem qualifica outros sistemas operacionais.

2026-12-31 · R1, runner externo. A verificação de higiene detectou uma alocação temporária sem o helper da suíte. O runner agora prepara a lista em um subdiretório privado do mesmo filesystem e isola os traps em um subshell. A publicação não sobrescreve uma lista existente. Passaram a verificação de higiene, a leitura da lista em três repetições e a integração da 11.08 com detecção de corridas.

2026-12-31 · R1, qualificação complementar. A matriz apontou a redução de sete impressões diretas da CLI, a substituição de um link no destino dos eventos ao vivo e uma condição de corrida ao informar a indisponibilidade do diretório privado do supervisor. As cinco contagens de referência foram reduzidas. A criação exclusiva no diretório conferido preserva o alvo do link e recusa uma segunda escrita sobre fluxo regular. O supervisor conserva a recusa de acesso quando o subdiretório ainda não existe. Os três testes de concorrência, link e ciclo do fluxo passaram em 100 repetições com `-race`. A diferença de duas chamadas Git no teste de desempenho foi reproduzida com `GIT_ATTR_NOSYSTEM=1` e desapareceu no ambiente padrão, sem alterar a expectativa.

2026-12-31 · Continuidade 16, somente R1. O contrato da operação registra classe, produtor, tamanho em bytes, conclusão e recuperação em memória. Em JSONL, o tamanho cobre uma linha com LF. A confirmação descreve a gravação, independentemente do veredito. Falha de escrita ou fechamento exige inspeção antes de repetir um acréscimo. Interrupção não concede autoridade de coleta. Sem arquivos auxiliares de metadados, migração, mudança de schema ou adesão obrigatória.

| Entrada do produtor | Saídas e responsabilidade |
| --- | --- |
| Validate pela CLI, closeout e automação de segurança | Prova em results_path. Diagnósticos em plano, JUnit, SARIF e JSON avulso. Cache privado sem logs. O runner externo recebe um destino exclusivo por verificação. Se a lista for inconclusiva, executar o teste. |
| Publish, check, doctor e demais gates | Segmentos locais, sondas, trace e preparação de perfil são efêmeros. Falha na validação deixa diagnóstico privado. Perfil concluído e JSON explícito são diagnósticos. |
| Report, stats, projeção de portfólio e backfill de release | Diagnósticos regeneráveis. O histórico do relatório é prova. Somente o histórico entra no staging explícito do relatório. |
| Assess pela CLI, hooks e serviços de descoberta, integração e dívida técnica usados pelo MCP | JSON e Markdown gerados são diagnósticos. Preservar a avaliação editada, snapshots, feedback, intervenções, eventos de documentação e evidências de reconciliação como prova. |
| Delegação, revisão e release | Contexto de rascunho e eventos ao vivo são efêmeros. O supervisor mantém um diagnóstico local, cuja devolução de controle não prova conclusão. Tarefas produzem diagnósticos. Transcrição final, eventos finais, registros, smoke, adjudicação, tentativas, selos, conclusões e recuperação de release mantêm seus escritores de prova. |

A verificação de arquitetura procura escritas diretas nas famílias de resultados do módulo, inclusive em novos comandos. A qualificação cobre as interfaces de saída que o POSE fornece ao runner e aos workflows. O POSE não intercepta gravações arbitrárias de programas externos. Achados redigidos pelo operador permanecem sob sua guarda. Os demais requisitos conservam seus estados.

Qualificação de R1 em Linux. A seleção ampliada passou em 508 testes de topo. A jornada opcional de atualização por download de release ficou desativada. Outros 50 testes passaram com `-race`. TestStorageProducerInterruption passou separadamente com e sem `-race`. O subprocesso terminou sem finalizar e uma execução posterior preservou o tamanho e a privacidade dos dois segmentos. Build, vet, lint estrito e os 260 hashes históricos conferidos. A matriz obrigatória inclui `^TestStorageProducer`.

2026-12-31 · A regressão TestEveryEngineDirectoryUnderPoseIsClassified sinalizou uma grafia física no leitor de resultados. O teste TestPosePathLiteralsOnlyShrink também detectou os prefixos físicos. O leitor usa instancePrefix e LayoutV1Name. A matriz cobre ambas as regressões. A seleção ampliada de 33 casos passou com e sem race. Testes de estado privado e escalonamento MCP recusaram o proprietário de / na sandbox e passaram nas mesmas fixtures Linux fora dela. A qualificação não altera as regras de confiança.

2026-12-31 · Continuidade 16 sobre 96b9055e6. R1–R4. A promoção cobre também vereditos delegados, tarefas, eventos e transcrições. A repetição imutável após falha de sincronização aceitava bytes iguais sem nova barreira. A validação perdia a geração anterior antes de confirmar o diretório. Os testes injetam essas falhas e interrompem subprocessos antes das duas sincronizações. O fechamento deixa de admitir todo o diretório de resultados. A consolidação também aceita spec, regra e ADR com preservação incondicional. O inventário confere documentos e vínculos em duas leituras sem autorizar remoção. O check storage-producer-lifetimes-integration inclui os testes de revalidação em clone independente, equivalência de outubro e staging.

2026-12-31 · Inventário comparativo. Em 96b9055e6 e b5ed8b99a, `pose storage status --json` contou os mesmos 260 resultados. A conferência SHA-256 individual não encontrou alteração. Permanecem o results_path, 37 validações e quatro consultas de revisão. Dos 218 indeterminados iniciais, 62 ganharam contrato descritivo (20 séries de vínculos de matriz, 13 envelopes de revisão, dez relatórios de mutação, cinco verificações de fechamento, quatro resumos de superfície, quatro resumos Go, dois planos terminais com digest histórico, dois relatórios de cobertura de design e dois resumos de recorrência). Outros 27 têm referência explícita em JSON (18 por caminho, nove por digest, abrangendo 15 scripts e 12 logs). O inventário dá precedência ao contrato quando há mais de um vínculo e não executa scripts.

Restam 129 protegidos (8.991.294 bytes). Dos 67 JSON, um excede 1 MiB e os demais não apresentam contrato compatível ou completo. Os 46 logs são saídas heterogêneas, parciais ou vazias sem vínculo exato. Dez scripts não têm referência estruturada reconhecida. Três Markdown não formam séries completas com revisão. Dois TXT são listas sem declaração de escopo e o JSONL não demonstra conclusão do fluxo. A ausência de vínculo não libera nenhum deles. Referências por release e journal seguem os leitores existentes. A inspeção não altera a custódia de claims nem substitui a verificação histórica.

Mapa de produção. Validate publica o resultado canônico como prova e exporta plano, SARIF, JUnit e JSON avulso como diagnósticos. Publish mantém os segmentos locais privados. A delegação de tarefa preserva diagnósticos privados sem autoridade de revisão. Na revisão, eventos, transcrição e registro precedem a confirmação, com modo 0600. Vereditos de smoke e adjudicação, ledger, selo, conclusão e publicações de release verificam os bytes. Permanece aberta a qualificação de produtores indiretos, ferramentas externas, ambientes sem hard link e a revisão independente.

2026-12-28 · Continuidade 13. R4. Quatro resultados (77.148 bytes) satisfazem o contrato de consulta de revisão e permanecem protegidos. TestStorageLegacyReviewCheck recusa duplicidade, ausência de tipo, campo extra e divergência de vínculo. O inventário mantém 218 resultados e auxiliares inconclusivos e não concede validade probatória. Evidências e limites em knowledge:pose-continuation-13.

2026-12-28 · Continuidade 12. O inventário reconhece relatórios JSON de validação pelo contrato e confere bytes em segunda leitura. Um relatório acima de 1 MiB permanece indeterminado. Se o conjunto elegível ultrapassar 16 MiB, nenhuma classificação parcial é publicada. A conclusão de review verifica a publicação antes de aceitar a reserva ou o registro. Evidências em knowledge:pose-continuation-12.

2026-12-28 — knowledge:pose-continuation-09. R4. TestStorageReferencesReleaseClaims cruza declarações estruturadas com caminhos de resultados presentes e specs de manifestos. Conta uma vez por caminho e spec nas duas grafias de layout. Preserva ambos os lados de renomeação quando presentes. Não infere identidade de conteúdo passado ou liberação de auxiliares por ausência de vínculo.

2026-12-28 — knowledge:pose-continuation-09. R1–2. O selo, o ledger de tentativas e as publicações de release agora vinculam tamanho e digest antes da publicação autoritativa e releem o resultado antes de confirmar o efeito. TestStorageProofReplacement substitui bytes pelo mesmo tamanho e exige erro de durabilidade. TestReleaseRecovery e TestStorageProofReplacement passaram. Sem alteração de registros históricos.

2026-12-28 — R4. TestStorageRelocatedResult reproduziu dois itens sem vínculo após a realocação do resultado. A resolução gravável do journal agora identifica o destino mesmo após atualizar os bytes e é repetida depois do censo. O caminho original recupera precedência quando reaparece. Testes localizados de inventário passaram. Mantida a proteção dos auxiliares.

2026-12-28 — R2. TestStoragePromotionIndependentClone publicou bytes sintéticos, versionou a política e o resultado em fixture, clonou com --no-local e conferiu caminho, identidades distintas, tamanho e digest. Não qualifica outros selos nem um veredito de produção.

2026-12-28 — R1, knowledge:pose-continuation-07. TestValidateKeepsDiagnosticsOffCanonicalResult reproduziu a substituição do resultado canônico por --emit-plan com código zero. Plano, SARIF e JUnit usam a classificação de diagnóstico. A CLI recusa sobreposição por caminho normalizado ou identidade existente e consulta novamente a política antes de exportar. Cinco combinações passaram, incluindo vínculo físico por outro nome. A checagem não torna atômica uma escrita concorrente por processo externo.

2026-12-27 — bd0874ccd e 698a8c5c9. 20 testes normais e com race, paridade do manual embarcado, vet e build passaram. Plano de disposição somente leitura. O inventário preserva resultados de vínculo incerto sem deduzir autoridade do nome. Falta qualificar o conjunto de produtores, originais relocados e leitura em clone frio.
