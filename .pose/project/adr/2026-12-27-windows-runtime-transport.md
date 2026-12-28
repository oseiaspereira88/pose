# ADR: Windows runtime transport

## Status

Proposed under `pose-runtime-windows-named-pipe`.

## Context

A local runtime must authenticate both peers before sharing command
arguments or results. A Unix mode check cannot establish the principal
behind a Windows pipe. The module already uses golang.org/x/sys/windows.

## Decision

Use the Windows API through the existing x/sys module. Use a byte-mode
named pipe, reject remote clients, and protect its DACL against inheritance.
Grant access only to the SID from the process token. Include this SID in
the endpoint name along with the worktree identity and directory namespace.
Reserve the first instance and keep the name occupied until shutdown.
A named mutex serializes the lifetime of servers for a given endpoint.

Both peers ask the kernel for the connected process ID and compare its
process token user to the caller's SID before protocol I/O. Check the
server pipe object's owner too. Restrict client impersonation to
identification. Reject failed lookups. Keep deadlines via overlapped I/O
and Go's pollable files. Reuse the common identity, handshake, lifecycle,
admission and outcome handling.

## Consequences

No new dependency or filesystem socket cleanup is needed on Windows.
Unix continues to use protected socket directories. Cross-compilation
checks API compatibility. The Windows kernel must still exercise ACLs,
cancellation, peer credentials and concurrent starts in native tests.
