# KiteMux architecture

One Go executable has two entry points. `serve` runs the local HTTP server.
`session` runs a CLI operation independently of that server. In development Vite
proxies API calls. In a release build Go serves both the console and API from one origin.

```mermaid
flowchart LR
  Browser["Browser / installed web app"] -->|HTTP| Server["KiteMux · Go"]
  Server --> Health["GET /api/health"]
  Server --> Web["Embedded React build"]
  CLI["KiteMux CLI"] --> Store["Local run records"]
  CLI --> Runtime["OpenSSH client"]
  Runtime -->|SSH| Host["Execution host · isolated tmux"]
  Host --> Process["Shell or continuity counter"]
  Server -.-> Bridge["Authorized terminal bridge"]
  Bridge -.-> Runtime
  Host -.-> Codex["Codex CLI"]
```

Solid lines show the current build. Dashed lines show the next development stage.
The health endpoint reports only that the local API is responding.

## Session lifecycle

Each command uses a fresh OpenSSH client. The [session guide](sessions.md) describes
the commands and recovery procedure. [ADR 0003](adr/0003-ssh-tmux-runtime.md) explains
the host boundary and [ADR 0004](adr/0004-run-identity.md) covers duplicate protection.

```mermaid
sequenceDiagram
  participant CLI as Controller CLI
  participant Store as Local records
  participant Host as SSH and tmux
  CLI->>Store: Reserve name and random ID
  Store-->>CLI: Exclusive reservation succeeded
  CLI->>Host: Start detached session on a dedicated socket
  Host-->>CLI: Session and pane metadata
  CLI->>Store: Load the same name
  CLI->>Host: Attach to exact ID over SSH with a PTY
  CLI--xHost: Detach or lose connection
  Note over Host: Work continues in the tmux pane
  CLI->>Store: Load the same name after restart
  CLI->>Host: Inspect or reattach to the original ID
```

Only a start can issue `new-session`. All other operations first check the exact name
on the saved socket. A failed start or lost acknowledgement retains the reservation.
Inspection observes pane metadata without capturing terminal contents. Stop targets
one session. SSH itself handles terminal input, output and window size during attachment.

## Planned extensions

Keep these responsibilities separate as they acquire real implementations.

- **Session management** tracks a host, working directory, managed session and individual runs.
  Store request IDs and last observations in SQLite when persistence is needed.
- **Runtime** creates, inspects, attaches to and stops a specific managed session on the host.
  Keep creation separate from reattachment. A missing acknowledgement or a timeout leaves the
  outcome unknown until the host can be checked.
- **Agent adapters** describe how to launch and probe the shell or Codex CLI.
- **Terminal bridge** connects the browser terminal to an existing run over WebSocket.
  Closing a browser connection releases only that attachment.

The execution host owns the process. Restarting the controller should leave a remote process
alone. Rebooting the execution host ends the original process. Neither the UI nor a zero exit
code can establish that an external action succeeded.

## Access boundary

The HTTP server listens on loopback and has no session-control endpoints. Add authentication,
origin checks and per-session authorization before enabling remote control. A private network
such as Tailscale can later provide access to the web console independently of SSH between
the controller and execution hosts. A tunnel provider is optional.
