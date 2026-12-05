# Fatias da suíte do motor: medição com a mesma carga (2026-12-05)

Evidência da R3 de `pose-cli-main-takes-working-directory`.

## Como reproduzir

No commit `5b732fd3b06891c3e433a809fd95614baa2d2999` do pose-dist, numa máquina de 16 núcleos, com Go 1.26.11 e `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)` e sem os marcadores de sessão do agente. O cache de build é aquecido antes (`go build ./...` e `go test -run XXX ./...`), para que as duas execuções compilem o mesmo que já está pronto.

1. **Em sequência:** `bash scripts/test-engine-go.sh all`, as lanes uma depois da outra.
2. **As fatias da matriz ao mesmo tempo:** os nove modos que a matriz de validação configura (`cli-0-of-4` … `cli-3-of-4`, `pose-0-of-4` … `pose-3-of-4`, `rest`), cada um como processo próprio, todos juntos (`xargs -P 16`), como a matriz os roda.

As duas execuções rodam os mesmos testes. O script da medição está em `/var/tmp/closeout/measure-slices.sh` (cópia de trabalho).

## Resultado

| Arranjo | Relógio |
|---|---|
| em sequência (`all`) | 654,3 s |
| fatias da matriz ao mesmo tempo | 192,2 s |

O ganho é de 3,4×. As duas execuções falharam num mesmo teste-guarda (`TestEngineStartsGitOnlyThroughTheRawReader`, por uma chamada direta ao `git version` que o commit seguinte passa pelo leitor do motor). Como o teste falhou nas duas, a carga continuou a mesma e a comparação vale. Todas as outras fatias passaram.
