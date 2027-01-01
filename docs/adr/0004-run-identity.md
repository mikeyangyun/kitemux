# ADR 0004 · Reserve a run identity before sending a start

**Accepted** · [Architecture](../architecture.md) · [Remote runtime](0003-ssh-tmux-runtime.md)

## Context and options

When SSH drops after the host has accepted a start, a retry can launch a second
process. A live tmux name prevents some duplicates but disappears on exit. A local
database could keep a unique key, state transitions and observations. The CLI needs
one immutable mapping today.

## Decision

The caller supplies a one-use run name. Before sending a start to the host, reserve that
name locally and map it to an SSH alias and a random 128-bit remote ID. Write a private
JSON file, sync it, publish it with an exclusive hard link and sync the containing
directory. Only the caller that creates the link can send the start. A failed or interrupted operation
retains the mapping. Inspect, attach and stop always read the saved identity.
[Browser management](0006-web-management.md) can probe the directory before reservation.

## Consequences

Concurrent invocations sharing a store cannot each start the same name. Each run
keeps its name after exit or stop. A failure before sending may also consume a name.
This trades automatic retry for a clear recovery path. The store requires a local
filesystem with hard links. Its scope is one controller account. Other controllers
and different names have independent reservations.

Records contain an alias and ID only. They do not establish process liveness,
prove completion or pin a particular physical host if SSH configuration changes.
Deleting the mapping loses the reference and the duplicate-start protection.

## When to revisit

Move the invariant to a unique constraint and migrate existing records when SQLite
is introduced for browsing, observations or retention management. Multiple independent
controllers would also need coordination on the execution host.
