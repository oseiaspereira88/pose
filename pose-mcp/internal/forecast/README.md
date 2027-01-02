# Capacity simulation

This package simulates the remaining delivery graph with slots for two roles,
implementers and reviewers. It uses only the Go standard library. The caller
supplies the specs and their order, observed durations in hours and the
review policy, and turns the hours returned into dates.

NewPlan refuses a dependency cycle and a step with no observation. Simulate
runs 1000 reproducible trials of one capacity. Every capacity sees the same
draws, so two results differ only by the capacity. Reduce searches the smallest
added capacity that cuts a percentile by a fraction. Drivers and Waits describe
the chain of steps that set the last acceptance of each trial.

Run `go test ./internal/forecast` from the module root. TestSimulateByHand
checks dates worked out by hand for each policy, and
TestReduceMatchesEnumeration compares the search with every capacity.
