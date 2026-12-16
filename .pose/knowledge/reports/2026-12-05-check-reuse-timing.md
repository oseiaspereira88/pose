# Reuso no `pose check --strict`: medição no commit publicado (2026-12-05)

Evidência da R5 de `pose-closeout-verdict-reused-by-input-digest` e da R2 de `pose-delivery-contracts-wait-localized`.

## Como reproduzir

Num clone novo do pose-dist no commit publicado `403eac4d6dc842ca47be43ee3ea2a0a3cac2d929`, com o binário compilado desse mesmo commit (Go 1.26.11, `go build ./cmd/pose` em `pose-mcp/`, `pose version` = `7.4.1-dev`), as quatro execuções rodam em sequência no mesmo clone:

```sh
out=$(mktemp -d)   # fora do clone
bin="$out/pose"; (cd pose-mcp && go build -o "$bin" ./cmd/pose)   # o motor desse commit, não o do PATH
"$bin" check --strict --timings --cpu-profile "$out/<run>.pprof"            # cold, warm, warm2
"$bin" check --strict --timings --no-reuse --cpu-profile "$out/noreuse.pprof"
```

Nenhuma saída é gravada dentro do projeto: um arquivo novo na raiz muda a listagem que quase toda closure lê, e a medição anterior perdeu o reuso por isso. Máquina: 16 núcleos; `LC_ALL=C`, sem `POSE_PROJECT_ROOT(S)`. As quatro terminaram com `rc=0`, com as mesmas 78 linhas de achados (77 avisos), comparadas sem as linhas de tempo e de diagnóstico do cache.

## Resultado

| Execução | Relógio | Fechamento de revisão | Contratos de entrega | Vereditos reaproveitados |
|---|---|---|---|---|
| fria (sem registro) | 331,9 s | 312,6 s | 13,0 s | 0 de 503 |
| quente 1 | 332,2 s | 313,3 s | 12,7 s | 0 de 503 |
| quente 2 | 198,9 s | 180,5 s | 12,2 s | 495 de 503 |
| `--no-reuse` | 293,0 s | 203,4 s | 83,5 s | — |

## Leitura

- **Contratos de entrega (R2 da spec de entrega):** com o reuso ligado, a fase custa 12–13 s; com `--no-reuse`, 83,5 s, com os mesmos achados. É o reuso combinado: o `--no-reuse` desliga o cache local de digests de patch e também o reuso do índice publicado, então a diferença não é só do cache local. Os dois números vêm do mesmo binário e do mesmo clone.
- **Vereditos de fechamento (R5):** em regime, a quente 2 reaproveita 495 de 503 vereditos e o fechamento cai de 203,4 s (`--no-reuse`) para 180,5 s (−11 %), com os mesmos achados. Capturar as closures custa caro: a execução que grava o registro leva 312,6 s, 109 s a mais que a verificação sem reuso.
- **A primeira quente não reaproveitou nada.** A execução fria criou `.pose/cache/`, o que mudou a listagem de `.pose` lida pelas closures gravadas antes da criação. O efeito é único: depois que o diretório existe, as execuções seguintes reaproveitam.
- **Saldo:** o reuso compensa quando o repositório não muda entre execuções de `check` (CI repetido, verificação local antes de um push). Quando muda, cada escopo afetado paga a captura de novo. O ganho de 11 % em regime é pequeno perto dos 109 s de captura, e baratear a captura (closures menores, menos itens de stat) é o próximo passo de custo.
