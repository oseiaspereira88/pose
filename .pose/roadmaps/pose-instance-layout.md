---
slug: pose-instance-layout
status: draft
created_at: 2026-12-02
depends_on:
---

# Roadmap: Layout da instância por propósito

**Resultado:** `.pose/` organizado em famílias por propósito, com evidência agrupada por escopo, um journal de realocação único, arquivamento de specs por padrão e migração automática pelo `pose update`.

Proposta do briefing `knowledge:pose-instance-layout-and-migration` (consolidado em 2026-12-02).

## Milestone: layout-decided
- after:
- target_start:
- target_due:
- specs: pose-instance-layout-decision, pose-review-private-placement

**Exit gate:** a ADR fixa a taxonomia, o mapa antigo → novo e a estratégia de migração; o destino de `review-private` está decidido.

## Milestone: paths-resolved
- after: layout-decided
- target_start:
- target_due:
- specs: pose-instance-relocation-journal, pose-instance-path-resolver, pose-instance-cache-family

**Exit gate:** todo caminho de `.pose/` passa pelo resolvedor; o journal resolve caminhos de registros selados; `cache/` está fora do Git.

## Milestone: instances-migrated
- after: paths-resolved
- target_start:
- target_due:
- specs: pose-instance-layout-migrator, pose-evidence-ledgers-keyed-by-scope, pose-spec-archive-preserves-reference-history

**Exit gate:** pose-dist e Harne8 migrados com verificação histórica verde; evidência por escopo; arquivamento ligado por padrão.

## Milestone: layout-documented
- after: instances-migrated
- target_start:
- target_due:
- specs: pose-instance-layout-docs-and-scaffold, pose-instance-layout-switch

**Exit gate:** instalação nova nasce no layout novo; manual, templates e skills sem caminhos antigos.

## Risk controls

- Nenhum registro selado é reescrito; a verificação histórica é testada em cópias reais antes e depois.
- A `layout_version` só é publicada depois do estado migrado verificado.
