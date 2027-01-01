# Browser terminal guide

To register hosts and launch shells or [Codex](codex.md), use [management mode](management.md).
The following setup covers sharing specific runs. Both modes use the same terminal.

## Open an existing shell

Build the [bundled console](../README.md#run-locally) and follow the
[SSH setup](sessions.md#before-starting). For a first run, use a new name and your
own trusted alias in place of `studio`.

```sh
./bin/kitemux session start studio work-1
./bin/kitemux serve --session work-1
```

If the run already exists, use only the second command. Each additional `--session NAME`
adds an existing local record to the same access scope. The list shows what was shared
when the server started. A listed run can be offline or already finished.

1. Go to [the local console](http://127.0.0.1:8787/) and enter the access code from
   the controller terminal. Select **Unlock**.
2. Choose **Open terminal**. Wait for the remote prompt. Run
   `KM_CHECK=kept` and then `echo "$$ $KM_CHECK"` to see the shell PID and a variable.
3. Select **Detach** or close the tab. Leave the remote shell running.
4. Return to the console in the same browser and open the same name. Repeat
   `echo "$$ $KM_CHECK"`. The same PID and value confirm continuity.

A page reload returns to the list. The browser attaches on request and sends no previous
input. The server never records a transcript. tmux redraws the current screen.
Running `exit`, sending an interrupt or using tmux commands can end real work.

## Touch and keyboard

Tap the terminal or the keyboard icon to focus input. The bottom row sends **Esc**,
**Tab**, **Ctrl+C**, four cursor keys and **Enter**. **Ctrl+C** interrupts the
foreground command. Use **Detach** to leave it running. The terminal resizes with the
visible viewport and respects safe areas. Zoom remains available.

The listener is on `127.0.0.1` on the controller. On a phone, that address points to
the phone itself. A phone needs a separately configured trusted connection that can
reach the controller's loopback listener under the expected origin. The mobile layout
alone does not provide a LAN or cellular connection. Keep this build off public networks.

## Recovery and access

| What you see | What to do |
| --- | --- |
| No shared sessions | Restart the console with one or more `--session NAME` arguments |
| In use | Detach in the first tab. Then select **Reconnect**. A dropped connection can take a heartbeat cycle to clear |
| Detached or disconnected | Use **Reconnect** for the original run. If it fails, use `kitemux session inspect NAME` to check the host |
| Server restarted | Return to **Sessions**, unlock with the new code and select the original name |
| Buffer full | Check what the remote program received before entering anything again |

The access code is valid for this server process. Keep its standard output private.
The code grants interactive input for **all** shared runs, including the ability
to answer Codex approval prompts. Unlocking issues an HttpOnly,
SameSite=Strict session cookie scoped to `/api/`. Closing a tab leaves the browser
unlocked. Stop the server to invalidate the code, cookie and browser connections.
Cookies are scoped to a host and path across ports. Use a trusted local machine.

Only one browser writer can attach to a given remote ID per console process. Other
CLI clients and separate server processes are independent. Avoid editing through
multiple clients at once. See the [decision record](adr/0005-browser-terminal.md).

## Automated verification

Use the [loopback prerequisites](sessions.md#automated-loopback-test). Run as a regular
user from the repository root. WebKit is optional.

```sh
make install
pnpm --dir web exec playwright install chromium webkit
make check test-ssh test-browser
BROWSER=webkit make test-browser
```

The test runs the bundled server and a disposable SSH fixture. It checks exclusive
writing, reconnecting after a tab closes, a retained shell PID and variable, touch
input and a shorter terminal after the visible area shrinks. It also tests the
[management workflow](management.md#verification). CI runs Chromium.
Physical keyboard behavior, IME composition and app switching on a phone still need
device testing. For acceptance, check keyboard show and hide, rotation, Chinese text
entry, cursor movement, pasted text and resuming after background suspension.
