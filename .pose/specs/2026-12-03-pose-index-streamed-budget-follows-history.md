---
slug: pose-index-streamed-budget-follows-history
status: in-progress
created_at: 2026-12-03
completed_at:
supersedes:
depends_on:
remediates:
priority: 4
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:index-streamed-budget
---

# Spec: O orçamento de leitura transmitida do índice acompanha o histórico

## 1. Intent

### Goal

O `pose index` do pose-dist volta a fechar: a leitura transmitida dos patches de todos os commits com trailer cabe no orçamento da visão de leitura governada.

### Business value

Em 2026-12-03 o `pose index` parou com "Git streamed output exceeded the read-view streamed byte budget" (8 GiB), depois de dezenas de commits de registro de rodadas de revisão atribuídos a uma spec. Sem índice, nada fecha nem publica.

### Constraints

Os bytes transmitidos são só digeridos, nunca retidos: subir o limite custa tempo, não memória.

### Non-goals

A correção estrutural (reaproveitar os digests de patch no índice e não retransmitir registros administrativos), que fica como follow-up.

## 2. Requirements

- R1: O limite de bytes transmitidos por operação sobe para 32 GiB, com o motivo registrado junto da constante.
- R2: Uma leitura transmitida que passa do próprio teto é uma falha dessa leitura, gravada e reproduzida na auditoria, e não torna a visão de leitura incompleta; quem chamou cai no próprio caminho de reserva (o lote de patches relê commit a commit).

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/governance_read_view_stream.go
- created: .pose/specs/2026-12-03-pose-index-streamed-budget-follows-history.md

### Delivery targets
- capability:index-streamed-budget module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/governance_read_view_stream.go

## 5. Decisions
- D1: Subir o limite desbloqueia agora; a correção estrutural reduz o volume em vez de acompanhá-lo.

## 4. Tasks

- [x] Completar a spec e iniciar
- [x] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

### Strategy
O `pose index` do pose-dist fecha com o limite novo; a suíte do pacote passa.

### Requirement trace
- R1 [satisfied] doc:pose-mcp/internal/pose/governance_read_view_stream.go
- R2 [satisfied] test:TestAStreamedReadPastItsLimitIsItsOwnFailure

### Execution log
- 2026-12-03: `pose index` falhou com "streamed byte budget"; subir o total para 32 GiB não bastou. Medido: no momento da falha só ~1 GB tinha sido transmitido (o total de patches com trailer é ~1 GB); quem estourava era um lote de 128 commits com teto de 64 MB, depois que os registros das rodadas de revisão (5 a 10 MB por commit) entraram no mesmo lote. A leitura do lote falhava como "orçamento", o que marcava a visão inteira como incompleta, embora o código já relesse commit a commit. R2 separa as duas coisas.

## 7. Final Report

### Delivered scope
O limite de leitura transmitida sobe para 32 GiB.

### Validation
`pose index` e `check --strict` do pose-dist na publicação.

### Follow-ups
- [open] Reuse the trailer patch digests in pose index (the check already does) and stop streaming the patches of administrative records (review bundles, run records, validation results) again on every index, so the streamed volume stops following the history (2026-12-03). (owner:@pose-maintainers crit:high review:2026-12-31)
