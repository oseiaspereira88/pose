---
slug: pose-worktree-check-ignores-personal-autocrlf
status: in-progress
created_at: 2026-12-03
completed_at:
supersedes:
depends_on:
remediates:
priority: 5
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:worktree-check-ignores-personal-autocrlf
---

# Spec: A verificação do checkout selado ignora o core.autocrlf pessoal

## 1. Intent

### Goal

A verificação de que um checkout não divergiu do commit compara os arquivos com a conversão que o projeto declara, nunca com a configuração pessoal de quem roda o motor.

### Business value

Na rodada 2 da revisão de `pose-review-groups-share-a-session` (2026-12-03), dois runs delegados falharam com "the run changed files in the sealed worktree" em três `.tsv` commitados com CRLF, sem que o revisor tivesse mudado nada: com `core.autocrlf=input` na configuração global, `git hash-object --path` converte CRLF em LF e o hash deixa de ser o do blob.

### Constraints

As conversões que o projeto declara em `.gitattributes` continuam valendo.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Um arquivo commitado com CRLF não diverge num checkout limpo quando a configuração pessoal tem `core.autocrlf=input`, e uma mudança real nesse arquivo continua sendo achada.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- created: pose-mcp/internal/pose/worktree_autocrlf_test.go
- created: .pose/specs/2026-12-03-pose-worktree-check-ignores-personal-autocrlf.md
- created: pose-mcp/internal/pose/git_stream_equals_test.go
- created: pose-mcp/internal/pose/stream_equals_bounds_test.go

### Delivery targets
- capability:worktree-check-ignores-personal-autocrlf module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_dispatch.go

## 5. Decisions
- D1: Um arquivo rastreado está inalterado quando seus bytes são exatamente o que um checkout do blob escreve (`git cat-file --filters --path=<caminho>`) sob os atributos do projeto, com a conversão de fim de linha desligada ou ligada (`core.autocrlf=false` ou `true`). As configurações pessoais que mudam o que um checkout escreve ficam fixas: `core.autocrlf`, `core.eol=native`, `core.safecrlf=false` e `core.attributesFile` apontando para o dispositivo nulo. O `git status`, que compara sob a configuração pessoal, não reabre um arquivo que essa comparação deu como inalterado. (Revisto na rodada 23, N81–N84 e N87.)

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste com repositório temporário e configuração global isolada (`GIT_CONFIG_GLOBAL`); o teste falha sem a correção.

### Requirement trace
- R1 [satisfied] test:TestWorktreeDivergenceIgnoresPersonalAutocrlf

### Execution log
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N6, N7 e N11 reabrem N1 e N2 adiados; ficam follow-ups com os demais.
- 2026-12-07 (revisão em lote, rodada 10, de confirmação: só bloqueia achado alto ou regressão das correções recentes; o resto fica follow-up): N1 e N2 (configuração pessoal e atributos ambientes na verificação do checkout) não são regressões das correções recentes e ficam follow-ups, com os baixos.
- 2026-12-04 (revisão em lote, run rrn-9c4224b26252345a): 1 bloqueio — um checkout novo sob `core.autocrlf=true` grava CRLF para um blob LF e era dado como alterado. Um arquivo agora conta como inalterado quando bate com o blob sem conversão ou com a conversão da configuração; uma edição real não bate com nenhum dos dois (teste `TestWorktreeDivergenceIgnoresAutocrlfTrueCheckout`, que reprova sem a correção).
- 2026-12-03: reproduzido no clone de fechamento (os `.tsv` de `.pose/reports/spec-archive-study/` divergiam num worktree recém-criado); o teste falha sem a correção e passa com ela.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: os quatro achados pedem a mesma mudança — uma política de conversão fixa no checkout e na verificação — e esperam juntos, com o motivo abaixo.
- 2026-12-10 (rodada 23, N81–N84 e N87):
- N81, N82, N84: a comparação agora confere os bytes do disco contra o checkout do blob (`cat-file --filters`) sob os atributos do projeto, com `core.autocrlf` false ou true. Antes ela normalizava os bytes e comparava hashes.
- As configurações pessoais ficam fixas: `core.eol`, `core.safecrlf` e `core.attributesFile` no dispositivo nulo. A segunda comparação deixou de usar a configuração ambiente.
- Linhas mistas, que nenhum checkout escreve, contam como mudança.
- N83: o `git status` não reabre um arquivo só modificado na árvore cujos bytes a comparação deu como o checkout.
- N85 deixa de existir: o erro de cada comparação é devolvido.
- N87: a D1 foi reescrita para o comportamento atual.

Testes novos: `TestPersonalAttributesDoNotDecideTheComparison`, `TestStatusDoesNotOverruleTheMaterializedComparison` e `TestNormalizedBytesAreNotACheckout`. As mutações (atributos pessoais, status sem reconciliação, só uma conversão) reprovam.
- 2026-12-10 (rodada 24): N91 (atributos) e N92. O checkout dos bytes esperados roda com `GIT_ATTR_NOSYSTEM=1`, fixando o arquivo de atributos do sistema como o pessoal já era. A saída é comparada enquanto chega e não é lida além do tamanho do arquivo mais um byte: a primeira diferença encerra o processo. Teste: uma saída de 2 GB contra 4 bytes termina em milissegundos. A parte dos filtros do N91 virou o follow-up N91-Filters, porque fixá-los marcaria todo arquivo LFS como alterado.
- 2026-12-11 (rodada 26, Autocrlf11StreamError): ao achar diferença o comparador matava o git e descartava o resultado do Wait, então uma falha de conversão depois de uma saída já diferente virava desigualdade comum, e o stderr se perdia. Agora a diferença fecha a saída; um fim por pipe quebrado (SIGPIPE ou 141) é a parada deliberada, e qualquer outra saída é um GitSnapshotError com até 4 KiB de stderr. TestStreamEqualsReportsTheCommandsOwnFailure; duas mutações mortas.
- 2026-12-11 (rodada 26, rejulgamento por mérito): Autocrlf11ReadLimit a leitura em fluxo nunca passa de um byte além do esperado; Autocrlf11FixtureRead o fixture confere o ReadFile e falha (não pula) se o checkout não converteu; Autocrlf11FixtureCoverage o fixture força um stat miss e o conteúdo convertido continua sem divergência. Ficam: Autocrlf11Clock (prazo do chamador exige passar contexto por toda a cadeia de WorktreeDivergenceFor, e os filtros externos continuam fora do alcance do motor), Autocrlf11AttributeCoverage e Autocrlf11FilterPolicy (o isolamento de filtros foi adiado no D1 para preservar o LFS).
- 2026-12-11 (rodada 27, N12WaitAfterMismatch, N12UnsafeDiagnostic): depois de uma diferença, fechar a saída não para uma conversão que já não escreve; o fim dela é esperado por materializedMismatchGrace (5 s) e depois ela é morta, e a diferença vale. O erro de uma conversão que falha não carrega mais o texto do stderr (texto externo que um run persiste), só o código de saída e quantos bytes o stderr teve. TestAMismatchDoesNotWaitOnASilentConversion e TestAFailedConversionKeepsItsStderrOut; as duas mutações reprovam.

## 7. Final Report

### Delivered scope
A comparação do checkout selado ignora o `core.autocrlf` pessoal.

### Validation
Teste de unidade; a revisão delegada que falhava volta a rodar.

### Requirement trace

- R1 [satisfied] test:TestWorktreeDivergenceIgnoresPersonalAutocrlf test:TestWorktreeDivergenceIgnoresAutocrlfTrueCheckout test:TestPersonalAttributesDoNotDecideTheComparison test:TestStatusDoesNotOverruleTheMaterializedComparison test:TestNormalizedBytesAreNotACheckout

### Follow-ups
- [open] D1 and the sealed-checkout contract still depend on the verification-time autocrlf setting (batch review round 12, N31). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 still fails for an unchanged CRLF blob with no project text rule when a personal attributes file supplies one (batch review round 12, N32). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 remains exposed through ambient status even after materialized hashing is corrected (batch review round 12, N33). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fallback introduced by 075f43443 accepts a mixed-ending edit even when the setting stays true throughout (batch review round 12, N34). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Return the existing typed snapshot error for a failed verification hash (batch review round 12, N35). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Propagate a verification context if a second comparison remains (batch review round 12, N36). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Align the decision and final report with the fixed conversion policy (batch review round 12, N37). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check a fresh checkout and force a stat-cache miss without changing the file bytes (batch review round 12, N38). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] D1 and the sealed-checkout contract: the fallback makes the verdict depend on the verification-time core.autocrlf setting (batch review round 11, N6). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 and the project-attributes constraint: the pinned hash still consults ambient attributes (batch review round 11, N7). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A failed second hash falls through to ordinary divergence (batch review round 11, N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] D1 and the final report describe a verifier independent of personal settings, while the fallback uses them (batch review round 11, N9). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The autocrlf=true fixture ignores the checkout-file read error and skips when CRLF is absent (batch review round 11, N10). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 and the project-attributes constraint also apply to the status path (batch review round 11, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The R1 edit assertion checks the combined status-and-materialization result with ordinary index flags (batch review round 11, N12). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The fallback adds a second Git process for every mismatching regular file (batch review round 11, N13). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The new fallback uses whatever personal core.autocrlf is active at verification (batch review round 10, N1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R1 and the project-attributes constraint: both hash invocations use Git's ambient attribute sources (batch review round 10, N2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The new fallback discards its subprocess error and reports ordinary worktree divergence instead (batch review round 10, N3). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] D1 describes only the pinned comparison (batch review round 10, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The autocrlf=true fixture discards the read error and skips when the read buffer has no CRLF (batch review round 10, N5). (owner:@pose-maintainers crit:low review:2027-01-31)
- [spawned: pose-worktree-conversion-policy-is-fixed] Checkout and verification use one fixed conversion policy that excludes ambient attributes and keeps the project's declared conversion, compare against the bytes that policy materializes, and keep staged and untracked evidence (batch round 14, N41 to N44): waits because it replaces how the snapshot reads the worktree, which needs its own spec with the conversion matrix as fixture. (owner:@pose-maintainers crit:low review:2027-01-31)
- [covered: pose-worktree-conversion-policy-is-fixed] Verification that does not depend on the personal configuration present when it runs (batch round 20, N501).
- [covered: pose-worktree-conversion-policy-is-fixed] Isolate personal attributes from the hash comparison, as personal autocrlf is (batch round 20, N502).
- [covered: pose-worktree-conversion-policy-is-fixed] Reconcile ambient tracked status with the pinned materialization comparison instead of appending it (batch round 20, N503).
- [covered: pose-worktree-conversion-policy-is-fixed] Compare with the bytes the expected checkout materializes, not normalized equality, so a line-ending-only change is seen (batch round 20, N504).
- [open] N91-Filters: the expected-byte checkout still runs the filter drivers personal and system configuration define; pinning them would read every Git LFS file as changed, so the choice between isolation and LFS support needs a decision (batch review round 24, N91). (owner:@pose-maintainers crit:low review:2027-01-31)
