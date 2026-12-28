[English](README.md) | **Português (Brasil)**

> Tradução do [README.md](README.md) canônico (inglês). Em caso de
> divergência, a versão em inglês prevalece.

<div align="center">

<img src="docs-site/docs/assets/logo.svg" alt="Logo do POSE" width="128">

# POSE — Project Operating Standard for Engineering

**Da intenção à evidência.**

[![Release](https://img.shields.io/github/v/release/oseiaspereira88/pose?label=release&color=009688)](https://github.com/oseiaspereira88/pose/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/oseiaspereira88/pose/ci.yml?label=CI)](https://github.com/oseiaspereira88/pose/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/oseiaspereira88/pose?label=license)](LICENSE)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-lightgrey)
[![Docs](https://img.shields.io/badge/docs-online-009688)](https://docs.harne8.com/POSE/)

</div>

**O POSE é um framework open source de governança de engenharia de software.**
Pessoas, agentes de IA e CI seguem as mesmas regras para iniciar uma mudança,
escolher as verificações e reunir as evidências exigidas para concluir a entrega.
As regras e decisões ficam no Git, junto ao código. Quem assume a tarefa consegue
retomar o trabalho mesmo depois que a sessão do agente termina.

Vai retomar uma mudança? Comece pelas [decisões pendentes](docs-site/docs/operate.md#see-what-is-owed).
Quer conferir o que a CI cobre? Consulte a [matriz de validação](docs-site/docs/concepts.md#validation-matrix).
Vai planejar uma funcionalidade? Use **Spec-Driven Development (SDD)** para
transformar o pedido em requisitos verificáveis.

O POSE roda localmente com um binário Go sob licença Apache-2.0, as ferramentas
do projeto e o agente da sua escolha. Dispensa conta no Harne8.

[Primeira instalação](#quickstart) · [Uso diário](#escolha-o-fluxo-de-trabalho) ·
[Conectar um agente](docs-site/docs/mcp.md) · [Desbloquear uma entrega](docs-site/docs/troubleshooting.md)

## Por que o POSE

**O teste da exportação CSV passou. O arquivo deve incluir clientes inativos?**

No [exemplo guiado](docs-site/docs/quickstart.md), o agente registra essa
pergunta para quem mantém o projeto. O POSE bloqueia o fechamento até que essa
pessoa assine a resposta. Em seguida, aponta uma segunda pendência. Falta ligar
o teste que passou ao requisito `R1`.

Vincule `R1` a `TestCustomerExportWritesCSV` e consulte o plano de fechamento
de novo. Se a política exigir revisão sobre evidências seladas, ainda cabe ao
revisor avaliar a mudança. Quem retomar a tarefa pode conferir quem decidiu,
o que o teste cobriu e qual aprovação ainda falta.

O teste verifica a formatação de dois valores recebidos. Para conferir a
seleção de clientes, o revisor precisa de evidências sobre o código que monta
a lista. [Conheça a visão do produto e avalie a adoção](POSE-PRODUCT-VISION-AND-POSITIONING.md).

## Escolha o fluxo de trabalho

**Projeto novo?** [Instale a versão publicada](#quickstart) e acompanhe uma
spec até o fechamento. **Projeto existente?** Rode `pose version`,
`pose setup --no-input` e `pose state --attention`. Confira a
[política ativa](docs-site/docs/operate.md) e restaure fontes ausentes antes
de concluir que a fila está vazia.

A [versão publicada de referência](docs-site/docs/command-compatibility.md)
revisa e fecha cada spec individualmente. Na **branch de desenvolvimento**,
rode `pose settings` para ver os valores efetivos, a origem de cada um e a
proposta de revisão, quando houver. O próprio POSE usa `deferred` neste
repositório. Instalações novas começam em `full`.

| Quando você quer revisar? | Configuração na branch de desenvolvimento | Próximo passo |
|---|---|---|
| Assim que terminar a implementação de cada spec | `gates.mode = full` | [Fechar a spec](#full) |
| Depois, com evidências próprias para cada spec | `gates.mode = deferred` e `review.deferred_mode = per-spec` | [Revisar a fila individualmente](#deferred-per-spec) |
| Depois, com uma validação das mudanças reunidas | `gates.mode = deferred` e `review.deferred_mode = batch` | [Revisar em lote](#deferred-batch) |
| Decidir ao ver a fila | `gates.mode = deferred` e `review.deferred_mode = auto` (padrão) | [Confirmar a proposta](#deferred-auto) |

O [início do trabalho](#uso-diário-na-branch-de-desenvolvimento) é comum aos
dois modos. [Entenda como a fila funciona](#deferred) antes de adiar uma revisão.
Em ambos, você pode [implementar specs independentes em paralelo](#trabalho-em-paralelo).

## Quickstart

Use Git e um checkout descartável com um commit inicial. Se já existe
`.pose/`, pare aqui e consulte o [guia de atualização](docs-site/docs/upgrade.md).
A release fixada usa layout 1. A branch de desenvolvimento já instala layout 2.
O script da release pode forçar uma reinstalação e substituir notas locais.

<details>
<summary><strong>Linux e macOS · binário com checksum</strong></summary>

O bloco Bash baixa em uma pasta temporária e substitui `~/.local/bin/pose`
após verificar a integridade. Para autenticar a origem antes da instalação,
siga [SECURITY.md](SECURITY.md#verifying-a-release).

```bash
(
  set -eu
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  cd "$tmp"
  V=7.4.1
  base="https://github.com/oseiaspereira88/pose/releases/download/v${V}"
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) exit 1 ;;
  esac
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  asset="pose_${V}_${os}_${arch}.tar.gz"
  curl -fsSLO "$base/$asset"
  curl -fsSLO "$base/checksums.txt"
  want="$(awk -v n="$asset" '$2 == n {print $1}' checksums.txt)"
  if [ "$os" = darwin ]; then
    got="$(shasum -a 256 "$asset")"
  else
    got="$(sha256sum "$asset")"
  fi
  [ "$want" = "${got%% *}" ] || exit 1
  tar -xzf "$asset" pose
  mkdir -p "$HOME/.local/bin"
  install -m 0755 pose "$HOME/.local/bin/pose"
)
```

</details>

<details>
<summary><strong>Windows · PowerShell (amd64)</strong></summary>

```powershell
$ErrorActionPreference = "Stop"
$V = "7.4.1"
$asset = "pose_${V}_windows_amd64.zip"
$base = "https://github.com/oseiaspereira88/pose/releases/download/v$V"
$tmp = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))
$zip = Join-Path $tmp $asset
$sums = Join-Path $tmp "checksums.txt"
Invoke-WebRequest "$base/$asset" -OutFile $zip
Invoke-WebRequest "$base/checksums.txt" -OutFile $sums
$matchesForAsset = @(Get-Content $sums | Where-Object {
  ($_ -split '\s+', 2)[1] -ceq $asset
})
if ($matchesForAsset.Count -ne 1) { throw "Expected one checksum" }
$want = ($matchesForAsset[0] -split '\s+')[0]
if ((Get-FileHash $zip -Algorithm SHA256).Hash -ne $want) {
  throw "Checksum mismatch"
}
Expand-Archive $zip -DestinationPath $tmp
Join-Path $tmp "pose.exe"
```

</details>

Após o sucesso, coloque o diretório do executável no `PATH`. No Windows
ARM use `arm64` no nome do ZIP. Na raiz do laboratório novo, instale em
português. Os guias técnicos do site estão em inglês.

```bash
pose version
pose install . --locale pt-BR
pose setup
```

Siga o [tutorial](docs-site/docs/quickstart.md) para registrar identidade,
hooks e o commit de adoção. Depois crie o rascunho.

```bash
pose new-spec customer-export
pose suggest feature
pose lint-spec customer-export --ready-check
```

Espere `spec.ready=false` para o rascunho vazio. Neste laboratório da
**versão publicada**, siga o [tutorial](docs-site/docs/quickstart.md) para
preencher objetivo, requisito R1, artefatos e plano. Repita o lint, consulte
`pose start spec:customer-export` e aplique a prévia com `--apply --digest <digest>`. Registre o
início e a implementação em commits com `POSE-Spec: customer-export`. Rode
`pose validate --strict` e vincule R1 ao teste.

Consulte `pose close spec:customer-export --plan`. Resolva a decisão com uma
resposta assinada e rode `pose close spec:customer-export --apply --reviewer <id>`.
Na saída 3, quem revisa examina as evidências seladas e registra o julgamento.
Após a aprovação, rode `pose close spec:customer-export --resume`, confira
`done` e faça o commit da transição. O [capítulo 5](https://docs.harne8.com/POSE/quickstart/#chapter-5-the-exit-gate-review-and-close)
mostra as duas versões desse passo.

## Uso diário na branch de desenvolvimento

Os exemplos abaixo usam a **main**. Confira a [compatibilidade dos comandos](docs-site/docs/command-compatibility.md)
e substitua os valores entre sinais de menor e maior pelos do seu projeto.

```mermaid
flowchart TD
  I[Implementar, testar e fazer commit] --> M{gates.mode}
  M -->|full| F[Validar e revisar a spec]
  M -->|deferred| Q[Manter em andamento até a revisão]
  Q -->|per-spec| F
  Q -->|batch| B[Validar o conjunto e revisar por grupo]
  F --> V{Spec aprovada e pronta para fechar?}
  B --> V
  V -->|Sim| C[Fechar a spec]
  V -->|Não| R[Resolver pendências ou completar evidências]
```

1. **Escolha o escopo.** Consulte [AGENTS.md](AGENTS.md) e `pose suggest feature`.
   Para uma correção ligada a uma spec em andamento, reutilize a spec.
   Mudanças de requisito ou contrato público exigem spec. Para um pequeno
   ajuste independente, rode os checks e faça um commit comum. Se já há um
   diff, `pose suggest --changes` ajuda a decidir. Nunca reutilize o trailer
   de uma spec fechada.
2. **Inicie a spec.** Para trabalho novo, rode `pose new-spec customer-export`.
   Defina R1, o plano e os arquivos. Rode `pose lint-spec customer-export --ready-check`
   e confira `pose start spec:customer-export`. Quando a prévia indicar que
   pode começar, rode `pose start spec:customer-export --apply --digest <digest>`
   e faça o commit do início. Se a spec já estiver `in-progress`, retome pelo
   registro de execução.
3. **Implemente e verifique.** Rode os testes afetados, vincule R1 ao teste e
   faça o commit. No exemplo do CSV, use
   `pose commit --spec customer-export -m "Exportar clientes" --log "Implementei o CSV" svc/export.go svc/export_test.go`.
   O POSE inclui a spec, atualiza a lista de artefatos e adiciona o trailer.
   Confira a atribuição com `pose artifact-check --spec customer-export --strict`.
4. **Verifique quem precisa decidir.** Consulte `pose state --attention`.
   Registre perguntas para o responsável com [pedidos de ação](docs-site/docs/operate.md#see-what-is-owed).
   Resolva os bloqueios da fase atual e siga o modo ativo abaixo.

### Full

**Revise cada spec ao terminar a implementação.** Se `audit-download` depende
de `customer-export`, conclua a exportação antes de iniciar o download. O
trabalho independente pode avançar em paralelo. Valide a exportação e examine
o plano.

```bash
pose validate --strict
pose close spec:customer-export --plan
```

- Se aparecer `governance read view is unknown`, consulte `--plan --json`.
  Se o índice estiver desatualizado, [regenere o índice e faça o commit](docs-site/docs/troubleshooting.md#stale-index-before-closeout)
  antes de conferir o plano novamente.
- Complete as evidências pendentes. Aplique o plano com
  `pose close spec:customer-export --apply --reviewer <id>`. Se o plano
  parar para julgamento, encaminhe as evidências seladas a um revisor apto.
  Uma pessoa pode atestar a revisão. Você também pode [delegar a revisão](docs-site/docs/review-and-trust.md#delegate-a-review)
  conforme a política de independência do projeto.
- Após a aprovação, faça um commit separado dos registros de revisão sob
  um escopo autorizado. Para retomar um plano pausado, rode
  `pose close spec:customer-export --resume`. Se os registros ainda aguardam
  commit, acrescente `--commit-records <slug-da-revisao>` ao comando de
  retomada usando **outra spec aberta** que acompanhe a revisão.
- Confira `status: done`, atualize o índice e faça o commit da transição
  como no [tutorial](docs-site/docs/quickstart.md). Se houver pedido de
  mudança, corrija o problema, renove as evidências e submeta a nova versão
  à revisão antes de tentar fechar novamente.

### Deferred

**Faça o commit da implementação e mantenha a spec em `in-progress`.**
Se as únicas dependências que impedem o início de `audit-download` forem
specs já em `in-progress`, `pose start` pode permitir o início e registrar
essas pendências. Verifique na prévia se há outros bloqueios.

Execute as verificações de cada mudança à medida que avança. A revisão final
e o fechamento podem esperar. Deixe no registro de execução o que falta para
outra pessoa ou agente retomar. Consulte `pose specs --status in-progress` e
`pose settings`. A contagem inclui trabalho ainda em execução. Acima de
`gates.batch_ceiling` (padrão 5), `pose check` avisa que é hora de revisar.
O aviso não dispara a revisão nem bloqueia o trabalho.

Para mudar o modo da instância, confira `pose settings set gates.mode deferred`,
revise a proposta, repita com `--apply` e faça o commit da configuração.
Use `full` para voltar. Para escolher como revisar, confira
`pose settings set review.deferred_mode per-spec` e siga o mesmo procedimento.
As opções abaixo só se aplicam a `deferred`.

#### Deferred auto

Leia a proposta de `pose settings`. Com uma spec em espera, o POSE sugere
`per-spec`. Com duas ou mais, sugere `batch`. Peça a confirmação da pessoa
responsável antes de delegar. Confira quais specs estão prontas para revisão.

#### Deferred per-spec

Retome uma spec por vez. Valide as mudanças daquela spec e siga os
[passos de revisão e fechamento do modo full](#full). A revisão delegada
usa o commit selado da própria spec. Retome a próxima com evidências próprias.

#### Deferred batch

Use um agente de revisão configurado e uma branch com as mudanças já
commitadas. Confira os vínculos entre requisitos e evidências de todas as
specs `in-progress`. Escolha uma spec aberta separada para os commits do
lote. **A spec indicada em `--trailer` fica fora da revisão do lote.**

1. Rode `pose review batch prepare --trailer <slug-do-lote> --lead <vendor/model>`
   com a identidade de quem implementou. O POSE cria uma worktree, valida
   as mudanças reunidas na branch e sela as evidências de cada escopo elegível.
2. Confira `pose review batch status` e rode `pose review batch run` para
   revisar os grupos. Após uma interrupção, consulte `status` novamente.
   Siga `review_batch.next_action` para aguardar, retomar ou fazer a triagem.
3. Decida cada pendência com
   `pose review batch triage <slug> <follow-up> fix --reason "<motivo>"`.
   Use `fix` para corrigir e revisar de novo. Para adiar, troque `fix` por
   `wait` e justifique a decisão para aquele item. Cada spec aprovada fecha
   quando cumpre os critérios.
4. Quando o estado permitir, rode `pose review batch finish` para integrar
   os registros à branch de origem e remover a worktree. Confira quais specs
   continuam abertas. Faça as correções sob as respectivas specs e submeta-as
   a uma nova rodada.

### Após a revisão

Em ambos os modos, rode `pose check --strict` e `pose followups --open`.
Uma spec aprovada pode fechar antes de uma dependência. O POSE registra a
pendência e a sinaliza até a resolução. Consulte o [guia de dependências e retomada](docs-site/docs/review-and-trust.md#delivery-modes).

Se o projeto publica pelo POSE, confira `pose publish --dry-run`. A execução
sem essa opção roda as verificações e envia a branch atual ao remoto.
A branch pode ser publicada com specs adiadas em aberto. Informe quais
specs foram de fato concluídas.

### Trabalho em paralelo

Escolha o paralelismo independentemente do momento da revisão.
`pose specs parallel-plan` agrupa specs independentes sem sobreposição de
arquivos. O padrão de `work.max_parallel_specs` é 1. Faça o commit das specs,
consulte `pose specs worktree <slug>` e repita com `--apply`. Trabalhe em
cada checkout e integre as mudanças antes de revisar o conjunto.
`review.batch_parallel_groups` controla quantos grupos podem ser revisados
ao mesmo tempo. Veja as [configurações](docs-site/docs/settings.md).

## Traga specs de outra ferramenta SDD

Já usa outro formato SDD?

```bash
pose import spec-kit .specify/specs --dry-run
pose import openspec openspec/changes/add-2fa --dry-run
```

O importador valida o lote completo antes de escrever, rejeita symlinks,
nunca sobrescreve uma spec existente e reporta tudo que ainda precisa de
curadoria humana.

Veja [`examples/brownfield-kits/`](examples/brownfield-kits/) para
jornadas de adoção reais e executáveis — adoção direta, importação do Spec
Kit e importação do OpenSpec — cada uma com um guia progressivo de
visibilidade até gate bloqueante e uma história de rollback, exercitadas de
ponta a ponta pela suíte de testes.

## O que você pode verificar

Os comandos abaixo acompanham a branch de desenvolvimento. Confira a
[compatibilidade com a versão instalada](docs-site/docs/command-compatibility.md).

| Pergunta | Onde consultar |
|---|---|
| A spec está pronta para começar? | `pose lint-spec <slug> --ready-check` |
| Quem precisa decidir ou agir? | `pose state --attention` |
| Qual fluxo e quais skills se aplicam a uma funcionalidade? | `pose suggest feature` |
| As verificações configuradas passam? | `pose validate --strict` |
| As evidências seladas estão atuais e a revisão terminou? | `pose review verify <bundle-id>` |
| O que ficou para quem retomar o trabalho? | `pose followups --open` e registros de transição em `.pose/knowledge/` |
| Como usamos as ferramentas e com que frequência publicamos em produção? | `pose usage` para uso das ferramentas e `pose dora-metrics` para eventos de entrega registrados |

## O que vem na caixa

Caminhos do layout 2 em desenvolvimento. [Consulte o mapa por versão](docs-site/docs/upgrade.md).

| Caminho ou componente | Propósito                                                                                        |
|-----------------------|--------------------------------------------------------------------------------------------------|
| binário `pose`        | CLI nativa, instalador, gates, relatórios, métricas, housekeeping e MCP                          |
| `.pose/project/specs/`        | Contratos vivos de feature com ciclo de vida e dependências                                      |
| `.pose/governance/workflows/`    | Procedimentos para feature, bugfix, review, refactor, docs, recorrência, release e UI surfaces   |
| `.pose/governance/rules/`        | Regras de segurança, evidência e conhecimento e extensões instaladas por stack         |
| `.agents/skills/`     | Agent Skills portáveis; links compatíveis com Claude são instalados                         |
| `.pose/project/roadmaps/`     | Roadmaps governados com DAGs de milestones e readiness                                           |
| `.pose/knowledge/`    | Handoffs, notas e decision logs governados por TTL                                               |
| `.pose/knowledge/reports/`      | Evidência versionável e histórico JSONL append-only                                              |
| `.pose/index/`      | Projeções de repositório, módulo, tarefa, spec-graph e roadmap                                   |
| `pose serve-mcp`      | Ferramentas de governança POSE e reporters opcionais do Conductor via stdio ou Streamable HTTP      |
| `mcp-enforce/`        | Identidade opcional por projeto/execução, decisões OPA e auditoria                               |
| `pose-action/`        | Adaptador de GitHub Action para gates determinísticos                                            |

Leia a [arquitetura técnica](docs-site/docs/architecture.md) para cada
componente e mecanismo. Leia a
[avaliação de capacidade](docs-site/docs/capability-assessment.md) para a
maturidade atual e lacunas frente ao estado da arte. Os
[roadmaps de produto](docs-site/docs/product-roadmaps.md) governados
convertem essas descobertas em roadmaps, specs de implementação e gates de
release conscientes de dependências, acompanhados em `.pose/project/roadmaps/` e
`.pose/project/specs/`.

Para distinguir publicação, recurso da branch e piloto, consulte o
[relatório de entrega e adoção](.pose/knowledge/reports/pose-current-delivery-adoption-and-planning.md).

## Release mais recente

Consulte a página de [Releases](https://github.com/oseiaspereira88/pose/releases)
para as notas atuais e os artefatos verificados. As notas por ciclo ficam em
[`.pose/project/changelogs/`](.pose/project/changelogs/).

## Quando adotar o POSE

Escolha uma mudança que costuma travar ao passar de um agente para um revisor.
Peça a alguém da equipe que localize a decisão, repita a verificação e
identifique a próxima ação sem ler a conversa. Compare o tempo economizado
com o esforço de manter as verificações e as regras de aprovação em dia.
Em um experimento pontual, esse esforço pode superar o benefício.

[Guia de adoção em inglês](docs-site/docs/product-vision.md) · [Visão e posicionamento do produto](POSE-PRODUCT-VISION-AND-POSITIONING.md)

## Como usar SDD com o POSE

Continue usando SDD para descrever o resultado desejado. Se já tem specs no
Spec Kit ou no OpenSpec, [importe e revise os documentos](#traga-specs-de-outra-ferramenta-sdd).
A partir da adoção, o POSE passa a gerir os IDs dos requisitos, as dependências,
a prontidão e o fechamento dessas specs. Mantenha uma única fonte oficial para
esse ciclo. A importação é unidirecional. A escolha de editor, modelos, agentes
e provedor de CI continua com a equipe.

## Como o POSE se compara

Use a tabela para identificar onde cada ferramenta entra no processo de entrega.

| Solução                                                                                    | Força principal                                                                         | Distinção do POSE                                                                                                                   |
|--------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------|
| [GitHub Spec Kit](https://github.com/github/spec-kit/blob/main/docs/reference/overview.md) | Ciclo de vida SDD rico com integrações de agentes, extensões, presets, workflows e bundles | O POSE enfatiza a governança pós-planejamento em todo o repositório: gates de entrada/saída, evidência de validação, recorrência e conhecimento com expiração |
| [OpenSpec](https://github.com/Fission-AI/OpenSpec)                                         | Propostas de mudança brownfield leves e neutras a agente, deltas e fluxo archive-to-source | O POSE adiciona gates de entrega determinísticos, validação consciente de módulo, follow-ups governados, histórico operacional e readiness de portfólio |
| [Kiro](https://aws.amazon.com/documentation-overview/kiro/)                                | Serviço agêntico integrado com specs, steering e event hooks                            | O POSE mantém a política no Git entre editores e modelos                                                               |
| [Backstage](https://backstage.io/docs/features/software-catalog/)                          | Catálogo organizacional de software, templates e portal de desenvolvimento              | O POSE governa a execução dentro de cada repositório e pode alimentar um portal/control plane                                       |
| Orquestradores de CI                                                                       | Executam pipelines e exibem resultados de jobs                                          | O POSE decide a trilha aplicável, normaliza severidade e preserva evidência como dado de produto governado                          |
| Issue trackers                                                                             | Coordenam pessoas, status e trabalho de portfólio                                       | O POSE torna o contrato de engenharia e os critérios de aceite executáveis ao lado do código                                        |

## POSE e Harne8

**Use o POSE de forma independente** para governar a entrega no Git. Também é
possível [trabalhar entre projetos](docs-site/docs/multiple-projects.md)
preservando a autoridade de cada um. Quem mantém o projeto pode assinar uma
decisão localmente com uma chave SSH cadastrada e o POSE pode verificar a
assinatura offline.

**O Harne8 é opcional.** A plataforma usa o POSE para governança e reúne
orquestração de tarefas (Conductor), execução gerenciada (Harness) e contexto
do código (GraphForge) para equipes que operam em vários repositórios.

## Adote progressivamente

1. **Observe uma mudança real.** Execute as verificações em modo tolerante e
   compare os resultados com os das verificações que a equipe já executa.
2. **Ajuste as regras.** Atualize os metadados dos módulos e a matriz de
   validação. Faça a CI bloquear a entrega quando a verificação identificar
   um problema de forma confiável e a equipe souber como resolvê-lo.
3. **Combine a revisão.** Defina quem pode aprovar e quando exigir um parecer
   independente. Mantenha a revisão individual imediata se houver revisores
   disponíveis assim que cada spec ficar pronta.
4. **Aprenda com o resultado.** Avalie as pendências e procure falhas
   recorrentes. Se a fila crescer e você usar a branch de desenvolvimento,
   [compare os modos de entrega](#escolha-o-fluxo-de-trabalho). Mesmo com
   revisão adiada, é possível avaliar cada spec separadamente.

Conecte [clientes MCP](docs-site/docs/mcp.md) ou o Harne8 quando for útil.
As regras e decisões do projeto continuam no Git.

Equipes que usam pre-commit.com podem habilitar `pose-check`, `pose-lint-spec`
e `pose-history-check`. Veja o [guia de CI](docs-site/docs/ci.md), a
[referência da CLI](docs-site/docs/cli.md) e o
[docs site](https://docs.harne8.com/POSE/) para o restante.

## Segurança e privacidade

- Gates estruturais rodam localmente. Revise os comandos da matriz e as integrações configuradas, que podem acessar a rede.
- Telemetria é desabilitada por padrão e não há endpoint de coleta embutido.
- Caminhos de importação e de módulo são confinados à raiz do projeto.
- Validação usa arrays estruturados de programa/argumentos; comandos shell
  legados são rejeitados.
- Conhecimento restrito é excluído das leituras MCP.
- Política MCP baseada em OPA falha fechada em erros de avaliação.
- Trabalho que modifica o repositório permanece responsabilidade do sandbox
  de execução, e não uma superfície geral de escrita MCP.

Veja [SECURITY.md](SECURITY.md) para reportar vulnerabilidades.

## Fronteira atual do produto

A evidência cobre o escopo das verificações executadas. Cabe a quem revisa
julgar se a cobertura é suficiente. Roadmaps representam dependências e
prontidão. A capacidade da equipe exige avaliação própria. As [métricas
DORA](docs-site/docs/analytics.md) exigem eventos explícitos de implantação
e incidentes. O fechamento de uma spec, por si só, nada diz sobre produção.

Consulte a [avaliação de capacidades](docs-site/docs/capability-assessment.md)
para conhecer o alcance e os limites de cada mecanismo.

## Licença

Apache-2.0 — veja [LICENSE](LICENSE) e [NOTICE](NOTICE).

Contribuições são bem-vindas: veja [CONTRIBUTING.md](CONTRIBUTING.md).

O POSE é open source sob Apache-2.0 e é desenvolvido abertamente como projeto
independente. Ele também move o modelo de governança usado pelo **Harne8**.
