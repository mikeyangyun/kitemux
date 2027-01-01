# ADR 0007 · Launch Codex as an interactive tmux program

**Accepted** · [Architecture](../architecture.md) · [Operating guide](../codex.md)

## Context and options

The first agent needs the same phone, desktop and reconnect behavior as a
[shared terminal](0005-browser-terminal.md). Sending keystrokes to a shell to
start Codex would depend on prompt timing and risk repeated submission after
a disconnect. A structured agent protocol could expose turn and approval
events but would require additional state and a second interaction model.

## Decision

Use the [native interactive CLI](https://developers.openai.com/codex/cli/)
as the initial program in a dedicated tmux pane. Resolve a fixed program on
the execution host. The browser selects only `shell` or `codex` and supplies
a saved host, name and directory. Keep arbitrary command strings, extra flags,
credentials and automatic approval controls out of the creation API.

For Codex, probe the chosen directory and executable before the
[one-use reservation](0004-run-identity.md). Store the kind with the host
and run ID, then start once. The remote script uses a quoted directory
argument and gives tmux multiple program arguments via `/usr/bin/env` so
the executable path is passed directly. The pane owns the Codex process.
The browser requests UTF-8 and uses the existing PTY and WebSocket bridge.

## Consequences

The execution host provides Codex, its authentication and permission settings.
The operator sees native prompts, including approval requests. Terminal access
carries the ability to answer those prompts. KiteMux keeps no separate prompt
history. Codex can maintain its own state on the execution host.

Disconnecting releases the browser writer. Reattachment resolves only the
original tmux identity. It never starts Codex again or calls `codex resume`.
This preserves the live process across client disconnects. Process exit or
execution host reboot ends that guarantee. A version check and a live tmux
session provide no evidence that a model finished a task.

## When to revisit

Reconsider a structured protocol when the product needs reliable per-turn
status, approval notifications, or an explicit way to recover a saved
conversation after the original process exits.
