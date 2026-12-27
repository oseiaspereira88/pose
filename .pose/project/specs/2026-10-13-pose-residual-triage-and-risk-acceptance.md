---
slug: pose-residual-triage-and-risk-acceptance
status: in-progress
created_at: 2026-10-13
completed_at:
depends_on: pose-action-answers-reverify-on-read, pose-review-disclosure-requires-proof, pose-writer-coordination-and-atomic-publication, pose-residual-nature-commitment-and-effect, pose-open-backlog-reconciliation
priority: 1
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:residual-triage-and-risk-acceptance
---

# Spec: Reconciliar triagem e aceitação de risco com evidência e autoridade

## 1. Intent

### Goal

Preparar diff revisável de pendências e aplicar apenas decisões autorizadas, distinguindo risco aceito de wont-do e preservando candidatos abertos.

### Business value

B25 / F05-08 e F05-09. Consultar o [plano autoritativo](../results/pose-implementation-plan.json) e a [análise de residual](../reports/2026-10-12-pose-front-05-residual-work.md). Completar os mecanismos existentes sem duplicar as fundações done.

### Constraints

Esta escrita não implementa o comportamento. Preservar fontes canônicas, layouts flat/folder, história, autorizações e evidências existentes. Não aplicar dispositions, gerar compromisso de release, adotar policy ou fechar itens automaticamente. Decidir compatibilidade/schema e reconciliar os ADRs pertinentes antes do código; registrar somente extensão estrutural necessária. Reconciliar artefatos e produtores reais antes de start, executar assessment freshness e readiness e aceitar separadamente o escopo funcional.

## 2. Requirements

- R1: Reconciliar os 108 itens do corpus histórico F05 por snapshot, fonte, identidade e diff, com inventário corrente separado. Registrar revisões/digests, cobertura e limites; divergência de volume entre snapshots não mede produtividade nem autoriza fechar itens.
- R2: Projetar preview por item/intenção com estado antes/depois, razão, evidência pertinente, autoridade, compromisso/efeito e gatilho de reconsideração. Reusar fontes canônicas e B24; candidato sem decisão adequada permanece aberto, inclusive destino done inadequado ou evidência incompleta. Não criar backlog paralelo ou spec por TODO.
- R3: Aplicar somente decisões explicitamente sustentadas pela autoridade e evidência exigidas para seu escopo. Revalidar snapshot/diff/inputs e autorização vigente antes do writer; mudança concorrente recusa aplicação stale com diagnóstico. Preview não altera fontes, commitments ou dispositions.
- R4: Usar coordenação/publicação atômica e receipts de B14 para aplicação retomável e idempotente: repetição não duplica efeitos ou registra nova decisão; falha parcial tem resultado conhecido/recuperável, sem afirmar sucesso completo ou sobrescrever alteração concorrente.
- R5: Distinguir risco aceito, deferral e wont-do. Wont-do é disposition motivada de trabalho, não waiver genérico; risco aceito exige razão, autoridade/owner, policy e escopo/condição pertinentes, validade observada e gatilhos. Risco não quita entrega/evidência exigida nem mascara compromisso vigente.
- R6: Preservar história e sucessão de decisões, renovações e revogações com fonte e vínculos. Expiração gera candidato de triagem com razão e efeitos vigentes divulgados; não implementa trabalho, renova aceite, cria bloqueio global ou aplica disposition automaticamente. Validade ausente/inconclusiva permanece unknown.
- R7: Reusar ActionRequest existente para exceção material que exija decisão, com questão/opções/consequências e prova adequada de authority. Autorização suficiente ainda válida é reutilizada, sem confirmação universal ou prova humana fabricada; resposta não aplica policy implicitamente.
- R8: Qualificar preview/apply, concorrência, replay, erro parcial e risco vencido em CLI/MCP usando mesmo domínio; preservar layouts flat/folder, aliases/proveniência e coverage de fontes. Inventariar contratos/schemas/compatibilidade antes do código; nenhuma consulta escreve triagem ou eleva candidato a decisão.

## 3. Technical Plan

### Artifacts

- created: .pose/execution/starts/pose-residual-triage-and-risk-acceptance.json
- modified: .pose/governance/validation-matrix.json
- modified: .pose/knowledge/state/components/pose-mcp.json
- created: .pose/project/adr/2026-12-27-residual-triage-preview.md
- modified: .pose/project/assessments/README.md
- modified: .pose/project/assessments/consolidated.md
- modified: .pose/project/assessments/pose-mcp.md
- modified: POSE.md
- modified: pose-mcp/internal/cli/action.go
- modified: pose-mcp/internal/cli/followups.go
- created: pose-mcp/internal/cli/residual_triage_test.go
- created: pose-mcp/internal/mcpserver/residual_decision_test.go
- created: pose-mcp/internal/mcpserver/residual_triage_test.go
- modified: pose-mcp/internal/mcpserver/server.go
- modified: pose-mcp/internal/mcpserver/testdata/tool-catalog.golden.json
- modified: pose-mcp/internal/pose/obligation_projection.go
- created: pose-mcp/internal/pose/residual_decision.go
- created: pose-mcp/internal/pose/residual_decision_test.go
- created: pose-mcp/internal/pose/residual_triage.go
- created: pose-mcp/internal/pose/residual_triage_test.go

### Delivery targets

- capability:residual-triage-and-risk-acceptance module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/followups.go

### Approach and execution gates

Executar após B01/B14/B24, reutilizando a fundação done de reconciliação, os writers existentes e o ADR de obligations. Inventariar os handlers reais e acrescentar seus paths antes do start. O corpus 108 é histórico, não contagem atual ou meta de redução; reproduzir sua proveniência e registrar separadamente o inventário corrente. Decidir sintaxe/versionamento dos registros de risco e receipts apenas após confrontar contratos atuais; registrar extensão estrutural necessária antes do código, sem outro ledger de satisfação. Não adicionar dependência B26/B37 por proximidade temática.

## 4. Tasks

- R1–R2 — reconciliar corpus, preservar perdas e projetar prévia sem escrita em followups e pose_get_followups.
- R3–R7 — antes da escrita, revisar o contrato de autoridade de action_preflight.go e publicação em writer_publication.go. Fixar inventário do writer e receipts quando o contrato estiver definido.
- R8 — qualificar CLI e MCP por incremento.

## 5. Decisions

### Decision D1
- Basis: R1, R2, R3, R4, R5, R6, R7, R8
- Decision: Manter candidato, decisão autorizada e aplicação como fatos distintos; risco aceito tem validade e história própria, sem auto-disposition.
- Rationale: Associação e localização não provam intenção, compromisso ou resolução; preservar incerteza evita certificar ausência de trabalho sem evidência.

## 6. Validation

### Strategy

Usar fixtures sintéticas e snapshot fixo. Os casos abaixo são planejamento de execução, não evidência de satisfação.

| Caso planejado | Resultado esperado |
|---|---|
| V1 — Corpus histórico 108 e inventário corrente com fontes divergentes | Reconciliação reproduzível e diff com coverage; volumes não misturados. |
| V2 — Evidência/autoridade suficiente, insuficiente e done inadequado | Só decisão adequada é aplicável; candidatos continuam abertos. |
| V3 — Preview e fonte alterada entre preview/apply | Zero writes no preview; conflito stale recusado sem overwrite. |
| V4 — Replay, alteração concorrente e falha parcial | Receipts/atomicidade de B14, sem efeito duplicado ou falso sucesso. |
| V5 — Wont-do, deferral e risco aceito com policy/validade | Distinções e compromisso preservados; risco não afirma entrega. |
| V6 — Expiração, renovação/revogação e sucessão incompleta | Triagem com gatilho/história; unknown sem renewal automático. |
| V7 — Exceção material e autorização vigente | ActionRequest e prova adequadas; nenhum pedido cosmético ou confirmação inventada. |
| V8 — CLI/MCP, layouts e cobertura incompleta | Paridade e diagnósticos; nenhum backlog/estado de resolução paralelo. |

### Deterministic checks

Executar suíte Go do módulo e integração CLI/MCP/Attention dos produtores alterados, incluindo controles positivos; artifact-check, surface-check, lint/check e segurança pertinentes. Registrar evidência atual na matriz e no trace. Usar race detector se houver writers concorrentes ou estruturas compartilhadas. Lint da escrita não qualifica o target funcional.

### Execution log

Incremento local R1–R2. O comando `pose followups --triage 2026-10-12-pose-front-05-residual-work.json --json` e o parâmetro triage de pose_get_followups compartilham a projeção. O [ADR](../adr/2026-12-27-residual-triage-preview.md) delimita o contrato de leitura.

- Corpus F05 em 61c2909949fe50d2d3ca47c3c380aae688cba078, digest sha256:4abe250dbac8261d51d6eb006b6e89cab8c499dffb6485616ecd82be7cc69928. Extração isolada de .pose/specs com git archive. A leitura de followups --all encontrou 309 itens e 108 abertos. As 108 linhas do corpus coincidem uma a uma em spec, status, texto, disposition, destino e metadata.
- Inventário local em 3b64b89ab3c17c80f9cbe3ba4c1e6917f4b3dcaa com o incremento em teste, digest sha256:d9f027cfca3e2a043659341dcc027d41febd74594007ade28eafdc5884810bcd. Foram observados 1259 itens, 853 abertos e 107 candidatos por spec e texto idênticos. O registro 107 teve texto e disposição substituídos no commit aebe238d6. A consulta não infere equivalência.
- Nas duas leituras, bullets sem descrição em pose-instance-engine-version-tracking e pose-knowledge-durable-reference-type impedem declarar cobertura completa. Os volumes não representam produtividade.
- go test nos pacotes internal/pose, internal/cli e internal/mcpserver com filtros de triagem, identidade, roteamento, dimensões e cobertura. 18 testes passaram. go vet dos três pacotes e go build ./cmd/pose passaram.

- R3–R8. Testes adicionais cobrem proposta sem alternativa de recusa, perda de membership, evidência alterada após aplicação e reconsulta de risco com validade inconclusiva. A confirmação original permanece no histórico.

### Requirement trace

- R1 [satisfied] test:TestResidualTriagePreview test:TestResidualTriageDuplicateOrigins
- R2 [satisfied] test:TestResidualTriageCLI test:TestResidualTriageMCP test:TestResidualTriagePreview
- R3 [satisfied] test:TestResidualTriageDecision
- R4 [satisfied] test:TestResidualTriageDecision
- R5 [satisfied] test:TestResidualTriageDecision
- R6 [satisfied] test:TestResidualTriageDecision
- R7 [satisfied] test:TestResidualTriageSignedAcrossCLIAndMCP
- R8 [satisfied] test:TestResidualTriageSignedAcrossCLIAndMCP test:TestResidualTriageDecision

## 7. Final Report

### Delivered scope

R1–R8. A operação triage verifica o aceite assinado, a política, a evidência, a identidade e o digest da prévia. Publicação condicional por intenção com sucessão e recuperação por ID. Testes locais de domínio e paridade CLI/MCP em fixtures flat e folder.

### Residual risks

As perdas do inventário local impedem aplicar decisões reais. O recibo registra apenas a decisão no escopo observado. Validade temporal não certifica continuidade da condição. Nenhuma disposição real foi aplicada.

### Follow-ups

Revisão independente e fechamento ficam para outra etapa.
