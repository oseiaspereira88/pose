---
name: pose-spec-closeout
description: Use ao concluir uma spec POSE — marcar status done com data de conclusão e dar disposição a cada follow-up (reaproveitado, coberto por outra spec, duplicado, descartado) para que o backlog não apodreça. Trigger keywords - closeout, fechar spec, concluir spec, marcar done, follow-up, triagem, aproveitamento, spec lifecycle, completed_at.
when_to_use: A implementação de uma feature/bugfix/refactor terminou e a spec precisa ser fechada formalmente. Use DEPOIS da validação determinística, como passo final de feature.md/bugfix.md/refactor.md, antes de considerar a tarefa entregue.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write
---

# Skill: pose-spec-closeout

Fluxo POSE para fechar o ciclo de vida de uma spec e triar seus follow-ups.
Resolve dois problemas: (1) specs ficavam "em aberto" após a conclusão, sem
estado nem data; (2) follow-ups viravam texto morto, re-analisados ou
duplicados entre specs.

## Required reading (na ordem)

1. A própria spec — `.pose/project/specs/YYYY-MM-DD-<slug>.md` por padrão, ou `YYYY-MM-DD-<slug>/spec.md` e `<slug>/spec.md` nos layouts em pasta (frontmatter + Final Report).
2. [`.pose/governance/templates/spec.md`](../../../.pose/governance/templates/spec.md) — frontmatter de ciclo de vida + disposições de follow-up.
3. [AGENTS.md](../../../AGENTS.md) — obrigatoriedade de spec/checks.

## Ciclo de vida da spec

`status` no frontmatter: `draft` → `in-progress` → `done`. Estados terminais
alternativos: `blocked`, `superseded` (use `supersedes: <slug>` na sucessora),
`abandoned`. `created_at` é carimbado por `pose new-spec`; `completed_at` é
preenchido aqui, na transição para `done`.

## Disposições de follow-up

Toda spec `done` exige disposição explícita em cada follow-up (o gate de
`pose lint-spec` bloqueia o contrário). Mapeie cada um para:

| Disposição | Quando usar |
|---|---|
| `[open]` | ainda relevante, sem spec dedicada — vira backlog vivo (exige o grupo de ownership) |
| `[spawned: <slug>]` | originou/alimentou uma nova spec |
| `[covered: <slug>]` | já contemplado por outra spec existente |
| `[duplicate: <slug>]` | mesmo ponto já triado em outra spec |
| `[done]` | resolvido direto, sem spec separada |
| `[wont-do: <motivo>]` | descartado conscientemente (registre o porquê) |

`[open]` é uma disposição legítima: significa "triado e mantido em aberto", não
"esquecido". `pose followups --open` agrega esses para o próximo planejamento.

Os achados não bloqueantes de uma revisão só chegam a esta lista depois do
julgamento do implementador: o que bloqueia é decisão da revisão, pela sua
policy, e um achado que não bloqueia não é adiado por ser baixo nem por não
citar requisito. Corrija agora cada um que
claramente vale a pena (correto, pequeno, dentro do escopo) e registre como
`[open]` só o resto, com o motivo da espera.

Todo follow-up é um bullet num formato só — o único que o POSE lê:

```markdown
- [open] <o que falta e por quê> (owner:@alias crit:low|medium|high review:YYYY-MM-DD)
```

O grupo de ownership é obrigatório em itens `[open]` e precisa ser a última coisa
do bullet, entre parênteses; o bullet pode quebrar em linhas indentadas.
Ownership escrito de qualquer outro jeito — depois de um travessão, no meio da
frase, sem parênteses — é ignorado: o item fica sem dono, sem criticidade e sem
data de revisão, e nunca vence. `pose lint-spec` avisa quando encontra isso.

## Triagem em duas camadas (determinística → semântica → confirmação)

O reaproveitamento de follow-up é uma **decisão, não um default**. Um follow-up
foi escrito num momento; carregá-lo adiante automaticamente baka uma premissa
possivelmente obsoleta e a propaga (drift em cascata). Por isso:

1. **Camada determinística (CLI):** `pose followups --all` agrega o backlog e
   propõe **candidatos a near-duplicate** por similaridade léxica. São pistas
   mecânicas, não veredito.
2. **Camada semântica (você, agente):** a similaridade léxica não pega tudo
   (paráfrases com tokens diferentes escapam). Leia o backlog `--open` cruzado e
   julgue equivalência de intenção — "este follow-up já é a mesma coisa que o da
   spec X?", "a spec Y já entrega isto?".
3. **Confirmação humana (obrigatória nas transições consequentes):** antes de
   gravar `[spawned: <slug>]`, `[covered: <slug>]` ou `[duplicate: <slug>]`,
   revalide o aceite existente. Se faltar, apresente a proposta e o motivo
   e só grave após o aceite. Essas três transições ou criam trabalho novo ou
   descartam silenciosamente um follow-up; um veredito errado se propaga.
   `[open]`, `[done]` e `[wont-do: <motivo>]` seguem direto (baixo risco).
   Nunca copie o texto do follow-up verbatim para o `Intent` de uma spec nova —
   revalide a intenção atual com o usuário.

O gate `lint-spec` reforça isso de forma determinística: o alvo de
`spawned`/`covered`/`duplicate` precisa ser uma spec existente (e não a própria).
Logo, ao marcar `[covered: X]`/`[duplicate: X]`, a spec `X` já deve existir; ao
marcar `[spawned: X]`, crie a spec `X` antes (ou junto) de fechar a de origem.

## Plano recuperável (preferido)

Para uma spec, `pose close spec:<slug> --plan` mostra o closeout ordenado —
contexto, evidência, índice, selagem, attestation mecânica, julgamento,
verificação, transição — calculado a partir do repositório. `pose close
spec:<slug> --apply --reviewer agent:<id>` executa cada passo mecânico nessa
ordem (regenera o `results_path` antes de selar) e para com saída 3 quando um
critério de julgamento precisa de um revisor: responda com `pose review
attest`, depois `pose close spec:<slug> --resume --reviewer agent:<id>`. Uma
execução interrompida é retomada do mesmo jeito; passos concluídos não se
repetem. O plano nunca responde um julgamento, nunca publica e nunca edita
policy. Depois, faça um único commit de closeout com spec, índice, resultados,
bundle e attestation. Os passos abaixo são o mesmo fluxo à mão, para
diagnóstico.

## Steps

Consulte `operating-practices.json` nas regras da instância. Aplique `batch-triage` e `batch-order` antes de fechar membros elegíveis. Consulte `batch-finish` na integração e `closed-followup` no trabalho posterior.

Antes de revisar ou fechar tarefa entre projetos, rode `pose context --task <xref> --json` e use o `context_revision` atual. Resolva redirects até a autoridade canônica; pare diante de ambiguidade, metadado não suportado, vínculo obsoleto ou `transfer-in-progress`. Escritas de review e close em outro projeto exigem vínculo explícito em `POSE_PROJECT_ROOTS` e `--expect-context <context_revision>`.

1. Confirmar que a validação determinística já passou (não feche spec com check pendente):
   ```bash
   pose validate --strict --module <path-afetado>
   ```
2. Verificar que todos os commits com as alterações da spec carregam o trailer `POSE-Spec: <slug>` na mensagem do commit. Sem esse trailer, o `pose close` e o `pose artifact-check` não conseguem atribuir os arquivos da seção `### Artifacts` à spec.
3. Regenerar a evidência que o bundle vai selar, **antes** de selar, no caminho
   que `.pose/governance/policy/delivery.json` declara em `results_path`:
   ```bash
   pose validate --tolerant --json-out <results_path>
   pose index
   ```
   O motor lê **esse único arquivo** e mais nada em `.pose/delivery/results/`. Pular não
   falha: o bundle sela silenciosamente a evidência da execução anterior, e a
   atestação passa a citar checks que o bundle não contém. Num repositório
   adotante, todo bundle selado carregava os mesmos dois resultados de um
   componente sem relação, qualquer que fosse a spec — porque o caminho nomeava
   um arquivo que nada regenerava.

   A ordem importa. Gerar, indexar, selar, atestar e commitar **por último**: o
   commit que guarda um resultado move o head e invalida a proveniência dele
   para um escopo ainda aberto.
4. Rodar uma passagem de review separada e registrá-la — a review é uma
   tentativa imutável, não uma edição do frontmatter (quando review bundles estiverem habilitados, preparar e selar com `pose review bundle <referência-da-spec> --seal [--expect-context <digest>]`, coletar a metade mecânica com `pose review auto-attest <bundle-id> --reviewer agent:<id>` sem `--apply` e responder cada pendência com `pose review attest <referência-da-spec> ... --apply [--expect-context <digest>]`; caso contrário, usar `pose review record <referência-da-spec> ... --apply [--expect-context <digest>]`):
   Para uma escrita externa, passe o `xref:` qualificado como escopo de
   `pose review attest` ou `pose review record`, junto com o digest atual;
   um ID de bundle sozinho não seleciona a autoridade.
   ```bash
   pose review record spec:<slug> --reviewer <execução> --decision <decision> \
     --evidence report:<relatório>.md --evidence requirement-trace:spec --apply
   ```
   Sem `--apply` o comando é dry-run. A independência exigida é
   `same-actor-separate-execution`: a mesma pessoa/agente pode revisar, desde
   que numa execução distinta da implementação.
5. Exigir o gate de review antes de qualquer transição:
   ```bash
   pose review-check <referência-da-spec>   # review.fresh + review.approved precisam ser true (ou pose review verify <referência-da-spec>)
   ```
   Tentativas obsoletas (a spec mudou depois da review) ou rejeitadas precisam
   ser remediadas e supersedidas por uma nova tentativa — nunca editadas.
6. Triagem dos follow-ups (ver "Triagem em duas camadas" acima):
   ```bash
   pose followups --all                 # backlog + candidatos a near-duplicate
   pose followups --all --similarity 45  # afrouxa o limiar para ver mais candidatos
   ```
   Para cada follow-up da spec: julgue semanticamente, proponha a disposição e
   verifique a autorização do usuário antes de gravar `spawned`/`covered`/`duplicate`.
7. Aplicar a transição de ciclo de vida pelo gate, não à mão:
   ```bash
   pose close <referência-da-spec> [--expect-context <digest>]   # xref externo exige token fresco e binding explícito
   ```
   Relate o fechamento manual legado como limite e preserve o mesmo gate.
   Se ele imprimir `close.next`, siga: um marco é fechado quando é atingido, não no fim do roadmap. Sele e ateste `milestone:<roadmap>/<id>` e rode `pose close milestone:<roadmap>/<id>`; o fechamento do último marco indica `pose close roadmap:<roadmap>`. `pose state --attention` lista o que foi atingido e segue aberto como `milestone-reached`.
   Isso vale para marco de vários membros. Um marco de um membro não tem revisão própria: ele vale quando a spec está fechada e aprovada, salvo se uma revisão gravada no marco o recusou ou se suas arestas não se sustentam, e a revisão da spec responde pelo gate de saída. Um roadmap pode declarar `unreviewed_milestones: <motivo>` no frontmatter para marcos antigos com todos os membros terminais; a revisão do roadmap sela e lê o motivo.
8. Produzir o **changelog fragment** (pose-release-changelog) — o registro
   user-facing da entrega, consolidado por release no corte:
   ```bash
   cp .pose/governance/templates/changelog-fragment.md .pose/project/changelogs/unreleased/<slug>.md
   # preencha category/breaking e o resumo (derive do Intent, não da implementação)
   ```
   Trabalho interno sem efeito user-facing: marque `changelog: none` no
   frontmatter da spec em vez de criar fragment. O `pose check` avisa specs
   done sem fragment (pós-adoção).
9. Gate de saída — bloqueia "done com follow-up sem disposição" e "done sem completed_at":
   ```bash
   pose lint-spec <slug> --strict
   ```
10. Se algum follow-up `[spawned: <slug>]` exigir nova spec, criá-la e referenciar a origem:
   ```bash
   pose new-spec <nova-slug>     # mencione a spec de origem na seção Intent
   ```
11. Atualizar métricas dinâmicas da plataforma após o fechamento da spec:
    ```bash
    pose assess discover --if-stale --update-state
    ```
12. Verificação final: inspecionar o backlog restante:
    ```bash
    pose followups --open --json  # quantos [open] sobraram nesta e nas demais
    ```
13. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Output requirements

- Tentativa de review registrada e `pose review-check spec:<slug>` reportando `fresh` e `approved`.
- Frontmatter da spec com `status: done` e `completed_at` preenchido, aplicado por `pose close` sempre que o fluxo permitir.
- Todo follow-up de `Final Report > Follow-ups` com disposição válida.
- `spawned`/`covered`/`duplicate` gravados **somente após confirmação** do usuário.
- Changelog fragment em `.pose/project/changelogs/unreleased/<slug>.md` (ou `changelog: none` no frontmatter da spec).
- `pose lint-spec <slug> --strict` em SUCESSO.
- Specs sucessoras criadas para os follow-ups `[spawned: …]`, quando houver, com intenção revalidada (não cópia verbatim do follow-up).

## Anti-padrões

- Marcar `done` sem rodar a validação determinística.
- Editar `status: done` à mão pulando `pose review record`/`pose close`: o `pose check --strict` reprova com `review closeout: record or remediate a fresh review` e a causa não fica óbvia no erro.
- Reaproveitar follow-up automaticamente (`spawned`/`covered`/`duplicate`) sem confirmar com o usuário — propaga premissa obsoleta em cascata.
- Tratar os candidatos do `pose followups` como veredito — eles são pistas léxicas; a equivalência de intenção é julgamento seu + confirmação humana.
- Deixar follow-up sem tag (o gate bloqueia, mas a tentação é remover o follow-up — registre-o como `[wont-do: …]` em vez de apagar o histórico).
- Usar `[open]` como lixeira: se não há intenção real de retomar, é `[wont-do: <motivo>]`.
- Escrever ownership em qualquer lugar que não o grupo final `(owner:… crit:… review:…)`.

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
