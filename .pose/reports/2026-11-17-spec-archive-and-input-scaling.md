# Arquivamento de specs e escala dos insumos POSE

Data: 2026-11-17. Estado: proposta e planejamento; features ainda não implementadas.

## Resultado da exploração

Recomende uma combinação de catálogo por identidade, leitura sob demanda, visão
ativa de descoberta e arquivo físico recuperável após close. Conserve specs done
na resolução das referências e no universo de governança. Acrescente índices por
escopo aos ledgers, cuja massa supera a dos textos de specs. Avalie compactação de
evidência em um incremento separado; terminalidade não autoriza apagar registros.

A ideia de uma pasta de archive atende a organização do trabalho. Para desempenho,
o principal alvo demonstrado é a repetição das leituras: filtrar uma lista já
parseada não elimina seu custo. Para correção, ocultar specs done de todos os
leitores quebra dependências e provas. A proposta preserva a intenção de uma visão
padrão pequena e explicita a exceção necessária: gates resolvem o histórico que
referenciam, sem depender de uma flag de listagem do usuário.

Esta exploração não aplica archive, não move o gitlink do Harne8 e não fecha specs
funcionais. A [ADR](../adr/2026-11-17-separate-active-spec-discovery-from-historical-artifact-resolution.md)
permanece Proposed. A implementação experimental prévia de CloseoutReviewsOwed
continua preservada e sem commit; nenhuma medida do binário limpo inclui esse diff.

## Proveniência e método

O motor dos comandos medidos foi compilado de clone limpo do commit
`0482cbc265c018799f6ba5b350337404ac5bab9e`. O inventário de código refere-se a essa
revisão; os 19 acréscimos locais em closeout_review_policy.go são identificados
separadamente. As contagens de coleções/status foram lidas no checkout vivo, em captura anterior à criação dos cinco novos drafts; não são um inventário canônico obtido do clone commitado. O Harne8 observado é `38360e4953c166023f29b73e1fdd5606a0b68104`, com
gitlink e clone de fonte em `1d235badaf52611ae609146c26a7fb212ae3a2e8`. O experimento
usa o motor atual diretamente; não é uma adoção desse motor pelo wrapper Harne8.

As execuções em clones removem POSE_ e HARNE8_ herdados, fixam LC_ALL=C e
LANGUAGE=C e, para MCP/federação, declaram apenas os roots explícitos dos clones.
Cada comando tem teto de 90 s; build tem 180 s. Timeout é observação censurada,
nunca aprovação nem estimativa da duração total. As operações pesadas são
sequenciais no harness; a task de pesquisa e outros processos da máquina podem
introduzir contenção. Uma amostra por cenário não qualifica ganho percentual de CI.

Compare duas configurações: baseline e movimento experimental dos arquivos flat
done para `.pose/archive/specs`. O experimento moveu 504 arquivos no clone do
pose-dist; ele deliberadamente não implementa um leitor de archive e não migra os
layouts folder/split nem seus amendment journals flat. Os journals deixados na árvore original não foram removidos ou migrados. Seu propósito é mostrar o que se perde, não qualificar a
feature. O index posterior pode concluir sobre um universo reduzido e incorreto.
Por isso não compare seu exit 0 com uma prova de equivalência. O hidden-done-check terminou em 7,579 s com exit 1; o baseline correspondente foi censurado em 90 s. Isso também não é ganho equivalente.

Preserve os dados e scripts na pasta
[spec-archive-study](spec-archive-study/). O arquivo de medições registra argv,
revisão, duração, timeout, código de saída e hashes/bytes dos canais; os logs
inteiros de MCP ficam no scratch local, sem publicação automática de diagnósticos.
Os testes sintéticos são exploratórios em cópia do módulo, não novos testes do
motor. Não alteraram código de produto no checkout principal.

## Inventário observado

Os números abaixo são contagens de arquivos regulares recursivos, sem seguir
symlinks; arquivos auxiliares também entram. A contagem textual de status não é
um contador oficial de identidades canônicas.

| Coleção | pose-dist: arquivos / bytes | Harne8: arquivos / bytes | Uso predominante |
|---|---:|---:|---|
| specs | 563 / 4.874.698 | 456 / 4.900.878 | Trabalho, contratos e histórico |
| roadmaps | 24 / 145.130 | 19 / 96.530 | Composição e marcos |
| review-bundles | 1.752 / 109.673.088 | 201 / 16.128.765 | Sujeitos selados |
| review-attestations | 1.671 / 10.317.671 | 203 / 1.278.833 | Juízos e assinaturas |
| review-runs | 402 / 108.973.644 | 0 / 0 | Tentativas e transcripts |
| results | 238 / 15.743.002 | 21 / 737.036 | Evidência de checks |
| changelogs | 494 / 432.307 | 207 / 94.510 | Entregas e releases |
| starts | 166 / 320.013 | 17 / 25.710 | Admissão de trabalho |
| transfers | 31 / 81.846 | 61 / 192.535 | Autoridade e recuperação |
| actions | 10 / 18.782 | 12 / 20.369 | Decisões pendentes e resolvidas |
| knowledge | 29 / 123.319 | 19 / 111.490 | Contexto reutilizável e arquivo |
| assessments | 8 / 29.975 | 36 / 73.811 | Completude e frescor |

Status textuais do pose-dist: 507 done, 22 draft, 3 abandoned. Harne8: 376 done,
24 in-progress, 20 superseded, 15 draft e 2 blocked. As specs são cerca de 4,9 MB;
os três ledgers de revisão somam cerca de 218 MiB. Mover specs não resolve sozinho
o tamanho da árvore, o parse dos ledgers ou os limites de snapshot.

## Evidência de custo e de correção

O experimento sintético com Files instrumentado mediu leituras de arquivo:

| Número de specs e consultas | GetSpec direto repetido | Snapshot compartilhado | ListSpecs filtrado, uma ativa |
|---:|---:|---:|---:|
| 1 | 2 | 2 | 1 |
| 8 | 72 | 16 | 8 |
| 32 | 1.056 | 64 | 32 |

Essa fixture demonstra repetição quadrática no caminho direto e custo linear de
filtrar só depois da leitura. Não demonstra que toda chamada real segue esse
caminho nem que uma auditoria completa pode ser O(1). A auditoria do inventário
continua necessária para provar ausência e detectar duplicatas/adulteração.

No segundo caso sintético, mover uma spec done fez GetSpec retornar not found e
reduziu os follow-ups de 1 para 0, com zero coverage losses reportadas pelo leitor
atual. Criar duas cópias no layout reconhecido produziu conflito de identidade.
Portanto, não mantenha uma cópia executável como fallback de compatibilidade.

O perfil histórico de doctor2, capturado em 300 s sobre o Harne8 com o experimento
de operação compartilhada, contém 384,29 s de CPU amostrada: GetSpec 210,95 s,
ListSpecs 209,12 s, listSpecs 206,88 s e federatedOwnershipConflicts 124,86 s
cumulativos. Tempos cumulativos sobrepõem-se e não devem ser somados. Esses dados
não são uma medição do arquivo novo nem do binário limpo desta investigação.

As medições novas e seus limites estão na [tabela de resultados](spec-archive-study/measurements.md). O
baseline pose-dist fez doctor em 1,015 s, closeout-check em 20,109 s e review-check
em 17,493 s; check --strict e index excederam 90 s. Ocultar done fez closeout e
review falharem em cerca de 0,064 s por ausência da spec, e fez doctor mudar de
exit 0 para exit 1. Isso é perda de funcionalidade, não aceleração equivalente.

O MCP é medido como processo frio stdio com uma chamada real a
pose_closeout_state. O código de saída do servidor não é o verdict da chamada:
no cenário oculto o processo sai 0 mas o resultado MCP contém isError=true. Compare sempre
result/error, terminalidade, identidade e blockers. Os valores do Harne8 devem ser
interpretados com seus pins e roots explícitos; os timeouts de 90 s não reproduzem
o tempo total histórico de 40 minutos nem o refutam. No Harne8, o MCP mudou de 53,761 s para 36,678 s, mas acrescentou o blocker governance-read-view-unknown; ambos retornaram terminal=false. Os dois doctors foram censurados em 90 s. A ausência de equivalência proíbe declarar speedup.

## Consumidores e necessidade de histórico

### Cobertura do inventário e método de busca

Preserve o [inventário original de chamadas](spec-archive-study/inventory.tsv), com
321 registros de APIs/scanners e classificação conservadora, como evidência da
primeira passagem. A revisão Opus F1 identificou lacunas em literais e consumidores
externos. O [inventário expandido](spec-archive-study/inventory-expanded.tsv)
acrescenta 4.713 linhas candidatas dos dois projetos: leitores, writers, bindings,
scaffolds, scripts, testes, wrappers, hooks, CI e espelho. O
[mapa de links](spec-archive-study/spec-links.tsv) registra 196 alvos para preservar. O inventário spec-path-claims.tsv registra
677 menções candidatas a paths de specs em seções Artifacts, inclusive claims
sobre o próprio arquivo e referências de outras specs; não é substituto do parser
autoritativo de claims.

O [gerador](spec-archive-study/build-inventory.py) parte de git ls-files de cada
projeto, lê o conteúdo corrente de 2.021 arquivos textuais do motor e 1.480 do
Harne8, e procura tanto APIs nomeadas quanto literais de coleção, inclusive
`".pose", "specs"`, specsDir, WalkDir/Stat, normalizadores de path e os bindings
de deployment. Inclui tests/, scripts/, .github/, .agents/ e scaffold/dist/**;
o espelho harness é inventariado no Harne8 e o submódulo é tratado separadamente.
Documentos históricos de specs/ADRs entram como links, não como leitores runtime.
Exclui evidência gerada/privada, vendor, node_modules, binários, symlinks e arquivos
maiores que 2 MiB; os hashes e contagens dos inputs estão no metadata JSON.
O metadata registra explicitamente working tree sujo e hash do diff de cada
projeto; HEAD não é anunciado como snapshot limpo desse conteúdo. Os drafts novos
ainda não rastreados não são consumidores de produção nesse scan.

São candidatos textuais e não 4.713 funções independentes ou prova de reachability.
Mantenha seleção completa quando o contexto não prova uma seleção menor; não use
matches de comentários como autorização para reduzir um gate. Wrappers e código
espelhado podem aparecer mais de uma vez. Computação dinâmica de paths e engines
instalados fora dos repositórios exigem declaração adicional de deployment; a fonte
não consegue descobrir todos os consumidores do mundo. O gate de adoção física
exige qualificar esse conjunto declarado e recusa os desconhecidos.

A verificação de cobertura inclui todos os pontos omitidos na rodada 1:
index_generation.go:921, normalizeSpecPath em delivery_integrity.go:597,
insights.go:504, recurrence_effect.go:143, semantic_suggest.go:100 e o writer
remediation_lineage.go:159. Também inclui os cinco scripts de instalação/jornada
citados pelo Opus e os scripts pose-cli-local, pose-hook, pose-mcp-local,
sync-pose-sources e o workflow CI do Harne8. `missing_review_r1_consumers=[]` prova cobertura por arquivo. O novo
missing_review_r1_locations=[] confere as seis ocorrências Go por path:linha
exatos e a presença do teste .mjs omitido. Isso não prova a completude de
deployments externos desconhecidos.
Regenere e revise o inventário ao implementar; novos consumidores devem declarar
universo, frescor e política de erro antes de a otimização alcançá-los.

Os seguintes contratos foram inspecionados diretamente:

| Ponto no motor | Seleção necessária | Motivo |
|---|---|---|
| spec.go:160 GetSpec | lookup por identidade, inclusive done | Hoje chama ListSpecs antes da leitura completa |
| spec.go:327 listSpecs | catálogo completo com perdas explícitas no contrato novo | Filtro ocorre depois da leitura; hoje erros de parse são descartados em :378, então não é oráculo de ausência completa |
| spec.go:227 VisitSpecs | todas ou closure declarada | Chamadores de integridade precisam do conteúdo; follow-ups têm scanner próprio |
| artifact_ref.go:117,132 | catálogo por projeto + lookup | Já existe WithSpecSnapshots, mas precisa de binding/vida da operação corretos |
| federated_acceptance.go:542,882 | membros dos roadmaps ativos, mesmo done | Ownership não pode esquecer membros terminais nem outros projetos |
| federated_acceptance.go:562,633,768 | fonte pontual e prova atual | Done sem aprovação e evidência não é aceitação |
| roadmaps.go:102,184 | status dos membros, inclusive done | Terminalidade dos marcos e exceções históricas dependem deles |
| review_bundle.go:620,649 | spec por identidade e path de lifecycle | Sujeito semântico separa seções operacionais; path ainda participa dos inputs |
| review_bundle.go:1181 | classificação dos caminhos de specs | Novo archive exige classificação explícita nos checks de integridade |
| review_bundle.go:2545,2673,3339 | índice por scope/bundle + história pertinente | CurrentReviewBundle e atestações percorrem ledgers; rejeições continuam necessárias |
| review_bundle.go:4737 | lookup por identidade e caminho em cada revisão | externalCommitmentUnchanged consulta revisão antiga usando localização atual |
| spec_transfer.go:582 | todas as localizações da mesma identidade | Hoje compara filename e ignora slug do frontmatter: lacuna preexistente, a corrigir/qualificar antes da migração |
| index_generation.go:921 | binding das duas árvores e relocation journal | Hoje só .pose/specs está ligado à geração; archive exige specs-input/v2 |
| delivery_integrity.go:597 | normalização por identidade e relocação verificada | .pose/archive/specs não é prefixo conhecido hoje |
| cli/insights.go:504, recurrence_effect.go:143, semantic_suggest.go:100 | scans/lookups e registro | Caminhos diretos devem migrar para o catálogo ou manter consulta histórica explícita |
| followup_candidates.go:60 | todas, inclusive done | Follow-ups de uma entrega concluída continuam sendo backlog |
| review_operation_view.go:321,356 | catálogo auditado por operação | Já captura mapa de slugs e limita retenção; fallback não é cache universal |
| closeout_review_policy.go:864 | escopos que devem juízo + closure referenciada | O experimento agrupa consultas, mas os resolvers externos ainda precisam compartilhar corretamente |

Requisitos por cenário: use só ativas para apresentação de próximas demandas e
triagem de trabalho. Use lookup por identidade para context, xref, remediates,
supersedes e comandos que já nomeiam uma spec. Use completo/agregado auditado para
atribuição Git, delivery-integrity, Reverse/claims, history-check, release,
follow-ups, métricas históricas, knowledge usage e ownership. Assessments e
tech-debt podem filtrar trabalho ativo para diagnóstico, mas referências a uma
remediação terminal precisam resolver e provar cobertura. Attention não pode
ocultar uma action ou follow-up só porque a spec de origem foi arquivada.

## Opções de desenho

| Opção | Benefício | Limite e custo |
|---|---|---|
| Move done e ignora histórico por default em todo o core | Pasta pequena; lista curta | Quebra lookup, follow-ups e gates; rejeitada na forma literal |
| Mantém arquivos e manifesta só ativos | Migração física evitável; UX rápida | Manifesto precisa frescor e prova de completude; árvore permanece grande |
| Catálogo por identidade + leitura sob demanda | Remove parse repetido; serve CLI standalone e MCP | Inventário/auditoria ainda custam; cache precisa limites e isolamento |
| Arquivo físico + catálogo e histórico de localização | Atende UX e organização com referências estáveis | Exige migração, journal, compatibilidade, prova histórica e links |
| Índice de ledgers por scope/ID | Ataca os grandes payloads repetidos | Deve preservar rejeições, perdas de cobertura e completude |
| Pacotes de evidência histórica | Pode reduzir número de arquivos e bytes no checkout | Requer acesso transparente, limites de expansão e witnesses; não reduz Git antigo automaticamente |

A combinação proposta começa pelo catálogo e pela descoberta ativa; entrega o
arquivo físico depois de leitores e evidências qualificados. A etapa de arquivo
não pode ser considerada concluída só porque o catálogo anterior ficou rápido.

## Contrato proposto e migração

Identifique a spec por projeto/kind/slug e resolva localização por revisão.
Armazenamento arquivado não é novo status de negócio: done continua done. Inicialmente
apenas done é elegível para movimentação automática. Superseded e abandoned ficam
fora da projeção ativa, mas a extensão de sua movimentação requer decisão própria.

Use dois eixos explícitos: --visibility active|all|historical e --storage
any|tree|archived, com strings MCP iguais. O default CLI sem flags é active/any; em
MCP só vale com discovery_contract=spec-discovery/v2 negociado e reconhecido.
Chamadas MCP legadas mantêm universo completo, filtro de status e shape atual;
retrospectiva, gantt e métricas do Conductor não podem perder done em silêncio.
Campo novo sem acknowledgement não é negociação. ListSpecs interno sem seleção
continua completo. A CLI infere historical de --status terminal, all de status
mistos e, sem status/visibility, all de --recent/--since (storage archived infere
historical antes disso). Components só filtra. Janela, sort e limite mantêm a
semântica atual sobre a projeção selecionada. --json continua array; --envelope
é opt-in. Incomplete coverage é erro no contrato JSON/legado, não sucesso parcial.
Documente o default sem flags como mudança pública e preserve os usos históricos
documentados, com testes e atualização dos scaffolds/docs-site. A
[matriz normativa](../specs/2026-11-17-pose-spec-discovery-selects-active-work.md)
define os nove quadrantes, a interseção de --status e os erros de conflito.
Na CLI, histórico é selecionado por --visibility explícito ou inferido de --status terminal/misto, --storage archived ou --recent/--since, conforme a precedência definida nesta proposta; no MCP v2 aplica-se a mesma inferência quando visibility é omitida; storage=archived descreve somente
localização física. Uma done legacy aparece como histórica com storage=tree,
enquanto superseded/abandoned não se tornam arquivadas só porque saíram da visão
ativa. Retire os aliases ambíguos --include-archived/--archived-only da proposta.

A resposta declara seleção, cobertura e base das contagens. Catálogo parcial
não certifica totais/excluídos ou ausência de identidade. Um gate trata perdas não
atribuídas como unknown; discovery pode mostrar parcial com aviso. Essa correção
do continue silencioso atual é mudança explícita de erro: equivalência exata é
exigida nos casos válidos, com perdas adicionais esperadas nos casos engolidos.
Um cursor v2 inclui seleção normalizada, filtros, sort, contexto e geração. Antes
de archive, estenda o binding specs-input/v2 para as duas árvores e o journal,
inclusive nomes, bytes e ausência. Uma alteração com mtime/tamanho preservados
deve deixar a geração stale e recusar cursor histórico. Descritores v1 continuam
verificados segundo seu contrato antigo; não passam a certificar archive.

Adote o archive explicitamente por instância e, depois da adoção, integre a
movimentação ao close. A adoção primeiro publica geração v2 verificada, antes de
qualquer prepare; uma geração v1 não habilita archive. A ADR fixa C0/A1–A5: C0
valida o close e publica close-prepared/archive_required antes de done; depois
da publicação durável do lifecycle, grava o novo evento spec-closed com schema spec-close-record/v1
no journal. O motor atual não tem recibo de close por spec. A1 prepara o move; A2 publica destino completo mantendo fonte; A3 comita
por CAS o evento de localização no journal; A4 limpa fontes verificadas e encerra o journal; A5 publica a geração final e retém sua snapshot imutável depois de estabilizar os inputs. Não inclua a identidade futura da geração no journal que ela própria digere.
Durabilidade é filesystem confirmada, não Git commit. Não existe commit Git
automático. Falha depois de C0 mantém done e expõe archive-pending; a partir do primeiro prepare a geração já está stale; antes de A3,
gates não certificam ausência; depois de A3, falha de limpeza mantém o path novo e
o erro operacional. Teste todas as fronteiras, sem fingir transação multi-arquivo.

O close automático é operação de um item; a migração legacy usa um lote de M
identidades, um plano/digest e um journal com estados por item. A2–A4 são por item,
com retomada idempotente; A5 é único por lote, evitando M digestagens globais e M
commits. Migração storage não reexecuta C0: sua âncora é o commit/blob já done e
as evidências históricas aplicáveis, sem exigir recibo/checkpoint inexistente ou
inventar data de close/approval. Teste uma done legacy sem qualquer close record.

A5 só anuncia resolved após reter o descriptor publicado/verificado com o digest
do journal complete em .pose/indexes/relocation-publications/<generation-id>.json.
É output imutável, não input, e fica fora da poda normal de generations. Uma
edição posterior pode tornar a geração atual stale sem reabrir a operação antiga.
Uma falha de retenção continua pendente; resume verifica a publicação live ou
publica outra geração, sem fabricar prova antiga. Não use a snapshot histórica
para declarar conteúdo novo aprovado ou índice atual fresco.

O mapa .pose/indexes/spec-locations.json é oitavo output derivado de journals
causais por identidade, não um manifesto autoritativo CAS independente. Rebuild
une operações de identidades diferentes de branches/worktrees e recusa pontas
divergentes da mesma identidade. Um merge textual limpo não autoriza aliases;
manifesto divergente é loss/unavailable. O mapa é excluído de seus próprios inputs.
O builder usa os journals capturados, sem depender da snapshot de A5 ainda
inexistente nem perguntar closeout para construir index.

Ofereça preview/apply/resume/status/restore na superfície de manutenção. Preview
deve enumerar paths, IDs, revisões, digests, layouts e consumidores. Apply exige
digest fresco e autorização do projeto. Guarde os bytes e assets da spec e um
mapa de localização histórico; não use git log --follow como definição de identidade.
A atribuição por POSE-Spec e os change sets continuam observáveis. Registre o
rename de migração ou close automático em seu change set operacional verificado, com POSE-Relocation: <operation-id>; não coatribua os moves via POSE-Spec nem aceite o marcador sem journal/digests. O commit só pode guardar C0 com prova dos blobs pre-close e post-close e do delta exato de lifecycle: status/completed_at em frontmatter flat/folder ou blobs autorizados de STATUS.md em split; parent pré-C0 não é rename byte-idêntico. Um parent já post-C0 usa rename puro. Nenhum outro delta, alteração de implementação ou do compromisso é admitido. Não altere claims de specs antigas
para ocultar movimentos e não trate os 19 erros antigos como resolvidos pelo archive.

Em bundles antigos, conserve o path e a revisão selados. O resolver histórico
precisa encontrar o blob/section naquele commit, mesmo que hoje esteja arquivado;
digests são comparados segundo a versão selada. A prova entre pins deve comparar
o compromisso da mesma identidade, e recusar mudança semântica ou evidência
ausente. Não basta normalizar caminhos e declarar todos os digests equivalentes.
Transferências continuam usando sua própria autoridade, preview e journals.
Inclua os amendment journals: seu caminho hoje deriva do path da spec em
amendments.go:78/86. Seus readers usam os.Stat/os.Open e precisam passar a observar o mesmo binding/auditoria ou declarar leitura externa ao catálogo. Mover apenas o Markdown flat pode deixar o journal para trás e
fazer a história parecer ausente. O frontmatter pode sobrescrever o slug derivado
do filename, portanto lookup por nome de arquivo não prova unicidade.

Claims sobre paths antigos também são consumidores: existência e ação devem
resolver pela relocação verificada, sem editar claims antigas. Teste a claim da
própria spec e a claim de uma spec ativa sobre outra arquivada.

Preserve links: resolva referências lógicas no site/gerador e inventarie links
relativos em Markdown, assets e ferramentas externas. Atualize referências que
apontem para a árvore movida ou mantenha redirects de link explicitamente não
executáveis; não deixe duas specs canônicas. A migração precisa provar que os
layouts flat, folder, dated e split continuam equivalentes.

No pose-dist, comece com preview e migração em clone, incluindo seus 507 done
textuais e os 504 arquivos flat elegíveis observados. Descubra os layouts reais
antes de formar o plano; não use contagem textual como lista de migração. No
Harne8, qualifique em clone fixado no gitlink e com confiança federada explícita,
preservando as seções da instância, wrapper e espelho. Consumidor em pin antigo deve conservar o clone naquele pin; reader que adota a revisão nova arquivada deve estar qualificado antes de avançar confiança/gitlink. A fonte exige uma matriz declarada de deployments/consumidores e recusa desconhecidos; não escreve nem avança pins de outro projeto. Só aplique nos projetos
reais depois da entrega funcional, revisão e adoção correspondentes. Não existe
transação simultânea obrigatória entre os dois projetos. A matriz deve incluir
executores de workspaces de terceiros: o Harness lê com a versão de seu próprio
espelho (SYNC.json/build), e a readiness atual pode pular not-found como warning
legacy. A adoção de qualquer workspace executado exige espelho archive-aware,
paridade e fail-closed para unknown, inclusive sem atomic-start. Alvo done
arquivado deve permanecer recusado. Essa correção pertence ao Harne8, com sua
autoridade e change set; a entrega no pose-dist não a fabrica por espelhamento.

Um engine antigo pode simplesmente ignorar a pasta e a policy nova. Um marcador
desconhecido não muda retroativamente esse código. Portanto, a migração física
fica bloqueada até qualificar e atualizar os readers/writers usados, incluindo
CLI global, hooks, MCP, CI e consumidores federados. Verifique os erros de
schema/versão que cada binário realmente aplica; não anuncie compatibilidade com
legados que não a implementam. Antes disso, mantenha layout antigo e use o ganho
de catálogo/projeção sem movimentação física.

## Aplicação a outras coleções

| Coleção | Política proposta |
|---|---|
| roadmaps/milestones | Projeção ativa e lookup histórico; não ocultar predecessores ou recibos. Archive físico posterior, sem aplicar automaticamente o contrato de specs |
| bundles/attestations/runs | Índices por escopo primeiro; eventual pacote completo e verificável, sem apagar rejeições, witnesses ou transcripts exigidos |
| results | Leitura pontual do results_path e evidência selada; indexar por run/check. Não varrer nem apagar arbitrariamente toda a pasta |
| changelogs/releases | Manter contrato de cortes e archives existentes; consulta por versão e índice. Não usar o archive de specs para mudar release publicada |
| starts | Lookup por spec; preservar prova de admissão e recuperação. Não remover só porque done |
| transfers | Journal/redirect/archive existente é autoridade de recuperação; pendentes devem permanecer visíveis e conflitos não podem desaparecer |
| actions | Mostrar abertas por padrão; histórico resolvido consultável. Action não termina por arquivar sua spec |
| knowledge | Reutilizar archive/TTL/housekeeping já existentes, separando contexto expirável de decisão e evidência duráveis |
| assessments | Reutilizar discover --if-stale e estado por conteúdo; histórico por revisão. Nunca apresentar assessment velho como evidência atual |
| indexes/generations | Já têm descriptor, CAS e retenção própria; catálogo novo deve integrar esse contrato, sem publicar generation.json divergente |

Retenção de evidência permanece sem expiração automática. Copiar para uma pasta
archive não poupa bytes de árvore; comprimir não remove o histórico Git. Uma
política de deleção ou prune seria decisão adicional do maintainer, fora desta
proposta. A spec de packs começa sem deleção de originais.

## Plano de specs e testes

Crie os seguintes drafts de autoridade no pose-dist, com requisitos EARS, riscos,
artefatos pretendidos e critérios de teste. Não marque os testes futuros como
executados e não mova esses drafts para done por terem passado no lint.

1. Reutilize primeiro a [regressão de tempo e saída](../specs/2026-11-10-pose-review-check-time-and-output-regression-test.md), com a dependência original. O harness usa as capturas já entregues e protege o catálogo antes de sua implementação; R6 foi retirado para os gates próprios de archive/ledger.
2. [Catálogo por identidade](../specs/2026-11-17-pose-spec-catalogue-indexed-by-identity.md):
   uma captura por projeto/operação, lookup de corpo e duplicatas auditadas;
   prova negativa por custo, alteração de inputs, roots e cópia de resultado.
3. [Descoberta ativa](../specs/2026-11-17-pose-spec-discovery-selects-active-work.md):
   default CLI e MCP v2 negociado, compatibilidade MCP legada, flags históricas, cursores e consumidores;
   prove que gates, follow-ups e marcos continuam enxergando done.
4. [Arquivo e localização histórica](../specs/2026-11-17-pose-spec-archive-preserves-reference-history.md):
   close automático adotado, migração, restore, interrupção, pins, links e layouts;
   prove before/after em clones, adulteração continua bloqueando.
5. [Índice de ledgers](../specs/2026-11-17-pose-governance-ledgers-indexed-by-scope.md):
   em paralelo após catálogo; preserve o disclosure completo e as rejeições.
6. [Packs verificáveis](../specs/2026-11-17-pose-review-evidence-packs-preserve-witnesses.md):
   depois dos leitores de ledger qualificados, independente de mover specs e condicionado à decisão de armazenamento;
   round-trip, witnesses, falta de transcript e limites de expansão.
O draft de regressão preserva R1–R3. Seus casos de custo/semântica não dependem do programa inteiro; archive e índice de ledgers carregam seus próprios testes before/after, sem criar ciclo de dependências.

As specs já abertas de runtime-memo-hits-and-git-config-key,
checks-route-to-the-runtime-by-default e governance-git-reads-batched-by-commit
continuam com seus escopos: métricas e chave de memo, roteamento opt-in/default e
equivalência de git log. Não as abandone nem declare cobertas só porque este plano
existe. A retroactive-attribution-record continua sendo o caminho para os erros de
atribuição antigos; mover specs não é correção da proveniência.


### Reuso e baseline já com memo

As entregas done pose-review-ledger-is-read-once-per-operation,
pose-federated-source-proof-is-computed-once-per-operation e
pose-index-material-is-kept-per-repository-state permanecem como fundações.
O primeiro evita repetir computação do mesmo filtro, o segundo prova uma
dependência por identidade/pin e o terceiro só reusa material depois de replay do
fecho completo. Um índice persistente não pode alegar que elimina esse replay.

A [linha de base instrumentada](spec-archive-study/ledger-current-memo-baseline.txt)
usa o motor atual, com memo, em cópia descartável de 0482cbc2. Para um registro de
attestation e K=1,8,32 filtros distintos, consultados duas vezes, houve 1,8,32
decodificações de cabeçalho. A segunda consulta idêntica não acrescentou parse,
mas cada filtro distinto voltou a decodificar o registro. Isso mede decodificações
no fixture, não disco físico, latência de produção ou ganho entre operações.
O contador inserido e o teste estão preservados em .txt; nenhuma instrumentação
entrou no código de produto. O índice novo tem alvo por captura: um parse de cada
cabeçalho, mais verificação dos payloads selecionados, com auditoria cobrada à parte.
O [baseline escalado](spec-archive-study/ledger-current-memo-scaled.txt) amplia
N para 1, 8 e 32 atestações válidas, produzidas pelo writer nativo, e K para
1, 8 e 32 filtros distintos consultados duas vezes. Com N=32/K=32, são 1.024
decodes, não 32: a amostra agora distingue N×K de K. A seleção dos filtros é
vazia e todos os registros são canonicamente legíveis; isso isola o parse de
cabeçalhos, sem alegar custo de uma verificação de payload selecionado.

Antes do start do ledger, complete o baseline ampliado de copies/bytes e do caso
real com memo; sem benefício adicional demonstrado, não acrescente persistência.

## Decisões que pertencem ao maintainer

- Aprovar o desenho proposto ou escolher só catálogo/projeção. Recomende catálogo
  primeiro e arquivo físico depois: a entrega física continua explicitamente no plano.
- Decidir a adoção em cada instância após a qualificação. Recomende não migrar o
  checkout de desenvolvimento durante a pesquisa e não antecipar o pin do Harne8.
- Escolher se superseded/abandoned também serão fisicamente movidas. Recomende
  começar apenas com done; os outros estados já saem da visão ativa.
- Escolher armazenamento de evidência histórica. Recomende índices antes de packs,
  sem TTL e sem deleção; qualquer remoção exige autorização específica futura.
- Fixar orçamento de latência real de doctor/MCP após o baseline completo e o
  corpus estável. Recomende gates determinísticos de custo e equivalência desde
  já; não escolha um percentual com base em uma única amostra sob contenção.

Essas escolhas não bloqueiam a criação dos drafts nem a revisão desta proposta;
bloqueiam a adoção/implementação da respectiva mudança de contrato. Nenhuma delas
foi respondida em nome do maintainer.

## Validação da fase de planejamento

Registre no resumo de validação os lints atuais, a revisão Opus via pose delegate
e seus achados. Uma execução task de pesquisa/revisão editorial não é attestation
de implementação, não satisfaz um gate de entrega e não fecha estas specs.
Os checks funcionais, testes de migração e contratos novos permanecem futuros.
O check --strict completo da origem não foi certificado por uma execução censurada.
Preserve o resultado como limitação e não enfraqueça a matriz para tornar o estudo verde.

### Rodada Opus 1 e reavaliação

O [parecer original](spec-archive-study/opus-r1.md), run
trn-ccab58d4555f852c (attempt tat-b7d54bc94f3b236130ea9d8c3e453317), é
changes-requested sobre planejamento. Não é attestation de implementação.
A [disposição dos achados](spec-archive-study/opus-findings-disposition.md)
registra o que mudou e o que ainda depende de qualificação antes do start.
O ready-check verde só prova estrutura: não aprova ADR Proposed nem transforma
requisitos planejados em entrega ou qualifica automaticamente migração/formatos.

### Rodada Opus 2

O parecer opus-r2.md (run trn-20466a2bd2d97216) preserva changes-requested e
confirma a maior parte das correções F1–F15. A resposta opus-r2-disposition.md
trata N1–N13: clientes MCP legados, executores/espelhos, prova do delta lifecycle,
claims de paths, bootstrap v2, paths/classes de journal e coordenação/recovery.
Não trate a resposta do autor como nova aprovação independente.

### Rodada Opus 3

O parecer opus-r3.md, run trn-e8d1089ec4351214, confirma os highs N1–N3 corrigidos
e mantém changes-requested por H1 e M1–M5. A disposição opus-r3-disposition.md
registra a correção da premissa de recibos de spec, lote com um A5, snapshot de
publicação histórica, manifesto derivado, compatibilidade dos filtros CLI e
provider tree sem ciclo catalogue↔archive. A aprovação independente da revisão
seguinte não é presumida por esta resposta do autor.

### Rodadas Opus 4 e 5

Os pareceres opus-r4.md e opus-r5.md e suas disposições estão preservados no estudo. A rodada 4 revisou o snapshot r4-clean; a 5 confirmou os oito hashes de planning-subject-r5.json. M-a/M-b ficaram corrigidos na rodada 5. Restou N-1 (regra MCP contraditória), corrigido pela mesma inferência CLI/v2, além de esclarecimentos de eventos, ignore por instância e seção de testes. A resposta autoral não presume aprovação independente; consulte o registro final de validação.
