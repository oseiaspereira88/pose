# Perfil de fases do `pose check --strict` (2026-12-04)

Evidência da R2 de `pose-check-strict-remaining-cost-measured`.

## Como reproduzir

A medição usa o commit `f40303a0d964febb582ade91a89fd965bc3d088a`, publicado em `main` do pose-dist, num clone novo e indexado. O binário foi compilado desse mesmo commit, com Go 1.26.11 (`go build ./cmd/pose` em `pose-mcp/`; `pose version` responde `7.4.1-dev`; Build ID `913b2119bb7a3a99480e5e2207c24bc94b49c572`). O script está em `/var/tmp/closeout/measure-check.sh`, cópia de trabalho, e os passos são:

```sh
git clone <pose-dist> pose-dist && cd pose-dist && git checkout f40303a0d964febb582ade91a89fd965bc3d088a
(cd pose-mcp && go build -o ../pose ./cmd/pose)
./pose check --strict --timings --cpu-profile cold.pprof --json-out measure-cold.json
./pose check --strict --timings --no-reuse   # a comparação: nenhum veredito, digest ou índice reaproveitado
go tool pprof -top -cum -focus=checkReviewCloseout ./pose cold.pprof
go tool pprof -top -cum -focus=checkDeliveryContracts ./pose cold.pprof
```

Máquina: 16 núcleos; `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)`. A execução fria terminou com `rc=0` e o veredito `SUCCESS (strict mode) with 77 warning(s)`. Duas execuções seguintes no mesmo clone, uma quente e uma com `--no-reuse`, deram o mesmo veredito e os mesmos 77 avisos.

## Fases (`--timings`, execução fria)

| Fase | Relógio |
|---|---|
| checkReviewCloseout | 329,8 s |
| checkDeliveryContracts | 15,5 s |
| checkArtifactContracts | 3,9 s |
| checkChangelogs | 1,9 s |
| checkReleasePolicy | 0,5 s |
| checkCapabilities | 0,5 s |
| as demais 12 fases | ≤ 0,1 s cada |

Perfil: 352,1 s de duração e 1.959,6 s de amostras de CPU (557 % de uso).

## CPU do fechamento (`-focus=checkReviewCloseout`)

Acumulado por função do motor, sobre o total de amostras:

| Função | CPU | % |
|---|---|---|
| `WithReviewScopeOperationView` (todos os escopos) | 1.724,6 s | 88,0 |
| `GetCloseoutState` | 1.108,6 s | 56,6 |
| `reviewCheck` | 1.069,0 s | 54,6 |
| `VerifyReviewBundle` | 1.028,9 s | 52,5 |
| `proportionalReviewVerification` (refaz a preparação do bundle) | 755,0 s | 38,5 |
| `readGovernanceFileLimited` | 480,5 s | 24,5 |
| auditoria das leituras governadas (`governanceReadView.audit`) | 445,2 s | 22,7 |
| captura da closure de leitura (`Store.ReadClosure`) | 146,3 s | 7,5 |
| gravação da closure no cache (`closeoutVerdictCache.record`) | 23,1 s | 1,2 |

## CPU da entrega (`-focus=checkDeliveryContracts`)

Acumulado por função do motor:

| Função | CPU | % |
|---|---|---|
| `GetSpec` → `ListSpecs` | 16,3 s | 0,83 |
| `parseSpecFile` | 12,9 s | 0,66 |
| `checkDeliveryContracts` (próprio) | 10,6 s | 0,54 |

Com o reuso ligado, a entrega custa 15,5 s de relógio; com `--no-reuse`, 83,2 s. A diferença é do reuso combinado: o `--no-reuse` desliga o cache local de digests de patch e também o reuso do índice publicado, então ela não isola o cache local.

## Leitura

O fechamento de revisão concentra o custo do gate. Dentro dele, mais da metade do CPU vai para a verificação de bundles (`VerifyReviewBundle`), e dela, três quartos para refazer a preparação proporcional. A auditoria das leituras governadas e as leituras limitadas somam cerca de um quarto cada, com sobreposição. Capturar e gravar a closure custa 8,7 % do total: é o preço do reuso de vereditos, que a spec `pose-closeout-verdict-reused-by-input-digest` mede à parte.
