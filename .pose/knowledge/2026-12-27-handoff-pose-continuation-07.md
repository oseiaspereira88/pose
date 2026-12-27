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

# Continuidade do POSE

## Context

Frente 07, item 07.03.R2, spec `pose-attention-read-under-a-second`. Branch `dev/pose-continuation-07` a partir do merge b080b4a4 do PR #236. Última conferência em 2026-12-27.

## Current state

- Harne8 1a523ef5, somente leitura. Linux amd64, Go 1.26.11, GOMAXPROCS=4, CLI local em processos separados. Primeira execução após o clone 7,009 s. Execuções seguintes 6,421 / 6,397 / 6,191 s. Perfil separado com pprof e GIT_TRACE2_EVENT, 1643 chamadas Git.
- 09c0b0e78 coordenou a construção federada na operação. Testes IndexMaterial, GovernanceReadView e ProjectionIsReadOnly passaram. IndexMaterial passou com -race. Duas execuções com 881 obrigações e JSON equivalente. Perfil com 1386 chamadas Git.
- f4e629261 reutilizou escopos de bundles por produtor. Testes LatestBundleScopes, BundleScopePrefix, ProjectionIsReadOnly e IndexMaterial e build passaram.
- b42a2c619 reutilizou o mapa reverse do índice nos planos. Testes ReviewPlan, LatestBundleScopes e ProjectionIsReadOnly aprovados. Leituras intermediárias 4,940 e 4,751 s. R2 em andamento.
- Último SHA confirmado no GitHub antes deste registro: f4e629261da6f65173ba5da9d01962951494eb28.

## Next checks

Retomar 07.03.R2. Comparar a mediana com 3 s e o JSON com a baseline local, excluindo apenas generated_at, observed_at, age_seconds e producer_seconds. Depois seguir para 08.01.R1.

## Risks

A primeira execução não garante cache de disco vazio. Digest local sha256:4917bd1e5a85648beb600b225058a6322755c48eb330a48a43486bbb492861f8. Preservar cobertura, freshness e auditoria. Revisão e fechamento adiados.

## Next owner

Mantenedores do POSE.

## References

Consultar a seção Execution log da spec e o histórico com trailer POSE-Spec.
