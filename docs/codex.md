# Run Codex CLI through KiteMux

## Prepare the execution host

Use the [SSH and tmux prerequisites](sessions.md#before-starting). Install
[Codex CLI](https://developers.openai.com/codex/cli/) on the machine that will
run the work, under the account selected by your SSH alias. Open Codex there
and complete any first-time sign-in. Keep credentials on that machine.

From the controller, check a real project directory. Replace `studio` and the
path with your own values.

```sh
./bin/kitemux session probe --codex --dir "/srv/my project" studio
```

This checks the account, directory, tmux and `codex --version` without reserving
a name. **Test connection** in the host list only checks the shell prerequisites.
A successful version check cannot establish that a model is reachable or that
the account is signed in.

## Start and use Codex

1. Run [management mode](management.md#start-the-console) and unlock the console.
   For a phone on home Wi-Fi, start with `make wifi` and use
   [phone pairing](wifi.md#pair-a-phone). Save the host under **Hosts**.
2. Under **Sessions**, select **New session** and choose **Codex**. Select the
   host, enter a fresh name and check the working directory. Selecting a host
   resets that field to its default. A blank field selects the remote home.
3. Select **Create and open**. Wait for the Codex interface. Check the project
   path and review any trust or approval prompts. KiteMux supplies no initial
   instruction and leaves the host's Codex configuration in effect.
4. On a phone, tap the keyboard icon, type an instruction and tap **Enter**.
   Use the arrow buttons to navigate choices and **Esc** to dismiss a menu.
   **Ctrl+C** can interrupt work. See [touch and connectivity](browser-terminal.md#touch-and-keyboard).
5. Choose **Detach** or close the page. Open the same name with **Open terminal**
   to continue. tmux redraws the current screen. KiteMux never resends input.
6. To end the run, detach, select **Stop** and verify the type, alias, name and
   path before confirming. This closes every pane in the chosen tmux session.

A CLI-only start is also available.

```sh
./bin/kitemux session start --codex --dir "/srv/my project" studio review-1
./bin/kitemux session attach review-1
```

Use `./bin/kitemux serve --session review-1` to share that CLI-created run.
Anyone who can type into this terminal can issue instructions and approve
actions with the remote user's authority. Protect the code and unlocked browser.

## Troubleshooting

| Observation | Action |
| --- | --- |
| Codex CLI is unavailable | Check `codex --version` under the same non-interactive SSH account. Make Codex and any runtime it needs available on the SSH PATH. KiteMux also searches `/opt/homebrew/bin`, `/usr/local/bin` and `$HOME/.local/bin`. A failed preflight leaves a fresh name available |
| A login or trust screen appears | Review the account and project on the execution host. Complete setup there before continuing |
| Ready but no response | Inspect the terminal for pending input or service errors. Ready describes the last tmux observation |
| Connection lost during start or input | Return to the original name and use **Check**. Verify what arrived before typing again. Never assume the previous request failed |
| Codex exited or the host rebooted | Check the saved session. The last pane normally closes when Codex exits. A missing process cannot be reattached. Review any saved work on the host before starting a new run |

## Verification

The [automated browser test](browser-terminal.md#automated-verification) places
a small interactive test executable on the isolated SSH PATH. It checks the
selected directory, terminal input and output, Chinese text, page close and
reopen, one launch, the same PID and a confirmed stop. CI needs no Codex account.

For acceptance on a real host, open a disposable project with the installed CLI.
Use `/status` to check the directory. Send a harmless prompt, note the reply and
record the pane PID with `./bin/kitemux session inspect NAME`. Close the page,
reopen the same session and verify the original PID and a follow-up turn. On
a phone also test composition, keyboard resizing and backgrounding. Stop the
test run and confirm that a second run stays available.

See [ADR 0007](adr/0007-interactive-codex.md) for the launch and recovery boundaries.
