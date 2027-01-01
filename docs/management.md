# Manage SSH hosts and sessions

## Start the console

Use a controller account with a [trusted SSH alias](sessions.md#before-starting),
a verified host key and non-interactive authentication. The remote host needs tmux.
Stop any server using port 8787. From a fresh checkout, run the following.

```sh
make install
make manage
```

For an existing bundled binary use `./bin/kitemux serve --manage`. Open
[the local console](http://127.0.0.1:8787/), enter the code printed by this
process and select **Unlock**. Keep the code and the unlocked browser private.
Closing a tab leaves the browser unlocked. Restarting the server rotates the code.

| Command | Browser access |
| --- | --- |
| `serve` | Health and empty session list |
| `serve --session work-1` | Interactive terminal for each explicitly selected run |
| `serve --manage` | Register SSH hosts and create, attach to, inspect and stop workspace runs |
| `serve --manage --lan` | Same workspace, plus [one paired phone browser](wifi.md) on a private subnet |

Management is for the trusted controller operator. The operator can add any valid
target reachable with the account's SSH configuration and credentials. A shell
has the remote account's permissions. Existing CLI-only runs stay outside the
management list. Use [terminal sharing](browser-terminal.md) to share those runs.

## Add a host

1. Select **Hosts** and **Add host**. Enter the controller's SSH alias, such as
   `studio`. Configure the user, port, keys and any jump host in OpenSSH.
2. Optionally enter a display name and a default directory such as
   `/srv/my project`. Enter the literal path without shell quotes. Leave it
   blank to use the remote home. Select **Save host**.
3. Select **Test connection** to check SSH, tmux and access to the default
   directory. **Reachable** reflects this test. Saving a host alone makes no
   SSH connection.
4. **Edit** changes the label and default for future sessions. To use a different
   alias, add a host. **Remove** keeps SSH configuration and session history.
   First resolve any pending, ready or unknown sessions on the host.

## Create, return and stop

1. Go to **Sessions** and select **New session**. Choose **Shell** (default) or
   [**Codex**](codex.md), then choose a host.
   Each selection fills in that host's default directory.
2. Enter a fresh name such as `site-1`. Use 1–48 lowercase ASCII letters, digits,
   hyphens or underscores, starting with a letter or digit. Names are shared
   with the CLI and remain reserved after use.
3. Keep or change the existing absolute path in **Working directory**. Clear
   it to use the remote home for this run. Select **Create and open**. Check
   the directory with `pwd` in a shell or `/status` in Codex.
4. Use **Detach** or close the tab to leave the program running. Return to
   **Sessions** and select **Open terminal** on the same name. Reattaching
   never starts a replacement.
5. To end the session, leave the terminal, select **Stop** and check the name,
   alias and initial directory. **Cancel** keeps it running. **Stop session**
   ends all windows and panes in that tmux session. Unsaved work can be lost.

On small screens the forms open from the bottom. Tap the terminal to focus
input and use the [touch controls](browser-terminal.md#touch-and-keyboard)
for special keys. By default the server listens on the controller's loopback
interface. To use a phone on the same trusted network, start with `make wifi`
and [scan the QR code](wifi.md#pair-a-phone).

## Recovery

**Last update** records the last observation. Use **Check** to inspect the
original remote identity. Reloading the page only reads the local list.

| Situation | What to do |
| --- | --- |
| Directory, tmux, Codex or SSH preflight failed | Fix the path or host setup and retry. A failed preflight leaves a fresh name available |
| Name reserved or no reply after creation | Refresh the list and check the original name before submitting more work. If absent, run `./bin/kitemux session inspect NAME` on the controller |
| Ready | Open the terminal. If attachment fails, check the session and connectivity |
| Unknown | Restore SSH connectivity and check again. The operation may have reached the host |
| Missing | The host could not find the saved tmux session. Verify the target and check again before deciding to start fresh |
| Stopped | Stop was acknowledged. Use a new name for future work |
| Controller restarted | Restart management under the same account, unlock with the new code and check the saved session |

The controller stores private metadata in `~/.kitemux/workspace.json` alongside
[the CLI records](sessions.md). Keep both together when backing up or moving the
controller. Only one management process can hold the workspace lock. If startup
cannot verify a binding, restore a matching set of records. Never edit a run ID
to redirect an existing name. See [ADR 0006](adr/0006-web-management.md) for
the persistence and recovery model.

## Verification

Follow the [browser test setup](browser-terminal.md#automated-verification).
`make test-browser` uses a temporary SSH server and a touch-sized viewport.
It checks host setup and editing, a missing directory followed by a corrected
path, the original shell PID, variable and working directory after reattachment,
stop cancellation, confirmed stop and host removal. A [Codex test program](codex.md#verification)
also checks touch input and reconnect. CLI inspection independently verifies
that both stopped tmux sessions are gone.
