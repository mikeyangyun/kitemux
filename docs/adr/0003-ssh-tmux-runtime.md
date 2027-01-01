# ADR 0003 · Keep sessions on the execution host with SSH and tmux

**Accepted** · [Architecture](../architecture.md)

## Context and options

Work must survive a dropped connection or controller restart. A plain interactive SSH
session ties the terminal to the connection. A dedicated remote service could track
processes continuously but would add installation and upgrade work on every host.

## Decision

Use the controller's OpenSSH client with a trusted host alias and host key verification.
Use a separate tmux server on the execution host to isolate managed sessions from
personal sessions. Only an explicit start may create a session. Reconnect targets the
existing session. Detaching releases the client, and stopping requires a separate action.

## Consequences

Hosts need SSH and tmux. Loss of an SSH reply leaves the operation's outcome unknown.
Inspect the original target before taking further action. An absent session cannot
prove that a start never ran, and a live session cannot prove that its agent is running.
Rebooting the execution host ends the original process.

Verify continuity first through the CLI with a counter. Disconnect and reconnect, then
check that the startup marker is unchanged and the counter advanced. Browser terminal
interaction and Codex CLI behavior require their own acceptance tests.

## When to revisit

Consider a remote service if we need trustworthy exit records while disconnected,
recovery after host reboot or support for hosts without tmux.
