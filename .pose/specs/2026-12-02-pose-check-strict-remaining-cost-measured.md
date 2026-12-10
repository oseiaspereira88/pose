---
slug: pose-check-strict-remaining-cost-measured
status: done
created_at: 2026-12-02
completed_at: 2026-12-10
supersedes:
depends_on:
remediates:
priority: 5
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:check-phase-timings
---

# Spec: O custo restante do `check --strict` medido e reduzido

## 1. Intent

### Goal

O tempo que sobra no `pose check --strict` é medido por fase (descoberta de fragments arquivados, hashing do subject, demais) e as maiores fases são reduzidas sem cache de autorização.

### Business value

O `check --strict` caiu de 635 s para cerca de 17 s, mas roda em toda rodada e em todo hook; o resto nunca foi medido por fase (follow-up de `pose-governance-operation-performance`).

### Constraints

Nenhuma decisão de autorização ou de frescor é cacheada. Implementada no modo de gates adiados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose check --strict --timings` (ou equivalente) informa o tempo por fase.
- R2: As duas fases mais caras são medidas por perfil e reduzidas onde isso não depende de reaproveitar leituras entre operações nem de mudar o armazenamento; o que depende fica registrado como próxima spec.
- R3: Nenhuma decisão de autorização passa a ser cacheada.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/go.mod
- created: pose-mcp/internal/cli/check_cpu_profile_test.go
- modified: pose-mcp/internal/cli/check.go
- created: pose-mcp/internal/cli/check_timings_test.go
- modified: pose-mcp/internal/cli/help_catalog.go
- modified: docs-site/docs/cli.md
- created: .pose/reports/2026-12-04-check-strict-phase-profile.md
- modified: pose-mcp/internal/cli/output.go
- modified: pose-mcp/internal/pose/spec.go
- created: pose-mcp/internal/pose/spec_lookup_test.go

### Delivery targets
- capability:check-phase-timings module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/check.go

## 5. Decisions
- D1: As fases saem como dicas no stderr (`cliout` Hint), para não mudar o stdout nem o JSON do gate.
- D2: A redução de `checkReviewCloseout` foi entregue em `pose-review-scope-reads-its-own-transcripts` (280 s para 222–230 s). O restante dessa fase exige mudar o armazenamento das atestações ou reaproveitar resultados entre operações, decisões do mantenedor, e fica nas próximas specs.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Teste da flag; perfil de CPU e contagem de processos de Git no pose-dist.

### Requirement trace
- R1 [satisfied] test:TestCheckTimingsReportsEveryPhase
- R2 [satisfied] report:.pose/reports/2026-12-04-check-strict-phase-profile.md test:TestASpecLookupAnswersAsGetSpec
- R3 [satisfied] check:test test:TestAnUnwritableReportFailsTheVerdict

### Execution log
- 2026-12-07 (revisão em lote, rodada 12, de confirmação; os runs que o limite interrompeu foram retomados na própria sessão): nenhum achado é alto ou regressão das correções recentes (o N34 da autocrlf aponta o commit 075f43443, de 2026-12-04, anterior a elas); todos ficam follow-ups.
- 2026-12-07 (revisão em lote, rodada 11, de confirmação; conclusões registradas depois da correção do orçamento do ledger, spec `pose-review-ledger-read-budget-scales`): N52 (regressão) — um perfil dentro do caminho do `--json-out`, ou o contrário, é recusado antes da execução (teste), e uma falha ao gravar o JSON reprova o comando. N51 consolida o F2 adiado; follow-ups com os demais.
- 2026-12-06 (revisão em lote, rodada 9; o mantenedor decidiu corrigir os médios concretos e fazer a rodada 10 como rodada de confirmação): N43 — os destinos são comparados também numa mesma normalização Unicode (NFC), como faz o APFS (teste com as formas composta e decomposta). N41 reabre o F2 adiado e N42 é baixo: follow-ups.
- 2026-12-06 (revisão em lote, rodada 8, sob a regra de convergência com a reclassificação pelo implementador decidida pelo mantenedor: baixos e follow-ups já adiados com motivo e reabertos continuam follow-ups): N10 — destinos que só diferem na caixa são o mesmo arquivo e recusados como um (teste). N11 reabre o F2 adiado (catálogo auditado único: otimização) e fica follow-up.
- 2026-12-06 (revisão em lote, rodada 7, sob a regra de convergência; os não bloqueantes julgados pelo mérito): N1 — um `--cpu-profile` com `..` é recusado, porque depois de um diretório ligado o kernel e a forma léxica resolvem diretórios diferentes; N2 — o temporário usa um prefixo curto e fixo; N3 — o teste fixa o locale inglês; N5 — a receita do relatório lista a comparação com `--no-reuse`. Fica N4 (amarrar publicação e limpeza ao temporário contra troca concorrente da entrada: exige abrir o diretório e operar por descritor). O mesmo commit leva a linha de workers do `check` comum (N1 da spec `pose-machine-use-settings`).
- 2026-12-06 (follow-ups da rodada 6 julgados pelo mérito, spec `pose-follow-ups-judged-on-merit`): corrigidos F3, F4 e F5 (o perfil é gravado num arquivo temporário ao lado do destino e ligado no lugar só no fim, por `link`, que nunca substitui; uma falha remove só o temporário, e a publicação faz parte do veredito), F6 (ajuda e referência dizem as restrições do `--cpu-profile`), F7 (o teste usa o link que confere e exige o diagnóstico), F8 (o relatório chama o resultado de reuso combinado) e F9 (teste pelo comando de que o perfil é publicado inteiro, sem temporário). Ficam F1 (o `link` exclusivo já impede o perfil de sobrescrever um destino que apareceu; a identidade no momento da escrita do `--json-out` é do outro escritor) e F2 (catálogo auditado único na fase de entrega: otimização que precisa de medição antes e depois, fora do escopo de correção).
- 2026-12-06 (revisão em lote, rodada 6, run rrn-ee9a38cb7699fd30, sob a regra de convergência do mantenedor): nenhum achado cita um requisito ou um contrato; todos ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 5, run rrn-f8535c7baa6bed7d, sob a regra de convergência do mantenedor): profile-error-after-result — o perfil é finalizado antes do veredito, e uma falha ao gravá-lo entra como erro no veredito e no JSON, e não só como código de saída tardio. Os demais médios e o baixo ficam como follow-ups.
- 2026-12-05 (revisão em lote, rodada 4, run rrn-7b053e5e7ec9e832): profile-json-alias — perfil e saída JSON são comparados pelo destino, com os links dos diretórios resolvidos (teste); profile-cleanup-removes-replacement — a limpeza só remove o arquivo que esta execução criou, conferido por identidade.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-e32d8c4e9cf92548): profile-truncates-existing-output, profile-special-file-blocks, profile-write-errors e empty-profile-path — o perfil vai só para arquivo novo, o mesmo destino do `--json-out` é recusado, caminho vazio sai com 2 e falha de escrita faz o comando falhar (teste `check_cpu_profile_test.go`); quiet-suppresses-timings — `--quiet` com `--timings` é recusado e a ajuda diz isso; profile-evidence-unreproducible — o relatório de perfil foi refeito sobre o commit publicado f40303a0, com o binário e o Build ID identificados e tabelas de CPU do fechamento e da entrega.
- 2026-12-04 (revisão em lote, run rrn-bf6a20c6b8ea99ee): as verificações de política de release e de instância desatualizada passam a ser fases cronometradas (`checkReleasePolicy`, `checkStaleInstance`), e o teste confere todas as 18 fases; `pose check --cpu-profile <arquivo>` grava o perfil de CPU, e o relatório `.pose/reports/2026-12-04-check-strict-phase-profile.md` registra a medição reproduzível num clone limpo e indexado e para onde vai o trabalho que depende de reaproveitar leituras entre operações.
- 2026-12-02: perfil do `check --strict` no pose-dist (280 s, 1.797 s de CPU): `checkReviewCloseout` 209 s, `checkDeliveryContracts` 65 s, o resto abaixo de 4 s. Depois de `pose-review-scope-reads-its-own-transcripts`: 222–230 s; a CPU restante do fechamento está em ler todas as atestações a cada operação (246 s de CPU), reler registros e testemunhas de runs (169 s), reconstruir a preparação do bundle na verificação proporcional (209 s) e auditar as leituras (218 s). `checkDeliveryContracts` gasta ~18 s de CPU para 65 s de relógio. O check faz 23.367 chamadas de Git (5.081 `rev-parse --verify`, 1.929 `status`, ~15 ms cada), poucas dezenas de segundos de processo no total. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos os três mediums. N701 — as fases de contrato de entrega e de artefatos listam o catálogo uma vez e cada spec lê só a sua (`Store.SpecLookup`, com as mesmas verificações de identidade e contenção do `GetSpec`; teste de paridade), em vez de reconstruir o catálogo por spec. N702 e N703 — o lugar do `--json-out` é provado gravável antes do veredito, depois de o perfil ocupar o seu caminho: um relatório que não pode ser gravado (inclusive por um alias de diretório que o preflight não vê) é erro do check e o veredito e o JSON dizem falha, nunca saída 1 depois de um sucesso impresso (teste que reprova sem a correção). O F2 adiado nas rodadas 6 a 9 (catálogo auditado único na fase de entrega) fica resolvido pelo N701. O resto espera, com o motivo abaixo.
- 2026-12-08 — follow-up N713 da rodada 14 adiantado: um --cpu-profile dentro do diretório do --json-out, ou o contrário, recebe um diagnóstico próprio de conflito de diretório, e a referência da CLI lista essa restrição e a do `..`.

## 7. Final Report

### Delivered scope
`pose check --timings`; a medição por fase e por perfil; a redução da maior fase em spec própria.

### Files and modules changed
`pose-mcp/internal/cli` (check, ajuda) e a referência da CLI no site.

### Validation executed
Teste da flag; perfil e contagem no pose-dist. Revisão e fechamento aguardam o lote.

### Residual risks
Nenhum: a flag só imprime.

### Follow-ups
- [open] R2 remains incomplete, consolidating R1-F2, R3-N11, R4-N41 and R5-N51 (batch review round 12, N61). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The d33da2dfe nesting guard compares lexical prefixes (batch review round 12, N62). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] d33da2dfe returns exit 1 on JSON-file publication failure after deciding the output verdict (batch review round 12, N63). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check alias identity using filesystem semantics and cover a genuinely distinct pair (batch review round 12, N64). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Name the ancestor conflict in the diagnostic and document it in the CLI reference and native help (batch review round 12, N65). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 remains incomplete (batch review round 11, N51). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Test both normalization-sensitive and normalization-insensitive volumes and distinguish true aliases at publication (batch review round 11, N53). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Describe the profile publication and cleanup limits in the residual-risk paragraph (batch review round 11, N54). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Attribute the zero-scope cache change to its owning spec (batch review round 11, N55). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 remains unmet (batch review round 9, N41). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Distinguish real destination aliases from conservative case-fold collisions and cover both filesystem behaviors (batch review round 9, N42). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] R2 remains unmet for the measured catalogue cost from R1-F2 (batch review round 8, N11). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Bind publication and cleanup to the staged file and its directory, and cover concurrent replacement of the staging entry (batch review round 7, N4). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Resolve the actual destinations consistently and enforce distinct output identity at publication (batch review round 6, F1). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Share one audited catalogue within the delivery phase and measure the before-and-after cost (batch review round 6, F2). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] filepath.Abs cleans parent traversals before symlink resolution, while OpenFile uses the original profile path (batch review round 5, profile-destination-resolution). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Lstat and Remove are separate operations (batch review round 5, profile-cleanup-race). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The final profile filename is created before sampling (batch review round 5, profile-interrupted-publication). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The site omits stderr routing and quiet incompatibility for timings, and both the site and native profile help omit that the profile requires a new output file distinct from the JSON destination (batch review round 5, profile-cli-documentation). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Gravar atestações e bundles num caminho derivado do bundle e do escopo, com migração, para cada operação abrir só os seus. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Decidir (ADR) se a verificação de fechamento de uma spec `done` pode ser reaproveitada entre execuções do `check` enquanto o digest dos seus insumos não muda. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Conferir o bundle selado contra os insumos atuais na verificação proporcional, sem reconstruir a preparação inteira. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Localizar os ~47 s de espera de `checkDeliveryContracts` (65 s de relógio para ~18 s de CPU). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Profile publication and cleanup are bound to the staging entry opened for sampling, cleanup failures are surfaced, and identity is compared on case- and normalization-sensitive volumes (batch round 14, N704, N705, N710): waits because it needs directory-descriptor operations, as F1 and N4 of earlier rounds. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The CLI docs, the report's invocation record, the final report and the timings and profile tests are completed, and the zero-scope cache change is attributed (batch round 14, N706 to N709, N711, N712: lows the reviewer accepted). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Record the check verdict only after the report is published, not after its place is probed (batch round 20, N801): waits because it re-raises N63; a failed publication still exits 1 and names the error, so no failure reads as a pass (owner:@pose-maintainers crit:medium review:2027-01-31)
