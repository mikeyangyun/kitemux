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
  Server -->|Load selected records| Store
  Browser -->|WebSocket| Bridge["Go · authorized terminal bridge"]
  Server -->|Authorize selected run| Bridge
  Bridge -->|Local PTY| Runtime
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

## Browser attachments

The [browser terminal](browser-terminal.md) uses xterm.js, a WebSocket on the same
origin and a PTY for a single OpenSSH client. The controller reads the selected records
once at startup. [ADR 0005](adr/0005-browser-terminal.md) describes the trust model,
writer ownership and mobile interaction.

```mermaid
sequenceDiagram
  participant UI as Browser
  participant Go as Console
  participant SSH as Local PTY and SSH
  participant Host as Remote tmux
  UI->>Go: POST /api/login with access code
  Go-->>UI: Session cookie
  UI->>Go: GET /api/sessions
  Go-->>UI: Shared names and aliases
  UI->>Go: WebSocket with name and initial size
  Go->>Go: Verify host, origin, cookie and run, claim writer
  Go->>SSH: Open PTY at requested size
  SSH->>Host: Attach to the saved socket and exact session
  UI->>Go: Input bytes or resize messages
  Go->>SSH: PTY input and window size
  SSH-->>Go: PTY output
  Go-->>UI: Terminal bytes
  UI--xGo: Detach or lose connection
  Go->>SSH: Close PTY and reap the SSH client
  Go->>Go: Release writer
  Note over Host: Original shell keeps running
```

Binary frames carry terminal bytes. A text frame carries one resize object with integer
`cols` and `rows`. The bridge accepts 2–500 columns and 2–250 rows. Incoming frames
are limited to 64 KiB, with 128 bytes for resize controls. The server forwards output
in chunks up to 16 KiB with a ten-second write deadline and pings every twenty seconds.
The client splits input into 32 KiB chunks and disconnects on a pending input or output
queue above 2 MiB. It never resends keystrokes across connections.

## Planned extensions

Keep these responsibilities separate as they acquire real implementations.

- **Session management** tracks a host, working directory, managed session and individual runs.
  Store request IDs and last observations in SQLite when persistence is needed.
- **Runtime** creates, inspects, attaches to and stops a specific managed session on the host.
  Keep creation separate from reattachment. A missing acknowledgement or a timeout leaves the
  outcome unknown until the host can be checked.
- **Agent adapters** describe how to launch and probe the shell or Codex CLI.

The execution host owns the process. Restarting the controller should leave a remote process
alone. Rebooting the execution host ends the original process. Neither the UI nor a zero exit
code can establish that an external action succeeded.

## Access boundary

The console listens on IPv4 loopback. Only the CLI starts or stops sessions. The web
terminal grants interactive shell access for explicitly shared names. The controller
trusts its local account, local services and SSH configuration. Remote browser access
requires a separate transport and access review. This release includes no tunnel.
