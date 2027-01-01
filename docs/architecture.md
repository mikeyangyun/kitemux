# KiteMux architecture

One Go executable has two entry points. `serve` runs the local HTTP server.
`session` runs a CLI operation independently of that server. In development Vite
proxies API calls. In a release build Go serves both the console and API from one origin.

```mermaid
flowchart LR
  Browser["Browser / installed web app"] -->|HTTP| Server["KiteMux · Go"]
  Phone["Paired phone browser"] -->|HTTP or HTTPS| LAN["Optional private IPv4 listener"]
  LAN -->|Same workspace| Workspace
  LAN -->|WS or WSS| Bridge
  Server --> Health["GET /api/health"]
  Server --> Web["Embedded React build"]
  CLI["KiteMux CLI"] --> Store["Local run records"]
  CLI --> Runtime["OpenSSH client"]
  Runtime -->|SSH| Host["Execution host · isolated tmux"]
  Host --> Process["Shell or continuity counter"]
  Server -->|Load selected records| Store
  Server -->|Management mode| Workspace["Hosts and managed runs"]
  Workspace --> Index["Local workspace index"]
  Workspace -->|Reserve and verify| Store
  Workspace -->|Probe, start, inspect, stop| Runtime
  Browser -->|WebSocket| Bridge["Go · authorized terminal bridge"]
  Server -->|Authorize selected run| Bridge
  Bridge -->|Local PTY| Runtime
  Host --> Codex["Interactive Codex CLI"]
```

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
  opt Codex
    CLI->>Host: Verify directory, tmux and Codex version
  end
  CLI->>Store: Reserve name, kind and random ID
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

## Browser management

The [management guide](management.md) covers the operator workflow.
[ADR 0006](adr/0006-web-management.md) explains why management is opt-in.
The React client discovers management mode from the `X-KiteMux-Mode: manage`
header on `GET /api/sessions`. After unlock it loads the host catalog and run
list. A host supplies an OpenSSH alias and an optional default working directory.
The client copies that default into the form when the host changes and sends the
resulting directory explicitly. An empty value selects the remote home.

```mermaid
sequenceDiagram
  participant UI as Browser
  participant W as Go workspace
  participant Store as Local records and index
  participant Host as SSH and tmux
  UI->>W: Create session with kind, host, name and directory
  W->>Host: Check SSH, tmux, directory and selected program
  alt Preflight fails
    W-->>UI: Correct the request, no reservation
  else Preflight succeeds
    W->>Store: Reserve name and persist binding as unknown
    Note over W,Store: Both writes must succeed before start
    W->>Host: Start the exact run once
    alt Start confirmed
      W->>Store: Record ready
      W-->>UI: Return run and open terminal
    else Reply lost
      W-->>UI: Keep reservation, check original run
    end
  end
  UI->>W: Check original name
  W->>Host: Inspect saved identity
  W->>Store: Record ready, missing or unknown
```

One process holds `workspace.lock`. Each index update atomically replaces
`workspace.json`. The server verifies every binding against its CLI record on
startup. Independent SSH operations can run concurrently. A per-run guard
serializes changes and blocks new attachments while an operation is pending.
A confirmed stop targets the saved identity. The controller records **Unknown**
before sending the stop so a crash cannot leave a stale success indication.
List responses report the last observation and any pending action. A list refresh
does not initiate SSH activity.

## Browser attachments

The [browser terminal](browser-terminal.md) uses xterm.js, a WebSocket on the same
origin and a PTY for a single OpenSSH client. In sharing mode the controller loads
selected records at startup. Management mode resolves eligible runs from the
workspace at each connection. [ADR 0005](adr/0005-browser-terminal.md) describes the trust model,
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
  Go-->>UI: Sessions within the current scope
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
  Note over Host: Original program keeps running
```

Binary frames carry terminal bytes. A text frame carries one resize object with integer
`cols` and `rows`. The bridge accepts 2–500 columns and 2–250 rows. Incoming frames
are limited to 64 KiB, with 128 bytes for resize controls. The server forwards output
in chunks up to 16 KiB with a ten-second write deadline and pings every twenty seconds.
The client splits input into 32 KiB chunks and disconnects on a pending input or output
queue above 2 MiB. It never resends keystrokes across connections.

## Program selection

The management API accepts `kind` on `POST /api/sessions`. The supported values
are `shell` and `codex`. Omitting the field preserves the existing shell workflow.
The continuity counter remains CLI-only. The reservation and workspace index
both store the requested kind. On startup the workspace verifies host, kind and
ID. Older workspace entries map to shells. Older standalone CLI records carry
no type information and still resolve to the same ID.

The [Codex path](codex.md) adds a version check before reservation. The remote
start script changes to the chosen directory and gives tmux a fixed argument
list to launch the executable in its own PTY. The controller never injects a
command into an interactive shell. Codex uses the remote account's configuration,
authentication and permissions. The same WebSocket bridge forwards input and
output for both programs. Browser attachments request UTF-8 from tmux even when
SSH does not supply a locale. [ADR 0007](adr/0007-interactive-codex.md) covers
the alternatives and limitations.

## Execution boundary

The execution host owns the process. Restarting the controller should leave a remote process
alone. Rebooting the execution host ends the original process. Neither the UI nor a zero exit
code can establish that an external action succeeded. A ready run records a tmux
observation. KiteMux does not infer model availability, pending approvals or task
completion from terminal text.

## Access boundary

The console always has an IPv4 loopback listener. Plain `serve` exposes no terminals.
`--session` allows terminal input for selected names. `--manage` allows a trusted
operator to register SSH targets, launch shells or Codex and control workspace runs. These
modes are mutually exclusive. The management API never enumerates other CLI records.
Management writes require the console cookie, an exact origin and a bounded JSON
body. OpenSSH retains control of credentials and host verification. The controller
trusts its local account, local services and SSH configuration.

## Phone pairing

Only the bundled `serve --manage --lan` mode adds a listener. The controller binds
one assigned private IPv4 address on the configured port. The listener checks
the peer's source address against the selected interface subnet and rejects
unexpected Host and Origin values. Forwarding headers have no authority.
Each listener serves the web app, API and WebSocket on its own origin.

```mermaid
sequenceDiagram
  participant Mac as Local browser
  participant Go as Controller
  participant Phone as Phone browser
  Mac->>Go: Unlock over loopback with printed code
  Mac->>Go: POST /api/pairing
  Go-->>Mac: Single-use URL and lifetime
  Mac-->>Phone: Scan locally rendered QR
  Phone->>Go: GET / on LAN address
  Note over Phone: Clear fragment before loading workspace
  Phone->>Go: POST /api/pair with invitation in body
  Go-->>Phone: Independent phone cookie
  Phone->>Go: Create or attach using existing management API
  Mac->>Go: DELETE /api/pairing
  Go--xPhone: Cancel phone requests and terminal connection
  Note over Go: Remote tmux and local login survive
```

The local browser polls `GET /api/pairing` while the dialog is visible. Only a
local authenticated write can generate a new invitation or revoke access.
The LAN listener accepts only the phone cookie for protected requests. Both
listeners share the workspace lock, immutable run identities and in-process
writer registry. Each authorized phone request is tied to the paired session's
cancellation context, including after WebSocket upgrade.

The [Wi-Fi guide](wifi.md) covers transport choices and limitations.
[ADR 0008](adr/0008-phone-pairing.md) explains the trust model and expiry policy.
This mode provides no public endpoint or tunnel.
