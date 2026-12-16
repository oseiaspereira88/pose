---
name: pose-test-plan
description: Use para definir plano de teste explícito ANTES de implementar mudanças de risco médio/alto, contrato sensível ou impacto cross-service — define escopo por camada, cenários negativos, comandos determinísticos e evidência esperada. Trigger keywords - test plan, plano de teste, risk-based testing, regression strategy, contract test, cross-service, e2e plan.
when_to_use: A tarefa tem risco médio/alto (criticalidade ≥ high no module-metadata), toca contrato HTTP/schema/eventos, ou afeta múltiplos serviços. Use ANTES de codar para alinhar critério de aceite verificável e evitar "testei localmente".
pose_schema_range: "1-1"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write
---

# Skill: pose-test-plan

Fluxo POSE para construir plano de teste risk-based antes da implementação.

## Required reading

1. [`.pose/governance/workflows/feature.md`](../../../.pose/governance/workflows/feature.md) ou [`bugfix.md`](../../../.pose/governance/workflows/bugfix.md), conforme o tipo.
2. Rules de domínio aplicáveis.
3. [`.pose/governance/validation-matrix.json`](../../../.pose/governance/validation-matrix.json) — checks já declarados para o módulo afetado.
4. [`.pose/governance/module-metadata.json`](../../../.pose/governance/module-metadata.json) — criticality e validationProfile do módulo.

## Steps

1. Identificar módulo(s) afetado(s) e nível de risco real (consulte `module-metadata.json` → `criticality`).
2. Definir escopo por camada com base no risco:
   - **unit** (sempre): comportamento isolado da unidade alterada.
   - **integração/contrato** (médio+): boundary entre módulos, schema/HTTP.
   - **e2e/smoke** (alto+): fluxo end-to-end no caminho crítico.
3. Mapear cenários negativos e fallbacks:
   - Input inválido, autorização negada, timeout, dependência indisponível.
   - Para cada cenário: comportamento esperado documentado.
4. Listar comandos determinísticos por camada, separando obrigatórios vs. opcionais para o risco atual:
   ```bash
   # Reusar o que já está na matriz:
   pose validate --module <path> --report --report-task test-plan-baseline-<slug>
   ```
5. Definir critério de evidência esperada para cada comando (output, métrica, schema).
6. Anexar o plano à seção `Validation` da spec antes de iniciar implementação.
7. Atualizar [`validation-matrix.json`](../../../.pose/governance/validation-matrix.json) se a tarefa justifica adicionar/promover check ao módulo (caso novo cenário deva virar gate permanente). Após editar a matrix:
   ```bash
   pose check --strict  # valida schema da matrix
   ```

## Output requirements

- Plano em `Validation` da spec com 3 colunas: cenário, comando, evidência esperada.
- Cenários negativos cobertos explicitamente (não apenas happy path).
- Comandos copy-pasteable, sem placeholders abstratos.
- Marcação clara de obrigatório vs. opcional para o risco corrente.
- Eventual atualização de `validation-matrix.json` com schema válido.
