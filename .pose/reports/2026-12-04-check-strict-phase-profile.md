# Perfil de fases do `pose check --strict` (2026-12-04)

Evidência da R2 de `pose-check-strict-remaining-cost-measured`.

## Como reproduzir

Num clone limpo e indexado do pose-dist (o lote de revisão de 2026-12-04, HEAD `ed1fda75`), com o motor desta spec:

```sh
pose check --strict --timings --cpu-profile check.pprof
go tool pprof -top -cum -focus='harne8/pose-mcp' <binário pose> check.pprof
```

Máquina: 16 núcleos; `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)`. O check terminou com `rc=0`, sem erros.

## Fases (`--timings`)

| Fase | Relógio |
|---|---|
| checkReviewCloseout | 236,3 s |
| checkDeliveryContracts | 12,8 s |
| checkArtifactContracts | 3,7 s |
| checkChangelogs | 1,4 s |
| checkCapabilities | 0,4 s |
| checkReleasePolicy | 0,3 s |
| as demais 12 fases | ≤ 0,1 s cada |
| total | 255 s |

## CPU do fechamento (2.102 s de amostras, 824 % de uso)

Acumulado por função do motor:

| Função | CPU | % |
|---|---|---|
| `checkReviewCloseout` → `WithReviewScopeOperationView` | 1.872 s | 89,1 |
| `GetCloseoutState` → `ReviewCheck` → `reviewCheck` | 1.164 s | 55,4 |
| `VerifyReviewBundle` | 1.107 s | 52,7 |
| `proportionalReviewVerification` (refaz a preparação do bundle) | 779 s | 37,1 |
| `readGovernanceFileLimited` | 524 s | 24,9 |
| auditoria das leituras governadas (`governanceReadView.audit`) | 487 s | 23,2 |
| `ReadReviewBundles` | 301 s | 14,3 |
| `reviewRunSummaries` | 286 s | 13,6 |

## Leitura

- As duas fases mais caras são `checkReviewCloseout` (93 % do relógio) e `checkDeliveryContracts`. A segunda caiu de 65 s (2026-12-02) para 12,8 s.
- O custo restante do fechamento está em operações por escopo que releem, a cada escopo, o que outro escopo já leu: a preparação do bundle refeita na verificação proporcional (37 % da CPU), a leitura e a auditoria de todos os bundles, atestações e runs (25 % + 23 %). Reduzi-lo exige reaproveitar leituras entre operações ou mudar o armazenamento, o que a R2 exclui desta spec.
- Esse trabalho está nas specs `pose-review-verification-reuses-sealed-preparation` (a preparação selada reaproveitada na verificação) e `pose-evidence-ledgers-keyed-by-scope` (evidência guardada por escopo, para que uma operação leia só a sua).
