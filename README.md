# KiteMux

🪁 KiteMux is an open-source, self-hosted console for running and monitoring AI coding agents
across your own machines. Codex CLI is supported. Claude Code and Gemini CLI are planned.

**Current status** — Manage SSH hosts and launch a shell or interactive Codex CLI
in a remote directory. Use the same browser terminal on desktop or mobile to read
output, type instructions, detach and return to the running process.

## Run locally

From the repository root, use Go 1.26, Node.js 24, pnpm 11 and Make.
The frontend pins its package manager in [web/package.json](web/package.json).

```sh
make install
make run
```

Open [the console](http://127.0.0.1:8787/). Use **Refresh** to check the API again.
The server listens on loopback. By default it shares no sessions.

## Manage hosts and sessions

Set up a trusted [SSH alias and tmux](docs/sessions.md#before-starting) first.
Stop any existing server on the same port, then run the following from the repository.

```sh
make manage
```

This builds KiteMux and runs `./bin/kitemux serve --manage`. Enter the printed code
at [the console](http://127.0.0.1:8787/). In **Hosts**, add a trusted alias and
test the connection. In **Sessions**, select **New session**, choose **Shell**
or **Codex**, select the host and enter a fresh name and working directory.
Select **Create and open** to launch the session.
Use **Detach** to keep working later. **Stop** ends the selected tmux session after confirmation.

Keep this code private. It grants access to the controller's SSH capabilities and
all browser-managed runs. See the [management guide](docs/management.md) for scope,
mobile interaction and recovery.

## Pair a phone on home Wi-Fi

After `make install`, stop the current server and run `make wifi` on the controller.
This runs the bundled `serve --manage --lan` mode. Keep both devices on the same
trusted private network. **The shortcut uses unencrypted HTTP.** Anyone who can
intercept that traffic could read terminal data or take over the session.
Use [HTTPS](docs/wifi.md#https) for sensitive work. Never forward this port.

1. On the Mac, open [the local console](http://127.0.0.1:8787/) and enter the
   code printed in the terminal. Select **Pair phone** next to the workspace actions.
2. Scan the QR code with the phone camera within two minutes. Open the link
   in your regular browser. The phone gets full workspace access.
3. Choose **New session**, **Codex**, a host, a fresh name and the project directory.
   Use **Create and open**. Add a host first if the workspace is empty.
4. On the Mac, use **Phone access → Revoke access** to disconnect the phone
   and keep the remote sessions running.

See the [Wi-Fi guide](docs/wifi.md) for multiple adapters, pairing lifetime,
firewall checks and phone verification. `make manage` stays local.

## Run Codex

Install and sign in to [Codex CLI](https://developers.openai.com/codex/cli/)
on the **execution host** under the SSH account. In the new session form choose
**Codex** and an existing project directory. KiteMux checks `codex --version`
before reserving the name. Review any trust and approval prompts in the terminal.
Reopen the same session after detaching to continue working.

For a CLI-only workflow, use the same SSH alias and a fresh name.

```sh
./bin/kitemux session probe --codex --dir /srv/project studio
./bin/kitemux session start --codex --dir /srv/project studio review-1
./bin/kitemux session attach review-1
```

See the [Codex guide](docs/codex.md) for setup, mobile use and recovery.

## Share an existing browser terminal

With the [execution host prerequisites](docs/sessions.md#before-starting) in place, stop
any existing `make run` on port 8787. Replace `studio` with your trusted SSH alias.

```sh
make build
./bin/kitemux session start studio work-1
./bin/kitemux serve --session work-1
```

Skip the start command for an existing run. Open [the console](http://127.0.0.1:8787/),
enter the code printed by `serve`, select **Unlock**, then **Open terminal**.
Run `echo $$`, close the page, reopen it and connect to the same run. The shell PID
should match. Select **Detach** to leave it running. Repeat `--session` to share more runs.

Keep the code private. Anyone with it and local access can type into every shared
terminal. Read the [browser terminal guide](docs/browser-terminal.md) for mobile controls,
access limits and recovery.

## Check an execution host

Use a trusted OpenSSH alias with a verified host key and non-interactive key authentication.
The execution host needs a POSIX-compatible login shell and tmux. Probe it without creating
a session, using an optional absolute working directory.

```sh
./bin/kitemux session probe --dir "/srv/my project" studio
```

The command prints the remote host, user, directory and tmux version. It never installs tools.

## Start and reconnect

In a terminal, replace `studio` with your trusted alias and use a fresh name for each run.

```sh
./bin/kitemux session start --counter studio demo-1
./bin/kitemux session attach demo-1
```

Press **Ctrl-b**, release both keys, then press **d**. Close the terminal if you like.
From the same controller account, return to the repository and run the following.

```sh
./bin/kitemux session inspect demo-1
./bin/kitemux session attach demo-1
```

Check that the latest line has the original startup time and PID with a higher count.
Detach again. Use `./bin/kitemux session stop demo-1` only when you want to end that
tmux session. Use no mode flag for a regular shell, or `--codex` for Codex CLI.
All three support `--dir`.

Run names remain reserved, including after stop or a lost SSH reply. Inspect the
original run before taking further action. See the [session guide](docs/sessions.md)
for recovery, storage and test instructions.

## Develop

After `make install`, run these commands in separate terminals.

| Command | Purpose |
| --- | --- |
| `make dev-api` | Start the Go API on [port 8787](http://127.0.0.1:8787/api/health) |
| `make dev-web` | Start Vite on [port 5173](http://127.0.0.1:5173/) with an `/api` proxy |

The development API leaves the UI to Vite. Stop it before using `make run` on the same port.
For management, use `go run ./cmd/kitemux serve --manage` in place of `make dev-api`.
To develop with a shared session, use `go run ./cmd/kitemux serve --session work-1`.
Vite proxies both HTTP and WebSocket traffic.

## Check and build

```sh
make check build
./bin/kitemux serve --port 8788
```

`make check` type-checks and builds the frontend, runs Go vet and tests both the API-only and
embedded builds. `make build` bundles the frontend in a single executable using the `webui` Go build
tag. The executable runs without Node.js or a separate web server. See the
[browser test instructions](docs/browser-terminal.md#automated-verification) for the full SSH path.

## Project layout

| Path | Responsibility |
| --- | --- |
| [cmd/kitemux](cmd/kitemux) | CLI, listener and graceful shutdown |
| [internal/remote](internal/remote) | OpenSSH operations on execution hosts |
| [internal/session](internal/session) | Controller-side run identities and duplicate protection |
| [internal/workspace](internal/workspace) | Host catalog, managed run bindings and last observations |
| [internal/server](internal/server) | HTTP routes, console authorization and WebSocket bridge |
| [web/src](web/src) | React console, xterm.js terminal and touch controls |
| [web/public](web/public) | Icons and the web app manifest |
| [web/embed.go](web/embed.go) | Go adapter for the production web bundle |

See the [documentation index](docs/README.md) for architecture, design decisions and their trade-offs.

## License

[Apache License 2.0](LICENSE)
