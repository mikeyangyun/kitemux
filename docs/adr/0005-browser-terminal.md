# ADR 0005 · Attach one browser writer to an explicitly shared run

**Accepted** · [Architecture](../architecture.md) · [Browser guide](../browser-terminal.md)

## Context and options

An interactive shell needs a real terminal for line editing, control keys and screen
resizing. Polling captured panes would lose terminal behavior. Starting commands from
the browser would also enlarge the controller's authority and complicate recovery
when a reply is lost. Automatically taking over an open terminal could mix input
from two people or devices.

## Decision

Use lazy-loaded xterm.js and a same-origin WebSocket. Each browser attachment owns a
local PTY and an OpenSSH client that targets the [existing tmux run](0003-ssh-tmux-runtime.md).
Use raw binary frames for terminal bytes and bounded text messages for dimensions.
Disable OpenSSH local escape commands. Never interpret remote output as HTML.

The CLI operator chooses a fixed list with `serve --session`. Exchange a random
per-process code for an HttpOnly browser session. Validate the HTTP host, WebSocket
origin, cookie and selected record before starting SSH. Grant one browser writer
per remote ID within this process. A competing tab receives close code 4009.
Detach releases that writer. Reconnection requires a deliberate action and never
replays input or starts a replacement.

[ADR 0006](0006-web-management.md) adds a separate management mode. It reuses this
terminal bridge and writer policy for runs created in the browser workspace.

Use the browser's visible viewport for terminal sizing, with a touch toolbar for
keys commonly missing on software keyboards. Keep **Detach** distinct from **Ctrl+C**.
Use the same terminal protocol for desktop and mobile.

## Consequences

The controller holds no shell transcript. tmux owns the screen and the remote host
owns the running process. A dropped socket can leave input delivery uncertain.
The operator may need to inspect the shell before retrying a command.

The local access code authorizes every selected run and must stay private. A server
restart invalidates browser credentials. The writer check cannot coordinate other
CLI clients or independent controllers. The local HTTP transport assumes a trusted
controller. Direct phone access over another network remains separate work.

## When to revisit

[ADR 0008](0008-phone-pairing.md) adds an opt-in listener for one paired browser.
Revisit authorization before supporting multiple users or Internet access.
Revisit writer ownership for read-only observers or explicit handoff. Use device
testing to decide whether the touch toolbar needs a dedicated text composer.

## References

- [xterm.js security guidance](https://xtermjs.org/docs/guides/security/)
- [OWASP WebSocket security guidance](https://cheatsheetseries.owasp.org/cheatsheets/WebSocket_Security_Cheat_Sheet.html)
