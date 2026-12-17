# POSE Gates — GitHub Action

Runs the deterministic [POSE](../README.md) governance gates on any
repository with an installed POSE instance.

Follow the [complete pinned CI example](../docs-site/docs/ci.md) for
checkout, verified installation and a separate module validation step.
The composite action requires a compatible executable on PATH. It runs
governance gates only. Check the executed count of your validation step.

Requirements in the target repo: an installed POSE instance (`pose`,
`.pose/`) — see the [installer](../README.md#quickstart). The gates are offline
and require the native `pose` binary on `PATH` plus git.
