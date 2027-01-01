# KiteMux architecture

The first build has one Go process. In development, Vite serves the frontend and proxies
API calls to that process. In a release build, Go serves both from one origin.

```mermaid
flowchart LR
  Browser["Browser / installed web app"] -->|HTTP| Server["KiteMux · Go"]
  Server --> Health["GET /api/health"]
  Server --> Web["Embedded React build"]
  Server -.-> Sessions["Session management"]
  Sessions -.-> Runtime["SSH + tmux"]
  Runtime -.-> Host["Execution host · Codex CLI"]
```

Solid lines show the current build. Dashed lines show the next development stage.
The health endpoint reports only that the local API is responding.

## Next integration

Start with an SSH host alias and an isolated tmux session that runs a counter. The first
acceptance test should disconnect the controller, reconnect it and verify the same running
process by its startup marker and advancing counter. Then connect a browser terminal and Codex CLI.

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

The starter listens on loopback and has no session-control endpoints. Add authentication,
origin checks and per-session authorization before enabling remote control. A private network
such as Tailscale can later provide access to the web console independently of SSH between
the controller and execution hosts. A tunnel provider is optional.
