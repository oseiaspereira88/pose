---
slug: pose-index-batches-trailer-commit-reads
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 3
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:index-batches-trailer-commit-reads
---

# Spec: O `pose index` agrupa as leituras dos commits com trailer

## 1. Intent

### Goal

As leituras `git show --binary` e `git diff-tree` que o `pose index` faz por commit com trailer `POSE-Spec:` (1.517 de cada por execução no pose-dist) viram leituras agrupadas que produzem os mesmos change sets.

### Business value

O `pose index` leva de 4 a 6 min por rodada e essas leituras são o maior custo de Git restante (follow-up de `pose-check-spawns-fewer-git-processes`). Toda rodada de revisão indexa várias vezes.

### Constraints

Cada leitura agrupada só é usada quando se divide exatamente nos commits pedidos, na ordem pedida; qualquer outra coisa volta à leitura individual. Os patches passam pela leitura transmitida da visão de governança (que guarda o digest, não os bytes), porque uma captura agrupada estoura o orçamento da visão. Implementada no modo de gates adiados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Uma leitura agrupada (`git show --binary` com vários commits para os patches, `git log --no-walk=unsorted --name-status` para os caminhos) produz, para cada commit com trailer, os mesmos caminhos e conteúdos que as leituras individuais, provado por teste de equivalência com merges, renomeações e binários.
- R2: A geração publicada pelo `pose index` é byte a byte igual à de antes.
- R3: A medição no pose-dist mostra o tempo antes e depois.

## 3. Technical Plan

### Artifacts
- created: .pose/reports/2026-12-06-index-batched-reads-parity.md
- created: pose-mcp/internal/cli/index_batched_reads.go
- created: pose-mcp/internal/cli/index_batched_reads_test.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/change_set_single_pass_test.go
- modified: pose-mcp/internal/cli/delivery_later_removal_gaps_test.go
- modified: pose-mcp/internal/cli/governance_operation_performance_test.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/governance_read_view_stream_test.go
- created: .pose/reports/2026-12-04-index-batched-reads-timing.md

### Delivery targets
- capability:index-batches-trailer-commit-reads module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/artifact_integrity.go

## 5. Decisions
- D1: Os commits são marcados por um formato com NUL (`%x00POSE-COMMIT %H%x00`), que não pode aparecer num patch (o Git imprime um arquivo com NUL como patch binário em base85) nem num caminho.
- D2: Blocos de 128 commits, até 64 MiB por bloco. Um bloco que falha ou não se divide exatamente volta às leituras individuais, com os mesmos limites e erros de antes.
- D3: As outras leituras restantes (`rev-parse --verify`, `ls-tree`, `rev-list`) ficam fora: não são por commit com trailer.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste de equivalência num histórico com commit raiz, binário, renomeação, remoção, merge e um arquivo cujo conteúdo imita o cabeçalho; teste das recusas do divisor; comparação dos índices publicados no pose-dist; medição com um `git` de fachada.

### Requirement trace
- R1 [satisfied] test:TestBatchedCommitReadsEqualTheReadsOneAtATime
- R2 [satisfied] test:TestBatchedSplitsRefuseAnythingButTheRequestedOrder
- R3 [satisfied] report:.pose/reports/2026-12-06-index-batched-reads-parity.md

### Execution log
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): N1 — a pré-leitura de patches só lê commits que ainda servem a uma spec viva; N2 — as listas de caminhos não são pré-lidas para specs cujo patch falhou (commit da spec `pose-delivery-contracts-wait-localized`).
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N1 e N2 (folga do orçamento compartilhado para as leituras por commit depois de lotes recusados) refinam a franquia da rodada 7, sem caso no pose-dist; ficam follow-ups.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — os bytes transmitidos por lotes recusados contam como desperdício, e passada a franquia de 128 MiB nem metades nem outros lotes são lidos: o resto vai commit a commit, e o desperdício fica perto de 192 MiB no pior caso (teste); N4 — R3 cita o relatório fixado de paridade e tempo; N5 — o diagnóstico da auditoria nomeia o verbo do Git, depois das opções globais. Ficam N2 (debitar capturas cortadas pelo orçamento compartilhado: o corte já recusa o produtor) e N3 (refazer o caso de NUL tardio com quadro válido). A ligação no chamador real está no commit da spec `pose-delivery-contracts-wait-localized`.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito): corrigidos publication-parity-evidence (o mesmo motor, `790105e4`, com e sem as leituras em lote, publica índices idênticos byte a byte sobre a mesma entrada, `generation_id` inclusive; 197 s contra 457 s; `.pose/reports/2026-12-06-index-batched-reads-parity.md`) e timing-build-identity (o relatório novo fixa revisão e build, e o antigo aponta para ele). Fica name-status-order, à espera de uma reprodução.
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos header-terminator (um cabeçalho sem o NUL final é recusado; o de um commit vazio terminado é lista vazia), late-nul-coverage (a recusa de quadro ambíguo está documentada e um NUL solto num patch é recusado, com teste) e audit-byte-accounting (a leitura cortada no próprio limite consome esse limite do orçamento compartilhado).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-16d656347584a40e, sob a regra de convergência): nenhum achado cita um requisito. name-status-order não se reproduziu: com `diff.orderFile`, `diff.ignoreSubmodules`, `diff.relative` e `log.diffMerges` hostis, a lista em lote é igual à do `diff-tree`, commit a commit; o `diff.orderFile` passa a ser fixado como na renderização do patch, e o achado fica como follow-up à espera de uma reprodução. Os demais ficam como follow-ups.
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-7c92818f69c9cb36): IBR-1 — um corte num limite que o orçamento compartilhado reduziu volta a ser falha do orçamento, na captura e na auditoria final, e deixa a visão desconhecida (teste que reprova sem a correção); IBR-2 — o name-status em lote fixa `diff.relative`, `diff.ignoreSubmodules` e `log.diffMerges` e passa `--no-relative`, `--ignore-submodules=none` e `--diff-merges=off`, e cada lista é igual à do `diff-tree` sob configuração hostil, gitlink incluído (teste que reprova sem a correção).
- 2026-12-04 (revisão em lote, run rrn-614c919da9bd7b36): F1 — o lote de name-status fixa `log.showRoot=true`, e o commit raiz lista os caminhos como o `diff-tree --root`; F2 — uma captura que passa do próprio limite é falha só dela (`ErrStreamReadLimit`) e não deixa a visão governada desconhecida; F3 — tratado em `pose-index-streamed-budget-follows-history` (um lote por vez); F4 — o divisor exige o NUL de cada caminho, recusa caminho vazio e só aceita os status de um commit; F5 — `.pose/reports/2026-12-04-index-batched-reads-timing.md` mede o motor anterior e o atual no mesmo clone (313 s, 198 s sem reaproveitamento, 59 s com ele, os mesmos 671 digests). Os testes de F1, F2 e F4 reprovam sem a correção. F6 fica como follow-up.
- 2026-12-02: no pose-dist, 414 commits (com merges, renomeações e binários) deram bytes iguais nas duas formas antes da implementação. Depois: `delivery-integrity.json`, `spec-graph.json`, `roadmaps.json` e `releases.json` iguais byte a byte aos do motor anterior; chamadas de Git do `pose index` de 24.224 para 8.544; tempo de 258 s para 146 s. A primeira versão capturava os patches e estourou o orçamento da visão de leitura (`governance read view budget exceeded`); passou a transmiti-los. Três testes mudaram: a passada única lê os patches numa leitura agrupada; a contagem de processos de Git caiu (3 specs: 25 para 23; 6 specs: 43 para 38); a injeção de falha de histórico passou a falhar também o log agrupado, como uma falha real faria. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: os quatro achados são do mesmo desenho — a leitura em lote e a pré-busca consomem o teto compartilhado que as leituras individuais de reserva usariam — e esperam juntos, com o motivo abaixo.

## 7. Final Report

### Delivered scope
O `pose index` lê os patches e os caminhos dos commits com trailer em blocos, com resultado idêntico.

### Files and modules changed
`pose-mcp/internal/cli` (leitores agrupados e o caminho do índice).

### Validation executed
Testes de equivalência e de recusa; comparação dos índices publicados e medição no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
Um formato de saída do Git diferente em outra versão faria os blocos voltarem às leituras individuais (mais lento, não errado).
- 2026-12-08 (revisão em lote, rodada 15, run rrn-cdb4ab6272de4d7d): N1–N4 (o orçamento compartilhado entre lotes recusados, o fallback individual e as listas de nomes) são do escopo da spec `pose-index-batched-reads-keep-the-individual-allowance`, que reserva a folga do caminho individual; reclassificados pelo líder como follow-up dela, sem regressão de requisito desta spec: um corte marca o produtor como desconhecido e nunca publica um digest errado.

### Follow-ups
- [open] The new 128 MiB waste threshold caps retries but does not preserve fallback headroom (batch review round 8, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Oversized name-status batches spend from the same 512 MiB capture allowance as fallback diff-tree reads (batch review round 8, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Debit the remaining allowance for shared-cut captures and add a focused audit-budget test (batch review round 7, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Use a validly framed late-NUL regression case and align the framing rule and documentation with the intended behavior (batch review round 7, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Make the batched name-status command match diff-tree ordering and add a byte-parity regression test (batch review round 6, name-status-order). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Document that batched patch reads depend on refusing ambiguous framing, and cover a patch whose raw NUL lies past Git's binary-detection prefix (batch review F6). (owner:@pose-maintainers crit:low review:2026-12-31)
- [open] Reduzir as 2.922 chamadas `rev-parse --verify` e as 1.818 `ls-tree` que restam no `pose index` do pose-dist, agora o maior número de processos. (owner:@pose-maintainers crit:low review:2027-01-15)
- [spawned: pose-index-batched-reads-keep-the-individual-allowance] Batched reads, their fallback and the path-list prefetch keep the allowance individual reads need, and speculative reads are accounted per chunk so a per-spec failure never becomes a global budget failure, tested with the real collector under a reduced shared cap and for parity after a per-spec failure (batch round 14, N1 to N4): waits because the shared cap is redesigned once for the four, and no instance measured so far comes near it. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Refund successful batch reads that parsing rejects, as cut speculative reads are refunded (batch round 20, N701): waits because over-charging only makes the budget refuse sooner; no read passes the bound (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Charge patch prefetch bytes only for commits the per-spec path would still read after a spec-local failure (batch round 20, N702): waits because the extra charge can only stop an index earlier, never let one exceed its budget (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Charge name-status prefetch captures after path validation, not before (batch round 20, N703): waits for the same reason as N701 and N702: the accounting is conservative (owner:@pose-maintainers crit:medium review:2027-01-31)
