---
slug: pose-instance-io-is-bound-to-the-checked-object
status: done
created_at: 2026-12-08
completed_at: 2026-12-14
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:instance-io-bound-to-checked-object
---

# Spec: O que o motor verifica é o que ele lê e escreve

## 1. Intent

### Goal

Leituras e escritas da instância que hoje validam um caminho e depois o reabrem passam a operar sobre o objeto verificado: diretório aberto por descritor (os.Root) e abertura sem bloqueio, comparada com o stat do mesmo descritor.

### Business value

A rodada 14 levantou a mesma classe de corrida em quatro specs (cache de veredito N10, N11, N25, N26; settings N502, N503, N505, N512; transcripts N713, N714; worktree paralelo N06): entre a verificação e o uso, uma troca do diretório ou do arquivo pode redirecionar a operação. Corrigir cada ponto isoladamente repetiria o mesmo código; um helper compartilhado fecha a classe.

### Constraints

Sem mudança de formato nem de saída. Plataformas sem os.Root ou sem O_NOFOLLOW por componente mantêm a checagem atual e dizem que a garantia é menor.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um helper compartilhado abre um diretório da instância a partir da raiz do projeto, componente por componente, sem seguir links, e devolve o handle confinado usado em todas as leituras, stagings e renames seguintes.
- R2: A abertura de um arquivo é sem bloqueio e o tipo e a identidade vêm do stat do descritor aberto, não de um stat anterior do caminho.
- R3: O cache de veredito, as settings, a verificação de transcripts e o pai do worktree paralelo usam o helper.
- R4: Testes trocam o diretório ou o arquivo entre a verificação e o uso e mostram que a operação recusa ou atua sobre o objeto verificado.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-instance-io-is-bound-to-the-checked-object.md
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/instance_layout.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/review_dispatch_windows.go
- created: pose-mcp/internal/pose/instance_io_round20_unix_test.go
- created: pose-mcp/internal/pose/instance_io.go
- created: pose-mcp/internal/pose/instance_io_linux.go
- created: pose-mcp/internal/pose/instance_io_other.go
- created: pose-mcp/internal/pose/instance_io_descriptor_linux_test.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/pose/instance_io_unix_test.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/cli/specs_parallel.go
- created: pose-mcp/internal/cli/specs_worktree_parent_test.go
- created: pose-mcp/internal/pose/settings_observation_error_test.go
- created: pose-mcp/internal/pose/settings_capture_identity_test.go
- created: pose-mcp/internal/pose/instance_io_consumers_unix_test.go
- created: pose-mcp/internal/cli/closeout_verdict_cache_swap_unix_test.go
- created: pose-mcp/internal/pose/governance_input_layout_test.go
- created: pose-mcp/internal/pose/instance_io_round30_unix_test.go
- created: pose-mcp/internal/pose/instance_lock_root_round31_test.go
- created: pose-mcp/internal/pose/instance_publish_round31_test.go
- created: pose-mcp/internal/pose/instance_lock_anchor_round32_test.go
- modified: pose-mcp/internal/pose/writer_publication.go
- created: pose-mcp/internal/pose/instance_lock_anchor_round33_test.go
- created: pose-mcp/internal/pose/instance_publish_round33_test.go
- created: pose-mcp/internal/pose/instance_lock_anchor_round34_test.go

### Delivery targets
- capability:instance-io-bound-to-checked-object module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1: `OpenInstanceDir` abre componente a componente a partir da raiz, recusa link ou não-diretório e confere a identidade de cada componente entre o `Lstat` e a abertura; `ReadRegularIn` e `PublishIn` (staging exclusivo e rename) usam o handle.
- [x] R2: `ReadRegularIn` abre sem bloqueio e sem seguir link, e tira tipo e tamanho do descritor aberto.
- [x] R3: o cache de veredito (leitura e publicação), a leitura das settings e a verificação de transcripts usam o helper; o pai do worktree paralelo segue D2.
- [x] R4: `TestInstanceIOActsOnTheCheckedObject` troca o diretório por um link relativo entre a verificação e a abertura (recusado), lê uma FIFO no lugar das settings (recusada sem bloquear) e troca o caminho depois da abertura (a publicação cai no diretório verificado); o primeiro caso reprova sem a checagem de identidade (mutação).

## 5. Decisions
- D1: D1: os.Root (Go 1.24+) é a base; onde não há equivalente, a operação diz que a garantia é a verificação por caminho.
- D3: O Git entrega o diretório comum só como caminho, então a âncora do lock é o diretório que esse caminho nomeia no momento da descoberta: a identidade é tomada logo após o `rev-parse`, conferida na abertura e numa segunda consulta ao Git. Um `.git` trocado por outro diretório Git válido antes dessa primeira consulta é, para o motor, o diretório descoberto; e um `.git` trocado enquanto um escritor segura o lock no antigo leva o escritor seguinte a outro lock. Nenhum dos dois casos é detectável por caminho, e trocar o `.git` de um projeto em uso já invalida o que o Git oferece; o lock serializa escritores que veem o mesmo diretório comum (batch round 35, Anchor16). É a forma de D1 para a âncora.
- D2: O worktree paralelo fica fora da raiz do projeto e o `git worktree add` recebe o destino por caminho, então nenhum handle o prende. A identidade do pai é registrada antes do `add` e conferida depois, com o worktree como diretório simples dentro dele; se divergir, o comando falha e manda inspecionar com `git worktree list`. É a forma de D1 para esse caso.

## 6. Validation

### Strategy
Testes de corrida determinísticos (troca injetada entre verificação e uso) para cada consumidor; cada um reprova sem o helper.

### Requirement trace
- R1 [satisfied] test:TestInstanceIOActsOnTheCheckedObject test:TestTheInstanceCacheHandleIsTheCheckedDirectory
- R2 [satisfied] test:TestInstanceIOActsOnTheCheckedObject test:TestTheReadViewOpensWithoutWaitingOnAFIFO
- R3 [satisfied] test:TestATranscriptBehindALinkIsNotVerified test:TestSettingsThroughTheReadViewUseTheConfinedRead test:TestTheCacheIgnoreRuleLandsInTheCheckedDirectory test:TestASpecWorktreeWhoseParentWasSwappedIsReported
- R4 [satisfied] test:TestInstanceIOActsOnTheCheckedObject test:TestConsumersRefuseADirectorySwappedAfterItsCheck test:TestTheVerdictCacheRefusesASwappedDirectory test:TestASpecWorktreeWhoseParentWasSwappedIsReported test:TestAParentMadeForTheFirstWorktreeIsStillChecked

## 7. Final Report

### Delivered scope
Implementada e em revisão: o helper de E/S confinada abre o objeto verificado e age sobre ele, e os consumidores convertidos (settings pela rota nativa e pela read view, verificação de transcript, regra de ignore e handle do cache da instância, cache de veredito e worktree de spec) recusam um diretório trocado entre a verificação e o uso. A rastreabilidade de requisitos acima lista os testes de cada consumidor (revisão em lote, rodada 28, IO9DeliveredScope).

### Execution log
- 2026-12-09 (rodada 19): o selo recusou as mudanças em `pose-mcp/` sem alvo de entrega; a spec declara a capacidade `instance-io-bound-to-checked-object`, composta pelo binário `pose`.
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: helper `instance_io.go` e consumidores cache de veredito e settings; transcripts e worktree paralelo ficam para o próximo passo desta spec.
- 2026-12-08: transcripts verificados pelo helper (`OpenRegularIn`, com o caminho mapeado pelo layout como no `nativeFiles.Open`); pai do worktree conferido depois do `add` (D2); os dois testes reprovam com a mudança desfeita (mutação).
- 2026-12-09 (rodada 20): corrigidos IO-N1 a IO-N5 e IO-N7. A inicialização do cache cria o diretório e publica a regra de ignore pelo handle confinado (`TestTheCacheIgnoreRuleLandsInTheCheckedDirectory`). No Windows, a abertura confere por nome: recusa link antes de abrir e compara a identidade depois, como D1 pede (verificado por build cruzado). A visão de leitura de governança, por onde passam settings e transcripts em produção, abre o disco sem bloquear em FIFO e mantém as conferências de identidade e resolução depois do open (`TestTheReadViewOpensWithoutWaitingOnAFIFO`). O pai ausente do primeiro worktree é criado antes do `git worktree add`, e sem pai registrado a verificação falha em vez de ser pulada (`TestAParentMadeForTheFirstWorktreeIsStillChecked`; as duas guardas juntas mutadas para o comportamento antigo reprovam). A declaração de `read_closure.go`, que nenhum commit da spec tocou, saiu dos Artifacts (IO-N7). As outras mutações reprovam.
- 2026-12-10 (rodada 23):
- IO4Projection: lidas por uma view governada sobre o disco, as settings também são lidas pelo helper confinado, e as duas leituras precisam dar os mesmos bytes. Um diretório de policy que é link é recusado também por esse caminho (`TestSettingsThroughTheReadViewUseTheConfinedRead`). Os transcripts já passavam pelo helper nesse caso.
- IO4Cache: `OpenInstanceCache` devolve o handle com que a inicialização do cache foi verificada, e o veredito é publicado nele (`TestTheInstanceCacheHandleIsTheCheckedDirectory`).
- IO4Windows: no Windows, a primeira abertura conferida por nome avisa uma vez por processo que a garantia é a verificação por caminho, como a D1 pede (`TestAPathCheckedOpenSaysSoOnce`). A chamada no arquivo do Windows só é verificada por build cruzado.

As mutações reprovam.
- 2026-12-10 (rodada 24, N1): pela read view governada sobre o disco, as settings são lidas uma vez, pelo descritor confinado, e esses bytes viram a captura da view (`captureConfined` com o próprio descritor como witness). Antes a view abria o pathname por conta própria e só comparava bytes com uma leitura confinada separada. Uma captura já existente precisa ter os mesmos bytes. A ausência continua observada pela view. O teste exige captura confinada com o witness do arquivo lido, e o mutante que volta ao pathname reprova.
- 2026-12-11 (rodada 26, Round7-settings-error): no ramo de view governada, uma observação do arquivo de settings que falhava por outro motivo que ausência era tratada como arquivo ausente, e o contrato público de LoadProjectSettingsIn devolvia os padrões. Agora o erro é propagado. TestASettingsObservationErrorIsNotAbsence, mutação morta.
- 2026-12-11 (rodada 26, Round7-settings-capture): uma captura existente era aceita só por bytes iguais. Agora o stat do descritor confinado precisa ser do mesmo objeto da captura (dispositivo/inode, tamanho, mtime, modo); então a captura ganha a proveniência confinada. TestAConfinedCaptureOfAnotherObjectIsRefused, mutação morta.
- 2026-12-11 (rodada 26, rejulgamento por mérito): Round7-consumer-coverage settings governadas, verificação de transcript e cache de veredito (leitura e publicação) ganharam testes de corrida no próprio consumidor, com a troca injetada entre a verificação e a abertura por InterleaveInstanceDirCheck; a troca aponta para uma cópia (um link para o próprio diretório verificado é esse diretório). Desligar a conferência de identidade reprova os dois testes.
- 2026-12-11 (rodada 27, N1): o abridor nativo não bloqueante da visão de leitura (Open e ReadFile) não aplicava layoutPath, ao contrário de nativeFiles.Open, Stat e EvalSymlinks; um nome lógico de layout 1 numa instância de layout 2 não abria. TestTheNonBlockingOpenerFollowsTheLayout; tirar o layoutPath reprova.
- 2026-12-11 (rodada 27, N3): sem identidade nativa (não-Unix) a testemunha é tamanho, tempo e modo (D1); o teste agora faz o outro objeto diferir no tempo nessas plataformas em vez de depender de mtimes distintos por acaso. GOOS=windows go vet passa. N2 (cobertura pelos consumidores) fica registrado: os helpers cobertos são os mesmos que os consumidores chamam.
- 2026-12-11 (rodada 27, N2): a cobertura pelos consumidores já existe: TestTheVerdictCacheRefusesASwappedDirectory chama cache.save (o consumidor de publicação), e TestConsumersRefuseADirectorySwappedAfterItsCheck exercita settings e transcripts pelos leitores reais; nada a acrescentar.
- 2026-12-11: Round 28 IO9LinkTraversal, IO9DirectoryOpenBlocks, IO9DisappearingDirectory: on Linux each component opens from its parent's descriptor with O_NOFOLLOW|O_DIRECTORY|O_NONBLOCK; a vanished checked component is a change, not an absence; a regular file is checked by lstat and matched to the opened descriptor. IO9SettingsPublication: settings re-read and publish through the policy directory handle. IO9SettingsLock: the lock is created and opened through a handle on its directory and matched to its entry.
- 2026-12-12: Round 28 IO9GovernedFixture: settings and transcript swaps also run through the read view, with a replacement body that loads, and assert the swap ran. IO9WorktreeFixture: the first-worktree swap checks its own operations and that it ran. IO9DeliveredScope: the delivered scope describes the converted consumers.
- 2026-12-12: Round 30 IO11Conflict/IO11Sync/IO11Stage: PublishInExpecting publishes over what the writer read (ExpectAbsent by an exclusive link of the staged file, ExpectDigest compared after staging), refuses a staging name that no longer names the synced file, and syncs the directory through the handle, a failure being a PublishDurabilityError; the settings update retries on a conflict. IO11Mode: the kept mode comes from the descriptor the settings were read through. IO11Ignore: an ignore rule that changed while it was opened (ErrInstanceFileChanged) is refused, not overwritten. IO11Parent: the lock directory is opened as a handle reached from verified components (component by component for .pose/.locks), and the lock file and the directory fallback are created and removed through it. IO11Create: the lock file is created exclusively and otherwise opened without creating, so a link put in its place does not make its target. IO11Stat: a failed stat of the descriptor handle is handled before its metadata is read (defensive; no test can make that stat fail). Tests in instance_io_round30_unix_test.go; a mutation fails each, and the N511 mode test fails without the descriptor mode.
- 2026-12-12: Round 31 Bound12Parent and Bound12Git: instanceLockRoot no longer makes the lock directory by pathname before confinement; it opens the common Git directory (or the project root outside Git) and makes and opens pose-locks (or the instance's .locks) through OpenInstanceDir, component by component, without following a link and without blocking on a FIFO; instanceLockDir derives from it. Tests in instance_lock_root_round31_test.go (mutations: FAIL).
- 2026-12-12: Round 31 Bound12Links and Bound12Read: PublishInExpecting with ExpectAbsent falls back, where links are unsupported, to an exclusive create in the checked directory (publishExclusiveIn), never replacing; with ExpectDigest a destination read that failed on the device (EIO, permission) is returned as itself instead of an unreadable-digest conflict a writer retries. Tests in instance_publish_round31_test.go (mutations: FAIL).
- 2026-12-13: Round 32 blockers Anchor13, Publish13 and Windows13: the common Git directory is opened from its parent like every component below it, without following a link, so a .git replaced after Git named it never anchors the lock (Anchor13, TestALinkedCommonDirectoryIsNotTheLockAnchor through a seam between discovery and opening); the exclusive fallback publication removes a short or failed write only while the name is still the file it created, and after a complete write reports a sync or close failure as PublishDurabilityError with the record kept, in both publishers (Publish13, TestAnExclusivePublicationKeepsItsDurabilityFailure); the hard-link tests inject the platform's own unsupported error, ERROR_NOT_SUPPORTED on Windows (Windows13; vet passes for windows, not run natively). Mutations: FAIL.
- 2026-12-13: Round 33 Anchor14: the common Git directory is opened as it exists, never made; Git is asked again and the held handle must be the directory it names; pose-locks is made through the handle and the opened lock directory must be the anchor's own child. A .git moved after discovery is not recreated, a replacement directory is refused. Test TestAMovedCommonDirectoryIsNotRecreatedForTheLock; both mutations fail.
- 2026-12-13: Round 33 Publish14 (medium, regression of 84d2005d4, fixed on merit): when the identity of the file just created cannot be read, the publication stops before writing and says an empty file it created may remain at the name; it no longer writes a complete record whose failure reads as ordinary. TestAPublicationWithoutItsIdentityWritesNothing; mutation fails.
- 2026-12-13: Batch round 34: Anchor15 (the common Git directory's identity is taken as soon as Git names it and the held anchor must be that directory, so a valid Git directory swapped in later is refused), Child15 (the opened pose-locks is bound to its first witness through the held anchor, not only to a second lookup).
- 2026-12-13: Batch round 35: Child16 (the existing lock directory's first lookup through the held anchor is the witness the opened directory must match; only a directory this call makes is looked up again) and Anchor16 (D3 records that Git names the common directory by path only: the anchor is the directory that path names at discovery, and a .git replaced by another valid Git directory is outside what a path lookup can detect).
