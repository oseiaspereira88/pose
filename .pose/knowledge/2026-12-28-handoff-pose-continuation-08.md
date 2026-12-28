---
type: handoff
slug: pose-continuation-08
owner: @pose-maintainers
sensitivity: public-internal
created_at: 2026-12-28
last_reviewed_at: 2026-12-28
expires_at: 2027-01-27
source_refs:
  spec: "spec:pose-storage-scale-benchmarks"
  workflow: .pose/governance/workflows/feature.md
  commands:
    - "pose state --attention --json"
    - "python3 -B scripts/test_bench_pose_storage.py"
    - "python3 -B scripts/bench_governance.py storage --qualification"
    - "pose lint-spec pose-storage-operational-residue --strict"
  external_sources: []
---

# Continuidade do POSE após o PR #237

## Context

Última conferência em 2026-12-28. Sucessor de knowledge:pose-continuation-07,
ainda vigente até 2027-01-26. A branch dev/pose-continuation-08 começou em
3f2c07c72935ae1faef892a65744de38b2acc423, merge de b080b4a45 e 3d562827e.
Linux amd64, quota de quatro CPUs, 16 GiB, Git 2.56.1, Go 1.26.11,
GOMAXPROCS=4, CLI 7.4.1-dev, schema 2. Trabalho localizado sem fechamento.

## Current state

O contexto, estado de início e lint estrito foram consultados para os 37
itens da fila até 15.03. Os lints passaram com avisos de dependências
em andamento. 10.08 continua draft. A avaliação de pose-mcp foi executada
sem incorporar a atualização automática dos relatórios à implementação.

- 08.04 pose-runtime-resource-limits-per-command R1, R2 e R4. Cinco testes
  de contrato Linux passaram. TestMeasureRuntimeResourceLimits foi pulado.
  A montagem cgroup2 em /sys/fs/cgroup é ro, sem pai delegado gravável.
  Nenhuma confirmação de throttling. 08.06 pose-runtime-windows-named-pipe
  R1–2 exige ACL, SID e ciclo de vida no Windows.
- 09.03 pose-review-run-reaping-beyond-linux R1, R2 e R4 exige macOS e
  Windows. 09.07 pose-integrated-agency-and-runtime-pilot R2–10 exige
  operadores reais e julgamento independente.
- 10.03 pose-spec-discovery-selects-active-work R4 e R9 depende do arquivo
  físico. 10.06 pose-instance-layout-switch R6 exige adoção externa.
  10.08 pose-spec-archive-preserves-reference-history R1 aguarda revisão,
  decisão sobre a ADR proposta em 17/11 e testes de composição e paridade
  SYNC no consumidor. Harne8 não foi alterado.
- 11.04 pose-storage-scale-benchmarks R2–3. 252f3ee9e desconta o custo
  preexistente. 178f83a75 mede três clones independentes com verificação
  por escala. 26dea1b57 registra distribuições e recursos nas quatro
  escalas. Seis controles Python e TestStorageScale passaram. Com 50 mil,
  2816,50 bytes incrementais por encerramento, lint global p50/p95 de
  13,407/13,730 s e restauração verificada de 29,245/30,220 s.
- 11.07 pose-storage-operational-residue R2–4. 1751543c5 protege checkpoints
  compartilhados e exercita falha de remoção. f4d667823 protege a rotação.
  fecea230c oferece candidatos históricos ao planejador em modo de retenção.
  Não aplicar remoção retrospectiva. A recuperação histórica depende
  de autorização e revalidação sob trava. Faltam outros produtores e ensaio
  nativo do Windows. Compilação cruzada da engine em 1751543c5 apenas.
- 11.08 pose-storage-producer-lifetimes R1–2. 55b3672b4 evita que uma
  exportação diagnóstica substitua o resultado canônico por caminho ou
  vínculo existente. 86d7ed933 confere política, digest e tamanho em
  clone independente. Faltam outros produtores, selos e vínculos de release.

- 11.08 R4. 85db2eb73 resolve novamente o destino pelo journal gravável
  após relocação e protege também os bytes atualizados. A seleção de
  armazenamento em 86d7ed933 passou em 43 testes de topo com e sem race.
  TestStorageRelocatedResult também passou após corrigir a classificação.
- 12.01 pose-storage-evidence-portability R4. 2286aef38 deriva os três
  registros vinculados da testemunha de run v1. Recusa sessões, tarefas,
  eventos e hardlinks na restauração. A primeira execução detectou erro
  na distinção entre ausência e indisponibilidade, corrigido. Onze testes
  de evidência, inventário e relocação com e sem race. Faltam outros formatos.
- 12.02 pose-review-evidence-packs-preserve-witnesses requer ADR e formato.
  12.03 pose-storage-pack-adoption depende de 12.02 e decisão de adoção.
  12.04 pose-storage-closure-record depende do journal de 10.08.
  12.05 pose-storage-historical-verdicts depende de 12.04 e portabilidade.
- 12.06 pose-storage-cleanup-plans R1–3 e R5. e50d88ef4 revalida vínculos
  sob trava e informa falhas por item. Nove testes StorageCleanup e
  StorageResidue com e sem race, incluindo substituição após mover e falha
  de journal em fixtures. Faltam quarentena geral e demais provedores.
- 12.07 pose-storage-evidence-expiry requer 12.03, 12.05, planos e política.
  12.08 pose-storage-housekeeping R2. 0bfa1a58c limita a varredura interna
  automática por entradas, profundidade e prazo e recusa cursor inválido.
  Oito testes com e sem race. Faltam limites na listagem superior e E/S
  bloqueante, caches e medição de espaço físico liberado.
- 12.09 pose-storage-operator-experience aguarda veredictos históricos,
  planos, manutenção e descoberta. 12.10 pose-storage-rollout depende de
  12.03, 12.07, 12.09 e qualificação com orçamento aprovado.
- 13.01 pose-spec-phase-events R1 e R3. 86a7d3ccb inclui decisões com
  reservas na duração e participantes de bundles locais selados com digest
  conferido. Limite de 100 mil associações. Sem composição comprovada,
  a cobertura permanece parcial. Faltam lotes legados e casos federados.
- 13.02 pose-estimate-throughput R3–4. 12b97d281 compara distribuições de
  capacidade e esforço inclusive com médias iguais. Avalia o conjunto
  anterior fornecido, sem inferir data ausente. Faltam cortes históricos
  sem captura, pré-requisito da calibração de 13.05.
  Onze testes SpecPhases e Estimate passaram com e sem race, vet e build.
- 13.04 pose-next-work-queue R1–6. fbcff36f3 separa validação, relatório
  e correções de achados em R3–4. Sete testes NextWork com e sem race na
  engine, CLI e MCP. Faltam reserva de iniciadas, tentativas, grupos,
  expiração e mutação MCP. O start registra uma transação,
  sem prazo de posse por agente. Uma tentativa requer plano e bundle.
  13.05 pose-estimate-capacity-scenarios aguarda calibração.
  13.06 pose-flow-automated-dispatch aguarda isolamento e revalidação.
  Nenhum despacho realizado.

- 14.01 pose-capability-package-pilot-settings R2. cc21a06f1 passa
  leitura, decodificação e formação de lotes ao pacote de settings.
  Descritores e publicação ainda no adaptador. 37 testes de topo com e sem
  race. Entre fbcff36f3 e cc21a06f1, 24 pares de stdout, stderr e códigos
  iguais para ausência, full, accumulation, duplicata, versão e tamanho.
  Os seis checks estritos em fixtures incompletas retornaram 1.
- 14.02 pose-engine-core-package-and-import-rule R3. e65a2b6af usa a porta
  de processos na execução CLI, relógio no cache e custo de diretório
  comum para captura e auditoria. Vinte testes com e sem race. Restam a
  auditoria integral, outros processos e a comparação de bundles.
- 14.04 pose-delivery-and-index-leave-the-cli R1 e R3. e9beaa855 extrai
  o grafo de specs, mantendo ordem e resoluções compartilhadas. Nove
  testes com e sem race incluindo alteração durante leitura e travas de
  material federado. Para cada uma das três extrações, index --no-reuse
  em fixture local proj.index-build com uma spec retornou 0 e gerou oito
  JSON idênticos byte a byte antes e depois, inclusive generation.json.
  Faltam coleta, publicação e comparação dos repositórios completos.
  Nenhum índice gerado no Harne8.
- 14.06 pose-delegation-package R1 e R3. 24d079f60 leva filtros e
  continuidade ao pacote. Cinco testes com e sem race. Oito comparações
  de recusa iguais. O diretório privado não resolve a propriedade do
  ancestral / por nobody. Sem alterar permissões, repetir ls e resume em
  ambiente com ancestrais confiáveis. Faltam coordenação, sucesso e tempo.
  Vet e build passaram nos quatro recortes de 14.01 a 14.06. Contagem AST
  de receptores Store e *Store em produção antes de cada lote ficou em 847.

- 14.07 pose-specs-and-roadmaps-package R1–2. 1b6ee1223 lê seções
  legadas pelo leitor injetado. Doze comparações em três fixtures iguais,
  14 testes com e sem race. Faltam ciclo de escrita e outras consultas.
- 14.08 pose-release-package R1–2. fb0f18c7c particiona fragmentos sem
  consumir o conjunto autorizado. Quatro testes e cinco planos idênticos,
  três sucessos e duas recusas, apenas em fixture. Persistência e publicação
  continuam nos adaptadores. Não preparar nem publicar release real.
- 14.09 pose-federation-package R1–2. fe5ad288e move qualificação e
  comparação de xrefs. A regra AST detectou cinco casos antes ignorados
  após passar a verificar seletores de escrita indiretos. Dez testes com
  e sem race. Preview idêntico em dois projetos Git isolados, com sucesso
  e recusa por projeto indisponível. Faltam efeitos transitivos e coordenação.
- 14.10 pose-validate-leaves-the-cli R1–2. d442fcea8 separa verificações
  de alias e dependências no carry. Sete testes com e sem race. Uma
  divergência de saída no primeiro sucesso sem causa determinada. Todos
  os 18 pares das três repetições foram iguais. Faltam processos, decisão
  completa de reutilização e persistência.
- 14.11 pose-mcp-server-thin-adapter R3. e914720cf amplia de três para
  nove casos HTTP/CLI, incluindo next, catálogo, status de início e de
  release. Faltam a matriz completa e campos específicos de transporte.
- 14.12 pose-store-facade-retired R1–3. 2b1f68f6b transfere a leitura de
  entradas do catálogo para specs, com verificação de cada seção e vínculo
  à observação da revisão. Doze pares CLI idênticos. Contagem AST de arquivos
  de produção em internal/pose, todas as plataformas, receptores Store e
  `*Store`, 847 antes de cada lote até 14.12 e 845 depois. Faltam os demais
  métodos de capacidade.
  Quatorze testes com e sem race, incluindo contenção e os nove casos
  HTTP/CLI. O binário de comparação d442fcea8 precede o commit de teste
  e914720cf, sem mudança intermediária de produção.
- 14.13 pose-cli-tests-run-in-parallel R1–2. 4d4cf37e0 isola localidade
  e registro de filhos. A primeira versão recusava o byte de autorização
  no binário real. A entrada nativa foi corrigida e os nove pares de
  processos incluindo pipes foram idênticos a 2b1f68f6b. Contagem AST
  antes e depois deste lote de 845. Dez testes com e sem race. Vet e
  build passaram. Faltam subcomandos e testes globais.
  Não medir a suíte inteira nesta etapa, R3 continua pendente.
- 15.03 pose-batch-review-checks-out-the-batch-head R5 continua reservado
  à revisão real e mensuração posterior. Nenhum despacho ou revisão.
  O ensaio de registro em 14.13 exercita somente version, relacionado aos
  descritores de 15.02. Não substitui a prova de checkout nem a medição de
  lote. As 23 specs adicionais e os 58 testes distintos de 15 no registro
  anterior permanecem evidência histórica, sem nova aprovação.

Nas 15 seleções pareadas das frentes 11 a 14, os logs mostram 215
execuções de topo aprovadas por modo e 183 nomes distintos em comum,
com e sem race. Cada par pertence ao seu checkpoint. Não extrapolar para
a suíte inteira ou para aprovação da ponta. Não estão nessa soma os testes
de contrato Linux, as medições de escala, as comparações entre binários,
o ensaio do Attention nem a seleção sem race de 14.08.

O binário final passou em lint-spec --strict nas 20 specs modificadas.
Backup de implementação conferido com ls-remote e rev-parse em
4d4cf37e0c2c6e69c70a523fc3362c439564656d.

## Attention 07.03.R2

Harne8 em 1a523ef55d76f7aabae4348d81df1539d31a2480, HEAD e árvore limpa
antes e depois. Binários pré-compilados de 3f2c07c72 e 12b97d281,
processos separados, sem builds concorrentes. TestAttentionHarne8 falhou
apenas na meta quente de 3 s. Primeiras leituras de 4,429 e 4,306 s.
Em segundos, na ordem de execução de cada binário:

| Série | Base | Candidata | Medianas base / candidata |
| --- | --- | --- | --- |
| Quente | 5,108 / 4,558 / 5,106 / 4,556 / 4,228 | 4,189 / 4,532 / 4,389 / 4,677 / 4,411 | 4,558 / 4,411 |
| Fria aproximada | 5,516 / 4,497 / 4,698 | 5,160 / 4,773 / 4,825 | 4,698 / 4,825 |

Todas as 18 amostras acima de 3 s. POSIX_FADV_DONTNEED consultivo a cada
leitura fria, ordem ABBAAB. A diferença fria de 0,127 s está dentro da
dispersão observada e a mediana quente diminuiu. Sem regressão consistente
contra a base. Repetir a comparação se houver novas mudanças na projeção.
JSON completo igual nas duas versões em cada série, exceto generated_at,
observed_at, age_seconds e producer_seconds. 881 obrigações, seis limites,
complete false, freshness unknown. Identidade da visão local conferida em
leitura adicional sha256:4517df6ad0eaa5199f2ec7638f66de1f150de0668b9768ea19852e340cb3cc40.

Após 14.06, nova comparação dos mesmos processos e corpus com 24d079f60.
HEAD fixado e árvore limpa antes e depois. Primeiras leituras de 4,786 e
4,579 s. A mesma falha no limite de 3 s, com todas as leituras acima dele.
As 881 obrigações e a equivalência do JSON normalizado foram preservadas.
A série fria conservou o mesmo hash do JSON normalizado da série de 13.02.

| Série | Base | Candidata | Medianas base / candidata |
| --- | --- | --- | --- |
| Quente | 4,870 / 5,320 / 4,716 / 4,964 / 4,691 | 4,438 / 4,303 / 4,467 / 4,282 / 4,278 | 4,870 / 4,303 |
| Fria aproximada | 5,149 / 4,912 / 4,420 | 4,609 / 4,431 / 4,297 | 4,912 / 4,431 |

Última comparação entre 3f2c07c72 e 4d4cf37e0, com o mesmo protocolo,
HEAD de Harne8 verificado e status limpo antes e depois. Primeiras leituras
de 4,739 e 4,385 s. Todas as 18 leituras excederam 3 s. TestAttentionHarne8
falhou no limite da mediana quente após comparar todas as respostas.
A série fria separada passou na paridade. Nenhuma diferença de conteúdo
normalizado nas duas séries. O digest do JSON frio normalizado em Python
permaneceu igual nas três rodadas, distinto da identidade de visão acima.

| Série | Base | Candidata | Medianas base / candidata |
| --- | --- | --- | --- |
| Quente | 4,240 / 4,434 / 4,214 / 4,080 / 3,798 | 4,443 / 4,089 / 4,153 / 4,125 / 4,052 | 4,214 / 4,125 |
| Fria aproximada | 4,422 / 4,587 / 4,613 | 4,893 / 4,658 / 4,657 | 4,587 / 4,658 |

O aumento de 0,072 s na mediana fria da última rodada motivou rastreamentos
separados. A direção variou entre rodadas. Não atribuir causalidade à
mudança nem comparar diretamente esses tempos com o Cloud anterior.

Em processos separados da medição, GIT_TRACE2_EVENT contou 787 eventos
start de Git na base e 788 na candidata. As listas de argumentos variaram
em quatro chamadas adicionais e três ausentes, incluindo git log por spec.
Os perfis de CPU usaram cópias dos dois commits fora dos repositórios,
com entrada instrumentada por runtime/pprof e buildvcs desativado porque
git archive não traz o diretório Git. Amostras de CPU de 6,57 e 6,86 s,
com o mesmo conjunto de cinco funções no topo, incluindo SHA-256, cópia
de memória e chamadas de sistema. Uma amostra por binário não isola a causa.
As quatro leituras de diagnóstico preservaram a visão, as 881 obrigações,
as seis limitações, complete false, freshness unknown e o JSON normalizado
das séries frias. HEAD e status limpo de Harne8 reconferidos.

## Next checks

Retomar 08.04.R1 quando houver cgroup delegado com cpuset, cpu, memory e io.
Para 11.04 ainda faltam história integral de provas, pico completo e ensaio
na máquina de referência com decisão de orçamento. Em 11.04.R2,
medir o check completo em história autorizada de provas quando disponível.
Manter o custo do lint separado. Em 11.07.R2, integrar a recuperação
idempotente de checkpoints ao plano com autorização, trava e nova
conferência de propriedade antes de cada efeito. Em 13.04.R1,
vincular posse durável à identidade do agente sem reutilizar o registro de
start como prova de atividade. Manter a ordem e as condições de 15.03.

## Risks

A qualificação de armazenamento compartilhou o executor com builds e leituras Git. O pico amostrado
é limite inferior. A série não demonstra regressão contra outra máquina.
O artifact-check de pose-storage-scale-benchmarks encontrou a recusa
histórica show/3 de pose-clean-activation-evidence. Nenhuma prova alterada.
A conferência de destinos de diagnóstico não torna a escrita atômica
contra trocas externas de arquivo.

## Next owner

Mantenedores do POSE.
