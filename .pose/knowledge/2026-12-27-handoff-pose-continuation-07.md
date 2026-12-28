---
type: handoff
slug: pose-continuation-07
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-27
last_reviewed_at: 2026-12-27
expires_at: 2027-01-26
source_refs:
  spec: "spec:pose-attention-read-under-a-second"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose state --attention --json"
    - "go test -race ./internal/pose -run TestIndexMaterial -count=1"
    - "pose lint-spec pose-attention-read-under-a-second --strict"
  external_sources: []
---

# Continuidade do POSE

## Context

Frente 07, item 07.03.R2, spec `pose-attention-read-under-a-second`. Branch `dev/pose-continuation-07` a partir do merge b080b4a4 do PR #236. Última conferência em 2026-12-28.

## Current state

- Harne8 1a523ef5, somente leitura. Linux amd64, Go 1.26.11, GOMAXPROCS=4, CLI local em processos separados. Primeira execução após o clone 7,009 s. Execuções seguintes 6,421 / 6,397 / 6,191 s. Perfil separado com pprof e GIT_TRACE2_EVENT, 1643 chamadas Git.
- 09c0b0e78 coordenou a construção federada na operação. Testes IndexMaterial, GovernanceReadView e ProjectionIsReadOnly passaram. IndexMaterial passou com -race. Duas execuções com 881 obrigações e JSON equivalente. Perfil com 1386 chamadas Git.
- f4e629261 reutilizou escopos de bundles por produtor. Testes LatestBundleScopes, BundleScopePrefix, ProjectionIsReadOnly e IndexMaterial e build passaram.
- b42a2c619 reutilizou o mapa reverse do índice nos planos. Testes ReviewPlan, LatestBundleScopes e ProjectionIsReadOnly aprovados. Leituras intermediárias 4,940 e 4,751 s.
- Último SHA confirmado no GitHub antes deste registro: f4e629261da6f65173ba5da9d01962951494eb28.

## Next checks

Ver também o último ensaio de 07.03.R2 ao fim do registro. Retomar 08.04.R1 em Linux com cgroup v2 delegado. Neste Cloud, o primeiro ponto de código após as dependências de plataforma, piloto e arquivamento é 11.04.R2. Na comparação de Attention, excluir apenas generated_at, observed_at, age_seconds e producer_seconds.

## Risks

A primeira execução não garante cache de disco vazio. Digest local sha256:4917bd1e5a85648beb600b225058a6322755c48eb330a48a43486bbb492861f8. Preservar cobertura, freshness e auditoria. Revisão e fechamento adiados.

## Next owner

Mantenedores do POSE.

## References

Consultar a seção Execution log da spec e o histórico com trailer POSE-Spec.

## Frente 07 — 07.03.R2

- 6074f119a agrupou os blobs Git com limites por leitura e fallback. 5f3b7f9ee reutilizou as resoluções diretas dentro do catálogo auditado. f47b1ddcd paralelizou marcos, preservou a ordem e acrescentou TestAttentionHarne8.
- Último SHA de implementação confirmado no GitHub em 2026-12-27: f47b1ddcd4551d7f8d8f62589491023f88cdf91a.
- Build, go vet em internal/pose e internal/cli, 138 testes localizados e 38 distintos com -race passaram. O teste optativo do corpus passou em separado.
- Reproduzir com POSE_ATTENTION_HARNE8 apontando para o checkout 1a523ef5, POSE_ATTENTION_BASE e POSE_ATTENTION_CANDIDATE para as duas CLIs pré-compiladas, todos absolutos. Em pose-mcp executar `go test ./internal/cli -run '^TestAttentionHarne8$' -count=1 -v`.
- Mediana de cinco repetições quentes após uma primeira leitura de cada binário, 6,325 s na base e 2,605 s na candidata. Mediana de três leituras após POSIX_FADV_DONTNEED por arquivo do corpus, 6,874 s e 2,911 s. O descarte é consultivo. GIT_TRACE2_EVENT em separado, 1643 e 930 processos Git. As 881 obrigações, o digest e o JSON normalizado coincidiram, inclusive as seis limitações e freshness unknown.
- R2 demonstrado localmente. Meta de 1 s pendente. O artifact-check estrito recusou o digest histórico show/3 de pose-clean-activation-evidence. Os trailers foram conferidos por Git. Sem revisão, atestação ou fechamento.

## Frente 08 — 08.01

`pose-settings-inventory-separates-settings-from-policy` em andamento formal.
921674796 registrou o critério do ADR (R1), db41c7a58 inventariou 14 chaves
e os candidatos (R2 e R3), 0d6329bba incluiu policy_floor na lista JSON (R4).
Sete testes localizados da CLI passaram, incluindo TestSettingsInventoryFollowsRegistry
e TestSettingsListPolicyFloor. Build, go vet ./internal/cli e lint estrito
da spec passaram. O teste do piso falhava antes da implementação. Sem
revisão independente ou fechamento. Último backup confirmado antes desta
frente em 2b94429858e4e4bde60f9c38beb25534f4465386.

## Frente 08 — 08.02

`pose-delivery-ci-observation-is-a-setting`. 5aab92d43 implementou o registro
e a referência de watch e skip (R1). d7971524e acompanhou o SHA publicado
(R2). 6ea80e6bb verificou o resumo de fechamento da publicação (R3).
26 testes de CLI aprovados, inclusive adaptador gh simulado e push em Git
local descartável. Build, vet e lint estrito passaram. O adaptador cobre
github.com e não consultou CI real. O resumo da publicação informa o que
foi observado, sem alterar o veredito formal da spec. Último SHA anterior
confirmado em 816116eefce73f866564df3ddf6aea400f952cde.

Na frente 07, surface-check também recusou o digest histórico show/3 de
pose-clean-activation-evidence. A validação localizada de R2 permanece
separada dessa pendência.

## Frente 08 — 08.03

`pose-runtime-memo-hits-and-git-config-key`. 1d5ecf015 isolou a contagem por comando
(R1) e testou a recusa de acerto com um byte disponível (R3). R2 retirado
na própria spec. Antes, um acerto era atribuído a dois comandos. Agora o
comando sem leitura informa zero. 13 testes passaram com e sem -race,
incluindo sockets Unix fora do sandbox. Vet, build e lint estrito passaram.
b5ccdabb2 e ce7b30fcd declararam os alvos da CLI de 08.01 e 08.02.
Backup anterior confirmado em a79e36ba10107ba8052a7a6e6f089cde9a3238c1.

## Frente 08 — 08.04

`pose-runtime-resource-limits-per-command`. 19525e743 (CPU e memória por
comando), 4bf06512d (afinidade e io.max), feb496376 (ADR proposto) e
5058f09d9 (medição de CPU, memória e E/S com demanda acima da cota).
29 testes passaram com e sem -race. Vet, build Linux, compilação Windows
amd64 e lint estrito passaram. R1, R2 e R4 aguardam integração em Linux
com cgroup v2 delegado. TestMeasureRuntimeResourceLimits pulado no Cloud
com montagem somente para leitura. Sem dados reais de throttling.
Último backup confirmado em feb496376b1e9241e783be589de3508c09ecaf59.

## Frente 08 — 08.05

`pose-checks-route-to-the-runtime-by-default`. 601ffcb06 registrou o ADR
antes do código (R4). 4d4e434ce reutilizou o transporte para os cinco
checks (R1), 7d90b60fb preservou cores por fluxo (R2), 6009c64f1 incluiu
--no-runtime e POSE_NO_RUNTIME=1 (R3). 32 testes locais passaram com e
sem -race, além de vet, build Linux, compilação Windows e lint estrito.
Teste optativo de 08.04 pulado. Backup anterior confirmado em
372fb785a793ebeb68927fd1a98e7b9437cc9edb.

## Frente 08 — 08.06

`pose-runtime-windows-named-pipe`. 621b6c908 propôs a API em ADR (R3).
faf655141 implementou a ACL do dono, a checagem dos dois pares e o uso do
protocolo compartilhado (R1 e R2). 33 testes Linux passaram com e sem
-race, vet e lint estrito aprovados. CLI e binários de teste dos pacotes
cli e worktreeruntime compilados para Windows amd64. Pendente execução
nativa da ACL, identidade e ciclo de vida. Último backup confirmado em
a2f3b5eb91439ed0056273c4bbde3f003012dc7e.

## Frente 08 — 08.07

`pose-setup-offers-runtime-and-sandbox-dependencies`. ae1dce8b9 mostrou as
dependências por plataforma (R1), 2705660b8 registrou as decisões (R2),
37035f27d versionou o registro de início e 62c777ec0 diagnosticou ausência
de dependências adotadas (R3). 26 testes passaram com e sem -race, com
GIT_CONFIG_NOSYSTEM=1 para isolar a identidade Git da máquina. Build,
vet e lint estrito passaram. Nenhum pacote instalado pelo setup.

TestAttentionHarne8 repetido ao final da frente, 12 leituras equivalentes
na revisão 1a523ef5, 881 obrigações. Mediana quente de cinco repetições
caiu de 6,413 para 2,671 s. Todas as seis leituras candidatas abaixo de
3 s. Pendências de integração em 08.04 e 08.06, além da meta ideal de 1 s.
Último SHA confirmado antes deste registro em
2b80e536b1d51a3acc82eea2af43fa7fb27f5775.

## Frente 09 — 09.01

pose-brief-ties-every-conclusion-refusal. 4583cc87c ampliou
a extração AST (R1), introduziu /24 preservando os digests antigos (R2)
e associou fragmentos a frases ou isenções (R3). 28 testes passaram com
e sem -race, além de build, vet e lint estrito. O teste requer manter a
lista de fontes ao introduzir funções. Último backup confirmado em
cd48d64e7d15610463bbaaa5fbfefe9c79b6439e.

## 09.02

pose-delegate-picker-fish-and-glyph-follow-ups. R1 c645fc2dd corrigiu o
preview em fish 4.0.2 e sh. R2 c1f844965 tratou a largura em CJK. R3
integra neste commit os testes à matriz. Os cinco passaram com -race,
CI=true e fish local. Vet e build passaram. A largura ambígua depende da
localidade do terminal. Retomar 09.03.R1 após o checkpoint.

## 09.03

pose-review-run-reaping-beyond-linux. Backup de 09.02 e R3 da matriz
confirmado em 50242ebd03f35c3c712361b49830a3f6c8d699fb. R1 92f6f4f82
exige ausência do grupo Unix. R2 ca0c24a3d lista os PIDs observados
antes do sinal, sujeitos a entrada e saída entre leitura e encerramento.
R3 41b70142e impede encerrar processos por variável copiada e impede
limpeza sem prova de término. R4 tem fixtures. Passaram 12 testes Linux
com e sem -race, vet, build e compilação dos testes Darwin e Windows
amd64. R1, R2 e R4 aguardam execução nativa. Só há runners dessas
plataformas para pacotes manuais. Retomar 09.04.R1.

## 09.04

pose-trace-records-mutation-witnesses. Backup de 09.03 confirmado em
9e549997c8a48954c25f628baea4e912f79f73b1. R1 58bfbcd78 vinculou o
sufixo JSON ao teste. R2 1d85f8ca0 executa a matriz do commit confiável
em checkouts separados. R3 b5cc1fde0 exibe o resultado local por SHA e
avisa quando o mutante sobrevive. Os resultados ficam locais ao repositório
e projeto. O registro do mutante no trace fica versionado. O checkout
isola arquivos e não confina a execução de código arbitrário.
13 testes passaram com e sem -race, vet e build passaram. Replay real
do próprio R1 no SHA b5cc1fde0ecc2b9243a7525535f102a187acd11b detectou
a perda da exigência de replacement. Próximo item 09.05.R1.

## 09.05

pose-planning-and-release-narrative-reconciliation. Último backup de 09.04
confirmado em 2360fbe1c6f4d9c2f51f4a1bb1c09a6be14cb691. R1–R7 em
017f914ec e 041e5016b distinguem versões, planos, adoção e evidência
de piloto. R8 em 84c5e89b5 inclui o inventário no public-claims e corrige
a fixture de publicação que falhava também na base. 32 links, 18 testes,
public-claims estrito de 31 superfícies, vet e build passaram. A eficácia
do piloto permanece desconhecida. Retomar 09.06.R1.

## 09.06

pose-operating-practices-catalog. 09.05 confirmada em
13777eaac259e970cc12b49a8efea57fe35ad8a0. R1 e77d7f53d, R2 9c3b98a57,
R3 ef0fa55fc e R4 6564f8740. A sincronização e a tradução do manual em
4ef3d7c22 e e02034f97 recuperaram paridade. O extrator de testes agora
acompanha o dispatcher da 08.03 em 224930be1. Passaram 15 testes,
skills-check estrito de 24 skills, build, vet e instalação com --skip-mcp
em inglês e português após correção dos links de ADR. Próximo 09.07.R1.

## 09.07

pose-integrated-agency-and-runtime-pilot. 09.06 confirmada em
ab6f9c1acc6b256e8549f8d2d244c395025184a4. R1 ec867639b
fixa J1–J8 e dois builds reproduzidos. Passaram TestIntegratedPilotRegistration,
vet da CLI, build e lint estrito com avisos de dependências ainda abertas.
R2–R10 aguardam operadores, coleta e decisões independentes. Próximo 10.01.R1.

## 10

09.07 confirmada em 53db5afa870697eec0688c44d25f5cf853d3d6dd. Lint estrito aprovado para as sete specs alteradas. As implementações já estavam na main.

- 10.01 pose-review-check-time-and-output-regression-test R1–3 344d1c097, 21834260b. Duas medições de 97 processos Git com golden idêntico.
- 10.02 pose-spec-catalogue-indexed-by-identity R1–11 b0ee27614, 8aa781e6d, 71c39852f. 14 testes, 13 com race, escala de 50 mil.
- 10.03 pose-spec-discovery-selects-active-work 0b0464009, 224afbccc, b3f305e7c, f05f11ce0 e ee61a1c94. 17 testes. R4 e R9 aguardam integração com arquivo físico.
- 10.04 pose-evidence-ledgers-keyed-by-scope 7744a35f0, d8343cb68, 0fe0dc767. R1–5 com 25 testes normais e race. R6 histórico.
- 10.05 pose-governance-ledgers-indexed-by-scope d06e216c6, 52f33b2c6 e bc00202dd. R1–9 com 11 testes normais e race, vet, medição prévia e R8 condicional. Novo teste de preservação para R6.
- 10.06 pose-instance-layout-switch 07ebcf7d8 e 054101cc1. 14 testes. R6 depende de migração externa de Harne8.
- 10.07 pose-review-private-placement R1–4 191e860a3 e 038ac2617. Três testes normais e race.
- 10.08 pose-spec-archive-preserves-reference-history R1 bloqueado pela ADR de 2026-11-17 ainda proposta e pelos testes de composição e paridade SYNC ausentes no Harne8. Sem movimentação de specs. Próximo 11.01.R1.

## 11.01–06

Frente 10 confirmada em 3ff15c23b5bd47d274017c920f4fc3a5d9422ef1.

- 11.01 pose-storage-lifecycle-decision R1–5 7478aed5d, 2191ccaaf, 91df654b8. verify_baseline.py reproduziu arquivos, bytes e grafo. Só contrato base.
- 11.02 pose-storage-artifact-classes R1–4 0e043faca, 32ae5af9d. Três testes de produtores.
- 11.03 pose-storage-inventory R1–4 970d06450, 99a22678a e ca999ecb4. Cinco testes com CLI. Sem censo real novo.
- 11.04 pose-storage-scale-benchmarks 6085bf204 e 4778a8cbf. R2 e R4 com medição transitória amostrada, contadores Linux e correção do fallback quadrático do lint. Passaram 4 controles Python, 10 testes Go normais e race, vet e build. Aguardar medição das quatro escalas. TestStorageScale alcança a fixture de publicação da 11.10 que altera manifesto já selado. Contagem de subprocessos em TestGovernanceOperationPerformanceCapturesTrailersOnce falha com os mesmos números na main.
- 11.05 pose-storage-reference-closure R1–4 8cfef9cc3 e ba035af4a. Três testes de referência e perdas.
- 11.06 pose-storage-retention-profiles R1–5 622f6bfc5 e be1600a36. Três testes de retenção. Somente simulação. Próximo 11.07.R1.

## 11.07

Checkpoint anterior confirmado em e55757ab5596f477e7f54ee47dce813d4b004422.
11.04 registrada em 30bfee02d. Quatro escalas com três repetições, sem elevar tetos. A 50 mil o lint global passou de timeout acima de 240 s para p50 5,97 s e p95 8,26 s. Pico transitório amostrado, sem homologar orçamentos.
pose-storage-operational-residue R1–2 4feabef06, R3 46dddad8b e R4 07a55d42f.
14 testes de checkpoints e 6 de supervisão aprovados também com race, vet e build. Supervisão em diretório privado fora do sandbox devido à propriedade da raiz. Limite escolhido de 1 MiB por log novo. Permanecem integração do planejador histórico, cobertura de outros produtores e testes nativos. Próximo 11.08.R1.

## 11.08–10

11.07 confirmada em bb4dfe552cc3c08008c4754d17420fe6a90e7d79.

- 11.08 pose-storage-producer-lifetimes bd0874ccd, 698a8c5c9, ba9b08148. R1–2 para validação, R3 plano de destinação e R4 totais protegidos. 20 testes normais e race, paridade do manual, vet e build. Faltam outros produtores, cobertura de referências históricas e clone independente.
- 11.09 pose-index-commits-carry-pose-index 1f684328d e 5684a403e. R1–4 existentes. Oito testes passaram.
- 11.10 pose-storage-index-publication-cost b60955e10, 6058af891, 344c97668 e 94554ea5f. R1–5. Nove testes passaram também com race, incluindo TestStorageScale após preservar os bytes do manifesto e dos eventos da fixture. Packs comparados no mesmo ensaio. Nenhuma publicação real.

Lint estrito das dez specs passou individualmente. Retomar 12.01.R1.

## 12 — Portabilidade e manutenção

Última confirmação no GitHub antes deste checkpoint 6ccb55ff2046e2cbc78a8c874820b7de435d9935.
- 12.01 pose-storage-evidence-portability 53df8bb54. Leitura limitada, identidade,
  transporte local autorizado e restauração isolada. 16 testes normais e race,
  vet, build e lint estrito passaram. R4 parcial até derivar o manifesto das testemunhas.
- 12.02 pose-review-evidence-packs-preserve-witnesses exige revisão da ADR
  de 17/11 e decisão de formato antes do início. 12.03 pose-storage-pack-adoption
  aguarda 12.02 e decisão de adoção. 12.04 pose-storage-closure-record aguarda
  journal de 10.08. 12.05 pose-storage-historical-verdicts depende de 12.04.
- 12.06 pose-storage-cleanup-plans 09e599a64. R4 listagens sem mkdir e correção
  dos manuais. R1–3 e R5 parciais para arquivamento individual sob trava por digest,
  sem expurgo. 17 testes passaram, 16 com race, vet, build e lint estrito passaram.
  Faltam outros provedores, quarentena, erros por item e falhas injetadas entre efeitos.
- 12.07 pose-storage-evidence-expiry aguarda 12.03, 12.05 e decisão de expiração.

Checkpoint anterior confirmado no GitHub em c0fd7a0f2a343ff31e5a829544e3fb98006f84b2.
- 12.08 pose-storage-housekeeping c79108280. R1–3 parciais e R4 nos temporários
  do lote. Exclusão mútua, política inválida sem coleta nem reconciliação,
  cursor, cadência e diagnóstico rotativo. 23 testes passaram normais e com
  race, vet, build e lint estrito passaram. A varredura interna e os efeitos
  iniciados podem passar do orçamento. Doctor conta bytes lógicos, não blocos
  liberados. Falta integrar caches locais ao plano comum.
- 12.09 pose-storage-operator-experience bloqueada por 12.05. 12.10
  pose-storage-rollout depende de 12.03, 12.07, 12.09 e qualificação com
  orçamentos aprovados. Não houve expurgo nem migração real.
- TestAttentionHarne8 após 12.08, medianas quentes 6.752295434s para 2,728 s. As seis leituras candidatas ficaram abaixo de 3 s, preservando 881 obrigações e JSON normalizado. Corpus limpo.

## 13 — Planejamento

Último backup confirmado 3dc318b49bece2203d2a7ffcb17b2ad3af0fd2c3.
- 13.01 pose-spec-phase-events 5edf69a94. R2 e R4 cobertos, R1 e R3 parciais.
  Sete testes normais e com race, vet, build e lint estrito passaram.
  Em 706 specs, 1090 rodadas e 122 intervalos de implementação, nenhum intervalo
  pronto–aceite demonstrado. No piloto de 02/12, pose-index-batches-trailer-commit-reads
  apresentou dez rodadas e pose-attention-read-under-a-second apenas início.
  Falta relacionar decisões com reservas e participação nos grupos históricos.
  O comando mark-ready é uma correção local opcional, sem efeito sobre os gates.
- 13.02 pose-estimate-throughput c1b118e42. R1 e R2 passaram em 11 testes
  normais e race, build, vet e lint estrito. Projeto com 74 itens e amostras
  de 369 implementações e 138 aceites com rodadas. Roadmap de armazenamento
  com 28 e marco inventory com 4 itens. Sem mudança ao comparar com a previsão
  do mesmo projeto. R3 e R4 parciais, com 11 e 6 cortes para a próxima entrega
  e comparação de médias. Faltam composições históricas e distribuições completas.
Último backup confirmado 345a3703f83ea9723748b364dc306c2ba6001e92.
- 13.03 pose-flow-policy-settings 299e1d61f. R1–R4, 24 testes normais e race,
  build, vet e lint estrito passaram. Continuous conserva gates completos.
  Avisos iniciais em sete dias e cinco itens, idade pela criação. Configuração
  local legada mostrou 75 itens em batched, sem mudar a política.
- 13.04 pose-next-work-queue a088ca412. R1–R6 parciais. Consulta CLI e MCP,
  seleção de grupos e reserva exclusiva de draft na CLI. 21 testes normais e
  race, build, vet e lint estrito passaram. A trava não cobre uma sessão inteira.
  Faltam reservas de revisão e de itens em curso, expiração e etapas detalhadas.
- 13.05 pose-estimate-capacity-scenarios exige calibração prévia, ainda parcial
  em 13.02.R3. 13.06 pose-flow-automated-dispatch exige isolamento e revalidação
  após mudança de base qualificados. pose-parallel-spec-execution cobre criação
  e sobreposição, não essa revalidação. Sem despacho ou tentativas artificiais.
Último backup confirmado 3c05dd469d2df2b5e1e136e5ac5a51401d9d8d8d.
- 13.07 pose-knowledge-briefing-type ffcc72340. R1–R3, cinco perguntas
  e vínculos recíprocos com atribuição declarada. Oito testes normais e race.
  O knowledge-check detectou o delimitador de metadados ausente neste handoff.
  Corrigido e validado com knowledge-check estrito.
- 13.08 pose-project-vision-artifact 6ba65c598. R1–R3, frente de previsão e
  fluxo com evidência deste documento e responsável herdado, sem compromisso novo.
  Dez testes normais e race. Build, vet e lint estrito passaram nas duas specs.

## 14 — Modularização

Backup anterior confirmado 2cce5d15e791130ec800bacc1c2e7d49d7c8f572.
- 14.01 pose-capability-package-pilot-settings 196b155d8 e fb296c124.
  R1, R3 e R4 e parte de R2. 25 arquivos e cerca de 279 s. 34 testes
  normais e race, vet, build, lint estrito e 13 comparações byte a byte.
  A integração com os arquivos e a leitura dos lotes ainda usam o adaptador.
- 14.02 pose-engine-core-package-and-import-rule 83be9a6d2. R1 e R2, R3
  parcial. 22 testes normais e race, teste adicional do doctor, vet, build
  e lint estrito passaram. Treze pares CLI idênticos e 59989 bytes MCP
  idênticos em três respostas stdio. Faltam outros processos e comparação
  integral de índices e bundles. A auditoria continua no adaptador.
Último backup confirmado ab9f7e228232058346a4477de3746cb5f71be2ba.
- 14.03 pose-engine-architecture-docs e43f48037. Mapa de fluxos e guarda
  de READMEs, oito testes, 32 links relativos, vet, build e lint estrito.
- 13.04 pose-next-work-queue 60c62a402. Inventário da rota direta corrigido,
  três testes passaram.
- 14.04 pose-delivery-and-index-leave-the-cli fef5fa939. R1 parcial
  (registros Git, comparação de artefatos, projeção e mapa de módulos).
  Coleta completa, construção do grafo e publicação ainda nos adaptadores.
  R2 já tipado e R4 coberto. 18 testes normais e race, vet, build e lint
  estrito. R3 pendente. Em cópias de Harne8 1a523ef5 ambas as versões recusam
  surface:harne8-abm-insights por diretório ausente e preservam 12 arquivos.
  Comparação no POSE em curso na cópia de 60c62a402.
Último backup confirmado 386b985f1d862c6a610c6886d100b23640c0355b.
- 14.05 pose-review-package-selection-decision-audit fa2caec14. R1–R4,
  decisão terminal pura com digest interno e quatro arquivos para os bundles.
  191 funções preservadas. 22 testes normais e race, vet, build e lint estrito.
  closeout-check manteve saída 1, 21444 bytes e as limitações de frescor.
  MCP stdio preservou 101818 bytes. Selagem somente em fixture. A seleção
  dos fatos e a auditoria de frescor ainda usam o adaptador.
- 14.06 pose-delegation-package ccbf78c70. R1 e R3 parciais, R2 coberto.
  Roteamento, espera, ambiente, provas e limites extraídos. Persistência e
  execução permanecem nos adaptadores, inclusive o subprocesso MCP.
  26 testes normais e race incluindo os goldens, vet, build e lint estrito.
  Comparação extra de delegate ls em curso após timeout de 70 s na base.
  A geração anterior de índice do POSE excedeu 300 s. Nova tentativa em
  cópia isolada sem limitar o tempo de execução do comando.
Último backup confirmado b3824812f017c4c67e479c971332181c2a533acf.
- 14.04 Atualização de R3. Na cópia do POSE 60c62a402, os executáveis
  anterior e novo recusaram pose-clean-activation-evidence pelo mesmo digest
  show/3. Mesma saída, mesmos nove arquivos. Também foram iguais as recusas
  no Harne8. Continuam sem prova de publicação bem-sucedida.
- 14.06 A base excedeu também 480 s em delegate ls no POSE, sem comparação
  completa dessa listagem. As fixtures CLI/MCP passaram.
- 14.07 pose-specs-and-roadmaps-package d02b328ff. R1 e R2 parciais,
  R3 coberto. Parse de specs e marcos, identidade, trace e follow-ups.
  Faltam ciclo de escrita e integração dos leitores de specs divididas.
  32 testes normais e race, CLI e MCP idênticos nas leituras descritas na spec.
- 14.08 pose-release-package f52423289. R1 e R2 parciais, R3 coberto.
  SemVer, política e fragmentos, notas, checksums e manifestos. Corte,
  tags e publicação ainda no adaptador. 26 testes normais e race, 307195
  bytes idênticos no MCP de changelog, sem release.
- 14.09 pose-federation-package 0ce83fe1f. R1 e R2 parciais, R3 coberto.
  Grafo de xrefs, manifesto e gravação de transferências. A guarda estática
  cobre escritas diretas via os nos adaptadores conhecidos. Faltam efeitos
  indiretos e coordenação. 52 testes normais e race em fixtures.
- 14.10 pose-validate-leaves-the-cli 0e68006b2. R1 e R2 parciais, R3
  coberto. Matriz e execução concorrente extraídas. Processo, carry e
  persistência permanecem no adaptador. 23 testes normais e race. Relatórios
  de sucesso e falha equivalentes salvo tempo e identidade de cada binário,
  conferida por SHA-256. Build, vet e lint estrito passaram nas quatro specs.
- 14.06 complemento. A versão anterior excedeu 480 s em delegate ls e
  resume --dry-run no POSE. Sem comparação de tempo com a candidata.
  Cinco recusas MCP e a falta de argumento CLI coincidiram.
- 14.11 pose-mcp-server-thin-adapter 4508decf1. R1 e R2 cobertos.
  Transporte e autenticação separados, registro tipado. R3 parcial,
  faltam capacidades além de suggest e followups na paridade HTTP/CLI.
  30 testes normais e race. MCP stdio equivalente em 62.408 bytes.
- 14.12 pose-store-facade-retired 686301c85. R1 e R2 parciais, leitor de
  changelog extraído. R3 contado por AST incluindo ponteiros em produção.
  833 métodos na base, 847 antes da extração e 845 depois dela. 12 testes
  normais e race. MCP stdio equivalente em 307.195 bytes.
- 14.13 pose-cli-tests-run-in-parallel 10c7c9f00. R1–R3 parciais.
  Contexto por invocação e quatro testes paralelos. Em cinco repetições
  do recorte, 1,617 s antes e 1,028 s depois. Não extrapolar para a suíte.
  14 testes normais e race. 13 comparações de saída e código de retorno
  idênticas, inclusive erros. Faltam consumidores globais, migração
  restante e medição integral. Build, vet e lint estrito passaram nos
  três itens. A dependência 14.10 continua em andamento.

Último SHA confirmado antes deste lote ea4ae3e907483e3cc2e4c83e8f8ce32d2ae37fbe.

## 15 — Reconciliação histórica em 2026-12-28

Último SHA confirmado na entrada 539d47e5eae50c638883d05010e7d5fed46806c1.
As oito specs já estavam iniciadas, sem impedimento em start --status,
com lint estrito aprovado. Os hashes abaixo identificam implementação
prévia. As contagens são testes de topo por execução, repetidos com
-race. Nenhum veredito formal foi alterado.

- 15.01 pose-check-warnings-are-real, 11 testes aprovados em cada modo.
  cedf06f43, e157f70f9 e cb99c9a5e. R1–R5 cobertos por auxiliares e fixtures
  de changelog, merge, avaliação e retirada. Registro v6.3.0 presente. R6 com
  bash -n e leitura do fallback gh. Sem executar fechamento ou jornada de
  instalação externa.

- 15.02 pose-operator-flow-gaps-of-2026-12-15, 10 testes aprovados em cada modo.
  34cca1cdb e b082c25de. R1–R6 cobertos por casos de remoção no índice,
  saída e limites de falha, sinais, descritores e retenção de log.

- 15.03 pose-batch-review-checks-out-the-batch-head, 3 testes aprovados em cada modo.
  79aeffb08 e 128843a99. R1–R4 com checkout, proveniência e opções em
  fixture local. R5 depende de revisão real em lote e medição posterior.

- 15.04 pose-a-failed-package-is-named, 2 testes aprovados em cada modo.
  de747ce8d. R1 exercitado inclusive na ausência de teste individual falho.

- 15.05 pose-delivery-graph-asks-git-once, 3 testes aprovados em cada modo.
  ca422c795. R1 com ancestralidade por processo e consulta de referências
  abreviadas. R2 histórico de 16/12, 29.747 para 10.653 processos e 141 para
  90 s. Sem nova geração integral do índice.

- 15.06 pose-review-runs-are-decoded-once-per-process, 3 testes aprovados em cada modo.
  9bbcb9428. R1–R3 com decodificação, isolamento das cópias e leitura
  limitada. R4 histórico de 16/12, 861 para 652 s. Sem novo check integral.

- 15.07 pose-slow-test-variants-run-in-parallel, 1 testes aprovados em cada modo.
  f12be8a8f e bb503ee77. R1 com 38 variantes e isolamento por cópia de ambos
  os repositórios. De 21,410 s para 8.215s 8.162s 8.549s, mediana 8.215s. Race
  25,263 s. Build e vet passaram. Último SHA anterior confirmado
  45dd36a6eb5d8f7163040e8ce8ecfeaebbca3094.

- 15.08 pose-validate-derives-integration-checks, 4 testes aprovados em cada modo.
  6084ef114. R1–R4 cobertos pelos registros de fatias, cobertura e filtros.
  R5 histórico de 16/12 com 203 derivações e 244 aprovações, de 321 para
  212 s. Sem executar validação ampla nesta rodada.

### Inventário das specs abertas

Em 28/12 havia 91 em andamento e 10 em rascunho. A classificação cruza
requisitos, rastros, histórico Git e testes presentes no código. Os números
na coluna Commit identificam uma alteração de referência,
sem pretensão de listar toda a implementação. A fração conta os requisitos
que a própria spec registra como satisfeitos sobre o total de IDs, inclusive
os retirados. Ela não constitui novo veredito de validação.

Para as 23 specs além da fila numerada, o POSE forneceu contexto e confirmou
início prévio. As 23 passaram em lint estrito, sem follow-ups abertos no
relatório. O teste marcado com † passou nesta rodada com e sem -race.
Nos outros itens o exemplo identifica uma referência de rastreabilidade.
Consulte as seções de cada frente para os recortes de teste efetivos.
A frente 15 somou 60 execuções de testes de topo por modo, 58 nomes
distintos, excluídas as repetições de desempenho. Não se executaram
fechamentos, revisões independentes nem publicação de versões.

- R — Implementação e testes existentes, faltando revisão (64).
- P — Implementação parcial (20).
- B — Bloqueada por dependência ou pré-condição externa (13).
- T — Implementação existente, faltando testes ou execução nativa (4).
- Implementação pendente sem dependência conhecida (0).
- Candidata a fechamento formal posterior (0 promovidas nesta etapa).

| Spec | Classe | Rastro | Commit | Teste ou pendência |
| --- | --- | --- | --- | --- |
| [pose-a-failed-package-is-named](../project/specs/2026-12-16-pose-a-failed-package-is-named.md) | R | 1/1 | de747ce8d | `TestAPackageThatFailedWithNoTestIsNamed` |
| [pose-attention-read-under-a-second](../project/specs/2026-12-02-pose-attention-read-under-a-second.md) | R | 3/3 | f47b1ddcd | `TestProjectionIsReadOnlyAndNavigableToItsSource` |
| [pose-batch-review-checks-out-the-batch-head](../project/specs/2026-12-02-pose-batch-review-checks-out-the-batch-head.md) | B | 4/5 | 79aeffb08 | `TestDelegateReviewChecksOutTheBatchHead` · R5 exige lote real |
| [pose-brief-ties-every-conclusion-refusal](../project/specs/2026-11-10-pose-brief-ties-every-conclusion-refusal.md) | R | 3/3 | 4583cc87c | `TestEveryMessageThePreflightCanRefuseWithIsStatedByTheBriefOrExempt` |
| [pose-capability-package-pilot-settings](../project/specs/2026-12-02-pose-capability-package-pilot-settings.md) | P | 3/4 | fb296c124 | `TestSettingsImportBoundary` · pendente R2 |
| [pose-check-warnings-are-real](../project/specs/2026-12-16-pose-check-warnings-are-real.md) | R | 6/6 | cb99c9a5e | `TestAClosedSpecGetsItsFragmentOnce` |
| [pose-checks-route-to-the-runtime-by-default](../project/specs/2026-11-10-pose-checks-route-to-the-runtime-by-default.md) | R | 4/4 | 6009c64f1 | `TestAutomaticRoutingPreservesCheckResults` |
| [pose-cli-tests-run-in-parallel](../project/specs/2026-12-02-pose-cli-tests-run-in-parallel.md) | P | 0/3 | 10c7c9f00 | `TestInvocationIsolatesRootsAndRouting` · pendente R1, R2, R3 |
| [pose-condition-response-and-work-metrics](../project/specs/2026-10-13-pose-condition-response-and-work-metrics.md) | R | 8/8 | e313e3c2f | `TestConditionMetricsIntervals` † |
| [pose-delegate-picker-fish-and-glyph-follow-ups](../project/specs/2026-11-10-pose-delegate-picker-fish-and-glyph-follow-ups.md) | R | 3/3 | c1f844965 | `TestThePickerPreviewIsOnePOSIXWordTheLoginShellCanParse` |
| [pose-delegation-package](../project/specs/2026-12-02-pose-delegation-package.md) | P | 1/3 | ccbf78c70 | `TestRouteDelegationStepsInOrder` · pendente R1, R3 |
| [pose-delivery-and-index-leave-the-cli](../project/specs/2026-12-02-pose-delivery-and-index-leave-the-cli.md) | P | 2/4 | fef5fa939 | `TestDeliveryChangeFraming` · pendente R1, R3 |
| [pose-delivery-ci-observation-is-a-setting](../project/specs/2026-12-11-pose-delivery-ci-observation-is-a-setting.md) | R | 3/3 | 6ea80e6bb | `TestSettingsCIObservation` |
| [pose-delivery-graph-asks-git-once](../project/specs/2026-12-16-pose-delivery-graph-asks-git-once.md) | R | 2/2 | ca422c795 | `TestTheBaselineAncestorsAreListedOnce` |
| [pose-engine-architecture-docs](../project/specs/2026-12-02-pose-engine-architecture-docs.md) | R | 4/4 | e43f48037 | `TestCapabilityReadmes` |
| [pose-engine-core-package-and-import-rule](../project/specs/2026-12-02-pose-engine-core-package-and-import-rule.md) | P | 2/3 | 83be9a6d2 | `TestCoreDirection` · pendente R3 |
| [pose-estimate-capacity-scenarios](../project/specs/2026-12-02-pose-estimate-capacity-scenarios.md) | B | 0/3 | — | calibração de 13.02 |
| [pose-estimate-throughput](../project/specs/2026-12-02-pose-estimate-throughput.md) | P | 2/4 | c1b118e42 | `TestEstimateCommitted` · pendente R3, R4 |
| [pose-evidence-ledgers-keyed-by-scope](../project/specs/2026-12-02-pose-evidence-ledgers-keyed-by-scope.md) | R | 6/6 | 751342076 | `TestEvidenceRecordOfNamesEveryRecordAndNothingElse` |
| [pose-federation-package](../project/specs/2026-12-02-pose-federation-package.md) | P | 1/3 | 0ce83fe1f | `TestArtifactGraphSharedDAGChecksLongestPath` · pendente R1, R2 |
| [pose-flow-automated-dispatch](../project/specs/2026-12-02-pose-flow-automated-dispatch.md) | B | 0/3 | — | isolamento e revalidação |
| [pose-flow-policy-settings](../project/specs/2026-12-02-pose-flow-policy-settings.md) | R | 4/4 | 299e1d61f | `TestFlowPolicyAliases` |
| [pose-followup-metadata-and-routing-integrity](../project/specs/2026-10-13-pose-followup-metadata-and-routing-integrity.md) | R | 8/8 | 37e03eb0d | `TestFollowupMetadataCalendar` † |
| [pose-gates-run-in-process](../project/specs/2026-12-02-pose-gates-run-in-process.md) | R | 3/3 | 9aa1c3046 | `TestSkillsGateRepositoryTiming` |
| [pose-governance-git-reads-batched-by-commit](../project/specs/2026-11-10-pose-governance-git-reads-batched-by-commit.md) | R | 3/3 | 26557cc35 | `TestGovernanceHistoryMergeEquivalence` |
| [pose-governance-ledgers-indexed-by-scope](../project/specs/2026-11-17-pose-governance-ledgers-indexed-by-scope.md) | R | 9/9 | bc00202dd | `TestLedgerSelectionDistinctFilters` |
| [pose-history-attribution-baseline](../project/specs/2026-12-06-pose-history-attribution-baseline.md) | R | 5/5 | 73a6dffce | `TestHistoryBaselineJudgesOnlyLaterChanges` † |
| [pose-index-commits-carry-pose-index](../project/specs/2026-12-15-pose-index-commits-carry-pose-index.md) | R | 4/4 | 949ca7f6e | `TestPublishCommitsTheIndexUnderPOSEIndex` |
| [pose-index-legacy-patch-reads-are-bounded](../project/specs/2026-12-11-pose-index-legacy-patch-reads-are-bounded.md) | R | 10/10 | 76ad6ff6b | `TestRecordedTrailerPatchDigestsReuseOnlyTheSameList` † |
| [pose-index-remaining-git-reads](../project/specs/2026-12-02-pose-index-remaining-git-reads.md) | R | 3/3 | ed146811c | `TestIndexRevisionBatchEqualsIndividual` |
| [pose-instance-cache-family-follow-ups](../project/specs/2026-12-13-pose-instance-cache-family-follow-ups.md) | R | 7/7 | 0c55e12fd | `TestLockThroughExternalProjectAlias` † |
| [pose-instance-layout-migrator-follow-ups](../project/specs/2026-12-12-pose-instance-layout-migrator-follow-ups.md) | R | 6/6 | f181bb7a1 | `TestMigrationPublicationModes` † |
| [pose-instance-layout-switch](../project/specs/2026-12-02-pose-instance-layout-switch.md) | B | 9/10 | f4d83e6a7 | `TestCheckDocsFlagsAPosePathThatDoesNotExist` · R6 exige migração externa |
| [pose-instance-path-resolver-follow-ups](../project/specs/2026-12-12-pose-instance-path-resolver-follow-ups.md) | R | 4/4 | 69a7dc99f | `TestContextFutureSelection` † |
| [pose-integrated-agency-and-runtime-pilot](../project/specs/2026-10-14-pose-integrated-agency-and-runtime-pilot.md) | B | 1/10 | ec867639b | `TestIntegratedPilotRegistration` · R2–R10 exigem operadores e julgamentos reais |
| [pose-knowledge-briefing-type](../project/specs/2026-12-02-pose-knowledge-briefing-type.md) | R | 3/3 | ffcc72340 | `TestBriefingCreate` |
| [pose-mcp-server-thin-adapter](../project/specs/2026-12-02-pose-mcp-server-thin-adapter.md) | T | 2/3 | 4508decf1 | `TestTokenAuthRejectsNoHeader` · paridade das demais capacidades |
| [pose-next-work-queue](../project/specs/2026-12-02-pose-next-work-queue.md) | P | 0/6 | 60c62a402 | `TestNextWorkExclusive` · pendente R1, R2, R3, R4, R5, R6 |
| [pose-operating-practices-catalog](../project/specs/2026-12-11-pose-operating-practices-catalog.md) | R | 4/4 | e97b9f475 | `TestOperatingPracticesPagesMatchCatalog` |
| [pose-operator-flow-gaps-of-2026-12-15](../project/specs/2026-12-15-pose-operator-flow-gaps-of-2026-12-15.md) | R | 6/6 | 34cca1cdb | `TestPoseCommitTakesARemovalGitRmStaged` |
| [pose-patch-rendering-full-index-follow-ups](../project/specs/2026-12-13-pose-patch-rendering-full-index-follow-ups.md) | R | 5/5 | 8c89e6467 | `TestTrailerRangeAndOrigin` † |
| [pose-planning-and-release-narrative-reconciliation](../project/specs/2026-10-13-pose-planning-and-release-narrative-reconciliation.md) | R | 8/8 | 84c5e89b5 | `TestPublicClaimsReportsAPreparedCandidateAsPreparedNeverPublished` |
| [pose-project-vision-artifact](../project/specs/2026-12-02-pose-project-vision-artifact.md) | R | 3/3 | 6ba65c598 | `TestVisionRecord` |
| [pose-proportional-next-action](../project/specs/2026-10-13-pose-proportional-next-action.md) | R | 9/9 | 64012bfe7 | `TestProportionalNextActionCLI` † |
| [pose-release-package](../project/specs/2026-12-02-pose-release-package.md) | P | 1/3 | f52423289 | `TestReleaseRendering` · pendente R1, R2 |
| [pose-release-prepare-record-recovery](../project/specs/2026-10-14-pose-release-prepare-record-recovery.md) | R | 9/9 | 173f4f46e | `TestReleaseRecovery` † |
| [pose-release-publication-evidence-replay](../project/specs/2026-10-14-pose-release-publication-evidence-replay.md) | R | 10/10 | e77237e06 | `TestReleaseEvidenceReplay` † |
| [pose-release-scope-selection-and-exclusivity](../project/specs/2026-10-14-pose-release-scope-selection-and-exclusivity.md) | R | 8/8 | 486480a73 | `TestReleaseSelection` † |
| [pose-release-shared-sufficiency-contract](../project/specs/2026-10-13-pose-release-shared-sufficiency-contract.md) | R | 9/9 | 23881da8e | `TestReleaseSufficiencyCLI` † |
| [pose-residual-material-coverage-and-identity](../project/specs/2026-10-13-pose-residual-material-coverage-and-identity.md) | R | 8/8 | b85fa070d | `TestDocumentCoversDebtRequiresMarkerEvidence` † |
| [pose-residual-nature-commitment-and-effect](../project/specs/2026-10-13-pose-residual-nature-commitment-and-effect.md) | R | 9/9 | 3b64b89ab | `TestResidualDimensionsNature` † |
| [pose-residual-triage-and-risk-acceptance](../project/specs/2026-10-13-pose-residual-triage-and-risk-acceptance.md) | R | 8/8 | 6ede357a6 | `TestResidualTriagePreview` † |
| [pose-review-batch-asks-a-disposition-per-follow-up-follow-ups](../project/specs/2026-12-13-pose-review-batch-asks-a-disposition-per-follow-up-follow-ups.md) | R | 6/6 | fa6c01fc4 | `TestAWaitReasonNamesARealCause` † |
| [pose-review-batch-run-settles-every-member](../project/specs/2026-12-12-pose-review-batch-run-settles-every-member.md) | R | 4/4 | 789be7643 | `TestHeldApprovalNamesDependencyFix` † |
| [pose-review-batch-runs-and-closes-follow-ups](../project/specs/2026-12-13-pose-review-batch-runs-and-closes-follow-ups.md) | R | 6/6 | f574f7123 | `TestLegacyBatchDependencyStatus` † |
| [pose-review-check-time-and-output-regression-test](../project/specs/2026-11-10-pose-review-check-time-and-output-regression-test.md) | R | 3/3 | 344d1c097 | `TestReviewCheckHistoryBudget` |
| [pose-review-dispatch-takes-the-callers-clock](../project/specs/2026-12-11-pose-review-dispatch-takes-the-callers-clock.md) | R | 4/4 | 7b393ec1b | `TestCanceledGroupPlanning` † |
| [pose-review-evidence-packs-preserve-witnesses](../project/specs/2026-11-17-pose-review-evidence-packs-preserve-witnesses.md) | B | 0/7 | — | ADR e formato dos pacotes |
| [pose-review-gitlink-stores-are-bounded-at-admission](../project/specs/2026-12-11-pose-review-gitlink-stores-are-bounded-at-admission.md) | R | 5/5 | 4f4ac19d6 | `TestGitlinkLeaflessTreeAdmission` † |
| [pose-review-matrix-after-layout-migration](../project/specs/2026-12-18-pose-review-matrix-after-layout-migration.md) | R | 3/3 | 13340164f | `TestReviewMatrixAfterLayoutMigration` † |
| [pose-review-package-selection-decision-audit](../project/specs/2026-12-02-pose-review-package-selection-decision-audit.md) | R | 4/4 | fa2caec14 | `TestDecisionPrecedence` |
| [pose-review-private-placement](../project/specs/2026-12-02-pose-review-private-placement.md) | R | 4/4 | 643e53d18 | `TestReviewPrivatePlacementAccess` |
| [pose-review-round-reuses-index-and-matrix](../project/specs/2026-12-02-pose-review-round-reuses-index-and-matrix.md) | R | 3/3 | 7f0dca95a | `TestReviewRoundSpecBodyCarry` |
| [pose-review-run-reaping-beyond-linux](../project/specs/2026-11-25-pose-review-run-reaping-beyond-linux.md) | T | 1/4 | 9e549997c | `TestReviewGroupRequiresProofOfExit` · execução nativa |
| [pose-review-runs-are-decoded-once-per-process](../project/specs/2026-12-16-pose-review-runs-are-decoded-once-per-process.md) | R | 4/4 | 9bbcb9428 | `TestARunRecordIsDecodedOncePerProcess` |
| [pose-review-verification-reuses-sealed-preparation](../project/specs/2026-12-02-pose-review-verification-reuses-sealed-preparation.md) | R | 3/3 | e7377b9e2 | `TestSealedVerificationUsesCurrentInputs` |
| [pose-runtime-memo-hits-and-git-config-key](../project/specs/2026-11-10-pose-runtime-memo-hits-and-git-config-key.md) | R | 2/3 | 224930be1 | `TestHostedMemoHitsBelongToTheCommand` · R2 retirado na spec vigente |
| [pose-runtime-resource-limits-per-command](../project/specs/2026-11-10-pose-runtime-resource-limits-per-command.md) | T | 1/4 | 5058f09d9 | `TestRuntimeLimitsParseAndPropagate` · cgroup gravável e delegado |
| [pose-runtime-windows-named-pipe](../project/specs/2026-11-10-pose-runtime-windows-named-pipe.md) | T | 1/3 | faf655141 | `TestPipePolicyIsLocalAndOwnerOnly` · execução nativa Windows |
| [pose-settings-inventory-separates-settings-from-policy](../project/specs/2026-12-11-pose-settings-inventory-separates-settings-from-policy.md) | R | 4/4 | 0d6329bba | `TestSettingsInventoryFollowsRegistry` |
| [pose-setup-offers-runtime-and-sandbox-dependencies](../project/specs/2026-11-10-pose-setup-offers-runtime-and-sandbox-dependencies.md) | R | 3/3 | 62c777ec0 | `TestSetupOffersOptionalDependencies` |
| [pose-slow-test-variants-run-in-parallel](../project/specs/2026-12-16-pose-slow-test-variants-run-in-parallel.md) | R | 1/1 | bb503ee77 | `TestMilestoneSubjectRemovalHoldsForEveryMember` |
| [pose-spec-archive-preserves-reference-history](../project/specs/2026-11-17-pose-spec-archive-preserves-reference-history.md) | B | 0/23 | — | decisão e revisão prévias de arquivamento |
| [pose-spec-catalogue-indexed-by-identity](../project/specs/2026-11-17-pose-spec-catalogue-indexed-by-identity.md) | R | 11/11 | 8aa781e6d | `TestSpecCataloguePointLookupsDoNotScanSnapshots` |
| [pose-spec-discovery-selects-active-work](../project/specs/2026-11-17-pose-spec-discovery-selects-active-work.md) | P | 7/9 | 224afbccc | `TestSpecsDiscoveryV2` · pendente R4, R9 |
| [pose-spec-phase-events](../project/specs/2026-12-02-pose-spec-phase-events.md) | P | 2/4 | 5edf69a94 | `TestSpecPhasesTimeline` · pendente R1, R3 |
| [pose-specs-and-roadmaps-package](../project/specs/2026-12-02-pose-specs-and-roadmaps-package.md) | P | 1/3 | d02b328ff | `TestCatalogueProjection` · pendente R1, R2 |
| [pose-storage-artifact-classes](../project/specs/2026-12-17-pose-storage-artifact-classes.md) | R | 4/4 | 0e043faca | `TestStorageProducerCoverage` |
| [pose-storage-cleanup-plans](../project/specs/2026-12-17-pose-storage-cleanup-plans.md) | P | 1/5 | 09e599a64 | `TestStorageCleanupSafety` · pendente R1, R2, R3, R5 |
| [pose-storage-closure-record](../project/specs/2026-12-17-pose-storage-closure-record.md) | B | 0/5 | — | journal de 10.08 |
| [pose-storage-evidence-expiry](../project/specs/2026-12-17-pose-storage-evidence-expiry.md) | B | 0/6 | — | 12.03, 12.05 e política de expiração |
| [pose-storage-evidence-portability](../project/specs/2026-12-17-pose-storage-evidence-portability.md) | P | 3/4 | 53df8bb54 | `TestEvidenceDirectoryOfflineClone` · pendente R4 |
| [pose-storage-historical-verdicts](../project/specs/2026-12-17-pose-storage-historical-verdicts.md) | B | 0/5 | — | 12.04 |
| [pose-storage-housekeeping](../project/specs/2026-12-17-pose-storage-housekeeping.md) | P | 1/4 | c79108280 | `TestAutoCollectFollowsTheSetting` · pendente R1, R2, R3 |
| [pose-storage-index-publication-cost](../project/specs/2026-12-17-pose-storage-index-publication-cost.md) | R | 5/5 | 344c97668 | `TestStorageScale` |
| [pose-storage-inventory](../project/specs/2026-12-17-pose-storage-inventory.md) | R | 4/4 | 99a22678a | `TestStorageReadOnlyCLI` |
| [pose-storage-lifecycle-decision](../project/specs/2026-12-17-pose-storage-lifecycle-decision.md) | R | 5/5 | 2191ccaaf | decisão e registros documentais |
| [pose-storage-operational-residue](../project/specs/2026-12-17-pose-storage-operational-residue.md) | P | 1/4 | 07a55d42f | `TestStorageResidueCheckpoint` · pendente R2, R3, R4 |
| [pose-storage-operator-experience](../project/specs/2026-12-17-pose-storage-operator-experience.md) | B | 0/4 | — | 12.05 |
| [pose-storage-pack-adoption](../project/specs/2026-12-17-pose-storage-pack-adoption.md) | B | 0/5 | — | 12.02 e adoção |
| [pose-storage-producer-lifetimes](../project/specs/2026-12-17-pose-storage-producer-lifetimes.md) | P | 1/4 | 698a8c5c9 | `TestValidationScratchIsolated` · pendente R1, R2, R4 |
| [pose-storage-reference-closure](../project/specs/2026-12-17-pose-storage-reference-closure.md) | R | 4/4 | 8cfef9cc3 | `TestStorageReferencesExplainAndRevalidate` |
| [pose-storage-retention-profiles](../project/specs/2026-12-17-pose-storage-retention-profiles.md) | R | 5/5 | 622f6bfc5 | `TestStorageRetentionCLI` |
| [pose-storage-rollout](../project/specs/2026-12-17-pose-storage-rollout.md) | B | 0/6 | — | 12.03, 12.07, 12.09 e orçamentos |
| [pose-storage-scale-benchmarks](../project/specs/2026-12-17-pose-storage-scale-benchmarks.md) | P | 2/4 | 6085bf204 | `TestStorageScale` · pendente R2, R3 |
| [pose-store-facade-retired](../project/specs/2026-12-02-pose-store-facade-retired.md) | P | 1/3 | 686301c85 | `TestGetChangelogUnreleasedAndReleases` · pendente R1, R2 |
| [pose-trace-records-mutation-witnesses](../project/specs/2026-12-15-pose-trace-records-mutation-witnesses.md) | R | 3/3 | b5cc1fde0 | `TestTraceMutationsBindOnlyExplicitTests` |
| [pose-validate-derives-integration-checks](../project/specs/2026-12-16-pose-validate-derives-integration-checks.md) | R | 5/5 | 6084ef114 | `TestATestRecordIsReadStrictly` |
| [pose-validate-jobs-progress-docs-and-regressions](../project/specs/2026-12-02-pose-validate-jobs-progress-docs-and-regressions.md) | R | 4/4 | 3507535a1 | `TestValidationConcurrentOutputLimits` |
| [pose-validate-leaves-the-cli](../project/specs/2026-12-02-pose-validate-leaves-the-cli.md) | P | 1/3 | 0e68006b2 | `TestDispatchDeferredAndCancelled` · pendente R1, R2 |
| [pose-worktree-conversion-policy-is-fixed](../project/specs/2026-12-08-pose-worktree-conversion-policy-is-fixed.md) | R | 4/4 | 7e63bde79 | `TestFixedReviewConversion` † |

## 07.03.R2 — Repetição após 15 em 2026-12-28

Frente 15 confirmada no GitHub em 4bb7902af9818379c84fccc38cec3e79613efdd2.
Último SHA de implementação confirmado no GitHub — e464c55c2eb2f6d774d7a902a10c4dbd706f9450.

A spec pose-attention-read-under-a-second permanece em andamento.
Em 4bb7902af, medianas quentes de 6,732 e 2,825 s, frias de 7,206 e
3,058 s, na base e na candidata. Perfil separado de CPU, 4,42 s de
amostras. Em de069a834 a política passou a ser analisada por digest,
projeto e produtor na operação. A leitura e a auditoria continuam por
consumidor. Os 26 testes com e sem race passaram. Isoladamente a mudança
não demonstrou o objetivo a frio (3,107 s).

Em e464c55c2 o lote de consultas literais usa o commit completo e apenas
as faltas no cache disparam a leitura. Sem conservar a árvore fora da
travessia. Em erro, sobreposição de caminhos ou excesso de limites voltam
as leituras individuais. 29 testes com e sem race, vet, build da CLI,
lint estrito e TestAttentionHarne8 passaram. No rastreamento separado,
143 chamadas ls-tree para o commit caíram para uma. O total de processos
Git foi de 1.643 em b080b4a45 para 930 e depois 788.

| Regime | Base b080b4a45 em segundos | Candidata em segundos | Medianas |
| --- | --- | --- | --- |
| Quente | 6,611 / 6,507 / 6,457 / 6,578 / 6,674 | 2,529 / 2,626 / 2,507 / 2,455 / 2,473 | 6,578 → 2,507 |
| Frio aproximado | 7,304 / 7,136 / 7,549 | 3,057 / 2,743 / 2,795 | 7,304 → 2,795 |

Quente exclui a primeira leitura de cada CLI (6,539 e 2,781 s).
No frio, POSIX_FADV_DONTNEED por arquivo regular antes de cada execução,
em pares alternados, sem garantia de descarte pelo kernel. Houve uma
amostra fria acima de 3 s. Não é um teto garantido. Meta de 1 s pendente.
Os 18 relatórios preservaram as 881 obrigações, digest local e projeção
normalizada, incluindo as seis limitações, complete false e freshness
unknown. Harne8 1a523ef5 limpo. Sem nova alegação de validação integral.
