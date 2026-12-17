# O que vale conservar em `.pose/`

**Levantamento de 17/12/2026 · POSE em `pose-dist` · `main` em `e049d2984cc57ad6fa342b13b9ed8b45cf4e5c83`**

A pergunta é se uma spec antiga e fechada ainda precisa de tudo o que produziu. **Hoje o motor exige parte substancial dessa história para continuar reconhecendo a revisão.** Há resíduos, mas eliminá-los teria pouco efeito no volume. A maior oportunidade está na forma de armazenar e consultar as provas.

Este levantamento separa o contrato em vigor, as observações do checkout e as opções para decisão. Não aprova mudança de retenção. O escopo é somente a instância do motor, não a instância do Harne8 na raiz do repositório pai. Datas relativas têm como referência 17/12/2026. MB e GB são decimais.

## 1. O que muda a decisão

| Pergunta | Resultado | Implicação |
|---|---|---|
| A árvore cresceu? | O conteúdo versionado passou de 273,5 MB em 17/11 para 1.217,0 MB em 17/12. | O crescimento é real, inclusive para um checkout limpo. |
| São as specs? | 687 specs, das quais 601 concluídas. A pasta inteira, com emendas, mede 6,48 MB. | Arquivar specs melhora a navegação. Mover arquivos dentro da mesma árvore não reduz os bytes. |
| São investigações? | Dois relatórios em `execution/investigations`, 6.108 bytes. Um é artefato declarado. | Não vale criar expurgo automático para resolver o volume dessa classe. |
| Onde está a massa? | `evidence/` concentra 1.157,28 MB, 95,1% dos bytes versionados. | Começar pelos transcripts e pelos bundles de revisão. |
| Um corte de 90 dias resolve? | Só 9,64 MB em `evidence/spec` pertencem a specs fechadas há pelo menos 90 dias. | Mesmo uma remoção integral hipotética e incompatível com o contrato pouparia menos de 1% do checkout. |
| Existem sobras concretas? | Dois checkpoints obsoletos em termos operacionais, 978 bytes. O housekeeping lista 130 relatórios antigos, 342.133 bytes. | Tratar separadamente limpeza de estado, organização e redução de volume. |
| É possível preservar a prova com menos bytes? | Compressão independente dos 13.500 arquivos de evidência, com recuperação exata em memória, somou 195,94 MB. | A redução bruta de 83,1% justifica testar o draft de pacotes. Ela não é uma economia já disponível. |

**Prioridade sugerida.** Manter o rigor dos verificadores. Dar ao usuário uma visão curta do trabalho ativo. Qualificar uma representação compacta e reversível da evidência, inclusive recente. Reservar expurgo para dados comprovadamente descartáveis.

## 2. A velocidade do acúmulo

Medi os arquivos sob `.pose` na árvore Git de cada revisão, sem depender da data de modificação do checkout. A migração de layout torna essa data enganosa. As revisões são as últimas na primeira linha de ancestralidade de `HEAD` até o fim de cada dia em Recife.

| Data de corte | Revisão | Arquivos | MB versionados |
|---|---|---:|---:|
| 31/07 | `890ba6ec5` | 165 | 0,56 |
| 31/08 | `b5ceb20a9` | 1.904 | 18,99 |
| 30/09 | `d0305063b` | 3.951 | 70,25 |
| 31/10 | `f9857da38` | 5.440 | 120,87 |
| 17/11 | `fbae636a0` | 7.060 | 273,50 |
| 30/11 | `c89faa5b5` | 8.445 | 408,31 |
| 10/12 | `7125dd994` | 14.268 | 853,96 |
| 15/12 | `2fefe0c40` | 19.059 | 1.216,59 |
| 17/12 | `e049d2984` | 19.181 | 1.217,00 |

Os 30 dias mais recentes acrescentaram 943,50 MB líquidos. Não extrapolaria esse intervalo como taxa anual. O período inclui forte adoção de revisão delegada. Os runs presentes vão de 06/11 a 15/12. Foram 265 iniciados em novembro e 1.040 em dezembro. Seus diretórios ocupam, respectivamente, 217,12 e 587,26 MB, sem contar os bundles pais.

### Há dois custos diferentes no Git

- **Checkout atual.** Os 19.181 arquivos versionados ocupam 1.217.000.746 bytes lógicos. Somando 43 arquivos locais, são 19.224 arquivos, 1.240.927.996 bytes e 12.115 diretórios, incluindo a própria raiz. Não contei blocos alocados ou metadados de diretório. Só `evidence/` contém 10.688 subdiretórios.
- **Histórico.** O índice `delivery-integrity.json` atual mede 20.724.931 bytes. Um recorte Git pelos seus dois caminhos, antigo e novo, encontrou 2.050 blobs distintos. Somados sem compressão dão 22,43 GB. A representação local indicada por `git cat-file` somou cerca de 1,15 GB. Um pacote experimental só desses blobs, gerado em fluxo com `git pack-objects --stdout`, mediu 41,98 MB. Armazenamento local, bytes lógicos e transferência de um clone completo têm custos diferentes. O ensaio não mediu o tráfego de rede nem alterou os packs do repositório.
- **Consequência.** Apagar do último commit não apaga o histórico. Investigar em separado o custo de republicar o índice inteiro e a frequência de mudanças. A spec concluída `pose-delivery-integrity-index-compaction` já tratou uma explosão combinatória anterior. Nada aqui justifica reescrever o Git ou deixar de publicar uma geração exigida pelos leitores.

## 3. Onde o espaço é consumido

| Família | Arquivos no disco | MB | Leitura |
|---|---:|---:|---|
| `evidence/` | 13.500 | 1.157,280 | História de revisão e de verificação |
| `index/` | 16 | 47,622 | 9 versionados e 7 da geração local |
| `delivery/` | 523 | 16,948 | Resultados, manifestos e publicações |
| `knowledge/` | 606 | 9,534 | Mistura memória com validade, estado e séries históricas |
| `project/` | 1.593 | 7,759 | Intenção, decisões, mudanças e localização histórica |
| `execution/` | 2.854 | 1,427 | Muito arquivo pequeno, inclusive provas de tentativas |
| `governance/` | 48 | 0,216 | Entradas operacionais |
| `review-private/` | 35 | 0,121 | Local e ignorado. Só metadados de arquivos foram inventariados |
| Raiz, arquivos diretos | 49 | 0,021 | Cinco arquivos fixos e 44 barreiras do layout anterior, mantidas conforme decisão do mantenedor |

### 3.1 Anatomia das revisões

Os números abaixo incluem specs, milestones e roadmaps. São outra decomposição de `evidence/`, não um volume adicional.

| Tipo | Arquivos | MB atuais | MB no ensaio zlib | Utilidade |
|---|---:|---:|---:|---|
| `transcript` | 1.305 | 597,28 | 108,74 | O conteúdo preservado é comparado ao digest do run |
| `bundle.json` | 2.928 | 330,40 | 32,31 | Escopo, plano, insumos e evidências selados no momento do julgamento |
| `events.ndjson` | 1.304 | 110,57 | 28,13 | Eventos normalizados vinculados pelo digest do registro, quando declarado |
| `record.json` | 1.305 | 94,88 | 19,63 | Resultado, proveniência, política e identidade do run |
| Atestações dentro dos bundles | 2.558 | 20,32 | 5,18 | 1.840 aprovações e 718 pedidos de mudança |
| Triagens | 545 | 1,46 | 0,51 | Destino dado aos achados |
| Provas assinadas | 995 | 1,20 | 0,73 | Autoridade e autenticidade |
| Conclusões | 1.082 | 0,49 | 0,32 | 986 registradas e 96 recusadas |
| `witness.json` | 1.305 | 0,46 | 0,32 | Permite detectar perda ou troca do registro |
| Demais registros | 173 | 0,22 | 0,08 | Revisões anteriores, suplementos, atestação fora da árvore por escopo e paridade |

**Por que não guardar apenas a última aprovação?** Dos 2.928 bundles, 417 não têm atestação dentro do próprio diretório, 718 têm pedido de mudança sem aprovação e 1.793 têm aprovação. Os respectivos diretórios somam 143,20, 687,61 e 324,79 MB. A ausência de uma aprovação local não comprova abandono. Há reutilização de decisões, alterações de política e provas externas ao diretório. Apagar os pedidos de mudança apagaria justamente as objeções que explicam por que houve outra rodada.

**Por que não filtrar apenas falhas?** Foram 1.100 runs concluídos, 154 interrompidos e 51 com falha. Os dois últimos grupos juntos ocupam 38,36 MB em seus diretórios. Há 41 transcripts vazios, todos de runs com falha. Um deles pode atestar que não houve saída. Nenhum arquivo foi considerado descartável apenas por estar vazio. O único run sem arquivo de eventos também não declara digest de eventos. Os 1.305 pares registro/testemunho conferem em IDs de run e bundle e digest de transcript. Todos os hashes dos transcripts e dos 1.304 arquivos de eventos declarados coincidiram. Essa verificação não substitui auditoria de assinaturas.

**Concentração.** Os dez maiores escopos de spec ocupam 296,81 MB. O maior, `pose-review-groups-share-a-session`, tem 56 runs e 66,82 MB. O segundo, `pose-closeout-review-policy-by-cost-benefit`, soma 34,41 MB em 17 runs. A contagem de runs inclui tentativas e continuações, não equivale necessariamente ao número de rodadas humanas.

**Ensaio reversível.** Li os bytes de cada arquivo de `evidence/`, comprimi individualmente com zlib nível 6, descomprimi e comparei a igualdade integral. De 1.157.280.147 para 195.939.919 bytes. A diferença bruta é 961.340.228 bytes. Arquivos exatamente iguais identificados por SHA-256 explicam só 267.483 bytes repetidos. Há muito mais espaço para compressão de conteúdo do que para eliminar duplicatas exatas. O ensaio não inclui manifesto, índices de busca, assinaturas adicionais, leitura aleatória, orçamento de CPU ou convivência com os originais. Uma primeira fase de cópia aumentaria o uso de disco.

### 3.2 O que o motor realmente exige

Em clone descartável, `pose history-check --strict` passou com 111 históricos JSONL e zero violações. Retirei temporariamente um único transcript do run `rrn-9e9e2b9b71aa4d57`, cuja conclusão foi recusada. A spec `pose-governance-read-view-generation` foi encerrada em 06/11. O check retornou 1 e quatro diagnósticos relativos à mesma ausência, inclusive grafias históricas do caminho. Restaurei o arquivo e o check voltou a passar. **É uma única perda, não quatro arquivos ausentes.**

- `pose-mcp/internal/pose/review_attempt_ledger.go:622` consulta runs, continuações, diferenças pendentes e histórico Git. Um commit de exclusão também pode violar o contrato.
- `internal/pose/review_dispatch.go:2741` resolve o caminho do transcript, inclusive via journal, e lê os bytes para conferir o digest. `internal/pose/delegation_events.go:673` verifica eventos quando requisitados. Os caminhos `internal/` deste relatório são relativos a `pose-mcp/`.
- `internal/pose/review_adapter_containment.go:181` recusa `retention_ttl_seconds` diferente de zero. `POSE.md`, seção de retenção de runs, mantém rejeições e quotas. A ADR de 25/10 sobre provas assinadas, emendada em 09/11, exige uma aprovação histórica íntegra mesmo após o fechamento.
- A spec concluída `pose-delegated-review-attempt-ledger` torna a cadeia de tentativas parte da defesa contra repetir avaliações até obter aprovação. Um resumo final com hashes não recupera os bytes necessários para a verificação atual.

## 4. Se usássemos a idade da spec

Cruzei o slug de cada spec com `evidence/spec/<slug>/`, usando a data de conclusão, não a criação da spec, a data da última revisão ou o mtime. Os 513 diretórios de escopo resolvem para uma spec conhecida. Há 512 de specs concluídas e um de spec substituída. Das 601 concluídas, 89 não têm essa pasta. Todas essas 89 foram encerradas há pelo menos 128 dias. Há outras formas históricas de revisão, por isso a ausência da pasta não identifica uma falha.

As linhas são cumulativas. MB incluem somente o diretório de evidência direta daquela spec. O recorte não inclui provas de milestones, roadmaps, tentativas em `execution/` nem outros dependentes. **Nenhuma coluna representa uma lista de exclusão.**

| Fechada há pelo menos | Specs done | Com pasta de evidência | Runs | MB atuais | MB comprimidos | Specs com follow-up aberto | MB após excluir pendências e falhas locais de cobertura¹ |
|---|---:|---:|---:|---:|---:|---:|---:|
| 0 dias | 601 | 512 | 1.291 | 1.123,35 | 191,13 | 215 | 434,67 |
| 7 dias | 558 | 469 | 576 | 553,92 | 94,81 | 195 | 137,76 |
| 14 dias | 529 | 440 | 252 | 326,92 | 57,86 | 173 | 110,86 |
| 30 dias | 507 | 418 | 121 | 197,13 | 32,82 | 159 | 67,19 |
| 45 dias | 444 | 355 | 0 | 68,03 | 9,35 | 123 | 44,88 |
| 60 dias | 388 | 299 | 0 | 57,98 | 8,30 | 91 | 40,83 |
| 90 dias | 140 | 51 | 0 | 9,64 | 1,80 | 42 | 3,58 |
| 120 dias | 115 | 26 | 0 | 8,86 | 1,66 | 42 | 2,80 |
| 180 dias | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

¹ Última coluna em bytes originais convertidos em MB. Excluí as specs com follow-up aberto e as duas com perda de cobertura identificada. É um exercício de sensibilidade. Não prova ausência de dependência, obrigação de release, delegação, transferência ou referência em outro projeto. O empacotamento transparente pode inclusive atender uma spec com pendências, se os leitores preservarem o acesso às provas.

**O que a idade esconde.** As 43 specs fechadas há menos de sete dias concentram 569,43 MB e 715 runs. As 388 com pelo menos 60 dias não incluem sequer um run no diretório por spec. A população antiga foi produzida sob outros contratos. Rodar o mesmo levantamento daqui a três meses pode dar outro resultado. Para comparar cenários futuros, medir novas coortes pela data de fechamento e pela data do último uso verificável da prova.

**Obrigações ainda vivas.** `pose followups --open --json` retornou 853 itens abertos em 215 specs, todas `done`. Há 205 vencidos e 46 sem responsável segundo o comando. O JSON sinaliza `coverage_complete=false` apesar do código de saída zero. Há um item sem descrição em cada uma das specs `pose-instance-engine-version-tracking` e `pose-knowledge-durable-reference-type`. São limites da descoberta. Uma política de descarte precisa bloquear quando não consegue apurar dependências. Aos 90 dias ainda ficam 55 itens abertos em 42 specs.

## 5. Triagem de todas as famílias

Os números entre parênteses são contagens de arquivos recursivas. O anexo `pastas.csv` contém cada diretório, inclusive os vazios. Nesta seção, diretórios gerados por identidade são agrupados pela regra que os governa.

### Projeto, governança e raiz

| Caminho relativo a `.pose/` | O que fazer e por quê |
|---|---|
| `project/specs` (718) | Conservar 687 documentos de identidade, 30 journals de emendas e um marcador. Há 601 done, 71 draft, 11 in-progress, 3 abandoned e 1 superseded. Separar descoberta ativa e resolução histórica. Preservar formato em pasta e emendas ao mover. |
| `project/adr` (118) e `project/roadmaps` (28) | Conservar decisões, substituições e composição dos marcos. Uma decisão substituída ainda explica o contrato sob o qual uma revisão foi emitida. |
| `project/changelogs` (637) | 243 fragmentos em `unreleased/`, mais um marcador. Encaminhar pelo processo normal de release, que vincula manifesto, fragmento e digest. Evitar expiração pelo nome ou pela idade da spec. |
| `project/relocations` (82) | Manter. Há 58 movimentos de layout, 18 de conhecimento e 6 de evidências por escopo. Permitem seguir caminhos já selados. |
| `project/assessments` (8) e `project/capabilities` (2) | Atualizar pelas rotinas que os produzem. Distinguir projeções regeneráveis do histórico de decisões. Pouco retorno em apagar. |
| `governance/policy` (13), `review-profiles` (8), `rules` (9), `templates` (7) e `workflows` (8) | São entradas do produto. Revisar por obsolescência funcional com o dono da regra. Os três arquivos diretos de governança são configuração de módulos, matriz de validação e versões de extensões. |
| Raiz (49) | Preservar identidade, licença, avisos, README, schema e barreiras físicas de compatibilidade. A troca entre v7.4.1 e a versão de desenvolvimento permanece uma decisão independente. |

### Execução

| Caminho em `execution/` | Classificação |
|---|---|
| `closeout-plans` (2) | **Resíduos operacionais mais claros.** Ambos guardam paradas de outubro, mas o estado terminal foi confirmado. Ver ensaio abaixo. |
| `investigations` (2) | **Triagem por vínculo.** A de 12/11 sobre ocultação de dados na saída delegada tem 2.734 bytes, consta em Artifacts e no índice. A spec tem três follow-ups abertos. Manter. A de 01/10 sobre adjudicação de uso tem 3.374 bytes, nenhuma menção literal ao nome foi localizada nos arquivos rastreados examinados e a spec não apresentou pendência aberta. É candidata a arquivamento editorial depois de consolidar a lição sobre atribuição por trailers. |
| `actions` (10) | Os dez arquivos JSONL terminam em `answered`. Conservar a sequência de perguntas e respostas que pode justificar decisões, dispensas ou autoridade. A resposta pode ocultar o item da fila ativa. |
| `review-attempts` (2.580) | 1.290 reservas com 1.290 resultados, distribuídas por 1.202 diretórios, 0,94 MB. Todos os IDs de run nos resultados foram encontrados. Avaliar compactação junto com a revisão. A classe faz parte da prova e da contagem de tentativas. |
| `review-continuations` (30) | Conservar vínculo com predecessor e tentativas. A remoção permitiria esquecer que uma continuação já foi reivindicada. |
| `starts` (199) | 188 de specs done, 10 em andamento e 1 substituída. São as linhas de base que permitem separar requisitos originais e posteriores. Ver `internal/pose/start.go:56` e `amendments.go:216`. |
| `transfers` (31) | Dez planos, dez registros de preparação e dez de ativação. A autoridade também depende da outra ponta. Manter os registros e tratar o lock local ignorado pelo protocolo do motor. |

**Teste dos checkpoints.** `pose-action-waiver-and-supersession-authority` e `pose-ci-security-refresh` passaram em `pose closeout-check spec:<slug> --json`, com `terminal=true`, `lifecycle_done=true`, nenhum bloqueio e `next_action=none`. O segundo ainda tem um follow-up aberto. Os dois caminhos aparecem no índice. A menção do primeiro em três bundles é externa ao payload de revisão.

Em clone temporário, executei `artifact-check --spec <slug> --json` para os dois antes e depois de afastar a pasta, e restaurei os checkpoints. Os quatro comandos passaram e o JSON de cada par foi idêntico. O índice passou em `index --verify` nas duas situações. Os comandos de artefatos republicaram arquivos de índice no clone. Não simulei um commit de exclusão nem provei compatibilidade com todos os consumidores. O manual em `POSE.md` no trecho sobre checkpoint e `internal/cli/closeout_plan.go:590` tratam esse estado como progresso removível ao concluir. Recomendo que o motor reconheça esse caso, valide a ausência de execução concorrente e proponha a remoção com justificativa.

### Evidências e entregas

| Caminho | Classificação |
|---|---|
| `evidence/spec` (12.083), `milestone` (555), `roadmap` (144) | Conservar a cadeia de cada escopo, incluindo bundles, runs, provas, eventos, transcripts, registros, testemunhos, conclusões e atestações. Um pai pode usar a aprovação de um filho. A data do pai e a da spec podem divergir. |
| `evidence/review-triage` (545), `review-attribution-supplements` (16) | Manter disposições de achados e correções históricas de atribuição. Vincular ao pacote correspondente quando a resolução for inequívoca. |
| `evidence/reviews` (155), `review-attestations` (1) e `parity` (1) | Revisões e atestação fora da árvore organizada por bundle, além da paridade de launchers. O índice menciona 124 caminhos de revisões. Auditar leitores históricos e a identidade antes de declarar órfão um registro legado. |
| `delivery/releases` (262) e `delivery/public` (1) | Manter por versão. Manifestos, registros de publicação, notas e alegações públicas precisam continuar verificáveis. |
| `delivery/results` (260) | 15,79 MB. Há JSON, logs, programas de reprodução e documentos. A política aponta para `delivery-validation.json`. A pasta `git-locale-independent-review/` contém 42 arquivos. A ADR do layout exige apurar referências em selos, bundles e índices antes de descartar. |

O índice cita o caminho de 215 dos 260 resultados. Na busca inicial, 44 resultados, 1,07 MB, não tinham menção nas fontes principais examinadas. A busca ampliada encontrou menções aos nomes de todos eles, inclusive em registros da própria execução, outros resultados e relatórios. Uma menção assim não estabelece que o arquivo é exigido. **Esses 44 merecem classificação do produtor e dos consumidores. Nenhum foi certificado como lixo.** Para novos resultados, distinguir ao gravar o insumo de validação, a reprodução de uma investigação e o log temporário que não foi usado como prova.

### Conhecimento

| Caminho em `knowledge/` | Situação e recomendação |
|---|---|
| Arquivos diretos (7) | Cinco notas de decisão ou handoffs com vencimento entre 01 e 22/01/2027, README e marcador. `knowledge-check --strict` passou, sem vencidos ou referências quebradas nos cinco. O resultado não cobre toda a família. |
| `archive` (24) | As datas de expiração vão de 18/08 a 11/12. Dezoito são destinos do journal e 16 têm digest encontrado em evidência. Os grupos podem se sobrepor. Nenhum foi listado para expurgo. |
| `reports` (561) | 323 arquivos diretos, dos quais 305 Markdown. O housekeeping selecionou 130 relatórios datados para mover. Há 59 caminhos citados em índices e dez nomes em declarações textuais de artefatos. A prévia não comprova que os links continuarão funcionando. |
| `reports/history` (112) | 111 JSONL e um marcador. Fonte de comparação temporal e recorrência. Excluída do housekeeping de relatórios. |
| `reports/spec-archive-study` (111) | 3,77 MB de estudo anterior. Os drafts ainda dependem desse inventário e dos dados de medição. Reavaliar após a decisão, mantendo o material necessário para reproduzir os resultados. |
| `reports/doctor-closeout-operation` (15) | 33,79 kB. Triar junto com o relatório ou a spec que produziu o diagnóstico. O housekeeping comum não desce nessa pasta. |
| `state` (11) | Estado atual, quatro projeções em `components/`, históricos de atualização, identidade do contribuidor e manifesto da instalação. Distinguir estado reconstruível, entradas locais e histórico antes de considerar rotação. |
| `feedback` (2) e `contributions` (1) | Uma sugestão de agosto e dois marcadores. Classificar a sugestão como atendida, vigente ou superada antes de arquivar. Sem ganho material de disco. |

### Índice, caches e conteúdo privado

- `index/` tem sete projeções versionadas, `generation.json` e `task-map.json`. Este último é editado à mão. Em `index/generations/` há uma única geração ignorada, com sete cópias idênticas por SHA-256 às projeções. `pose index --verify` confirmou a geração atual `gen-63f85baa0bd256d0`. A cópia de 23,81 MB é usada para publicação consistente. Não há pilha de gerações antigas aqui. A retenção já protege a atual e as recentes, com janela de dez minutos. Ver ADR de 17/10 sobre gerações verificadas.
- `review-private/` é local. Há 16 sessões e um arquivo de configuração na raiz, 16 logs em `supervisors/`, dois locks em `conclusion-locks/` e zero arquivos em `active/` e `live/`. Logs encerrados podem ter política local curta. Exigir ausência de dono vivo, sessão retomável e operação pendente. Não exportar sessões nem chaves. Respeitar o draft `pose-review-private-placement`.
- `cache/`, `private-evidence/`, `evidence/events/` e um arquivo físico de specs concluídas não estavam presentes. Não há volume local nessas classes para recuperar. Os arquivos de eventos de runs em `evidence/.../runs/` têm contrato próprio.

## 6. O que o housekeeping já faz

Usei um binário compilado de `pose-mcp/cmd/pose` na revisão analisada. Nenhum modo de aplicação foi usado. A listagem de relatórios cria o diretório vazio `reports/archive` mesmo na simulação. Desfiz somente essa criação incidental, que não existia no inventário inicial.

| Recurso | Regra atual | Resultado |
|---|---|---|
| `pose knowledge-housekeeping` | Markdown direto com `expires_at`. A regra de governança usa 30 dias, até 90 com justificativa. Expurgo após 180 dias do vencimento, sujeito às proteções. | Zero vencidos e zero itens apresentados para expurgo. |
| `pose reports-housekeeping` | Markdown direto datado pelo prefixo do nome. Seleção padrão de 120 dias, expurgo no arquivo com limiar de 365 dias pela data do nome. Não percorre subpastas. | `list-stale` e `archive-stale --dry-run` apontaram os mesmos 130 itens. Zero no expurgo. Mover para `archive/` reduz a lista visível, sem liberar os bytes. |
| `pose events-housekeeping` | Arquivos mensais de deploys e incidentes, corte padrão de 400 dias. Compara o início do mês. | `list-expired` vazio e `purge` sem `--apply` não propôs remoção. Não processa eventos de revisão. |
| `pose cleanup` | Sobras de execução em TMPDIR e ambientes de trabalho do motor, conforme propriedade, atividade e configuração. | Não é a rotina de retenção de registros versionados. Não foi necessário rodar limpeza. |

**Uma armadilha importante.** Em `internal/cli/maintenance.go:1402`, o expurgo conserva o arquivo que o journal ainda resolve e evita removê-lo quando a consulta não é confiável. O arquivamento atual de notas e relatórios registra os movimentos. Um item pode atingir a idade de expurgo e permanecer protegido indefinidamente. O limite é condição para análise, não garantia de espaço recuperado. A spec concluída `pose-knowledge-archive-records-its-moves` explica por que essa restrição existe.

**Divergência documental verificada.** `POSE.md` anuncia `events-housekeeping archive-expired|purge-archived` e `--dry-run`. O parser em `internal/cli/dora_events.go:295` aceita `list-expired|purge`, `--older-than-days` e `--apply`. A tentativa documentada de simulação retornou 2. O modo `purge` sozinho simulou corretamente. Não automatizar essa parte pelo texto do manual sem corrigir a divergência.

## 7. Relação com os planos que já existem

| Registro no projeto | Estado no checkout | O que resolve |
|---|---|---|
| `pose-spec-catalogue-indexed-by-identity` e `pose-spec-discovery-selects-active-work` | draft | Localizar uma spec histórica por identidade e reduzir o que se mostra como trabalho ativo. |
| `pose-spec-archive-preserves-reference-history` | draft | Realocação recuperável de specs concluídas com preservação de emendas, referências e provas. R6 preserva obrigações e R9 preserva o veredito. Os não objetivos excluem apagar evidências. |
| `pose-review-evidence-packs-preserve-witnesses` | draft | É o plano mais diretamente ligado ao problema de volume. R1–R6 preservam dependências, rejeições, bytes e leitura verificável. A primeira fase copia e verifica. A substituição física dos originais depende de decisão própria. |
| `pose-governance-ledgers-indexed-by-scope` | draft | Dependência declarada dos pacotes. Convém reavaliar a necessidade de outro índice após medir a implementação por escopo. |
| `pose-evidence-ledgers-keyed-by-scope` e `pose-instance-layout-switch` | in-progress | A árvore já mostra a organização por escopo. O status das specs ainda não é terminal. Organização física e expiração têm contratos distintos. |
| `pose-review-scope-reads-its-own-transcripts`, `pose-instance-cache-family`, `pose-reclaims-its-own-leftovers` | done | Reduzem leituras repetidas, isolam dados reconstruíveis e tratam temporários. Não dão permissão para eliminar provas históricas. |

A ADR de 02/12, `.pose/project/adr/2026-12-02-instance-layout-by-purpose.md`, seção 2, reserva `project/specs/archive/` para specs concluídas. Reserva `project/archive/` para o antigo diretório geral `archive/`. O draft de 17/11 foi reancorado na ADR, mas R1 e partes do plano ainda falam em `.pose/archive/specs`. Esse caminho já colide com o arquivo-barreira da raiz. Convém alinhar os exemplos, os testes e os links antes de implementar. A ADR também deixa explicitamente a retenção dos resultados sem referências para decisão posterior.

Há uma investigação anterior em `.pose/knowledge/reports/2026-11-17-spec-archive-and-input-scaling.md`, com um ensaio que ocultou specs done sem leitores aptos. O índice pôde ser regenerado sobre um universo incompleto. Isso reforça a necessidade de comparar identidades, obrigações e vereditos antes e depois de qualquer mudança. A ADR de 17/11 sobre descoberta ativa permanece proposta.

## 8. Critérios para a próxima decisão

Ordem de trabalho sugerida, sem fixar prazo de retenção nem formato de armazenamento.

1. **Para organizar a experiência**, separar o que precisa de ação, o que ainda tem obrigações e o histórico consultável. Uma spec encerrada com tarefas pendentes deve continuar localizável nas filas dessas tarefas. Uma consulta por identidade deve explicar o estado, as provas e o motivo da retenção. O usuário não deveria precisar abrir centenas de diretórios de runs.
2. **Para reduzir o volume**, testar o draft de pacotes primeiro nos maiores escopos estáveis. Medir arquivos, bytes, custo de leitura de um run, check global, espaço temporário de migração e impacto em clone limpo. Preservar os originais até validar recuperação e leitores. Evitar regravar um pacote monolítico a cada rodada. Um pacote versionado pode reduzir o checkout e aumentar o histórico Git.
3. **Para evitar produzir novos resíduos**, distinguir saída temporária, diagnóstico reutilizável e prova no momento da geração. Se um resultado for incorporado a uma revisão ou entrega, promovê-lo antes do selo. Investigações podem terminar com uma decisão explícita de manter, consolidar ou encaminhar à triagem.
4. **Para decidir descarte**, exigir prova de proprietário, operação resolvida, ausência de uso ativo e de obrigação durável. Procurar dependentes em specs, emendas, follow-ups, ações, triagens, marcos, releases, selos, índices, journals e projetos consumidores. Bloquear em caso de cobertura inconclusiva. Registrar o motivo e assegurar restauração antes de qualquer remoção irreversível.
5. **Se o produto quiser conservar só um comprovante final**, assumir uma mudança de contrato. É preciso definir quais verificações continuam possíveis, quais deixam de ser reproduzíveis, a autoridade que emite o comprovante e o tratamento de rejeições, revogações, reaberturas e auditorias antigas. O draft de pacotes não autoriza essa perda.

### Verificações para uma futura implementação

- [ ] Comparar a lista completa de identidades e pendências, incluindo os dois erros de cobertura, antes e depois.
- [ ] Comparar vereditos de revisão e fechamento, atribuição, releases e leitura em revisões fixadas de outros projetos.
- [ ] Testar recuperação integral, adulteração, omissão de rejeição, interrupção e dois escritores concorrentes. Garantir limites de expansão e acesso privado.
- [ ] Separar a indicação de espaço reorganizado, bytes realmente liberados no checkout e efeito no Git. Exibir a razão de cada retenção e cada exclusão proposta.
- [ ] Executar verificações em clone novo e em checkout migrado com leitores antigos e novos, sem assumir que ambos entendem os mesmos pacotes.

## 9. Como conferir e usar os anexos

- [pastas.csv](pastas.csv) — uma linha para cada um dos 12.115 diretórios. Contagens recursivas incluem os descendentes. Não somar pais com filhos. A coluna de arquivos diretos ajuda a separar níveis.
- [specs.csv](specs.csv) — 687 identidades ordenadas pelo volume de evidência direta. Colunas de idade em dias, pendências observadas, perda de cobertura local, bytes, compressão, bundles, runs e transcripts. Zero bytes nessa pasta não significa ausência de prova histórica.
- [triagem.csv](triagem.csv) — 1.004 arquivos de relatórios, resultados, revisões legadas, conhecimento arquivado, investigações e checkpoints. O indicador de antiguidade vem da lista do housekeeping de relatórios. A primeira busca textual usa nome de arquivo em specs, governança, registros, documentação e código selecionados. As demais colunas separam menções em campos do payload, declarações textuais de artefatos, caminho antigo ou atual e SHA-256 direto em índices, bundles, atestações, políticas e releases. A última coluna amplia a busca por nome a relatórios, resultados, histórico de estado, índices e registros de execução.
- A pesquisa textual permite localizar exemplos para investigação. Pode confundir nomes iguais, referências em diagnósticos ou itens excluídos do escopo. Também pode perder dependências por identidade, digest composto ou projeto externo. Não é um grafo completo de dependências. As contagens de follow-ups são da execução real da CLI no clone, não uma interpretação de Markdown.
- O inventário usou tamanho lógico, `git ls-files`, snapshots de `git ls-tree`, metadados de frontmatter, JSON e hashes SHA-256. Não havia symlinks na árvore. Não foram lidos os conteúdos de sessões privadas. Os anexos não incluem transcripts, logs privados ou chaves.
- O ensaio Git selecionou os caminhos `.pose/indexes/delivery-integrity.json` e `.pose/index/delivery-integrity.json` em `git rev-list --objects HEAD -- <caminhos>`, com janela 10, profundidade 50 e duas threads no pacote em fluxo. É uma amostra por caminhos da história alcançável, não uma medição do tamanho físico de outra máquina.
- Foram executados checks direcionados, não a matriz inteira de CI. Nenhum arquivo versionado foi alterado na instância pesquisada. Nenhuma spec foi aberta, arquivada ou fechada.
