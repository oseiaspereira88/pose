# ADR: Hosted command resource limits

## Status

Proposed under `pose-runtime-resource-limits-per-command`.

## Context

One runtime serves overlapping heavy and short checks. A process-wide CPU
quota would also throttle the listener. A process-wide memory limit could
kill that listener and other callers. Go schedules goroutines on shared
threads. Accounting for a single thread would miss other threads and Git.

## Decision

When a lane has controls, start a fresh copy of the running Linux executable
for each admitted command. Create a unique cgroup v2 directory beneath an
operator-delegated parent. Write and verify every requested control before
using clone3 with CLONE_INTO_CGROUP. The child and the Git processes it
starts share the allowance. Keep the existing in-process path for lanes
without limits. Never enable controllers or change the parent on behalf
of the operator.

Use `pose runtime start --cgroup-parent /sys/fs/cgroup/pose-delegated
--heavy-cpu-millis 1500 --heavy-memory-mib 768 --heavy-cpus 0-2
--heavy-io-max '8:0 rbps=10485760 wbps=5242880'` with the actual delegated
directory, available CPUs and block device. Each option also accepts the
`--short-` prefix in place of `--heavy-`. CPU units are thousandths of one
CPU with a 100 ms period. Supply canonical disjoint CPU ranges and one
device per lane. I/O keys are rbps, wbps, riops and wiops. Limits apply per
command. Two slots can consume two allowances.

## Consequences

`runtime status --json` reports the lane templates in `resources`.
Supported means the selected directory is on cgroup v2. Effective means
the latest launch verified all requested controls and started the child
in that group. Initial, unsupported and failed launches report false.
An admitted command whose limits cannot be applied returns an error.
No unlimited retry follows that failure. Standalone execution outside a
runtime has no such limits. A limited child starts without the resident
Git cache. A running command keeps its lane after a caller timeout.

Linux needs a writable delegation, active controllers and clone3 permission.
The measurement uses a temporary child cgroup and scratch file. A read-only
mount can exercise the refusal path only.
