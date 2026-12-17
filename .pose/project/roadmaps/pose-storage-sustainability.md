---
slug: pose-storage-sustainability
status: active
created_at: 2026-12-17
depends_on:
adrs: [adr:2026-12-17-storage-lifecycle-and-historical-verification.md]
---

# Roadmap: Sustentabilidade do armazenamento e da memória de engenharia

Manter o POSE utilizável após anos de trabalho. O usuário deve conseguir localizar uma decisão antiga, entender o que continua verificável e controlar o espaço ocupado sem administrar manualmente o histórico de agentes.

**Comece pela [decisão de ciclo de vida](../specs/2026-12-17-pose-storage-lifecycle-decision.md)** com a [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md) e o [levantamento de 17/12/2026](../../knowledge/reports/pose-storage-retention/2026-12-17/levantamento-retencao-pose.md). Em 17/12/2026 o mantenedor aprovou as classes, a medição e as garantias na ação `act-bb2c742770d8a132`. Substituição, expiração e perfis padrão continuam em aberto. Consulte os [ensaios de escala](../../knowledge/reports/pose-storage-retention/2026-12-17/scale.md).

## Resultado esperado

| Situação | Critério de aceitação |
|---|---|
| Primeira instalação | Funciona localmente, sem conta, servidor externo ou rotina manual obrigatória. |
| Projeto ativo | O usuário vê trabalho ativo e pendências. Consultar um escopo não exige ler todos os transcripts históricos. |
| Projeto de longa duração | O custo de 100, 1.000, 10.000 e 50.000 specs fica visível em medições reproduzíveis por coorte, incluindo pico de disco e custo Git. |
| Auditoria e recuperação | Rejeições, decisões e obrigações são encontradas por identidade. Um clone limpo recupera os bytes prometidos e acusa as lacunas. |
| Política conservadora | É possível concluir o programa mantendo a expiração de evidências desativada. |

## Coordenação

São 22 specs próprias em 15 marcos. Há 18 novas e quatro drafts anteriores. Os vínculos `after` representam precedência entre marcos. Dentro de cada marco siga `depends_on` das specs. Uma data de calendário não substitui um gate.

O [roadmap de layout](pose-instance-layout.md) continua responsável por [pose-spec-archive-preserves-reference-history](../specs/2026-11-17-pose-spec-archive-preserves-reference-history.md), [pose-review-private-placement](../specs/2026-12-02-pose-review-private-placement.md) e [pose-evidence-ledgers-keyed-by-scope](../specs/2026-12-02-pose-evidence-ledgers-keyed-by-scope.md). O catálogo e a descoberta deste programa permitem qualificar o arquivo físico naquele roadmap. A consolidação consome o evento do arquivo em seguida. A publicação do índice depende de [pose-index-commits-carry-pose-index](../specs/2026-12-15-pose-index-commits-carry-pose-index.md). Evite uma dependência circular entre os roadmaps inteiros.

**Apresentação e espaço em disco têm entregas separadas.** Depois de `contract`, avance em inventário e descoberta em paralelo. O trabalho de Git pode seguir após a baseline. A prévia operacional e a compactação não dependem de uma decisão favorável ao expurgo. O benefício do primeiro pacote é provar equivalência. Conte economia real só depois de substituir uma representação autorizada.

## Limites e entregas

- Comece em cópias. Nenhuma etapa autoriza ações sobre instâncias externas. Verifique o conjunto de consumidores, incluindo CLI, MCP, CI, worktrees, hooks e pins federados.
- Mantenha os arquivos-barreira e a interpretação dos contratos anteriores. Não misture transição de layout, migração do formato de provas e adoção de perfis.
- Trate Essential, Balanced e Audit como cenários de avaliação. Sem adoção explícita, preserve a política atual.
- Em cada marco registre a revisão, o corpus, a cobertura, os vereditos comparados, os custos e um caminho de recuperação. Interrompa uma ativação se falhar o teste de proteção de dados, de autoridade ou de equivalência.
- No desenvolvimento, atualize ajuda, schemas, manuais, traduções e clientes junto com cada contrato público. O marco de operação faz a validação integrada. Cada spec declara suas entradas previstas e deve ajustar o inventário antes do início funcional.

## Milestone: contract
- after:
- target_start:
- target_due:
- specs: pose-storage-lifecycle-decision

**Exit gate:** O mantenedor registra o alcance do contrato. As três decisões sobre formato, substituição e eventual perda de capacidade ficam separadas.

- [Contrato de retenção e garantias de longo prazo](../specs/2026-12-17-pose-storage-lifecycle-decision.md)

## Milestone: inventory
- after: contract
- target_start:
- target_due:
- specs: pose-storage-artifact-classes, pose-storage-inventory, pose-storage-scale-benchmarks

**Exit gate:** O censo distingue disco local e Git sem efeitos de escrita. As quatro cargas têm orçamento, protocolo, controles de integridade e baseline reproduzível.

- [Cada produtor declara o ciclo de vida dos seus artefatos](../specs/2026-12-17-pose-storage-artifact-classes.md)
- [Inventário explicável e somente leitura](../specs/2026-12-17-pose-storage-inventory.md)
- [Orçamento de crescimento e simulação longitudinal](../specs/2026-12-17-pose-storage-scale-benchmarks.md)

## Milestone: discovery
- after: contract
- target_start:
- target_due:
- specs: pose-spec-catalogue-indexed-by-identity, pose-spec-discovery-selects-active-work

**Exit gate:** O catálogo resolve por identidade e a consulta ativa preserva acesso a histórico, follow-ups e cobertura, mesmo antes de qualquer movimento.

- [Catálogo de specs por identidade e revisão](../specs/2026-11-17-pose-spec-catalogue-indexed-by-identity.md)
- [Descoberta mostra trabalho ativo e oferece histórico explícito](../specs/2026-11-17-pose-spec-discovery-selects-active-work.md)

## Milestone: references
- after: inventory, discovery
- target_start:
- target_due:
- specs: pose-storage-reference-closure, pose-storage-retention-profiles

**Exit gate:** Uma simulação explica cada bloqueio e recusa perda de cobertura. Um perfil alterado não muda nenhuma garantia anterior.

- [Referências transitivas e retenção por obrigação](../specs/2026-12-17-pose-storage-reference-closure.md)
- [Perfis e relógios de retenção com adoção explícita](../specs/2026-12-17-pose-storage-retention-profiles.md)

## Milestone: git-cost
- after: inventory, spec:pose-index-commits-carry-pose-index
- target_start:
- target_due:
- specs: pose-storage-index-publication-cost

**Exit gate:** Publicações equivalentes não geram mudanças evitáveis. Um clone sem cache verifica os mesmos insumos e a mesma atribuição.

- [Custo das gerações de índice e do histórico Git](../specs/2026-12-17-pose-storage-index-publication-cost.md)

## Milestone: producers
- after: references, spec:pose-review-private-placement
- target_start:
- target_due:
- specs: pose-storage-operational-residue, pose-storage-producer-lifetimes

**Exit gate:** O produtor elimina sobras próprias e promove material citado antes de selar. Dados privados permanecem protegidos.

- [Resíduos de execução e privacidade local](../specs/2026-12-17-pose-storage-operational-residue.md)
- [Produção, promoção e destino de resultados e investigações](../specs/2026-12-17-pose-storage-producer-lifetimes.md)

## Milestone: readers
- after: references, spec:pose-evidence-ledgers-keyed-by-scope
- target_start:
- target_due:
- specs: pose-governance-ledgers-indexed-by-scope, pose-storage-evidence-portability

**Exit gate:** Leitores por escopo e por revisão preservam resultados, perdas e recusas em armazenamento local e na transferência para outro checkout.

- [Ledgers de governança consultados por escopo e identidade](../specs/2026-11-17-pose-governance-ledgers-indexed-by-scope.md)
- [Acesso portátil a evidências e operação offline](../specs/2026-12-17-pose-storage-evidence-portability.md)

## Milestone: packs
- after: readers
- target_start:
- target_due:
- specs: pose-review-evidence-packs-preserve-witnesses

**Exit gate:** Uma cópia recupera todos os bytes e detecta omissão, expansão indevida ou alteração. Os originais permanecem disponíveis.

- [Pacotes de evidência histórica preservam witnesses e rejeições](../specs/2026-11-17-pose-review-evidence-packs-preserve-witnesses.md)

## Milestone: representation
- after: packs
- target_start:
- target_due:
- specs: pose-storage-pack-adoption

**Exit gate:** A troca e sua reversão passam em cópia isolada. O uso real permanece condicionado à decisão sobre substituição e compatibilidade.

- [Substituição reversível de originais por pacotes verificados](../specs/2026-12-17-pose-storage-pack-adoption.md)

## Milestone: closure
- after: references, spec:pose-spec-archive-preserves-reference-history
- target_start:
- target_due:
- specs: pose-storage-closure-record

**Exit gate:** O comprovante aponta para o evento correto sem inventar registros de projetos antigos. Falha entre gravações permanece visível e recuperável.

- [Comprovante consolidado de fechamento de spec](../specs/2026-12-17-pose-storage-closure-record.md)

## Milestone: assurance
- after: closure, readers
- target_start:
- target_due:
- specs: pose-storage-historical-verdicts

**Exit gate:** É possível distinguir decisão autenticada, auditoria integral e reprodução. Os leitores atuais mantêm os mesmos resultados.

- [Garantias explícitas na verificação histórica](../specs/2026-12-17-pose-storage-historical-verdicts.md)

## Milestone: maintenance
- after: producers
- target_start:
- target_due:
- specs: pose-storage-cleanup-plans, pose-storage-housekeeping

**Exit gate:** A prévia não cria diretórios. A manutenção limitada recusa corrida e autoridade incerta, libera apenas itens admitidos e respeita o modo desligado.

- [Prévia e aplicação segura da limpeza operacional](../specs/2026-12-17-pose-storage-cleanup-plans.md)
- [Manutenção automática limitada e observável](../specs/2026-12-17-pose-storage-housekeeping.md)

## Milestone: expiry-decision
- after: assurance, maintenance, representation
- target_start:
- target_due:
- specs: pose-storage-evidence-expiry

**Exit gate:** Há decisão documentada. O veto mantém o bloqueio sob teste. A aceitação permite qualificar somente o caminho prospectivo e desligado por padrão.

- [Decisão e qualificação de expiração de provas detalhadas](../specs/2026-12-17-pose-storage-evidence-expiry.md)

## Milestone: operator
- after: maintenance, assurance
- target_start:
- target_due:
- specs: pose-storage-operator-experience

**Exit gate:** Uma pessoa diagnostica custo e retenção nos dois modos de revisão, consulta garantias e ensaia recuperação sem ler diretórios internos.

- [Experiência de operação, suporte e diagnóstico](../specs/2026-12-17-pose-storage-operator-experience.md)

## Milestone: adoption
- after: operator, expiry-decision, git-cost
- target_start:
- target_due:
- specs: pose-storage-rollout

**Exit gate:** A matriz de implantação identifica capacidades permitidas e vetadas. O ensaio de atualização, reversão, perda de cache e recuperação passa nas quatro escalas.

- [Qualificação de adoção, migração e reversão](../specs/2026-12-17-pose-storage-rollout.md)

## Evidência exigida para o corte

Os seis critérios agrupam as entregas por medição, descoberta, proteção, armazenamento, verificação e operação. As referências tipadas identificam os alvos. O fechamento exige também que os membros estejam terminais e que os resultados tenham proveniência atual. Exija integração para capacidades e contratos, além de alcance e integração ou teste ponta a ponta para superfícies.

Durante a implementação, registre na matriz os ensaios de escala, recuperação de pacotes, níveis de verificação, segurança da limpeza e adoção indicados nas specs correspondentes. Inclua seus identificadores nos critérios depois do registro. A matriz deve demonstrar a recusa se a decisão sobre expiração for negativa.

## Cut criteria

- C1: capability:storage-artifact-classes surface:storage-inventory capability:storage-scale-benchmarks capability:storage-index-publication-cost
- C2: capability:spec-catalogue-indexed-by-identity surface:spec-discovery-selects-active-work contract:spec-discovery-selects-active-work capability:governance-ledgers-indexed-by-scope
- C3: capability:storage-reference-closure surface:storage-retention-profiles capability:storage-operational-residue capability:storage-producer-lifetimes
- C4: capability:storage-evidence-portability surface:review-evidence-packs-preserve-witnesses surface:storage-pack-adoption
- C5: capability:storage-closure-record surface:storage-historical-verdicts capability:storage-evidence-expiry
- C6: surface:storage-cleanup-plans capability:storage-housekeeping surface:storage-operator-experience contract:storage-operator-experience surface:storage-rollout
