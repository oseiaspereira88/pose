---
slug: pose-instance-layout-migrator
status: draft
created_at: 2026-12-02
completed_at:
supersedes:
depends_on: pose-instance-layout-decision
remediates:
priority: 16
components: pose-mcp
task_type: feature
---

# Spec: Migrador do layout da instância

## 1. Intent

### Goal

Um migrador aplica o mapa da ADR de layout com plano versionado, prévia, aplicação, retomada após interrupção e uso pelo `pose update`.

### Business value

Sem migrador, o novo layout só vale para instalações novas, e as instâncias existentes (pose-dist, Harne8) continuam pagando o custo do layout atual.

### Constraints

Reaproveita os contratos de publicação, coordenação de escritores e journal do POSE e o inventário do `pose migrate v7 --dry-run`. Mover não reescreve bytes de registros selados.

### Non-goals

O que não está nos requisitos abaixo.

## 2. Requirements

- R1: `pose migrate layout --dry-run` lista cada movimento com origem, destino, digest e conflitos; `--apply` exige o digest da prévia e recusa insumos que mudaram.
- R2: Uma interrupção deixa um estado retomável e idempotente; a nova versão de layout só é publicada depois de verificado o estado migrado.
- R3: O `pose update` invoca o migrador quando o plano é inequívoco e para com instruções quando não é.
- R4: A verificação histórica de evidências anteriores à migração continua verde, provado em cópias do pose-dist e do Harne8.

## 3. Technical Plan

Os artefatos e os alvos de entrega são fixados antes do start.

## 4. Tasks

- [ ] Completar a spec (artefatos, alvos de entrega, estratégia de validação) e iniciar
- [ ] Implementar e testar
- [ ] Revisão e fechamento em lote

## 6. Validation

A estratégia e o rastreio dos requisitos são escritos antes do start.

## 7. Final Report

### Delivered scope
Rascunho: nada entregue ainda.
