# Workflow: Feature

## Objetivo

Entregar uma feature em produção com escopo claro, implementação incremental e validações determinísticas.

## Precondições

- Requisito de negócio e critérios de aceite estão explícitos.
- Diretórios impactados foram identificados.
- Dependências técnicas e riscos iniciais foram mapeados.

## Checklist de execução

Consulte `operating-practices.json` nas regras da instância. Delimite a mudança com `spec-need`. Antes de medir, consulte `measure-path` e `keep-indexes`. Ao escrever testes, consulte `fixture-identity` e `mutation-witness`.

Sem diff, siga a decisão de AGENTS.md. Com diff, use a prévia descrita abaixo. Requisito novo ou alterado, contrato público, arquitetura ou impacto de segurança exigem spec. Em ajustes simples, reutilize a spec aberta. Para spec fechada, cite-a só no corpo do commit. Sem vínculo, faça commit simples. Nestes dois últimos casos, pule os passos exclusivos de spec, inclusive trailer e fechamento, mantendo os checks.

1. Resolver projeto e tarefa com `pose context --task <referência-tipificada-ou-qualificada> --json`; reutilizar a autoridade canônica e parar diante de ambiguidade, metadado não suportado, vínculo obsoleto ou `transfer-in-progress`. Não inferir tarefa externa por slug simples nem ancestralidade do checkout. Para criar autoridade qualificada, usar `pose new-spec-qualified <slug> --task <xref> --expect-context <digest>`; motores antigos precisam recusar esse verbo antes de qualquer escrita.
2. Mapear módulos impactados e rodar `pose assess discover --if-stale [--component <dir>]` para inspecionar métricas, LOCs e dívidas do módulo antes da edição.
3. **Consultar `.pose/knowledge/`** por handoffs/notas/decision-logs relevantes ao escopo (busque pelo slug do módulo afetado e por temas correlatos). Cite cada artefato consultado na spec como `knowledge:<slug>`. É exatamente essa forma que `pose knowledge-usage` conta — prosa citando o arquivo é invisível para ele, então um artefato que todos leem pode parecer não usado e expirar no TTL.
4. Revisar ou criar a spec no projeto de autoridade; antes de criar uma, rode `pose suggest --changes` e siga o nível: `reuse:<slug>` usa o trailer dessa spec e um registro no execution log, `closed:<slug>` dispensa spec nova e o trailer dela, `spec` ou qualquer pergunta de julgamento respondida com sim abre uma. Manter requisitos na spec de origem e usar referências qualificadas para compor o coordenador.
5. Declarar ações exatas em `### Artifacts` e reconciliar com `pose artifact-check`.
6. Planejar entregas em passos pequenos e reversíveis.
7. Implementar incrementalmente, validando cada etapa.
8. Commitar no repositório dono da spec de autoridade, com o trailer `POSE-Spec: <slug>` na mensagem do commit (ex: `POSE-Spec: <slug>`) para atribuir as modificações aos `### Artifacts` declarados na spec.
9. Reconciliar e verificar as alterações com `pose artifact-check --spec <slug> --strict`.
10. Quando houver `delivers`, gerar resultado estruturado e exigir `pose surface-check --spec <slug> --strict`.
11. Rodar checks determinísticos aplicáveis (`test`, `lint`, `typecheck`, `build`).
12. Verificar impacto em segurança, observabilidade e documentação operacional. Se afetar contratos inter-componentes (Protobuf, Kafka, REST, MCP), rodar `pose assess integrate`.
13. **Produzir handoff** em `.pose/knowledge/` se houver contexto reaproveitável entre execuções (estado parcial, decisão pendente, follow-up para próximo owner). Use `pose new-knowledge handoff <slug>` e referencie a spec em `source_refs`.
14. Consolidar resultado final com riscos residuais e próximos passos.
15. Revisar o próprio trabalho antes do selo, ou antes de deixar a spec à espera do lote, e de novo após cada correção pedida por uma revisão separada, salvo se `pose settings get review.self_review` disser `off`. Commitar, rodar `pose index` e `pose review self spec:<slug>`, responder cada item com evidência, corrigir o que vale corrigir agora, validar e repetir até uma passada pela spec inteira não encontrar nada. Parar e mostrar o impasse à pessoa quando um achado voltar depois da correção ou quando duas passadas seguidas deixarem a mesma quantidade de achados abertos. Acrescentar a linha de registro ao Execution log da spec, com `session=same` se esta sessão implementou a mudança, `new` se foi outra, ou `unknown`. Isso prepara a revisão separada e nunca a substitui. Sem spec que governe a mudança, fazer a mesma passada sobre o diff e não registrar.
16. Rodar uma revisão separada contra a autoridade canônica. Para escopos externos, usar `xref:`; toda escrita entre projetos exige vínculo explícito em `POSE_PROJECT_ROOTS` e o `context_revision` atual via `--expect-context`.
17. Exigir `pose review verify <referência-da-spec>` (modo bundle) e `pose closeout-check <referência-da-spec>` antes de aplicar `pose close <referência-da-spec> [--expect-context <digest>]`; remediação que muda entradas semânticas ou fontes exige novo bundle.
18. **Fechar a spec** (skill `pose-spec-closeout`): executar `pose close spec:<slug>` após aprovação e confirmar `status: done` e `completed_at`; rodar `pose assess discover --if-stale --update-state` para recalcular a completude da plataforma; dar disposição a cada follow-up (`pose followups --all` mostra o backlog cruzado e colisões); passar o gate `pose lint-spec <slug> --strict`.
19. No Modo Contribuidor, explique a oportunidade e peça consentimento explícito antes de preparar uma proposta sanitizada com `pose contribute stage --type enhancement --title "<resumo>"`. Mostre o rascunho e exija autorização separada para enviar.

## Saídas obrigatórias

- Resumo das mudanças por módulo/arquivo.
- Evidências de validação executada (comandos e status).
- Atualização de spec/docs quando houve alteração de comportamento.
- Lista de riscos residuais com mitigação ou plano de follow-up.

## Critérios de pronto

- Critérios de aceite atendidos e verificáveis.
- Contratos públicos preservados ou documentados quando alterados.
- Todos os checks determinísticos relevantes passaram.
- Escopo permaneceu controlado, sem refactors não relacionados.
- Spec fechada: `status: done` + `completed_at` preenchido e cada follow-up com disposição (`pose lint-spec <slug> --strict` em SUCESSO).

## Execução — modo planejador

**Objetivo:** transformar intenção em plano executável com escopo controlado, riscos explícitos e validação definida.

- **Foco:** compreensão precisa do problema; delimitação por módulos e contratos; sequenciamento incremental com marcos verificáveis; validações determinísticas definidas no início.
- **Anti-padrões:** planejar sem mapear restrições/dependências; plano grande demais para validação incremental; ignorar specs/workflows existentes; assumir ausência de risco sem evidência.
- **Handoff:** backlog priorizado em passos pequenos, arquivos/módulos alvo com limites de alteração, checks obrigatórios por etapa, riscos residuais para atenção da implementação.

## Execução — modo implementador

**Objetivo:** executar o plano com mudanças coesas, seguras para produção e validadas continuamente.

- **Foco:** alterações mínimas com alto impacto; aderência ao escopo e convenções locais; validação determinística após cada incremento relevante; comunicação clara de trade-offs e riscos residuais.
- **Anti-padrões:** expandir escopo com refactors não solicitados; alterar contratos públicos sem atualizar spec/docs; acumular mudanças grandes sem checkpoints; corrigir sintomas sem investigar causa raiz.
- **Handoff:** diff resumido com rationale técnico; comandos executados e resultados objetivos; limitações, riscos e follow-ups; pontos que exigem atenção especial no review.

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
