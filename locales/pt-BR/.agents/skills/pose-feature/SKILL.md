---
name: pose-feature
description: Use ao implementar uma feature não-trivial sob POSE — escopo afeta pelo menos um módulo, exige spec, planejamento incremental, validação determinística e handoff entre execuções. Trigger keywords - feature, implementar, nova funcionalidade, scope change, spec nova, refactor (sem mudança funcional).
when_to_use: A tarefa é adicionar/estender funcionalidade observável (não bug, não doc, não review). Use ANTES de codar para garantir spec, leitura de knowledge prévia, plano incremental e validação proporcional.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write, validate
---

# Skill: pose-feature

Fluxo POSE para implementação de feature ou refactor não-trivial.

## Antes de tudo

Leia `pose_project_state` (tool MCP) ou rode `pose state` — se o artefato existir e
não estiver stale, ele responde "qual o estado atual deste projeto?" numa chamada só
(specs/roadmaps, follow-ups, capabilities, decisões/knowledge, evidência de
validação), no lugar de varrer o repo do zero a cada sessão. Quando ausente ou stale,
siga direto para a leitura abaixo — o artefato é aditivo, nunca bloqueante.

## Required reading (na ordem)

Sem diff, siga a decisão de AGENTS.md. Com diff, use a prévia descrita abaixo. Requisito novo ou alterado, contrato público, arquitetura ou impacto de segurança exigem spec. Em ajustes simples, reutilize a spec aberta. Para spec fechada, cite-a só no corpo do commit. Sem vínculo, faça commit simples. Nestes dois últimos casos, pule os passos exclusivos de spec, inclusive trailer e fechamento, mantendo os checks.

1. [AGENTS.md](../../../AGENTS.md) — precedência e obrigatoriedade.
2. [`.pose/governance/workflows/feature.md`](../../../.pose/governance/workflows/feature.md) — checklist + modos planejador/implementador.
3. `AGENTS.md` específico do módulo afetado (quando existir).
4. Rules cumulativas em `.pose/governance/rules/`. Para descobrir quais: `pose suggest feature --path <dir-afetado>`.

## Steps

Consulte `operating-practices.json` nas regras da instância. Delimite a mudança com `spec-need`. Antes de medir, consulte `measure-path` e `keep-indexes`. Ao escrever testes, consulte `fixture-identity` e `mutation-witness`.

1. Resolver a tarefa antes de criar spec ou iniciar implementação:
   ```bash
   pose context --task <referência-tipificada-ou-qualificada> --json
   ```
   Reutilize a spec canônica quando houver resolução; pare diante de ambiguidade, metadado não suportado ou `transfer-in-progress`. Não infira tarefa externa por slug simples ou caminho semelhante. Para criar nova autoridade em outro projeto, informe o `xref:<projeto>/spec:<slug>` exato e o `context_revision` atual; o destino precisa de vínculo explícito em `POSE_PROJECT_ROOTS`. Mantenha os requisitos na spec de autoridade e use referências qualificadas para compor o coordenador.
2. Identificar slug curto e verificar/criar spec. Antes de abrir uma spec nova, rode `pose suggest --changes` e siga o nível: `reuse:<slug>` usa o trailer dessa spec e um registro no execution log, `closed:<slug>` dispensa spec nova e o trailer dela, `spec` ou qualquer pergunta de julgamento respondida com sim abre uma.
   ```bash
   pose new-spec <slug>  # cria localmente
   pose new-spec-qualified <slug> --task <xref> --expect-context <digest>  # cria pela autoridade qualificada
   ```
3. Obter métricas de LOC, estrutura do módulo e dívidas técnicas antes de modificar o código:
   ```bash
   pose assess discover --if-stale --component <dir>  # ou use a tool pose_component_discover; reaproveita o assessment se conteúdo, motor e matriz não mudaram
   ```
4. Consultar knowledge relacionada (handoffs anteriores, decision-logs do módulo), citando cada um usado como `knowledge:<slug>` na spec — a forma que `pose knowledge-usage` conta:
   ```bash
   find .pose/knowledge -name "*<modulo>*.md" -type f -not -path '*/archive/*'
   ```
5. Preencher seções `Intent → Requirements → Technical Plan → Tasks` da spec de autoridade antes de codar.
6. Quando uma decisão, aprovação, informação, operação externa ou aceite pertence de fato a outra pessoa, registre com `pose action open` em vez de parar a sessão ou escondê-la num follow-up — mas somente quando uma resposta diferente mudaria materialmente execução, escopo, autoridade, aceitação de risco, closeout ou publicação e nenhuma autorização já dada a cobre. Dê alvos e as fases que ela restringe (`--effect closeout:block` quando não impede a implementação), continue o que ela não restringe e apresente as solicitações abertas juntas com `pose state --attention`. Uma escolha cosmética ou reversível que você pode fazer dentro do escopo autorizado não é solicitação.
7. Implementar incrementalmente, comitar no repositório que possui a spec de autoridade com o trailer `POSE-Spec: <slug>` na mensagem do commit (ex: `POSE-Spec: <slug>`) e validar cada passo:
   ```bash
   pose validate --strict --module <path-afetado> --report
   ```
8. Atualizar seção `Validation` da spec com os comandos executados e resultado.
9. Revisar o próprio trabalho antes do selo, ou antes de deixar a spec à espera do lote, e de novo após cada correção pedida por uma revisão separada, salvo se `pose settings get review.self_review` disser `off`. Commitar, rodar `pose index` e `pose review self spec:<slug>`, responder cada item com evidência, corrigir o que vale corrigir agora, validar e repetir até uma passada pela spec inteira não encontrar nada. Parar e mostrar o impasse à pessoa quando um achado voltar depois da correção ou quando duas passadas seguidas deixarem a mesma quantidade de achados abertos. Acrescentar a linha de registro ao Execution log da spec, com `session=same` se esta sessão implementou a mudança, `new` se foi outra, ou `unknown`. Isso prepara a revisão separada e nunca a substitui. Sem spec que governe a mudança, fazer a mesma passada sobre o diff e não registrar.
10. Se houver contexto reaproveitável para próxima execução (estado parcial, follow-up, transição de owner), criar handoff:
   ```bash
   pose new-knowledge handoff <slug>-handoff --owner @<squad>
   ```
11. Preencher seção `Final Report` da spec com escopo entregue, riscos residuais e follow-ups.
12. **Fechar a spec** (skill [pose-spec-closeout](../pose-spec-closeout/SKILL.md)): quando review bundles estiverem habilitados, selar o sujeito com `pose review bundle <referência-da-spec> --seal [--expect-context <digest>]`, coletar a metade mecânica com `pose review auto-attest <bundle-id> --reviewer agent:<id>` sem `--apply`, responder as pendências com `pose review attest <referência-da-spec> ... --apply [--expect-context <digest>]` e exigir `pose review verify <referência-da-spec>`. Para autoridade externa, use o `xref` e o contexto atual em cada escrita. Depois, definir `status: done` + `completed_at` no frontmatter, dar disposição a cada follow-up e rodar o gate de saída:
   ```bash
   pose followups --all          # backlog cruzado + colisões antes de triar
   pose lint-spec <slug> --strict
   ```
13. Atualizar métricas dinâmicas da plataforma após a entrega:
    ```bash
    pose assess discover --if-stale --update-state
    ```
14. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Output requirements

- A spec (`.pose/project/specs/YYYY-MM-DD-<slug>.md` por padrão) com todas as seções obrigatórias preenchidas (zero placeholders restantes).
- `pose validate --strict` em SUCESSO para o(s) módulo(s) afetado(s).
- Frontmatter com `status: done` + `completed_at`; follow-ups com disposição.
- `pose lint-spec <slug> --strict` em SUCESSO.
- Handoff opcional em `.pose/knowledge/` quando aplicável.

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
