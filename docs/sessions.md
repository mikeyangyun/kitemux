# Operating SSH sessions

The CLI can run without the HTTP server. Use `make build` for the complete binary
or `go build -o bin/kitemux ./cmd/kitemux` for the CLI and API alone.
For a browser attachment, follow the [web terminal guide](browser-terminal.md) after starting a run.
To create and manage shells or Codex in the browser, use [management mode](management.md).

## Before starting

- Use the controller account that owns your OpenSSH configuration. Configure the user,
  port, identity and jump host in a trusted alias. Verify the host key independently and
  complete first-time SSH setup before probing. Use an unlocked local agent or a key
  available without interaction. KiteMux disables prompts and agent forwarding.
- Use an execution host with a POSIX-compatible login shell, `/bin/sh` and tmux.
  Remote commands check the non-interactive PATH plus `/opt/homebrew/bin` and
  `/usr/local/bin`. The host must allow processes to survive SSH logout.
- Choose a new local name for each run. Use 1–48 lowercase ASCII letters, digits,
  hyphens or underscores. Start with a letter or digit. Options precede positional
  arguments. An omitted directory selects the remote home directory.

## Commands

Use `./bin/kitemux session` followed by one of these commands.

| Command | Effect |
| --- | --- |
| `probe [--dir /absolute/path] [--codex] HOST` | Check the remote account, directory, tmux and optionally Codex version without reserving a name |
| `start [--dir /absolute/path] [--codex \| --counter] HOST NAME` | Reserve NAME and create one detached shell, interactive Codex process or sample counter |
| `inspect NAME` | Show tmux creation time, attached client count and pane IDs, PIDs and dead flags |
| `attach NAME` | Open a terminal on the exact saved session. Detach with **Ctrl-b**, then **d** |
| `stop NAME` | End the saved tmux session, including its windows and panes |

Choose at most one of `--codex` and `--counter`. A [Codex start](codex.md) checks
the program and directory before reservation. Shell and counter starts reserve
immediately after local validation.

Use a real interactive terminal for attachment. Standard tmux controls apply because
KiteMux uses a dedicated server per run with an empty tmux configuration. Ordinary
tmux clients can share input. Use a single writer per session. A shell `exit` or
**Ctrl-C** in the counter can end a run. Disconnecting SSH releases only the client.
Closing the last pane normally ends that session.

## Verify continuity

1. Probe a test alias with a disposable directory, for example
   `./bin/kitemux session probe --dir "/srv/test space" studio`.
2. Run `./bin/kitemux session start --counter --dir "/srv/test space" studio trial-1`.
   Attach with `./bin/kitemux session attach trial-1`. Note the latest `started`,
   `pid` and `count`. Earlier lines can be redrawn when reattaching.
3. Detach and close the controller terminal. Wait several seconds. In a new terminal,
   inspect the same name, then attach again. The latest count should have increased
   with the same startup marker and PID. Repeat with an abrupt SSH disconnect.
4. Try the same start again. It must fail. Start an independent run named `trial-2`.
   Stop `trial-1` and confirm that attaching to it fails while `trial-2` remains intact.
   Stop the second test session when finished.

## Automated loopback test

Run `make install` once and `make check test-ssh` from the repository root as a non-root
user. The integration test requires Python 3.9+, `ssh-keygen`, `/usr/bin/ssh`,
`/usr/sbin/sshd` and tmux on PATH. The standard Go tests work without a running SSH server.

The test starts an isolated SSH daemon on an ephemeral loopback port. It generates
temporary keys and pins the host key in a test-only configuration. It tests unknown
key rejection, a path with spaces and an apostrophe, duplicate starts, abrupt client
loss, terminal reattachment, ordinary detach and isolation from a second shell.
It cleans up its own sessions, keys and daemon. It does not enable system-wide remote
login. A separate machine and real network interruption still require manual testing.

## Failure and recovery

Each controller account keeps a [private mapping](adr/0004-run-identity.md) in
`~/.kitemux/sessions/NAME.json`. It contains the SSH alias, random remote ID
and, for new runs, the selected program kind.
Keep the alias pointed at the same host and user. Keep this directory across upgrades.
Preserve the sibling `workspace.json` too when using browser management.
No session output or private keys are stored there.

| Observation | Safe response |
| --- | --- |
| Host key rejection or authentication error | Check the alias, expected host identity and local agent before connecting again |
| Start interrupted, timed out or rejected | The name remains reserved. Restore connectivity and inspect that name. A new name launches independent work |
| Local record missing or damaged | Restore the controller record from a trusted backup. KiteMux cannot infer the intended session |
| Host unreachable | Treat the remote outcome as unknown. Retry inspection or attachment when reachable |
| Host reachable but original session unavailable | Check the host, account, tmux socket directory and possible host reboot. Reattachment never creates a replacement |
| Live pane | Verify the workload separately. A shell can stay open after a command exits |
| Stop acknowledged | tmux accepted the session shutdown. Independently detached processes or external work can survive |

Only use stop for a run you intend to terminate. Stopping leaves the name reserved.
Rebooting the execution host ends the original process. Rebooting only the controller
preserves its reference as long as the account's files and SSH configuration survive.
