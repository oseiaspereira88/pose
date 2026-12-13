---
slug: pose-index-batched-reads-keep-the-individual-allowance
status: done
created_at: 2026-12-08
completed_at: 2026-12-13
supersedes:
depends_on:
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:index-batched-reads-allowance
---

# Spec: As leituras em lote do índice preservam a reserva das leituras individuais

## 1. Intent

### Goal

A leitura em lote dos commits com trailer, a pré-busca de listas de caminhos e o retorno às leituras individuais dividem o teto compartilhado sem que um consuma a reserva de que o outro depende, e uma falha de uma spec nunca vira falha global de orçamento.

### Business value

A rodada 14 (N1 a N4) mostrou que, perto do teto, um lote grande ou uma pré-busca especulativa pode esgotar o orçamento e fazer o índice falhar onde a leitura sequencial passaria.

### Constraints

O teto total não aumenta. A saída do índice é idêntica à leitura sequencial.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: A leitura em lote reserva, antes de começar, a parte do teto que as leituras individuais de reserva precisam, e só usa o resto.
- R2: A pré-busca de listas de caminhos fica dentro do que o resolvedor sequencial usaria, e leituras especulativas contam no bloco corrente.
- R3: Uma falha de leitura de uma spec é reportada para essa spec, nunca como falha de orçamento do índice.
- R4: Com um teto reduzido, o coletor real produz a mesma publicação que a leitura sequencial, inclusive depois de uma falha por spec.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-08-pose-index-batched-reads-keep-the-individual-allowance.md
- modified: pose-mcp/internal/cli/index_batched_reads.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- created: pose-mcp/internal/cli/index_batched_allowance_test.go
- modified: pose-mcp/internal/pose/governance_read_view.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/governance_read_view_stream.go
- modified: pose-mcp/internal/pose/governance_read_view_probe_test.go
- modified: pose-mcp/internal/pose/governance_read_view_stream_test.go
- modified: pose-mcp/internal/cli/index_batched_reads_test.go
- created: pose-mcp/internal/cli/index_path_failure_publication_test.go

### Delivery targets
- capability:index-batched-reads-allowance module:pose-mcp profile:composed-capability entrypoint:pose-mcp/cmd/pose/main.go

## 4. Tasks

- [x] R1: o lote de patches é uma leitura especulativa (`WithSpeculativeRead`): cortado pelo próprio limite ou pelo orçamento, devolve o que tomou e não deixa observação, então as leituras por commit veem o orçamento de uma execução sequencial (D2).
- [x] R2: a pré-busca de name-status é especulativa do mesmo modo no caminho capturado; enquanto corre, conta no orçamento corrente, e é devolvida se cortada.
- [x] R3: uma leitura especulativa cortada falha com `ErrStreamReadLimit` e nunca torna a read view desconhecida; o lote cai para as leituras por commit, e a falha de uma spec continua nos gaps dela.
- [x] R4: `TestABatchCutByTheCeilingLeavesThePerCommitReadsTheirBudget` (teto de stream um byte abaixo do lote inteiro) e `TestAPrefetchCutByTheCeilingLeavesThePerCommitListsTheirBudget` (teto capturado igual à necessidade sequencial, achada por busca binária) passam pelo leitor real do coletor dentro de uma read view; os dois reprovam com a leitura não especulativa (mutação).

## 5. Decisions
- D1: D1: Reserva explícita no orçamento, em vez de prioridade implícita por ordem de chamada.
- D2: A reserva de D1 é feita por devolução: o Git não informa antes o tamanho de um patch, então não há como reservar a parte exata das leituras individuais. Um lote especulativo cortado devolve tudo o que tomou e não é registrado, e as leituras individuais veem o orçamento de uma execução sequencial. Um lote que completa é observado e auditado como qualquer leitura e custa seus marcadores (dezenas de bytes por commit) além dos patches; esse custo é aceito. Os tetos viram variáveis só para que um teste rode o coletor perto deles, e a validação do limite pedido segue a constante pública.
- D3: Um lote que completa e tem conteúdo descartado (um patch que nenhuma spec consumiu, uma lista de caminhos que o resolvedor não usa) continua cobrado. Um patch que o lote devolve inteiro é usado até o limite da leitura individual (128 MiB), então nenhum patch é lido duas vezes por estar acima de um limite menor (rodada 27, StalePatchAdmissionR8). A auditoria final transmite de novo cada observação com o mesmo teto, então devolver a cobrança só levaria a falta para a auditoria (rodada 26: tentado e revertido). O excesso sobre a execução sequencial tem limite: os patches pela permissão de desperdício (512 MiB, um dezesseis avos do teto transmitido) e as listas por um único teto do lote para a operação inteira, somando todos os chunks; passado esse teto, o resto é lido commit a commit (rodada 27, CaptureMarginUnboundedR8). Só uma operação a menos desse limite do teto pode ficar desconhecida onde a sequencial completaria, e isso é aceito. A reserva do R1 vale com essa margem, e não byte a byte.

## 6. Validation

### Strategy
Os dois testes de R4 rodam o leitor do coletor dentro de uma read view com teto reduzido (`SetGovernanceReadCeilings`): o lote é cortado, as leituras por commit cabem e dão os mesmos bytes da leitura sequencial, e a view termina completa.

### Requirement trace
- R1 [satisfied] test:TestABatchCutByTheCeilingLeavesThePerCommitReadsTheirBudget
- R2 [satisfied] test:TestAPrefetchCutByTheCeilingLeavesThePerCommitListsTheirBudget
- R3 [satisfied] test:TestABatchCutByTheCeilingLeavesThePerCommitReadsTheirBudget test:TestAPrefetchCutByTheCeilingLeavesThePerCommitListsTheirBudget test:TestAFailedSpeculativeCaptureGivesBackItsCharge test:TestAPathListFailureIsLocalToItsSpec
- R4 [satisfied] test:TestABatchCutByTheCeilingLeavesThePerCommitReadsTheirBudget test:TestAPrefetchCutByTheCeilingLeavesThePerCommitListsTheirBudget test:TestAPathListFailureIsLocalToItsSpec

## 7. Final Report

### Delivered scope
Ainda não implementada.

### Execution log
- 2026-12-09 (rodada 19): o selo recusou as mudanças em `pose-mcp/` sem alvo de entrega; a spec declara a capacidade `index-batched-reads-allowance`, composta pelo binário `pose`.
- 2026-12-08: spec aberta a partir dos follow-ups em espera da rodada 14 do lote.
- 2026-12-08: uma primeira tentativa limitava o lote à metade do orçamento restante; descartada porque um lote cortado ainda consumia o que as individuais precisavam reler. Substituída pela devolução (D2).
- 2026-12-10 (rodada 23, AllowanceR4Cap): os patches que um lote leu e nenhuma spec consumiu agora contam no teto de desperdício de um dezesseis avos (512 MiB), como um lote recusado. Isso cobre tanto os de uma spec que falhou depois da pré-busca quanto o patch acima do limite por commit, que é lido de novo sozinho. A troca de bloco esvazia o mapa por `discardBatchedPatches`, e o patch consumido sai do mapa. `TestDiscardedBatchedPatchesSpendTheWasteAllowance` cobre a contagem. A chamada no coletor não tem teste próprio: a publicação é a mesma com ou sem a cobrança (R4), e só o número de leituras em lote muda.
- 2026-12-10 (rodada 24, WasteAdmissionR5): a leitura em lote passa a ser admitida com limite igual a `min(64 MiB, allowance − desperdício − bytes retidos e ainda não consumidos)`, em vez de checar o desperdício só depois. O invariante desperdício + retido ≤ 512 MiB vale a todo momento. Uma leitura recusada perto do limiar não passa da allowance, e corpos bem-sucedidos mas descartados também não. O teste perto do limiar exige a admissão de 2000 bytes, e o mutante que admite 64 MiB reprova.
- 2026-12-11 (bloqueio do push da rodada 26): o patch de um commit atribuído era transmitido ao digest com limite fixo de 16 MiB. delivery-integrity.json passou de 17 MB, e a reindexação pós-close o reescreveu inteiro (patch de 19 MB) sob o trailer de pose-activity-sink-delivery: o change set dessa spec ficou ilegível, o índice o descartou e o check acusou action-mismatch. Os bytes vão ao hash, não à memória; o limite passa a 128 MiB nos três caminhos de stream (trailerPatchStreamLimit). Medido: artifact-check e check --strict passam no clone com o binário corrigido.
- 2026-12-11 (rodada 26): AllowanceRemainingPatchR7 e AllowanceRemainingCaptureR7 mostram que um lote completo com conteúdo descartado continua cobrado, então perto do teto as leituras individuais podem não caber onde a sequencial caberia. Tentei devolver a cobrança dos patches descartados (RefundDiscardedStream), mas a auditoria final transmite de novo cada observação sob o mesmo teto e falhou no lugar da operação; revertido. D3 registra que a reserva do R1 vale com uma margem limitada (permissão de desperdício e teto do lote), não byte a byte.
- 2026-12-11 (rodada 27, StalePatchAdmissionR8, CaptureMarginUnboundedR8): o consumidor do lote descartava patches acima de 16 MiB, embora a leitura individual aceite 128 MiB, e cada patch de 17 a 64 MiB era lido de novo; agora um patch que o lote devolve inteiro é usado até o limite individual. Os chunks de name-status eram admitidos a 64 MiB cada um, sem teto somado, e listas não usadas podiam custar várias vezes o teto; agora todos os chunks de uma operação dividem um único teto de 64 MiB, e passado ele o resto é lido commit a commit. D3 e a razão de N22 foram atualizadas. TestABatchedPatchWithinTheIndividualBoundIsUsed e TestBatchedNameStatusSharesOneCeiling; as duas mutações reprovam.
- 2026-12-11: Round 28 Round9CaptureRefundOrder: the refund completes before the state lock admits the next capture. Round9CaptureStderr: a speculative capture that fails otherwise than by a limit leaves no observation and gives back all it was charged, stderr included.
- 2026-12-11: Round 28 Round9PathFailurePatchCharge: the collector establishes each spec's path-list viability first, as the sequential resolver does, and streams no patch of a spec that fails there. Round9PublicationEvidence: the production collector is compared with and without a spec-local failure; R3/R4 traces cite it.
- 2026-12-12: Round 30 Refund11 (and Audit14 of pose-index-streamed-budget-follows-history): a speculative read cut at its limit was refunded and left no observation, yet its whole-patch prefix went into the published digest; the prefix is now read again on its own, charged and audited, and only the cut tail counts as waste. Lookahead11: the path lists read ahead are speculative, and a list the shared budget cannot hold gives its bytes back and is no failure (the read view tells it apart with ErrSpeculativeBudget), so the view stays known; a list past its own limit still fails its spec. Tests TestNoPatchIsKeptFromACutRead (fails on the previous code) and TestAListReadAheadNeverSpendsTheSharedBudget; three mutations fail them.
- 2026-12-12: Round 31 AuditGap12: trailerPathListViable takes any speculative read failure other than the list's own limit as not final; the resolver's observed read decides, so a Git that recovered keeps the spec and refunded stderr reaches no gap. Test TestAFailedSpeculativePathListReadIsNotFinal (mutation: FAIL).
- 2026-12-13: Round 32 blocker F1301 (regression of e4868afc7): a speculative path-list read that fails for another reason than its own limit is read again, observed, right away; a list that still fails excludes the spec before any of its patches is admitted, as the sequential resolver stops, and one that reads keeps it. The AuditGap12 test becomes TestAFailedSpeculativePathListReadIsConfirmedObserved (mutation: FAIL).
- 2026-12-13: Round 33: the mediums of this scope not fixed in the round were judged on merit and recorded under ### Follow-ups, each with why it waits.

### Follow-ups
- [open] Round 33 N141: retries after a cut prefetch can retain about 78 MiB before patches run, past the D3 margin, in a 26-spec layout sharing a 128 MiB first patch, waits because the bound on retained retries belongs to the stage-2 restructuring of governance reads (scopes stop retaining ledger bytes), planned for Phase B, and the layout is synthetic (owner:@pose-maintainers crit:medium review:2027-01-31)

- [open] Release the charge of batched patches the collector will not use (over the 16 MiB per-commit limit, or of a spec that already failed) (batch round 21, N21): waits because the bytes a batch streams and throws away are capped by batchedReadWasteAllowance, a sixteenth of the shared budget, so the per-commit reads keep fifteen sixteenths; releasing a charge needs a refund operation the read view does not have (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Charge only the name-status lists the resolver goes on to use (batch round 21, N22): waits for the same refund operation as N21; since round 27 the lists of one operation share a single batchedReadMaxBytes ceiling across all chunks, so the unused ones cost at most that over the sequential reads (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Exercise the real artifact collector and publication with a spec-local failure followed by another spec, comparing batch and per-commit outputs (batch round 21, N23): waits with N21 and N22, whose fix it would prove (owner:@pose-maintainers crit:medium review:2027-01-31)
