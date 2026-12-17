# ADR: Separate active spec discovery from historical artifact resolution

## Status
Proposed — 2026-11-17. Planejamento da exploração autorizada pelo maintainer;
não há adoção de arquivamento ou mudança de default entregue nesta ADR.

## Context

O POSE acumula specs e registros de revisão. A pasta de trabalho mistura demandas
ativas com histórico, e consultas pontuais podem reler o catálogo completo.
No teste sintético de 32 specs, 32 GetSpec diretos fizeram 1.056 leituras; uma
captura compartilhada fez 64. Um filtro de status ainda leu os 32 cabeçalhos.
O [relatório](../../knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md) separa
essas medidas das capturas históricas de CPU e dos experimentos em clones.

A proposta do maintainer é arquivar specs done no fechamento, deixar o insumo
padrão pequeno e exigir seleção explícita de histórico na descoberta. Specs
done, porém, continuam participando de depends_on, marcos, follow-ups, atribuição,
release e aceitação federada. Mover um arquivo sem suporte do leitor já faz
GetSpec falhar e esconde um follow-up sem declarar perda de cobertura. A prova
federada histórica também compara revisões pelo caminho físico atual.

Reconcilie esta decisão com as ADRs aceitas de
[gerações de índices](2026-10-17-index-sets-are-published-as-verified-generations.md),
[aceitação federada](2026-09-21-federated-roadmap-acceptance-with-local-evidence-authority.md),
[identidade e transferência](2026-09-21-qualified-artifact-authority-and-explicit-spec-transfer.md)
e [runtime opcional](2026-10-14-shared-domain-and-optional-worktree-runtime.md).
Catálogo não é autoridade; mudança de localização não é transferência de projeto;
uma pasta de archive não permite expirar provas ou alterar bundles selados.

## Decision

### Coordenação com o layout 2 em 17/12/2026

A [ADR de layout](2026-12-02-instance-layout-by-purpose.md) fixa a localização física do arquivo de specs em `.pose/project/specs/archive/`. O catálogo distingue esse ramo da árvore ativa mesmo sendo seu descendente. A raiz `.pose/project/archive/` serve outra coleção. Verifique o caminho original na revisão registrada antes de seguir uma realocação. Os caminhos de publicação abaixo são os do layout 2.

O [contrato de retenção proposto](2026-12-17-storage-lifecycle-and-historical-verification.md) separa o evento de fechamento no journal, a prova consolidada da decisão e a retenção dos bytes da revisão. O arquivo físico não depende do comprovante novo e não autoriza expurgo. As snapshots imutáveis de publicação continuam protegidas.

Proponha quatro contratos separados, a serem qualificados pelas specs:

1. **Identidade e catálogo.** Resolva a spec pela identidade do projeto e slug,
   com localização por revisão. Capture metadados uma vez por projeto/operação e
   leia corpos sob demanda. Preserve duplicatas como conflito, cobertura completa,
   limites de bytes e a auditoria dos inputs consumidos. Um catálogo persistente
   é derivado e participa de geração verificada; não substitui os arquivos e
   provas canônicas nem torna mtime uma prova de frescor.
2. **Descoberta.** Mostre trabalho ativo por padrão nos entrypoints de listagem
   CLI/MCP. Inclua draft, in-progress e blocked. Ofereça histórico explicitamente
   e declare os totais excluídos. Preserve a resolução interna por referência de
   specs terminais, sem exigir que cada chamador do gate passe uma flag de UX.
   Não mude silenciosamente ListSpecs("", "") para significar apenas ativas.
3. **Arquivo físico.** Após adoção explícita do contrato na instância, faça close
   arquivar automaticamente a spec done em `.pose/project/specs/archive`, preservando os
   bytes e o layout relativo. Mantenha um journal de relocação com identidade,
   revisões, caminhos e digests; não invente atomicidade entre arquivos. Uma
   falha após lifecycle e novo close record duráveis mantém o fechamento e expõe o archive pendente para
   resume. Restore move a localização, sem reabrir status nem restaurar aprovação.
4. **Histórico de revisão.** Use índices por escopo/ID para evitar parse e cópia
   do ledger inteiro em consultas repetidas. Preserve todas as rejeições e
   tentativas. Avalie pacotes históricos em spec separada, inicialmente copiando e
   verificando sem apagar originais; não introduza TTL nem prune de histórico Git.

Separe visibilidade de armazenamento: uma spec legacy done pode ser histórica na
lista antes de ser movida. Uma spec arquivada continua governada. Arquivar não
significa retirar do universo de validação nem permitir reutilização do slug.

Faça a adoção em ordem: catálogo e leitores → projeção explícita → prova histórica
e migração recuperável → archive automático. Não ative a movimentação antes de
qualificar os consumidores inventariados, as ferramentas externas e os dois
projetos. Uma versão antiga que ignora um novo arquivo de policy não fica segura
por causa dele: exija uma implantação compatível dos readers/writers e documente
os limites dos engines antigos. Não prometa que um binário legado arbitrário
recusará o archive. Mantenha o layout antigo enquanto a compatibilidade não for
provada; a listagem ativa e o catálogo ainda podem entregar valor antes disso.

### Alternatives

- Mover done imediatamente sem alterar leitores: rejeitado; produz ausências e
  perdas silenciosas de follow-up e altera gates.
- Manter todos os arquivos e só filtrar a resposta: melhora apresentação, mas
  não elimina as leituras que já aconteceram.
- Catálogo sem arquivo físico: primeiro incremento útil e compatível; sozinho
  não atende o objetivo de uma pasta física de trabalho enxuta.
- Arquivo com lookup indexado e resolução histórica: proposta para atender a
  organização física e preservar governança, com custo real de migração.
- Apagar provas de escopos done ou guardar apenas a última aprovação: rejeitado;
  perde rejeições, continuidade, witnesses e evidência de consumidores.
- Tornar daemon/runtime obrigatório: rejeitado; o catálogo também precisa servir
  ao CLI standalone. Roteamento ao runtime continua na spec já existente.

### Contract qualification before implementation

Fixe schemas, limites, erros e comandos na fase de readiness das specs. Prove
preservação de cada verdict e perda de cobertura, não apenas equivalência de
contagens. Preserve a checagem de revisões/pins antigos e novos, a classificação
dos paths governados, links e assets de layouts folder/split. A nova localização
deve ser reconhecida por histórico, attribution, transferências e contenção.
Não reescreva registros antigos para fazê-los aceitar o caminho novo.

### Cobertura, gerações e frescor — revisão da proposta em 2026-11-17

Catalogue/v1 define cobertura explícita. O listSpecs atual ignora artefatos que
não consegue interpretar; ele não é um oráculo completo para ausência. Preserve
identidades e conteúdo do leitor antigo nos casos válidos, mas reporte paths e
razões das entradas perdidas. Um gate não certifica ausência ou unicidade quando
uma perda sem owner poderia esconder a identidade; discovery pode exibir lista
parcial com complete=false e contagem inferior. É uma mudança deliberada de
veredito nos casos anteriormente engolidos, não uma equivalência fictícia.

A entrega de catálogo e ledger é primeiro por operação. Reutilize as specs done
pose-review-ledger-is-read-once-per-operation,
pose-federated-source-proof-is-computed-once-per-operation e
pose-index-material-is-kept-per-repository-state. Persistência de resultados de
parse é opcional e usa o replay completo do fecho existente antes do reuso,
inclusive dirty edits e nomes novos. Não equivale a eliminar leitura de bytes.
Fixe a linha de base já com esses memos; não deduza ganho da massa dos arquivos.

Para archive, proponha specs-input/v2: compute o digest de uma estrutura
canônica ordenada que nomeia separadamente árvore ativa, árvore arquivada e
journals autoritativos de localização, incluindo nomes, bytes e ausência. Falha em
qualquer parte torna o binding incompleto. Publique uma geração schema_version=2
que declara o contrato de input; não interprete um descriptor v1 como cobrindo
archive. O leitor novo ainda verifica v1 segundo seu contrato selado nas revisões
antigas. Cursores de descoberta v2 prendem esse binding e os eixos normalizados;
um byte alterado no archive ou journal, mesmo com tamanho/mtime preservados,
invalida frescor e cursor. Não amplie a autoridade de um cache por esse bump.

### Visibilidade e armazenamento — contrato público proposto

Use --visibility active|all|historical e --storage any|tree|archived. O novo default
da CLI é active/any; em MCP, só vale quando o cliente informa e o servidor confirma
discovery_contract=spec-discovery/v2. Sem contrato, mantenha a listagem completa,
os filtros de status e o shape legado. Campo novo sem negociação não pode causar
perda silenciosa de done na retrospectiva, no gantt ou nas métricas do Conductor.
Não trate um servidor antigo que ignora campos como se tivesse negociado v2.
APIs internas sem seleção continuam all. Sem visibility explícito na CLI,
status terminal infere historical, misto infere all e ativo infere active;
depois storage archived infere historical, --recent/--since inferem all, e só
na ausência deles vale active. Components só filtra. Flags temporais operam
na projeção selecionada, com CreatedAt (fallback CompletedAt para since),
ordenação/limite atuais. Preserve o array de --json; --envelope é opt-in para
metadados. Incomplete coverage não é sucesso parcial no JSON/contrato legado.
O default sem flags active é quebra pública intencional a documentar no
changelog e a qualificar nos scripts consumidores; usos históricos documentados
com status/temporais continuam válidos. Storage é localização, não status.
A matriz da spec define interseções e erros. Cursores ligam contrato efetivo,
eixos normalizados e geração, sem reinterpretar o default de uma chamada legada.

### Spec close record novo e âncora legacy

Fato atual: closeout_receipt.go só define recibos para milestone/roadmap. O close
de spec reescreve lifecycle e remove seu checkpoint, sem recibo durável por spec.
Esta proposta acrescenta spec-close-record/v1 como evento dentro do journal
.pose/project/relocations/operations/<operation-id>.jsonl. Esse novo registro é governance,
incluído no binding e nos outputs exatos do produtor. Não há arquivo oculto de
recibo, nem conversão retroativa de 507 done em portadoras de recibo v1.

No close automático adotado, pre-close deve corresponder ao blob commitado.
Grave close-prepared durável antes de tornar done visível; depois da publicação
durável verificada do lifecycle, acrescente spec-closed com schema
spec-close-record/v1, identidade, contexto, source revision/path/blob, pre/post
digests e delta exato. O registro guarda operation_id e observações da decisão de
close, sem digerir eventos futuros ou generation_id. Não modifica bundles ou
atestações. Crash entre status e spec-closed permanece pending identificado pelo
prepare anterior; resume verifica a publicação antes de concluir, sem inferir
um fechamento seguro só de status done.

Para done legacy, preview observa o commit/blob em que a identidade já contém
done, mais evidências aplicáveis ao contrato histórico. O evento é
migration-source-observed, com data da observação atual, não spec-closed nem uma
data de fechamento inventada. Não exige recibo/checkpoint inexistente nem cria
aprovação nova; vereditos e blockers históricos são preservados. Se não puder
provar a identidade/conteúdo e as condições exigidas pelo contrato aplicável,
apply recusa. Teste legacy done sem nenhum artefato de close.

### Cardinalidade, durabilidade e recuperação

Uma operação auto-close tem um item. Uma legacy-migration em lote tem M itens
ordenados, um preview/digest e um journal com estados por item; execute A2–A4 por
item e A5 uma única vez para o lote. Não faça M gerações globais ou M commits.
Commit obrigatório separa operações independentes, não os itens da mesma migração.
O journal limita itens, arquivos e metadados sem truncar, e move bytes em stream.

O ponto de durabilidade é a publicação filesystem confirmada pelo publisher;
Git commit é retenção posterior e nunca automático. Use as fronteiras:

| Fase | Efeito e recuperação |
|---|---|
| C0 | Apenas auto-close: sob a barreira, valide e pine geração v2 antes de escrever; registre close-prepared antes de done e spec-closed depois da publicação lifecycle durável. Falha continua identificada pelo prepare; não invente recibo atual ou inicie move antes de recuperar o close. |
| A1 | Publique plano e intent duráveis da operação, com todos os items, predecessor de localização e blobs/digests. Legacy migration começa aqui com observação do committed done, sem C0 retrospectivo. |
| A2 | Por item, publique e confira destino completo/durável, mantendo fonte até a confirmação. Falha mantém pending e resume só usa os inputs já autorizados. |
| A3 | Por item, acrescente location-committed por CAS de sequência ao journal. Esse evento escolhe o novo path; o futuro mapa de localização é projeção derivada. Alias físico temporário só é tolerado com evento/digests verificados. |
| A4 | Por item, remova fontes exatas do plano depois de revalidar identidade/digests e sincronize. Depois de todos os itens, registre complete no journal e congele seus bytes. Falha de limpeza não desfaz C0/A3. |
| A5a | Com nenhum intent alheio pendente e todos os itens completos, reconstrua o mapa derivado e publique uma geração v2 verificada, descriptor por último, incluindo archive_completions (operation_id e digest do journal complete). Não grave o futuro generation_id nos inputs. |
| A5b | Ainda sob a barreira, retenha os bytes do descriptor publicado/verificado em .pose/index/relocation-publications/<generation-id>.json por publicação imutável e read-back. Só então anuncie resolved e libere a operação. Falha conserva generation-refresh-pending; resume retém a cópia live verificável ou publica uma nova geração validada, sem fabricar prova de publicação passada. |

Resolved significa existir uma publicação v2 histórica retida e verificada que
inclui o digest exato do journal complete. Não exige que a geração atual continue
fresh depois de futuras edições. A snapshot é output, excluído de todos os inputs
de geração e de federated-material, sem ciclo. A poda normal de generations não
remove essas snapshots; history-check preserva seus witnesses e acusa ausência ou
reescrita. Isso comprova a publicação nativa sob o trust filesystem/Git declarado,
não identidade de vendor nem append-only externo. Não anuncie a geração antiga
como current nem use a snapshot como aprovação de conteúdo novo.

Teste A5 publicado e depois edição/commit de spec ativa: a operação antiga
permanece resolved; índice do projeto pode ficar stale por motivo independente,
mas ela não volta a bloquear como archive pendente. Teste também falha entre
A5a e A5b, perda de snapshot e poda de generations. Reader que encontra A1–A2
incompletos não certifica ausência; discovery mostra pending/atenção. Restore
preserva status e aprovação, usa nova operação e não reescreve journals anteriores.

### Regra fechada de Git e formatos de lifecycle

Use POSE-Relocation: <operation-id>, não um bypass genérico de POSE-Spec. A2 move
bytes post-close sem alterá-los. O verificador aceita parent blob post-close
(rename puro) ou parent pre-close somente se o delta lifecycle registrado produz
exatamente o blob de destino. Para flat/folder, só status/completed_at no
frontmatter podem mudar. Para split, o par exato pre/post de STATUS.md é autorizado
pelo novo close record; outros arquivos e assets são idênticos. Recuse outro
parent, delta extra, semântica ou final-report alterado via esse marcador.

Obrigatórios no commit POSE-Relocation e verificados por conteúdo: fontes/destinos exatos do plano, journal único e snapshot exata relocation-publications/<generation-id>.json. R19 exige somente esses artefatos duráveis commitados antes do próximo lifecycle independente. Opcionais e derivados: os sete arquivos de IndexGenerationFiles, spec-locations.json e generation.json; se incluídos, devem formar geração v2 verificada cujo binding corresponda à árvore do próprio commit, não a inputs locais não commitados. Caso contrário, exclua-os desse commit e regenere em commit normal de índices. Uma regeneração entre A5b e o commit não invalida a publicação histórica retida. Conflitos de todos os índices derivados no merge são resolvidos por reconstrução, nunca escolhendo um lado como autoridade. Teste relocation-commit-with-unrelated-dirty-spec, index-regenerated-between-a5-and-commit e merge-two-relocation-branches-regenerates-indexes.
O novo close record já está no journal. Não permita código, lock/staging,
checkpoint transitório ou spec fora do plano. Um commit pode conter C0 e move
somente sob a prova de delta acima; o caso legacy é rename puro, sem recibo v1.

### Binding v2, manifesto derivado e branches

Antes de qualquer prepare, adote e verifique geração v2 com os inputs reais
vazios/ausentes. Specs-input/v2 cobre árvore ativa, árvore archive e journals
canônicos .pose/project/relocations/operations/*.jsonl, incluindo nomes/bytes/ausência.
Não cobre outputs de índice, descriptor ou snapshots de publicação. O lock
.pose/project/relocations/.project.lock é runtime derived-evidence excluído explicitamente;
staging é só o reconhecido pelo publisher, e entrada desconhecida não desaparece.
A primeira escrita C0/prepare (ou A1 legacy) já torna a geração stale. Somente o
produtor admitido pode prosseguir sobre seus outputs exatos sob a barreira; outro
caller não ganha permissão de usar uma geração stale.

A construção de A5 usa um provider candidato dos journals capturados, não o mapa
antigo pinado nem a snapshot de A5 que ainda não existe. Não chama closeout para
construir material de index; estado de publicação/acknowledgement é operacional e
não entra no payload ou input federated-material. A visão de construção do owner
não é autorização para readers/writers públicos ignorarem pending.

O mapa .pose/index/spec-locations.json é derived-index, oitavo arquivo da geração
v2; archive_completions é derivado deterministicamente dos journals complete
validados (a snapshot não é lida como input para construí-lo), sem autorizar
reexecução de moves ou revalidar paths históricos como se ainda fossem atuais.
Não há manifesto autoritativo CAS paralelo em .pose/project/relocations/locations.json.
A autoridade são os journals por operation_id e seus encadeamentos causais por
identidade. Cada item referencia o predecessor por id+digest. Rebuild é determinista:
duas branches que movem identidades diferentes comutam, mesmo com conflito textual
do arquivo derivado. Manifesto divergente dos journals é coverage loss/unavailable
até reconstrução, nunca override. Duas pontas divergentes de uma identidade são
relocation-identity-conflict; não escolha por timestamp. Reconcile exige
preview/digest/contexto, mantém ambos os journals e encaminha decisão material ao
owner. Teste os dois merges, incluindo manifesto bem formado mas semanticamente
errado e alias sem evento. Depois de resolvido o move, digest do evento é prova
da relocação, não proibição de uma emenda legítima posterior sob os gates originais.

### Barreira e dirty outputs

Todos os writers relevantes consultam a mesma barreira: close/start/new-spec,
archive/restore/migração, transfer e publicação de index. Ordem: project_ids
canônicos → barreira archive → locks lifecycle/transfer existentes → lock de
geração. Não roube por idade. Nenhuma operação independente inicia enquanto uma
anterior está pendente, inclusive A5 sem snapshot; isso não serializa os itens
internos do mesmo lote em operações separadas. A5 revalida ausência de intent
alheio. Exceção dirty-check só para output exato do produtor corrente com
journal/digests/posse válidos, não árvore inteira por prefixo. Após a operação,
commit os artefatos duráveis obrigatórios do whitelist antes do próximo lifecycle independente. Resume de A5 não
repete C0/moves e não precisa fingir que um commit Git é ponto de durabilidade.

### Fonte arquivada, clientes MCP e executores de outros workspaces

Mantenha uma matriz declarada com três classes: leitores/escritores da instância,
consumidores federados e executores/espelhos que leem workspaces de terceiros.
Cliente MCP também tem contrato próprio: legacy mantém all; v2 recebe default
ativo somente com negociação confirmada. Qualifique retrospectiva/gantt/métricas
do Conductor para evitar perda silenciosa de done.

Consumidor federado que fica no pin antigo conserva clone/layout naquele pin;
para adotar pin novo arquivado, qualifique motor, wrapper/MCP/espelho/CI antes.
Fonte não escreve nem avança pin de outro projeto. Deployment desconhecido ou
reader antigo de revisão nova bloqueia migração; a declaração do maintainer é
pré-condição, não algo que a fonte consegue provar por descoberta de diretórios.

O Harness Harne8 usa seu próprio SYNC.json/build e lê o workspace executado,
independentemente do pin desse workspace. O gate de adoção deve exigir executor
archive-aware e espelho sincronizado com paridade; readiness não pode pular alvo
unknown/not-found como warning legacy mesmo sem atomic-start. Teste alvo done
arquivado recusado e dependência arquivada resolvida. A correção do consumidor
tem autoridade no Harne8 e precisa de seu change set; nenhuma entrega no motor
é declarada como correção automática do executor. Não qualifique adoção em um
deployment que ainda executa reader antigo. Não prometa bloquear um binário
arbitrário fora do conjunto conhecido que o maintainer declarou.

### Claims, aliases e entradas não-spec

Preserve claims de Artifacts que nomeiam paths antigos usando a relocação
verificada por identidade/revisão/digest; não reescreva a claim original nem
considere qualquer rename como prova de remoção. Teste a claim da própria spec e
uma spec ativa que declara outra spec arquivada. Inventarie essas linhas
separadamente dos links Markdown.

Catalogue/v1 distingue README conhecido, sidecars válidos e assets de layouts
reconhecidos das identidades. Diretório candidato não reconhecido, erro de parse,
journal inválido pertinente e symlink que escapa têm perda explícita; não siga o
alvo fora do root. Alias A3/A4 só é deduplicado com evento location-committed do journal e digests verificados, projetados no mapa derivado,
usando a localização committed no eixo storage. Pending permanece visível como
operação/atenção mesmo quando done sai da lista ativa. Status não-done editado
manualmente dentro do archive é conflito, não reabertura executável.

### Eventos e seleção de lote

Todos os eventos usam envelope journal spec-relocation/v1, exceto o payload spec-closed com schema spec-close-record/v1; somente o writer com posse validada da operação pode anexar, em sequência causal.

| Evento | Fase | Campos obrigatórios além de operation_id/sequence/previous_digest | Writer |
|---|---|---|---|
| close-prepared | C0 antes de done | archive_required, identidade, committed_source_revision/path/blob, pre_close_digest, delta lifecycle planejado | close |
| spec-closed | C0 após lifecycle durável | identidade, contexto, source revision/path/blob, pre_close_digest, post_close_digest, delta exato, observações da decisão e referência ao prepare | close |
| migration-source-observed | A1 legacy | identidade, commit/path/blob done, contrato/evidência histórica observada, sem fechamento retrospectivo | migration |
| plan | A1 | itens ordenados, exclusões/motivos, preview_digest, destinos e predecessores | archive/restore/migration |
| plan-amended | recovery blocked-item | preview/digest antigo e novo, exclusões tipadas, motivo e contexto autorizado; preserve itens committed | owner após resolução autorizada |
| destination-published | A2 por item | identidade, destino, digest e confirmação durable/read-back | owner da relocação |
| location-committed | A3 por item | identidade, origem/destino, digests, predecessor causal | owner da relocação |
| source-removed | A4 por item | identidade, origem exata e digest removido | owner da relocação |
| complete | A4 após todos os itens | plano/digest e inventário final de itens | owner da relocação |

Preview cobre inclusões e exclusões tipadas no digest. Divergência de um item selecionado após A1 deixa blocked-item, sem truncar seleção ou A5 parcial. Preserve estado dos demais itens e exija resolução governada antes de resume. Journals e snapshots de publicação são tracked; lock/staging são ignorados. Teste clone limpo e lote com blocker histórico.

Saída de blocked-item: preview de amend com novo digest e autoridade/contexto validado permite excluir somente item ainda anterior a location-committed. Acrescente plan-amended causal com motivo e ambos os digests, preservando todos os eventos e itens já A3/A4. Item já committed não pode ser excluído nem revertido implicitamente; só pode ser concluído com os bytes aprovados ou receber reparação específica governada. Após amend validado, publique um A5 do lote residual; o excluído volta a candidato futuro. Teste blocked-item → amend → A5 sem reverter itens committed.

## Consequences

A visão de trabalho fica pequena, e o corpo de uma spec não precisa ser lido para
cada consulta sobre outra. A completude continua podendo exigir O(N) em metadados
por operação; a meta inicial é eliminar O(Q×N) de parse/cópia e não alegar O(1)
para qualquer verificação. Arquivar reduz a árvore ativa, mas o total de bytes do
repositório e de seu histórico Git não diminui por simples movimentação.

A migração tem custo: versão de localização histórica, recuperação de falhas,
qualificação de consumidores e compatibilidade de links e evidências. O ganho do
catálogo deve ser medido separadamente da reorganização de arquivos. A proposta
permanece Proposed até a decisão de adoção e a qualificação das specs; os defaults
e os arquivos dos projetos não são alterados por esta documentação.

## Falsifiers

Reavalie o desenho se uma identidade arquivada sumir de uma dependência, um
follow-up ou release; se um arquivo adulterado conservar aprovação; se uma
duplicata puder ser ocultada pela projeção; se o catálogo puder certificar
ausência com inventário parcial; ou se mover bytes sem mudar o compromisso exigir
reescrever bundles já selados. Use o teste de regressão existente ampliado para
fixar custo e equivalência, além dos testes negativos de cada spec.

