# KiteMux

🪁 KiteMux is an open-source, self-hosted console for running and monitoring AI coding agents
across your own machines. The roadmap starts with Codex CLI, followed by Claude Code and Gemini CLI.

**Current status** — The Go server and responsive React console run locally. The overview checks the
API and shows the latest response time. Remote hosts, terminal sessions and agent control are planned.

## Run locally

From the repository root, use Go 1.26, Node.js 24, pnpm 11 and Make.
The frontend pins its package manager in [web/package.json](web/package.json).

```sh
make install
make run
```

Open [the console](http://127.0.0.1:8787/). Use **Refresh** to check the API again.
The server listens on the loopback interface only. It has no authentication yet.
Keep it on your development machine.

## Check an execution host

Use a trusted OpenSSH alias with a verified host key and non-interactive key authentication.
The execution host needs a POSIX-compatible login shell and tmux. Probe it without creating
a session, using an optional absolute working directory.

```sh
./bin/kitemux session probe --dir "/srv/my project" studio
```

The command prints the remote host, user, directory and tmux version. It never installs tools.

## Develop

After `make install`, run these commands in separate terminals.

| Command | Purpose |
| --- | --- |
| `make dev-api` | Start the Go API on [port 8787](http://127.0.0.1:8787/api/health) |
| `make dev-web` | Start Vite on [port 5173](http://127.0.0.1:5173/) with an `/api` proxy |

The development API leaves the UI to Vite. Stop it before using `make run` on the same port.

## Check and build

```sh
make check build
./bin/kitemux serve --port 8788
```

`make check` type-checks and builds the frontend, runs Go vet and tests both the API-only and
embedded builds. `make build` bundles the frontend in a single executable using the `webui` Go build
tag. The executable runs without Node.js or a separate web server.

## Project layout

| Path | Responsibility |
| --- | --- |
| [cmd/kitemux](cmd/kitemux) | CLI, listener and graceful shutdown |
| [internal/remote](internal/remote) | OpenSSH operations on execution hosts |
| [internal/server](internal/server) | HTTP routes and API tests |
| [web/src](web/src) | React console and server health state |
| [web/public](web/public) | Icons and the web app manifest |
| [web/embed.go](web/embed.go) | Go adapter for the production web bundle |

See the [documentation index](docs/README.md) for architecture, design decisions and their trade-offs.

## License

[Apache License 2.0](LICENSE)
