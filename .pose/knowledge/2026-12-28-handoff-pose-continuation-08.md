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

Backup de implementação conferido com ls-remote e rev-parse em
fbcff36f372c53f9cc5a9b38400591ca53420201.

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

## Next checks

Retomar 08.04.R1 quando houver cgroup delegado com cpuset, cpu, memory e io.
Para 11.04 ainda faltam história integral de provas, pico completo e ensaio
na máquina de referência com decisão de orçamento. Manter a ordem da fila
do registro anterior nas demais frentes e conservar as condições de 15.03.

## Risks

A carga compartilhou o executor com builds e leituras Git. O pico amostrado
é limite inferior. A série não demonstra regressão contra outra máquina.
O artifact-check de pose-storage-scale-benchmarks encontrou a recusa
histórica show/3 de pose-clean-activation-evidence. Nenhuma prova alterada.
A conferência de destinos de diagnóstico não torna a escrita atômica
contra trocas externas de arquivo.

## Next owner

Mantenedores do POSE.
