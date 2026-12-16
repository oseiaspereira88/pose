# govulncheck v1.4.0 com Go 1.26.11 (2026-12-04)

Evidência das R1 e R2 de `pose-ci-go-1-26-11`. Comandos exatos do CI (`security.yml`, `release.yml`), rodados com `go version go1.26.11 linux/amd64` e `GOTOOLCHAIN=local`, no commit d1eab426.

## pose-mcp: `go -C pose-mcp run golang.org/x/vuln/cmd/govulncheck@v1.4.0 ./...` (rc 0)

```text
=== Symbol Results ===

No vulnerabilities found.

Your code is affected by 0 vulnerabilities.
This scan also found 0 vulnerabilities in packages you import and 2
vulnerabilities in modules you require, but your code doesn't appear to call
these vulnerabilities.
Use '-show verbose' for more details.
```

## mcp-enforce: `go -C mcp-enforce run golang.org/x/vuln/cmd/govulncheck@v1.4.0 ./...` (rc 0)

```text
No vulnerabilities found.
```

## Fixações de `setup-go` (`grep -n 'go-version: *"\?1\.26' .github/workflows/*.yml`)

```text
.github/workflows/ci.yml:28:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/ci.yml:133:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/governance-audit.yml:16:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/package-channels.yml:45:          go-version: "1.26.11"
.github/workflows/release.yml:58:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/security.yml:23:        with: { go-version: "1.26.11", cache: false }
.github/workflows/security.yml:43:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/security.yml:54:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/security.yml:72:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/security.yml:89:        with: { go-version: "1.26.11", cache: true, cache-dependency-path: pose-mcp/go.mod }
.github/workflows/verify-release.yml:48:          go-version: "1.26.11"
```
