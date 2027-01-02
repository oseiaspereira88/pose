# POSE — Project Operating Standard for Engineering

**Encontre o próximo passo** · [Estrutura](#3-estrutura) · [Fluxos](#5-fluxos-por-tipo-de-tarefa) · [CLI](#6-cli-pose) · [CI](#7-política-de-ci)

- **Retomar.** Confira `pose version`, `pose setup --no-input` e `pose state --attention`. Se a cobertura estiver incompleta, restaure as fontes antes de concluir que não há pendências.
- **Iniciar.** Consulte `pose suggest feature`, revise a spec e rode `pose lint-spec <slug> --ready-check`. Inspecione `pose start spec:<slug>` antes da aplicação.
- **Revisar.** Consulte `pose settings`. Com `gates.mode=full`, examine `pose close spec:<slug> --plan` para cada spec. Com `deferred`, faça o commit e mantenha a spec em `in-progress` até a revisão. Veja os [modos de entrega](https://docs.harne8.com/POSE/review-and-trust/#delivery-modes).
- **Fechar.** Retome um plano individual pausado após a atestação e o commit dos registros de revisão exigidos. Em lote, siga `pose review batch status` e confira o resultado de cada spec após `finish`.
- **Atualizar.** Confira o estado Git, preserve uma cópia recuperável e leia `pose update --no-self --dry-run`. Uma prévia incompleta exige inspeção. Nunca force a reinstalação para resolver uma migração recusada.

## 1) O que é

O POSE é o framework de governança de engenharia de software de **{{PROJECT_NAME}}**.
Pessoas, agentes de IA e CI seguem o mesmo contrato versionado para iniciar,
verificar e encerrar o trabalho. As decisões de arquitetura e as políticas
de segurança do projeto valem em todas as etapas.

Ao retomar uma tarefa, rode `pose state --attention`. Confira se há fontes
ausentes e consulte a decisão ou a revisão de origem de cada item relevante.
Retome a spec que já governa a tarefa, se houver. Consulte `AGENTS.md` e o
fluxo da tarefa antes de decidir se precisa criar uma spec.

Quando a tarefa exigir uma spec, use Spec-Driven Development (SDD) para definir
requisitos e critérios de aceite. Siga o fluxo da tarefa, execute as verificações
aplicáveis e vincule os resultados aos requisitos. Registre decisões pendentes
e obtenha a revisão exigida pela política do projeto antes do fechamento.

O contrato curto para agentes está em [`AGENTS.md`](AGENTS.md); este documento é
o manual operacional (estrutura, CLI, fluxos por tipo, CI, governança).

---

## 2) Princípios

1. **Escopo primeiro**: ler apenas instruções e artefatos necessários para os diretórios afetados.
2. **Planejamento antes de implementação**: mudança que acrescenta ou altera um requisito passa por spec/plano; uma correção pequena reaproveita a spec em andamento a que pertence, ou dispensa spec (critérios no `AGENTS.md`).
3. **Incrementalismo**: entregas pequenas, coesas e auditáveis.
4. **Validação determinística**: priorizar comandos reproduzíveis (`test`, `lint`, `typecheck`, `build`, checks de contrato/segurança).
5. **Transparência de risco**: sempre explicitar gaps e pontos de revisão humana.

---

## 3) Estrutura

Consulte [o mapa da instância](.pose/README.md). O layout 2 usa famílias por finalidade.
No layout 1 os registros ficam nas pastas antigas. Use `pose path <.pose/…>`
com o motor atual. Preserve os arquivos de barreira. Nunca edite o índice gerado.

Na build de desenvolvimento, use `pose storage status` para medir os arquivos
locais e os bytes versionados em HEAD. Use `pose storage analyze --json` para
detalhar por produtor, escopo e idade desde o fechamento. Confira `complete`
antes de comparar resultados. A medição mostra a classe inicial do produtor e preserva
todos os arquivos. Temporários e derivados ainda podem ter obrigações.
Estimativa nula de recuperação indica verificações pendentes.

Use `pose storage cleanup --select PATH --json` para simular. Selecione
um documento de conhecimento vencido ou um relatório com mais de 120 dias
pelo caminho relativo ao projeto. Repita a seleção com
`--apply --expect-plan DIGEST` para arquivar. Um plano desatualizado ou
cobertura parcial impede a operação. O arquivamento preserva os bytes e
registra a realocação. Nenhuma prova é expurgada.

Sem `--select`, o comando planeja de uma vez todas as notas, relatórios,
checkpoints e investigações, e lista os bytes de cada classe que não altera.
Cada item informa a ação, o motivo e a forma de aplicação. `--apply
--expect-plan DIGEST` executa os itens `batch`, até 64, e para no primeiro que
não puder confirmar. Um checkpoint ou cache exige seleção própria, uma
consolidação exige `pose storage disposition`, e uma sobra no TMPDIR exige
`pose cleanup`.

Só um relatório arquivado há mais de 365 dias pode ser removido, e apenas se o
commit atual guardar os mesmos bytes, nenhum caminho registrado resolver para
ele e não houver lacuna aberta. `git restore --source=COMMIT PATH` o recupera.
Nos demais casos, uma lacuna ligada a um escopo bloqueia só esse escopo, e
`coverage_gap` lista as que estão abertas.

Ao criar um resultado, a operação registra em memória o produtor responsável,
a classe, o tamanho em bytes, a conclusão e a ação de recuperação. O tamanho
de um fluxo cresce com a escrita. A conclusão diz respeito à saída e independe
do veredito da verificação.

| Saída | Classe e recuperação |
| --- | --- |
| Listas de testes, cache de validação, eventos ao vivo, contexto de rascunho, sondas e preparação do perfil | Temporários privados. Repita a verificação se a lista ou o cache for inutilizável. Consulte o registro final para conferir os eventos. |
| Log de publicação | Segmentos privados no diretório Git. O sucesso limpa os temporários da execução. A falha mantém um diagnóstico local. Inspecione execuções interrompidas antes de repetir. |
| Exportações JSON, JUnit, SARIF e plano, perfis de CPU, relatórios, avaliações geradas, projeções e diagnósticos de tarefas | Diagnósticos. Gere novamente a partir das entradas. Revise dados sensíveis antes de compartilhar. |
| Validação canônica, avaliações e feedback editados, histórico, registros de revisão e evidências de release | Provas. Preserve o original. Confira o último registro do histórico antes de repetir um acréscimo incerto. |

Uma exportação explícita não pode substituir `results_path`. O relatório
adiciona ao staging somente o histórico quando solicitado. A classe por si
só nunca autoriza remoção ou staging. CLI e MCP usam os mesmos escritores
do projeto. Verificações externas respondem pelos arquivos que criam fora
das interfaces de saída do POSE.

Use `pose storage disposition` para planejar o destino dos achados de uma
investigação. Escolha manter (`keep`), encaminhar à triagem (`triage`) ou
consolidar (`consolidate`) em um documento Markdown existente de conhecimento,
relatório, spec, regra ou ADR. O plano identifica as duas versões por digest
e preserva o original mesmo sem referência de retorno. Se o destino mudar,
gere outro plano.

O inventário separa os contratos históricos das referências exatas por
caminho ou digest em JSON a arquivos auxiliares. Cada candidato tem limite
de 1 MiB. Acima de 16 MiB de resultados elegíveis, o inventário omite os
grupos inferidos. Essas observações não autorizam reúso nem remoção.

Use `pose storage retention` para simular prazos. Acrescente
`--scope spec:slug` para ver as obrigações que protegem uma spec, inclusive
após o fechamento. Essential simula 30 dias para provas e 7 para logs,
Balanced simula 90 e 30 e Audit mantém os dados sem expiração. Os prazos
são mínimos hipotéticos. Confira `complete` e `losses` no JSON. A consulta
preserva originais e não adota perfil nem habilita limpeza.

```text
.pose/
  project/       specs, roadmaps, adr, changelogs, assessments, capabilities
  governance/    policy, workflows, templates, rules, validation-matrix.json
  execution/     actions, starts, closeout-plans
  evidence/      review records
  delivery/      releases, public, results
  knowledge/     reports, state, feedback
  index/         pose index
  cache/         local
  project.json   project_id, layout_version
  schema-version

.agents/skills/  # skills (fonte de verdade; formato nativo Codex)
.claude/skills/  # symlinks compatíveis com Claude Code
pose             # binário Go nativo disponível no PATH
AGENTS.md        # contrato operacional curto
POSE.md          # este manual
```

---

## 4) Arquivos-chave

- [`AGENTS.md`](AGENTS.md): contrato curto, precedência e pontos de entrada.
- `AGENTS.md` específico por subprojeto (quando existir): orientação local, aplicada apenas ao escopo desse diretório.
- [`.pose/governance/workflows/*.md`](.pose/governance/workflows/): procedimento por tipo de trabalho (`feature`, `bugfix`, `review`, `refactor`, `documentation-update`, `recurrence-escalation`).
- [`.pose/governance/rules/*.md`](.pose/governance/rules/): regras de domínio; conteúdo recorrente vive em [`.pose/governance/rules/_base-recurrence.md`](.pose/governance/rules/_base-recurrence.md).
- [`.pose/governance/templates/spec.md`](.pose/governance/templates/spec.md): template único de spec por feature.
- `.pose/project.json`: a identidade declarada do projeto, `{"schema_version":2,"layout_version":2,"project_id":"proj.<nome>","name":"…"}`, gravada pelo `pose install` e semeada pelo `pose update` a partir do id que uma instância mais antiga declarou em `.mcp.json` ou `AGENTS.md`. A resolução lê `POSE_DEFAULT_PROJECT_ID`, depois um vínculo em `POSE_PROJECT_ROOTS`, depois este arquivo, depois o nome do diretório; um vínculo que diverge do arquivo é recusado como `conflicting-project-binding`, um arquivo malformado como `invalid-project-id`, e o `pose doctor` informa os dois em `project.identity`. Declarado uma vez, o id é o mesmo em todo checkout, com qualquer nome de diretório, para o CLI e para o servidor MCP.
- [`.pose/governance/templates/roadmap.md`](.pose/governance/templates/roadmap.md): template de roadmap governado.
- [`.pose/governance/templates/changelog-fragment.md`](.pose/governance/templates/changelog-fragment.md): fragment user-facing por spec (escrito no closeout).
- [`.pose/governance/workflows/release.md`](.pose/governance/workflows/release.md): preparação imutável de release, reconciliação da publicação e verificação.

O corte de release usa `pose release plan`, `prepare`, `check`, `notes`,
`record`, `status`, `open-next` e `backfill`. Uma tag não é publicação; a
confiança terminal de release vem apenas da evidência do provedor e da
verificação independente.
- [`.pose/governance/templates/doc-audit-report.md`](.pose/governance/templates/doc-audit-report.md): template para revisões editoriais e auditoria de documentação.
- Binário `pose`: automações nativas de scaffold/check/validação/report e servidor MCP.
- [`.pose/project/specs/YYYY-MM-DD-<slug>.md`](.pose/project/specs/): specs vivas por feature.
- Artefato nativo de project-state, gerado por `pose state init` (`pose state`/`pose_project_state`) — opcional, ausente num projeto recém-instalado; política de staleness configurável (opcional, defaults 7 dias / 20 commits — ver §6).
- [`.agents/skills/`](.agents/skills/): skills no formato nativo Codex (frontmatter `name`/`description`, corpo com Required reading + Steps + Output requirements, metadata opcional em `agents/openai.yaml`). Use `description` como fonte única de roteamento; Claude Code consome os symlinks em [`.claude/skills/`](.claude/skills/) sem exigir `when_to_use`.

---

## 5) Fluxos por tipo de tarefa

O passo-a-passo operacional vive nos workflows. Cada workflow inclui também as
seções "Execução — modo planejador/implementador/revisor" relevantes.

- Feature: [`.pose/governance/workflows/feature.md`](.pose/governance/workflows/feature.md)
- Bugfix: [`.pose/governance/workflows/bugfix.md`](.pose/governance/workflows/bugfix.md)
- Review: [`.pose/governance/workflows/review.md`](.pose/governance/workflows/review.md)
- Refactor: [`.pose/governance/workflows/refactor.md`](.pose/governance/workflows/refactor.md)
- Documentação: [`.pose/governance/workflows/documentation-update.md`](.pose/governance/workflows/documentation-update.md)
- Escalação por recorrência: [`.pose/governance/workflows/recurrence-escalation.md`](.pose/governance/workflows/recurrence-escalation.md)

O contrato do agente (precedência, obrigatoriedade de spec/ADR/checks,
verificação, não-fazer) está em [`AGENTS.md`](AGENTS.md) e **não** é repetido aqui.

**Atribuição Git.** O motor lê a linha `POSE-Spec:` diretamente. Mantenha o
bloco contíguo para o parser do Git. Se `pose artifact-check --spec <slug>`
mostrar surpresa, compare `claims` e `observed` e confira o intervalo entre
commits do mesmo slug. Não use o trailer de uma spec já fechada.

### 5.1 Ciclo de vida da spec

Toda spec criada por `pose new-spec` carrega
frontmatter com estado e datas, evitando specs que ficam "em aberto" após a
conclusão e follow-ups que viram texto morto.

```yaml
---
slug: <feature-slug>
status: draft        # draft → in-progress → done | superseded | abandoned
created_at: 2026-01-15   # carimbado por pose new-spec
completed_at:            # preenchido na transição para done
supersedes:              # slug da spec substituída (quando aplicável)
depends_on:              # pré-requisitos: outra-spec, milestone:<roadmap>/<id>, roadmap:<slug>
priority:                # inteiro >= 0 (menor = mais prioritário)
---
```

- **`status`** evolui `draft` → `in-progress` → `done`. Estados terminais
  alternativos: `superseded` (use `supersedes:` na sucessora) e `abandoned`.
  `blocked` não é terminal: é uma condição operacional da qual a spec pode
  sair. A readiness mantém uma spec bloqueada como não pronta, continua
  resolvendo seu `depends_on` e reporta `cause: dependency` ou
  `cause: unknown`; a transferência de spec também usa `blocked` enquanto o
  destino está em staging. Nunca é desfecho de entrega, e nenhum comando
  reescreve uma spec `blocked` legada para `in-progress`.
- **`created_at`/`completed_at`** dão a janela temporal real da spec (o mtime do
  arquivo é não-confiável porque muda a cada edição).
- **`depends_on`** declara pré-requisitos como **lista inline separada por
  vírgulas** (o frontmatter POSE é flat por contrato — nunca lista YAML
  multi-linha), com refs tipadas: slug de spec, `milestone:<roadmap>/<id>` ou
  `roadmap:<slug>`. Refs de spec são resolvidas pelo `check` (existência +
  aciclicidade do grafo); refs `milestone:`/`roadmap:` resolvem contra os
  roadmaps governados de `.pose/project/roadmaps/` quando existirem (sintaxe apenas em
  repos sem roadmaps). `depends_on` expressa
  pré-requisito técnico/lógico real; preferência de cronograma é papel de
  `priority`. O grafo agregado vive em
  [`.pose/index/spec-graph.json`](.pose/index/) (gerado por `pose index`;
  o frontmatter segue autoritativo) e a elegibilidade de uma spec é consultável
  via tool `pose_spec_readiness` do pose-mcp.
- **`priority`** (opcional) ordena preferência de ataque entre specs elegíveis;
  não cria bloqueio.
- **Follow-ups com disposição:** a seção `Final Report > Follow-ups` deixa de ser
  texto livre. Cada item recebe uma disposição entre colchetes — `[open]`,
  `[spawned: <slug>]`, `[covered: <slug>]`, `[duplicate: <slug>]`, `[done]`,
  `[wont-do: <motivo>]`. Isso responde, por follow-up, se ele foi reaproveitado
  para compor nova spec, já é coberto por outra, já foi triado antes, ou
  descartado. Itens abertos declaram adicionalmente titularidade e um nível de
  serviço de triagem com um grupo final
  `(owner:@alias crit:low|medium|high review:YYYY-MM-DD)` — o SLA é uma promessa
  de triagem, não um prazo de implementação. Esse grupo é o único formato lido:
  precisa ser a última coisa do bullet, entre parênteses, e o bullet pode
  quebrar linha. Ownership escrito de qualquer outro jeito é ignorado, então o
  item fica `unowned` e nunca vence; `pose lint-spec` avisa sobre isso. Itens
  legados sem o grupo são reportados como `unowned` (aviso no fechamento).
- **Trace de requisitos:** no fechamento, a subseção
  `Validation > Requirement trace` mapeia cada `R<N>` declarado ao seu desfecho —
  `[satisfied]` com evidência (texto livre mais refs estruturadas `check:`,
  `test:`, `report:`, `commit:`), `[waived: <motivo>]` ou
  `[withdrawn: <motivo>]`. IDs órfãos ou ausentes falham no
  `lint-spec --strict`; a tool MCP `pose_requirement_trace` expõe a projeção
  bidirecional. Uma ref `test:` precisa nomear um teste que existe no
  repositório, nos submódulos ou num repositório aninhado que o validation
  matrix registra como módulo: função de teste ou subteste Go, título de teste
  JavaScript/TypeScript (exato ou em slug), função `test_` Python ou `#[test]`
  Rust, arquivo de teste rastreado, ou padrão de `go test -run` que seleciona um
  teste. Uma ref não resolvida falha `lint-spec` e `pose close` enquanto a spec
  está aberta e só é reportada numa spec fechada.
  O `lint-spec` lê o worktree, então um arquivo de teste ainda fora do Git já
  resolve ali; o `pose close` resolve só o que está commitado, então o arquivo
  precisa estar commitado antes do fechamento.

O fechamento é um passo explícito (skill [`pose-spec-closeout`](.agents/skills/pose-spec-closeout/SKILL.md)):
definir `status: done`, preencher `completed_at`, triar cada follow-up e passar o
gate `pose lint-spec <slug> --strict`, que
bloqueia "done sem `completed_at`" e "done com follow-up sem disposição". O
backlog vivo agregado (`pose followups --open`) vira insumo de planejamento
para novas specs.

A triagem de follow-ups tem **duas camadas**, por design, para não quebrar o
determinismo do CLI nem gerar drift em cascata:

1. **Determinística (CLI):** `pose followups`
   propõe candidatos a near-duplicate por similaridade léxica. Reproduzível,
   sem rede, roda em CI.
2. **Semântica + confirmação (agente):** a skill `pose-spec-closeout` julga
   equivalência de intenção (o que a heurística léxica não pega) e **confirma
   com o usuário antes de gravar** as disposições consequentes
   (`[spawned]`/`[covered]`/`[duplicate]`) — reaproveitar follow-up é decisão,
   não default.

---

## 6) CLI `pose`

```bash
pose help                          # mostra ajuda

# Scaffold e specs
pose init [--wizard [--yes]]       # instala aqui quando não há instância (flags do
                                   # instalador repassadas), senão confirma a instalação;
                                   # --wizard depois detecta stacks e popula a matriz
pose specs [--visibility active|historical|all] [--storage any|tree|archived] [--recent [N]] [--status S] [--since AAAA-MM-DD|<dias>d] [--components tags] [--json] [--envelope]
                                   # lista e descobre specs cronologicamente
pose spec-format <migrate <slug>|--all [--format folder|flat] [--dry-run]|status> [--json]
                                   # inspeciona e migra specs para o formato cronológico
pose path <caminho de .pose/>... [--absolute]
pose storage status [--compare <commit>] [--json]
pose storage analyze [--limit N] [--cursor TOKEN] [--compare <commit>] [--json]
pose storage cleanup [--select PATH] [--restore] [--dry-run | --apply --expect-plan DIGEST] [--json]
pose storage disposition --findings PATH --choice keep|triage|consolidate [--destination PATH] [--json]
pose storage retention [--profile essential|balanced|audit] [--scope REF] [--json]
pose spec-transfer preview --source <xref> --destination <xref> --map R1=equivalent:R1 [--json]
pose spec-transfer apply --plan <file> --digest <sha256> --authorize-project <id>...
pose spec-transfer resume --operation <id> --project <id> --authorize-project <id>...
pose spec-transfer status --operation <id> [--project <id>]
                                   # transferência explícita de autoridade entre projetos
pose context [--project-id <id>] [--task <artifact-ref>] [--json]
                                   # contexto sem caminhos, com autoridade e revisão
pose new-spec <slug> [--folder|--legacy] [--task <xref>] [--expect-context <digest>]
                                   # reutiliza autoridade canônica ou cria no projeto explícito
pose new-spec-qualified <slug> --task <xref> --expect-context <digest>
                                   # criação qualificada; motores antigos recusam o verbo distinto
pose new-roadmap <slug>            # cria roadmap governado em .pose/project/roadmaps/
pose new-adr "<título>"            # cria ADR datada
pose new-knowledge <type> <slug>   # cria handoff/note/decision-log em .pose/knowledge/
                                   # (opções: --owner @x --ttl-days N --restricted)
# `pose lint-spec <slug> --design-check` projeta nós estruturados de premissa/
# decisão em modo read-only; é advisory e não altera o lifecycle.

# Gates determinísticos
pose check [--strict|--tolerant]   # integridade estrutural + matrix schema +
                                   # task-map sync + grafo de specs + schema version
pose validate [--strict|--tolerant] [--stack s] [--module path] [--report] [--json-out f] [--junit f] [--sarif f]
              [--changed-from rev [--changed-to rev] | --carry] [--jobs n] [--explain] [--emit-plan f]
pose lint-spec <slug>|--all [--strict|--tolerant] [--required-only] [--ready-check] [--design-check]
pose knowledge-check [--strict|--tolerant] [--max-overdue N]
pose recurrence-check [--strict|--tolerant] [--window-days N] [--threshold T] [--flap-threshold N] [--include-pass]
pose history-check [--strict|--tolerant]
pose skills-check [--strict|--tolerant]
# Para validate use --json-out <arquivo>. --json sozinho é recusado.
pose public-claims [--strict|--tolerant] [--json]
                                   # superfícies públicas vs. o fato lançado:
                                   # versão obsoleta, superfície evergreen que
                                   # ganhou versão, host de docs não canônico
pose artifact-check --spec <slug> [--from <rev> --to <rev>] [--strict|--tolerant] [--json]
pose surface-check [--spec <slug>] [--results <path>] [--strict|--tolerant] [--json]
pose roadmap-check <slug> [--strict|--tolerant] [--json]
pose docs-check [--json] [--explain <rule>]

# Closeout governado e review
pose followups [--open|--all] [--json] [--owner <alias>] [--overdue] [--similarity N] [--fail-overdue]
pose settings [list|get <key>|set <key> <value> [--apply]|unset <key> [--apply]] [--json]
pose review-plan <escopo|xref> [--json] [--explain]
pose review bundle <escopo|xref> [--json] [--explain] [--seal [--lead <vendor>[/<modelo>]]] [--expect-context <digest>]
pose review attest <bundle-id> --reviewer <execução> --decision <decisão> --evidence <ref>
                   [--criterion <c>] [--tool <t>] [--finding <f>] [--plan-digest <sha>] [--apply]
pose review attest --envelope <project-relative-path> [--apply]
pose review auto-attest <bundle-id|scope-ref> [--reviewer <id>] [--apply]
pose review verify <escopo|xref|bundle-id|bundle-path> [--json]
pose review-check <escopo|xref> [--json]
pose closeout-check <escopo|xref> [--json]
pose review record <escopo|xref> --reviewer <execução> --decision <decisão> --evidence <ref> [--apply] [--expect-context <digest>]
pose close <escopo|xref> [--expect-context <digest>]
pose continuous-closeout <start <scope> [--apply]|status [--json]|complete --apply>
pose artifact-backfill --from-git [--apply --confirm-spec-edits]

# Execuções delegadas
pose delegate review|adjudicate|smoke <escopo|bundle-id> [--agent auto|<nome>] [--independence vendor|model|session] [--label <nome>] [--lead <vendor>] [--reason <texto>] [--note-file <caminho>] [--dry-run] [--json]
pose delegate review --group <nome> [--batch-head] <escopo>... [--agent auto|<nome>] [--reason <texto>] [--json]
pose review groups [--json]
pose delegate task <prompt-file|-> --agent <name> [--cd <dir>] [--access read|sandboxed|write|full] [--effort <level>] [--detach] [--dry-run] [--json]
pose delegate ls [<run>|<bundle-id>] [--active] [--json]
pose delegate watch [<run>] [-v] [--no-follow]
pose delegate wait <run> [--timeout <d>] [--json]
pose delegate resume <run> [--wait-until-reset[=<max>]] [--dry-run] [--json]
pose delegate handoff <run> --to <agent|auto> [--dry-run] [--json]
pose delegate cancel <run> [--json]
pose delegate agents [--json]
pose runtime serve|start|attach|status|stop|restart [--idle <d>] [--drain <d>] [--json]  # runtime opcional por worktree; opt-in, sem ele roda standalone
pose runtime run [--envelope] [--timeout <d>] <review-check|closeout-check|artifact-check|surface-check|roadmap-check> [args...]  # roda o check no runtime se houver, senão standalone

# Estado do projeto e governança de docs
pose state [init|refresh [--if-stale]|diff]  # artefato nativo de estado; sem subcomando = valida
pose state --governance [--scope <ref>] [--json]  # ao vivo: governança suportada, configurada, aplicável e efetiva
pose state --attention [--scope <ref>] [--actor <id|papel>] [--phase <f>] [--kind <c>] [--json]  # ao vivo: o que é devido, por quem, restringindo qual fase
pose docs-init [--profile library|service|cli|monorepo]
pose docs-review <resolve <doc> [--no-change --reason <text>] [--commit <sha>]|request <doc>|--all-stale>
pose docs-sync [--dry-run]

# Descoberta e métricas
pose suggest [<tipo>] [--domain <d>] [--path <p>] [--json]
pose suggest --changes [<intervalo>] [--json]
pose publish [--spec <slug>] [--remote <nome>] [--dry-run]
pose fixes start [--name <faixa>] | pose fixes commit --spec <slug> -m <mensagem> <caminho>... | pose fixes publish [--spec <slug>]
pose commit --spec <slug> -m <mensagem> [--log <texto>] [--trailer <Chave: valor>]... <caminho>...
pose stats [workflows|tasks|contexts] [--since-days N] [--json]
pose insights [...]                # alias de stats; inclui métricas de drafts delegados
pose stats governance [--since-days N] [--maturity-days N] [--min-sample N] [--band baseline|elevated|critical|unknown] [--report-type standard|doc-audit|unknown] [--waits] [--rework] [--outcomes] [--json]
pose usage [--since-days N] [--tool NOME] [--surface cli|mcp] [--json]
pose stacks [--path dir] [--json]  # catálogo read-only de perfis detectados
pose recurrence-effect [--register ...] [--json] [--fail-ineffective]
pose record-deployment --environment <env> --deployment-kind <kind> [...]
pose record-incident --environment <env> [...]
pose dora-metrics [--application <app>] [--environment <env>] [--window-days N] [--json]
pose adoption-metrics [--json]
pose semantic-suggest <query> | pose knowledge-suggest <query>
pose suggest-feedback | pose portfolio-projection | pose reconcile-evidence

# Assessment e extensões
pose assess <discover|integrate|tech-debt|stale|request|snapshot> [--json] [--update-state]
pose activity ls [--spec <slug>] [--since <instante>] [--json]  # diário local de starts, selos, runs de revisão, passos de lote e closes; nunca commitado
pose activity flush | pose activity status [--json]  # entrega aos sinks de activity.sinks (token em POSE_ACTIVITY_TOKEN_<NOME>, enviado só à origem em POSE_ACTIVITY_TOKEN_<NOME>_ORIGIN; POSE_ACTIVITY_DELIVERY=off desliga)
pose extension <install|list|remove|verify> [...]

# Geração de artefatos e manutenção
pose index [--verify]              # regenera os índices como uma geração (--verify: só confere)
pose report --task "..." [--outcome pass|fail|partial|skipped|unknown] [--since <ref>] [--git-stage] [...]
pose amend <slug> [...]            # registra emenda append-only em spec
pose next <queue> [--claim --agent <id>] [--json]
pose estimate [project|roadmap:slug|milestone:slug/id] [--calibrate] [--implementers N] [--reviewers N] [--reduce-by N%] [--json]
pose trace-replay <slug> --commit <revision>  # execute somente código confiável
pose start spec:<slug> [--json|--apply --digest <sha256> [--json]|--status [--json]|--cancel|--recover-lock <digest do dono> [--json]]  # início atômico de spec draft
pose adopt --list | <capability> [--off|--decline|--defer --reason <texto>] [--date YYYY-MM-DD] [--apply] | --request <act-id> [--apply]  # decide uma capacidade do catálogo
pose setup [--json] [--no-input]  # o que está em vigor, novo e faltando; o próximo passo, confirmado um a um
pose identity add [<principal>] --key <file.pub> [--role <papel>] [--apply] | list [--json] | remove <principal> [--fingerprint <fp>] [--apply]  # chaves que provam respostas
pose action <open|list|show|statement|resolve|cancel|waive|invalidate|fulfil> ...  # abre, lê e resolve pedidos materiais a uma pessoa ou a um sistema externo
pose issuer init <nome> | pose issuer pin <nome|nome:chave-pública> [--attestations] [--human-authority] [--audience <id>] [--apply] | pose issuer list [--json]
                                   # issuers nativos que assinam atestações de review; as chaves ficam fora do projeto
pose migrate v7 --dry-run [--json]  # simula o inventário legado que um major futuro converteria, manteria ou recusaria
pose migrate layout --dry-run [--json] | --apply --plan-digest <digest>  # move o .pose/ para o layout por propósito; o esquema 2, com um arquivo-barreira no caminho de cada diretório do layout 1, para motores anteriores ao layout 2 (o `pose update` completa uma barreira parcial)
pose knowledge-housekeeping <list-expired|archive-expired|purge-archived> [--dry-run|--apply]
pose knowledge-usage [--json]
pose reports-housekeeping <list-stale|archive-stale|purge-archived> [--older-than N] [--dry-run|--apply]
pose events-housekeeping <list-expired|purge> [--older-than-days N] [--apply]
pose hooks <install|uninstall|status> [--force]

# Instalação, MCP, contribuições e telemetria
pose version                       # versões do binário e do schema da instância
pose install <dir> [--locale tag]  # instala o POSE embutido sem clonar
pose update [--dry-run] [--force] [--no-self] [--locale tag]
                                   # atualiza o binário, mescla POSE.md/AGENTS.md,
                                   # entrega o maquinário, migra o schema;
                                   # --force também redefine os manuais por inteiro
pose import <spec-kit|openspec> <path> [--dry-run]
pose serve-mcp --stdio             # transporte local gerenciado pelo cliente MCP
pose serve-mcp                     # servidor HTTP; configure as variáveis POSE_* antes
pose cleanup [--json] [--apply]    # lista o que o motor deixou no TMPDIR (runtimes
                                   # de revisão e de tarefa, diretórios de rascunho)
                                   # e os registros de worktree órfãos deste repositório;
                                   # --apply remove o que nenhum run vivo usa
pose doctor [--json] [--fix]       # diagnostica binário, configuração local e
                                   # governança que só falharia mais adiante;
                                   # não prova conexão ativa — use pose_mcp_context;
                                   # níveis: ok, next (passo recomendado, como o hook
                                   # de pre-commit ou nomear papéis de action — contado
                                   # à parte, nunca falha), warn, error
pose report-limitation --title "..." --kind limitation|bug|suggestion [--body "..."] [--submit]
                                   # grava feedback local e também rascunho se o modo estiver ativo
pose contribute <enable|disable|status|stage|list|submit|mark-submitted|dismiss> [--target <dir>] [--json]
                                   # peça autorização antes de criar e outra antes de enviar
pose telemetry <enable|disable|status>

# Ciclo de release
pose release <plan|prepare|check|notes|record|status|open-next|backfill|withdraw> --version vX.Y.Z
                                   # prepare congela manifest/notes; record importa
                                   # evidência do provider; status projeta o estado
pose release-notes --version vX.Y.Z # alias de compatibilidade para as notes imutáveis
pose changelog-fill [--apply]       # grava os fragmentos de changelog que specs done devem
pose release-package-manifests --version X.Y.Z --checksums <checksums.txt> --out <dir>  # manifestos de gerenciadores de pacote de uma release
```

### Referência de comandos

- `init` — garante a estrutura mínima de diretórios, políticas e índices do `.pose`. Suporta `--wizard` para detectar automaticamente as stacks do repositório e popular a matriz de validação inicial.
- `check` — valida integridade estrutural POSE (paths obrigatórios e referências em `AGENTS.md`/`POSE.md`), e que o conjunto de índices publicado está íntegro (erro no modo estrito, aviso no tolerante, nomeando `pose index`, quando o descritor da geração não descreve os seus arquivos; um índice defasado em relação às fontes não é reportado) **mais** o schema de [`validation-matrix.json`](.pose/governance/validation-matrix.json), o sync de [`task-map.json`](.pose/index/task-map.json), o grafo nativo de dependências entre specs e o gate de schema-version. Falha em `--strict` e avisa onde permitido em `--tolerant`.
- `specs` — mostra trabalho ativo por padrão, incluindo specs bloqueadas. Use `--visibility historical` para consultar encerradas ou `--visibility all` para reproduzir a lista completa de versões anteriores. Sem visibilidade explícita, `--status` infere a visão pelos estados pedidos (mistos usam `all`). Depois, `--storage archived` implica histórico e `--recent` ou `--since` isolados incluem todos os estados. O leitor de árvore não move arquivos. Use `pose followups --open` para ver pendências inclusive de specs encerradas. O JSON simples mantém o array. Use `--envelope` para ver seleção, cobertura e contagens. O MCP mantém a lista completa por padrão. Para usar a nova visão, envie `discovery_contract=spec-discovery/v2` e confirme o mesmo contrato na resposta. Flag desconhecida, valor ausente, `--since` ilegível, negativo ou fora do intervalo e `--recent` não positivo saem com 2 antes de listar qualquer coisa (spec `pose-cli-mcp-operation-results`); `--recent` sem valor significa 10. `specs facts <slug>` aceita `--json` em qualquer posição e recusa o resto. O MCP `pose_list_specs` recusa os mesmos valores, argumento desconhecido, `0` explícito em `recent` ou `limit`, `null` explícito e `sort` diferente de `date` ou `slug`. Com `--json`, uma falha operacional de `specs`, `specs facts`, `start` ou `close --plan` é um resultado de operação com outcome `failed` e causa tipada, saída 1.
- `spec-format` — inspeciona e migra especificações para o formato cronológico com prefixo de data (`migrate <slug>|--all [--format folder|flat] [--dry-run]`, `status`). Força a preservação de envelopes de diretório quando houver arquivos acompanhantes (`amendments.jsonl`).
- `path` — mostra onde o layout da instância guarda cada caminho de `.pose/`, escrito no vocabulário de qualquer layout, um por linha (`--absolute` para caminhos absolutos). Scripts e passos de CI leem por ele em vez de fixar um layout.
- `spec-transfer` — transfere explicitamente a autoridade de uma spec entre projetos. `preview` emite um plano JSON determinístico, vinculado a digest, sem escrever arquivos.
O mapa de requisitos é explícito (`R1=equivalent:R1`, `R2=withdrawn`, `-=pending:R3`); `apply` exige o mesmo digest e um `--authorize-project` para cada repositório afetado, e `resume` valida os planos e recibos salvos.
A operação só é permitida quando origem, destino e cada projeto afetado adotaram review-policy schema 4 (`qualified_artifact_refs_version: 1`, `spec_authority_transfer_version: 1`).
Dependências e memberships atuais passam a seguir o redirect verificado; a tool MCP `pose_spec_transfer_status` lê o journal somente dentro do projeto autorizado. `--mode reconcile-terminal` retira uma spec coordenadora para um executor que já está `done` com closeout terminal no próprio projeto: o arquivo do executor nunca é escrito (o apply só confere o digest), o mapa é N:M sobre todo requisito de origem e pode apontar outra spec com `destination_ref`, `withdrawn` exige `rationale` e `pending` exige `rationale` e uma spec alvo aberta, registrada no redirect schema 2 como `open_obligations`; `--map-file` lê o mapa em JSON.
Motores sem esse modo recusam planos e redirects schema 2.
Não há commits, pushes nem adoção automática de política.
Specs divididas em seções sem um único `spec.md` são reportadas como não suportadas, sem reescrita.
- `new-spec` — cria uma nova spec com frontmatter padrão e as 7 seções de engenharia. Por padrão grava o arquivo plano datado `.pose/project/specs/YYYY-MM-DD-<slug>.md`; `--folder` grava `YYYY-MM-DD-<slug>/spec.md` e `--legacy` grava `<slug>/spec.md`, todos sob [`.pose/project/specs/`](.pose/project/specs/).
- `new-adr` — cria ADR com template padrão usando slug determinístico.
- `new-roadmap` — cria roadmap governado em `.pose/project/roadmaps/` a partir de [`.pose/governance/templates/roadmap.md`](.pose/governance/templates/roadmap.md): frontmatter flat (`status: draft|active|done|abandoned`, `depends_on:` entre roadmaps) + milestones como seções `## Milestone: <id>` com bullets flat (`- after:`, `- target_start:`, `- target_due:`, `- specs:`). O `check` valida membership única em roadmaps ativos, DAG de milestones/roadmaps, datas e a resolução das refs tipadas; `pose_spec_readiness` resolve essas refs de verdade (milestone satisfeito = specs done; roadmap satisfeito = status done). Datas são planejamento; o realizado deriva de eventos.
- `new-knowledge` — cria artefato em [`.pose/knowledge/`](.pose/knowledge/) a partir de [`.pose/governance/templates/knowledge.md`](.pose/governance/templates/knowledge.md) com frontmatter obrigatório (`type`, `owner`, `sensitivity`, `created_at`, `last_reviewed_at`, `expires_at`). Calcula `expires_at` pelo TTL (default 30d, máximo 90d).
- `validate` — executa a matriz declarativa em [`validation-matrix.json`](.pose/governance/validation-matrix.json): checks por stack, overrides por módulo, severidade (`required`/`optional`) e modo (`strict`/`tolerant`). `--json-out`/`--junit`/`--sarif <path>` (`--json <path>` continua funcionando como alias depreciado de `--json-out <path>`) emitem o resultado estruturado versionado (schema 1) a partir de um único modelo canônico: IDs estáveis de check (`<module>/<stack>/<name>`), metadados de comando, tempo, severidade, outcomes distinguíveis (`pass|fail|error|skipped` — falha de infraestrutura nunca se disfarça de falha de check), motivos determinísticos de skip, saída capturada com limite e redação de segredos (apenas valores de env configurados; o ambiente herdado nunca entra no resultado). A saída em texto continua autoritativa; os formatos de máquina são aditivos. A semântica específica do POSE sobrevive às projeções JUnit/SARIF via extensões documentadas (sufixo de classname / propriedades `pose/*`).
  **Guardrails de runtime:** todo check roda sob timeout (`timeoutSeconds` por check, `defaults.timeoutSeconds`, default seguro 600s) e teto de saída (`defaults.maxOutputBytes`, default 1 MiB); violar qualquer um encerra o process group e registra o estado explícito (`limit_state: timeout|output-limit`). Checks marcados `isolation: "required"` nunca rodam localmente — são pulados com motivo legível por máquina e exportados por `--emit-plan <file>`: um envelope de plano de execução vinculando projeto, spec, plano de checks, digest da matriz, git HEAD e um slot de aprovação a ser carimbado com identidade de execução expirável antes que o Harness possa executá-lo.
  **Escopo por mudança:** `--changed-from <rev> [--changed-to <rev>]` seleciona deterministicamente o conjunto mínimo seguro de módulos — módulos com arquivos alterados (rastreados e não rastreados), dependentes transitivos via arestas `dependsOn` em [`module-metadata.json`](.pose/governance/module-metadata.json) e alargamento por política (criticidade `high` ou `critical` sempre roda).

Os nomes alterados são lidos delimitados por NUL, e um rename nomeia a origem e o destino.

Cada arquivo alterado seleciona o módulo dono mais específico, todo módulo que envolve esse dono (o módulo raiz envolve todos), todo módulo abaixo dele (um gitlink ou diretório substituído altera o que está abaixo) e todo módulo cujo `dependsOn` declarado o contém, está abaixo dele ou é a raiz `.`, mesmo depois que essa dependência é apagada.

Um arquivo que nenhum módulo possui seleciona o módulo raiz.

Metadados de módulo que não decodificam interrompem a seleção (execução completa com `--carry`, erro com `--changed-from`).

Uma mudança fora de todos os módulos roda todo módulo que não declara `"selfContained": true` nos seus metadados (na incerteza, prefere-se execução segura; a declaração afirma que os checks do módulo só leem o próprio diretório e os módulos de `dependsOn`); checks não selecionados são registrados como skipped com o motivo da seleção e `--explain` imprime cada decisão.

Revisões ficam confinadas a uma gramática segura; sem as flags, a validação completa é inalterada.

  **Checks carregados:** `--carry --json-out <results_path>` renova o resultado canônico em vez de rodar a matriz inteira de novo.

Ele usa o resultado canônico atual como base quando a base é comparável: mesmo schema, modo, digest da matriz e `engine_version` (a versão do motor mais a revisão VCS da qual o binário foi compilado; um build de árvore modificada nunca carrega), sem filtro, não cancelada (um sinal cancela o run inteiro, mesmo um só com checks carregados), com `material_clean` registrado (validou uma cópia de trabalho inalterada do próprio head: nenhum material rastreado ou não rastreado e não ignorado mudou, e o HEAD não se moveu durante o run, segundo o reflog dele e de todo submódulo; mudanças de modo contam qualquer que seja `core.fileMode`, e todo submódulo precisa estar no commit registrado, sem submódulo aninhado, verificado antes da leitura do plano e no fim do run; uma spec cujo material o motor não consegue calcular continua indisponível em qualquer run limpo e não recusa a base), com `git_head` ancestral de `HEAD`, cópia de trabalho limpa agora nos paths materiais sistema de arquivos que diferencia maiúsculas, sem diretório com casefold no caminho até um módulo ou uma dependência, nenhum módulo alcançado por symlink ou compartilhando diretório com outro módulo, nenhum symlink rastreado cujo path ou alvo esteja num módulo que não seja a raiz ou num `dependsOn` declarado (ou cujo alvo saia do repositório), inclusive na árvore de todo submódulo (um submódulo sem checkout ou com submódulos aninhados recusa), nenhuma dependência declarada fora do repositório ou escrita como path não limpo ou que resolve por symlink (rastreado ou ignorado), apenas paths ASCII de módulo e dependência, nenhuma entrada de índice marcada assume-unchanged ou skip-worktree, e nenhum id de check definido duas vezes e metadados de módulo da cópia de trabalho iguais aos do HEAD.

Os nomes alterados são lidos com todo gitlink visível, qualquer que seja a configuração do Git.

O head é fixado antes do planejamento, e um run cujo HEAD se moveu registra seus bindings de material como indisponíveis.

Roda os módulos que as regras de escopo por mudança selecionam entre o head da base e `HEAD`; o arquivo do resultado canônico e os registros administrativos derivados que o binding de material ignora (arquivos de dados ainda regulares nos diretórios de registros derivados sob `.pose/`: índices, resultados, estado, assessments e registros de revisão; a matriz de validação continua material) não contam como mudança.

Um módulo cujos checks não estão todos na base também roda.

Todo outro check mantém o resultado da base, inclusive o desfecho, e registra `carried_from` (o head em que rodou, mantido em carregamentos encadeados) e `carried_generated_at`; o índice de entrega lê esse head no resultado, então o frescor da evidência julga o commit que um check carregado realmente observou.

Uma falha carregada continua reprovando o run.

Qualquer condição não atendida roda tudo, e `carry.reason` diz por quê. `carry` registra a base, o número de arquivos alterados e o motivo de cada módulo selecionado, e `counts.carried` os checks reaproveitados. `--carry` não combina com `--module`, `--stack`, `--workspace`, `--root-only`, `--changed-from` ou `--changed-to`.

Com `--report`, o relatório lista os checks carregados em `## Carried Checks`, cada um com o resultado, o head e o horário em que rodou, nunca entre os comandos executados ou os resultados; quando todos os checks foram carregados, ele diz que nenhum comando rodou.

  **Checks respondidos pelas fatias:** um check que roda os testes Go em fatias (qualquer check que não seja o próprio `go`) recebe um arquivo em `POSE_VALIDATE_TEST_RECORD` e pode listar nele os testes que rodou: a linha `pose-validate-test-record 1`, depois `shard <k> <n>` para uma fatia de um pacote, depois a saída de `go test -list` com a própria seleção e pacotes. Um check que é exatamente `go test <./pacotes> -run <padrão> -count=1` (pacotes do próprio módulo nomeados por path, nenhuma outra flag, nenhum ambiente próprio, sem `GOFLAGS`, sem subteste no padrão) espera os outros checks e não roda quando todo pacote que ele nomeia foi rodado inteiro por checks que passaram — todas as `n` fatias dele, ou um check que o rodou inteiro — e o padrão seleciona ao menos um dos testes deles: passa com `derived_from` nomeando esses checks. Senão roda como antes. Um registro ilegível não responde nada.

  **Concorrência:** os checks rodam até `--jobs <n>` ao mesmo tempo (padrão: metade dos núcleos, limitada pela memória disponível, cerca de 1,5 GiB por check, e por 8); os resultados são mostrados e registrados na ordem da matriz, seja qual for a ordem em que terminem, e o relatório registra `jobs` e `wall_seconds`. `--jobs 1` e `--verbose` rodam um de cada vez. Um check marcado `exclusive: true` roda sem nenhum outro em execução: os checks anteriores terminam antes, então seu `when` pode depender deles, o que o de um check concorrente não pode — o `when` de um check é lido quando ele vai começar. A execução termina com seu tempo de parede ao lado da soma dos checks e os checks mais lentos. Uma interrupção ou SIGTERM encerra o grupo de processos de cada check em execução (no Windows, seu processo) e não inicia mais nada; esses checks são registrados com `limit_state: cancelled`, a execução fica `fail` e sai com 1, e um segundo sinal age na hora. O `--jobs` padrão segue a folga de memória e a cota de CPU do cgroup, quando há um.

  **Checks Go vazios:** um check `go test` que seleciona testes com `-run` ou `-skip` e sai com 0 reprova com `limit_state: no-tests` quando as linhas de resultado do Go relatam que todo pacote não rodou nada, porque o Go sai com 0 quando um padrão não seleciona nada. Um check sobre vários pacotes passa quando algum deles relata ter rodado testes. A regra lê o resumo do Go e não é prova de que um teste rodou; só uma forma simples é julgada — pacotes, depois `-run`, `-skip`, `-count`, `-timeout`, `-parallel`, `-cpu`, `-outputdir`, `-v`, `-short`, `-failfast`, `-race`, `-cover`, `-covermode`, `-coverpkg`, `-tags` e `-p` — e qualquer outra flag, `-args`, `--`, um argumento posicional depois dos pacotes ou `GOFLAGS` com aspas deixa o check com o resultado do próprio Go.
  **Classes de evidência:** todo check declara o `evidenceClass` que produz a partir de um vocabulário fechado — `build`, `unit`, `integration`, `e2e`, `reachability`, `a11y`, `design-system`, `contrast`, `visual-regression`, `lint`, `typecheck`, `security-scan`, `contract`, `structure`, `smoke` —, o mesmo que os review profiles podem exigir; um check fora dele é recusado, e um check sem classe não contribui nada quando uma review coleta evidências. `--report` grava um relatório com os comandos que esta execução rodou e o resultado, e deriva o outcome deles.
- `update` — atualização completa em comando único: verifica e atualiza automaticamente o binário executável do `pose` para o release mais recente do GitHub, sincroniza scaffolds, regras, workflows e configurações MCP (`--force`), e migra o schema da instância (`.pose/schema-version`). Um update comum mescla `POSE.md`/`AGENTS.md` (as seções da instância mantêm o conteúdo; uma edição da instância que a mesclagem não conseguir manter vai para `<file>.pose-backup`, e uma seção que ainda bate com o que o POSE escreveu por último é apenas substituída), entrega o maquinário — fazendo backup só dos arquivos que a instância editou desde que o POSE os entregou, conforme o digest registrado em `.pose/knowledge/state/machinery-manifest.json` — e semeia a configuração ausente da instância; `--force` também reexecuta o `install` sobre a instância, o que redefine os manuais por inteiro. Use `--dry-run` para pré-visualizar ou `--no-self` para pular a autoatualização do binário. Uma execução que entregou seus arquivos mas encontra o estado da própria instância inválido reporta isso pelo gate final e não desfaz nada. Downgrades são sempre recusados.
- `index` — gera `repo-map.json`, `services.json`, `packages.json`, `spec-graph.json` e `roadmaps.json` (grafo de `depends_on`/`priority` das specs, cache para pose-mcp) em `.pose/index/`, incluindo metadados operacionais por módulo a partir de [`module-metadata.json`](.pose/governance/module-metadata.json).
- `report` — gera relatório versionável em `.pose/knowledge/reports/` com metadados de execução, histórico mínimo por task (`.pose/knowledge/reports/history/`) e diff de campos estáveis.
- `knowledge-check` — gate duplo: (1) valida o frontmatter de cada artefato em [`.pose/knowledge/`](.pose/knowledge/) contra a rule (`type`, `sensitivity`, `expires_at`, TTL ≤ 90d), e (2) conta backlog vencido contra `--max-overdue`. Em `--strict` ambos os gates falham com exit 1.
- `recurrence-check` — analisa [`o history JSONL`](.pose/knowledge/reports/) procurando `task_slug` com `≥ --threshold` ocorrências em `--window-days` (default 3 em 14d). Ignora `outcome=pass` por padrão (recorrência problemática é falha repetida), mas um `pass` encerra as falhas anteriores do seu próprio cluster `stable_hash`: só contam as falhas posteriores ao último `pass` do cluster, ou sem nenhum `pass` na janela, e o `pass` de outro `stable_hash` não encerra nada. Clusters encerrados não são sinalizados e aparecem como findings `resolved` e em `recurrence.resolved_clusters`; `--include-pass` conta todos os registros como antes. Uma task cujas execuções consecutivas alternam entre passar e não passar pelo menos `--flap-threshold` vezes na janela (default 4) aparece como aviso `flapping` e em `recurrence.flapping_keys` (spec `pose-recurrence-flapping-signal`); isso nunca muda o código de saída, porque um resultado instável é sinal para investigar, não recorrência. Quando flagged, aponta para [`recurrence-escalation.md`](.pose/governance/workflows/recurrence-escalation.md).
- `recurrence-effect` — fecha a aresta de feedback: `--register` vincula um escalonamento à sua intervenção (`rule:|workflow:|spec:<nome>`) e à janela de observação no `interventions.jsonl` append-only; o relatório compara a taxa de recorrência (e, opcionalmente, a telemetria de `pose report --duration-seconds/--cost-usd`) antes/depois por intervenção, com avisos de qualidade de dados (amostra esparsa, janela incompleta). Vereditos `INEFFECTIVE` exigem follow-up governado; `--fail-ineffective` torna isso bloqueante por política. A agregação é por task/context apenas — nunca por indivíduos.
- `extension install|list|remove|verify` — ciclo de vida de extensões assinadas (spec pose-extension-catalog-lifecycle): um pacote é um diretório com `extension.json` (id, version, kind: `skill|workflow|rule|import-adapter`, `pose_schema_range`, `files`, `permissions`, opcionalmente `conflicts_with`, `provenance`) mais `files/<alvo-relativo-ao-repo>` para cada path declarado.
Alvos ficam confinados a `.agents/skills/`, `.pose/governance/workflows/`, `.pose/governance/rules/`, `.pose/governance/templates/` e precisam cair dentro das `permissions` declaradas pelo próprio pacote.
Extensões são **apenas dados** — o ciclo de vida nunca executa nada vindo de um pacote. `install`/`remove` aceitam `--dry-run`, exigem consentimento explícito (`--yes`) e são transacionais: qualquer falha no meio da transação desfaz todos os arquivos já escritos.
Um alvo em conflito (pertencente a outra extensão, ou arquivo existente não rastreado) bloqueia a operação salvo `--force`; um arquivo gerenciado modificado localmente bloqueia o `remove` salvo `--force` (modificações do usuário são preservadas por padrão).
Pacotes não assinados são rejeitados a menos que `--allow-unsigned` seja passado explicitamente; a verificação de assinatura roda `cosign verify-blob` contra a identidade que o próprio `provenance.signer`/`provenance.issuer` do pacote declara.
Extensões instaladas são registradas em `.pose/governance/extensions.lock.json` (id, versão, digest por arquivo, provenance, status da assinatura) — read-only via MCP com `pose_extension_list`; `install`/`remove` permanecem exclusivos da CLI por decisão de design (o POSE nunca expõe ferramentas de escrita genéricas via MCP).
Um manifesto com `revoked: true` é sempre rejeitado.
- `skills-check` — gate de conformidade do Agent Skills (spec pose-agent-skills-conformance): todo `.agents/skills/<slug>/SKILL.md` precisa declarar `name` (igual ao seu diretório), `description`, `when_to_use` mais os metadados aditivos de compatibilidade do POSE `pose_schema_range` (`"min-max"` contra `.pose/schema-version`), `clients` e `capabilities` (separados por vírgula). Todo link markdown relativo precisa resolver dentro do repositório (sem escapar do path); o conteúdo é varrido offline em busca de instruções inseguras (estilo `curl | sh`, `--no-verify`, verificação TLS desabilitada) e de strings com forma de segredo (defesa em profundidade, não substituto do gate dedicado de secret scanning). Declarar o cliente `claude-code` exige um symlink real `.claude/skills` em `scaffold.ClaudeSkillLinks`. `--strict`/`--tolerant` espelham o `check`.
- `lint-spec` — verifica se cada seção do `spec.md` (Intent, Requirements, Technical Plan, Tasks, Validation, Final Report) tem conteúdo real, não apenas placeholders HTML. **`--ready-check`** aplica a **Definition of Ready** (gate de ENTRADA): Intent/Requirements/Technical Plan preenchidos, acceptance criteria com IDs estáveis (`- R<N>:`) e `depends_on` sintaticamente válido — sem exigir Validation/Final Report (a spec ainda não executou).
A Definition of Ready é opt-in: vale para specs criadas a partir do `adopted_at` em `.pose/governance/policy/dor.json` (distribuído vazio), e o `task_type` do frontmatter da spec escolhe quais seções ela exige; depois de adotada, o `check` a aplica na transição `→ in-progress`.
Use `--all` para auditar todas as specs; `--required-only` ignora a seção opcional `Decisions`. **Gate de ciclo de vida:** quando o frontmatter declara `status: done`, exige `completed_at` preenchido e disposição válida em cada follow-up (`[open]`, `[spawned: <slug>]`, `[covered: <slug>]`, `[duplicate: <slug>]`, `[done]`, `[wont-do: <motivo>]`).
Para `spawned`/`covered`/`duplicate`, o alvo precisa referenciar uma spec **existente** (e não a própria) — guarda determinística contra "covered falso" por typo ou slug morto.
Um alvo em outro projeto é escrito qualificado, `[covered: xref:<projeto>/spec:<slug>]`: quando esse projeto está vinculado (`POSE_PROJECT_ROOTS`) a spec precisa existir lá, e quando não está o alvo é aceito, porque a ausência do outro repositório não é prova de que a spec não existe.
Specs legadas (sem frontmatter/`status`) não disparam o gate.
Em qualquer status, avisa quando o ownership de um follow-up aberto está fora do grupo final `(owner:@alias crit:low|medium|high review:YYYY-MM-DD)`, e lê um bullet de follow-up quebrado em linhas como um único item, como o `followups`.
- `followups` — agrega os follow-ups de `Final Report > Follow-ups` de todas as specs, deriva o backlog vivo (`--open`, default) ou completo (`--all`), projeta titularidade (`--owner <alias>`) e reviews vencidas (`--overdue`), e propõe **candidatos a near-duplicate** por similaridade léxica determinística (Jaccard de tokens + `SequenceMatcher`, stdlib; limiar via `--similarity 0..100`, default 60).
Exit 0 por padrão, sem rede; `--fail-overdue` transforma reviews vencidas em gate de política bloqueante baseado em risco.
Os candidatos são pistas mecânicas — o **julgamento semântico** e a **confirmação de reaproveitamento** vivem na camada de agente (skill `pose-spec-closeout`), nunca neste script.
Cobertura das fontes (spec `pose-source-coverage-integrity`): a leitura informa o que não pôde ver. `--json` traz `coverage_complete` e `coverage` (cada perda nomeia o artefato, o tipo e a spec a que pertence quando o nome do arquivo ou um cabeçalho legível mostra), a saída humana imprime `coverage=INCOMPLETE` e cada arquivo não lido, e `--fail-overdue` falha em vez de certificar "nenhum vencido" sobre uma leitura incompleta.
O backlog, `--candidates`, o estado do projeto e `pose state --attention` contam um único conjunto não resolvido: um `[open]` explícito e um bullet sem disposição (o Attention projeta o segundo como `followup-undisposed`).
O mesmo vale para `pose assess tech-debt`, cujo relatório declara os arquivos varridos, os que não pôde ler (incompleto) e os que deixa de fora de propósito (acima do limite de tamanho, binários, gerados), e acha um marcador depois de uma linha muito longa; e para o histórico de reviews: `pose review-check` e `pose review verify` não tomam a última tentativa ou atestação legível como a corrente enquanto existir um registro ilegível que possa ser posterior, e `pose review record` recusa escolher a tentativa que substitui a partir de um histórico com buraco.

Para obter o ID v2 de uma ocorrência, rode `pose assess tech-debt --no-persist --json`.
Na spec em andamento, inclua sob `### Debt commitments` uma lista de primeiro
nível com uma linha `- covers: <id>` por ocorrência. Preserve maiúsculas e
minúsculas do ID completo. Isso registra apenas o compromisso. Consulte
`candidate_refs`, `limitation` e `legacy_id` para reconciliar referências antigas
ou marcadores ambíguos.

Para acompanhar uma pendência entre edições, escreva
`- [open] @id(cache-cleanup) Remover o cache`. Use de 1 a 64 letras ASCII
minúsculas, dígitos ou hífens, começando com letra ou dígito. Preserve a chave e
o slug ao mudar o layout. Ao renomear, use
`- [open] @id(cleanup) @from(spec:old-work#cache-cleanup) Remover o cache`
apenas para a mesma intenção. Confira `alias` e `identity_limit` em
`pose followups --json`.

Os metadados v2 aceitam um grupo final como
`(owner:@core crit:high review:2028-02-29 by:@author)`. Use um alias ASCII
opaco com @ ou `unowned`. A criticidade pode ser low, medium ou high. O campo
by é opcional. A data de triagem inclui o dia UTC indicado e não fixa prazo
de implementação. Um grupo inválido gera diagnóstico e não define responsável
nem data válida. Sem o grupo, a data é desconhecida.

Em `pose followups --json`, os candidatos a encaminhamento ficam separados da
contagem de abertos. Nas rotas spawned, covered e duplicate, o motor percorre
até 16 specs seguindo supersedes. Reconcilie conflitos, ciclos, origem ausente
e destino abandonado. O sucessor não herda o compromisso. No destino concluído,
registre sob `### Follow-up evidence` uma lista de primeiro nível com itens
como `- addresses: spec:origin#cache TestCache`. O motor confere a chave exata
e a declaração do teste. Cabe à pessoa avaliar a pertinência e o resultado.
Consultas preservam as disposições.

**Prévia da triagem residual**

Rode `pose followups --triage <result.json> --json` ou forneça o nome do
arquivo em `triage` no `pose_get_followups`. Use um JSON de até 8 MiB do
diretório de resultados da instância selecionada, sem outros filtros. No
schema 1, informe `baseline_commit` completo, total `inventory.open` e lista
`triage`. Cada linha exige `snapshot_number` positivo e único, `spec`,
`source_ref` correspondente como `spec:work`, `text` e `raw_disposition`
originais. Inclua os campos de responsabilidade originais e `tracked_id`
qualificado quando conhecido.

Compare `historical` e `current` por ID de ocorrência. Confira perdas em
`current_coverage` e nas fontes. A lista atual inclui todas as disposições
registradas e a contagem de abertos exclui lembretes sintéticos. Confirme
manualmente correspondências textuais e possíveis reformulações. Verifique a
baseline em separado. A prévia preserva disposições, não avalia autorização
e não aceita riscos.

**Dimensões do trabalho residual**

Separe a data de triagem do escopo de entrega. Antes do Final Report, na spec
responsável, declare um bloco de primeiro nível por pendência ou marcador coberto.

```pose-residual
subject=spec:work#cache
nature=technical-debt
decision=Keep a local cache
cost=Memory grows with tenant count
trigger=Measure at 100 tenants
implementer=@runtime
urgency=next capacity review
release=v2
consumer=mobile
```

Use a chave exata ou uma chave anterior verificada. Para marcador, use o ID v2
completo e o compromisso explícito na mesma spec.

| Natureza | Campos obrigatórios |
|---|---|
| technical-debt | decision, cost, trigger |
| defect | expected, observed, reproduction |
| incomplete-commitment | requirement, portion |
| evidence-gap | criterion, missing |
| adoption-operation | consumer, action, implementer |
| optional-improvement | value, trigger |

Vincule `requirement=spec:work#R1` e `portion=retry on timeout` citando palavras
contíguas da primeira linha de um requisito único e pendente de uma spec em
andamento. Ao indicar uma release, informe o consumidor afetado. Distinga quem
implementa de quem faz a triagem. Leia `dimensions` em pendências, observações
de obrigações e dívida técnica. Confirme pela evidência original a base declarada
pelo autor. Na ausência de base, o resultado é `unknown`.

Consulte `attention.residual_groups` para IDs de obrigações por natureza e
intenção. Pendências, candidatos, achados e marcadores usam unidades distintas.
Confira efeitos e cobertura antes de agir.

O relatório de obrigações marca um produtor como `incomplete` quando ele perdeu um elemento (uma obrigação recusada pela validação, uma spec ou um registro de review que não pôde ler).
- `review-plan` / `review-check` / `closeout-check` — resolvem um plano determinístico por componente usando metadados governados, overlays tipados e catálogo fechado de tools nativas, e validam tentativas imutáveis contra os digests do escopo e do plano. O opt-in é explícito pela policy de review schema v2 com `component_aware: true` e `component_aware_adopted_at`; pré-visualize a migração sem escrita com `pose review-plan <escopo> --explain` antes de commitar a policy. Tentativas concluídas anteriores a essa adoção seguem auditáveis, enquanto scopes abertos exigem o plano novo. `pose review record` é dry-run por padrão, aceita `--plan-digest` para rejeitar drift e só anexa com `--apply`; tools recomendadas nunca são executadas implicitamente. O closeout hierárquico propaga aprovações por `spec:`, `milestone:` e `roadmap:`. MCP read-only: `pose_review_plan`, `pose_closeout_state`. O JSON de `closeout-check` e de `pose_closeout_state` tipa os bloqueios em `diagnostics` (código, domínio, refs, condição de satisfação; bloqueios em texto que o motor ainda não tipa vêm como `opaque`) e a próxima ação em `next_step`; entradas de `waiting_on` da readiness trazem `code`, e pendências do auto-attest trazem `code`, `source` e `condition` (spec `pose-typed-producer-diagnostics`). Os campos em prosa ficam para pessoas; consumidores leem os códigos.
- `review bundle` / `review attest` / `review auto-attest` / `review verify` / `review record` — review de ponto fixo com opt-in (`review_bundles: true` e data de adoção).
A preparação resume Intent, Requirements, Technical Plan e Decisions sem incluir Tasks, logs de execução, Final Report, lifecycle, atestações ou estado derivado no digest. `--seal` persiste JSON imutável no diretório review-bundles sob uma identidade `rvb-`; atestações ficam em JSON separado e append-only no diretório review-attestations sob uma identidade `rva-`. `auto-attest` extrai evidências correspondentes dos resultados de validação e resolve disposições de ferramentas deterministicamente.
Mudanças semânticas ou de fonte criam um bundle sucessor e delta tipado; mudanças derivadas de closeout não exigem nova revisão.
O fluxo local é offline.
O Conductor pode devolver um envelope Ed25519 opcional somente quando o pin de emissor/chave estiver confiado pela policy.
A saída humana agrupa avisos repetidos e separa tools obrigatórias ativas, recomendadas e adiadas para conclusão; o JSON preserva a proveniência completa.
O selo também registra os contratos de governança em vigor (`component-aware`, `review-bundles`, `evidence-vocabulary`) e os gates que decidem o bundle (reservas, severidades de risco aceito, reuso de critério); a verificação os lê do bundle, e só `require_signed_attestations` é lido ao vivo.
O selo avisa sobre evidência produzida contra um commit diferente do head aprovado.
Quando a árvore no head da selagem difere da do head do sujeito só em registros derivados (registros de revisão, índices, resultados, estado e assessments; nunca um link, um gitlink, diga o `.gitmodules` o que disser, ou governança escrita, como um perfil de revisão, o mapa de componentes ou os metadados de módulo), o bundle registra esse commit como `checkout_head`, fora do digest; uma run delegada faz o checkout selado ali e o registra como `sealed_commit`, e o dispatch confere o head de novo antes de usá-lo.
Um motor anterior ao campo recusa esse bundle.
O selo também registra a identidade da implementação: principal, vendor, modelo, um digest da referência da sessão que selou (nunca a referência) e se ela foi `detected` pelos marcadores de agente da sessão ou `declared` com `--seal --lead <vendor>[/<modelo>]`.
O modelo vem de `--lead` ou de `routing.lead_models` e fica `unknown` caso contrário, o que nunca estabelece diferença de modelo; marcadores de dois vendors deixam o vendor `unknown`.
Selar de novo um conteúdo que um bundle selado já contém devolve esse bundle com a identidade que ele registrou, de modo que um revisor fechando a spec nunca vira a implementação; só um `--lead` que nomeia uma identidade diferente da do bundle vigente sela de novo, e esse selo nomeia o bundle que substitui, de modo que governa independentemente dos instantes de selo; um run comparado com uma identidade substituída deixa de valer.
A identidade é selada, mas não é conteúdo: um bundle selado corresponde a uma preparação que difere dele só pela identidade.
Um critério `passed` de uma attestation precisa citar evidência que o bundle contém, de uma classe que o critério aceita (qualquer uma de suas `evidence_classes`), do componente de que ele trata — evidência de um diretório dentro de um componente não responde pelo componente. `--criterion ID|disposition|evidence|rationale` registra `passed`, `not-applicable` (exige rationale) ou `finding` (nomeia um finding registrado); `--finding ID|severity|disposition|action|evidence[|owner|rationale|review-by|limit]` exige severidade e ação, `accepted-risk` ou `wont-fix` exige uma severidade aceita no selo, um dono, um rationale e uma data de revisão, e `within-limit` exige o id de um limite aceito selado como `limit` e um rationale.
A avaliação é um DAG, e cada etapa nomeia a anterior: o subject de implementação carrega um `implementation_digest` sobre o seu conteúdo classificado apenas — não sobre ids de change set nem refs, de modo que squash ou rebase do mesmo conteúdo preservam a identidade — e quem observa a implementação se ancora ali, não no bundle que vai contê-la.
A evidência selada registra `subject_observation` como `observed`, `carried-forward` ou `unknown`; um resultado que não nomeia commit é `unknown`, nunca atual.
A observação de range de um change set informa quantos commits `base..head` abrange contra quantos ele atribui, porque os paths resolvidos por trailers são atribuídos enquanto o intervalo entre eles é apenas proveniência; ela fica fora do payload selado, então um commit não relacionado nunca torna obsoleta a revisão de um conteúdo que não se moveu.
Um criterion é `mechanical` quando nomeia classes de evidência que um check registrado emite, e `judgment` caso contrário: `auto-attest` responde o primeiro tipo a partir da evidência selada e reporta o segundo como pendência, recusando `--apply` até que um revisor registre uma conclusão para cada um.
Um profile pode declarar `kind` explicitamente para exigir julgamento sobre um criterion que um check também cobre; não pode declarar `mechanical` em um que não nomeia classe de evidência.
Uma tool com escopo de componente cujo componente a matriz de validação declara não rodar check algum (`replaceDefaultChecks` com lista vazia) é planejada com `producer_coverage: none` e pode ser disposta `not-used` com um motivo, porque nada no repositório consegue emitir o que ela pede; em qualquer outro caso uma tool obrigatória ainda precisa passar.
MCP read-only: `pose_review_bundle`. `pose_review_prepare` (read-only) devolve o rascunho do auto-attest e os critérios de julgamento pendentes; `pose_review_attest` (spec `pose-mcp-review-attest-signed-only`, `governance-write`) registra uma attestation pelo MCP só dentro do envelope de um emissor confiável, a prova que `--envelope` verifica; o preview completa um rascunho para um bundle selado (digest do bundle, horário, id e, quando nomeia `confirmed_by`, o digest da confirmação) e devolve os bytes exatos a assinar.
Uma confirmação humana aparece como verificada só quando a claim de autoridade assinada nomeia esse humano.
  **Histórico cru:** todo leitor de histórico da revisão estrutural e do grafo de entrega ignora replace refs e grafts; um repositório com algum deles recebe entradas de revisão diferentes das anteriores, então rode `pose index` e sele de novo. Um change set de trailer que começa no primeiro commit do repositório resolve contra a árvore vazia.
  **Testemunhas de remoção:** um caminho do assunto de revisão removido por uma spec posterior só vale como essa remoção enquanto o Git ainda a mostra: o commit de remoção em `HEAD`, lido cru, sem commit posterior tocando o caminho, em um clone que não seja raso. Do contrário a preparação recusa e pede `pose index`. Uma geração vincula os change sets de `.pose/knowledge/reports/history` como `recorded-change-sets`, então uma publicada antes aparece como não vinculada até o próximo `pose index`.
  **Filhos:** um milestone de um único membro local não tem revisão própria e vale pela aprovação fechada dessa spec, e um roadmap pode declarar `unreviewed_milestones` para milestones com todos os membros terminais, selado pela revisão dele. Fora disso, a aprovação de um milestone ou roadmap vale só enquanto a revisão de cada filho vale: um filho rejeitado, desatualizado, com histórico de atestações perdido ou não fechado sob um pai `done` faz o pai deixar de verificar como aprovado, em `review verify`, `review-check` e no closeout, e o pai se recupera com o filho, sem novo selo. A seleção segue a linhagem de substituição: uma substituição do mesmo conteúdo vem antes do que substitui, sejam quais forem as datas de selo, um `replaces` que nomeia outro conteúdo não conta, e a aprovação de um bundle substituído não é retida.
  **Política de revisão do fechamento (schema 5):** uma instância que adota `pose adopt closeout-review-policy` decide com `milestone_review_required` e `roadmap_review_required` (`never`, `when-justified`, `always`) se o fechamento de um milestone ou de um roadmap exige revisão própria. `when-justified` exige para milestone com mais de duas specs distintas e para roadmap com mais de uma spec distinta e ao menos uma associação de ADR (`adrs: [adr:<arquivo>.md]` no roadmap, `roadmaps: [roadmap:<slug>]` na ADR, ou um link Markdown local em qualquer direção, lido como o CommonMark o lê). `always` exige inclusive para milestone de um membro, e nem a herança do membro único nem `unreviewed_milestones` a enfraquecem.

A revisão de cada membro continua exigida; uma revisão registrada no escopo mesmo assim é verificada como antes e sua rejeição vale; membro ou associação que não resolve nunca concede dispensa.

Um milestone que fecha sem revisão própria mantém o seu exit gate: o gate vai para o plano de revisão do seu único membro, ou do último (o selado quando todos os outros já são terminais), e o fechamento fica bloqueado até que a revisão aprovada de um membro tenha julgado o gate como ele está, ou até que o milestone seja revisado.

Um membro movido por transferência conta no destino, e um milestone ou roadmap citado em `after:`, `consumes:` ou no `depends_on` de uma spec só satisfaz a aresta, e só deixa a spec dependente pronta, depois de fechado sob a política adotada do seu projeto, não pelo status dos membros; um roadmap done fechado pelo recibo volta a oferecer os seus milestones se o fechamento deixar de se verificar.

Com a política adotada, `pose close milestone:<roadmap>/<id>` e `pose close roadmap:<slug>` continuam explícitos em todos os modos e publicam um recibo (`review-closeouts/<milestone|roadmap>/…json` dentro de `.pose/`) com `review: required|not-required`, a chave, o valor, `closeout-review@1` e o motivo (`members=1, threshold>2`); o escopo só é terminal com ele.

Instalações novas adotam `never`/`never`; uma policy existente mantém a regra legada até adotar, `pose setup` mostra as duas, `pose doctor` lista escopos abertos que devem revisão, e roadmaps fechados antes da adoção são verificados pelo contrato com que foram selados.

A aprovação de uma spec em andamento é carregada quando, desde o bundle dela, só commits com trailer de outra spec mudaram os caminhos dela e a atribuição, a projeção do escopo, o plano, os change sets e a base não mudaram: `review verify` dá `ready-to-close` com aviso de que a aprovação foi carregada, e a prova do run que aprovou continua valendo; um commit da própria spec, ou sem trailer de outra spec, num caminho atribuído a ela a devolve à revisão, a menos que o conteúdo volte a ser exatamente o que um bundle selado e aprovado cobre (uma mudança desfeita, por exemplo): esse bundle é a aprovação do conteúdo atual, não um carry-over (spec `pose-review-approval-carries-over-other-scopes-changes`, D3).
- `close` — aplica uma transição de ciclo de vida com gate de review para concluir uma spec, milestone ou roadmap.
A transição só é publicada sobre os bytes que seus gates julgaram, sob a trava de ciclo de vida da spec que start e transfer também tomam (spec `pose-writer-coordination-and-atomic-publication`): uma edição feita enquanto os gates rodavam é um `publish-conflict` que preserva a edição, a autorização é julgada de novo dentro da trava, e um start ou transfer segurando a spec recusa o close com o dono da trava (`start-in-progress` ou `spec-lifecycle-in-progress`).
Estado do Git (spec `pose-git-and-dispatch-snapshot-integrity`): um `git status`, HEAD ou árvore que não pôde ser lido é desconhecido, não limpo — o plano de close bloqueia em vez de selar evidência sobre uma árvore que não viu (um diretório sem repositório é outro fato e mantém o comportamento); o snapshot governado, a checagem de path do bundle e o snapshot de obrigações também tratam status ilegível como desconhecido. `review dispatch` compara o worktree de review com a árvore do próprio commit selado antes e depois da execução, de modo que `assume-unchanged`, `skip-worktree`, troca de tipo ou link não escondam uma edição; a regeneração nativa exige outputs exatos do produtor que permaneçam arquivos regulares; o adapter escreve em stdout ou no output externo, e nomes de diretório não autorizam mudanças no worktree de review, e uma execução que termina depois que o bundle foi superado ou a policy mudou é registrada como `stale`: histórico, não o cumprimento vigente do escopo.
- `continuous-closeout` — persiste e projeta o estado terminal de continuous closeout para workflows de iteração contínua. `status --json` escreve um resultado de operação cujo `data` traz `active` e `terminal`; a saída continua 1 enquanto um escopo ativo não é terminal.
- **Canais de saída** — o resultado (veredito, findings, dados) vai para o stdout e o progresso (passos, uso, falhas do próprio comando) para o stderr, então `pose x --json | jq` é seguro e `2>/dev/null` nunca esconde um finding. `--json` imprime um documento cujo `severity` do finding é a âncora não traduzida; `--quiet` imprime apenas o veredito; `pose validate --verbose` transmite a saída do check em vez de capturá-la. Cor, símbolos e spinner existem apenas em terminal, resolvidos por stream, e respeitam `--color`, `POSE_COLOR`, `NO_COLOR` e `TERM`; `COLUMNS` define a largura de quebra e `POSE_LOCALE` (`en` ou `pt-BR`) o idioma de toda mensagem que o POSE compõe. Exit codes: 0 aprovado, 1 falha de gate, 2 erro de uso.
- `artifact-check` — interpreta as ações exatas de `### Artifacts`, resolve um range base/head explícito ou trailers de commit `POSE-Spec: <slug>` com argumentos Git estruturados e seguros, e reporta findings de resolvability, existence, action mismatch, undeclared e orphan.
Um claim sobre um fragmento de changelog que `pose release prepare` arquivou é resolvido pelo manifest da release, que registra a spec e o digest do fragmento; o prepare nunca edita uma spec.
Um arquivo que uma spec posterior remove não precisa mais existir para as specs anteriores que o declaram `created` ou `modified`: o claim delas é satisfeito — uma aresta `removed-by` em `delivery-integrity.json` — quando a spec posterior declara `removed:` para o caminho, os change sets atribuídos a ela contêm um commit que o apagou (um rename não é uma deleção), e toda mudança que a spec anterior fez no caminho — um merge, uma criação na raiz, uma mudança de tipo ou uma deleção incluídos — é ancestral Git desse commit; uma mudança depois da remoção, uma remoção que a spec nunca executou, um change set que nomeia algo que não é um commit imutável, ou um histórico que o Git não consegue ler — um clone raso incluído; replace refs e grafts são ignorados — mantém o finding de existence, e o finding diz por quê.
Commits que modificam artefatos declarados por uma spec precisam carregar o trailer `POSE-Spec: <slug>` na mensagem do commit para que `artifact-check` e `pose close` atribuam as alterações. `pose report --change-from/--change-to` persiste evidência imutável de change set; `pose index` projeta claims, observações, proveniência reversa e findings em `delivery-integrity.json`.
Os sete arquivos que `pose index` grava são uma geração (spec `pose-index-generation-integrity`): os bytes são escritos em `generations/<id>/` no diretório de índices, os nomes legados são publicados dos mesmos bytes, e o descritor `generation.json` ali — SHA-256 de cada arquivo mais os digests dos inputs de que foram calculados — é publicado por último e é o commit.
O leitor fixa a geração que o descritor nomeia e confere cada arquivo contra ele: um conjunto que não confere (arquivo ausente, substituído, de outra geração, ou descritor ilegível) é `unavailable`, com o motivo, nunca um resultado vazio ou misturado; um repositório que não rodou `pose index` desde este contrato continua funcionando e é reportado `legacy-unversioned`, sem afirmação de coerência.
Um índice gerado editado à mão não tem efeito enquanto a cópia da geração existe (os leitores leem a geração), e num clone sem a cópia torna o conjunto indisponível; nos dois casos `pose index --verify` nomeia o arquivo. `pose index --verify` lê sem gravar e sai com 1 a menos que o conjunto seja corrente, os nomes legados sejam os da geração e seus inputs (specs, roadmaps, policy, metadados de módulo, matriz de validação) continuem valendo.
Uma publicação que falha mantém a geração anterior em vigor e a nova tentativa converge para a mesma identidade; os publicadores tomam uma trava de geração no diretório de índices (ela não espera: um segundo `pose index` é recusado com `index-generation-busy` e não grava nada, e uma trava cujo dono está provadamente morto é recuperada), a primeira publicação de um repositório é marcada como pendente para que uma que não confirmou leia como `unavailable` e não como mistura de duas execuções, uma operação que lê vários índices (o review plan) fixa uma só geração para todos, e um commit cuja durabilidade não pôde ser confirmada é reportado como confirmado; a retenção guarda a geração corrente e as outras mais novas até três, nunca algo com menos de dez minutos, e uma falha de retenção é aviso, não falha de publicação.
Limites: o histórico Git é lido pelo grafo de entrega mas não é fixado pelo descritor, e um clone sem o diretório `generations/` (ignorado pelo Git) confere os nomes legados contra o descritor.
MCP: `pose_delivery_integrity`.
- `artifact-backfill` — propõe proveniência histórica explícita a partir do histórico Git (`--from-git`) e exige `--confirm-spec-edits` antes de aplicar propostas inequívocas às declarações de artefatos das specs.
- `surface-check` / `roadmap-check` — estendem o mesmo grafo com refs tipadas `delivers`, entrypoints de produção, valores fechados de `evidenceClass` e resultados estruturados vinculados ao provenance. Perfis de surface exigem reachability mais integration/ee2e; capabilities compostas exigem integration. Critérios de roadmap podem referenciar apenas refs de entrega registradas, checks ou relatórios de review manual confinados — comandos crus são rejeitados. MCP: `pose_surface_assurance`.
- `state` (spec `pose-project-state-artifact`) — artefato nativo de estado do projeto: responde "qual é o estado atual deste projeto?" em uma leitura, em vez de varrer specs/roadmaps/follow-ups/capabilities/knowledge/reports a cada sessão.
Seções `curated` (resumo executivo, direção atual — prosa humana, preservada literalmente) e `derived` (specs e roadmaps, follow-ups, capabilities, decisões e conhecimento, validação e evidência, arquitetura — contagens e ponteiros tipados, nunca conteúdo copiado). `init` cria a estrutura; `refresh` recomputa as seções derivadas preservando as curadas, carimbando `generated_at`/`baseline_commit`, e só publica sobre o state que leu, então uma edição curada feita durante a renderização é um `publish-conflict`, nunca sobrescrita; um refresh que publicou o state e não conseguiu gravar o histórico diz isso (`state.published=`, log de refresh `result: partial`), e o próximo refresh grava a própria entrada, enquanto `pose state` o informa como `history-not-appended` (spec `pose-writer-coordination-and-atomic-publication`); `--if-stale` só refaz o trabalho quando o artefato já está `stale` (barato de rodar em todo build de CI).
Sem subcomando, valida schema, staleness (idade/commits desde o último refresh, política configurável), **hash por seção** — uma seção derivada editada à mão falha nominalmente (`[TAMPERED]`) — e `refresh_pending` (ver abaixo). `diff` compara os dois últimos refreshes.
Equivalente MCP: `pose_project_state` (o parâmetro `section` busca apenas uma).
Aditivo: um projeto que ainda não gerou o artefato segue válido em todo lugar.
A seção Arquitetura reporta `unavailable` nesta versão — ainda não existe produtor local de export GraphForge.
- `state --governance [--scope <ref>] [--json]` (spec `pose-effective-governance-projection`) — projeção ao vivo, somente leitura, da governança em vigor aqui: para cada contrato do registry, capability opcional (atomic start, contract nodes, causality closeout, referências qualificadas, transferência de spec, reuso de critério, attestations assinadas, identidade verificada) e gate (Definition of Ready, integridade de entrega), se está `supported`, `configured`, `applicable` e `effective`, com códigos de motivo como `not-adopted`, `no-readiness-cutoff`, `legacy-cutoff:<data>` ou `identity-assurance-declared`. `--scope` compara o bundle selado mais recente do escopo — os contratos que ele carimbou — com o que a policy sela hoje. Lê as mesmas funções que os gates chamam e não escreve nada. `pose_project_state` traz a mesma projeção em `effective_governance` (parâmetro opcional `governance_scope`).
- `state --attention` (specs `pose-obligation-projection`, `pose-state-attention`) — resposta ao vivo, somente leitura, a "o que ainda é devido, por quem, restringindo qual fase?".
As obrigações são projetadas dos subsistemas que as possuem — readiness (`depends_on` não satisfeito, Definition of Ready, `blocked` sem causa), closeout e review de specs em andamento (review não aprovada, cada critério de julgamento que um bundle selado ainda deve, bloqueios em texto como `legacy-opaque`), reconciliação de start quando o atomic start está adotado, e follow-ups abertos como dívida residual consultiva — nunca armazenadas uma segunda vez.
Fontes do projeto também são projetadas (spec `pose-attention-projects-every-source`), com origem em `xref:<projeto>/project:<projeto>`: uma marca de revisão de doc aberta (devida pelo dono do doc até `pose docs-review resolve`), um mecanismo de capability com gatilho de obsolescência, uma release mais nova que a última verificada e ainda não verificada, e um finding accepted-risk ou follow-up com data de revisão vencida no registro de review legado mais recente.
Notas de investigação em texto livre não têm estado e não são fonte.
A renderização mostra a cobertura primeiro: um produtor que falhou, ou action requests até a adoção, torna a resposta `INCOMPLETE`, para que um grupo vazio nunca seja lido como nada devido, e uma instalação nova, depois de commitada, lê `complete`.
Depois o que precisa de `--actor` (ou de qualquer pessoa ou papel), depois o que restringe cada fase (`start`, `execution`, `review`, `closeout`, `release`), depois a dívida residual. `--json` retorna o relatório — ids `obl-` estáveis, refs qualificadas, códigos de motivo, condições, destinatários, efeitos, satisfação, conhecimento, espera, um snapshot com digests de revisão/árvore suja/policy/contrato/índice, cobertura por produtor — mais o agrupamento `attention`.
MCP: `pose_obligations` retorna os mesmos ids pela mesma função.
Attention não é gate.
- Read views de governança (spec `pose-governance-read-view-generation`) — consulte `snapshot.read_view` em `state --attention --json` e `pose_obligations`: seu próprio `schema_version: 1`, ID dos inputs observados, versões de engine/parser e bindings de roots descrevem uma operação. O relatório externo permanece em schema version 1. O JSON de review e closeout expõe o mesmo contrato em `read_view`. O ID vincula bytes consumidos, observações de diretório, erros e ausências; revisão, dirty, tamanho e mtime isolados não provam equivalência. `current` descreve somente o instante da auditoria final. Coerência, cobertura por produtor e frescor são dimensões distintas: `unknown` ou cobertura incompleta nunca significam nada devido nem autorização de escrita. Um relatório histórico sem esse binding continua legível e não prova autorização atual.
  A leitura retém no máximo 150.000 observações incluindo entradas de diretório retidas, 512 MiB de inputs retidos, 8 GiB de bytes em streaming (uma leitura de objeto Git cujos bytes só são hasheados passa em streaming e guarda o digest) e 48 MiB de metadados. Ao detectar interleaving, descarta a tentativa e repete a leitura inteira uma vez; outra mudança deixa a cobertura afetada incompleta e o frescor `unknown`. Leitores não suportados e inputs federados sem binding permanecem desconhecidos. Escritores participantes adquirem guards das roots autorizadas antes da reavaliação e os mantêm até a publicação; CAS do destino e verificações do descriptor de índices continuam válidos. Escritores fora desse protocolo, incluindo uma alteração externa restaurada antes da auditoria, ficam fora dessa garantia de exclusão. Nenhum watcher, daemon ou cache entre operações é introduzido.
  O check global de review/closeout compõe um coordenador auditado de seleção/catálogo com operações limitadas por escopo. Um escopo e seus filhos recursivos usam uma closure; os workers compartilham somente o catálogo imutável com binding explícito. Até 16 closures de escopo ficam ativas, ainda limitadas por `POSE_CHECK_WORKERS` ou pelos cores. Findings são retidos até terminarem as auditorias dos escopos e do coordenador. Isso prova seleção coerente e resultados auditados individualmente, sem alegar snapshot simultâneo de todos os escopos concluídos; um escopo esgotado não consome o orçamento de captura do irmão e qualquer perda não resolvida ainda reprova o gate global.
- `action <open|list|show|resolve|cancel|waive|invalidate>` (specs `pose-action-requests`, `pose-action-request-resolution`) — solicitações materiais a uma pessoa ou a um sistema externo que nenhuma outra fonte registra: decisão, aprovação, informação, operação externa ou aceite, com pergunta, opções e consequências, recomendação, destinatário (principal, papel ou `unassigned`), alvos qualificados (`requirement:R4` dentro da spec de origem, ou `xref:…`), efeitos por fase (`--effect closeout:block` deixa a implementação seguir) e um assunto opcional (`--subject requirement:R4` ou `path:<arquivo>`) cuja mudança invalida a resposta registrada para o conteúdo antigo.
Abra uma somente quando uma resposta diferente mudaria materialmente execução, escopo, autoridade, aceitação de risco, closeout ou publicação e nenhuma autorização já dada a cobre.
Cada solicitação é um journal append-only em `.pose/execution/actions/`, lido por inteiro: uma linha com um segundo valor, campo duplicado (inclusive chaves que diferem só na caixa), tipo de evento desconhecido, outro schema, salto de sequência, linha vazia ou sem terminador nunca entra numa view; `action show|list` e o MCP a localizam (linha, offset em bytes, tamanho, SHA-256) como `interrupted-tail`, com uma proposta de truncamento para uma pessoa revisar, ou como `corrupt`, a restaurar do controle de versão — o motor não repara nada (spec `pose-journal-checkpoint-and-lock-recovery`); `open` é preview até `--apply`.
Os alvos são qualificados com o project id atual; quando ele é derivado do nome do diretório (sem `.pose/project.json`, `POSE_DEFAULT_PROJECT_ID` ou vínculo em `POSE_PROJECT_ROOTS`), `open --apply` avisa (no stderr com `--json`), porque um checkout com outro nome registraria outro projeto, e o snapshot das obrigações lista a mesma limitação.
Uma resolução nomeia o `--request-digest` que responde e a `--expected-revision` que leu, traz uma `--idempotency-key` (retry não grava de novo, a mesma chave com outro conteúdo é recusada, uma segunda resposta contra a mesma revisão é recusada) e vem de um ator que detém o papel destinatário em `.pose/governance/policy/actions.json` (`{"schema_version":1,"roles":{"maintainer":["human:<nome>"]},"identity_assurance":"declared|verified"}`); em `verified` exige `--claim <arquivo>` com uma claim Ed25519 de um emissor fixado na policy de review, vinculada a projeto, audience, digest da solicitação, principal e resposta (um principal humano também exige `human_authority_issuers`).
Respondida não é satisfeita: aprovação recusada, aceite rejeitado ou operação externa falha deixam a condição sem atendimento.
O solicitante pode cancelar a própria pergunta; uma dispensa exige a autoridade destinatária e um motivo.
Solicitações abertas são projetadas como obrigações `actor-action` em `state --attention` e `pose_obligations`; o MCP abre solicitações com `pose_action_open` (classe de risco `governance-write`, preview a menos que `apply` seja true) e as lê com `pose_action_requests`; `pose_action_resolve` (spec `pose-mcp-action-resolve-signed-only`, `governance-write`) registra uma resposta só com a prova do principal — assinatura de uma chave registrada para ele, ou a claim de um emissor confiável — e recusa resposta declarada sob qualquer garantia; o preview devolve a declaração a assinar e o comando `ssh-keygen`.
- Escopo de destino de ações (spec `pose-action-target-and-node-scoping`) — origin registra proveniência, targets selecionam relevância e effects selecionam restrições. Scope vazio mantém o artifact de origem inteiro; roadmap ou milestone expande seus membros atuais. Scopes explícitos substituem esse padrão: uma request de alpha pode restringir beta sem bloquear alpha. Artifact inteiro nomeado é restrição inteira; qualificação não o torna parcial. Requests pendentes permanecem visíveis após a origem ficar terminal. Membership desconhecido ou material ilegível declara cobertura limitada e nunca expande para todas as specs. CLI aceita `--effect-json '{"phase":"start","mode":"block","scope":["xref:project/spec:beta"]}'`; MCP `effects` aceita esse objeto junto de strings legadas `"start:block"`. Targets e subjects resolvem o tuple projeto/artifact/kind/ID; subject é relido no artifact registrado. Sob agency readiness adotado, novas aprovações e aceitações exigem `--subject` / `subject` explícito; journals legados sem binding permanecem intactos e declaram que a resposta não detecta mudança de conteúdo. Criação e transições com policy off preservam os padrões existentes. Revisar compatibilidade na release; esta implementação não adota policy.
- Respostas assinadas (spec `pose-signed-action-answers`) — um principal prova uma resposta com uma chave SSH que o projeto registrou, sem serviço externo. `pose identity add [<principal>] --key <file.pub> [--role <papel>] --apply` grava a chave em `keys` no `.pose/governance/policy/actions.json` (apenas `ssh-ed25519` e `sk-ssh-ed25519@openssh.com`; uma chave pertence a um principal; arquivo de chave privada é recusado); sem principal, sugere `human:<nome>` a partir da identidade git, que é um nome, não uma prova. `pose identity list [--json]` mostra principals, papéis e fingerprints; `pose identity remove <principal> [--fingerprint <fp>] --apply` impede respostas futuras de uma chave sem mexer em papéis nem em respostas já registradas. `pose action resolve … --sign <chave privada>` assina com o próprio `ssh-keygen -Y sign -n pose-action-answer` do usuário (o POSE nunca lê a chave); `--signature <arquivo>` anexa uma assinatura feita em outro lugar sobre os bytes exatos que `pose action statement <act-id> --actor <p> --answer <a> --idempotency-key <k>` imprime, que vinculam projeto, id e digest do request, ator, resposta e chave de idempotência.
O POSE verifica o SSHSIG nativamente, registra declaração, assinatura e chave na resposta, e `pose action show` verifica de novo a partir do journal.
Uma resposta assinada é `verified` sob qualquer garantia; com `identity_assurance: verified` a resposta precisa da assinatura de uma chave registrada ou da claim de um emissor confiável — dois emissores de prova de identidade, sendo o Harne8 um emissor.
A presença segue o contrato explícito de canal abaixo. `pose doctor` (`actions.keys`) avisa quando um humano com papel sob garantia verified não consegue provar resposta, ou só assina com chaves que não provam presença (erro com `require_presence`).
- Validação de scopes de policy (spec `pose-policy-scope-validation`) — `identity_assurance` e `reviewer_independence` aceitam apenas as chaves exatas `spec`, `milestone` e `roadmap` em todas as schemas suportadas, inclusive com policy desabilitada. Chaves vazias, erros de digitação, espaços, variações de caixa e kinds futuros são recusados com campo, chave e kinds suportados; não há normalização ou reparo automático. Metadados top-level desconhecidos continuam permitidos. A recusa mais estrita é breaking e exige classificação major, sem migração ou adoção automática. Preparação atual, `state --governance` e MCP `pose_project_state` diagnosticam a policy inválida sem projeção parcial de proteção. Uma baseline Git protegida com seletor inválido interrompe nova preparação em vez de virar aviso de contrato desprotegido. As entradas de governança descrevem configuração global e nomeiam os kinds protegidos; `--scope`/`governance_scope` acrescenta contexto de bundle histórico, não efetividade individual. Seletores de contexto malformados são recusados. Registros históricos selados e gates estampados permanecem legíveis e intactos; falha na avaliação da policy atual não invalida esses registros retrospectivamente.
- Presença humana (spec `pose-proof-presence-channel-parity`) — preserve papéis e chaves ao migrar explicitamente `.pose/governance/policy/actions.json` para `schema_version: 2`.
A presença fica desabilitada por padrão; com `require_presence: true`, escolha `presence_scope: "universal"` ou `"sshsig"`.
Universal exige uma assinatura SK registrada com asserção autenticada de user-present para toda resposta humana, inclusive com issuer.
O escopo SSHSIG exige essa prova quando uma assinatura SSH é fornecida; respostas apenas por issuer ficam explicitamente fora desse escopo e não estabelecem presença.
Uma claim de issuer pode acompanhar a assinatura SK, mas toda prova fornecida precisa verificar.
Grants de identidade, autenticação de Portal e apenas user-verification não são presença.
Agentes não ganham garantia de presença humana.
A policy schema 1 habilitada exige migração antes de novas respostas humanas; escopos desconhecidos são recusados e motores antigos rejeitam schema 2.
A mudança é breaking, com classificação de release major e sem adoção automática de policy.
Previews divulgam a policy atual como not-evaluated e nunca solicitam toque.
A releitura histórica reverifica a prova registrada, divulga a asserção da chave separadamente da identidade e mantém o requisito histórico de presença como não registrado, sem impor o escopo atual retrospectivamente.
Uma asserção verificada não atesta a origem do hardware nem quem tocou a chave.
- Setup guiado (spec `pose-setup-command`) — `pose setup` mostra, num só lugar, a identidade do projeto, principals e chaves (com o principal que a identidade git sugere, que é um nome e não uma prova), o gate de pre-commit, capacidades em vigor, capacidades novas desde a última revisão de configuração, o que precisa de setup, se a configuração está commitada e um próximo passo com seu comando. Num terminal oferece cada passo aberto — o hook, registrar uma chave com o papel `maintainer`, cada capacidade nova (adotar, recusar ou adiar com motivo) — e só o executa depois de um sim explícito; com `--json`, `--no-input` ou sem terminal não muda nada. Nova significa desligada, não decidida e introduzida depois de `reviewed_version` em `.pose/governance/policy/adoption-decisions.json` (toda capacidade desligada e não decidida quando não há registro); uma instalação nova registra a versão do engine, decidir a última capacidade nova a avança, e um adiamento é perguntado de novo sob um engine mais novo. `pose install` termina com `pose setup` como próximo passo, `pose update` nomeia as decisões pendentes em vez de "Nada a fazer", e `pose doctor` as relata como passo `next` (`setup.capabilities`).
- Spec de onboarding (spec `pose-onboarding-spec`) — uma instância nova começa com uma primeira spec governada, `.pose/project/specs/<data>-pose-onboarding.md` (draft, no idioma da instalação): adotar o POSE é o primeiro trabalho do projeto, com requisitos de identidade declarada, um maintainer que consegue provar respostas, o gate de commit, os padrões de capacidades revisados e a instância commitada, tarefas que apontam para `pose setup`, uma decisão registrando os padrões, e checks (`pose doctor`, `pose check --strict`). Ela passa no lint, no check estrito e na Definition of Ready como está. `pose setup` aponta `pose start spec:pose-onboarding` primeiro e, quando todo outro passo está feito, `pose close spec:pose-onboarding`. Só uma instalação que cria a instância a escreve; `pose update` e uma reinstalação nunca a criam nem a sobrescrevem.
- Revisão de configuração (spec `pose-update-configuration-review`) — quando `pose update` encontra capacidades que este projeto não decidiu para o engine que roda, escreve `.pose/project/specs/<data>-pose-configuration-review-<versão>.md` (draft, um requisito por capacidade com efeito, versão e recomendação) e abre um decision request por capacidade (`adopt`, `decline`, `defer`; `adopt` recomendado para capacidade que instâncias novas recebem), endereçado ao papel `maintainer` e restringindo só o closeout da spec de revisão. O update não adota nada. O maintainer responde com `pose action resolve` (assinado quando a policy pede, ou via MCP com `pose_action_resolve`) ou num prompt do `pose setup`; `pose adopt --request <act-id> [--apply]` aplica um request respondido — adopt liga a capacidade datada daquele dia, decline e defer registram a decisão com o motivo da resposta e o id do request — e recusa request aberto, cancelado ou alheio. Um segundo update da mesma versão não pergunta de novo; `pose setup` lista requests de revisão abertos com o comando de resposta e os respondidos ainda não aplicados.
- Readiness por fase (spec `pose-phase-scoped-readiness`) — `pose_spec_readiness` com `phases: true`, e `state --attention --scope spec:<slug>`, informam por fase (`start`, `execution`, `review`, `closeout`, `release`) se ela está `clear`, `restricted`, `partially-restricted` em nós nomeados ou `unknown`. Uma fase só é `clear` quando nenhuma obrigação a restringe e todo produtor que poderia restringi-la foi lido; uma restrição só em `R4` aparece como parcial, com a nota de que a independência do restante não está demonstrada. `ready` mantém o significado legado: elegibilidade parcial nunca o torna verdadeiro.
- Capacidades governadas (spec `pose-governed-capabilities-default-on-new-instances`) — agency readiness, contract nodes, atomic start e causality closeout com o overlay `structural-materiality@1`.
Uma instância nova adota as quatro: quando `pose install` cria `.pose/governance/policy/review.json`, grava as chaves, data atomic start, causality closeout e o overlay com o dia da instalação e registra cada adoção no log.
Uma instância que já tem policy de review não adota nada na instalação, e `pose update` nunca adota, mesmo quando semeia uma policy ausente. `pose adopt <capability>` mostra as chaves de que uma capacidade precisa e `--apply` as grava, datadas com hoje ou `--date YYYY-MM-DD`, para que trabalho criado antes da data não seja rejulgado; adotar uma capacidade já adotada mantém a data, `--off` remove as mesmas chaves, e um resultado que o leitor da policy recusaria nunca é gravado. `state --governance` aponta o comando para cada capacidade não adotada.
Toda capacidade adotável está num catálogo único (spec `pose-capability-catalog`): as quatro acima, reuso de critérios, a Definition of Ready, os overlays de review (`overlay:<profile>`), referências qualificadas e transferência de autoridade de spec (que sobem o `schema_version` como o contrato delas exige), atestações assinadas e identidade verificada. `pose adopt --list` mostra cada uma com seu estado — `on`, `off`, `declined`, `deferred` ou `needs-setup` —, o que muda no dia a dia, desde qual versão e se uma instância nova a recebe (`--json` para os mesmos dados); uma instância nova adota toda capacidade que o catálogo marca como padrão, inclusive a Definition of Ready e o reuso de critérios.
Capacidade com requisito desligado, ou com pré-requisito faltando (um emissor confiável, uma audience de autoridade), é recusada com o que falta; `--off` é recusado enquanto outra capacidade adotada depender dela. `pose adopt <capability> --decline --reason <texto>` ou `--defer --reason <texto>` registra em `.pose/governance/policy/adoption-decisions.json` que o projeto olhou e decidiu não adotar agora, para não ser perguntado de novo; adotar depois limpa o registro, e o arquivo nunca é enviado a outra instância.
O mapa de papéis de uma instância nova em `.pose/governance/policy/actions.json` não nomeia ninguém, e `pose doctor` lista nomeá-los como próximo passo.
Uma instalação nova não tem aviso em `pose doctor`: profiles de milestone e roadmap só contam quando o projeto tem roadmap, e a cobertura de classes de evidência lê apenas os checks obrigatórios das stacks distribuídas que algum módulo usa (todo check de teste e build distribuído declara sua classe).
- Efeitos governados (spec `pose-governed-effect-enforcement`) — opt-in com `agency_readiness_version: 1` em `.pose/governance/policy/review.json`. Depois da adoção, uma action request não satisfeita recusa a transição que restringe no ponto de escrita: `pose close` recusa com `close.refused.action-request-pending` e a mensagem da solicitação, `closeout-check` / `pose_closeout_state` informam o diagnóstico tipado e `next_step: answer-action-request`, o continuous closeout não conclui, `pose start --apply` recusa um plano restrito no start (um preview feito antes de a solicitação ser aberta fica stale no apply) e `pose release prepare` recusa — inclusive no dry-run — enquanto uma solicitação restringe a release de uma das specs da release. Cada gate recalcula a restrição quando roda; uma aprovação recusada continua recusando. Só action requests são aplicadas aqui: dependências, review e evidência mantêm seus próprios gates. Sem adoção, as solicitações aparecem no Attention e não restringem nada, e `state --governance` reporta a capability como suportada e não adotada.
- Transferência de spec e action requests (spec `pose-transfer-preserves-obligations`) — `spec-transfer preview` lista as action requests da spec de origem em `action_requests` com uma disposição: `invalidate-in-source` para uma solicitação aberta ou respondida, `history-only` para uma já encerrada. Quando a origem é aposentada, cada solicitação aberta ou respondida recebe um evento de invalidação vinculado à operação, para que uma transferência retomada o registre uma única vez; uma solicitação aberta depois do preview torna o plano stale. Solicitações e respostas ficam vinculadas ao seu projeto e não concedem nada no destino, que reabre a solicitação se ela ainda se aplicar; mesmo slug e mesmo id de requisito em dois projetos nunca compartilham uma solicitação.
- `close spec:<slug> --plan|--apply|--resume` (spec `pose-recoverable-closeout-plan`) — o closeout como plano ordenado e recuperável calculado a partir do repositório: contexto (spec em andamento, nenhuma mudança não commitada fora dos paths que o plano escreve), evidência e índice (validate em `results_path`, depois `pose index`, em par), selagem, attestation mecânica (`--reviewer` nomeia a execução revisora; nunca inventada), julgamento, verificação e a transição guardada. `--plan` mostra o plano (também em `--json`); `--apply [--digest <digest do plano>]` recusa um plano que não corresponde mais ao repositório, executa os passos mecânicos e para com saída 3 num julgamento pendente, listando-o com as refs de evidência selada (`closeout_plan.evidence`) e um comando de attest preenchido com elas, um `--tool` por ferramenta obrigatória e um `--criterion` por julgamento pendente (`closeout_plan.attest`, spec `pose-quickstart-real-lifecycle`); um requirement trace incompleto — requisito sem entrada, entrada órfã ou malformada, ou requisitos sem `### Requirement trace` — bloqueia o plano no passo `trace`, antes de qualquer selagem, e `pose close` recusa a transição pelo mesmo motivo, para que uma spec fechada nunca falhe no lint seguinte; `--resume` recalcula o plano após uma interrupção, então passos concluídos não se repetem e nenhum bundle ou attestation é duplicado.
Um checkpoint em `.pose/execution/closeout-plans/` registra o progresso e é removido ao concluir; uma remoção que falha é informada.
Ele é progresso, nunca recibo (spec `pose-journal-checkpoint-and-lock-recovery`): `--plan` o mostra como `valid`, `corrupt`, `unsupported` ou `unavailable`; um apply sobre um que não lê para antes de qualquer passo, para uma pessoa inspecioná-lo e removê-lo; e um que registra um passo de evidência, índice, selo, atestação ou transição que o repositório não reflete é conflito, até `--apply --digest <plano atual>` iniciar uma nova execução.
O plano nunca responde um julgamento, nunca publica nem edita policy, e promete uma operação recuperável, não uma transação sobre Git e processos externos.
Resultados de operação (spec `pose-cli-mcp-operation-results`, ADR 2026-10-16): `--apply|--resume --json` escreve exatamente um documento JSON — `operation`, `outcome` (`completed`, `already-satisfied`, `waiting`, `blocked`, `conflict`, `failed`), o `step` em que parou, `steps_run`, `pending`, `next_action`, os `effects` que o domínio confirmou, os passos deixados `unconfirmed` após uma falha, `resumable`, um `error.cause` tipado e o plano em `data` — e a saída humana lê o mesmo resultado.
Uma chamada que não executa nenhum passo informa `already-satisfied`, não `closed`: não é uma verificação atual, e `pose closeout-check` é.
Dois modos diferentes, ou `--digest`, `--reviewer` ou `--skip-evidence` com `--plan`, saem com 2 antes de executar qualquer coisa; `pose start` recusa dois entre `--apply`, `--status` e `--cancel`, `--digest` fora de `--apply` e `--cancel --json`; um apply que falha depois de registrar a baseline informa a fase registrada como efeito confirmado e o mesmo `--apply --digest` como próxima ação, que conclui a partir do registro de start uma transição já publicada; uma spec que não mudou é julgada de novo pelo plano atual e por suas restrições governadas, e uma baseline que o repositório já ultrapassou é informada como conflito a cancelar e pré-visualizar de novo, nunca como retomável; uma aplicação que falha lista como efeito cada estado que confirma (a baseline e, quando publicada, a spec movida para `in-progress`) e em `steps_run` só os passos que aquela chamada executou, e um registro de start ilegível (uma escrita de baseline interrompida) é informado com o passo `baseline` não confirmado e a próxima ação de inspecioná-lo e removê-lo, nunca reparado automaticamente. `pose close <scope>` sem modo de plano recusa `--json`.
Um gate MCP (`pose_check`, `pose_lint_spec`, `pose_skills_check`) interrompido pelo prazo ou por cancelamento retorna `isError` com `error_code: execution_inconclusive`, a causa e a saída parcial, nunca `passed=false`.
O journal de uso registra uma parada à espera de revisor como `waiting`, não `failed`, e nunca calcula média de um intervalo não medido como 0 ms.
Os modos de plano são os de uma spec: `pose close <escopo> --plan|--apply|--resume` num milestone ou num roadmap sai com 2 e diz isso.
Qualquer outro escopo fecha com `pose close <escopo>` e nenhuma flag de plano (a transição guardada: verifica o gate, o que num repositório grande leva minutos, e nomeia o próximo fechamento, `pose close roadmap:<slug>` quando todos os milestones de um roadmap estão fechados); `pose closeout-check <escopo>` lê se está terminal e é o que `terminal=true` significa para um milestone ou um roadmap.
- Reuso por equivalência material (spec `pose-material-equivalence-reuse`) — a resposta de um critério só é reaproveitada quando todo insumo do qual ela depende é igual no novo bundle: a definição, a independência, as seções de escopo, as entradas do assunto (todas, para um critério sensível ao assunto), a evidência das classes que ele aceita, os insumos de governança e suas ferramentas; reuso de julgamento também exige `allow_criterion_reuse`. Quando um bundle é substituído, `review verify` (`delta.criterion_reuse` no JSON) mostra cada critério como `equivalent`, `changed` com os insumos que mudaram, ou `new`, e cada resposta reaproveitada nomeia a attestation de origem. Editar registro operacional como o log de Validation não muda nenhum critério; uma mudança de código nomeia o assunto alterado.
- Frescor de assessment (spec `pose-adaptive-assessment-freshness`) — um assessment de componente registra seu vínculo: a árvore commitada do componente, a versão do motor e o digest da matriz de validação. `pose assess discover --if-stale [--component <dir>]` reaproveita um assessment cujo vínculo não mudou e o refaz caso contrário, mostrando `assess.freshness.<componente>` com o motivo (conteúdo mudou, motor mudou, matriz mudou, mudanças não commitadas, ou registro antigo sem vínculo). Idade sozinha nunca torna um assessment stale. Um assessment ausente ou stale de um componente declarado por uma spec em andamento aparece como obrigação consultiva de `evidence` em `state --attention`; não bloqueia nada.
- `followups --candidates [--json]` (spec `pose-followup-reconciliation-candidates`) — lista follow-ups abertos com um motivo de reconciliação: `target-terminal` (uma spec citada pelo follow-up está done, superseded ou abandoned), `evidence-present` (um teste citado agora existe), `overdue` (a data de revisão passou), além de clusters lexicais de quase-duplicatas. Cada candidato mostra sua evidência e seus limites; nada recebe disposição, similaridade nunca vira `duplicate` sem julgamento, e um follow-up aberto nunca sai do Attention sem uma disposição escrita na spec. O Attention mostra o mesmo motivo no item de dívida residual.
- `action list --present [--actor <id|papel>] [--json]` (spec `pose-action-request-presentation`) — agrupa as solicitações que ainda esperam resposta para uma única conversa: por origem e primeira fase restringida, as que restringem start ou execution primeiro (`interrupt`), as que restringem só a release marcadas como capazes de esperar. Cada solicitação mantém seu id, digest, revisão e resposta, e mostra exatamente o conteúdo ao qual a resolução se vincula; solicitações satisfeitas não são perguntadas de novo. MCP: `pose_action_requests` com `present: true`. Decidir quando interromper uma pessoa fica com o consumidor (Harne8).
- Superfície progressiva de spec (spec `pose-progressive-spec-surface`) — `pose new-spec <slug> --surface minimal|standard|full` registra `surface:` no frontmatter.
Uma spec `minimal` mantém Intent, Requirements, o Technical Plan com Artifacts, Validation com o requirement trace e o Final Report com os follow-ups; remove a seção Tasks (local do planner) e as subseções do relatório que `pose specs facts <slug> [--json]` deriva do índice de entrega (paths dos commits atribuídos, checks que produziram evidência no escopo). `lint-spec` deixa de exigir Tasks numa spec mínima e não relaxa mais nada: os gates de trace, follow-ups e amendments continuam iguais.
Os fatos nunca incluem intenção, rationale ou risco aceito.
Vínculo de evidência (spec `pose-spec-facts-evidence-binding`): `specs facts` separa `checks` (resultados cujo scope provenance nomeia a spec, com a base e se rodaram contra o head dos change sets da spec) de `candidates` (resultados que o índice guarda e que nada liga à spec: módulo declarado ou `components` vazio não é provenance); candidatos são impressos como `CANDIDATE, not evidence of this spec`. `freshness` informa `fresh`, `stale` (um input mudou depois da publicação do índice), `unknown` (nunca publicado como conjunto) ou `unavailable`, e uma limitação manda rodar `pose index` quando não dá para estabelecer; ler os facts nunca reconstrói o índice nem conclui que um requisito está satisfeito.
- **Refresh automático de project-state** (spec `pose-project-state-refresh-contract`) — um registro interno de hooks pós-evento dispara um `pose state refresh` **parcial** (apenas as seções que o evento afeta) nos pontos que o POSE já intercepta: um `pose lint-spec <slug> --strict` bem-sucedido numa spec `status: done` (`spec_closeout` → Specs & Roadmaps, Follow-ups, Validação & Evidência), `pose amend` (`spec_amend` → Specs & Roadmaps, Decisões & Conhecimento), `pose reconcile-evidence record` (`evidence_reconciled` → Validação & Evidência) e `pose assess snapshot` (`assessment_snapshot` → Capabilities).
Quando o evento carrega um commit e `POSE_GRAPHFORGE_MCP_URL` está configurado, o consumidor chama `components_hit` (spec `graphforge-components-hit-contract`) do baseline do estado até o commit do evento e anexa os componentes atingidos à seção Arquitetura (refresh **dirigido**); sem GraphForge configurado, o refresh permanece completo/não dirigido — zero acoplamento de build.
Sem daemon e sem watcher de filesystem: é uma chamada síncrona no ponto exato em que cada evento já acontece. **Best-effort por padrão**: um refresh que falha nunca bloqueia o comando que disparou o evento — em vez disso marca `refresh_pending: <event>` no frontmatter do estado (limpo pelo próximo refresh bem-sucedido, qualquer que seja o gatilho).
O modo estrito é opt-in por política (`strict_refresh: true`) — ali, uma falha de refresh falha o comando disparador.
Toda execução (disparada ou manual) é registrada no log append-only do próprio artefato (apenas metadados: gatilho, alvo, resultado `ok|failed|skipped`, duração, hashes das seções alteradas — nunca conteúdo).
Chave de dedup `hash(event+target+commit)`: o mesmo evento processado duas vezes (retry/replay) não repete o refresh, resultado `skipped`; refreshes `manual`/`ci` nunca são deduplicados entre si (uma chamada explícita sempre roda). `release_cut` está registrado no mapa evento→seções mas não tem produtor dentro do pose-mcp hoje — cortar um release pertence ao Conductor (serviço separado); o gatilho está pronto para quando essa integração existir.
- **Gatilhos de reavaliação de capability** (spec `pose-capability-assessment-triggers`, mesmo registro de hooks do refresh automático acima) — o consumidor `assessment-staleness`, registrado em `spec_closeout`, resolve quais componentes um closeout alcançou (via `components_hit` quando `POSE_GRAPHFORGE_MCP_URL` está configurado; fallback: interseção dos arquivos tocados pelo evento com os globs `paths:` declarados manualmente por mecanismo no assessment) e marca como stale todo mecanismo de capability afetado — nunca mutando um score, apenas registrando `since`/`trigger`/`hits` e projetando uma demanda cobrável (origem `assessment-trigger`) em `pose followups --open`, sem armazenamento duplicado. `pose assess snapshot` limpa as marcas dos mecanismos que reavalia e registra o vínculo marca→snapshot no histórico.
Sob demanda: `pose assess stale [--json]` lista marcas pendentes; `pose assess request --mechanism <id> [--reason <text>]` cria uma manualmente (o mesmo caminho que uma ação de UI "sinalizar para reavaliação" chamaria via MCP).
Ferramenta MCP: `pose_capability_stale`.
Sem GraphForge e sem `paths:` declarado, o evento registra `capability_mapping_unavailable` no log de refresh — sinal visível, nada marcado em silêncio.
O limiar antirruído (`min_hits`, `level` de hit `direct`/`any`, owner/SLA default da demanda) é configurável, compartilhando o mesmo arquivo de política já usado para staleness por idade/commits (opcional; ausente significa estes mesmos defaults conservadores).
- **Governança de docs** (spec `pose-docs-governance-contract`) — contrato opt-in por projeto para documentação, mesma mecânica do assessment de capability acima: ausente, todo projeto segue válido em todo lugar. `pose docs-init [--profile library|service|cli|monorepo]` cria um manifesto declarando as raízes governadas de documentação e, por doc, `path`/`doc_type` (Diátaxis `tutorial`/`howto`/`reference`/`explanation`, ou valor customizado)/`topics`/`owns`/`applies_to`/opcionalmente `review_after`. `pose docs-check [--json] [--explain <rule>]` roda sete regras determinísticas e offline — doc declarado ausente do disco, arquivo presente mas não declarado, frontmatter mínimo faltando (`title`/`doc_type`), link relativo quebrado, referência tipada quebrada (`spec:`/`adr:`/`knowledge:`/`doc:`/...), staleness (data de review da própria entrada, ou a janela default do manifesto contada a partir do último commit que a tocou) e uma varredura de segurança reusando a mesma checagem determinística de instrução insegura/forma de segredo que as skills já rodam — cada uma com severidade configurável (`error`/`warning`/`off`). `pose check --strict` incorpora o `docs-check` quando o manifesto existe (opt-in por presença); apenas erros bloqueiam, avisos aparecem sem bloquear. `pose docs-sync` sincroniza metadados de governança.
Ferramenta MCP: `pose_docs_state`.
O project-state ganha uma seção Docs aditiva (presença/perfil/raízes do manifesto, contagens de declarados/não declarados/stale/erro/aviso).
- **Gatilhos de review pendente de docs** (spec `pose-docs-assessment-followups`, terceiro consumidor do mesmo registro de hooks das duas entradas acima — reusado sem modificação) — um consumidor `docs-review`, registrado em `spec_closeout`, resolve quais componentes/arquivos um closeout alcançou (`components_hit` quando configurado, casado contra entradas `owns:` declaradas como `component:<id>`; caso contrário, os arquivos tocados pelo evento casados contra os paths/globs `owns:` de cada doc, onde um diretório como `"site"` cobre todo arquivo abaixo dele) e marca como review-pending todo doc cuja área declarada foi alcançada — nunca editando o doc, nunca tocando um score.
As marcas se acumulam num log append-only fora do arquivo do próprio doc e projetam uma demanda sintética e com dono em `pose followups --open` (origem `docs:<caminho-do-doc>`), reusando o campo `owner` da própria entrada do manifesto quando declarado. `pose docs-review resolve <doc> [--no-change --reason <text>] [--commit <sha>]` fecha de uma vez todas as marcas pendentes num doc, registrando `updated` (default, captura o commit atual) ou `no_change_needed` (motivo obrigatório); `pose docs-review request <doc>`/`--all-stale` cobrem o caminho sob demanda — o segundo transforma todo doc atualmente stale em demanda ativa numa chamada.
A saída do próprio `docs-check` e o `pose_docs_state` listam aditivamente o que segue pendente.
Sem mapa de componentes e sem `owns:` declarado, o evento registra um sinal visível em vez de marcar algo em silêncio — aqui o fallback por path é o caminho de força total do mecanismo (`owns:` é expresso como paths por padrão), não um caminho menor.
O limiar antirruído (`min_hits`, `level` de hit, owner/SLA default) é configurável, compartilhando o mesmo formato de política dos gatilhos de capability em arquivo próprio (opcional; ausente significa estes mesmos defaults conservadores).
- `history-check` — verifica que todo `.jsonl` em `reports/history/` está sob versionamento git. Sem isso, `recurrence-check` e `stats` divergem entre máquinas. Strict bloqueia; tolerant avisa.
- `fixes start|commit|publish` — uma faixa de correção: `start` abre ou retoma um worktree em `pose-fixes/<faixa>` ao lado do checkout de publicação, atualizado com o main do remoto; `commit` é o `pose commit` na faixa, e uma spec fechada recebe o commit sem o trailer dela; `publish` mescla o main do remoto na faixa, avança o checkout de publicação quando nenhum lote está preparando ou rodando ali, e roda o `pose publish` nele.
- `publish [--spec <slug>]` — roda o build (do código do motor quando o repositório o contém), `pose validate --strict`, `pose lint-spec`, `pose index` e o commit do índice alterado sob `POSE-Index: <generation-id>` (sem spec: um commit de índice é dado derivado, admitido só se contém apenas o conjunto do índice), `pose check --strict` e o push do branch atual, e para no primeiro passo que falha, dizendo qual.
- `commit --spec <slug>` — comita só os caminhos informados e o arquivo da spec, com um bloco de trailers contíguo (`POSE-Spec: <slug>`, depois cada `--trailer`); recusa spec fechada; declara no `### Artifacts` os caminhos que a spec ainda não nomeia; `--log` acrescenta uma entrada ao execution log no mesmo commit (spec `pose-operator-scripts-become-verbs`).
- `suggest --changes [<intervalo>]` — mede se uma mudança exige spec (spec `pose-spec-need-is-measured`): lê os caminhos tocados (o working tree contra HEAD, com os não rastreados, ou os commits do intervalo), nomeia para cada um as specs em andamento e fechadas cujo `### Artifacts` o declara e se é superfície de contrato (um glob da setting `work.contract_surfaces`, ou um provedor que os detectores de `pose assess integrate` encontram), e recomenda `spec`, `reuse:<slug>`, `closed:<slug>`, `none` ou `choose`; fora de `spec`, lista as três perguntas de julgamento. O `pose check` avisa sobre commits desde a última tag de release que tocam uma superfície de contrato declarada sem linha `POSE-Spec:`, e reprova um commit, a partir da adoção da regra, que carrega o trailer de uma spec já concluída antes dele (um commit só de saídas derivadas, o índice que um closeout regenera, é isento).
- `suggest` — lê [`task-map.json`](.pose/index/task-map.json) e imprime a trilha canônica (workflow + skill + rules + spec/ADR + knowledge) para um tipo de tarefa. Sem argumentos, lista todos os tipos. `--domain <d>` aplica rules adicionais por domínio (frontend, backend-go, k8s); `--path <p>` infere o domínio por heurísticas e via [`repo-map.json`](.pose/index/repo-map.json) (`language` → frontend/backend-go); `--json` para consumo por agentes. Domínios (spec `pose-distributed-instructions-parity`): `--domain` e o domínio inferido de `--path` passam por uma taxonomia (`go`/`golang`/`backend-go` → `backend-go`; `react`/`frontend-react`/`frontend` → `frontend`; `kubernetes`/`helm`/`k8s` → `k8s`), o JSON expõe `domain_input` e `domain_source: alias`, e um domínio sem regras no task-map é reportado (`domain_status`) em vez de tomar emprestado o de outro; um módulo `backend` só é o domínio Go quando sua linguagem é Go. `rules_status` (e a saída humana) diz de cada regra se está `installed` (com o path), `extension-needed` (com `pose extension install <id>`) ou `unavailable`; suggest não anuncia arquivo de regra que não está no disco e não instala nada.
- `stats` — agrega outcomes do history JSONL por workflow, task ou context. Habilita decisões objetivas (promover check de optional → required, identificar workflows instáveis, comparar ci vs manual). `--since-days N` filtra a janela; `--json` para consumo por máquina.
- `stats governance` — projeção read-only schema 2 sobre histórico de reports, bundles de review selados, atestações e declarações explícitas de remediação. Mantém preparação, julgamento, intervenção, frescor, telemetria, proveniência e cobertura independentes, nunca emite score de qualidade e explicita dados ausentes ou inválidos. `--report-type` filtra tentativas de validação; `--band` filtra reviews e vínculos de findings. A identidade de replay é `(report_type, task_slug, sequence)`; linhas sem identidade permanecem visíveis na cobertura. MCP `pose_governance_stats` aceita os mesmos seletores e exige `project_id` para escolher uma raiz federada. Vínculos explícitos incluem apenas IDs opacos, slugs, categoria e banda de origem, limitados a 100 linhas com truncamento indicado.
- `stats governance --waits --rework` (spec `pose-governance-wait-rework-observability`) — duas dimensões a mais ao lado dos resultados, nunca somadas num score. Com `--waits` ou `--rework`, só as dimensões pedidas são calculadas; `--outcomes` acrescenta os resultados, que leem todo o histórico. `--waits` cronometra as action requests e mantém três medidas separadas: a idade de cada solicitação, o intervalo atribuído à espera por um ator ou sistema externo, e `known_blocking_seconds`, a união por spec dos intervalos em que uma solicitação restringiu a execução da spec inteira (solicitações simultâneas contam uma vez). Nenhuma delas é inatividade; timestamps ausentes contam como desconhecidos. `--rework` classifica bundles selados substituídos pelo que mudou (sujeito, intenção ou plano, plano de review, evidência, ou desconhecido) e atestações extras num bundle por divergência de review ou atestação anterior inválida contra a política atual, deixando outras causas como desconhecidas. `scripts/bench-governance.sh [runs] [pose-binary]` cronometra `state --attention`, `check --strict` e `index` na mesma revisão e reporta tempo e tamanho do índice separadamente, com a revisão do corpus e a versão do motor.
- Validade de premissas (spec `pose-assumption-validity-scope`) — uma `Premissa A<N>` material pode declarar `Escopo de validade:` (o contexto em que vale) e entradas `Gatilho de obsolescência:` `<kind>:<value>@<pin>`, onde kind é `doc`, `report`, `knowledge`, `adr` ou `snapshot` e o pin é um prefixo (8+ hex) do sha256 do conteúdo contra o qual a premissa foi julgada. `lint-spec --design-check` reporta um gatilho sem pin com o pin a acrescentar, um ilegível como desconhecido, e um gatilho de calendário (`date:`, `ttl:`, …) como não avaliado: validade é por contexto, não por expiração, e premissas triviais não precisam de nenhum campo. Quando o conteúdo fixado muda, a projeção de obrigações (produtor `premises`) emite uma obrigação de julgamento `premise-stale` para specs draft e in-progress, advisory no review e com escopo na premissa e nas decisões baseadas nela. A evidência registrada permanece; é descrita como julgada contra o conteúdo fixado e não válida para o atual, e nada é invalidado automaticamente. Contratos de provedores ou remotos não são monitorados pelo core. O estado do gatilho é só projeção e nunca muda o digest do design.
- Observação de falsificador (spec `pose-falsifier-reconsideration`) — uma `Decisão D<N>` material pode acrescentar `Efeito esperado:` e `Verificação do falsificador: check:<module>/<check>`, nomeando o check de validação indexado cuja falha a contradiz. Quando o índice de entrega contém um resultado `fail` desse check, a projeção de obrigações (produtor `falsifiers`) emite uma obrigação de julgamento `falsifier-observed`, advisory no review e com escopo na decisão, para qualquer spec que não esteja superseded ou abandoned (decisões continuam valendo depois de done). O motor não infere causa nem julga arquitetura: a falha é uma observação, a decisão e seu rationale nunca são editados, e uma pessoa registra por que ela ainda vale ou abre uma decisão substituta. Um resultado aprovado ou ausente não gera nada. `lint-spec --design-check` avisa sobre referência malformada e sobre verificação de falsificador sem falsificador declarado.
- `migrate v7 --dry-run [--json]` (spec `pose-v7-legacy-cleanup-plan`) — inventário somente leitura do que uma futura major converteria, manteria ou recusaria: layouts de spec, specs `blocked`, chaves legadas e desconhecidas da política de review, bundles selados, atestações por modo de identidade e atribuição, e transferências incompletas do lado deste projeto, cada um com sua ação e critério de remoção. Não escreve nada. Bundles selados, atestações e assinaturas nunca são reescritos. `--apply` é recusado com o fato atual: não há apply neste motor, o único modo é `--dry-run`, que não escreve nada; nenhum apply futuro é prometido.
- `assess design --spec <slug>` — projeção read-only e bounded sobre o subject canônico selado de review. Observa deltas de dependência, componente, metadata de delivery, contratos de governança e contratos públicos, mantém coverage unknown/unsupported explícita e nunca calcula score de complexidade ou arquitetura. O equivalente MCP é `pose_design_delta`.
- `usage` — agrega automaticamente eventos locais e por projeto de uso da CLI e do MCP: chamadas, outcomes de execução/semântica, latência, findings observados e ciclo de vida estável (`unique`, `new`, `resolved`, `reopened`). Agentes nunca mantêm contadores. Os eventos são best-effort, somente locais e ficam fora da árvore versionada; argumentos, saída, paths, identidade de projeto/usuário e IDs crus de findings nunca são persistidos. `--since-days 0` inclui todo o histórico; filtre com `--tool` ou `--surface`; equivalente MCP: `pose_usage`. É evidência de uso do produto, não outcome DORA nem score individual de produtividade.
- `record-deployment` / `record-incident` / `dora-metrics` / `adoption-metrics` — ingerem eventos de entrega schema v2 sem identidade individual e calculam métricas para um ambiente de produção explícito (`--environment`, padrão `production`). Deployments exigem `--deployment-kind planned|rework`; incidentes exigem ambiente; recovery inclui apenas incidentes resolvidos com `--caused-by-deployment`. `adoption-metrics` agrega taxas de especificações, roadmaps e validação de ciclo de vida.
- `stacks [--path dir] [--json]` — inspeção de catálogo read-only e offline (spec pose-stack-catalog-expansion). Casa entradas de diretório contra o catálogo mantido de perfis (Node.js, Go, Rust, Java, **Python** — poetry/pipenv/pip/setuptools/pep517 — e **.NET**), reportando por perfil: manager, marker, `winner`/`shadowed` (múltiplos managers presentes resolvem por prioridade declarada), `confidence` (`medium` sob conflito) e se a ferramenta nativa pré-requisito está no `PATH` — via `exec.LookPath`, nunca executando um arquivo do projeto. Markers detectados alimentam `discoverValidationModules`/`pose init --wizard` do mesmo jeito que Node/Go/Rust/Java já fazem; os checks propriamente ditos rodam pelas stacks `python`/`dotnet` da [`validation-matrix.json`](.pose/governance/validation-matrix.json). A prioridade de manager Python é expressa com `when.fileNotExistsAny` (pular quando existir qualquer lockfile/marker de prioridade maior) ao lado dos predicados `fileExists`/`fileNotExists` já existentes.
- `assess discover|integrate|tech-debt|stale|request|snapshot` — motores nativos de assessment para LOC, marcadores de débito técnico, estruturas de componentes, checagens de integridade de contrato entre módulos e ciclo de vida de reavaliação de capabilities. `discover`, `integrate` e `tech-debt` aceitam `--no-persist` para imprimir o resultado sem gravar `.pose/project/assessments/` nem `.pose/knowledge/state/`; no checkout selado de uma review delegada (`POSE_SEALED_CHECKOUT`) eles nunca gravam, `init`, `snapshot` e `request` recusam, e o plano de review os roda com `--no-persist`, para que um revisor que roda um assessment planejado não derrube o próprio run.
- `doctor [--fix]` — diagnósticos de ambiente, dependências, runtime nativo e saúde da instância POSE, além de governança que só falharia mais adiante: `review.evidence-vocabulary` (um profile selecionado exige uma classe que nenhum check pode emitir), `validate.class-producers` (um critério aceita apenas classes que nenhum check registrado produz), `validate.evidence-class-coverage` (checks sem `evidenceClass`), `review.profile-schema`, `review.contract-adoption`, `review.scope-change-set` e `<policy>.policy-keys` para nove políticas (chaves que o motor não lê, ou seja, uma configuração com erro de digitação que silenciosamente não faz nada).
- `knowledge-housekeeping` / `reports-housekeeping` / `events-housekeeping` — manutenção idempotente (listar/arquivar/expurgar). Mutações exigem `--apply`. O housekeeping de reports **nunca toca em `history/`**: o JSONL é a fonte de verdade para `recurrence-check` e comparações temporais de `report`. Defaults: stale = 120d, purga de arquivo = 365d.
- `amend` — histórico append-only de emendas da spec (`amendments.jsonl` ao lado do `spec.md` de uma spec em pasta, ou `YYYY-MM-DD-<slug>.amendments.jsonl` ao lado de uma spec flat datada; a spec é resolvida pelo store, então os dois layouts recebem emendas do mesmo modo). `--baseline` fotografa o hash de cada R-ID; `--ids R2 --change added|withdrawn|semantic|editorial --rationale <text> --author @alias [--reviewer @alias]` reconhece uma mudança material; `--list` renderiza o histórico e os reconhecimentos pendentes. Em specs `done` com histórico, o `lint-spec` rejeita todo requisito cujo texto atual não esteja reconhecido por um evento — specs não podem ser reescritas em silêncio depois da evidência. `--nodes [--json]` mostra a projeção versionada de contract nodes: requisitos, premissas e decisões com namespace, hash de conteúdo, estado e relações. Com `contract_nodes_version: 1` adotado na policy de review, `--baseline` grava um snapshot R/A/D schema 2, `--ids` aceita A/D, `--change transition` reconhece uma mudança de estado permitida, `editorial` é recusado quando o nó mudou estado ou relações, e o gate também rejeita decisão ativa apoiada em premissa invalidada ou retirada. Sem a capability o gate segue só com requisitos e um evento schema 2 é recusado; logs schema 1 mantêm o significado.
- `start` — início atômico de uma spec draft, registrado num start record por spec.
Sem flags é um preview somente leitura vinculado a digest: readiness e dependências, as obrigações de review declaradas (sem exigir structural delta futuro) e a baseline R/A/D. `--apply --digest <sha256>` grava essa baseline e move a spec de `draft` para `in-progress` com lock por spec e compare-and-swap; exige `atomic_start_version: 1` na policy de review, repete de forma idempotente, retoma uma execução interrompida e recusa outro plano para spec já iniciada. `--cancel` desfaz um start que não moveu a spec.
A trava por spec registra seu dono (host, digests dos IDs de máquina e de boot, namespace de PID, PID e início do processo); uma trava de outra chamada é informada, nunca quebrada pela idade, como `owner-active`, `owner-unknown` ou `owner-dead` (spec `pose-journal-checkpoint-and-lock-recovery`).
Morte só é provada na mesma máquina Linux — outro boot, ou um PID que não roda ou agora é de outro processo — e `--recover-lock <digest do dono>`, com o digest que `--status` mostra, remove essa trava só se os bytes e o dono morto não mudaram, deixando o start record para retomar; um dono desconhecido (outro host, a trava vazia de um motor anterior, outra plataforma) é verificado e removido por uma pessoa.
A mesma trava é a trava de ciclo de vida da spec: close e transfer também a tomam, então dois deles nunca se intercalam numa spec (spec `pose-writer-coordination-and-atomic-publication`). `--status` classifica cada nó como `recorded-before-managed-execution`, `introduced-during-execution` ou `legacy-unbaselined`, recalcula as obrigações e, com a capability, pede reconciliação quando status ou baseline registrada foram editados à mão. `atomic_start_adopted_at: YYYY-MM-DD` (spec `pose-atomic-start-adoption-cutoff`) limita a capability às specs criadas a partir dessa data: uma spec mais antiga em andamento sem start aparece como `legacy-unbaselined` com uma nota e não bloqueia nada; sem a data, toda spec assim exige reconciliação.
Um start registra precedência observável, não quando algo foi decidido; o MCP expõe a visão somente leitura como `pose_start_status`.
- `knowledge-usage` — projeta as citações `knowledge:<slug>` das specs por artefato (dono, expiração, specs citantes). Sinais de uso informam a review do dono; o TTL nunca é estendido automaticamente. Refs `knowledge:` órfãs falham no `knowledge-check`.
- `knowledge-suggest <query>` / `semantic-suggest <query>` / `suggest-feedback` / `portfolio-projection` / `reconcile-evidence` — ranqueamento léxico determinístico e projeções consultivas para conhecimento, agrupamento de feedback, marcos de portfólio multi-roadmap e reconciliação de evidências de validação. Sugestões nunca bloqueiam nem se autoaplicam sem confirmação.
- `hooks` — gerencia symlinks do binário nativo em `.git/hooks/`. O nome de invocação seleciona `check --tolerant` para `pre-commit` e `index` para `post-merge`; `install --force` preserva backup de hooks preexistentes. Uma instância que roda o POSE pelo próprio CLI vinculado a uma revisão declara um executor num arquivo `hooks.json` de `.pose/governance/policy/` (`{"schema_version":1,"runner":"<executável relativo ao projeto>"}`): o hook passa a rodar o executor com o nome do hook e devolve o código de saída dele, e `hooks status` o nomeia; um executor fora do projeto, não executável ou com outro schema é recusado e nada roda.
- `version` — exibe versão compilada do binário Go, SHA do commit e compara a versão do schema do repositório com os requisitos do motor.
- `context` — resolve um projeto lógico selecionado e uma tarefa opcional, local ou qualificada por `xref:`, pelo resolvedor compartilhado de artefatos. O resultado JSON traz a autoridade canônica, as revisões do projeto e do artefato, o estado de resolução, os contratos suportados e um `context_revision`; nunca inclui roots do filesystem. Use esse token para detectar checkout ou revisão alterados antes de uma escrita entre projetos.
- Escritas CLI entre projetos exigem o destino em `POSE_PROJECT_ROOTS` e o `context_revision` de uma chamada recente de `pose context`. Use `new-spec-qualified` para criação qualificada, de modo que motores antigos recusem o próprio comando. Um projeto encontrado apenas por varredura de `HARNE8_PROJECTS_DIR` pode ser lido, mas não concede acesso de escrita. Specs canônicas existentes são reutilizadas; redirecionamentos e transferências incompletas bloqueiam a criação de uma cópia.
- `install <dir> [--locale tag] [--skip-mcp] [--force] [--no-backup] [--allow-non-git]` — instala o runtime, regras, workflows, templates e documentação embutidos do POSE em um diretório de destino sem clonar, grava no `adopted_at` da política de changelog o dia em que a instância a recebeu e roda o gate estrito.
- `import <spec-kit|openspec> <path> [--dry-run]` — importa especificações externas para o formato canônico do POSE com frontmatter e 7 seções padronizadas.
- `serve-mcp` — inicia o servidor POSE Model Context Protocol via stdio (`--stdio`) ou HTTP para integração com agentes de IA. O servidor stdio encerra com SIGTERM; ele resolve o CLI `pose` que executa uma única vez, ao iniciar, então um servidor iniciado antes de um `pose update` continua funcionando com o binário atualizado.
- `report-limitation` — registra limitação, defeito ou sugestão de melhoria do motor em `.pose/knowledge/feedback/` com opção de submissão (`--submit`).
- `contribute` — Peça autorização antes de criar um rascunho. Revise o conteúdo e peça autorização separada para enviar. `pose report-limitation` escreve feedback local e, no modo ativo, cria também um rascunho. `--submit` pode enviar ao GitHub.
- `changelog-fill [--apply]` — lista as specs done que devem um fragmento de changelog (as de que o `pose check` avisa) e, com `--apply`, grava `.pose/project/changelogs/unreleased/<slug>.md` para cada uma, com a categoria vinda do `task_type` e o título da spec como entrada, nunca sobre um arquivo existente. O `pose close` grava o mesmo fragmento para a spec que fecha.
- `release` / `release-notes` — ciclo de vida governado de releases (`plan`, `prepare`, `check`, `notes`, `record`, `status`, `open-next`, `backfill`, `withdraw`) garantindo notas de release imutáveis, congelamento de manifesto, importação de evidências de provedor e verificação reproduzível.
Uma release que introduz um contrato de governança traz uma seção **Compatibility** no topo das notas, gerada a partir do registro de contratos. `release-notes` fornece alias de compatibilidade para visualização de notas congeladas.
A versão com que o corte é comparado vem de `version_source` em `.pose/governance/policy/release.json` (`{"path": "VERSION", "kind": "text"}`, ou `"kind": "json"` com `key`): um arquivo do projeto com `X.Y.Z`, com `v` e sufixo `-dev` opcionais.
Só o repositório do motor pode omiti-lo; todo outro projeto precisa declarar um.
Integridade de manifest e tag (spec `pose-release-manifest-tag-integrity`): o manifest é lido por um contrato estrito (`schema_version` suportado, sem campos desconhecidos, versão e paths limpos) que recompõe `specs`, `categories`, `breaking` e `release_input_digest` a partir dos fragments que congela, de modo que uma projeção adulterada é recusada em vez de normalizada.
Um corte preparado que a versão do projeto ultrapassou, sem tag e sem evento, pode ser retirado com `pose release withdraw --version vX.Y.Z --reason <texto>`: `withdrawn.json` registra o motivo ao lado do manifest, que fica, e o `pose check` deixa de julgá-lo. `check` e `status` verificam uma tag pela sua própria árvore: a tag (leve ou anotada) é resolvida até o commit, e manifest, notas, fragments congelados e fonte de versão são lidos como blobs desse commit, nunca do worktree.
Uma tag cuja árvore não tem manifest é recusada qualquer que seja o worktree; um commit posterior, evidência do provider ou o próximo ciclo não tornam obsoleto um cut correto; uma fonte de versão que não pode ser recomputada a partir do manifest é reportada como limite.

  **Cursores de consulta:** as tools MCP de listagem paginadas (`pose_list_specs`, `pose_list_roadmaps`, `pose_list_knowledge`, `pose_list_reports`, `pose_capability_history`) continuam uma consulta sobre a coleção para a qual o cursor foi emitido. O cursor é assinado, expira em 15 minutos e está ligado à tool, ao projeto, aos filtros e à coleção ordenada com a geração do índice; coleção alterada, outra consulta, token expirado, token versão 1 ou reinício do servidor são recusados com um código `cursor-*` e quem chama recomeça da primeira página, sem nunca continuar sobre uma coleção alterada. Uma página tem no máximo 500 itens, divulga `generation`, `collection` e `total`, e a ausência de `next_cursor` não certifica nada além dessa coleção (spec `pose-generation-bound-query-cursors`).

### Contrato de conexão MCP

O comando `pose context --task <xref> --json` e a tool `pose_mcp_context`
expõem a autoridade e a revisão atual sem revelar caminhos. Escritas CLI entre
projetos exigem destino em `POSE_PROJECT_ROOTS` e o `context_revision` atual
via `--expect-context`; descobrir um projeto por `HARNE8_PROJECTS_DIR` permite
leitura, mas não concede autorização de escrita.
Para criação qualificada, use `new-spec-qualified`: motores antigos recusam o
comando antes de interpretar opções novas como argumentos ignorados.

- Trate `.mcp.json`, o processo de servidor conectado e o projeto selecionado
  como estados distintos.
- Rode `pose doctor --json` apenas para a configuração estática local; o finding
  `mcp.config` informa `connection_checked: false`.
- Chame `pose_mcp_context` com `project_id` explícito e `task_ref` qualificado
  opcional antes da primeira leitura governada e após mudar workspace,
  configuração ou versão do binário. Compare versão do servidor, instância da
  conexão e `project_context.context_revision`.
- Reinicie ou reconecte o cliente MCP após alterar `.mcp.json`; um processo
  stdio em execução não recarrega automaticamente a configuração do cliente.
- Ative `POSE_MCP_STRICT_PROJECT_SELECTION` em conexões multi-projeto e pare em
  `project_unknown` ou `project_ambiguous`, sem fallback.
- Use somente IDs lógicos autorizados retornados por `pose_mcp_context`; a tool
  nunca expõe roots do filesystem.

---

## 7) Política de CI

- Execute `pose check --strict` em todo `pull_request` para `main` e trate falha como bloqueante.
- Execute `pose validate --strict` em todo `pull_request` para `main` e trate falha de check `required` como bloqueante.
- Execute o mesmo workflow em `push` para `main` para detectar drift pós-merge.
- Publique artefatos versionáveis por execução: `pose-check.log`, `pose-validate.latest.log` e relatório gerado por `pose report`.
- Consuma os artefatos no review para auditoria sem depender de log efêmero da job.

A Action `pose-action/` requer Git completo e binário no PATH. Executa check,
lint-spec, recurrence-check e history-check. Adicione `pose validate --strict`
em etapa separada com as toolchains e confirme os checks selecionados.

### Interpretação de falhas

- Falha em `POSE check (strict)` = quebra estrutural do padrão (paths, referências e baseline operacional).
- Falha em `POSE validate (strict, required gate)` = bloqueio por qualidade objetiva em check `required`.
- Falha apenas em checks `optional` = risco técnico sinalizado; priorize correção mas decida por criticidade.

### Rollout faseado (recomendado)

1. Observabilidade: workflow em PR com artefatos, sem elevar checks novos.
2. Enforcement em `main`: `check` e `validate` strict como gates bloqueantes; ajustar `moduleOverrides` para módulos ainda não prontos.
3. Expansão gradual: promover checks maduros de `optional` para `required` por domínio, com spec/rules atualizadas.
4. Hardening: revisar matriz periodicamente, remover exceções temporárias e exigir cobertura uniforme entre módulos críticos.

### Matriz de validação por stack/módulo

- Fonte única: [`validation-matrix.json`](.pose/governance/validation-matrix.json).
- Stacks base: `node`, `go`, `rust`, `java` (Maven/Gradle).
- `moduleOverrides` ajusta stack, modo e checks adicionais por módulo
  (`pose init --wizard` os semeia a partir da varredura do repositório).
- `required` em módulo `strict` ou `tolerant` → exit 1; `optional` falha não bloqueia pipeline.
- Logs padronizados com linhas `-> comando` e resumo final para consumo por `pose report`.

---

## 8) Governança de `.pose/knowledge/`

O circuito completo (criar → consultar nos workflows → validar schema → gate em
CI → housekeeping) está disponível desde a instalação; a maturidade vem do uso.

Caminho de escrita: `pose new-knowledge <type> <slug>` gera artefato a partir de [`.pose/governance/templates/knowledge.md`](.pose/governance/templates/knowledge.md) com frontmatter validado.

Caminho de leitura: workflows [feature](.pose/governance/workflows/feature.md), [bugfix](.pose/governance/workflows/bugfix.md) e [review](.pose/governance/workflows/review.md) incluem "consultar `.pose/knowledge/`" como passo obrigatório do checklist.

Gate: `pose knowledge-check --strict` valida schema nativamente e o backlog vencido em conjunto; usado em CI.

Critérios para considerar o subsistema "saudável" continuamente:

- spec dedicada de governança de knowledge (criar via `pose new-spec` ao ativar o subsistema);
- rule dedicada em [`knowledge-governance.md`](.pose/governance/rules/knowledge-governance.md);
- ownership definido (ex.: `@pose-maintainers`) com revisão quinzenal/mensal;
- housekeeping mínimo via `pose knowledge-housekeeping`.

Em caso de descumprimento recorrente (vencidos sem tratamento por 2 ciclos),
trate `knowledge` como degradado e bloqueie expansão funcional até regularização.
A transição de "saudável" para "maduro" exige dois ciclos consecutivos com
`pose knowledge-check --strict` em PASS e ao menos uma consulta documentada
por feature em specs ativas.

---

## 9) Limitações da instância

<!-- pose:instance-owned -->
<!-- Mantenha aqui as limitações REAIS da sua instância neste repositório, com evidência.
     Exemplos do que documentar:
     - módulos sem cobertura em module-metadata.json (caem em defaulted/partial)
     - stacks fora da matriz de validação
     - gates ainda em modo tolerant e o porquê. Nota: esta seção documenta a instância do repositório, NÃO bugs do motor POSE. -->

- Documente limitações conforme a instância evolui.

---

## 10) Próximos passos da instância

<!-- pose:instance-owned -->
<!-- Backlog operacional do POSE NESTE repositório (não das features do
     produto): ampliação de metadados, promoção de checks optional→required,
     rules de domínio novas. Cada item com dono e critério de pronto. -->

1. Preencher `.pose/governance/module-metadata.json` para os módulos críticos.
2. Ativar `check`/`validate` strict em CI (ver §7).
3. Operar housekeeping de knowledge em ciclo recorrente.

---

## 11) Limitações conhecidas do POSE (engine) e Feedback

<!-- pose:instance-owned -->
<!-- Mantenha aqui as limitações REAIS do POSE motor/CLI identificadas durante o uso.
     Submeta novas limitações ou sugestões diretamente à comunidade via:
     - `pose report-limitation --title "..." --kind limitation|bug|suggestion [--submit]`
     - ou diretamente no GitHub: https://github.com/oseiaspereira88/pose/issues -->

- Documente limitações do motor Go ou fronteiras de CLI encontradas pela equipe.
- Feedback é local. Obtenha autorização antes de preparar um rascunho e outra antes de enviá-lo.

---

## 12) Resumo executivo

POSE é a camada operacional para tornar uso de agentes mais confiável no repositório:

- instruções curtas no [`AGENTS.md`](AGENTS.md)
- profundidade operacional em [`.pose/`](.pose/)
- execução assistida por `pose` (CLI)
- maturidade progressiva com skills em [`.agents/skills/`](.agents/skills/)
## Profiles opt-in de revisão progressiva (ABM)

Adicione `engineering-judgment@1` e/ou `high-criticality-review@1` explicitamente
a `overlay_profiles` na policy de review schema v2 com review por componente
habilitado. A instalação distribui os profiles sem ativá-los. Pré-visualize a
adoção com `pose review-plan spec:<slug> --json --explain` numa cópia isolada.

Ambos selecionam targets declarados de surface, capability, contract,
infrastructure ou governance. O profile de criticidade também seleciona `high`
e `critical` explicitamente e eleva independence para `different-actor`;
um piso existente `mandatory-human` continua valendo. Compartilham três julgamentos
obrigatórios: `assumption-integrity`, `design-causality`, `solution-proportionality`.
O último inclui negative space e extensibilidade especulativa. Quando ambos
se aplicam, cada julgamento aparece uma vez e nenhuma tool é acrescentada.

Um escopo editorial sem target não recebe obrigação extra, inclusive num
componente high; um target governance com entrypoint Markdown continua
selecionado. Metadata ausente mantém diagnóstico, sem provar baixo risco.
Consulte abaixo o contrato de identidade verificada.

### Bandas e previsão declarada

`review-plan` informa uma `band` (`baseline`, `elevated`, `critical`) e uma
entrada em `bands` por motivo, cada uma nomeando o `trigger` (os fatos de selector
que casaram), o `basis` (`declared`, `observed`, `policy` ou `unknown`), o `source`
onde o fato é legível, o ref de `policy` que o tornou consequente e as
`obligations` que ele produziu. Criticidade `high`/`critical`, ou elevação da
independência do revisor, torna a entrada `critical`; outro overlay que casou a
torna `elevated`. Um overlay adotado que não conseguiu decidir um componente —
metadata ausente, ou campo selecionado declarado vazio — gera entrada
`band: unknown` sem obrigações: a incerteza é mostrada, nunca cobrada e nunca
lida como baixo risco.

`projection` resolve o mesmo plano só sobre o escopo declarado, rotulado
`declared-forecast`. Quando a proveniência de entrega atribui mais escopo do que
a spec declarou, `scope_expanded` é verdadeiro e `observed_components`,
`added_profiles`, `added_criteria`, `added_tools`, `raised_independence` e
`raised_band` dizem quais obrigações só a observação produziu. Cada componente
também carrega `origin` (`declared`, `observed` ou `declared+observed`).

Ambos derivam dos campos que o plano já resolveu, pelos mesmos selectors e
composer — não há segundo motor de policy — e nenhum entra no digest do plano.
Publicá-los, portanto, não acrescenta obrigação nem supersede review selado.

### Estrutura observada e mapeamento causal

Metadata declarada é o relato do autor sobre a mudança: bom como primeiro gatilho
e ruim como último. Adotando `structural-materiality@1`, um profile também
seleciona pelo que o subject foi observado fazer, lido dos dois lados do subject
selado. `structural_kinds` compõe conjuntivamente com os outros selectors e tem
vocabulário fechado nos kinds que um detector pode observar como material:
`dependency`, `component`, `delivery-metadata`, `governance-contract`,
`public-contract`, `submodule`.

A materialidade é limitada de propósito. Dependência transitiva, lock file,
renomeação e manifesto ilegível são todos observados e reportados, e nenhum é
material: os dois primeiros são consequência e não decisão, um `component` com
ação `changed` apenas repete a edição de manifesto ao lado dele, e leitura unknown
é incerteza — `structure.unknown` mostra e nunca cobra. A matriz de validação é
lida por check: uma mudança que só acrescenta checks com nomes que a matriz não
tinha é reportada como um fato `validation-check` por check e não é cobrada,
porque registrar um check reforça o que roda; qualquer outra mudança na matriz,
inclusive um check novo que reusa um nome existente, continua sendo um fato
material `delivery-metadata`.
Cada caminho é comparado pelo que os commits do próprio escopo fizeram nele, e não
pelo `base..head` do subject: um intervalo cobre todos os commits entre o primeiro
e o último atribuídos, então o diff dele também traz o que outras specs e releases
mudaram no meio. O subject selado registra, por caminho, os blobs nas pontas de
cada sequência ininterrupta de commits atribuídos (`subject.attribution`), o que
mantém a leitura endereçada por conteúdo. Uma sequência que inclui um commit cujos
trailers `POSE-Spec:` também nomeiam outras specs não pode ser separada por commit;
os fatos dela levam `shared_with`, e o plano avisa que o revisor deve mapear o
fato se este escopo fez a mudança, ou responder o mapping dele como
`not-applicable` com o motivo. Um bundle selado antes disso, ou em que o Git não
responde, é comparado pelo intervalo como antes, e `range_observations` diz se esse
intervalo está contaminado. Nada é resolvido se nenhum
profile adotado selecionar por estrutura: quem não optou não paga nada, nem as
leituras de Git.

Diferente do resumo de bandas, o conjunto material entra no digest do plano: um
critério que responde por estrutura observada deve uma resposta por fato, então
ganhar um fato torna o review selado stale em vez de dever mais em silêncio.

O critério que declara `requires_structural_mapping` carrega a obrigação, e é o
profile — não o engine — que diz qual. Sob o contrato `structural-causality`,
aprová-lo exige uma entrada em `mappings` por fato material: um `basis` apontando
requisito ou constraint, ou assumption/decision que alcance um, ou
`missing-evidence`, `not-applicable` ou `accepted-risk` explícito com rationale.
Os três ficam distintos porque "ainda não temos evidência", "não se aplica" e
"aceitamos o risco" são três afirmações que um único campo vazio escondia.
Registre com
`pose review attest --mapping <criterion>|<delta>|<basis-or-disposition>|<why>`.
Uma atestação que aprova e que o verify reprovaria é recusada antes de ser
gravada, e a recusa vive no writer de domínio que todos os canais compartilham:
o Store, `pose review attest` (preview, `--apply`, `--sign` e `--envelope`),
`pose review auto-attest --apply` e a tool MCP `pose_review_attest` recebem a
mesma recusa tipada, com cada motivo que o verificador daria, e a tentativa não
grava atestação, bundle, suplemento nem evento. O writer completa a identidade
canônica primeiro, julga os gates selados do bundle, as exigências vivas de
assinatura e confiança e o tempo da nova operação, e recusa a aprovação de um
bundle que um selo mais novo substituiu ou que não representa mais os inputs
atuais. Uma assinatura confiável sobre critérios inválidos continua verificando
a identidade, mas nunca é gravada como aprovação; o preview MCP de um envelope
retorna `verify_blockers` e um apply recusado retorna
`error_code: review_approval_refused`. Atestação `changes-requested` ou
`rejected` é registro de auditoria: é gravada sem cumprir a barra de aprovação e
ainda exige a prova do seu canal. Registros persistidos antes disto são julgados
como estão, nunca reescritos.

O engine verifica namespace, existência e alcance até um requisito — apontar
decisão que não alcança nada afirma escolha sem o requisito que a paga — e nunca
verifica se a afirmação causal é verdadeira: isso é julgamento do revisor. Dispor
o critério como `not-applicable` enquanto o subject carrega fatos materiais é
recusado: mudança estrutural observada não é inaplicável, é não mapeada. Bundles
selados antes do contrato não o listam e mantêm o veredito.

Adotar `causality_closeout_version: 1` na policy de review carimba mais um
contrato, `causality-closeout`, nos bundles novos e sela a banda e o digest de
contract nodes de cada spec do escopo, de modo que mudança material de R/A/D
torna a review obsoleta. Sob ele, mapping para premissa invalidada ou retirada,
ou para decisão retirada, é recusado; uma resposta `mapped` precisa de rationale
próprio, e um motivo colado em três ou mais fatos na mesma base é recusado como
desproporcional; `accepted-risk` exige owner e prazo
(`--mapping <criterion>|<delta>|accepted-risk|<why>|@owner|YYYY-MM-DD`) e nunca
dispensa contrato público ou de governança; `not-applicable` é recusado enquanto
a cobertura estrutural é desconhecida; e banda elevated ou critical com fatos
materiais sem critério que responda por eles é recusada, sem exigir revisor
humano. Bundles selados sem o carimbo mantêm o veredito.

A adoção pode ser datada para valer para o trabalho que começa depois dela.
`causality_closeout_adopted_at: YYYY-MM-DD` carimba o contrato só em escopo com
spec criada na data ou depois; escopo cujas specs são todas anteriores é selado sem
ele e o bundle diz por quê. `overlay_adopted_at` faz o mesmo por overlay —
`{"structural-materiality@1": "YYYY-MM-DD"}` — de modo que adotar um overlay não
cobra seus critérios, nem mapping estrutural, de trabalho já em andamento; overlay
pulado aparece no explain do plano e não custa leitura de Git. Spec sem data de
criação nunca é isentada, e overlay sem data vale para todo escopo que seleciona.

### Baseline de policy protegida

Um diff que altera o contrato de review não pode ser a autoridade que o aprova.
Quando o escopo revisado toca `.pose/governance/policy/` ou `.pose/governance/review-profiles/`,
as obrigações são resolvidas outra vez a partir do contrato como
ele estava na base resolvida do change set, e o que o diff enfraqueceu é restaurado
para aquele review: a independência mais restritiva, um critério que o diff removeu
(readicionado com proveniência `protected-baseline:`) e um critério que o diff
amoleceu de obrigatório para opcional ou de julgado para coletado. A restauração é
unidirecional, então uma baseline mais fraca que o diff não muda nada. Esses dois
diretórios são o contrato — policy e profiles carregam a própria versão de schema
— enquanto corpos de rule ficam fora do gate, porque o que se compara aqui é o
contrato de critérios.

`policy_baseline` informa `protected`, a `revision`, os `paths` de contrato, as
mudanças `weakened` observadas — inclusive `allow_approved_with_reservations`,
`require_signed_attestations`, `identity_assurance` e `component_aware` — e as
obrigações `restored`. Uma mudança de contrato cuja revisão base não pode ser
resolvida é reportada como não protegida, com warning e banda `unknown`: o POSE
declara que o review está desprotegido em vez de sugerir que houve proteção.

Dois casos tornavam a mudança de contrato irrevisável e não tornam mais: um diff
que define `enabled: false` e um diff que remove ou quebra o profile apontado pela
policy. Ambos agora resolvem o plano pelo contrato protegido e registram o
enfraquecimento. Adotar contrato mais fraco continua possível; aprová-lo sob o
contrato mais fraco, não. As restaurações chegam ao digest do plano pelos critérios,
pela independência e pela trilha de explain, então um plano protegido tem
identidade própria.

## Autoridade verificável de review (ABM)

Quando uma policy define `identity_assurance` como `verified` para um tipo de
escopo, os prefixos `agent:`/`human:` continuam sendo apenas rótulos. A
attestation precisa carregar uma `ReviewAuthorityClaim` assinada por envelope
Ed25519 confiável, vinculada ao digest exato do bundle, à audience do projeto,
ao principal do revisor e às execuções exigidas pelo plano. O papel humano
também exige um grant específico. Bundles sem esse gate selado continuam
auditáveis em modo `declared`; o POSE não infere independência cognitiva nem
exige Harne8 para review offline.

Uma claim carrega dois vínculos, ambos lidos da policy de review protegida e nunca
do ambiente. `project` precisa ser igual a `authority_project`, o id do projeto que
a decisão governa; `audience` precisa ser igual a `authority_audience`, a
instalação do verificador a que a claim se destina. Uma instalação pode servir
vários projetos, então só a audience deixaria uma claim emitida para um deles
valer em outro; por isso a garantia verificada exige as duas chaves, e cada
divergência é recusada com o seu próprio motivo. Claims de action request sob
`verified` seguem a mesma regra.

Toda superfície de review informa o que o seu registro prova. `review-plan`
mostra a garantia de identidade em vigor; `review verify`, `review-check` e
`closeout-check` mostram uma linha de garantia e trazem um objeto `assurance`
no JSON com três leituras de separação distintas: `separation_required` (o
plano), `separation_declared` (o que as strings de identidade do registro
dizem) e `separation_verified` (o que uma claim assinada vinculada ao bundle
estabeleceu, ou `not-verified`). Em `declared`, `human:` e
`agent:independent-` aparecem como declarações. `cognitive_independence` é
sempre `not-observable`.

A atribuição é registrada separada da identidade. `pose review attest` aceita
`--prepared-by`, `--concluded-by`, `--confirmed-by` com
`--confirmation-mode adopted-conclusions|authorized-operation`, e
`--applied-by`; nenhum deles é preenchido a partir de `--reviewer`, e uma
confirmação fica vinculada ao digest exato da decisão, dos critérios, das
ferramentas e dos findings gravados. Adotar conclusões e autorizar uma operação
aparecem de forma diferente, e uma confirmação só é `verified` quando uma claim
de autoridade verificada nomeia aquela pessoa. Registros anteriores não têm o
bloco e aparecem como `legacy-undifferentiated`. `pose review
attribution-supplement` esclarece um registro existente por referência, sem
alterá-lo, e não pode acrescentar confirmação.

### Claims históricos de review e reuso de critérios

O assurance de review divulga `temporal`: `attested_at` assinado e afirmado pelo
issuer, validade do claim nesse tempo histórico, validade temporal atual e
confiança sob os pins atuais. Esses campos não comprovam autorização histórica
observada. Expiry admite igualdade, não há TTL universal e timestamps históricos
com precisão de segundo conservam seu intervalo limitado. Novas operações usam
seu próprio tempo; approvals com tempo inválido ou expirado são recusadas antes
de criar artefatos. Pins e grants humanos atuais continuam sendo a fronteira de
revogação, inclusive após rotação de chave.

`reused_from[].mode` admite `verified-source` e `current-reaffirmation`. O primeiro
valida prova da fonte, bindings do bundle, critérios selados, decisão/findings e
proveniência recursiva. O segundo registra judgment atual passed com conclusão e
conserva a referência. Modo ausente preserva o legado e é divulgado como
`legacy-reaffirmation`, sem afirmar passagem histórica verificada. Verify,
review-check, closeout, CLI e MCP consomem o mesmo resultado do domínio. A travessia
é por operação: 16 níveis, 32 attestations distintas, 128 edges e 16 MiB de fontes.
Ciclo, fonte ilegível ou budget excedido é inconclusivo e não satisfaz reuso
verified-source.

Este contrato aditivo é classificado para minor. Não adota policy, não reescreve
registros históricos e não cria receipts retrospectivos.

### Autoridade de lifecycle de actions

Prova de answer autoriza somente a resposta. Novos eventos de waiver, cancelamento e supersession carregam `lifecycle_version: 1`. Sob policy verified exigem SSHSIG de operação (`pose-action-lifecycle`) ou claim schema 2 de issuer confiável. MCP sempre exige prova; todos os emissores fornecidos devem verificar, e presença humana segue o scope de canal vigente.

Use `pose action waive` para dispensa pela autoridade destinatária/role e `pose action cancel` somente para retirar a própria pergunta do requester. Cancelamento não dispensa condição de outro producer. Policy local declared conserva operações declaradas e as divulga assim. Eventos legados sem binding continuam explicitamente legados e não dispensam condição sob policy verified. A releitura verifica assinatura e bindings no tempo histórico de aceitação, com pins de confiança atuais; não comprova autorização histórica de role nem proveniência de hardware.

O preview JSON de lifecycle retorna statement exato com operação, request/digest/projeto, revisão, idempotency key e reason. Use `--sign`, `--signature` ou arquivo `--claim` schema 2. Para assinatura externa, use `pose action statement <act-id> --operation waived|cancelled|superseded --actor <principal> --expected-revision <n> --idempotency-key <key> --reason <texto>`; supersession também exige `--successor-id` e `--successor-digest` do preview da substituta. Claim schema 2 vincula `operation`, `expected_revision`, `idempotency_key`, `reason`, `successor_id` e `successor_digest`, além dos bindings existentes; claim de answer schema 1 não autoriza retirada.

Preserve `requested_at` do preview por `--requested-at` (CLI) ou `requested_at` (MCP); o timestamp RFC3339 conserva a identidade durante a assinatura e é metadado da request, não proveniência autenticada de relógio. Abrir substituta com `--supersedes` exige requester ou autoridade destinatária da anterior. Sob verified, informe `--authority <project-relative JSON>` com actor, request_digest, expected_revision, idempotency_key, reason, signature ou claim/envelope e successor_id/successor_digest exatos do preview. MCP `pose_action_open` aceita o mesmo objeto `authority`, sempre com prova. O writer autoriza antes de criar e recompõe sob lock da anterior. Se uma mudança concorrente impedir o append, o erro informa a abertura parcial e a condição anterior permanece; recovery entre journals pertence a B10.

MCP `pose_action_resolve` usa `operation: answered` por padrão e aceita `cancelled`/`waived` com reason e prova específica. Chamadas arbitrárias de actor para `invalidate` são recusadas. Mudança de subject é observação derivada dos digests original/atual pelo engine; transferência conserva o caminho governado existente. Observação mecânica não exige nova assinatura humana nem concede waiver. Nenhuma policy, issuer ou pin é adotado automaticamente. Avalie compatibilidade da recusa mais estrita antes da publicação.

### Recuperação de actions e preflight

Faça preview de `pose action resolve`, `cancel`, `waive` e `open` de substituição com a mesma admissibilidade readonly do domínio usada no apply. Ator, role, opção, digest, revisão, projeto e estado inválidos são recusados. Prova de identidade/presença ausente aparece como `proof_pending: true` e `acceptance: not-certified`; preview não aciona signer nem certifica aceite futuro. Apply repete autoridade, prova, estado e revisão sob lock do journal. `pose action statement` verifica admissibilidade antes de emitir bytes de answer para subject material antigo. Mesma idempotency key e payload semântico não criam segunda decisão; payload conflitante é recusado. Prova válida renovada pode reconhecer a mesma decisão sem substituir seu evento histórico.

`next_step` em views, presentation, obligations, restrições de readiness e diagnósticos de closeout, e `next_steps` em Attention, distingue `answer`, `replace-request`, `repair-subject`, `remediate-or-waive`, `resume-supersession` e `repair`. São instruções e requisitos, nunca prova de autoridade ou efeito automático. Request invalidated exige substituta materialmente atualizada por `pose action open --supersedes`; subject ausente exige reparo. Decline permanece pendente: remedeie ou obtenha waiver autorizado por `pose action waive` / MCP `pose_action_resolve` (`operation: waived`). Repetir material idêntico com timestamp ou lineage novo é recusado. O digest detecta alteração declarada, não julga se uma reescrita é remediação semântica adequada. Satisfação válida não é perguntada de novo. Recuperação parcial encaminha o mesmo `open` preparado, nunca answer de digest antigo.

Supersession reserva uma intenção imutável em `.pose/execution/actions/supersessions/<predecessor>.json`. Preserve `requested_at`, revisão/digest da anterior, ID/digest da substituta, idempotency key de retirement, actor e reason no retry. `pose action open` / MCP `pose_action_open` retoma a mesma intenção e verifica autoridade/prova atuais antes do efeito restante. Intenção concorrente é recusada. O lock do journal anterior é não bloqueante e cobre reserva, criação e retirement; o writer não adquire segundo lock nem faz retry automático. Fases: `reserved`, `successor-opened`, `complete` e `repair-required`; vínculos de entrada/saída incompletos permanecem restritivos. Uma substituta não vira predecessor antes de concluir sua entrada. Os dois registros ficam visíveis até convergir. Retry completo reconhece história registrada, sem aplicar outro efeito.

Intents são arquivos regulares locais, schema validado e limite de 64 KiB. Intent/journal parcial exige inspeção/reparo explícito, incluindo identidade, revisão e material faltantes; nenhum comando trunca, descarta reserva ou tenta infinitamente. Contenção de lock e erros de append/Sync preservam fase e journals. Refusal de comando informa `audit_persisted: false`: é diagnóstico, não evento `refused` no journal, e não muda revisão/idempotência da pergunta. Eventos históricos continuam legíveis. Atualize todos os writers que compartilham journals antes da adoção; versões antigas não respeitam a reserva. A mudança breaking exige revisão de compatibilidade antes da release; nenhuma policy, issuer ou pin é adotado.

### Histórico de amendments antes de fechar

O primeiro `pose amend` sem `--baseline` em histórico vazio copia a baseline válida do atomic start concluído antes de registrar a mudança. Usa hashes/state/relations registrados, não o texto editado; o novo evento baseline registra autor declarado e horário atuais, sem alegar aprovação passada. Schema 1 mantém apenas nós R; schema 2 exige `contract_nodes_version: 1`. Start inválido ou incompleto recusa o append. Sem start, mantém o comportamento legado; um journal existente nunca é reparado silenciosamente. `--baseline` explícito continua fotografando o estado atual.

Amend e close compartilham o lifecycle lock por spec. O append grava baseline e mudança nessa ordem e chama Sync; falhas são informadas sem truncar ou reescrever o histórico. Journal parcial ou malformado exige inspeção/reparo explícitos. `lint-spec` avisa sobre findings de amendments em specs `in-progress` e os recusa em `done`; `pose close` verifica o mesmo histórico antes da transição e sob lock. Sem histórico, o gate continua opt-in; nenhuma policy é adotada automaticamente.

### Verificação terminal de closeout

Lifecycle `done` registra a transição; a verificação terminal lê o contrato de review aplicável e os gates atuais opt-in de amendments/ações/federação. `pose closeout-check`, `pose close --plan` e MCP `pose_closeout_state(include_plan=true)` compartilham esse verificador.

O plano done expõe `lifecycle_done`, `verification` com `verification_basis` e `limitations`, e `next_action`; etapas históricas do pipeline ficam `not-run`, sem inferir execução. `verify` informa o veredito da consulta atual. `pose_closeout_state(include_plan=true)` também devolve um `handoff` tipado quando o plano tem etapas restantes e nada o bloqueia: a invocação `pose close --apply --digest <digest completo do plano>` como argumentos estruturados, os argumentos que o executor ainda deve (`required_inputs`, a identidade `--reviewer` quando há atestação mecânica pendente), o projeto que o chamador selecionou (pelo id lógico e pelo digest da raiz, nunca por um caminho), os digests a partir dos quais foi calculado, a autoridade necessária e quando deixa de valer; não executa nada e não é uma aprovação (plano terminal, bloqueado ou com read view desconhecido não recebe handoff).

Toda ferramenta MCP tem uma classe de rota declarada (domain-direct, cli-wrapper, read-only-planning, admitted-write, external-handoff), e `pose_suggest` e `pose_get_followups` rodam o comando da CLI em processo, a menos que `POSE_EXECUTABLE` esteja definido ou o binário instalado tenha sido substituído desde que o servidor iniciou, caso em que são executados em processo separado.

Cutoffs existentes e contratos históricos selados continuam aplicáveis; a isenção legada é divulgada sem inventar um recibo de execução.

Para um scope done, `pose close --apply|--resume` é readonly: estado verificado retorna `already-satisfied`, com `steps_run` e `effects` vazios; prova obrigatória ausente ou histórico inválido retorna blocked com ação de reparo suportada. Nenhum resultado reescreve checkpoints, starts, amendments ou lifecycle. `pose close` simples também verifica em vez de repetir a transição. Um plano in-progress verifica o gate existente de amendments antes de selar. Nenhuma policy, review ou recibo histórico é criado automaticamente.

### Adotar review delegado

Execute `pose init` num projeto novo para receber a oferta interativa de
review delegado, com sim como padrão. Aceitar detecta CLIs Codex e Claude no
PATH sem executá-las, cria perfis de leitura e provisiona um issuer nativo do
executor, específico do projeto, fora do repositório. O pin autoriza somente
assinatura de atestações, nunca autoridade humana. A decisão é ativada por
último. Sem CLI suportada, com recusa, EOF ou init não interativo, registra
`delegated_review: false`, sem policy de agentes ou chave. Instâncias existentes
são preservadas; `pose update` apenas sugere adoção.

Num projeto existente, configure `.pose/governance/policy/delegation.json` com agente de
review, executor explícito, `provenance.trust: executor-attested` e
`conclusions.issuer`. Fixe esse issuer local para atestações, vincule
`authority_project` ao projeto declarado e informe `authority_audience`.
Inspecione `pose adopt delegated-review` e aplique com `--apply`. O comando
valida o assinante e data a adoção. `pose adopt delegated-review --off --apply`
registra decisão explicitamente desligada e sua data, preservando issuers, pins
e histórico. `--decline` e `--defer` registram decisões de configuração; não
mudam implicitamente a policy de review.

A barreira de prova de run de B17 continua viva: a adoção pode invalidar uma
aprovação antiga baseada só em prefixo na verificação atual, sem reescrevê-la.

A capacidade adotada exige um run verificado no piso de revisor do plano:
outro vendor ou modelo por padrão, ou outra sessão do mesmo modelo quando
`reviewer_floor` em `.pose/governance/policy/review.json` declara `session` (veja
**Autorrevisão do implementador.** `review.self_review` em `pose settings` (padrão `until-clean`; `off` pula) faz os workflows de feature, bugfix e refactor pedirem que o implementador revise o próprio trabalho e corrija o que encontrar, antes do selo ou da espera pelo lote e de novo após cada correção pedida por uma revisão separada. `pose review self <spec>` lista o que uma passada responde com evidência: os requisitos, os critérios do plano, os arquivos atribuídos, os achados que a rodada anterior deixou abertos, as classes recorrentes de defeito e o que um selo já recusaria. Não precisa de bundle selado e não grava nada. Cada ciclo é registrado em uma linha do Execution log da spec:

```
- self-review: at=2026-12-31T22:10:00Z session=same passes=3 findings=5 fixed=4 stop=clean
```

`session` é `same`, `new` ou `unknown`; `stop` é `clean`, ou `stalled` quando as passadas deixaram de convergir e uma pessoa foi consultada. Um ciclo não aprova nada: nenhum selo, atestação ou fechamento o lê, e ele não muda o digest do assunto da revisão. `pose review self --report` compara as rodadas de revisão delegada das specs por tipo de sessão e com as que não registraram nenhum. Um registro feito depois do selo da primeira rodada aparece à parte.

**Níveis de independência do revisor**). Se o roteamento automático não
alcançar esse piso, o motor abre uma action request ao maintainer em vez de
enfraquecer o plano. Plano mandatory-human também escala. Além de um piso
declarado, uma decisão explicitamente desligada permite que planos novos
different-actor aceitem same-actor-separate-execution, com
`delegated-review-disabled` no plano selado, atestação, verificação e
closeout. Ausência legada da chave preserva o comportamento anterior;
mandatory-human e baseline protegida mais forte continuam valendo.

Na revisão por agente da mudança que desliga uma baseline já adotada, o plano
selado mantém `delegated_run_proof_required`. Roteamento independente e conclusão
automática verificada continuam disponíveis só para essa revisão protegida;
trabalho alheio à mudança continua com a capacidade desligada. Prefixo de revisor
sozinho não aprova o próprio desligamento.

Se o init falhar depois de salvar policy ou chave, preserve esses artefatos,
inspecione o estado de publicação informado, conclua o pin daquele issuer e
repita `pose adopt delegated-review --apply`. Publicação sem confirmação de
durabilidade exige inspeção antes de repetir. Decisão ativada não prova recibo
do vendor, identidade humana ou independência cognitiva. Use a
[skill pose-delegate](.agents/skills/pose-delegate/SKILL.md) para escolher review
ou task e seguir próximas ações nativas.

### Execuções delegadas (`pose delegate`)

`pose review` governa o sujeito (bundle, brief, atestação, verify); `pose delegate` governa as execuções.

Um **agente** é um perfil de CLI configurado em `.pose/governance/policy/delegation.json`; um **run** é uma execução; uma **tentativa** é um run e suas continuações; uma **thread** são as rodadas de um escopo. `pose delegate review`, `adjudicate` e `smoke` rodam o brief gerado do bundle selado num worktree descartável no commit selado, só com acesso de leitura, sob o ledger de tentativas e a contenção abaixo; qualquer outro `--access` é recusado.

O agente nunca registra atestação: o motor registra a conclusão de um run de review concluído só como descrevem as conclusões de reviews delegadas abaixo.

Sem `--agent` (ou com `auto`) o roteamento escolhe entre os agentes do propósito: primeiro por `routing.prefer` (padrão `opposite-vendor-of-implementation`, na ordem em que a policy declara seus agentes), depois pelos passos de `routing.on_unavailable` (padrão `same-vendor-other-model`, `wait`, `same-model`). `wait` só se aplica quando todo candidato anterior está limitado com reset conhecido dentro de `routing.max_wait` (padrão 5h) e inicia o run depois do primeiro reset, sem polling.

A implementação contra a qual se roteia é a identidade que o bundle selou; para um bundle selado antes de os bundles a registrarem, o `provenance.implementation` da policy, senão `--lead`.

Um agente nomeado com `--agent` dispensa o roteamento e avisa quando é do vendor da implementação.

Todo run registra a decisão (`routing`: os candidatos, por que cada um foi ignorado, o passo tomado) e `independence_achieved` (`different-vendor`, `different-model` ou `same-model`); sem agente disponível o run não começa e o erro traz a decisão. `--label` nomeia o run, `--lead <vendor>[/<modelo>]` declara a implementação quando o bundle não registra nenhuma, `--dry-run` mostra agente, propósito, acesso, diretório de trabalho e argv resolvidos (com os valores de credenciais autorizadas ocultos) e não reserva nada, e `--json` imprime um documento versionado (`pose.delegate.run/v1`, `plan/v1`, `ls/v1`, `cancel/v1`, `agents/v1`, `error/v1`), inclusive erros de uso.

Em `ls`, `resume`, `cancel` e `agents` as mesmas flags selecionam: um run ou agente que não corresponde não é listado, ou é recusado quando nomeado; `--dry-run` não altera nada em nenhum comando.

As mensagens seguem `POSE_LOCALE` (`en` ou `pt-BR`).

Uma referência de run é um id de run, um id de tentativa, um label ou um prefixo de sessão com seis caracteres ou mais; uma referência ambígua sai com 2 e lista os candidatos.

**Referência de settings.** Cada setting do projeto — valores, limites, interações com outras chaves e quando mudá-la — está documentada em <https://docs.harne8.com/POSE/settings/>, uma página gerada do registro de settings do motor; `pose settings` mostra o valor atual de cada chave.

**Níveis de independência do revisor.** Uma revisão delegada alcança um de três níveis contra a implementação, do mais forte ao mais fraco: `vendor` (outro vendor), `model` (outro modelo do mesmo vendor) e `session` (o mesmo modelo numa sessão diferente da que selou o bundle, provada pelo digest de sessão do run; revisão em par entre sessões é permitida).

Outro vendor é preferido, não obrigatório. `reviewer_floor` em `.pose/governance/policy/review.json` define, por tipo de escopo, o nível mais fraco que aprova; `review.independence_default` em `pose settings` (padrão `vendor`, recusado abaixo de um piso declarado) é o nível que o roteamento tenta primeiro, descendo um nível por vez até o piso e nunca abaixo dele. `pose delegate review` e `pose review batch run` recebem `--independence vendor|model|session`, que só eleva o nível daquele despacho e passa a ser também o piso dele. `pose delegate agents --json --lead <vendor>/<modelo>` mostra os níveis, o padrão, o piso e o nível que cada agente alcança; a garantia da revisão diz o nível que o run alcançou.

Uma atestação de revisão apoiada em um run, no `schema_version` 2, grava esse nível na referência do run (`reviewer_level`: `vendor`, `model`, `session` ou `unproved`), assinado com o resto, e a verificação recusa uma atestação cujo nível gravado difere do nível que a prova do run estabelece; atestações da versão 1, que não gravam nível, continuam sendo lidas.

**Grupos de revisão.** `pose review groups` propõe grupos de escopos relacionados e o comando de cada um; `pose delegate review --group <nome> <escopo>...` roda os escopos dados, em ordem, como um grupo naquele processo.

A partir do segundo membro, cada rodada continua a sessão do membro anterior quando o agente é o mesmo e a sessão pode ser retomada; senão abre uma nova e o run diz por quê.

Um membro cuja continuação o agente recusou é revisado mais uma vez numa sessão nova, dentro do teto de tentativas.

Uma sessão continuada entre escopos pertence à invocação que roda o grupo: outro processo nunca a continua (uma rodada comum posterior de um escopo ainda pode retomar a sessão própria desse escopo, que nenhum outro escopo continuou), um membro rodado sozinho com `--group` registra o grupo e abre a própria sessão, e um grupo interrompido é revisado de novo rodando o comando outra vez.

Um sinal para o grupo: os membros não iniciados são reportados assim e a saída é 130.

Todo grupo proposto, por `pose review groups` e pelas duas formas de `review.batch_grouping`, tem no máximo `review.batch_group_max_members` membros (inteiro, mínimo 1, padrão 6); um limite que não pode ser usado é informado e vale o padrão.

Quando o paralelismo resolvido do run é maior que o número de grupos, `pose review batch prepare` parte o maior grupo em dois, na ordem dos membros, até os grupos alcançarem o paralelismo ou nenhum ter mais de um membro; cada parte registra `split to fit N workers`, que aparece no registro do lote e em `pose review batch status`.

**Grupos do lote em paralelo.** `pose review batch run` despacha até `review.batch_parallel_groups` grupos ao mesmo tempo (padrão 1; `pose settings set review.batch_parallel_groups <n> --apply`, ou `groups` para um despacho por grupo em que o lote foi dividido); `--parallel <n>` reduz esse número numa execução e é recusado acima dele. Com mais de um grupo ao mesmo tempo, todo grupo é preparado antes de o primeiro começar, cada despacho é um processo `pose` próprio no worktree do lote, e conclusões, commits de registros e closes acontecem depois que os despachos terminam, um grupo por vez, na ordem dos grupos. Com um (o padrão), os grupos vão um por vez: cada um é preparado, despachado e concluído, e seus registros são commitados, antes de o próximo ser preparado. Um limite de uso em qualquer grupo impede que os grupos ainda não iniciados comecem; os que já rodam vão até o fim. `pose review batch status` mostra `parallel` e os grupos em `running`.

**Despacho pela política.** `pose review batch dispatch` mostra se `flow.policy` pede uma revisão das specs prontas e o que faria; só `--apply` executa, e nada roda o comando por conta própria. `batched` vence com `gates.batch_ceiling` specs prontas, depois de `flow.batch_max_age_days`, ou por uma spec com prioridade igual ou menor que `flow.dispatch_priority`; `continuous` vence enquanto houver spec pronta à espera; `sequential` nunca vence. Um lote aberto é continuado primeiro. Se a base dele andou e nenhum revisor o viu, ele é descartado e validado de novo na base atual; se uma revisão já tinha começado, ela é concluída e nada mais do lote é despachado. Chamar de novo depois de uma interrupção retoma o run e não cria outra tentativa.

**Regra de convergência.** Confira `convergence.blocks` e `accepted_risk_severities` na política adotada. Se `pose review batch status` indicar `wait`, aguarde o revisor e consulte o estado antes de retomar.

Um projeto adota a regra declarando `convergence` na sua política de revisão; a política distribuída não a declara, e sem ela nenhuma regra vai escrita no brief.

O seu `convergence.blocks` diz o que bloqueia uma aprovação: `high-or-contract` (o padrão quando `convergence` é declarado sem `blocks`: um achado high, ou um medium que quebra um requisito declarado ou um contrato público com cenário concreto), `high` ou `any`.

A regra vai escrita no brief de cada revisor de um projeto que a declara, que também pede, para cada follow-up, a mudança sugerida e se ela é pequena e está dentro do escopo.

O que a regra torna follow-up precisa ser aceito como risco: `pose check` recusa `high-or-contract` ou `high` se `accepted_risk_severities` não tiver `low` e `medium`, e `any` se não tiver `low`, porque um achado low nunca é bloqueante. `convergence.confirmation_after_round` (um número de rodada; 0 ou ausente nunca confirma) abre rodadas de confirmação a partir daquela rodada, nas quais um achado medium que não é regressão é follow-up sob qualquer regra: com ele definido, `pose check` recusa toda regra, `any` incluída, se `accepted_risk_severities` não tiver `low` e `medium`.

Um achado não bloqueante não é adiado por ser baixo ou por não citar requisito.

Um follow-up nunca vira dispensa: o lead julga cada um pelo mérito, corrige agora os que valem a pena, seja qual for a severidade, e decide o resto como `wait` com motivo próprio; `pose review batch status` repete isso e nomeia o membro cuja revisão pediu mudanças sem nenhum bloqueante.

Um agente schema 2 pode optar por `review_profile.command` e `review_profile.resume_command` somente para review governado. A ausência preserva o adaptador read existente; tasks, adjudicação e smoke mantêm seus comandos. Um agente retomável deve declarar o comando retomado do perfil com `{session}`. Falha do perfil selecionado nunca volta ao perfil read ou de task. Policy e proveniência continuam vinculando os comandos selecionados. Parsers antigos estritos recusam o campo novo. O codec Claude configurado canonicaliza init tipado repetido somente quando identifica a mesma sessão, antes da captura. Identidades diferentes e ambiguidade de regex genérica continuam recusadas; proveniência bruta, redação e canais de limite/reset usam os bytes originais.

O perfil de revisão Claude sandboxed que o pose-dist qualificou para as próprias revisões usa safe/restricted, somente Read/Grep/Glob/Bash, sandbox obrigatório dos comandos (`failIfUnavailable:true`, `allowUnsandboxedCommands:false`) e source selado sem escrita.

Os wrappers fresh e resume exigem bubblewrap, socat e jq no Linux (jq também no macOS), com dica de instalação na recusa.

Cache/temp do Go ficam em scratch privado da operação fora do checkout; o cache de módulos existente é lido, e downloads indisponíveis ou testes que escrevem no source podem falhar.

O perfil instrui o revisor a rodar `go clean -cache` como último comando Bash dentro do sandbox; o motor confere a limpeza independentemente, com os limites inalterados, e mantém limpeza incompleta como falha.

Nunca limpar o cache controlado pelo adaptador fora do sandbox: um teste pode substituir seu caminho por um symlink.

A qualificação cobre a fronteira dos subprocessos shell do Claude, não isolamento do executável confiável nem sigilo de credenciais arbitrárias.

Checks de integridade do checkout continuam obrigatórios.

Instalar o motor não adota o perfil em outra instância; copie e qualifique o bloco explícito da policy antes de usá-lo.

O wrapper também nega o Git comum físico resolvido, pois o Claude o permite automaticamente em worktrees.

Para esse perfil opt-in, o POSE prepara somente diretórios vazios `.claude/.cc-writes` na raiz descartável e nos componentes declarados antes do snapshot; arquivos novos e alterações posteriores continuam recusados.

A limpeza final dentro do sandbox também remove somente diretórios `go-build*` diretamente em GOTMPDIR, depois de todos os jobs terminarem.

`pose delegate ls` lista as tentativas pelo run mais recente com estado, propósito, agente, label, turnos, idade e último passo — para um run interrompido também a causa, se há draft parcial, o instante de reset e o tempo restante — e os runs em andamento com a vivacidade do processo. `pose delegate cancel <run>` para um run em andamento; ele é registrado `failed` com a causa `cancelled`, e a tentativa continua consumida. `pose delegate agents` lista cada agente com vendor, modelo, se a CLI está no path, o instante de reset do último limite de uso registrado e o estado que o roteamento lê: `available`, `limited until <instante>` (o último run atingiu um limite de uso cujo reset ainda não chegou), `missing` (a CLI não está no path), `unknown` (o histórico de runs não pôde ser lido inteiro) ou `probe-failed` (o `probe` opcional falhou dentro do seu limite).

A disponibilidade é lida do path e dos runs registrados; só um probe configurado executa algo. `pose delegate review|adjudicate|smoke --detach` inicia o run como um processo próprio, numa sessão própria que sobrevive ao terminal de quem chamou, e retorna na hora com a tentativa (uma referência de run) e o caminho do seu log; um run cuja rota precisa antes esperar o reset de um limite de uso não é destacado. `pose delegate wait <run> [--timeout <d>] [--json]` é um processo comum em primeiro plano que termina quando o run termina e imprime uma linha — run, estado, decisão, se é retomável, instante de reset — com o código de saída `0` aprovado, `10` mudanças pedidas ou rejeitado, `20` falhou (também um run concluído sem decisão), `30` interrompido, `40` travado (`stalled`), `50` a espera esgotou o tempo, e `2` para erro de uso; todos os que esperam são liberados, um run já encerrado retorna na hora, e matar um wait deixa o run rodando.

O processo que roda uma tentativa reescreve um heartbeat no seu marcador a cada 10 segundos; um run cujo heartbeat tem mais de três intervalos e cujo processo comprovadamente não existe mais é registrado `stalled` pelo primeiro leitor, por uma reivindicação exclusiva com que todos os leitores concordam, e `ls` mostra a idade do heartbeat de cada run em andamento. `pose delegate watch [<run>|<label>]` mostra uma tentativa como uma tarefa só: os runs registrados são reproduzidos com um marcador onde um run retomou outro e o run interrompido nomeando o run que o continuou, e uma tentativa em andamento é então acompanhada pelos eventos normalizados e redigidos que o seu processo grava à medida que chegam, até o registro ser publicado; `--no-follow` imprime o que existe e sai, `-v` acrescenta o fim da saída de cada ferramenta (`--lines <n>`, padrão 12) e `--json` imprime NDJSON.

Sem referência ele acompanha o único run em andamento; num terminal, caso contrário, abre o fzf com um preview do run sob o cursor atualizado a cada `--refresh <d>` (padrão 2s, 0 desliga), ou um menu numerado sem fzf; fora de um terminal uma referência ausente sai com 2 e lista os candidatos.

Cores só aparecem num terminal e seguem `NO_COLOR`.

Um evento ao vivo é redigido com as credenciais e as referências de sessão que o stream declarou até ali; os eventos vinculados ao registro são derivados de novo do transcript inteiro. `on_terminal` num agente (ou, senão, num propósito) é um comando executado uma vez depois que um run termina, só com `POSE_DELEGATE_RUN` e `POSE_DELEGATE_STATE` no ambiente, o diretório de runs como diretório de trabalho, um grupo de processos próprio e um limite (`timeout`, padrão 30s, no máximo 5m); a falha dele é registrada ao lado do run, mostrada pelo `ls`, e nunca muda o estado do run. `pose delegate handoff <run> --to <agente|auto>` continua um run que parou interrompido ou falho, sem conclusão, com outro agente na mesma tentativa e no seu orçamento de continuação, que é o `resume.max_resumes` e o `max_wall_time` do agente que abriu a tentativa (3 e 60 minutos por padrão), qualquer que seja o agente que a continua, de modo que trocar de agente nunca o amplia; um run concluído, o mesmo agente e um run já continuado são recusados, e um run repassado não é mais retomado.

O brief é o brief gerado do predecessor seguido de uma seção rotulada: a mensagem final parcial do predecessor e os comandos que ele rodou com o status de saída, pareados pelo identificador de chamada que o stream do agente registra e, sem ele, deixados como desconhecidos em vez de adivinhados, cada um com seu digest, citados para que nenhuma linha vire uma decisão, limitada a 16 KiB com o corte declarado, e uma instrução de reverificar.

Só o run de handoff conclui.

O registro vincula o digest do brief base e o da seção em `handoff_digest`, nomeia o predecessor em `hands_off_from`, e uma prova assinada verifica a seção contra o registro do predecessor. `--to auto` roteia como o propósito, excluindo o agente parado e pulando os indisponíveis.

Um run ou handoff em primeiro plano que para interrompido num terminal oferece esperar o reset e retomar, fazer o handoff ou cancelar, oferecido mesmo sozinho, e não faz nada até a resposta; o resultado do comando que parou, `ls --json` e `wait --json` trazem os mesmos caminhos em `next_actions`, cada um com o comando, se está disponível agora — avaliado pelo planejamento que o comando roda, orçamento e limite de espera incluídos — e por que não, e um `cancel` que deixa o run parado. `watch` marca um handoff com `⇄`, ao lado do `↻` de uma retomada. `pose delegate task <prompt-file|->` entrega qualquer tarefa a outro agente: o prompt vai pelo stdin em `--cd` (padrão: o diretório atual) com o comando do agente para `--access read|sandboxed|write|full`; o padrão é `purposes.task.default_access` (read quando ausente), `full` nunca é padrão e imprime um aviso dizendo o que ele desliga.

O template de uma task posiciona `{add_dirs}`, `{no_network}` e `{outside_git}`, preenchidos a partir de `add_dir_args` (com `{dir}`), `no_network_args` e `outside_git_args` do agente; `--add-dir`, `--no-network` e `--effort` que o template do agente não comporta são recusados com saída 2, assim como `--no-network` com `write` ou `full`.

A mensagem final vai para o stdout e o código de saída do agente é devolvido; `--json` troca os dois por um documento.

Uma task roda no diretório real: a contenção limita seu tempo e sua saída, não seu sistema de arquivos.

O registro (prompt, stream, stream de erro, eventos normalizados, argv, nomes das variáveis removidas, código de saída, label) fica só para o dono no diretório de estado do usuário (`$XDG_STATE_HOME/pose/delegate/`, em que `XDG_STATE_HOME` só vale como caminho absoluto e o padrão é `~/.local/state`), ou, com `--record`, no diretório `delegate-runs` de `.pose`.

O diretório de estado pode ser alcançado por um link do próprio usuário; resolvido, ele e todo diretório acima dele devem pertencer ao usuário ou ao root e não ser graváveis por grupo nem por outros usuários, salvo com sticky, e `pose`, `pose/delegate` e o diretório do projeto abaixo dele devem ser diretórios reais do usuário que nenhum grupo ou outro usuário possa gravar; uma task se recusa a registrar ou ler em qualquer outro lugar e nomeia o diretório (no Windows só links são recusados). `--detach` inicia uma task como os propósitos de review iniciam um run destacado e devolve a tentativa, o log e o lugar do registro; um prompt enviado por pipe a `task -` ou `resume --prompt -` é lido antes de destacar e escrito no run destacado por um pipe, nunca por um arquivo, e uma recusa antes de a tentativa ser reservada devolve o documento e o código de saída do primeiro plano.

Uma chamada destacada guarda o log e a devolução em `.pose/review-private/supervisors`, que, com todo diretório até a raiz do projeto, deve ser do usuário e não gravável por grupo nem por outros usuários, e cujos ancestrais da raiz devem pertencer ao usuário ou ao root e não ser graváveis por mais ninguém, salvo com sticky; a raiz é resolvida uma vez e só essa raiz resolvida é usada, quem chama a partir de um diretório que não existe mais é recusado, e o histórico privado de tasks de um projeto é indexado pela raiz resolvida (registros que um motor anterior guardou sob uma grafia com link continuam sendo lidos).

Uma chamada destacada só acredita numa devolução depois que o prompt enviado por pipe passou e um run reservou a tentativa que ela nomeia.

Um checkout que não atende a isso ainda roda em primeiro plano; no Windows só links e não diretórios são recusados, e ACLs não são verificadas.

Uma task nunca é evidência: nenhum leitor de review a lê, `pose review attest --run` a recusa pelo nome, e `wait` devolve 0 quando o agente teve sucesso, sem decisão. `ls`, `watch`, `wait`, `cancel`, `resume` e `handoff` funcionam com tasks; `resume` sem `--prompt` envia uma mensagem padrão de continuação, com os `resume.commands` do agente para o acesso da task, e `--agent auto` roteia contra a sessão que a lançou.

Uma task também pode continuar uma sessão que o POSE nunca registrou, como uma que um launcher pessoal abriu, com `--session <id> --agent <nome>`: o comando de resume do agente para o acesso roda com essa sessão, o prompt é opcional, e o registro diz que continuou uma sessão sem guardá-la. `pose review dispatch`, `resume` e `status`, os aliases que esta superfície depreciou, foram removidos: cada um sai com 2 e nomeia o substituto em `pose delegate`.

`delegation.json` é schema 2: `agents` (vendor, modelo, `cli`, `events`, `commands` por acesso, `effort`, `timeout`, `limit`, `session`, `resume`, `executor`, `containment`, `on_terminal`, `probe` — `command` e um `timeout` opcional de até 60s, padrão 10s, sem placeholder), `routing` (`prefer`, `on_unavailable`, `lead_models` como `{vendor: modelo}` em minúsculas, `max_wait` de até 24h), orçamentos por propósito (`purposes.<review|adjudicate|smoke|task>.max_runs_per_bundle`, `timeout`) e `env_unset`.

Templates de comando são arrays de argv; `{output}`, `{session}` e `{effort}` são elementos inteiros, nunca interpolados, e `{effort}` vira o fragmento de argv do nível de esforço do agente.

O `max_runs_per_bundle` do próprio agente vence o do propósito; o `timeout` do propósito vence o do agente. `pose update` converte `reviewers.json` (schema 1) em `delegation.json` de forma determinística e o remove: cada adapter vira um agente cujo comando `read` é o comando do adapter, um orçamento comum a todos os adapters vai para os propósitos do caminho de review, e cada agente projeta exatamente o adapter de origem.

O arquivo convertido é arquivado fora de `.pose/governance/policy` e citado em `migrated_from`, de modo que um run registrado antes da conversão mantém sua baseline de policy enquanto `delegation.json` for exatamente essa conversão; editar `delegation.json` encerra isso, como qualquer mudança de policy.

O motor lê `reviewers.json` enquanto `delegation.json` não existe e recusa quando os dois existem.

Um adapter schema 1 que interpola `{output}` ou `{session}` dentro de um argumento (em código `sh -c`, por exemplo) não é convertido: `pose update` avisa e mantém `reviewers.json` até o template passar o placeholder como elemento inteiro.

```json
{
  "schema_version": 2,
  "agents": {
    "codex": {
      "vendor": "openai", "model": "gpt-6.1-sol", "cli": "codex", "events": "codex-jsonl", "timeout": "60m",
      "commands": {"read": ["codex", "exec", "-m", "gpt-6.1-sol", "{effort}", "-s", "read-only", "--json", "-o", "{output}", "-"]},
      "effort": {"default": "medium", "levels": {"medium": ["-c", "model_reasoning_effort=\"medium\""], "high": ["-c", "model_reasoning_effort=\"high\""]}}
    },
    "claude": {
      "vendor": "anthropic", "model": "claude-opus-5-5", "cli": "claude", "events": "claude-stream-json", "timeout": "60m",
      "commands": {"read": ["claude", "-p", "--model", "claude-opus-5-5", "--permission-mode", "plan", "--output-format", "stream-json", "--verbose"]}
    }
  },
  "purposes": {"review": {"max_runs_per_bundle": 3}}
}
```

O processo filho não recebe nenhuma variável de sessão do agente pai (`CLAUDECODE`, os marcadores de sessão `CLAUDE_CODE_*`, `CODEX_THREAD_ID`, `CODEX_SESSION_ID` e os demais nomes que Claude Code e Codex definem para seus filhos), nem os nomes de `env_unset`, mesmo quando a allowlist de contenção os cita; o run registra os nomes removidos em `env_removed`, nunca os valores. O `events` do agente (`codex-jsonl`, `claude-stream-json` ou `plain`) escolhe o parser que transforma o stream redigido em eventos normalizados — turno, mensagem, chamada de ferramenta, saída de ferramenta, limite de uso, mensagem final, erro — guardados ao lado do transcript do run como `<run>.events.ndjson` e vinculados ao registro por `events_digest`. Um agente que não grava arquivo `{output}` tem o draft tirado da mensagem final que o stream traz. Um run em andamento é conhecido por um marcador privado em `.pose/review-private/active/`, que identifica o processo como uma trava de start.

#### Aposentando um launcher pessoal

Um launcher pessoal — script, skill ou nota de uma pessoa que roda o agente de outro vendor e acompanha seus logs — é aposentado quando o check de paridade passa: `go test ./internal/cli -run 'LauncherParity|ActiveDocument' -count=1` em `pose-mcp`, registrado como o check `launcher-parity` da matriz de validação. A matriz de paridade da distribuição (`delegation-launchers.json`, no repositório do POSE, não numa instância instalada) mapeia cada capacidade que o ADR de delegação lista para os launchers ao comando `pose delegate` que a substitui e aos testes que a cobrem; o check falha enquanto uma linha não tem comando ou teste, nomeia um teste ou uma flag que não existe, ou o ADR lista uma capacidade que nenhuma linha carrega, e um segundo check falha enquanto um documento ativo, skill ou texto de ajuda nomeia um comando substituído ou um launcher fora de uma nota de remoção. O POSE nunca altera arquivos fora do repositório, então quem opera aposenta o launcher:

1. Declare os agentes em `.pose/governance/policy/delegation.json` a partir das próprias invocações do launcher: um comando por acesso, `resume`, `limit`, `session`, `events`, `outside_git_args`, `add_dir_args` e `no_network_args`; `pose delegate agents` mostra o que foi lido.
2. Substitua cada uso: uma review por `pose delegate review`, uma adjudicação por `pose delegate adjudicate`, qualquer outra tarefa por `pose delegate task`, uma continuação de um run que o POSE registrou por `pose delegate resume` ou `pose delegate handoff` (eles reaproveitam o agente, o acesso e os settings dele), uma sessão que o launcher deixou interrompida por `pose delegate task --session <id> --agent <nome>` — passando os settings que o launcher usou (`--access`, `--cd`, `--add-dir`, `--effort`, `--no-network`), que o POSE não consegue recuperar de uma sessão que nunca registrou; o run que ele registra então é retomado por `pose delegate resume`, reaproveitando-os — um run em segundo plano por `--detach` e `pose delegate wait`, o acompanhamento por `pose delegate watch` e a listagem por `pose delegate ls`.
3. Remova o launcher do `PATH`, e as skills, aliases e notas que mandam uma pessoa ou um agente chamá-lo.
4. Guarde os logs antigos dele só como histórico somente leitura; o POSE não os importa, e uma review que eles guardam continua sendo o que era.

Registros históricos — ADRs, relatórios, roadmaps, changelogs, manifestos de release, specs concluídas e knowledge — continuam nomeando os launchers e os aliases removidos como foram escritos.

### Tentativas e histórico de review delegado

`pose delegate review|adjudicate|smoke <escopo|bundle>` reserva uma tentativa imutável antes de iniciar o agente configurado. Um run completed no mesmo bundle exige `--reason <text>` explícito para cada novo dispatch, inclusive com outro agente ou kind de brief. A quota é relida na execução e inclui tentativas falhas e reservadas; preview não autoriza o futuro. Chamadas concorrentes disputam um slot ordinal; a perdedora recusa sem iniciar adapter ou repetir. O motivo aceita uma linha de até 2048 bytes; não inclua segredos ou identificadores de sessão.

Reservas ficam em `.pose/execution/review-attempts/`, recibos finais ligam o run, e `.pose/evidence/review-run-ledger/` testemunha bytes exatos do run e digests do transcript. Toda publicação usa o publisher exclusivo com sync. Runs novos carregam `ledger_version: 1`, `attempt_id` e motivo opcional; runs legados schema-1 preservam a identidade, sem inventar reserva ou assinatura. Reserva incompleta, witness/run/transcript ausente, recibo inconsistente, registro desconhecido ou limite de leitura esgotado tornam a cobertura explicitamente incompleta. Inspecione; não há exclusão, truncamento, reparo ou retry automático. Atualize juntos os writers que compartilham esses diretórios. Continuidade e proveniência autenticada continuam entregas separadas.

`pose history-check --strict` detecta runs testemunhados ausentes ou reescritos e modificações/exclusões Git em runs, ledger e reservas imutáveis versionados, inclusive staged ou commitados. Histórico contendo apenas delegação é suportado. É necessária confiança em Git/filesystem: apagar evidência ainda não ancorada e seus witnesses não pode ser provado pelo mesmo armazenamento apagado. Não se alega armazenamento append-only criptográfico ou identidade de vendor. Registros limitam-se a 1 MiB, inventários a 10000 entradas, leitura de JSON de runs a 32 MiB por operação, transcripts a 256 MiB cada e 512 MiB por verificação, e observação Git a 8 MiB/30 segundos; limite esgotado é unknown, nunca histórico truncado considerado íntegro.

`pose review verify` e MCP mostram runs anteriores do mesmo scope junto da atestação, inclusive drafts que rejeitaram. `pose insights` é alias de `pose stats`; texto, JSON, HTML e MCP `pose_insights` mostram runs por bundle, tentativas, reruns e taxa declarada de aprovação de drafts por adapter. A janela limita os eventos contados; o histórico anterior completo classifica reruns. A taxa usa drafts completed, não superseded, com uma linha inequívoca `decision: approved|changes-requested|rejected`; saída ambígua, falhas e runs stale ficam unknown. Runs legados sem reserva contam como tentativas individuais sem afirmar que houve reserva. Labels e taxas de drafts não são aprovações verificadas e nunca aplicam atestação ou adotam delegated-review automaticamente.

**Runtime opcional por worktree.** `pose runtime start` inicia, destacado, um runtime para este worktree; `attach` e `status` fazem o handshake com ele, `stop` o drena (`--drain <d>`, padrão 5s) e diz quantas requisições em voo terminaram e quantas foram abandonadas, `restart` é stop e depois start, e `serve` o roda em primeiro plano (`--idle <d>`, padrão 30m, para um runtime ocioso; 0 nunca para).

É opt-in: nenhum outro comando o inicia, e todo comando roda standalone com ou sem ele.

O runtime é identificado pelo usuário, pelo worktree canônico (links resolvidos) e pelo diretório comum do Git, de modo que dois worktrees de um repositório, ou dois usuários, nunca compartilham um; o handshake compara também engine, build, protocolo e schema, e um attach de outro engine é recusado nomeando o campo.

O endpoint é um socket de domínio Unix (Linux, macOS) com modo 0600 num diretório 0700 do usuário (`$XDG_RUNTIME_DIR/pose`, senão `pose-runtime-<uid>` sob o diretório temporário, ou `POSE_RUNTIME_DIR`), cujo par o sistema operacional identifica antes de se ler um byte; um link, um modo frouxo, outro dono ou um arquivo que não é socket são recusados, e um socket em que ninguém responde é substituído.

Não há TCP nem token.

A fatia 1 não hospeda nenhuma operação do domínio: responde handshake, status e stop, não confere autoridade, assinatura nem presença, e cada restart tem uma época nova, sem herdar nada.

No Windows, que não tem implementação de named pipe aqui, `status` informa `unsupported` e todo comando roda standalone. `status` sai com 0 para running, standalone e unsupported e com 1 para um runtime incompatível; `attach` também sai com 1 quando não há o que anexar. `--json` imprime o documento `pose.runtime.status/1`.

**Checks hospedados e o memo residente do Git.** `pose runtime run [--envelope] [--timeout <d>] <comando> [args...]` roda `review-check`, `closeout-check`, `artifact-check`, `surface-check` ou `roadmap-check` no runtime do worktree quando há um rodando, compatível e disposto, e standalone neste processo caso contrário; o código de saída e a saída são os do comando, e `--envelope` imprime um documento (`pose.runtime.run/1`) com eles e com `via` (`runtime` ou `standalone`), o `fallback_reason`, o `outcome` tipado (`completed`; `error` quando o comando rodou e terminou mas a saída (acima de 2 MiB) não volta, com o código de saída do comando; ou `unknown` para um prazo ou uma resposta perdida), a época e os acertos do memo.

O runtime recusa, antes de o comando começar, o que ele não hospeda e um chamador cujo digest de ambiente (as variáveis `POSE_`, `HARNE8_`, `GIT_`, `CLAUDE` e `CODEX`, `XDG_STATE_HOME`, `XDG_CONFIG_HOME` e `XDG_RUNTIME_DIR`, o locale, `HOME`, `NO_COLOR` e o usuário) difere do dele, e o chamador roda standalone; um comando que chegou ao runtime e cuja resposta não voltou inteira, ou cujo `--timeout` passou, pode ter rodado e nunca é repetido standalone sem pedido: sai com 1 e diz isso.

O runtime roda os comandos hospedados como o usuário que o iniciou, no seu worktree, com a saída de um não terminal, nas faixas de admissão descritas adiante; um comando que ainda espera o seu slot quando o `--timeout` passa é recusado, não iniciado, de modo que o chamador o roda standalone.

Um runtime também guarda, entre comandos, a saída das leituras do Git que são funções puras de ids de objeto ou do commit que o HEAD nomeava quando rodaram, chaveada por esse commit e pelo estado raso (256 MiB, a menos recentemente usada primeiro; não para um worktree vinculado): o segundo `review-check` deste repositório levou cerca de 10 s contra cerca de 25 s standalone, com a mesma saída.

O runtime admite os comandos hospedados em duas faixas, cada uma com seus slots e uma fila limitada: `short` (`surface-check`, cerca de 10 ms neste repositório) e `heavy` (os demais comandos hospedados; `roadmap-check <slug>` leva minutos aqui), 2 e 1 slots por padrão e filas de 16 e 4; `pose runtime start|serve` aceitam `--short-slots`, `--heavy-slots`, `--short-queue`, `--heavy-queue` e `--memo-mib` (padrão 256).

Uma consulta curta não espera atrás de um check pesado, e um comando que encontra todos os slots da sua faixa ocupados e a fila cheia é recusado antes de esperar e roda standalone. `status` e o handshake trazem, por faixa, `<faixa>_slots`, `_queue_limit`, `_queued`, `_running`, `_admitted`, `_refused`, `_wait_ms_total` e `_wait_ms_max` em `metrics`.

Uma medição do runtime num repositório real, com os limiares fixados antes dos números, é `POSE_RUNTIME_MEASURE=<arquivo> go test ./internal/cli -run TestMeasureTheRuntimeOnTheRealRepository`; o relatório fica em `.pose/knowledge/reports/`.\n\n**Rodadas de review.** As rodadas de um escopo são os bundles selados em que uma review delegada concluída terminou, na ordem em que esses runs terminaram; `pose review verify`, `pose delegate ls` e `pose insights` mostram a rodada.

A partir da rodada 2, o brief gerado (template `review-brief/2`; runs com `review-brief/1` continuam verificando) traz uma seção `Previous round` construída do ledger: cada finding aberto com o identificador que mantém entre rodadas (`R<rodada>-<id>`), sua severidade, disposição e local, o run anterior e o digest do seu draft.

O draft do revisor é o bloco de código cercado cuja info string é `pose-draft`: JSON com `schema` `pose.review.draft/v1`, `decision` e `findings` (`id`, `severity` high|medium|low, `disposition` blocker|follow-up, `file`, `line`, `summary`), e a partir da rodada 2 `prior_findings` (`id`, `status` fixed|partial|not-fixed|superseded, `evidence`) e `sweep`.

Um finding reportado `partial` ou `not-fixed` mantém seu identificador no brief seguinte.

Um draft da rodada 2 em diante que deixa um finding aberto sem conta, marca um como `fixed` sem evidência ou não declara a varredura é registrado com `draft_problems`, o `wait` o reporta como `invalid`, e ele nunca é aceito como aprovação.

Com `routing.rounds` `continue-thread` (o padrão), uma rodada retoma a sessão com que a rodada anterior terminou, pelo comando de resume do agente; ela abre uma sessão nova, registrando o motivo, quando o agente ou seu vendor muda, a cadeia de drafts está quebrada, essa sessão não pode ser retomada, o caminho do checkout da rodada anterior ainda existe (uma sobra ou uma run viva), ou a rodada atinge `routing.round_threshold` (5 por padrão), onde o `verify` também avisa que as rodadas não estão convergindo.

Quando esse caminho só é ocupado depois que a rodada foi planejada, a rodada mantém a sessão continuada mas trabalha no próprio diretório, e a run registra a mudança em `safety.limitations`. `cold-session` abre uma sessão nova a cada rodada.

Cada run registra sua `round` e sua `thread`; `pose insights` reporta, por escopo, findings por rodada, rodadas até a aprovação, e como os findings anteriores foram contabilizados em rodadas continuadas e frias.

Uma rodada anterior cujo registro não está íntegro faz o brief recusar.

Cada run também registra, como `brief_round`, o que o seu brief disse sobre as rodadas anteriores, findings abertos incluídos; `verify`, resume, handoff e `review draft-check <run>` re-renderizam o brief a partir desse registro, e o draft é julgado contra ele na conclusão e na verificação, nunca mais contra o ledger, de modo que runs retidos depois, que podem renumerar as rodadas, não mudam nenhum dos dois.

Um finding que esses runs trazem não faz parte, portanto, das rodadas do run julgado: ele fica visível no ledger, e não reabre uma aprovação.

Um motor anterior ao campo recusa esse registro de run e lê o histórico de runs como incompleto.

**Runs delegados pelo MCP.** `pose_delegate_start` (review, adjudicate ou smoke), `pose_delegate_status`, `pose_delegate_wait`, `pose_delegate_resume` e `pose_delegate_handoff` rodam `pose delegate … --json` no projeto que o servidor resolveu para a chamada, então todo plano, recusa e run é o da CLI: um start, resume ou handoff é sempre destacado e volta quando o run reservou sua tentativa (sem `apply` ele faz a prévia), um status nunca bloqueia, e um wait bloqueia no máximo seu `timeout_seconds` (300 no máximo), devolvendo `still-running` quando o limite passa. Recusas trazem o mesmo `reason_code` do documento de erro da CLI (`rerun-without-reason`, `budget-exhausted`, `containment-incompatible`, `agent-unavailable`, `no-agent`), e os resultados trazem só o resumo normalizado: nenhum transcript, prompt, referência de sessão ou valor de ambiente. `pose delegate resume` e `handoff` aceitam `--detach` como os propósitos. Uma task não é iniciada pelo MCP.

### Manter a delegação proporcional

Delegue uma pergunta ou alteração delimitada, com paths, critérios de aceite,
acesso permitido e condição de parada. Forneça referências e trechos pertinentes;
guarde transcrições e saídas completas em arquivos. Use o propósito nativo `task`
para implementação ou investigação e o brief selado gerado pelo motor para
conclusões governadas de revisão, adjudicação ou smoke.

- Mantenha a coordenação e os passos mecânicos de CLI na execução principal.
  Não crie um coordenador secundário apenas para vigiar outro agente ou
  preencher argumentos de comandos.
- Consulte `agents` e confira o preview da rota antes de iniciar. Registre modelo,
  fornecedor, esforço, acesso e tentativa; preserve a independência exigida
  pelo plano selado.
- Acompanhe a execução com `watch` ou `wait` nativos. Informe mudanças de etapa
  e findings; evite gastar turnos relendo logs que não mudaram.
- Retome ou transfira a tentativa existente quando seu estado permitir. Preserve
  registros de falha e limite de uso e respeite seus orçamentos. Não abra uma
  nova execução para contornar limites nem invente horários de reset ausentes
  na resposta do fornecedor.
- Antes de revisar um escopo novo em worktree descartável, confira se o checkout
  selado contém índice e validação estruturada correspondentes ao código. Persista
  inputs derivados ausentes antes da validação final; dados não commitados não
  vão ao checkout.
- Confira autenticação e formato de saída/captura ao configurar um agente ou após
  falha de setup. Disponibilidade e preview de rota não comprovam uma chamada ao
  modelo nem uma conclusão verificável.
- Execute regressões focadas enquanto altera código. Reuse evidência canônica
  atual quando coverage e proveniência nativas comprovarem sua aplicação;
  repita checks invalidados por mudança material. Preserve checks obrigatórios,
  controles e julgamentos independentes; sucesso de task não aprova uma revisão.
- Reaproveite corpus e fixtures pertinentes. Acrescente ensaio apenas para risco,
  contrato ou finding identificado, com escopo limitado. Um piloto de qualificação
  do motor tem escopo próprio e não vira checklist automático de cada spec.
- Separe tempo de máquina e CPU/RAM dos tokens de entrada, saída e cache. Não
  deduza custo faturado ou contexto único de contagens cumulativas de tokens.

Aplique estas práticas no review-plan e no workflow existentes. Elas não criam
outra camada obrigatória de ensaio, relatório ou aprovação. Consulte nas seções
seguintes os detalhes técnicos de roteamento e execução.

### Limitar a execução do adapter delegado

Declare `containment` opcional em cada agente de `.pose/governance/policy/delegation.json`, contenção schema 1 e `trusted-process`. O backend exige executável local confiável. Worktree compartilha Git; não isola filesystem, raiz original, rede, credenciais em disco, CPU ou memória. Exigência indisponível é recusada antes da reserva/spawn. Linux qualifica término do grupo somente com inventário observável e verificação após kill. Filho que escapa do grupo fica fora dessa cobertura; cross-build não qualifica runtime Windows/outras plataformas.

**Gitlinks selados num despacho.** Um bundle que sela um gitlink é despachado com esse gitlink no pin selado, lido do repositório aninhado da própria origem e nunca buscado. Antes de um despacho, cada repositório aninhado que o sujeito sela precisa estar inicializado na origem, no próprio top level, com o commit fixado, a árvore dele e todo pin aninhado presentes localmente; o diretório de checkout de cada um no worktree do despacho precisa estar vazio. Um pin ausente localmente recusa o despacho, nomeia o gitlink e diz o remédio: trazê-lo para o repositório aninhado da origem (`git -C <caminho> fetch`, ou fazer checkout do pin ali uma vez) e despachar de novo. O motor exige Git 2.31 ou mais novo (`--path-format`); um despacho de revisão exige um Git que nunca busca um objeto ausente (`GIT_NO_LAZY_FETCH`): 2.44.1, 2.45.1, ou 2.46 e mais novos.

```json
{
  "containment": {
    "schema_version": 1,
    "profile": "trusted-process",
    "required": ["bounded-capture", "environment-allowlist"],
    "environment": ["LANG"],
    "credentials": ["REVIEWER_API_KEY"],
    "stream_bytes": 8388608,
    "output_bytes": 65536,
    "retained_bytes": 16777216,
    "retention_ttl_seconds": 0
  }
}
```

Mantenha listas `environment`/`credentials` únicas sem distinguir maiúsculas/minúsculas, com no máximo 128/32 nomes. Tokens ambientes são excluídos. Perfil explícito usa HOME descartável privado; ausência é classificada `legacy-trusted` e conserva HOME por compatibilidade. A filtragem não impede leitura de arquivos do mesmo usuário. Autorize nomes de credenciais; não coloque valores em policy, argv, brief ou notas. Hooks de loader e variáveis de redirecionamento Git não podem ser autorizados. Credenciais/sessões recebem redação em uma passagem limitada, com maior match primeiro. A proteção cobre valores exatos, sem alegar DLP ou detectar variantes codificadas emitidas por executável hostil.

Use timeout de 1ms a 24h, default 60m. Omita `max_runs_per_bundle` para default finito de três; valor explícito deve ser 1..100, inclusive no legado. Zero/null explícito é inválido. Defaults de `stream_bytes`, `output_bytes`, `retained_bytes`: 8MiB/64KiB/16MiB; ranges explícitos: 1..64MiB, 1..128KiB, 1..128MiB. Reserve `stream_bytes + 6*output_bytes + 1048576` para escaping JSON/metadados. Orçamento retido cobre run+transcript por execução, além dos inventários limitados de ledger/provas; não é quota global de armazenamento, memória do adapter ou disco do SO. Configurações de memória/CPU, TTL positivo e campos de enforcement desconhecidos são recusados.

Limite setup a dois minutos/64KiB de diagnóstico descartado e desative hooks de checkout não selados. Capture stdout/stderr juntos com orçamento finito; leia `{output}` por descritor da raiz aberto antes do spawn. Recuse symlinks, arquivos especiais, identidade alterada e excesso de bytes. Notas exigem arquivo regular sem symlink, UTF-8 até 16KiB. Não interpole brief/notas em shell. Captura truncada/insegura ou impossível de redigir vira failed/incomplete e retém zero bytes dos canais: um corte pode dividir credencial. O draft não governa autoridade. Cancelamento do caller e sinais de interrupção/término CLI encerram o conjunto coberto; espera de pipes é limitada.

Consulte `safety` no run imutável, CLI dispatch/verify/resume e projeção MCP review-bundle existente: profile/platform, capacidades disponíveis/indisponíveis, limites, completude, causa, identificador de runtime e OperationResult B12 de cleanup. Cleanup valida ownership e remove workspace/registro Git exato pelos descritores confinados; nunca faça prune global. Inventários: workspace 100000 entradas e os bytes da árvore do commit em checkout mais 256MiB (no mínimo 256MiB, no máximo 4GiB), registro 1024/256MiB, runtime 4096/128MiB, profundidade 128. Chamadas filesystem dependem de latência de I/O; nenhum deadline absoluto de syscall é alegado. Falha mantém recursos incertos, separada do draft de domínio, devolve erro operacional, bloqueia autoridade/continuação e permanece erro em replay idempotente sem novo spawn. Inspecione o identificador de runtime e seu registro em vez de reexecutar como compensação.

Retenha evidência sem expiração automática (`retention_ttl_seconds: 0`). Run/transcript novos usam 0600; sessões privadas mantêm 0700/0600. Exporte run/transcript redigidos, witness, recibos de tentativa/continuação e prova opcional juntos, conservando inventário/digests; exclua sessões privadas/chaves de issuer. Digests raw precedem redação; depois vêm digests retidos, identidade canônica, witness e assinatura nativa. Retenção não apaga rejeições nem restaura cota. Registros legados continuam legíveis sem observações inventadas de segurança. Exemplos não ativam policy, backend sandbox ou fornecedor real.

### Retomar reviews delegados interrompidos

Declare os campos opcionais `limit`, `session` e `resume` no agente em `.pose/governance/policy/delegation.json`. Use padrões RE2; os padrões de sessão/reset exigem exatamente um grupo de captura. Declare exit codes ou padrões de saída para reconhecer limites. Num adaptador plain, os padrões leem stdout/stderr e `{output}`; num adaptador com stream de eventos estruturado, leem o que o próprio fornecedor diz (seus eventos de erro e de limite e as linhas fora do JSON do stream), nunca as mensagens do agente, a saída dos comandos que ele rodou nem `{output}`, que é a mensagem final dele e cita o texto de limite quando revisa o tratamento de limites. O reset capturado deve ser um instante RFC3339. O motor não infere vocabulário de fornecedor além de uma forma: sem reset capturado, um `try again at <hora>` do fornecedor numa linha de limite reconhecida é lido como hora local. Exemplo de campos em um agente já configurado:

```json
{
  "limit": {"exit_codes": [75], "output_patterns": ["LIMIT"], "reset_pattern": "reset: (\\S+)"},
  "session": {"pattern": "session: (\\S+)"},
  "resume": {"command": ["reviewer", "resume", "{session}", "--output", "{output}"], "max_resumes": 3, "max_wall_time": "60m"}
}
```

Passe `{session}` como argumento inteiro, nunca dentro de código shell. As capturas dos dois canais devem concordar. A referência de sessão fica em `.pose/review-private/` (diretório 0700/arquivos 0600, ignorado pelo Git); mantenha esse runtime privado. Registros públicos contêm o digest. O supervisor remove a referência do transcript e do draft antes de publicar; capturas ambíguas retêm os bytes sem redação. Perder esse material impede a recuperação, sem inventar outra sessão.

Retome a sessão na árvore de trabalho original. A migração de layout preserva os diretórios locais `review-private/` e `private-evidence/` na raiz de `.pose/` quando existem. Mantenha ambos os diretórios, as chaves e os locks de execução fora do Git e de exportações. Se o acesso for recusado, confira o proprietário, as permissões e a regra de exclusão local antes de tentar novamente. Preserve as sessões ativas ou retomáveis e o material de dono desconhecido.

Execute `pose delegate ls [--json]` para ver interrupções, se há draft parcial, reset e tempo restante. `pose doctor` avisa sobre endpoints interrompidos. Runs terminam completed, failed ou interrupted; registros stale legados continuam legíveis. Sem declarações, interrupções são unknown e não retomáveis. Um draft interrompido é evidência parcial, nunca rejeição ou review.

Execute `pose delegate resume <run>` (`--dry-run` mostra antes; repetir devolve a continuação registrada) para retomar com o mesmo agente, sessão capturada, digest do brief, commit selado e digest do checkout reconstruído. Todas as runs de uma tentativa recriam o checkout selado no mesmo caminho, sob o diretório temporário de quem despacha, para que a sessão retomada encontre o checkout em que trabalhava; retome de um shell com o mesmo `TMPDIR`. Se esse diretório ainda existir embora a última run tenha limpado (outro processo ocupa o caminho), o resume e o handoff recusam antes de reservar a run: sem nenhuma run da tentativa viva, remova o diretório e retome. Uma run cuja limpeza não terminou não é retomada. A continuação usa a tentativa original, sem consumir outra quota. O padrão permite três resumes e 60 minutos acumulados de wall-clock; altere com `resume.max_resumes`/`max_wall_time`. Mudanças de policy/inputs, predecessor perdido ou reescrito, predecessor terminal e orçamento esgotado impedem resume. Uma reserva imutável por predecessor permite apenas uma continuação; repetições retornam o resultado existente ou mostram a reserva pendente sem iniciar outro processo. Perder o host antes de publicar resultado permanece evidência incompleta explícita; não há recuperação automática sem um registro interrompido capturado.

Um run é interrompido por limite de uso quando os padrões `limit` do perfil casam com a saída ou o código de saída, ou quando o stream de eventos decodificado diz isso. No stream do Claude (`claude-stream-json`) o sinal é um `rate_limit_event` com status `rejected`, declare o perfil padrões ou não; uma falha do Claude sem ele continua falha, seja qual for a redação. Nos outros streams, um limite redigido num evento só conta quando o perfil não declara padrões `limit`. O reset registrado é o que o padrão de reset do perfil captura, senão o do próprio evento do vendor (`resetsAt`); um reset fora dos anos que o RFC 3339 escreve é descartado, e a interrupção fica sem ele.

Use `--wait-until-reset[=<duração>]` para esperar uma vez pelo reset registrado, mais até um segundo de jitter, e revalidar antes de retomar. O padrão e máximo são 24 horas; reset ausente ou além do limite impede a espera. Não há polling do fornecedor nem fallback automático. Para escolher outro agente após um limite pendente, rode-o explicitamente com `--agent <nome>`; ele cria outra tentativa com `limit-of:<run>` e mostra ambos os runs. Insights conta resumes separadamente de tentativas/reruns; taxas declaradas de aprovação usam somente drafts completed não superseded.

### Verificar proveniência assinada de runs delegados

Quando um scope está done, a aprovação que um run delegado sustentou é verificada como foi selada: a assinatura da prova por um issuer que ainda mantém seu pin, o registro do run, a transcrição e o bundle exatos a que ela se liga, e que nenhum run posterior a substituiu. Ela não é reverificada contra o repositório como ele está agora, então uma mudança posterior em um arquivo que a revisão selou (a matriz de validação, este manual) não a derruba; revogar o pin do issuer, alterar o registro ou reabrir o scope derruba. Um scope aberto mantém as verificações vivas.

Declare executor e baseline de implementação antes do dispatch. Um bundle que registra a identidade da implementação é comparado com essa identidade: `provenance.implementation` só é lido para bundles selados antes de os bundles a registrarem, e um dispatch avisa quando a policy ainda a declara para um bundle posterior. Uma atestação different-actor apoiada em run exige que a identidade selada nomeie um vendor conhecido e a execução da sessão que selou; sele a partir da sessão que implementou, ou com `--lead`, e leia os avisos do selo. `verify` e o closeout divulgam a origem da identidade e a independência que o run alcançou. Acrescente `provenance` na policy de delegação e um principal agente `executor` em cada agente. Uma policy schema 1 recebe os mesmos campos nos adapters, como abaixo. As identidades abaixo são exemplos sintéticos; registre a baseline real declarada, sem inferi-la pelo nome do revisor:

```json
{
  "schema_version": 1,
  "provenance": {
    "trust": "executor-attested",
    "implementation": {"principal": "agent:implementer", "execution": "implementation-run-1", "vendor": "vendor-a", "model": "model-a"}
  },
  "adapters": {
    "reviewer": {"executor": "agent:reviewer", "command": ["reviewer", "--output", "{output}"], "vendor": "vendor-b", "model": "model-b"}
  }
}
```

Reutilize o issuer nativo e seu pin de atestações. Configure `authority_project` e `authority_audience` protegidos na policy de review; a identidade declarada do projeto deve concordar. Mantenha chaves fora do projeto. O dispatch captura origem/worktree, bundle/commit/scope/kind, configuração/argv/executável, identidades, template/body/notas do brief, stdin planejado e bytes escritos no pipe, digests de saída/transcript brutos e retidos com redação, além de completude. Escrever no pipe não prova que o fornecedor consumiu o prompt. Sessões e chaves privadas ficam fora da prova pública.

Visualize `pose review run-sign <run-id> --issuer <nome> [--ttl <duração>]` e acrescente `--apply` para publicar uma prova imutável em `.pose/evidence/review-run-proofs/`. TTL é opcional (sem expiração quando ausente), positivo quando informado e limitado a 365 dias. Verifique com `pose review run-proof <run-id> <proof-id> [--json]`. A prova assina a declaração capturada do executor; não é recibo independente do fornecedor nem confirmação humana. Auditorias failed/interrupted mostram seu estado e `complete_review=false`. Decisão desconhecida ou ambígua também mantém a flag falsa. A flag verdadeira descreve entrega concluída com uma decisão de draft, não aprovação nem validação completa da conclusão tipada. Run completed com stdin incompleto ou saída truncada não estabelece review concluído. Runs legados sem proveniência capturada não são promovidos assinando a configuração atual. `pose review run-proof` e as buscas do emissor dos leitores de veredito fazem a pergunta que o fechamento faz: para uma run cujo escopo está done, a prova como foi dada (o registro se sustenta, o emissor mantém o pin; a deriva rotineira do repositório e a expiração da prova não são perguntadas, porque a expiração limita quando uma prova pode amparar uma nova atestação, não se uma atestação já dada a um escopo done se mantém); para um escopo aberto, como o repositório está agora.

Acrescente `--run <run-id> --run-proof <proof-id> --sign <issuer>` a uma solicitação completa de `pose review attest`. O issuer deriva do run os vínculos de principal/execução e assina a referência exata. Critérios, tools, evidências e preflight continuam obrigatórios. Draft negativo ou ambíguo não apoia aprovação; a atestação não pode anteceder o término do run ou sua prova assinada. Provas de adjudication/smoke vinculam seus kinds e não servem como atestações de review. Validar/aplicar automaticamente conclusões completas e tipadas pertence à capability, não à assinatura do run.

**Conclusões de reviews delegadas.** `pose review conclude <run> [--issuer <nome>] [--apply] [--json]` registra a conclusão de um run de review concluído: a mensagem final do run traz a conclusão tipada no bloco pose-draft — `criteria` (`id`, `disposition` passed|finding|not-applicable, `evidence` como `<classe>:<ref>`, `rationale` e, quando o plano pede mapeamentos estruturais, `mappings`) e `tools` (`id`, `component`, `disposition`, `evidence`, `rationale`), que o brief do template `review-brief/11` (o texto que uma versão de template renderiza é congelado por um digest de referência, então mudá-lo exige uma nova versão) pede e para o qual declara as regras que o motor confere antes de registrar (um critério de julgamento aprovado traz uma justificativa, sua evidência é uma ref que o bundle selou, um critério com finding nomeia um finding do draft, fatos estruturais são respondidos como `mappings`; um draft que quebra uma delas é recusado inteiro; uma rodada depois da primeira também nomeia os findings pelos quais responde com os identificadores que o brief lista, com a rodada, nunca um F1 solto) — e o motor assina a prova do run e a atestação com o issuer nativo, `--issuer` ou `conclusions.issuer` em `.pose/governance/policy/delegation.json` (a chave fica fora do projeto), e a registra pelo mesmo writer de domínio e preflight de `pose review attest --run --run-proof --sign`.

Um finding de follow-up com `action`, `owner` e `review_by` vira um risco aceito quando sua severidade é uma que a política de review selada aceita (low por padrão); qualquer outro finding fica aberto.

Uma conclusão que rejeita também é registrada e bloqueia o escopo até o bundle mudar.

Um run que não é uma review concluída, foi substituído, não capturou proveniência, tem limpeza ou registro incompletos, não traz draft válido para sua rodada, ou cujo bundle não governa mais, não registra atestação: seu registro de conclusão, no diretório `review-conclusions` de `.pose`, guarda os motivos.

Uma conclusão que pede mudanças ou rejeita é registrada mesmo com a cópia de trabalho já contendo edições do sujeito selado, porque é um fato sobre o bundle que ela revisou; uma aprovação recusada só porque a cópia de trabalho não contém mais o sujeito do bundle é relatada sem registro, e o mesmo run conclui quando a cópia volta a coincidir.

Um run conclui uma vez: um lock que o sistema libera quando o processo termina é mantido da primeira leitura à última escrita, concluí-lo de novo devolve seu registro, e uma reserva deixada por uma conclusão interrompida só é completada pela atestação que ela registrou se essa atestação verificar como a conclusão do run; caso contrário o run é concluído no lugar dela.

Quem quer que a assine, uma atestação de um run com brief `review-brief/3` a `/11` declara a conclusão daquele run: critérios, ferramentas ou findings que o draft não declarou são recusados.

Com `delegated_review: true` na policy de review e `conclusions.issuer` definido, `pose delegate review` registra a conclusão no momento em que o run termina; caso contrário nada é automático.

Um run de adjudicação ou de smoke conclui do mesmo jeito, sob os mesmos checks, lock e recusas, e nunca como aprovação.

O brief do template `adjudication-brief/2` lista as questões que a spec do escopo registra — cada decisão `D<n>` e requisito `R<n>` — e o bloco pose-draft responde cada uma em `questions` (`id`, `verdict` holds|does-not-hold|cannot-determine, `evidence`, `rationale`); o veredito é registrado como registro de adjudicação da spec no diretório `adjudications` de `.pose`, e o `lint-spec` reprova, e o `close` recusa, uma questão que a adjudicação do bundle atual diz não se sustentar e avisa sobre uma que ela não pôde determinar ou sobre um registro que não verifica.

O brief do template `smoke-brief/2` pede `surfaces` (`ref`, `outcome` observed|not-observed|not-reachable, `commands`, `observed`), uma por delivery target; as observações são registradas como resultados de validação da classe de evidência `smoke`, um check obrigatório por alvo que passa quando foi observado e é evidência só daquele alvo daquela spec, com head, data e proveniência tirados do run e do índice atual, no diretório `results/smoke` de `.pose`, que o `surface-check` lê ao lado do results path, de modo que um delivery profile pode exigir `smoke`.

Um veredito que não responde exatamente o que seu brief pediu não registra nada; todo registro é verificado na leitura — a prova do run verifica e ele é o que o draft do run conclui — e um que não verifica não produz nada.

Runs com brief `adjudication-brief/1` e `smoke-brief/1` continuam verificando com o próprio template.

**Prontidão da review antes da selagem.** Uma nova selagem de escopo de spec recusa o que `pose close` e a preflight da conclusão só recusariam depois de uma rodada completa de review: uma mudança em raiz de entrega sem declaração de entrega (`undeclared-delivery`) ou em caminho governado que os artefatos não declaram (`undeclared`), lidas do mesmo índice que `pose close` lê, e, quando um critério obrigatório pede mapeamentos estruturais, uma decisão ou premissa que não alcança requisito nem restrição (dê a ela uma linha `- Basis:`).

Um bundle já selado é devolvido como estava. `pose review draft-check [<bundle-id|run-id>] --draft <arquivo|-> [--json]` relata todo motivo pelo qual a conclusão recusaria um rascunho (bloco ilegível, rodada não contabilizada, critério, mapeamento, achado, evidência ou ferramenta que a preflight da atestação recusa) e não grava nada; dentro de uma review delegada o run fornece o bundle e a rodada por `POSE_REVIEW_DRAFT_CONTEXT` e nomeia o próprio motor em `POSE_REVIEW_CLI`, e `-` lê o rascunho da entrada padrão, então funciona num sandbox somente leitura.

O brief do template `review-brief/8` pede ao revisor que o rode antes de terminar; o `review-brief/9` também manda rodar cada comando `pose` do plano como `"$POSE_REVIEW_CLI"`, porque o `pose` que o shell do revisor resolve pode ser um motor mais antigo. `pose delegate` nomeia um arquivo de nota grande demais com seu tamanho e o limite, e um run concluído que nada concluiu automaticamente imprime o comando `pose review conclude <run>` que o registra.

**Limites aceitos.** Uma spec pode declarar os limites residuais das suas garantias em `### Accepted limits`, um `- L<N>: <suposição>.

Accepted because <motivo>.` por limite, cujas linhas de continuação ficam indentadas sob ele; a seção contém apenas limites, e qualquer outra linha nela é reportada e deixa sem selo o limite a que pertence; a spec é lida como CommonMark (goldmark), de modo que o que um comentário, um bloco de código ou um trecho de código esconde nunca é um limite; um marcador de comentário HTML ou HTML cru dentro da seção, ou no título dela, recusa a seção inteira, um título que não é um título `#` sem indentação não a encerra, um comentário que o HTML cru deixa aberto esconde o Markdown depois dele e recusa todos os limites, e o mesmo vale para um título da seção aninhado em outro bloco (uma abertura dentro de um parágrafo sem fechamento é texto; comentários fora da seção não são lidos); `lint-spec --ready-check` recusa um limite que não diz por que é aceito e, quando um ADR cita a spec, um que o ADR não nomeia.

O plano de review e o bundle selam os limites (`accepted_limits`, parte do digest do plano; num escopo com várias specs cada id é qualificado como `<spec>#L<N>`), e o brief do template `review-brief/11` os lista: um achado que cai dentro de um deles é um follow-up com `limit` igual ao seu id, registrado na atestação com a disposição `within-limit`, que não bloqueia uma aprovação seja qual for a severidade e é contado à parte nos resultados de governança; um limite que o bundle não selou, ou um achado `within-limit` sem motivo, é recusado.

Um revisor que ache um limite injustificado relata um achado que o contesta, que bloqueia como qualquer achado.

Uma review converge classificando o que foi declarado fora do escopo, não por um teto de rodadas.

O brief, do template `review-brief/15` em diante, diz que uma ferramenta `validate` é respondida pela evidência selada do seu componente e não é executada na review, cujo sandbox não roda a matriz, e que uma review que não consegue rodar a matriz não tem nisso um achado.

Do `review-brief/18` em diante, diz também que `check:validate` só passa quando existe um resultado aprovado e selado do componente da ferramenta, que uma recusa do `draft-check` à disposição ou à citação da ferramenta se corrige refazendo-a, e que cada razão do `draft-check` nomeia a regra que a recusa.

**Runs que deixam trabalho para trás.** No Linux o envio roda o adaptador sob um shim de run de review, o mesmo executável reentrado, que é o subreaper da subárvore do run: depois que o adaptador termina, num timeout e quando o envio termina, ele encerra e recolhe todo processo que restou nessa subárvore, mesmo um que abriu sessão própria e limpou o ambiente, e relata os pids encerrados por um pipe que o revisor não herda; o envio os lista em `safety.limitations` do run antes do inventário de limpeza.

No Linux sem o shim, um processo fora do grupo pode copiar o caminho do checkout selado. A coincidência no ambiente impede a limpeza e não autoriza enviar um sinal. Nos demais Unix, o envio espera até um segundo pelo desaparecimento do grupo. No Windows, o envio encerra o job object após o run ou no timeout. Fechar o último handle também encerra seus processos. O registro lista os PIDs observados logo antes de encerrar o grupo ou o job. Processos podem entrar ou sair entre a observação e o encerramento.

O brief do template `review-brief/10` pede ao revisor que deixe seus comandos terminarem.

O envio marca a tentativa como ativa antes de publicar a reserva, então um envio que termina antes de registrar o run sempre deixa uma tentativa parada, que `pose delegate ls` lista com a causa, e `pose delegate cancel <tentativa>` a libera quando o dono está comprovadamente encerrado, registrando um run com falha e o seu recibo; uma liberação roda por vez, sob um lock que o sistema libera junto com quem o detém, e uma liberação conclui com qualquer run que a tentativa já registrou em vez de gravar outro.

Uma reserva que um motor anterior deixou sem marcador não registra dono: `pose delegate ls` a lista depois de dez minutos, e `pose delegate cancel <tentativa> --confirm-abandoned` a libera com a confirmação do operador de que nenhum envio dela está rodando.

**Requests de review delegada.** `pose review request <escopo|bundle> --kind delegated-review [--purpose review|adjudicate|smoke] [--agents <nome,...>] [--note-file <caminho>] [--apply]` abre uma action request de kind `delegated-review` que vincula o projeto, o worktree, o escopo, o bundle selado, o brief, as notas, as policies, os agentes aceitos e o destino da conclusão (uma atestação, um registro de adjudicação ou evidência de smoke).

Nenhum ator a responde: `pose action fulfil <act-id> --run <run-id> --runner agent:<id> --idempotency-key <chave> --expected-revision <n> [--channel cli|ci|conductor] [--envelope <arquivo>] [--apply]`, ou a tool MCP `pose_action_fulfil`, submete um run concluído, e o motor registra o fulfillment só quando o run é do brief e do bundle do request, de um agente aceito, concluído com sua contenção, sua prova assinada verifica, seu ledger de tentativas está íntegro e o motor registrou sua conclusão no destino do request; o fulfillment é verificado de novo a cada leitura. `pose delegate review <escopo> --request <act-id>` roda o brief do request localmente e submete o run depois de concluído.

Um run que rejeita cumpre o request sem aprovar nada; um bundle superado ou uma policy alterada o invalida, mesmo já cumprido, e ele é pedido de novo com `--supersedes <act-id>`, que o aposenta sob as regras de autoridade de supersession (`--authority <json>`, `--role <papel>`, `--requested-at` do preview) ou, quando o plano passa a reservar a review a uma pessoa, faz da escalação para a pessoa o seu sucessor; um retry com a mesma chave e o mesmo run não faz nada.

Uma pessoa é chamada por exceção, como decision request ao papel maintainer: um plano que reserva a review a uma pessoa, um orçamento de tentativas esgotado, revisores em conflito e uma `business_decision` que um revisor levantou no draft.

A prova de um run verifica em qualquer checkout do projeto: o worktree onde rodou fica registrado, não é exigido de quem lê, então um job de CI ou o Conductor cumpre o request com o mesmo envelope.

Ative a barreira de verificação com `delegated_review: true` na policy de review somente ao preparar adoção. Essa barreira viva exige prova de run para review de agente different-actor e recusa prefixo isolado; ela não adiciona nem habilita a capability futura no catálogo. Instâncias não adotantes mantêm o comportamento declared. Com confiança executor-attested explícita, vendor OU modelo normalizado diferente satisfaz different-actor (vendor distinto preferido); baseline desconhecida e mesmo vendor/modelo recusam. Run de máquina nunca satisfaz mandatory-human. Adoção no catálogo, cutoffs/rollback e aplicação automática de conclusões continuam no escopo separado da capability.

Leia a mesma assurance atual por verify, review-check, MCP e `pose state --attention`: `machine-attested` identifica a declaração assinada, sua fonte, run/proof e comparação de vendor/modelo. Pins atuais, projeto/audience/tempo, inputs selados, artefatos retidos e receipts originais/de continuação são revalidados. Revogação, receipt ausente, dados reescritos ou inputs stale retiram a assurance de máquina. A exceção é a aprovação carregada sobre mudanças de outros escopos: quando só commits com trailer de outra spec mudaram os caminhos da spec, `review verify` carrega a aprovação e a prova do run que aprovou continua valendo (spec `pose-review-approval-carries-over-other-scopes-changes`). Assinar não restaura quota nem apaga runs negativos anteriores. O worktree de origem fica registrado com o run, não é exigido de quem lê: uma prova verifica em qualquer checkout do projeto, então um run feito por um job de CI ou pelo Conductor é verificado como um local; não há alegação de contenção universal.

### Decisões de triagem

A prévia de `pose followups --triage f05.json --json` fornece o digest
para a proposta. Consulte o [contrato de aceitação e sucessão](https://github.com/oseiaspereira88/pose/blob/b080b4a4594a4510bc05b0f73fba2ed52917e12b/.pose/project/adr/2026-12-27-residual-triage-preview.md).
Use `pose action triage ID ACTOR KEY --json` com os identificadores da
resposta verificada. Só `--apply` grava a decisão. No MCP, use
`pose_action_resolve` com `operation=triage`. Em caso de dúvida após uma
falha de disco, repita a consulta pelo mesmo ID. A validade temporal da
última decisão acompanha o histórico. Reavalie ao vencer ou quando mudar
a condição. Obrigações de entrega e a fonte continuam visíveis.

### Tempo de resposta e condição pendente

Use `pose stats governance --waits --json` ou `pose_governance_stats` com
`waits=true`. Em v2, consulte `conditions` para idade até a observação,
primeira resposta e intervalos pendentes em segundos UTC. O agregado
`age_seconds` preserva a janela legada até resposta, retirada ou observação.
Uma recusa pode encerrar a espera pela resposta e manter a condição pendente.
A ausência de data de reabertura deixa a duração exata nula e preserva limites.
O total de execução soma uniões por spec inteira. Evite somar escopos aninhados.
O inventário atual em `work` separa ocorrências, cobertura, intenções e
pares únicos de requisito ativo e parcela declarados incompletos. Confira
as perdas e exclusões antes de interpretar zeros. Nenhum volume comprova
produtividade, adoção ou eficácia.

## Escolher a próxima ação

Reutilize o escopo existente e os gates adotados. Para mudança trivial
autorizada, execute a verificação local aplicável. Reproduza a regressão
e acrescente um teste localizado. Para mudança de contrato, documente
compatibilidade e consumidores na spec pertinente. Só encaminhe uma
decisão material quando faltar autoridade. Apresente opções e consequências.
A resposta por si só não altera a política.

Use `pose state --attention --actor <role>` para busca literal ou
`pose state --attention --holder <principal>` para papéis configurados.
Confira cobertura, alvo e fase. Agrupe pedidos relacionados para leitura,
preservando IDs e resultados. Na retomada revalide digest, revisão,
objeto, ator, efeitos e política atual. Reutilize autorização suficiente.
Trate a recusa antes de propor substituição material. Exija evidência da
operação externa. Use `pose action fulfil` somente com execução independente
elegível e conclusão registrada. Relate a falta de capacidade ou o fechamento
manual legado como limite. Preserve os gates e não presuma aprovação.

### Prévia do corte

Use `pose release plan --version vX.Y.Z --json` ou `pose_release_status` com
`version` e `plan=true`. Confira cobertura e bloqueios. Passe `plan_digest`
a `pose release prepare --version vX.Y.Z --expect-plan DIGEST`. A aplicação
reavalia as fontes. Um alvo de entrega exige grafo publicado atual e evidência
do perfil. A referência manual no roadmap localiza o documento. Para o corte,
a aprovação verificada precisa vincular esse caminho ao assunto, o roadmap à
origem e `roadmap:slug#C1` ao contexto.

### Evidência de publicação

Consulte `pose release status --json` para distinguir atualidade da candidata,
histórico da tag e garantia dos eventos. Relatórios legados declaram identidade.
Um corte futuro pode adotar `evidence_contract` 2 com chaves SSH distintas para
publicação e verificação e provedor de verificação. A assinatura cobre o
CanonicalJSON da evidência sem a assinatura, sob `pose-release-published` ou
`pose-release-verified`. A verificação identifica o run e o digest da publicação.
Os mapas opcionais methods e platforms descrevem cobertura por ativo. Verificação
parcial mantém o estado published. Ao substituir uma publicação, use supersedes.
As provas não se transferem e os artefatos do provedor permanecem intactos.

### Recuperação de gravações interrompidas

Consulte `pose release status --json`. Antes de mover arquivos, o motor registra
uma intenção por versão no diretório de releases. O progresso deriva dos bytes
pendentes e arquivados, das notas, do manifesto e do recibo final. Repita o
comando com as mesmas opções. Em conflito, preserve as duas cópias e reconcilie
edições externas. Uma falha de movimentação não autoriza apagar o arquivo
recursivamente. O manifesto histórico sozinho não autoriza completar o snapshot.

Os dois comandos locais aceitam `--json` para efeitos confirmados, gravações
incertas e próxima ação. Record usa versão, estado e digest da evidência como
identidade. A entrada do diário serve de recibo. A publicação por CAS preserva o
prefixo e recusa uma cauda incompleta indicando os bytes afetados. Preserve o
diário bruto. A proteção cobre escritores locais cooperativos. Git e editores
externos podem concorrer. Testes de interrupção de processo não demonstram
resistência à falta de energia. O MCP expõe apenas status e prévia.

### Seleção da release

Sem `--scope`, a prévia cobre a fila inteira. Para um subconjunto, use
`pose release plan --version v1.5.0 --scope spec:alpha,beta --json`.
`milestone:program/first` ou `roadmap:program` exigem o relatório de aceitação
correspondente. O MCP aceita o mesmo escopo no plano. Cada membro local
selecionado exige fragmento pendente. Examine outside_cut, residuals, conditions,
sources e blockers. Repita o escopo e `--expect-plan` ao preparar. Uma mudança
na fila invalida a prévia. Os fragmentos excluídos continuam pendentes.
Uma spec já atribuída desde o corte da política bloqueia mesmo com
`--allow-moved-claims`. Reconcilie titularidade ilegível antes de congelar.

Um corte explícito inclui a seleção schema 1 no manifesto e no digest de entrada.
Atualize os leitores antes da adoção. Manifestos antigos e digests da fila toda
permanecem iguais. O corte só responde pelos resultados selecionados.
A aprovação verificada de mantenedor ou revisor precisa vincular o assunto
atual não vazio. Para compromisso residual com outra release declarada, use
a spec de origem como assunto e `spec:alpha#defer/v1.5.0/spec:alpha#item`
como contexto do item `spec:alpha#item`. Sucessor inadequado ou restrição
independente da release ainda bloqueiam.
