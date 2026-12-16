---
slug: pose-instance-path-resolver
status: done
created_at: 2026-12-02
completed_at: 2026-12-14
supersedes:
depends_on: pose-instance-layout-decision, pose-instance-relocation-journal
remediates:
priority: 24
components: pose-mcp
task_type: refactor
surface: standard
delivers: capability:instance-path-resolver
---

# Spec: Resolvedor de caminhos por família e versão de layout

## 1. Intent

### Goal

Todo leitor e escritor do motor obtém caminhos de `.pose/` por um resolvedor por família (`project`, `governance`, `execution`, `evidence`, `delivery`, `knowledge`, `cache`) que lê a `layout_version` em `.pose/project.json`.

### Business value

Hoje os caminhos de `.pose/` estão espalhados como literais pelo motor; migrar o layout sem um ponto único exigiria tocar cada leitor duas vezes. Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

### Constraints

Nesta spec o resolvedor devolve os caminhos atuais para a versão 1; a versão 2 é a do layout novo. Um motor que não conhece a versão para com instrução clara.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: Os caminhos sob `.pose/` passam pelo resolvedor (`InstanceRel`, `InstancePath`); um teste de fonte impede que a contagem de literais fora dele cresça em qualquer arquivo, e a contagem só diminui até zero.
- R2: `.pose/project.json` declara `layout_version`; ausente vale 1.
- R3: Um motor diante de uma `layout_version` maior que a que conhece recusa com a instrução de atualizar.
- R4: Com a versão 1, saídas e índices ficam idênticos byte a byte.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/relocation_journal_test.go
- created: pose-mcp/internal/cli/skills_link_layout_test.go
- created: pose-mcp/internal/cli/validate_output_alias_test.go
- created: pose-mcp/internal/mcpserver/layout_guard_test.go
- modified: pose-mcp/internal/mcpserver/server.go
- created: pose-mcp/internal/pose/instance_layout.go
- created: pose-mcp/internal/pose/instance_layout_test.go
- created: pose-mcp/internal/pose/testdata/pose_path_literals.json
- modified: pose-mcp/internal/pose/governance_read_view_capture.go
- created: pose-mcp/internal/cli/install_layout_guard_test.go
- modified: pose-mcp/internal/cli/adoption_metrics.go
- modified: pose-mcp/internal/cli/amend.go
- modified: pose-mcp/internal/cli/artifact_integrity.go
- modified: pose-mcp/internal/cli/assess.go
- modified: pose-mcp/internal/cli/capability_triggers.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/cli.go
- modified: pose-mcp/internal/cli/closeout_verdict_cache.go
- modified: pose-mcp/internal/cli/configuration_review.go
- modified: pose-mcp/internal/cli/docs_review.go
- modified: pose-mcp/internal/cli/doctor.go
- modified: pose-mcp/internal/cli/historycheck.go
- modified: pose-mcp/internal/cli/index.go
- modified: pose-mcp/internal/cli/index_generation_build.go
- modified: pose-mcp/internal/cli/init.go
- modified: pose-mcp/internal/cli/init_delegation.go
- modified: pose-mcp/internal/cli/insights.go
- modified: pose-mcp/internal/cli/install.go
- modified: pose-mcp/internal/cli/lintspec.go
- modified: pose-mcp/internal/cli/machinery.go
- modified: pose-mcp/internal/cli/maintenance.go
- modified: pose-mcp/internal/cli/onboarding.go
- modified: pose-mcp/internal/cli/portfolio_projection.go
- modified: pose-mcp/internal/cli/publicclaims.go
- modified: pose-mcp/internal/cli/release_lifecycle.go
- modified: pose-mcp/internal/cli/report.go
- modified: pose-mcp/internal/cli/review_closeout.go
- modified: pose-mcp/internal/cli/rule_extension_resolver.go
- modified: pose-mcp/internal/cli/scaffold.go
- modified: pose-mcp/internal/cli/spec_format.go
- modified: pose-mcp/internal/cli/stack_seed.go
- modified: pose-mcp/internal/cli/start.go
- modified: pose-mcp/internal/cli/state_providers.go
- modified: pose-mcp/internal/cli/state_refresh.go
- modified: pose-mcp/internal/cli/suggest.go
- modified: pose-mcp/internal/cli/surface_check.go
- modified: pose-mcp/internal/cli/update_dryrun.go
- modified: pose-mcp/internal/cli/validate.go
- modified: pose-mcp/internal/cli/validate_scope.go
- modified: pose-mcp/internal/mcpserver/pagination.go
- modified: pose-mcp/internal/mcpserver/validate_orchestration.go
- modified: pose-mcp/internal/pose/action_resolution.go
- modified: pose-mcp/internal/pose/artifact_ref.go
- modified: pose-mcp/internal/pose/artifact_ref_test.go
- modified: pose-mcp/internal/pose/artifacts.go
- modified: pose-mcp/internal/pose/assessment_freshness.go
- modified: pose-mcp/internal/pose/capabilities.go
- modified: pose-mcp/internal/pose/capability_catalog.go
- modified: pose-mcp/internal/pose/changelog_policy.go
- modified: pose-mcp/internal/pose/changelogs.go
- modified: pose-mcp/internal/pose/closeout_adr_associations.go
- modified: pose-mcp/internal/pose/closeout_plan.go
- modified: pose-mcp/internal/pose/closeout_receipt.go
- modified: pose-mcp/internal/pose/delegated_review_request.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/delegation_policy.go
- modified: pose-mcp/internal/pose/delivery_integrity.go
- modified: pose-mcp/internal/pose/delivery_surface.go
- modified: pose-mcp/internal/pose/design_basis.go
- modified: pose-mcp/internal/pose/discovery.go
- modified: pose-mcp/internal/pose/docs.go
- modified: pose-mcp/internal/pose/docs_review.go
- modified: pose-mcp/internal/pose/dor_policy.go
- modified: pose-mcp/internal/pose/extensions.go
- modified: pose-mcp/internal/pose/federated_acceptance.go
- modified: pose-mcp/internal/pose/followups_parse.go
- modified: pose-mcp/internal/pose/governance_outcomes.go
- modified: pose-mcp/internal/pose/governance_write_guard.go
- modified: pose-mcp/internal/pose/index_generation.go
- modified: pose-mcp/internal/pose/insights.go
- modified: pose-mcp/internal/pose/integration.go
- modified: pose-mcp/internal/pose/knowledge.go
- modified: pose-mcp/internal/pose/legacy_inventory.go
- modified: pose-mcp/internal/pose/obligation_projection.go
- modified: pose-mcp/internal/pose/principal_keys.go
- modified: pose-mcp/internal/pose/project_file.go
- modified: pose-mcp/internal/pose/recorded_change_sets.go
- modified: pose-mcp/internal/pose/release_archive.go
- modified: pose-mcp/internal/pose/release_candidate.go
- modified: pose-mcp/internal/pose/release_lifecycle.go
- modified: pose-mcp/internal/pose/reports.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_plan.go
- modified: pose-mcp/internal/pose/roadmaps.go
- modified: pose-mcp/internal/pose/settings.go
- modified: pose-mcp/internal/pose/spec.go
- modified: pose-mcp/internal/pose/spec_facts.go
- modified: pose-mcp/internal/pose/spec_transfer.go
- modified: pose-mcp/internal/pose/start.go
- modified: pose-mcp/internal/pose/start_lock.go
- modified: pose-mcp/internal/pose/state.go
- modified: pose-mcp/internal/pose/techdebt.go
- modified: pose-mcp/internal/pose/test_catalog.go
- created: pose-mcp/internal/pose/review_subject_classes.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/cli/delegate_wait.go
- modified: pose-mcp/internal/pose/delegated_review_adoption.go
- modified: pose-mcp/internal/pose/git_snapshot_integrity.go
- modified: pose-mcp/internal/pose/pointers.go
- modified: pose-mcp/internal/pose/release_claimed_fragments.go
- modified: pose-mcp/internal/pose/release_manifest_integrity.go
- modified: pose-mcp/internal/cli/delegate_review_group_test.go
- modified: pose-mcp/internal/pose/remediation_lineage.go
- modified: pose-mcp/internal/pose/review_operation_view.go
- modified: pose-mcp/internal/pose/review_policy_baseline.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/action_recovery.go
- modified: pose-mcp/internal/pose/action_request.go
- modified: pose-mcp/internal/pose/delegated_verdicts.go
- modified: pose-mcp/internal/pose/delegation_active.go
- modified: pose-mcp/internal/pose/delegation_hook.go
- modified: pose-mcp/internal/pose/delegation_release.go
- modified: pose-mcp/internal/pose/legacy_ledger.go
- modified: pose-mcp/internal/pose/material_binding.go
- modified: pose-mcp/internal/pose/operation_files.go
- modified: pose-mcp/internal/pose/review_attempt_ledger.go
- modified: pose-mcp/internal/pose/review_attribution.go
- modified: pose-mcp/internal/pose/review_conclusions.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/governance_read_view_git.go
- modified: pose-mcp/internal/pose/relocation_journal.go
- created: pose-mcp/internal/cli/repo_instance_path_test.go
- created: pose-mcp/internal/pose/repo_instance_path_test.go
- modified: pose-mcp/internal/cli/close_trace_gate_test.go
- modified: pose-mcp/internal/cli/contribute_hints_test.go
- modified: pose-mcp/internal/cli/launcher_parity_test.go
- modified: pose-mcp/internal/cli/machine_channel_test.go
- modified: pose-mcp/internal/cli/release_line_claims_test.go
- modified: pose-mcp/internal/cli/spec_surface_test.go
- modified: pose-mcp/internal/cli/trace_lint_test.go
- modified: pose-mcp/internal/cli/validate_carry_test.go
- modified: pose-mcp/internal/cli/validation_matrix_patterns_test.go
- modified: pose-mcp/internal/pose/claude_sandboxed_profile_test.go
- modified: pose-mcp/internal/pose/claude_sandboxed_review_test.go
- modified: pose-mcp/internal/pose/cleanup_corpora_test.go
- modified: pose-mcp/internal/pose/graph_cache_measure_test.go
- modified: pose-mcp/internal/pose/project_label_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/scaffold/locale_coverage_test.go
- modified: pose-mcp/internal/scaffold/manual_locale_parity_test.go
- modified: examples/demo/capture.py
- modified: pose-mcp/internal/cli/distributed_instructions_parity_test.go
- modified: pose-mcp/internal/cli/skills_check.go
- created: pose-mcp/internal/pose/layout_one_identity_test.go
- modified: pose-mcp/internal/pose/delegated_review_adoption_test.go
- modified: pose-mcp/internal/pose/delivery_integrity_cache_test.go
- modified: pose-mcp/internal/pose/review_bundle_engine_dirs_test.go
- modified: pose-mcp/internal/pose/review_bundle_start_record_test.go
- modified: pose-mcp/internal/pose/review_bundle_test.go
- modified: pose-mcp/internal/pose/review_subject_capabilities_test.go
- modified: pose-mcp/internal/pose/spec_transfer_reconcile_test.go
- modified: pose-mcp/internal/cli/validate_carry.go
- created: pose-mcp/internal/pose/administrative_path_at_test.go
- created: pose-mcp/internal/pose/report_ref_layout_test.go
- created: pose-mcp/internal/pose/layout_admission_lifetime_test.go
- created: pose-mcp/internal/pose/results_report_namespace_test.go
- created: pose-mcp/internal/pose/python_literal_count_test.go
- modified: pose-mcp/internal/pose/agent_project_context.go

### Delivery targets
- capability:instance-path-resolver module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/instance_layout.go

## 5. Decisions
- D1: Conversão por trava, como a de prints diretos: o resolvedor e uma linha de base por arquivo que só pode diminuir, em vez de trocar os ~600 literais de uma vez.
- D2: Os chamadores nomeiam o artefato pelo caminho do layout 1; o resolvedor mapeia para o layout 2 pelo prefixo mais longo da tabela da ADR. Para o layout 1, o caminho resolvido é idêntico ao anterior, o que torna a conversão mecânica segura.
- D3: A versão é lida de `.pose/project.json` na admissão da raiz (`CheckInstanceLayoutVersion`), que lê do disco, recusa uma versão desconhecida antes de qualquer comando ler caminhos internos e fixa a versão admitida para a operação. Fora de uma admissão, a leitura memorizada é refeita a partir dos bytes do arquivo no máximo a cada 250 ms (P2-N1, P2-N10).

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar o resolvedor, a trava e a primeira conversão
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
Testes do mapeamento por versão e da recusa; a trava de literais; a suíte completa depois da conversão mecânica.

### Requirement trace
- R1 [satisfied] test:TestPosePathLiteralsOnlyShrink test:TestANestedCheckoutKeepsItsOwnLayout
- R2 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout
- R3 [satisfied] test:TestInstancePathsFollowTheDeclaredLayout test:TestVersionAndUpdateHonourTheLayoutGuard
- R4 [satisfied] check:test

### Execution log
- 2026-12-08 (triagem dos lows da rodada 16): P2-N8 corrigido (a dica do link nomeia o arquivo encontrado, teste `TestASkillLinkHintNamesTheFileFound`, mutante provado); P2-N10 corrigido (D3 descreve a admissão fixada e a janela de 250 ms). P2-N6 e P2-N9 ficam follow-ups.
- 2026-12-04 (revisão em lote, rodada 3, run rrn-7260d13d51e49172): layout-declaration-fails-open e layout-read-unbounded — só a falta do arquivo ou do campo vale layout 1; leitura falha, JSON malformado, `null`, chave repetida ou valor não inteiro são inválidos, um número acima do alcance pede atualização, e o arquivo é lido como regular limitado; layout-version-stale — o memo compara o conteúdo, não tamanho e mtime (a troca de layout por outro processo dentro de uma operação fica coberta pelo guard de escrita da migração); mcp-layout-guard-incomplete — toda ferramenta MCP que lê um projeto confere o layout antes de qualquer leitura; journal-precedence-skipped — leitores de bundle e transcript consultam o journal antes da grafia do layout; historical-fragment-tree-ambiguous — um diretório nas duas grafias é recusado; history-status-legacy-path — o history-check pergunta ao Git pelo caminho listado e falha num status ilegível; preview-git-status-layout-mismatch — a prévia é reconciliada nos nomes canônicos antes da tradução; validation-output-alias-collision — duas saídas do mesmo arquivo são recusadas; literal-ratchet-misses-paths — a catraca analisa literais de string com o parser do Go (linha de base 225); skills-link-false-pass — o link é conferido onde o leitor o abre; demo-layout-parser-diverges — o exemplo segue a recusa do motor. Testes novos para cada um, exceto a prévia.
- 2026-12-04 (revisão em lote, run rrn-cea8f8aa3c52cf94): P1 — o layout desconhecido é recusado no início de toda visão governada (CLI e MCP) e numa instalação com alvo explícito; P2 — `layout_version` ausente é 1, e uma declaração que não é inteiro positivo suportado é recusada; P3 — tratado em `pose-instance-cache-family`; P4 — a resolução tenta o caminho gravado (quando o layout não o grafa em outro lugar), depois o journal, com suas checagens, e só então a grafia do layout, sempre pelos arquivos da operação; P5 — uma árvore histórica com as duas grafias é ambígua e recusada; P6 — a versão lembrada é relida quando o `project.json` muda (conferido a cada 250 ms); P7 — o ratchet conta strings cruas e `.pose` como argumento inteiro e falha num scan incompleto, com a linha de base regravada para o novo critério; P8 — o demo escolhe o relatório pela versão declarada; P9 — numa instância do layout 1 um caminho explícito fica como foi escrito; P10 — a prévia resolve a mesma grafia que a E/S real. Testes novos para P1, P2, P5, P6, P9 e P10.
- 2026-12-02 (sexta etapa): o `skills-check` aceita links `.pose/` escritos no vocabulário do outro layout, o script da demo e o teste de paridade das instruções resolvem pelo layout. Na cópia migrada, o `pose validate` passa em 243 das 244 etapas; a única falha é a jornada de upgrade, que recebe HTTP 403 da API do GitHub (limite sem autenticação) ao listar as releases publicadas — não é do layout.
- 2026-12-02 (quinta etapa, validate): `pose validate --json-out` resolve o caminho de saída pelo layout (gravava em `.pose/results/` numa instância no layout 2), e os testes do motor que leem a instância do próprio pose-dist passam por `repoInstancePath`/`repoRefPath`. Na cópia migrada, o `validate` caiu de 35 para 6 falhas. As 6 restantes não são leitores do motor, e sim conteúdo distribuído: links Markdown das skills e locales para `.pose/...` (41 erros do `skills-check`), um script Python de teste que lê `.pose/reports/` e as raízes de instruções distribuídas (`.pose/workflows`, espelhadas pelo scaffold). Ficam com `pose-instance-layout-docs-and-scaffold`; a aplicação da migração continua desligada até lá.
- 2026-12-02 (quarta etapa): a cópia do pose-dist migrada para o layout 2 passa no `pose index` e no `check --strict` com os mesmos 77 avisos do layout 1. Corrigidos no caminho: leituras de árvores históricas tentam a grafia do outro layout (`OtherLayoutSpelling` em `gitTreeEntry` e na listagem de diretórios de tags); identidades de arquivamento e de manifesto de release no vocabulário do layout 1; pathspecs do `git status` traduzidas e entradas devolvidas no vocabulário de quem pediu; a leitura de arquivamento em `HEAD:`; e uma regressão da conversão que comparava uma referência de relatório do layout 1 com o prefixo do layout 2. Erros na cópia: 334 → 200 → 16 → 0.
- 2026-12-02 (terceira etapa, prontidão): numa cópia do pose-dist migrada para o layout 2, os leitores que restavam (caminhos lidos de dados, constantes de pastas de evidência, chamadores que reusam o caminho depois de uma auxiliar) foram cobertos por dois mecanismos: `ResolveInstanceRef` para caminhos lidos de dados e `layoutPath` na fronteira de I/O nativa, que mapeia um caminho do layout 1 sob o `.pose/` de uma instância no layout 2. Erros do `check --strict` na cópia: 3.327 → 1.368 → 873 → 506 → 334; restam leituras de árvores históricas de tags (que precisam do vocabulário do layout da época), arquivamentos de changelog e 13 revisões.
- 2026-12-02 (segunda etapa): o classificador de caminhos do sujeito de revisão foi para `review_subject_classes.go` e passou a classificar o layout 2 mapeando-o de volta ao layout 1 (`LayoutV1Path`); 77 literais de string dentro de funções com a raiz à mão viraram `InstanceRel`. A suíte pegou uma conversão que normalizava `"starts/."` para `"starts"` (a trava de início deixou de ser reconhecida como gerada); corrigida, e `InstanceRel` passou a preservar a barra final de prefixos. Trava: 352 para 204 literais.
- 2026-12-02: ~517 referências a `.pose/` em ~150 arquivos de produção (603 ocorrências na contagem da trava). A conversão mecânica trocou 244 chamadas `filepath.Join(..., ".pose", ...)` em 94 arquivos; a suíte completa passou sem falhas. Restam os literais de string (`".pose/..."`) e os `Join` relativos, convertidos nas próximas etapas com a trava. A revisão e o fechamento aguardam o lote.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: corrigidos version-bypasses-layout-guard (pose version recusa um layout desconhecido antes de ler a instância), update-remediation-loops (pose update atualiza o binário antes da guarda de layout, que então recusa o trabalho na instância), native-layout-uses-outer-root (a instância mais interna governa o caminho; o clone de pose-dist dentro de .pose/bin do Harne8 é esse caso) e literal-ratchet-can-increase (o baseline só desce, e uma queda sem atualização reprova; a folga deixada em index_generation.go foi retirada); o resto espera, com o motivo abaixo.
- 2026-12-08 (rodada 16, P2-N1, P2-N5 e P2-N11): a admissão lê a declaração do disco, nunca da memória, e fixa a versão admitida até a próxima admissão do root, então uma operação lê uma só família de caminhos. Um root referenciado (resolução federada) é admitido do mesmo jeito antes de ter transfers e specs lidos, sem ser fixado. Uma instância na raiz de um drive é procurada na raiz do volume, não no volume relativo.
- 2026-12-08 (rodada 16, P2-N7): a busca histórica de release lê a declaração de layout da própria árvore marcada (`treeLayoutVersion`) e procura só a grafia dessa árvore (`treeLayoutSpelling`). Um caminho explícito de layout 1 continua verificando numa árvore de layout 1, seja lá o que ocupe a outra grafia, e uma declaração inválida é erro. Os testes de ambiguidade passam a provar essa escolha.
- 2026-12-08 (rodada 16, triagem): P2-N2 e P2-N4 viram follow-ups no mérito (não quebram R1 na prática; P2-N4 é contrato do `validate`). P2-N3 já está coberto pelo follow-up da trava sobre Python e arquivos isentos.
- 2026-12-08 (suíte depois da rodada 16): a grafia por versão de uma árvore histórica passa a ser `SpellInLayout` no resolver, para a trava de literais não crescer. `TestReviewGroupsReportsFailuresAsJSON` aceita a recusa da admissão, que agora vê o `project.json` malformado primeiro (P2-N1).
- 2026-12-10 (rodada 23, Resolver6Ratchet): o teste de fonte só isenta o próprio resolvedor (`instance_layout.go`). O migrador (`layout_migration.go`, 30 literais) e as classes de sujeito (`review_subject_classes.go`, 72) entraram na linha de base e agora também só podem diminuir. Um literal novo em qualquer um deles reprova o teste, como mostrou uma sonda que acrescentou um.
- 2026-12-10 (rodada 23):
- Resolver6Identity: o grafo só mapeia caminhos de layout 2 de volta numa instância de layout 2. Para isso, `ArtifactPolicy.LayoutVersion` é preenchido pelo carregador e nunca gravado. Numa instância de layout 1, um arquivo cujo nome tem a forma de um caminho de layout 2 fica como foi gravado (R4).
- Resolver6TreeIdentity: uma instância de layout 1 que pede a uma árvore de layout 1 um nome com essa forma recebe o arquivo exato, quando a árvore o tem. Uma instância de layout 2 que lê histórico de antes da migração continua recebendo o arquivo de layout 1 (P2-N7, teste ajustado).

Os testes são `TestALayoutOneGraphKeepsRecordedPaths`, `TestALayoutOneTreeAnswersForTheExactRecordedName` e `TestHistoricalLookupFollowsTheTreeDeclaration`, e as três mutações reprovam.
- 2026-12-10 (rodada 24): N1, N2 e N3. A classificação administrativa do material (`MaterialSetDigestIn`) e a classe de sujeito de revisão só mapeiam um caminho com forma de layout 2 de volta ao layout 1 numa instância de layout 2. Uma instância de layout 1 classifica pela própria grafia, como antes do resolver, então digests de material e escopos de evidência não mudam. Na busca exata do layout 1, a ausência do nome exato é ausência: a grafia traduzida não é tentada no lugar dele. O teste exige que exista um caminho classificado diferente nos dois layouts. Os três mutantes reprovam; o primeiro teste do N3 era tautológico e o mutante sobreviveu, por isso foi refeito.
- 2026-12-11 (rodada 26, Round9MaterialIdentity): as duas checagens de limpeza do validate e o carryExclusions usavam IsAdministrativePath, cujo padrão é o layout 2. Agora usam IsAdministrativePathAt(root, …), que segue o layout declarado; uma instância de layout 1 mantém a classificação anterior ao resolver. TestAdministrativePathAtFollowsTheDeclaredLayout, mutação morta.
- 2026-12-11 (rodada 26, Round9ReportIdentity): validateReviewEvidenceRef comparava o prefixo do relatório no vocabulário do layout 1 em qualquer layout, então numa instância de layout 1 um nome no formato do layout 2 era tratado como o diretório de relatórios. A comparação só mapeia numa instância de layout 2; em layout 1 compara o nome como escrito e o junta sob o diretório de relatórios, como antes do resolver. TestALayoutOneReportRefKeepsItsNamespace, mutação morta.
- 2026-12-11 (rodada 26, Round9LiteralCoverage): o R1 exige uma contagem de literais por arquivo que não cresce, mas a varredura só via Go em internal e cmd, e o leitor Python declarado (examples/demo/capture.py) ficava fora. Agora ele entra na varredura com baseline 3. Uma mutação que acrescenta um literal reprova TestPosePathLiteralsOnlyShrink.
- 2026-12-11 (rodada 26): Round9AdmissionLifetime — a admissão apagava e fixava o memo da raiz mesmo ao recusar, e uma operação já admitida passava a ler o layout recusado; agora a declaração é lida sem tocar o memo (freshLayoutVersion) e só uma admissão aceita fixa o memo. Round9ReferencedAdmission — uma referência reaproveitava a admissão fixada por outra operação; agora lê a declaração na hora, sem mexer no memo fixado. TestAdmissionIsHeldPerOperation falha sem a correção.
- 2026-12-11 (rodada 27, N2): resultsFileDisagrees normalizava os nomes de relatório pelo layout 1 em qualquer layout; no layout 1 as duas grafias são dois arquivos, e um resultado de outro relatório era contado contra o arquivo da política. Agora só o layout 2 normaliza. TestLayoutOneComparesReportNamesExactly; a mutação reprova.
- 2026-12-11 (rodada 27, N1): a catraca contava literais do leitor Python por regex sobre o texto, perdendo grafias equivalentes (./.pose/b, .pose//c, strings triplas) e contando texto em comentário. Agora o python3 analisa o arquivo e conta os valores de string normalizados que nomeiam .pose ou um caminho sob ele. A linha de base desce em internal/cli/onboarding.go, que passou a nomear o destino pelo resolvedor. TestPythonLiteralsCountByParsedValue; a mutação que tira a normalização reprova.
- 2026-12-11: Round 28 Resolver11PythonBytes: Python's filesystem APIs take bytes paths too; the AST counter counts bytes constants by their decoded value.
- 2026-12-11: Round 28 Resolver11FreshReferenceResult: the fresh declaration a reference admits replaces a warm unpinned memo, so reads after it resolve through that layout; a pinned memo stays the operation's.
- 2026-12-12: Round 28 Resolver11DeclarationReadReason: the admission reports a declaration that cannot be read as unreadable, not as an invalid version. Resolver11ReferenceDiagnostic: an unavailable referenced root carries the admission's diagnostic, its update instruction included.
- 2026-12-12: Round 29 N2: the context says to update the engine, and refuses a task context, instead of digesting policies under an unknown layout (R3).
- 2026-12-12: Round 30 Root13 and Advice13: the layout refusal names no absolute path, and pose_mcp_context advises repair-layout-declaration (status layout-invalid) for an unreadable or invalid declaration, update-engine only for a newer layout. Test TestMCPContextTellsAnInvalidLayoutFromANewerOne; two mutations fail it.
- 2026-12-12: Round 30 Authority13: with the authority's admission refused, pose_mcp_context adds neither its Git revision nor its policy digests to the context revision. Pin13: refreshes and referenced admissions store the remembered layout under one lock and never replace a pin an admission stored meanwhile. Tests TestMCPContextLeavesARefusedAuthorityUnread and TestALateRefreshKeepsAnAdmissionsPin; mutations of the revision guard and the pin check fail them (the policy-digest guard is defensive: path validation already neutralizes that read on a refused root).
- 2026-12-12: Round 30 Advice13 (5fd658dd1) wraps a newer layout in ErrInstanceLayoutNewer, so the update refusal says the layout is newer before naming the version; TestVersionAndUpdateHonourTheLayoutGuard asserted the previous wording and failed in a package run.
- 2026-12-14: Round 39 Order22 (follow-up fixed now): validate reads its result outputs in a fixed order, so a clash names the same flags, in the same order and spelling, every time.

## 7. Final Report

### Delivered scope
O resolvedor por versão de layout, a recusa de versão desconhecida, a trava de literais e a conversão das chamadas `Join` com raiz.

### Files and modules changed
`pose-mcp/internal` (resolvedor, 94 arquivos convertidos, `cli.go`).

### Validation executed
Testes do resolvedor e a suíte completa. Revisão e fechamento aguardam o lote.

### Residual risks
O resolvedor lê `project.json` do disco, fora da visão de leitura governada; a versão é um insumo estável, mas não fica no fecho de leitura das operações.

### Follow-ups
- [open] Converter os literais de string e os `Join` relativos que restam sob `.pose/` até a trava chegar a zero. (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Ler `layout_version` pela visão de leitura governada, para a versão entrar no fecho das operações. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Pin the admitted layout declaration per operation, not per root (batch round 14, layout-not-pinned-per-operation; since round 16, P2-N1, an admission reads fresh and pins the root until its next admission, so two concurrent operations of a resident process can still see different pins): waits because it belongs with the governed read view, which pins its other inputs per operation; the migrator already forgets the memo when it publishes. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The demo's project.json reader rejects duplicate layout_version keys, bounds the read and does not echo invalid values (batch round 14, demo-declaration-diverges): waits because the demo is an example, not an engine reader. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] pose validate checks resolved output destinations, not only cleaned spellings, before it runs (batch round 14, validation-output-aliases): waits because it needs a case- and link-aware destination identity shared with the other writers. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] The literal ratchet also covers production Python and the two exempt Go files (batch round 14, literal-ratchet-can-increase, second part): waits because those files spell both layouts on purpose; they need an allowlist per spelling, not exemption per file. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] A layout read error says whether the file or its format failed and gives the matching remedy (batch round 14, re-raised as P2-N9 in round 16); the skills-check half was fixed on 2026-12-08 (P2-N8). (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Make the demo's layout reader (`examples/demo/capture.py`) refuse duplicate keys, bound the regular-file read and truncate an echoed invalid value, like the engine (batch round 16, P2-N6): waits because the demo is an example, not a reader the engine or an instance runs. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Bind native and preview path mapping to the caller's project root instead of the innermost `.pose` segment (batch round 16, P2-N2): waits because a nested `.pose` without its own declaration reads as layout 1 and leaves the path unchanged, so no current reader lands on a wrong spelling; binding needs the root plumbed through Files. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Check each `pose validate` report destination's identity and confinement before running the job, so aliases through a linked parent or a case-insensitive filesystem cannot overwrite another report (batch round 16, P2-N4): waits because it is the validate output contract, not a resolver requirement; it belongs with that command's spec. (owner:@pose-maintainers crit:low review:2027-01-31)
- [open] Scope the layout admission pin to the operation, not the process and root (batch round 20, ResolverSharedPin): waits because every instance runs layout 1, where the pinned layout is the same for every operation and root and no layout-2 path is published (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind the reference guard to the active operation's root binding (batch round 20, ResolverReferencedPin): waits because every instance runs layout 1, where the pinned layout is the same for every operation and root and no layout-2 path is published (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Bind native path inference to the instance root so a nested .pose segment inside an artifact is not a separate instance (batch round 20, ResolverNestedBoundary): waits because every instance runs layout 1, where the pinned layout is the same for every operation and root and no layout-2 path is published (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Keep explicit per-file literal exceptions for the migration and classification files and the Python demo (batch round 20, ResolverLiteralCoverage): waits because it is ratchet bookkeeping, not behaviour (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Check that requested validation report destinations are distinct confined files, not only distinct strings (batch round 20, ResolverValidationDestination): waits because the destinations are the caller's own arguments; aliasing them only overwrites the caller's own report (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Give the demo the engine's strict bounded declaration parsing (batch round 20, ResolverDemoDeclaration): waits because the demo is documentation, not a gate (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Preserve exact layout-1 identity in the graph instead of normalizing every path (batch round 20, ResolverLayoutOneIdentity): done in batch round 23, Resolver6Identity: the graph maps layout-2 paths back only for a layout-2 instance (owner:@pose-maintainers crit:medium review:2027-01-31)
- [done] Do not translate a recorded layout-2-shaped path in a layout-1 tree that exists on its own (batch round 20, ResolverTreeExactIdentity): done in batch round 23, Resolver6TreeIdentity: the exact recorded name answers first (owner:@pose-maintainers crit:medium review:2027-01-31)
- [open] Apply the live declaration's regular-file and size checks to historical declarations (batch round 20, ResolverHistoricalDeclarationBound): waits because the blob comes from the repository's own history, read through Git (owner:@pose-maintainers crit:medium review:2027-01-31)
