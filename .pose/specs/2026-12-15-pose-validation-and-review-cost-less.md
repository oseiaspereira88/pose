---
slug: pose-validation-and-review-cost-less
status: done
created_at: 2026-12-15
completed_at: 2026-12-15
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
delivers: capability:validation-and-review-cost-less
---

# Spec: A validação e a revisão custam menos

## 1. Intent

### Goal

O ciclo de desenvolvimento do POSE fica mais curto sem perder nenhuma garantia. A validação de uma cabeça já validada pelo publish passa a ser reaproveitada no prepare do lote. A leitura de uma spec deixa de ler o catálogo inteiro. A suíte de testes deixa de gastar tempo em esperas e repetições que não testam nada a mais.

### Business value

Medido em 2026-12-15, nesta máquina com 16 núcleos:

- O `review batch prepare` roda a validação inteira (407 s) logo depois do publish que validou a mesma árvore. Só os índices mudaram entre as duas. O carry que deveria aproveitá-la sempre recusa com "the engine version differs": o publish grava a versão com o commit do binário, e o prepare roda um binário que o Go não carimbou, porque foi montado num worktree. O carry também nunca serviria entre commits, porque o commit muda a cada commit do repositório. E dois binários sem carimbo, de códigos diferentes, passariam por iguais.
- O selo dos escopos do prepare levou cerca de 4 minutos. No perfil de CPU dos 25 testes mais caros de `internal/pose`, 51% do tempo está em preparar e verificar bundles. Dentro disso, `GetSpec` gasta 78% em `ListSpecs`: para devolver uma spec, ele lê e interpreta as 704 specs do catálogo, e é chamado em laço.
- Os 100 testes mais lentos de cada pacote ocupam 1 núcleo o tempo todo: cli com 241 s de CPU em 263 s, pose com 377 s em 345 s. Eles gastam CPU, não esperam. Com a matriz da validação já saturando a máquina (carga 23 em 16 núcleos, cada fatia de `internal/pose` levando ~350 s em vez de ~120 s sozinha), paralelizar mais não ajuda; cortar trabalho ajuda. A exceção é `TestTheNonGitInstallLockFollowsThePhysicalDirectory`, que espera 30 s pelo prazo do lock.
- A ideia é aposentar os scripts do operador (`verify_push.sh`, cadeias) em favor dos verbos nativos (`pose publish`, `pose fixes publish`, `pose review batch`). Por isso, os ganhos ficam nos verbos.

### Constraints

O reaproveitamento continua exigindo o mesmo motor, a mesma matriz e o mesmo modo. Um motor de código diferente nunca passa por igual. A leitura de uma spec continua recusando duas specs com o mesmo slug e continua vendo uma spec mudada no disco. Nenhum teste perde o que verifica.

### Non-goals

Mudar a matriz da validação ou as fatias da suíte. Paralelizar testes dentro de um pacote: a matriz já ocupa os núcleos, e `t.Setenv`, `os.Chdir` e os ganchos globais dos testes o impedem sem uma refatoração que esta spec não justifica. Aposentar os scripts do operador, que é trabalho de outra spec.

## 2. Requirements

- R1: No Linux, a identidade do motor que valida é a versão mais o sha256 do executável em execução, lido por `/proc/self/exe`. Dois executáveis com os mesmos bytes têm a mesma identidade, e um executável de código diferente nunca tem. Fora do Linux, ou quando o executável não pode ser lido, vale a identidade anterior (versão mais o commit), e uma versão de desenvolvimento sem commit gravado não é comparável: a validação dela roda inteira (D1).
- R2: Num repositório que contém o motor, o `pose publish` (e o `pose fixes publish`, que roda a mesma sequência) monta o motor com `-trimpath -buildvcs=false`. O mesmo código-fonte dá os mesmos bytes, seja qual for a pasta da montagem.
- R3: Num repositório que contém o motor, o `pose review batch prepare` valida a cabeça do lote com o motor montado dessa cabeça, da mesma forma que o publish, e não com o binário que o operador rodou. No Linux, a validação que o publish guardou serve de base ao carry sempre que o código do motor não mudou entre as duas cabeças; fora dele, a validação roda inteira (D1).
- R4: (retirado) A leitura do catálogo inteiro por `GetSpec` fica com a spec `pose-spec-catalogue-indexed-by-identity` (R1, R2). Ligar o snapshot por operação que o motor já tem, na preparação e na verificação de bundles, rendeu 4% nos 25 testes mais caros (179 s para 171 s), porque as visões de governança internas descartam o snapshot a cada troca; a mudança foi desfeita.
- R5: Um teste não espera um prazo de produção para provar uma recusa. Um prazo de lock ou de espera que um teste exerce é encurtado para esse teste.
- R6: Com `--carry`, um módulo de criticidade alta ou crítica sem mudança desde o resultado herdado herda esse resultado, que rodou as mesmas checagens sobre os mesmos arquivos com o mesmo motor, em vez de rodar de novo; uma mudança nele, ou no que ele depende, ainda o faz rodar, e o `--changed-from` sem carry continua rodando-o sempre. Um módulo que declara uma dependência capaz de alcançar um registro administrativo (o registro, um diretório que o contém ou um que o envolve) roda em todo carry, e seus dependentes com ele, porque a limpeza da validação base deixa esses registros de fora (rodadas 51 e 52). Decidido pelo mantenedor em 2026-12-15.

## 3. Technical Plan

R1 muda `engineIdentityFrom`/`validationEngineIdentity` em `validate_carry.go`. O sha256 do executável é calculado uma vez por processo. O carry compara as identidades como hoje.

R2 e R3 usam um helper único de montagem do motor (`go build -trimpath -buildvcs=false -o <bin> ./cmd/pose`), chamado pelo publish e pelo prepare. No prepare, a validação passa a rodar como subprocesso desse binário, com os mesmos argumentos de hoje. Fora de um repositório que contém o motor, nada muda.

R4 foi medido e retirado; ver o requisito.

R5 começa pelos testes cuja duração vem de esperar um prazo. Hoje só há um com mais de 5 s nessa condição.

### Artifacts
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/publish.go
- modified: pose-mcp/internal/cli/review_batch.go
- created: pose-mcp/internal/cli/engine_build.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- modified: pose-mcp/internal/cli/install_round20_test.go
- modified: docs-site/docs/cli.md
- created: .pose/starts/pose-validation-and-review-cost-less.json
- created: pose-mcp/internal/cli/validation_cost_test.go
- modified: pose-mcp/internal/cli/publish_test.go
- modified: pose-mcp/internal/cli/validate_engine_identity_test.go
- modified: pose-mcp/internal/cli/validate_scope.go
- modified: pose-mcp/internal/pose/material_binding.go
- created: pose-mcp/internal/pose/material_binding_round52_test.go
- modified: pose-mcp/internal/cli/validate_carry_test.go
- modified: docs-site/docs/monorepo-recipes.md

### Delivery targets
- capability:validation-and-review-cost-less module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/validate_carry.go

## 5. Decisions
- D1: O carry entre montagens do motor vale só no Linux. Lá o `/proc/self/exe` nomeia a imagem em execução sem dúvida; no macOS e no Windows nenhum arquivo a nomeia sem uma corrida entre o exec e a leitura (rodadas 47 a 49), e a prova completa pediria APIs nativas que não são testadas aqui. Uma versão de desenvolvimento nessas plataformas não é comparável e valida inteira: fica correto e mais lento. Decidido pelo mantenedor em 2026-12-15 (rodada 49, N1).

## 6. Validation

### Strategy

Cada requisito tem um teste que falha sem a mudança e um mutante morto. Os tempos são medidos de novo depois da mudança: a validação do prepare, o selo dos escopos e a suíte.

### Requirement trace
- R1 [satisfied] test:TestTheEngineIdentityIsTheExecutablesDigest test:TestEngineIdentityRefusesModifiedBuilds
- R2 [satisfied] test:TestPublishBuildsTheEngineReproducibly
- R3 [satisfied] test:TestAPrepareValidatesWithTheEngineOfTheBatchHead
- R4 [withdrawn: measured at 4%; the whole-catalogue read belongs to spec pose-spec-catalogue-indexed-by-identity R1 and R2]
- R5 [satisfied] test:TestTheNonGitInstallLockFollowsThePhysicalDirectory
- R6 [satisfied] test:TestCarryLetsAnUnchangedCriticalModuleInherit test:TestCarryNeverInheritsForAModuleReadingAnAdministrativeRecord test:TestCarryRunsReadersOfAnAdministrativeDirectoryAndTheirDependents test:TestADependencyMayHoldAnAdministrativeRecord test:TestCarryLetsAReaderOfTheMatrixInherit test:TestOnlyTheActiveMatrixIsExempt

## 7. Final Report

### Execution log
- 2026-12-15: medido o custo da suíte e do prepare; spec escrita a pedido do mantenedor ("siga com tudo isso primeiro antes de iniciar a próxima rodada"; as melhorias entram nos verbos nativos, não nos scripts)

- 2026-12-15: R1–R3 e R5 implementados; mutantes r1a, r1b, r2 e r3 mortos (R5 não tem mutante que falhe: o teste só ficaria lento). Medido: o mesmo commit montado com -trimpath -buildvcs=false no clone e no worktree do dev dá o mesmo sha256; o teste do lock caiu de 30 s para 0,31 s. R4 medido e retirado (4%), a cargo de pose-spec-catalogue-indexed-by-identity.
- 2026-12-15: medido o check (11:54 com 14 workers, 11:14 com 8); follow-up aberto; scripts do operador aposentados em favor de pose fixes/publish/commit/review batch
- 2026-12-15: rodada 46 F1 (hash via /proc/self/exe; fora do Linux cai na build info) e F2 (sem build info, versão de desenvolvimento não compara); mutantes c46f1/c46f2 mortos
- 2026-12-15: rodada 46 F5 (teste passa com TMPDIR contendo espaço)
- 2026-12-15: R6 (decisão do mantenedor): com --carry, módulo de criticidade alta/crítica sem mudança herda; --changed-from sem carry segue rodando sempre; mutantes r6a/r6b mortos
- 2026-12-15: rodada 47 N1: no macOS e Windows o executável é aberto na inicialização e o digest lido pelo handle; mutante n1a morto, n1b equivalente; execução fora do Linux não observada
- 2026-12-15: follow-up aberto: publish com validate falho não nomeia a checagem
- 2026-12-15: rodada 48 N1 (pose.exe no Windows, em publish e prepare) e N2 (imagem segurada com ctime/criação no início do processo ou depois é recusada; macOS via kern.proc.pid, Windows via GetProcessTimes); mutantes n1w/n2a/n2b mortos; execução fora do Linux não observada
- 2026-12-15: rodada 48 N7 (saída do build sem credencial nem controle; mutante n7 morto), N3 (o teste não renomeia arquivo aberto no Windows) e N8 (resumo da receita de monorepo)
- 2026-12-15: rodada 49 N1, decisão do mantenedor 'Só Linux' (D1): removida a imagem aberta no início (held_image_*), R1/R3 dizem que o carry entre montagens é só no Linux
- 2026-12-15: follow-up aberto: pose commit recusa caminho apagado
- 2026-12-15: rodada 50 N1 (artefatos held_image_* retirados da lista; artifact-check --strict rc=0), N2 (dependência declarada sobre registro administrativo não é excluída; mutante n2w morto) e N6 (cli.md diz Linux-only)
- 2026-12-15: rodada 51 N1: dependência declarada em registro administrativo seleciona o módulo no carry; R6 atualizado; mutante n1c morto
- 2026-12-15: rodada 52 N1 (dependência em diretório que contém ou envolve registro administrativo) e N2 (dependentes semeados antes da propagação transitiva); N9 (monorepo-recipes); mutantes m0, m1, m3, m4 e a troca de ordem mortos
- 2026-12-15: rodada 53 N1: MayHoldAdministrativeRecord lê o caminho do layout 2 pelo layout 1 e conta diretórios do layout 2 que envolvem registros e famílias review-*; mutantes k1, k2, k4 mortos, k3 equivalente
- 2026-12-15: rodada 54 N1 (a matriz material não força rerun; teste de herança com mesmo head) e N8 (binário do lote em caminho absoluto sob TMPDIR relativo); mutantes j1, j2 mortos
- 2026-12-15: rodada 55 N1 (exceção só para a matriz no lugar do layout ativo; mutantes e1, e2 mortos), N8 (publish usa engineBinaryPath absoluto) e N9 (teste de identidade aceita /proc/self/exe ilegível)

### Follow-ups
- [open] `pose commit` and `pose fixes commit` refuse a path that was deleted (git add fails on the missing pathspec), so a removal must be committed by hand with the trailer; seen 2026-12-15 removing held_image_*.go. Waits because the commit verb's path handling is its own change: a deleted tracked path should be staged with `git rm --cached` or `git add -A -- path`.
- [open] A `pose publish` whose validate step fails prints only the counts (243 pass, 1 fail) and removes its isolated checkout, so the failing check and its output are lost; seen 2026-12-15 on round 47, where finding it took a second full validation. Waits because the publish output format is shared with `pose fixes publish` and needs its own change: print each failed check id and the tail of its output before the step error.
- [open] `pose check --strict` takes about 11–12 min on pose-dist with 14 workers and with 8 alike (measured 2026-12-15: 11:54 and 11:14), so the worker count is not the cause; inside `pose publish`, which checks in a freshly made isolated checkout, it took about 23 min, probably because that checkout starts without the instance caches. Waits because it needs its own profile of the check and a decision on what an isolated checkout may reuse; it is the check part of the Phase B memory and performance work.
