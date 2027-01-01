# ADR 0006 · Make browser management an explicit operator choice

**Accepted** · [Architecture](../architecture.md) · [Management guide](../management.md)

## Context and options

Starting a shell from a phone requires choosing a host and directory. Extending
every [shared terminal](0005-browser-terminal.md) with those controls would grant
access to additional hosts. Keeping creation in the CLI would require returning
to the controller for each run.

## Decision

Use three mutually exclusive modes. Plain `serve` shares no runs. `--session`
grants terminal access to selected runs. `--manage` grants the unlocked browser
full control of one local workspace, including registering hosts and creating,
attaching to and stopping its runs. Management routes only resolve runs created
through that workspace.

Keep the loopback listener, per-process code and session cookie. Require an exact
origin for writes. Trust the controller account and its OpenSSH configuration.
An operator can register any valid alias that OpenSSH can resolve and authenticate
with strict host key checking. KiteMux stores the alias, label and default directory.
OpenSSH handles private keys and host trust.

Probe the chosen host, tmux and working directory before reserving a name. After
preflight, use the [CLI reservation](0004-run-identity.md) and persist the binding
before sending the start. Keep the name reserved after a lost reply or stop.
Record uncertain outcomes as unknown and inspect the original run before acting.
Detaching releases the client. Stopping requires explicit confirmation of the name
and targets the saved tmux identity.

## Consequences

One management process holds the workspace lock. It atomically replaces the private
`~/.kitemux/workspace.json` index and checks each binding against its immutable CLI
record on startup. A crash between the two writes can consume a name without
starting a shell. The small index avoids a database dependency but rewrites every
entry on each change.

## When to revisit

Consider SQLite when the index grows, multiple writers need coordination or both
writes must commit together. [ADR 0008](0008-phone-pairing.md) extends this mode
to one paired phone on a trusted LAN. Multiple users require a new access model.
