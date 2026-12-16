---
slug: pose-instance-layout-docs-and-scaffold
status: done
created_at: 2026-12-02
completed_at: 2026-12-13
supersedes:
depends_on: pose-instance-layout-migrator
remediates:
priority: 26
components: pose-mcp
task_type: doc-update
surface: standard
delivers: capability:fresh-install-declares-instance-layout
---

# Spec: Documentação e scaffold do layout novo

## 1. Intent

### Goal

Um `.pose/README.md` ensina os percursos comuns (retomar uma spec, verificar uma revisão, achar a evidência de uma entrega), e o manual, os templates, as skills e o scaffold usam o layout novo.

### Business value

Consumidores fora do motor (manuais, templates, scripts, CI, Action) ensinam caminhos de `.pose/`; sem atualizá-los, o layout novo quebra quem segue a documentação. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

O manual descreve as duas versões durante a transição.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `.pose/README.md` existe no scaffold e descreve cada família e três percursos comuns.
- R2: POSE.md (nas duas línguas), templates e skills não citam caminhos do layout antigo, salvo na seção de transição.
- R3: Uma instalação nova feita por um motor cujos leitores estão prontos nasce com `layout_version: 2`, com os arquivos nos lugares do layout 2 e nenhum diretório do layout 1.
- R4: O gate de documentação acusa caminho de `.pose/` inexistente.

## 3. Technical Plan

### Artifacts
- created: pose-mcp/internal/pose/create_exclusive_umask_unix_test.go
- created: pose-mcp/internal/cli/install_layout_test.go
- modified: pose-mcp/internal/pose/operation_files.go
- modified: .pose/roadmaps/pose-instance-layout.md
- created: pose-mcp/internal/cli/install_layout_ready_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- created: pose-mcp/internal/cli/instance_ref_path.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/governance_write_guard.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/instance_layout_test.go
- modified: pose-mcp/internal/pose/project_file.go
- modified: tests/journeys/install-and-upgrade.sh
- modified: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/pose/exclusive_staging_name_test.go
- modified: pose-mcp/internal/pose/read_closure.go
- modified: pose-mcp/internal/cli/maintenance.go
- created: pose-mcp/internal/cli/install_round20_test.go
- created: pose-mcp/internal/cli/install_declared_name_test.go
- modified: pose-mcp/internal/cli/onboarding.go
- modified: pose-mcp/internal/pose/instance_cache_round28_test.go
- modified: pose-mcp/internal/pose/testdata/pose_path_literals.json

### Delivery targets
- capability:fresh-install-declares-instance-layout module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/install.go

### Accepted limits
- L1: Até a virada, o binário padrão instala no layout 1 e a documentação distribuída cita caminhos do layout 1. Aceito porque um motor ainda não pronto não pode prometer o layout 2, e o marco `layout-switched`, cujo gate exige instalação nova no layout novo e manuais sem caminhos antigos, fica aberto até a virada entregar R1, R2 e R4 (o marco `layout-documented` foi absorvido por ele na rodada 25, N8Dependency).

## 5. Decisions
- D1: Uma instalação nova declara o layout em `.pose/project.json` antes da primeira escrita sob `.pose/`; cada escrita seguinte cai no lugar do layout pela fronteira de I/O nativa. A declaração do layout 2 segue a mesma trava de prontidão da aplicação do migrador (`layoutV2ReadersReady`): enquanto ela estiver desligada, instalações novas continuam no layout 1.
- D2: A fronteira de I/O leva qualquer grafia ao caminho canônico do layout 2, inclusive um arquivo acrescentado a um diretório já resolvido que o mapa manda para outra família (`indexes/` → `index/`, mas `validation-matrix.json` → `governance/`).
- D3: Classificadores de caminhos vindos do Git (`closeoutProducedPath`, a trava de transferência de autoridade) comparam no vocabulário do layout 1, via `LayoutV1Path`.
- D4: A documentação distribuída (POSE.md, templates, skills) continua citando o layout 1 nesta etapa: as referências resolvem nos dois layouts pela fronteira de I/O e pelos verificadores de link. A troca para o layout 2 (R2) acontece na mesma release que liga a prontidão.

- D-batch (revisão em lote de 2026-12-04, run rrn-fe6193c88d72fb60): esta spec entrega a declaração do layout numa instalação nova e o motor que a respeita; o binário padrão só declara o layout 2 quando a trava de prontidão é ligada, na virada (`pose-instance-layout-switch` R1). O README da instância, a troca dos caminhos nos manuais, templates e skills e o gate de caminhos inexistentes (R1, R2, R4) entram na virada, no marco `layout-switched` do roadmap, que fecha só depois de `pose-instance-layout-switch` (o marco `layout-documented` foi retirado; rodada 26, N9RoadmapWording). A declaração do `project.json` é criada inteira e só se ausente, e uma declaração existente é validada antes de seguir (F6); uma instalação é nova enquanto `.pose/` não tem `project.json`, `schema-version` nem outro conteúdo de instância além do staging da própria instalação, mesmo que o diretório exista; um `.pose/` com uma spec antiga e sem esses marcadores já é uma instância estabelecida (F7; rodada 28, Scaffold11FreshnessText); a exceção de saída gerada do fechamento e a trava de transferência valem só na grafia do layout ativo (F8).

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar (R3 atrás da trava; R1, R2 e R4 seguem para pose-instance-layout-switch)
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Instalação nova com um binário de prontidão (`-ldflags -X ...layoutV2ReadinessOverride=ready`) e as jornadas de instalação; teste da fronteira de I/O.

### Requirement trace
- R1 [deferred-integration: o README da instância entra com a virada do layout, spec pose-instance-layout-switch]
- R2 [deferred-integration: a documentação troca de layout junto com a migração do próprio pose-dist, spec pose-instance-layout-switch]
- R3 [satisfied] test:TestAReadyEngineInstallsLayoutTwo test:TestLayoutPathLandsEitherSpellingOnTheCanonicalPath
- R4 [deferred-integration: o gate de documentação para caminhos .pose inexistentes entra com a virada, spec pose-instance-layout-switch]

### Execution log
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): regressões do commit af94b2dc3 corrigidas — o arquivo temporário é criado com o modo pedido, então a umask vale de novo (teste sob umask 077); sem hard link a publicação para antes de criar o destino, em vez de escrever o `project.json` aos poucos; e uma instalação com `.pose` ligado a outro lugar é recusada antes de qualquer escrita (teste). concurrent-install-stale-layout não é regressão das correções e fica follow-up com os baixos.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-850182b345b56114): F1 — só um `.pose/` ausente ou vazio é instalação nova; com conteúdo do layout 1 e sem `project.json`, nada é declarado layout 2; F2 — um `project.json` existente é validado antes de qualquer escrita, e o `CreateExclusive` nativo escreve ao lado e publica por link, de modo que nenhum leitor vê a declaração pela metade (casos novos em `install_layout_ready_test.go`). F3–F6 (saída do install com caminhos do layout 1, normalização redundante em `IsDerivedRegeneration`, cobertura do layout 2 nas jornadas, caminho do `doctor`) ficam como follow-ups; F7 já está no limite L1.
- 2026-12-04 (revisão em lote, run rrn-fe6193c88d72fb60): F1–F4 resolvidos pela emenda explícita (D-batch, L1, marco do roadmap); F5 — teste compila um motor pronto e confere uma instalação nova, com e sem `.pose/` pré-criado; F6–F8 corrigidos; F9 fica como follow-up.
- 2026-12-02: com o binário de prontidão, `pose install` num repositório vazio declara `layout_version: 2`, grava nas famílias certas e passa no `check --strict` e no `doctor`. As jornadas 1 (instalação nova) e 1b (spec de onboarding iniciada, revisada, atestada e fechada, índice, `check --strict` e lint) passam no layout 2; a jornada 2 recebe HTTP 403 da API do GitHub ao listar releases. Corrigidos no caminho: a trava de escrita de governança cria e verifica o diretório da família (`execution/`) e deixava de verificar a pasta de transferências no layout 2 (lia `.pose/transfers` direto); o `doctor` lia caminhos do layout 1 com `os.Stat`; o fechamento classificava os arquivos gerados pelo vocabulário do layout 1 sem normalizar; o script das jornadas procurava as specs só em `.pose/specs`.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: N11 corrigido pela reordenação do roadmap feita em pose-instance-layout-decision (marco layout-switched antes de instances-migrated); N7 está dentro do limite L1 declarado; o resto espera, com o motivo abaixo.
- 2026-12-08 — follow-ups N1 e N8 da rodada 14 adiantados: o install de um projeto é serializado por um lock fora de .pose/, relê sob o lock o layout e a identidade declarados (um --project-id diferente do declarado é recusado), e um arquivo de staging de uma declaração interrompida não torna a instância estabelecida.
- 2026-12-08 (revisão em lote, rodada 15, run rrn-331de4e110caf422): N8 e N10 corrigidos (o staging usa sufixo decimal, reconhecido por `IsPublisherStaging`, e o install usa a mesma regra para descartá-lo); N1 reclassificado: duas instalações concorrentes no mesmo diretório não são suportadas (o install segura o lock do instance dir), e o vínculo de toda escrita à declaração vencedora fica para `pose-instance-layout-switch`; N9 reclassificado: publicar inteiro exige hard link desde a rodada 10 (um fallback publicaria parcialmente), e a mensagem nomeia o sistema de arquivos que recusou.
- 2026-12-09 (rodada 20): corrigidos ScaffoldStagingCleanup, ScaffoldNonGitLock e ScaffoldWrappedInstallLock. O install remove só o staging da própria declaração (`.project.json.<n>.tmp`) e mantém qualquer outro arquivo com cara de staging (`TestTheInstallKeepsStagingFilesItDidNotWrite`). Fora do Git, o lock do install usa o diretório físico (`EvalSymlinks`), então duas grafias do mesmo diretório serializam (`TestTheNonGitInstallLockFollowsThePhysicalDirectory`). A visão de leitura do `pose update` declara que escreve nos arquivos nativos que embrulha, e o refresh do scaffold passa pelo lock e pela limpeza do install (`TestTheUpdateReadViewWritesNativeFiles`). As três mutações reprovam.
- 2026-12-09 (rodada 21, Scaffold4StagingOwnership): o install remove só o nome exato `.project.json.<decimal>.tmp`, que o publicador da declaração reserva; um nome mais longo que só começa assim é mantido (`TestOnlyTheDeclarationsExactStagingNameIsRemoved`; a mutação reprova). Scaffold4HardLink repete o adiamento ScaffoldHardLinkContract da rodada 20 e continua como follow-up.
- 2026-12-10 (rodada 23, Round6Staging): o nome de staging da declaração (`.project.json.<decimal>.tmp`) sai de `CreateTemp` e não prova de quem é o arquivo. Por isso a instalação nunca o remove. O arquivo não conta como conteúdo da instância, que continua fresca como exige o N8 da rodada 14, e a instalação avisa nomeando o caminho para a pessoa removê-lo. O `TestAReadyEngineInstallsLayoutTwo` exige que o arquivo fique e seja nomeado, e a mutação que volta a removê-lo reprova.
- 2026-12-10 (follow-ups Scaffold7-doctor e Scaffold7-residue-remediation da rodada 24): o `doctor` passa a nomear o arquivo não semeado como o layout ativo o escreve (`ResolveInstanceRef`), não pela grafia legada. O aviso sobre um staging de declaração interrompida deixou de dizer "remova se não for seu", já que a posse é desconhecida, e manda verificar o que o escreveu. O comentário que dizia que o resíduo é removido foi corrigido para mantido e nomeado.
- 2026-12-11 (rodada 26, rejulgamento por mérito): N9WinningName sob a trava de instalação o nome também vem da declaração vencedora quando o operador não deu --project-name (TestInstallTakesTheDeclaredProjectName, mutação morta); N9RoadmapWording o exit gate de layout-tooling diz que manuais, templates, skills e o gate de caminhos ficam para layout-switched, e o D-batch não cita mais o marco retirado. Ficam para a virada (L1, pose-instance-layout-switch): N9Rollout, N9Summary, N9DerivedCandidate, N9UpgradeJourney e N9ReadyInventory, que exercitam a instalação em layout 2, ainda atrás da trava.
- 2026-12-11 (rodada 27, Scaffold10Summary, Scaffold10Inventory, Scaffold10Derived, Scaffold10TestName): no layout 2 a declaração antecipada publica a identidade e o resumo não dizia, porque a escrita seguinte a encontrava feita; agora a linha sai quando a declaração a publica. A spec de onboarding é nomeada pelo caminho do layout ativo (.pose/project/specs/). O teste de install pronto confere todas as entradas do layout 1 que o layout 2 guarda em outro lugar (LayoutV1Names), não sete, e falha se o preparo ou o install sobre conteúdo legado falhar. O classificador de regeneração derivada normaliza o caminho uma vez. O teste de staging tem nome e comentário que dizem o que ele confere (classifica, não remove). As mutações do resumo e do destino reprovam.
- 2026-12-11: Round 28 Scaffold11NameFallback: the install takes the declaration's name only when it is a usable display name; the id stem no longer replaces the name recovered from the instance's docs.
- 2026-12-12: Round 28 Scaffold11SharedCache: LayoutV1Names leaves out entries both layouts keep at one path. Scaffold11FixtureErrors: the ready-install fixture checks the declaration, Lstat errors and setup. Scaffold11LockDiagnosis: install waits only on ErrLockHeld. Scaffold11DoctorPolicyHint: the hint names the active layout's policy file. Scaffold11FreshnessText: D-batch counts other instance content as established.
- 2026-12-12: Scaffold11DoctorPolicyHint freed one literal in doctor.go; the ratchet requires the baseline to follow.

## 7. Final Report

### Delivered scope
Uma instalação nova declara o layout antes da primeira escrita sob `.pose/` (layout 2 atrás da trava de prontidão); a fronteira de I/O leva qualquer grafia ao caminho canônico do layout 2; a trava de escrita de governança, o `doctor`, o classificador de arquivos gerados do fechamento e o script das jornadas funcionam no layout 2. O README, a troca da documentação e o gate de caminhos inexistentes seguem com a virada do layout (`pose-instance-layout-switch`).

### Validation
Com o binário de prontidão, as jornadas 1 e 1b (instalação nova; spec de onboarding revisada, atestada e fechada) passam no layout 2; teste da fronteira de I/O.

### Follow-ups
- [done] Two ready installers on a fresh target end in one layout-2 instance (round 10 concurrent-install-stale-layout): the install lock and the "concurrent" mode of TestAReadyEngineInstallsLayoutTwo (round 14, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The ready-install test checks a sample of legacy paths and ignores setup errors (rounds 10 ready-install-test-incomplete, 14 N2, 27 Scaffold10Inventory): it checks every LayoutV1Names entry and fails on setup or install errors. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] A layout-2 install omits the identity line and names the onboarding spec by its layout-1 path (rounds 3 F3, 10 layout-two-install-summary, 14 N4, 27 Scaffold10Summary): both are printed from the active layout. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The derived-regeneration classifier normalizes the transfer lock twice and must accept the lock only in the active spelling (rounds 3 F4, 10 derived-transfer-lock-normalization, 14 N5, 27 Scaffold10Derived): one normalization; the status filter keeps the active spelling (batch review F8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Doctor prints the layout-1 destination of a missing configuration file (rounds F9, 10 doctor-reports-unresolved-destination, 14 N5): it prints ResolveInstanceRef's instance-relative path. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] The staging test is named for a removal the policy no longer makes (round 27 Scaffold10TestName), and the project name stays stale after the lock (Scaffold10Name, fixed in round 26 N9WinningName), and the roadmap exit names the deferred R1/R2/R4 (Scaffold10Roadmap, fixed in round 26). (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-instance-layout-switch] The standard binary installs layout 1, the manuals cite layout-1 paths and the upgrade journey runs a standard binary with layout-1 checks (rounds 3 F5, 10 rollout-documentation-deferred and upgrade-journey-checks-legacy-paths, 14 N3, 27 Scaffold10Journey and Scaffold10Rollout): within L1; the switch's R1 makes the readers ready, R3 moves the manuals and its journey runs the ready binary. (owner:@pose-maintainers crit:low review:2027-01-31)
- [wont-do] Exclusive creation on file systems without hard links (rounds 14 N9, 20 ScaffoldHardLinkContract): round 10 chose refusing over publishing a partly written file, and every supported file system (ext4, APFS, NTFS) has hard links; a no-replace rename is not portable. (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] Concurrent ready installs bind every scaffold and MCP write to the winning layout declaration, or installation is serialized before those writes (batch round 14, N1): waits because it needs an install lock in the common Git directory, which the install has no notion of yet. Feito em 2026-12-08: o install toma um lock por projeto no diretório Git comum (ou no temporário do sistema fora de um repositório) antes de decidir layout e identidade, relê sob o lock o layout e a identidade declarados e recusa um --project-id diferente do declarado (teste TestAReadyEngineInstallsLayoutTwo, caso concurrent, que reprova sem o lock). (owner:@pose-maintainers crit:low review:2027-01-31)
- [done] An interrupted install's staging file is told apart from established instance content, so the next ready install still declares layout 2 (batch round 14, N8): waits with N1, the same install transaction. Feito em 2026-12-08: um arquivo de staging que uma declaração interrompida deixou é removido sob o lock e não torna a instância estabelecida (caso staging do mesmo teste). (owner:@pose-maintainers crit:low review:2027-01-31)
