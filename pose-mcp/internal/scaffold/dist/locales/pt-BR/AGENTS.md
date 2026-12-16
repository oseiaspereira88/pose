# AGENTS.md — {{PROJECT_NAME}}

Este repositório usa o **POSE** (Project Operating Standard for Engineering) para orientar
trabalho de agentes. Este arquivo é o contrato curto. Para o manual operacional (estrutura,
CLI, fluxos por tipo de tarefa, política de CI), consulte [`POSE.md`](POSE.md).

## Contexto do projeto

<!-- pose:instance-owned -->

<!-- Descreva aqui, em 3-6 linhas, o que este repositório é: componentes,
     arquitetura de alto nível e onde vivem as referências canônicas do
     projeto (visão, backlog, decisões). Aponte AGENTS.md específicos de
     subprojetos quando existirem. O `pose install` extrai isto de um
     README.md/CLAUDE.md existente na primeira instalação, quando houver;
     o `pose update` nunca toca nesta seção depois — edite-a diretamente. -->

{{PROJECT_NAME}}: descreva o propósito do repositório e seus componentes principais.

## Precedência de instruções

Em conflito: (1) instrução direta da tarefa atual; (2) `AGENTS.md` mais específico (mais
profundo no diretório afetado); (3) `AGENTS.md` mais abrangente (raiz). Leia apenas os
`AGENTS.md` necessários para os caminhos envolvidos.

## Obrigatoriedade (spec / ADR / checks)

- **Spec**: obrigatória para mudança que acrescenta ou altera um requisito — uma
  feature ou escopo novo, ou uma mudança de comportamento observável. Um ajuste ou
  correção pequena não justifica, por si só, uma spec nova:
  - relacionado a uma spec em andamento: commit com o trailer `POSE-Spec:` dela e
    registro no execution log dela;
  - relacionado a uma spec fechada: sem spec nova e sem o trailer da spec fechada
    (o change set dela está selado); cite a spec no corpo do commit;
  - sem relação com spec: commit simples, com os checks abaixo.

  Qualquer que seja o tamanho, a mudança exige spec quando altera um contrato
  público (comando, flag, schema, formato de registro ou API), carrega uma decisão
  arquitetural ou impacto de segurança, ou contradiz um requisito de uma spec fechada.
- **ADR**: obrigatória em decisão arquitetural ou alteração de contrato estrutural.
- **Checks**: obrigatórios quando existir comando aplicável no módulo alterado (`test`,
  `lint`, `typecheck`, `build`, checks de segurança/contrato).
- **Trailer de commit (`POSE-Spec:`)**: obrigatório em cada commit que implemente,
  altere ou teste artefatos declarados em uma spec ainda não fechada
  (`POSE-Spec: <slug>`); o trailer de uma spec fechada nunca entra num commit posterior.
  Sem esse trailer, o `pose artifact-check` e o `pose close` não conseguem atribuir
  os change sets do Git à seção `### Artifacts` da spec.

  O POSE encontra essa linha varrendo a mensagem do commit pelo prefixo
  `POSE-Spec:` (`allCommitsWithSpecTrailers`). Ele **não** usa o parser de
  trailers do Git, e nada na distribuição chama `%(trailers` ou
  `interpret-trailers`. Uma linha `POSE-Spec:` separada do resto do bloco por
  uma linha em branco é, portanto, invisível para `git log
  --format=%(trailers:...)` e para revisores que medem com ele — um deles
  reportou "sem trailer `POSE-Spec:`" em três commits seguidos que o continham —
  enquanto o POSE atribui corretamente. Mantenha o bloco contíguo por causa de
  ferramenta git-native e legibilidade; não conclua que a atribuição quebrou a
  partir de uma leitura feita com o parser do Git. Confirme com
  `pose artifact-check --spec <slug>` e compare `claims` com `observed`.

  Quando a atribuição está de fato errada, a causa costuma ser o slug, não o
  formato: um change set resolve como um **intervalo** de commits, então todos
  carregando o mesmo slug fazem ele abranger o branch inteiro — comportamento
  correto para aquela entrada.

## Paths ativos no fluxo

- Manual operacional POSE: [`POSE.md`](POSE.md)
- Workflows por tipo de tarefa: [`.pose/governance/workflows/`](.pose/governance/workflows/)
- Rules por domínio (cumulativas): [`.pose/governance/rules/`](.pose/governance/rules/)
- Specs por feature/escopo: [`.pose/project/specs/`](.pose/project/specs/)
- Roadmaps governados: [`.pose/project/roadmaps/`](.pose/project/roadmaps/)
- ADRs de implementação: [`.pose/project/adr/`](.pose/project/adr/)
- Skills por tarefa recorrente: [`.agents/skills/`](.agents/skills/)
- Entry point nativo de automação: binário Go `pose` (`pose help`).

## Momento de Execução das Tools de Assessment POSE

Agentes de IA devem utilizar as ferramentas de assessment em momentos específicos do fluxo:

1. **Início de Task / Spec (`pose-feature`)**:
   - Executar `pose assess discover --if-stale [--component <dir>]` / `pose_component_discover` antes de modificar código: o assessment de um componente é reaproveitado enquanto o conteúdo commitado, o motor e a matriz de validação não mudam, e é refeito caso contrário.
2. **Alteração de Contrato Inter-Módulo / PR Review (`pose-review`)**:
   - Executar `pose assess integrate` / `pose_integration_check` quando tocar em Protobuf, Kafka, APIs REST ou ferramentas MCP.
   - Executar `pose assess tech-debt` / `pose_tech_debt_check` durante code review para garantir que marcadores (`TODO`, `FIXME`, `stub`, `panic`) foram cobertos por follow-ups ou specs.
3. **Fechamento de Spec (`pose-spec-closeout`)**:
   - Executar `pose assess discover --if-stale --update-state` ao concluir a entrega (componentes que a entrega não mudou são reaproveitados, não reescaneados) para recalcular a completude dinâmica da plataforma e atualizar `.pose/project/assessments/` e `.pose/knowledge/state/`.

## Rules por domínio

Aplique cumulativamente as rules relevantes ao escopo:

- Backend Go: distribuída como a extensão `pose-rule-backend-go` — instale com `pose extension install pose-rule-backend-go`.
- Backend Python: distribuída como a extensão `pose-rule-backend-python` — instale com `pose extension install pose-rule-backend-python`.
- Backend Rust: distribuída como a extensão `pose-rule-backend-rust` — instale com `pose extension install pose-rule-backend-rust`.
- Backend Java/Kotlin: distribuída como a extensão `pose-rule-backend-java` — instale com `pose extension install pose-rule-backend-java`.
- Backend .NET: distribuída como a extensão `pose-rule-backend-dotnet` — instale com `pose extension install pose-rule-backend-dotnet`.
- Frontend React: distribuída como a extensão `pose-rule-frontend-react` — instale com `pose extension install pose-rule-frontend-react`.
- Frontend Vue: distribuída como a extensão `pose-rule-frontend-vue` — instale com `pose extension install pose-rule-frontend-vue`.
- Frontend Svelte: distribuída como a extensão `pose-rule-frontend-svelte` — instale com `pose extension install pose-rule-frontend-svelte`.
- Cloudflare Workers: distribuída como a extensão `pose-rule-serverless-cloudflare` — instale com `pose extension install pose-rule-serverless-cloudflare`.
- Docker: distribuída como a extensão `pose-rule-infra-docker` — instale com `pose extension install pose-rule-infra-docker`.
- Terraform: distribuída como a extensão `pose-rule-infra-terraform` — instale com `pose extension install pose-rule-infra-terraform`.
- Kubernetes: distribuída como a extensão de referência `pose-rule-kubernetes` — instale com `pose extension install pose-rule-kubernetes`.
- CI/CD GitHub Actions: distribuída como a extensão `pose-rule-cicd-github-actions` — instale com `pose extension install pose-rule-cicd-github-actions`.
- Security: [`.pose/governance/rules/security.md`](.pose/governance/rules/security.md)
- Documentation / Process: [`.pose/governance/rules/documentation-style.md`](.pose/governance/rules/documentation-style.md)
- Delivery evidence (declarar entrega exige gate): [`.pose/governance/rules/delivery-evidence.md`](.pose/governance/rules/delivery-evidence.md)
- Knowledge governance: [`.pose/governance/rules/knowledge-governance.md`](.pose/governance/rules/knowledge-governance.md)

**Precedência entre domínios:** em conflito, aplique a regra mais restritiva (normalmente
`security`) sem quebrar contratos de frontend/backend.

## Skills disponíveis

Use a skill correspondente ao tipo de tarefa (não carregue todas). Catálogo em
[`.agents/skills/README.md`](.agents/skills/README.md); descoberta machine-readable:
`pose suggest <tipo> [--path <dir>]`.

- `pose-feature` · `pose-bugfix` · `pose-review` · `pose-adr` · `pose-test-plan`
- `pose-doc-update` · `pose-knowledge` · `pose-spec-closeout` · `pose-recurrence-escalation`

## Verificação

Prefira checks determinísticos quando existirem: `test`, `lint`, `typecheck`, `build`,
validações de segurança/contrato. Matriz canônica em
[`.pose/governance/validation-matrix.json`](.pose/governance/validation-matrix.json), executada
por `pose validate`.

Uma revisão delegada aprova no nível de independência que a policy permite —
outro vendor, outro modelo ou outra sessão do mesmo modelo, provada contra a
sessão que selou; outro vendor é preferido, não obrigatório
(`pose delegate agents --json` mostra o piso, o padrão e o nível de cada
agente).

## Não fazer

- Refactors grandes e não relacionados à tarefa.
- Alterar contratos públicos sem atualizar spec/ADR/docs aplicáveis.
- Pular testes quando existir comando de teste aplicável no módulo.
- Expor segredos em código, docs, exemplos ou logs.

## Notas da instância

<!-- pose:instance-owned -->

<!-- Orientação para agentes específica deste repositório. O `pose update`
     atualiza todas as outras seções deste arquivo a partir do contrato
     distribuído, mas nunca toca nesta — registre aqui convenções locais,
     exceções e ponteiros, em vez de editar as seções do motor acima. -->
