---
slug: pose-instance-layout-migrator
status: done
created_at: 2026-12-02
completed_at: 2026-12-13
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 16
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:instance-layout-migrator
---

# Spec: Migrador do layout da instância

## 1. Intent

### Goal

Um migrador aplica o mapa da ADR de layout com plano versionado, prévia, aplicação, retomada após interrupção e uso pelo `pose update`.

### Business value

Sem migrador, o novo layout só vale para instalações novas, e as instâncias existentes (pose-dist, Harne8) continuam pagando o custo do layout atual.

### Constraints

Reaproveita os contratos de publicação, coordenação de escritores e journal do POSE e o inventário do `pose migrate v7 --dry-run`. Mover não reescreve bytes de registros selados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose migrate layout --dry-run` lista cada movimento com origem, destino, digest e conflitos; `--apply` exige o digest da prévia e recusa insumos que mudaram.
- R2: Uma interrupção deixa um estado retomável e idempotente; a nova versão de layout só é publicada depois de verificado o estado migrado.
- R3: O `pose update` invoca o migrador quando o plano é inequívoco e para com instruções quando não é.
- R4: A verificação histórica de evidências anteriores à migração continua verde, provado em cópias do pose-dist e do Harne8.

## 3. Technical Plan

### Artifacts
- created: .pose/reports/2026-12-04-layout-migration-rehearsal.md
- created: .pose/reports/2026-12-04-layout-migration-rehearsal.sh
- modified: pose-mcp/internal/pose/delivery_validation_run.go
- modified: .pose/adr/2026-12-02-instance-layout-by-purpose.md
- created: pose-mcp/internal/pose/layout_migration.go
- created: pose-mcp/internal/pose/layout_migration_test.go
- modified: POSE.md
- modified: docs-site/docs/cli.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: pose-mcp/internal/cli/migrate_dryrun.go
- created: pose-mcp/internal/cli/migrate_layout_args_test.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/relocation_journal_test.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/update_layout.go
- created: pose-mcp/internal/cli/update_layout_test.go
- modified: pose-mcp/internal/cli/maintenance.go
- created: pose-mcp/internal/pose/layout_fingerprint_place_test.go
- created: pose-mcp/internal/pose/layout_migration_project_read_test.go
- modified: pose-mcp/internal/pose/index_inputs.go
- modified: pose-mcp/internal/pose/spec_facts.go
- modified: pose-mcp/internal/cli/surface_check.go
- created: pose-mcp/internal/pose/delivery_validation_report_identity_test.go
- created: pose-mcp/internal/pose/layout_migration_preview_binds_test.go
- created: pose-mcp/internal/pose/layout_migration_bounds_test.go
- created: pose-mcp/internal/cli/migrate_dryrun_round30_test.go

### Delivery targets
- capability:instance-layout-migrator module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/migrate_dryrun.go

### Accepted limits
- L1: O ensaio do Harne8 compara achados iguais antes e depois, mas não verdes: o clone não tem as raízes e o submódulo que o wrapper `scripts/pose-cli-local.sh` fornece. Aceito porque a migração não muda nenhum desses achados, e a migração real do Harne8 pelo wrapper é a R6 da spec `pose-instance-layout-switch` (revisão em lote, rodada 3, F5).
- L2: A verificação histórica não é inteiramente verde antes da migração: no ensaio de 2026-12-08, 444 de 530 specs `done` verificam no pose-dist e 44 de 58 no Harne8, os mesmos números antes e depois. A R4 é provada como ausência de regressão: nenhuma spec que verificava antes deixa de verificar depois, e as que falham já falhavam com evidência anterior ao motor atual. Aceito porque a migração não muda esse resultado e a aplicação segue recusada; a verificação verde completa das duas cópias, com index e check do Harne8, é o follow-up MigrationHistoricalEvidence, precondição de ligar a migração em `pose-instance-layout-switch` (revisão em lote, rodada 28, N11HistoricalGateBasis).

## 5. Decisions
- D1: Cada movimento é um rename de pasta ou arquivo de `.pose/`; o journal ganha entradas de diretório, cujos registros se verificam pelos próprios digests, e o journal se move primeiro, para todo movimento seguinte ser gravado no seu destino.
- D2: O `--apply` recusa enquanto restarem leitores fora do resolvedor (a trava de literais de `pose-instance-path-resolver`): uma instância migrada antes disso quebraria esses leitores. A prévia funciona desde já.
- D3: Um item que o mapa não conhece é recusado, não movido; `review-private` fica assim até `pose-review-private-placement` decidir seu destino.
- D4: A integração com o `pose update` (R3) e a migração das cópias do pose-dist e do Harne8 (R4) esperam a trava chegar a zero.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar prévia, aplicação e retomada
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes da prévia, das recusas (leitores não prontos, plano diferente, item desconhecido) e da retomada após interrupção, com a resolução de um caminho selado pelo journal; a prévia no pose-dist.

### Requirement trace
- R1 [satisfied] test:TestLayoutMigrationPreviewAndRefusals test:TestLayoutMigrationVerifiesBeforePublishing
- R2 [satisfied] test:TestLayoutMigrationResumesAndResolvesSealedPaths test:TestLayoutMigrationVerifiesBeforePublishing
- R3 [satisfied] test:TestUpdateMigratesTheInstanceLayoutWhenThePlanIsUnambiguous
- R4 [satisfied] report:.pose/reports/2026-12-04-layout-migration-rehearsal.md

### Execution log
- 2026-12-12: rodada 29, N12History. Os limites aceitos passam a se chamar L1 e L2, no formato `- L<N>:` que o plano de revisão lê. Com os nomes `L-harne8` e `L-historical`, nenhum dos dois era selado, e a R4 era julgada como verificação inteiramente verde, sem o recorte de ausência de regressão do L2.
- 2026-12-05 (rodada 3, F5): o script de ensaio roda em qualquer máquina, com o binário e o diretório por argumento, o mapa de caminhos tirado do próprio plano e as saídas brutas guardadas; ensaio refeito: pose-dist 9b853e36, 56 movimentos, rc 0 antes e depois com os mesmos 77 avisos; Harne8 ad47ae80, 55 movimentos, os mesmos 120 achados antes e depois (L1).
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-982a81a5ada98887, conclusão recusada por limpeza não confirmada; achados lidos do rascunho): F1 e F2 — `transfers/` se divide em entradas, o lock do write guard nunca se move, e um `transfers/` só com o lock não gera movimento, então uma prévia sem o diretório aplica e uma retomada depois do movimento de uma transferência funciona; F3 — o registro do movimento do próprio journal não entra na impressão digital que o confere; F4 — as regras do `.gitignore` do projeto que citam um caminho movido passam a citar o destino, e as que citam um caminho que o motor grava na grafia do layout 2 ganham essa grafia, antes de o layout ser publicado (teste com os três casos); a checagem prévia não cria mais o destino do journal. F5 (ensaio reproduzível no Harne8) será refeito com a medição antes da rodada 4.
- 2026-12-04 (revisão em lote, run rrn-7230fff0c9471d81): o plano liga cada movimento à impressão digital da origem, conferida de novo antes da renomeação (F1); a aplicação roda sob a guarda de escrita governada (F2); checkpoint e `project.json` são publicados por renomeação atômica (F3); a retomada valida esquema, digest do plano, movimentos canônicos e conclusões em ordem (F4); links na origem, no destino e nos ancestrais são recusados (F5); o `project.json` é validado antes de mover qualquer coisa (F6); a resolução mantém o digest de arquivo através de movimentos de diretório e limita a cadeia (F7, F12); o ensaio real no pose-dist e no Harne8 dá os mesmos achados antes e depois (F8, relatório); a prévia do update avalia as mesmas condições e se declara incompleta, e uma migração interrompida é retomada pelo plano salvo (F9, F10); a referência explica a trava de prontidão (F11); todos os `results/` vão para `delivery/results`, decisão registrada na ADR (F13); as declarações de artefato são lidas no vocabulário do grafo (F14); erro de E/S é distinguido de ausência, e um movimento só é creditado com o tipo e a impressão digital esperados (F15). O ensaio achou e corrigiu dois defeitos: a trava da guarda alterava a impressão digital, e a ligação `validation-results` dependia do caminho dos resultados.
- 2026-12-02 (R3): o `pose update` aplica a migração quando o motor grava um layout mais novo que o da instância (trava de prontidão ligada), o plano não tem entradas desconhecidas nem conflitos e `.pose/` não tem mudanças não commitadas; antes de entregar o maquinário, para que os arquivos distribuídos caiam no lugar do novo layout. Fora disso, para com o comando que resolve; um `--dry-run` só relata o plano. O teste compila o binário atual e o de prontidão, instala no layout 1, prova a prévia, a recusa com `.pose/` suja, a migração e o `check --strict` depois.
- 2026-12-02 (prontidão): numa cópia migrada do pose-dist, `pose index`, `check --strict` (mesmos 77 avisos do layout 1), `specs`, `followups`, `review-plan`, `lint-spec`, `artifact-check`, `roadmap-check`, `settings`, `doctor` e `state` dão o mesmo resultado que no layout 1; `review bundle` e `surface-check` recusam pelos mesmos motivos nos dois layouts (evidência de validação não atribuída, adiamento de gates). Ajustes: o histórico de gerações fica em `index/generations/` (a alternativa da ADR, porque nenhum leitor fixado foi confirmado dispensável) e a aplicação remove os diretórios que o plano esvaziou (`indexes/`). A leitura de prontidão continua desligada até rodar revisão, fechamento e `validate` numa instância migrada.
- 2026-12-02: a prévia no pose-dist dá 48 movimentos e recusa `review-private` (decisão pendente); `cache` fica onde está. A suíte, rodada enquanto o migrador estava pela metade, pegou a trava de literais (o migrador soletra caminhos do layout 1 por definição e saiu da trava) e a classe de `.pose/migrations/`. A revisão e o fechamento aguardam o lote.
- 2026-12-02 (prontidão): migração de uma cópia do pose-dist com um binário de prontidão (`-ldflags -X ...layoutV2ReadinessOverride=ready`). Primeira tentativa: o mapa mandava `knowledge/` para dentro de si mesma; corrigido (a família `knowledge/` é a própria pasta). Depois: o índice falhava porque entrypoints e o `task-map.json` citam caminhos do layout 1; corrigido com `ResolveInstanceRef`. Depois: 3.327 erros no `check --strict`, quase todos declarações de artefato que não casavam com os caminhos rastreados; o grafo de entrega passou a trabalhar no vocabulário do layout 1 (`LayoutV1Path` nos caminhos rastreados e observados). Restam 1.368: evidência de validação não encontrada (495), revisões que parecem vencidas porque o sujeito inclui caminhos (492) e manifestos de release com caminhos antigos (~160).
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos F3 (high: antes de publicar o layout 2, cada movimento concluído é verificado de novo — destino, tipo, fingerprint e registro no diário), F15 (entrada legada que surgiu depois do plano impede a publicação), F13 (membros do project.json republicados byte a byte), F4 (diretório do checkpoint não pode ser link), F14 (store de preview não aplica), F12 (mensagem diz como retomar quando a fonte mudou no meio) e F2 (o preview em texto mostra o digest de cada entrada); F10 e F11 eram riscos aceitos e ficam nos follow-ups anteriores; o resto espera, com o motivo abaixo.
- 2026-12-08 (rodada 16, achados N1 e N2): a impressão digital de diretório agora liga o conteúdo de cada arquivo, não seu instante. Antes da publicação, o journal migrado, sem os registros que a própria migração escreveu, precisa ter a impressão digital aprovada no plano: os registros anteriores sobreviveram intactos. Cada movimento creditado precisa de um registro da migração, do tipo certo e, para um arquivo, com o digest do destino. Um registro que manda uma origem movida para outro lugar é recusado.
- 2026-12-08 (rodada 16, N3): o checkpoint `.pose/migrations/layout-2.json` passa a ser lido pelo handle confinado (`OpenInstanceDir` + `ReadRegularIn`): sem seguir link em nenhum componente, só arquivo regular, com limite de 8 MiB.
- 2026-12-08 (rodada 16, N8, N15, N17 e parte do N4): a reescrita do `.gitignore` é calculada antes do primeiro move (`planIgnoreRewrite`). Cada grafia de layout 2 entra logo abaixo da regra de origem, para que um override posterior continue valendo, e uma grafia já presente não é adicionada de novo. Uma regra-padrão sob `.pose/` que pode casar com um caminho movido é recusada. A declaração de layout 2 é validada antes de mover qualquer coisa, contra o limite e o parser do leitor (`layoutDeclarationCandidate`).
- 2026-12-08 (rodada 16, N11): quando a primeira entrada aprovada muda antes de qualquer move, o checkpoint escrito para aquele plano é removido, então o conselho "preview again" passa a funcionar e o digest do novo preview é aceito.
- 2026-12-08 (rodada 16, N13): o arquivo de staging do escritor do journal (`.relocation.*.tmp`) que sobra de uma escrita interrompida não entra no fingerprint e é removido sob o write guard antes dos moves, então não bloqueia mais o resume.
- 2026-12-08 (rodada 16, N12): antes de publicar o layout 2, o apply reconcilia o inventário vivo inteiro de `.pose/` (`unreconciledLayoutEntries`). Uma entrada desconhecida que apareceu depois do checkpoint bloqueia a publicação, e uma falha ao listar vira erro.
- 2026-12-08 (rodada 16, N4, N5, N6 e N14): antes do primeiro move, o apply monta e checa o registro de journal de cada move restante (`preflightLayoutRecords`: válido, dentro do limite, sem conflito com um registro já presente). A migração automática do `pose update` reconfere o status Git sob o lease de escrita, agora incluindo o `.gitignore` (`ApplyLayoutMigrationUnder`, `layoutPathsClean`). A migração segura o lock de escrita no caminho de layout 2 desde antes da publicação até o fim da limpeza (`holdLayout2GuardLock`). No resolver, um caminho que só se moveu com o seu diretório e depois saiu dele é uma ausência no destino que teria (`InheritedDestinationMissing`), e o bundle de review usa esse destino para cair no ledger de arquivamento de release. Conflitos e falhas de digest continuam erros duros.
- 2026-12-08 (rodada 16, N7, N9, N10 e N16): o script de ensaio falha num apply que falha ou que não publica `layout_version: 2`, verifica o bundle de review de cada spec `done` antes e depois (verificação histórica explícita) e falha numa regressão ou em achados diferentes do `check`. A referência da CLI e a ajuda bilíngue descrevem os modos do `migrate layout` e a condição de prontidão corretas. O parser recusa digest numa prévia, digest repetido e `--json` num apply. O ADR passa a dizer que a migração publica só `layout_version` e que `schema_version` e a barreira ficam com `pose-instance-layout-switch` (R7).
- 2026-12-08 (ensaio do pose-dist): o ensaio reprovou no apply porque a recusa de globs do N8 pegava `.pose/starts/.*.lock`, um padrão cujo prefixo literal cobre o caminho movido inteiro. Esse padrão agora é reescrito pelo prefixo, e a recusa fica só para um glob que cai dentro do caminho movido.
- 2026-12-08 (ensaio do pose-dist, segunda passada): um padrão de nome em qualquer profundidade (`.pose/**/<nome>` ou `**/<nome>`) é mantido quando cada move dá o mesmo resultado para o nome de origem e o de destino. Só um move que renomeia para dentro ou para fora do padrão o recusa.
- 2026-12-08 (R4, ensaios refeitos com o script endurecido): REHEARSAL PASSED no pose-dist (`b1080cb4`: 56 movimentos, verificação histórica de 444/530 antes e depois, 79 achados iguais, index e check rc 0) e no Harne8 (`1ff5f4eb`: 55 movimentos, 44/58 antes e depois, 120 achados iguais, rc 1 dos dois lados pelo limite L1). O follow-up F8 da rodada 14 fica feito.
- 2026-12-10 (rodada 23):
- N6Preview: a prévia roda as verificações que o apply faz antes do primeiro movimento: os registros do diário, a reescrita do ignore e a declaração. As falhas delas aparecem em `conflicts`, e o teste N4 passou a exigir que a prévia liste o registro conflitante.
- N6Fingerprint: a trava e os arquivos de staging só ficam de fora quando estão diretamente no diretório `transfers` ou `relocations` movido. Um arquivo com esse nome em qualquer outro lugar entra na impressão.
- O caminho do diário de layout 2 passou para `layoutJournalDir`, e a contagem da catraca de literais não mudou.

Os testes são `TestTheFingerprintLeavesOutByPlaceNotByName` e `TestThePreviewListsWhatTheApplyWouldRefuse`, e as mutações reprovam.
- 2026-12-10 (rodada 24): N7-FingerprintFamily, N7-PreviewEmpty e N7-PreviewIncoming. A impressão digital deixa de fora o lock, o staging e os próprios registros só quando o movimento é do diário ou de `transfers`, nunca pelo nome-base. Um filho chamado `relocations` ou `transfers` é conteúdo. A prévia roda a reescrita do ignore e a declaração do layout 2 mesmo sem movimentos, como o apply faz. O preflight do diário recusa um registro de outra origem para o destino de um movimento, que a verificação final recusaria. Cada um tem teste e mutante.
- 2026-12-10: `layoutFamilyOf` passa a ler a família pelo nome base, aceitando a entrada relativa à instância ou sob o diretório da declaração. Não soletra mais o `.pose/` que fazia crescer a baseline de literais (`TestPosePathLiteralsOnlyShrink`, pego pela suíte completa). Um filho chamado `relocations` dentro de `transfers/` continua sem família.
- 2026-12-10 (rodada 25, N8-ProjectRead, medium que quebra o contrato do leitor de declaração): `readProjectDocument` passa a ler `.pose/project.json` com `readLayoutDeclaration`, que só aceita arquivo regular de até 1 MiB, sem seguir link, em vez do `os.ReadFile` sem limite. Coberto em layout_migration_project_read_test.go.
- 2026-12-11 (rodada 26, N9ReportIdentity): ParseDeliveryValidationRun sempre mapeava o caminho para o layout 1. Agora ParseDeliveryValidationRunAt só faz isso numa instância de layout 2; index_inputs, spec_facts e surface-check passam a raiz. TestALayoutOneReportKeepsItsName, mutação morta.
- 2026-12-11 (rodada 26): N9PublicationInputs — o plano (schema 3) passa a ter o digest da reescrita do .gitignore e da declaração de layout 2 (Publication), que entra no digest aprovado; a publicação recalcula esse valor e para se ele mudou, com o checkpoint preservando os movimentos. N9CheckpointPreview — o preview checa o checkpoint como o apply: um diretório que não é da instância, um checkpoint inválido ou não retomável, ou uma migração interrompida em andamento viram conflitos. N9ExistingOperation — um registro do mesmo par feito por outra operação é conflito no preview, como seria na verificação final. TestThePlanBindsItsPublicationInputs, TestThePreviewReportsACheckpointApplyRefuses e TestThePreviewRefusesARecordOfAnotherOperation, mutações mortas.
- 2026-12-11 (rodada 26, rejulgamento por mérito): N9Args um --plan-digest vazio é um digest dado: sozinho, repetido ou numa prévia, é recusado como uso (TestAnEmptyPlanDigestIsRefused, mutação morta); N9ResumeAdvice um erro de apply que pede nova prévia não recebe mais a orientação de retomar com o mesmo digest.
- 2026-12-11 (rodada 27, N10-PublicationResume): o digest de publicação usava a saída do rewrite do .gitignore, e o rewrite devolve nada quando não há o que mudar; um apply interrompido depois do rewrite e antes da declaração recusava o próprio digest aprovado na retomada. O digest passa a ligar os bytes finais do arquivo, precisem ou não de escrita. TestTheIgnoreRewriteKeepsThePublicationDigest; ignorar o arquivo já reescrito reprova.
- 2026-12-11 (rodada 27, N10-PublicationBinding, N10-PreviewResumeAdvice): o apply comparava o digest de uma leitura nova da declaração e depois publicava uma declaração derivada do project lido antes, e recalculava o .gitignore na escrita. Agora um único candidato (bytes finais do ignore, se precisa de escrita, declaração e digest) é lido uma vez, comparado com o plano e publicado como está; dois .gitignore que não precisam de rewrite têm digests diferentes. O rodapé do preview manda retomar um checkpoint pendente com o digest dele e não manda aplicar um plano com conflitos ou entradas desconhecidas. N10-Advice e N10-Args já estavam resolvidos desde a rodada 26 (N9ResumeAdvice, N9Args). TestAnIgnoreFileWithoutRewriteIsStillBound e TestThePreviewFooterNamesWhatCanBeApplied; as mutações reprovam.
- 2026-12-11: Round 28 N11IgnoreOutputBound and N11StandalonePreviewBound: an ignore rewrite past 1 MiB is refused before publication; a standalone file is read under the relocation bound.
- 2026-12-11: Round 28 N11FreshPublication: the plan records the original ignore file's digest, so a hand edit to the final rules before the first apply changes the plan and is refused; a resume reads the checkpoint's plan and the publication digest admits the final bytes.
- 2026-12-12: gofmt only; the Digest field alignment was left behind.
- 2026-12-12: Round 28 N11PendingUpdatePreview: PendingLayoutMigration validates the checkpoint as the apply does. N11DigestFlagValue: --plan-digest refuses an option token. N11Stale*FollowUp: five follow-ups already implemented are marked done. N11HistoricalGateBasis: L2 states R4 as no regression with the measured counts.
- 2026-12-12: Round 29 N12History: L-harne8 and L-historical become L1 and L2.
- 2026-12-12: Round 30 M13Footer: while the layout 2 readers are not ready, a clean dry run says this build does not apply the migration yet instead of advising pose migrate layout --apply; LayoutV2ReadersReady exposes the build's readiness. Test TestACleanPreviewDoesNotAdviseARefusedApply; a mutation fails it.
- 2026-12-12: Round 30 follow-through: TestThePreviewFooterNamesWhatCanBeApplied expects the apply advice for a clean plan only while the layout 2 readers are ready, as M13Footer made the footer say.

## 7. Final Report

### Delivered scope
`pose migrate layout` com prévia, aplicação guardada e retomada, e o journal com entradas de diretório.

### Files and modules changed
`pose-mcp/internal` (migrador, journal, CLI, ajuda, classificação), o manual e a referência da CLI.

### Validation executed
Testes do migrador e a prévia no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
O `--apply` está guardado até a trava de literais zerar.
- 2026-12-09 (rodada 20): corrigido MigrationJournalAllRecords. A verificação final confere todos os registros do journal de cada par movido: o tipo e, para arquivo, o digest do destino. Também recusa um registro que manda outra origem ao destino de um movimento. Novos subtestes em `TestLayoutMigrationVerifiesContentAndTheJournal`; as mutações reprovam.

### Follow-ups
- [open] pose update stops on worktrees at another engine version and on a resident MCP server, and a --resume mode exists, as the ADR says (batch review round 3, F6). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] pose help migrate documents --apply and --plan-digest in both languages, and the CLI reference states resumption as it now works (batch review round 3, F7). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] The text preview prints each move's digest, and a directory's fingerprint covers content, not only sizes and times (batch review round 3, F8). (owner:@pose-maintainers crit:low review:2026-12-31)
- [done] Hash file contents in the directory fingerprint, not only names, modes, sizes and times (batch round 14, F1): done in 0dacdf145, the fingerprint streams and hashes each regular file (round 28, N11StaleFingerprintFollowUp). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Preflight journal compatibility, standalone file size and the ignore-file publication before the first move (batch round 14, F5): the second pass runs before the first move and checks journal entries, bounded standalone content and the publication candidates (round 28, N11StalePreflightFollowUp). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Check Git cleanliness inside the writer lease and include the files the migration rewrites (batch round 14, F6): a fresh update apply checks the instance and .gitignore inside the migration's writer lease; an update-wide lease is the round 3 F6 follow-up above (round 28, N11StaleCleanlinessFollowUp). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Keep one writer-lock identity across the layout transition (batch round 14, F7): waits because the guard lock already stays in transfers/ through the migration; switching the lock path is a guard design change with its own spec. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Make the rehearsal script fail on an apply failure and record an explicit historical-verification result for both copies, then rerun it (batch round 14, F8): waits because the rerun takes a full Harne8 copy and the result is evidence of R4 only. — done 2026-12-08: both rehearsals rerun and passed (see the report). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Preserve anchored glob ignore rules such as /.pose/review-*/ when rewriting the ignore file, or stop before moving data (batch round 14, F9): the anchored rule takes the refusal path before the first move, as the follow-up allowed (round 28, N11StaleGlobFollowUp). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resume a standalone file moved before its checkpoint instead of failing preflight on the absent source (batch round 20, MigrationFileResume): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check the projected total journal capacity before moving (batch round 20, MigrationJournalCapacity): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind checkpoint publication and cleanup to the confined directory handle used for reads (batch round 20, MigrationCheckpointPublish): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Preserve the effective ignore rules for every destination of the split indexes directory, or refuse (batch round 20, MigrationIgnoreSplit): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Propagate late inventory inspection errors and reconcile destination families against the plan (batch round 20, MigrationLiveInventory): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Reach green historical verification in both copies, Harne8 index and check included (batch round 20, MigrationHistoricalEvidence): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Enforce index, check and comparison success in the rehearsal script (batch round 20, MigrationRehearsalVerdict): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bound the whole checkpoint to its reader's 8 MiB before any move (batch round 20, MigrationCheckpointBound): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Surface predictable journal conflicts and ignore-rewrite incompatibilities in the preview (batch round 20, MigrationPlanPreflight): done in batch round 23, N6Preview: the preview runs the journal, ignore-rewrite and declaration preflights and lists their failures as conflicts (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Complete checkpoint cleanup on retry after the layout declaration was published (batch round 20, MigrationPostPublishResume): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Migrate or refuse a layout-1 results_path outside .pose (batch round 20, MigrationDeliveryResultsContract): waits because the layout-2 migration is not enabled; it is a precondition of enabling it (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Refuse at preflight an identical existing relocation recorded by another operation (batch round 20, MigrationExistingRecordOperation): the preflight rejects a same-pair record of another operation; TestThePreviewRefusesARecordOfAnotherOperation (round 28, N11StaleExistingRecordFollowUp) (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Limit fingerprint exclusions of lock and staging names to the journal and transfer-lock locations (batch round 20, MigrationFingerprintExclusions): done in batch round 23, N6Fingerprint: the lock and staging names are left out only directly in the moved transfers or relocations directory (owner:@pose-maintainers crit:medium review:2027-01-31)
