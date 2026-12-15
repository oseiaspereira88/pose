# ADR: Local disk operations trust the same user

## Status
Proposed — 2026-12-15. Decided by the maintainer in conversation (direction "ADR + aplicar");
applied by specs `pose-reclaims-its-own-leftovers` and `pose-instance-relocation-journal`.

## Context

The engine writes, moves and removes files outside its own process: it publishes results
through a staging file, moves instance artifacts with a journal, and reclaims runtimes and
worktree registrations it left behind. Each of these opens a window between a check and
the action it guards.

From batch round 43 to 45, most high findings on the two specs above were races in such
windows against a process of the same user: a staging directory replaced between its check
and the rename, a fenced parent renamed away while `git worktree remove` runs, a fence read
as stale while another cleanup holds it. Many of the fixes were worth it. Some
races, though, cannot be closed from user space. A process of the same user can rename any
ancestor of a path, up to the temporary directory, and no system call locks a directory
against its own owner. Git lives with the same race in `git worktree prune` and `git gc`.

A process of the same user that wants to do harm does not need these windows. It can
remove `.git`, the instance or the results directly. Guarding HEAD and an index against it
protects nothing that process could not destroy anyway. Without a written threat model,
each round found the same race one level deeper, and no review could tell when the work
was done.

## Decision

1. **The engine guards against:**
   - interruption at any point (a crash, a kill, a full disk);
   - its own concurrency, meaning two engine processes on the same instance or repository
     (two cleanups, two publications, a cleanup and a resume);
   - following a link, or any other name, out of the directory it works in;
   - another user's process.
   Within these, a race is a defect.
2. **The engine trusts the same user.** A process of the same user that is not the engine is
   outside the threat model. This covers one that renames, replaces or restores files the
   engine is working on while it works. A race with such a process is not a defect.
3. **A race the engine cannot exclude is detected and said, never hidden.** When the engine
   can see after the fact that such a process changed what it worked on, it reports what
   was affected and leaves it where it is. It never silently claims success.
4. **Each spec that relies on this records it under `### Accepted limits`**, naming the race
   and this ADR. A review judges a race against points 1 to 3. A race of point 2 that point
   3 covers is an accepted limit, not a blocker.
5. **On Windows, the publication trusts that no other account can write where it
   publishes.** Unix gives the engine an owner and a mode it checks on the directory it
   holds, and a rename relative to that directory. Windows gives neither cheaply: the
   access is an ACL, and the rename goes by name. There, another account with write access
   to the instance directory is out of point 1's reach and is an accepted limit. `pose
   doctor` reads the instance directory's ACL and warns when an account other than the
   user, SYSTEM, Administrators or CREATOR OWNER may write in it. Amendment of 2026-12-15,
   decided by the maintainer ("Limite + aviso", batch round 47, relocation Win26).

## Consequences

- Reviews of the publication, relocation and cleanup paths have a stopping rule. A finding
  that needs a same-user process acting inside a window is triaged against this ADR.
- Races among the engine's own processes stay in scope and still need locks, as the fence
  lock of `pose-reclaims-its-own-leftovers` (round 45, A2).
- The engine does not try to make these paths safe against a hostile local account. An
  operator who needs that runs the engine under a dedicated user.
