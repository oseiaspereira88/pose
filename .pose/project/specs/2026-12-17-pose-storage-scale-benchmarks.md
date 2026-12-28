---
slug: pose-storage-scale-benchmarks
status: in-progress
created_at: 2026-12-17
completed_at:
depends_on: pose-storage-inventory
priority: 4
components: pose-mcp
task_type: feature
delivers: capability:storage-scale-benchmarks
surface: standard
---

# Spec: Orçamento de crescimento e simulação longitudinal

## 1. Intent

### Goal
Medir o custo de anos de uso com cargas reproduzíveis antes de mudar o formato dos registros.

### Business value
O salto de 273,5 MB para 1.217 MB em trinta dias ocorreu durante uma mudança de uso. Uma extrapolação linear não qualifica o produto.

### Constraints
Preserve as instâncias sem adoção e os contratos selados. Siga as condições do [roadmap](../roadmaps/pose-storage-sustainability.md) e da [ADR do contrato base](../adr/2026-12-17-storage-lifecycle-and-historical-verification.md). A prioridade ordena trabalho disponível, sem substituir dependências.

### Non-goals
Não depender de um fornecedor, dados privados, rede ou de armazenar os corpora gerados no repositório.

## 2. Requirements

- R1: Gerar histórias determinísticas com 100, 1.000, 10.000 e 50.000 specs, sementes e relógio fixos. Variar proporção ativa, rodadas recusadas, emendas, releases e provas compartilhadas.
- R2: Medir bytes e arquivos incrementais por fechamento, tamanho do pacote Git, memória máxima, leituras, p50/p95 de descoberta ativa, verificação individual, check global, espaço transitório e tempo de restauração.
- R3: Publicar o protocolo, máquina de referência, repetições, dispersão, folgas e tetos numéricos versionados antes de comparar formatos. CI curta usa as duas menores escalas e a qualificação completa exige as quatro.
- R4: Com trabalho ativo fixo e histórico multiplicado por dez, impedir varredura global de transcripts na consulta de um escopo. Reprovar divergência de vereditos, orçamento excedido ou amostra incompleta.

## 3. Technical Plan

### Affected areas
Integrar o cenário de armazenamento ao harness existente em `scripts/bench_governance.py`. Separar custo de preparação, operação fria, operação quente e auditoria global. Contar bytes efetivamente lidos e identidades observadas. Guardar apenas sementes, resumo agregado e limites aprovados. Usar fixtures efêmeras com falhas e cleanup confinado.

### Artifacts
- created: .pose/execution/starts/pose-storage-scale-benchmarks.json
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/surface_check.go
- created: pose-mcp/internal/cli/storage_scale_test.go
- created: scripts/test_bench_pose_storage.py
- modified: tests/hygiene/temp-cleanup.pins
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/scale.json
- created: .pose/knowledge/reports/pose-storage-retention/2026-12-17/scale.md
- modified: scripts/bench_governance.py
- created: scripts/bench_pose_storage.py
- created: scripts/pose-storage-budgets.json
- modified: .pose/governance/validation-matrix.json

### Delivery targets
- capability:storage-scale-benchmarks module:pose-mcp profile:composed-capability entrypoint:scripts/bench_governance.py

## 4. Tasks

- [x] Construir gerador e oráculo de resultados.
- [ ] Medir baseline e aprovar orçamentos.
- [x] Separar a regressão curta da qualificação de escala. Registrar o check `storage-scale` na matriz e publicar a medição completa para o corte do roadmap.

## 5. Decisions

Congelar a referência antes do ensaio. Alterar tetos em revisão separada, com custo e motivo explícitos.

## 6. Validation

### Strategy
Executar duas sementes equivalentes e comparar contagens. Injetar uma leitura extra de todo o histórico, um caso acima do teto e uma amostra censurada por timeout. Cada regressão deve ser visível mesmo quando o tempo médio melhora.

### Deterministic checks
Execute `pose lint-spec pose-storage-scale-benchmarks --strict --ready-check`. Antes de implementar, rode `pose assess discover --if-stale --component pose-mcp`. Valide o módulo com `pose validate --strict --module pose-mcp` e os casos acima.

### Execution log

2026-12-28 — knowledge:pose-continuation-09. R2. Medição exploratória isolada por clone destacado limpo ed6916c77, binário desse corte, check --no-reuse --json. Uma execução, 952,030 s, wait4 ru_maxrss 3.790.816 KiB, /proc do processo principal registrou 103.101.259.144 rchar e 24.672.571 syscr. Saída 1. Dos 590 erros, 575 de insumos de índice divergentes, 14 de release e um de entrega show/3. Sem qualificação. Novo modo storage --history DIR --expect-head SHA --timeout 3600 exige árvore limpa antes e depois e três sucessos por padrão. Oito controles Python e smoke de 100 e 1.000 passaram.

- 2026-12-28 — R2, knowledge:pose-continuation-08. O campo sampled_peak_session_rss_kib soma RSS por sessão Linux em cada amostra, incluindo filhos Git simultâneos. Processos breves podem escapar e páginas compartilhadas podem contar várias vezes. Mantido o teto anterior sobre ru_maxrss. Sete controles passaram, incluindo dois filhos com alocações simultâneas. Smoke de 100 e 1.000 com três repetições registrou 55.840 e 59.928 KiB no lint global. Execução concorrente com check, sem qualificação dos tetos.

- 2026-12-28 — R2 e R3. Cada repetição restaura em destino novo com `git clone --no-local`. O campo histórico restore_ms continua sendo o primeiro clone. As distribuições clone e restore_git_verified separam a transferência do total até confirmar HEAD, fsck completo e árvore limpa. Ambas usam primeiro tempo, mediana posterior, p50, p95 por posto e desvio padrão amostral. O censo de blocos ocorre fora do cronômetro após a primeira verificação. Seis controles passaram, incluindo divergência na segunda cópia. Sem orçamento novo nem qualificação de provas.

- 2026-12-28 — R2, retomada de knowledge:pose-continuation-07. Com 100 specs, dividir o estoque encerrado por 90 incluía um arquivo e 547 bytes preexistentes por encerramento. O gerador desconta a versão em andamento de cada spec e conta cada prova compartilhada uma vez. Os campos incrementais acompanham as médias brutas, que continuam sujeitas aos mesmos limites. Cinco controles Python passaram, incluindo censos independentes em cinco tamanhos. O ensaio curto com três repetições mediu 2812,61 e 2814,03 bytes incrementais por encerramento com 100 e 1000 specs.

- 2026-12-27 — Na escala de 50 mil, o lint global excedeu 240 s ao acionar o fallback acima de 10 mil registros por consulta. A passagem serial usa VisitSpecs, reconfere as identidades e os corpos e limita o reuso à spec e ao projeto visitados. Passaram 10 testes localizados também com race, build e vet da CLI. TestGovernanceOperationPerformanceCapturesTrailersOnce falha igualmente em b080b4a45 e nesta branch (26, 34, 46 processos Git contra 23, 31, 43).

- 2026-12-17 — A verificação de higiene da matriz encontrou três hashes anteriores a d97a72829. Revistos os pontos de criação com mktemp e os handlers EXIT do instalador, do teste de instalação e da medição de quickstart. Os três continuam confinando a limpeza aos próprios temporários. Renovados apenas esses hashes pelo procedimento do teste, sem modificar os scripts.

### Requirement trace

- R1 [satisfied] test:TestStorageScale
- R2 [deferred-integration: pico amostrado é limite inferior e lint global não qualifica todo check de uma história de provas reais]
- R3 [deferred-integration: orçamentos candidatos aguardam aprovação e execução na máquina de referência]
- R4 [satisfied] test:TestStorageScale test:TestStorageLintVisitBinding

## 7. Final Report

### Delivered scope
O [protocolo e a baseline](../../knowledge/reports/pose-storage-retention/2026-12-17/scale.md) registram as quatro cargas, com os mesmos commits em duas gerações. Para medir o binário real sem dependência de produção, o harness fica em Python com integração pelo teste Go da CLI. A primeira tentativa revelou uma varredura repetida no lint global. O conjunto de slugs e a resolução de raízes agora duram uma invocação. O teste de regressão e os controles negativos passaram. A aprovação dos orçamentos, a captura do pico transitório e a equivalência com histórias de prova reais continuam pendentes.

### Qualificação localizada em 2026-12-27

Com 6085bf204 e 4778a8cbf, quatro controles Python e o comando
`python3 -B scripts/bench_pose_storage.py --binary /workspace/bin/pose --qualification`
passaram em Linux x86-64, Go 1.26.11, quatro CPUs de quota e 16 GiB.
Foram três repetições por comando com dez specs ativas e limites originais.
A primeira execução antes da correção de escala excedeu 240 s em lint global.
Depois da correção duas séries chegaram à restauração em todas as escalas.
A última série desativou manutenção concorrente do Git no commit sintético.
Ela compartilhou o executor com a preparação de 11.07. Não usar como referência
de hardware. Cada execução monitora a pasta de temporários do filho e os dois
arquivos de saída em intervalos de pelo menos 2 ms. O maior valor observado
pode perder arquivos breves, desvinculados ou criados em outras pastas.

| Specs | Lint global p50 ms | p95 ms | Pico amostrado do lint em bytes | Clone ms |
|---:|---:|---:|---:|---:|
| 100 | 60 | 73 | 4096 | 22 |
| 1000 | 146 | 147 | 4096 | 736 |
| 10000 | 1235 | 1268 | 4096 | 3503 |
| 50000 | 5965 | 8258 | 4096 | 17460 |

### Ensaio localizado em 2026-12-28

Em 252f3ee9e e 178f83a75, com a CLI 7.4.1-dev da base 3f2c07c72,
`python3 -B scripts/bench_governance.py storage --qualification` retornou
zero. Linux amd64, Go 1.26.11, quota de quatro CPUs, 16 GiB, overlay,
três repetições por operação. Houve compilações e outras leituras Git
simultâneas. Não inferir regressão ou aprovação na máquina de referência.
O acréscimo médio foi de 1,678 arquivo por encerramento nas quatro cargas.
Tempos em milissegundos, p50/p95. Verificação Git inclui o clone.

| Specs | Bytes adicionais por encerramento | Pack em bytes | Ativas | Lint individual | Lint global | Inventário | Clone | Verificação Git |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 100 | 2812,61 | 34944 | 19/20 | 32/37 | 42/46 | 35/39 | 96/117 | 111/133 |
| 1000 | 2814,03 | 355944 | 42/52 | 93/110 | 198/217 | 144/250 | 324/426 | 380/492 |
| 10000 | 2815,48 | 3571317 | 247/260 | 791/860 | 1903/1933 | 767/863 | 3816/4106 | 4211/4600 |
| 50000 | 2816,50 | 17880831 | 4058/4772 | 9844/11613 | 13407/13730 | 7062/7697 | 27981/28443 | 29245/30220 |

Com 50 mil specs, máximos do lint global de 162752 KiB de RSS, 146843135
bytes em rchar e 603593 chamadas em syscr. Os 4096 bytes transitórios
observados são limite inferior. rchar inclui cache. Lint e fsck não verificam
a história completa de provas. Os tetos candidatos permanecem inalterados.
