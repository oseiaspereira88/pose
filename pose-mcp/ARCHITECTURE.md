# POSE engine architecture

Scope covers the development tree on 2026-12-27. Run the commands below
from the directory containing this file.

## Current structure

| Start here | Follow the code | First test |
| --- | --- | --- |
| [Core](internal/core/README.md) | [Artifact grammar](internal/core/identity.go), [files and read metadata](internal/core/files.go), [native effects](internal/core/effects.go) | TestCoreEffects |
| [Settings](internal/settings/README.md) | [Registry](internal/settings/registry.go), [resolution](internal/settings/settings.go), [flow](internal/settings/flow.go) | TestSettingsDefaultRoundtrip |
| [Delivery](internal/delivery/README.md) | [Collection](internal/delivery/collector.go), [change sets](internal/delivery/history.go), [graph](internal/delivery/integrity.go) | TestCollectArtifactGraphInputsGitParity, TestDeliveryChangeFraming |
| [Index](internal/index/README.md) | [Modules](internal/index/modules.go), [generation](internal/index/generation.go), [publication](internal/index/publisher.go) | TestModuleInventoryProjection, TestPublishCaptured |
| [Review](internal/review/README.md) | [Decision](internal/review/decision.go), [collection](internal/pose/review_bundle.go), [seal](internal/pose/review_bundle_seal.go), [attestations](internal/pose/review_bundle_attest.go), [verification](internal/pose/review_bundle_verify.go) | TestDecisionPrecedence |
| [Delegation](internal/delegation/README.md) | [Policy](internal/delegation/policy.go), [routing](internal/delegation/routing.go), [task run](internal/delegation/task_run.go), [attempts](internal/delegation/attempts.go), [dispatch](internal/delegation/dispatch.go), [proofs](internal/delegation/proof.go), [wait](internal/delegation/wait.go) | TestDelegationBoundaries |
| [Specs](internal/specs/README.md) | [Parser](internal/specs/spec.go), [catalogue](internal/specs/catalogue.go), [roadmaps](internal/specs/roadmaps.go), [trace](internal/specs/trace.go), [follow-ups](internal/specs/followup_read.go) | TestCatalogueProjection |
| [Release](internal/release/README.md) | [Changelog](internal/release/changelog.go), [notes](internal/release/notes.go), [package manifests](internal/release/manifests.go), [model](internal/release/model.go), [audit](internal/release/audit.go) | TestReleaseRendering, TestAuditJudgesCutsAndTags |
| [Federation](internal/federation/README.md) | [Graph](internal/federation/graph.go), [acceptance](internal/federation/acceptance_walk.go), [source proof](internal/federation/source_proof.go), [transfer](internal/federation/transfer_run.go) | TestForeignProjectWrites |
| [Forecast](internal/forecast/README.md) | [Simulation](internal/forecast/capacity.go), [search](internal/forecast/search.go) | TestSimulateByHand |
| [Validation](internal/validate/README.md) | [Use case](internal/validate/usecase.go), [matrix](internal/validate/matrix.go), [dispatch](internal/validate/dispatch.go) | TestRunIsATypedUseCase, TestDispatchDeferredAndCancelled |
| [CLI](internal/cli/cli.go) | [Settings rendering](internal/cli/settings_cmd.go), [checks](internal/cli/check.go) | TestFlowPolicyQueue |
| [MCP](internal/mcpserver/server.go) | [Transport](internal/mcpserver/transport.go), [authentication](internal/mcpserver/authentication.go), [Tool governance](internal/mcpserver/catalog.go) | TestCatalogGovernanceBijection |
| [Store](internal/pose/spec.go) | [Read audit](internal/pose/governance_read_view.go), [publication](internal/pose/operation_files.go) | TestQualifiedArtifactGrammar |

Run focused tests from the module root.

```sh
go test ./internal/core ./internal/settings -run 'TestCore|TestSettings'
go test ./internal/pose ./internal/cli ./internal/mcpserver -run 'TestQualifiedArtifactGrammar|TestFlowPolicyQueue|TestCatalogGovernanceBijection'
```

Keep imports inside a capability or point them toward core. Core can use
its own subpackages and the standard library. The [direction test](internal/core/core_test.go)
checks production imports and the presence of capability READMEs. Adapters
and infrastructure remain explicitly listed in that test. The Store still
owns operations that combine multiple capabilities.

## Current flows

### Closeout

Follow [cliCloseoutStateForStore](internal/cli/review_closeout.go) to
[GetCloseoutState](internal/pose/review_closeout.go). Inspect review freshness,
child scopes, federated dependencies, limitations and blockers before reading
the [transition plan](internal/pose/closeout_plan.go). Trace writes separately
through the [governance guard](internal/pose/governance_write_guard.go).
A projection grants no permission to change state.

### Delegated review

Start with [bundle preparation](internal/pose/review_bundle.go) and its
[review plan](internal/pose/review_plan.go). Follow the sealed subject into
[dispatch](internal/pose/review_dispatch.go). Check admission and reservation
in the [attempt ledger](internal/pose/review_attempt_ledger.go) and liveness
in [active markers](internal/pose/delegation_active.go). Distinguish process
completion from a recorded decision and its later verification.

### Index

Start at [cmdIndexInGuarded](internal/cli/index.go). Follow the
[collection of change sets](internal/delivery/collector.go) and
[delivery graph](internal/delivery/integrity.go), composed with the instance
in [DeliveryRepository](internal/pose/delivery_repository.go). Inspect
[generation publication](internal/pose/index_generation.go) and the
[retry test](internal/cli/index_generation_build_test.go) together. Check
that a generation and its source bindings come from one operation.

## Proposed extractions

Migrate review, delegation and specs incrementally. Compare serialized
results for each step before removing compatibility adapters. Track the
[specs package](../.pose/project/specs/2026-12-02-pose-specs-and-roadmaps-package.md)
and the [delegation package](../.pose/project/specs/2026-12-02-pose-delegation-package.md).
