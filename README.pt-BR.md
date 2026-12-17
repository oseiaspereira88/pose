[English](README.md) | **Português (Brasil)**

> Tradução do [README.md](README.md) canônico (inglês). Em caso de
> divergência, a versão em inglês prevalece.

<div align="center">

<img src="docs-site/docs/assets/logo.svg" alt="Logo do POSE" width="128">

# POSE — Project Operating Standard for Engineering

**Transforme a engenharia assistida por IA em um sistema de entrega
pertencente ao repositório e verificável por máquina.**

[![Release](https://img.shields.io/github/v/release/oseiaspereira88/pose?label=release&color=009688)](https://github.com/oseiaspereira88/pose/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/oseiaspereira88/pose/ci.yml?label=CI)](https://github.com/oseiaspereira88/pose/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/oseiaspereira88/pose?label=license)](LICENSE)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-lightgrey)
[![Docs](https://img.shields.io/badge/docs-online-009688)](https://docs.harne8.com/POSE/)

</div>

**Primeiro uso?** [Instale em um laboratório Git](#quickstart) e veja uma spec
vazia ser recusada. **Projeto existente?** [Confira a versão e a política](docs-site/docs/operate.md)
antes de atualizar. [Conecte seu agente](docs-site/docs/mcp.md) ou
[diagnostique uma entrega bloqueada](docs-site/docs/troubleshooting.md).

**Spec-Driven Development para entrega de software agêntica governada.**

O POSE é um framework open source de Spec-Driven Development para entrega de
software agêntica governada. Ele transforma especificações, política, execução,
evidência, follow-ups e conhecimento de engenharia em um sistema de entrega
versionado no repositório e verificável por máquina. Um único binário
Go nativo, Apache-2.0, local-first.

```mermaid
flowchart LR
  D[discover] --> S[specify] --> G[start] --> E[execute] --> P[prove] --> V[review] --> C[close] --> L[learn]
  L -. contexto versionado no repositório .-> D
```

Agentes de código são cada vez mais capazes de implementar o trabalho. O POSE
governa as condições em volta dele:

- o que está pronto para começar;
- quais requisitos e regras são autoritativos;
- qual workflow e quais checks se aplicam;
- qual evidência prova a conclusão;
- como o trabalho residual precisa ser tratado;
- qual conhecimento de engenharia deve sobreviver à sessão.

O repositório continua sendo a fonte da verdade enquanto agentes, modelos, IDEs
e provedores de CI mudam.

O POSE não é mais um agente de código, IDE ou quadro de projetos. Ele é o
contrato de engenharia contra o qual humanos, agentes e CI executam.

## Por que o POSE

O Spec-Driven Development melhorou o caminho da intenção até a implementação:
requisitos deixaram de viver apenas no prompt.

O POSE estende essa ideia para o resto da entrega. O mesmo contrato que define
o trabalho também determina quando ele está pronto para começar, quais regras
se aplicam, quais checks precisam passar, qual evidência comprova a entrega,
como o trabalho residual é tratado e o que deve ser lembrado no próximo ciclo.

Uma spec não é bem-sucedida só porque código foi gerado. O POSE aplica gates de
readiness antes da execução e de closeout depois dela, com checks nativos do
repositório e evidência versionada.

**O agente pode dizer que terminou. O POSE exige que o repositório consiga
provar.**

## Agent-neutral, autoritativo no lifecycle

O POSE funciona com diferentes agentes de código por instruções de repositório,
skills portáteis, CLI e MCP. Ele não escolhe seu agente, modelo ou editor.

O POSE é, ele próprio, um framework SDD. Quando adotado, ele passa a ser a
autoridade do lifecycle de especificação e entrega daquele repositório — IDs de
requisito, status, dependências, readiness, definição de pronto, closeout e
conhecimento.

Rodar um segundo framework SDD base sobre o mesmo lifecycle cria autoridades
concorrentes exatamente sobre esses artefatos. Por isso o modelo atual de
interoperabilidade favorece **migração em vez de posse concorrente**: trabalho
existente de Spec Kit e OpenSpec pode ser importado para o POSE, revisado e
então governado sob o lifecycle do POSE.

Agent-neutral não é o mesmo que neutro quanto a framework SDD. O POSE é neutro
sobre quem executa; ele não é neutro sobre quem é dono do lifecycle.

## O POSE atual

O POSE oferece configuração guiada, adoção explícita de capacidades, pendências
por ator e fase, respostas assinadas, emissores locais para review e briefs
derivados do bundle para revisão delegada. Cada versão e suas notas estão na
[página de releases](https://github.com/oseiaspereira88/pose/releases).

- [Operar a instância](docs-site/docs/operate.md): política efetiva e próximas ações.
- [Review e confiança](docs-site/docs/review-and-trust.md): evidência, julgamento e identidade.
- [Múltiplos projetos](docs-site/docs/multiple-projects.md): autoridade, federação e transferências.
- [Evolução e desenvolvimento](docs-site/docs/evolution.md): releases, melhorias pendentes e planos.

Os guias técnicos estão em inglês. Mudanças em `unreleased` não fazem parte da
versão mais recente; fragmentos de planejamento não comprovam implementação. A atualização
do binário não adota automaticamente todas as capacidades opcionais.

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

Espere `spec.ready=false`: o gate de entrada recusa uma spec vazia. Depois:

1. **Deixe a spec pronta.** Preencha Intent, R1 e Technical Plan no arquivo
   impresso e repita o lint até obter `spec.ready=true`.
2. **Inicie.** `pose start spec:customer-export` mostra uma prévia e uma
   digest. Revise a prévia e aplique exatamente ela com `--apply --digest <digest>`.
   A spec passa a `in-progress`, com uma linha de base registrada.
3. **Implemente e prove.** Faça cada commit com o trailer
   `POSE-Spec: customer-export`, rode `pose validate --strict` e ligue R1 ao
   teste que o comprova.
4. **Revise e feche.** `pose close spec:customer-export --apply --reviewer <id>` sela a
   evidência e para diante de um julgamento que não pode dar a si mesmo.
   Alguém além de quem implementou revisa o sujeito selado; depois,
   `pose close --resume` marca a spec como `done`.

O [tutorial](docs-site/docs/quickstart.md#chapter-5-the-exit-gate-review-and-close)
executa cada passo, inclusive as recusas. O lint sozinho não fecha a spec.

## Como o trabalho flui na branch de desenvolvimento

A release acima conduz uma spec por vez, com todos os gates por spec. A
branch de desenvolvimento, com a qual o próprio POSE é construído, acrescenta
o que permite aos agentes conduzir muitas specs enquanto as pessoas ficam com
os julgamentos. Estes comandos [não existem na release mais recente](docs-site/docs/command-compatibility.md).

```mermaid

flowchart LR
  P[planejar] --> I[implementar em paralelo] --> W[aguardar in-progress]
  W --> B[lote: validar e selar uma vez]
  B --> R[revisão independente por grupo] --> T[decidir cada follow-up]
  T -- fix --> I
  T -- wait --> C[fechar e registrar]

```

- **Faça commit sob a spec.** `pose commit --spec <slug> -m <mensagem> <caminho>...`
  grava o bloco de trailer de onde os change sets são lidos.
- **Revise com independência.** `pose review bundle <escopo> --seal` fixa o
  que é revisado; `pose delegate review <escopo>` entrega a outro agente,
  tentando primeiro outro vendor, depois outro modelo, até o piso que o seu
  `review.json` define (`review.independence_default`). Uma pessoa também
  pode atestar.
- **Adie os gates.** Com `pose settings set gates.mode deferred --apply`, as
  specs prontas aguardam em `in-progress` até `gates.batch_ceiling`, e o
  `pose check` avisa quando o lote venceu. `pose specs parallel-plan` escolhe
  specs independentes para implementar ao mesmo tempo, cada uma no seu
  `pose specs worktree <slug> --apply`.
- **Revise o lote.** `pose review batch prepare --trailer <slug> --lead <vendor/modelo>`
  valida e sela uma vez no topo do lote; `run` revisa os grupos que
  `pose review groups` propõe; `triage` registra `fix` ou `wait`, com motivo,
  para cada follow-up; e `finish` traz os registros para a branch. Uma
  aprovação fecha sozinha quando suas dependências estão `done`.
- **Pergunte, não adivinhe.** Uma decisão que só uma pessoa pode tomar vira
  uma `pose action`, que bloqueia o fechamento até essa pessoa assinar a
  resposta.
- **Use a máquina.** `machine.jobs` define quanto dela o `pose validate` usa;
  `pose cleanup` e `housekeeping.auto_cleanup` recolhem o que as execuções
  deixam em `TMPDIR`.

`pose settings` lista cada chave com seu valor e origem;
[Settings](docs-site/docs/settings.md) e [Review and trust](docs-site/docs/review-and-trust.md)
explicam cada uma.

### Traga specs de outra ferramenta SDD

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

## O que o diferencia

Ferramentas de IA aceleram a implementação, mas velocidade sozinha não
resolve os problemas sistêmicos que elas amplificam:

- requisitos ficam presos no histórico do chat;
- agentes recebem instruções inconsistentes;
- “done” é declarado sem evidência reproduzível;
- follow-ups desaparecem em prosa;
- as mesmas falhas são corrigidas repetidamente;
- contexto se perde quando o agente ou a sessão muda.

O POSE torna cada uma dessas preocupações um mecanismo explícito e
versionado.

| Diferencial                                   | O que o POSE faz                                                        | Mecanismo verificável                          |
|-----------------------------------------------|-------------------------------------------------------------------------|------------------------------------------------|
| **Governa a entrega, não apenas a geração**   | Conecta planejamento, execução, aceite e aprendizado                    | Specs + workflows + regras + evidência + histórico |
| **Gates de entrada e de saída**               | Recusa execução sem readiness e recusa done sem closeout                | `pose lint-spec --ready-check` / `--strict`    |
| **Usa verificações reais de engenharia**      | Executa os comandos nativos de test, lint, typecheck e build do repo    | `validation-matrix.json` + `pose validate`     |
| **Transforma evidência em memória**           | Armazena relatórios versionáveis e histórico append-only                | `.pose/knowledge/reports/` + `pose report`               |
| **Fecha o trabalho residual**                 | Exige uma disposição para cada follow-up                                | `pose followups` + vocabulário de closeout     |
| **Escala falhas sistêmicas**                  | Detecta falhas recorrentes de tarefa e roteia a correção estrutural     | `pose recurrence-check` + workflow de escalonamento |
| **Preserva o contexto operacional**           | Dá dono, sensibilidade e TTL a handoffs e decisões                      | `.pose/knowledge/` + `knowledge-check`         |
| **Planeja a partir de dependências**          | Valida DAGs de specs e milestones e calcula readiness                   | `depends_on`, roadmaps, `pose_spec_readiness`  |
| **Revisa um sujeito imutável**                | Separa o bundle selado de sua atestação e auto-descarta critérios validados pelo CI | `pose review bundle` / `auto-attest` / `verify` |
| **Mantém o revisor independente**             | Encaminha a revisão a outro vendor ou modelo que não o da implementação | `pose delegate review` + piso do `review.json` |
| **Escala os gates para muitas specs**         | Valida e sela uma vez por lote, depois revisa e decide por grupo       | `gates.mode deferred` + `pose review batch` |
| **Funciona entre agentes**                    | Expõe instruções curtas, skills portáveis e ferramentas MCP             | `AGENTS.md`, Agent Skills, `pose serve-mcp`    |
| **Mantém o controle local**                   | Roda offline e mantém a fonte de verdade no Git                         | Um binário sem CGO; nenhuma dependência hospedada |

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

## Release mais recente

Consulte a página de [Releases](https://github.com/oseiaspereira88/pose/releases)
para as notas atuais e os artefatos verificados. As notas por ciclo ficam em
[`.pose/project/changelogs/`](.pose/project/changelogs/).

## Onde o POSE é mais forte

A vantagem central do POSE é a **governança de ciclo fechado**. Autorar
specs é apenas o primeiro passo. O sistema também verifica se uma spec está
pronta, roteia o workflow correto, executa gates de qualidade
determinísticos, registra a evidência de aceite, força o trabalho residual
a ser triado e detecta quando correções locais devem virar melhorias
sistêmicas.

Essa combinação é especialmente valiosa para:

- equipes que usam mais de um agente de código ou provedor de modelo;
- repositórios brownfield onde arquitetura e verificações já existem;
- entrega regulada ou de alta responsabilização;
- monorepos com stacks e criticidades de módulo diferentes;
- times de plataforma padronizando engenharia sem impor uma IDE;
- organizações se preparando para orquestração governada de agentes.

Se você precisa apenas de um template de prompt ou de uma pasta leve de
planejamento, o POSE pode ser mais estrutura do que você precisa. Comece com
Spec Kit ou OpenSpec e importe o resultado depois; o POSE inclui importadores
nativos e seguros para ambos.

## Como o POSE se compara

As ferramentas abaixo são adjacentes, não intercambiáveis. Os frameworks SDD
das duas primeiras linhas são a exceção: o POSE importa deles em vez de rodar
ao lado deles. A
pergunta útil não é “qual ferramenta vence?”, mas “qual parte da entrega cada
ferramenta torna autoritativa?”

| Solução                                                                                    | Força principal                                                                         | Distinção do POSE                                                                                                                   |
|--------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------|
| [GitHub Spec Kit](https://github.com/github/spec-kit/blob/main/docs/reference/overview.md) | Ciclo de vida SDD rico com integrações de agentes, extensões, presets, workflows e bundles | O POSE enfatiza a governança pós-planejamento em todo o repositório: gates de entrada/saída, evidência de validação, recorrência e conhecimento com expiração |
| [OpenSpec](https://github.com/Fission-AI/OpenSpec)                                         | Propostas de mudança brownfield leves e neutras a agente, deltas e fluxo archive-to-source | O POSE adiciona gates de entrega determinísticos, validação consciente de módulo, follow-ups governados, histórico operacional e readiness de portfólio |
| [Kiro](https://aws.amazon.com/documentation-overview/kiro/)                                | Serviço agêntico integrado com specs, steering e event hooks                            | O POSE é neutro a editor/modelo, offline e pertencente ao repositório                                                               |
| [Backstage](https://backstage.io/docs/features/software-catalog/)                          | Catálogo organizacional de software, templates e portal de desenvolvimento              | O POSE governa a execução dentro de cada repositório e pode alimentar um portal/control plane                                       |
| Orquestradores de CI                                                                       | Executam pipelines e exibem resultados de jobs                                          | O POSE decide a trilha aplicável, normaliza severidade e preserva evidência como dado de produto governado                          |
| Issue trackers                                                                             | Coordenam pessoas, status e trabalho de portfólio                                       | O POSE torna o contrato de engenharia e os critérios de aceite executáveis ao lado do código                                        |

O POSE não substitui as forças especializadas acima. Ele fornece a espinha
de governança que permanece estável enquanto agentes, editores, provedores
de CI e portais mudam.

## POSE e Harne8

O POSE é Apache-2.0, local-first e completo dentro do seu domínio: ele não
precisa de conta Harne8 nem de serviço hospedado para cumprir sua função. O
Harne8 usa o POSE como engine de governança e resolve outro problema — o que
aparece quando a unidade deixa de ser um repositório.

| O POSE governa um repositório         | O Harne8 governa um portfólio                         |
|---------------------------------------|-------------------------------------------------------|
| Specs e roadmaps locais ao repositório | Portfólio visual multi-projeto                        |
| Workflows, regras e skills portáveis  | Orquestração durável de tarefas através do Conductor  |
| Validação determinística e evidência  | Execução governada de agentes através do Harness      |
| Insights e recorrência locais         | Visões centrais de confiabilidade, custo e política   |
| API de governança MCP nativa          | Enriquecimento de contexto através do GraphForge      |
| Aplicação opcional de política OPA    | Identidade central, aprovações, auditoria e operações |

A fronteira é intencional, e não é paywall: nada é retirado do POSE para criar
demanda pelo Harne8. Eles governam escopos diferentes. O Harne8 passa a ser
relevante quando a governança local ao repositório deixa de bastar — muitos
repositórios, muitas pessoas, política compartilhada, aprovações centrais.

## Adote progressivamente

1. **Observe:** instale o POSE e execute verificações em modo tolerante.
2. **Alinhe:** personalize metadados de módulo, regras e a matriz de validação.
3. **Aplique:** torne verificações requeridas estáveis bloqueantes no CI.
4. **Revise:** registre revisores e exija um julgamento independente antes
   de `done`.
5. **Aprenda:** gere relatórios, trie follow-ups e habilite verificações de recorrência.
6. **Escale:** adie os gates para lotes quando os agentes conduzirem muitas
   specs, e conecte clientes MCP ou o Harne8 sem mover a fonte de verdade
   para fora do repositório.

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

O POSE fornece hoje um forte engine de governança local, não um serviço
hospedado multi-equipe. Seus relatórios locais são artefatos Git auditáveis,
não atestações assinadas de cadeia de suprimentos. Roadmaps expressam
dependência/readiness, não capacidade de equipe. Insights locais resumem
resultados do POSE, não desempenho de deployment ou incidentes.

Esses limites são explícitos na
[avaliação de capacidade](docs-site/docs/capability-assessment.md), junto com
o trabalho necessário para alcançar o próximo nível de maturidade.

## Licença

Apache-2.0 — veja [LICENSE](LICENSE) e [NOTICE](NOTICE).

Contribuições são bem-vindas: veja [CONTRIBUTING.md](CONTRIBUTING.md).

O POSE é open source sob Apache-2.0 e é desenvolvido abertamente como projeto
independente. Ele também move o modelo de governança usado pelo **Harne8**.
