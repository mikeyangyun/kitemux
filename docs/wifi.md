# Pair a phone on home Wi-Fi

Use one controller, one trusted operator and one phone browser on the same
private IPv4 subnet. The controller can be connected to the home router by
Wi-Fi or Ethernet. Execution hosts still connect through the controller's SSH
configuration. The phone needs a browser and camera.

**The shortcut uses unencrypted HTTP and WebSockets.** Anyone able to observe or
modify this traffic could read commands, obtain the phone session or operate the
workspace. Only use it on a trusted private network. Prefer [HTTPS](#https)
whenever possible. Keep the port off the public Internet. This mode has no tunnel,
mobile data relay or protection against a hostile network.

## Pair a phone

1. Prepare the [SSH host](sessions.md#before-starting) and, for Codex, the
   [remote CLI](codex.md#prepare-the-execution-host). Stop any KiteMux server
   running on the same port or holding the management workspace.
2. From the repository root run `make install` after checkout or dependency
   changes. Start `make wifi`. This builds and runs
   `./bin/kitemux serve --manage --lan`. Keep the terminal open.
3. On the Mac, visit [the local console](http://127.0.0.1:8787/), enter the
   printed access code and select **Unlock**. In **Hosts**, add a trusted
   SSH alias and use **Test connection** if needed.
4. Select **Pair phone**. Check the address and transport below the QR code.
   Anyone who scans it can manage hosts, access terminals, start or stop runs
   and answer Codex approval prompts. Keep it private.
5. Within two minutes scan the code with the phone camera and open the link
   in your usual browser. The workspace opens without typing the Mac's code.
   On the Mac, look for **Phone paired**. If someone else got there first,
   select **Revoke access** immediately.
6. On the phone, select **New session → Codex**, choose your host, enter a new
   name and confirm the project directory. Select **Create and open**. Use
   [the keyboard and touch controls](browser-terminal.md#touch-and-keyboard)
   to enter instructions. Choose **Detach** to keep the remote process alive.

## Return and revoke

- A code works once. Generating a new code replaces any pending one. **Hide**
  only closes the dialog. **Cancel code** invalidates the current invitation.
- Bookmark the page after pairing. The same browser can reopen the workspace
  for up to 12 hours while the controller process and address stay the same.
  The cookie belongs to that browser. Other browsers, private tabs and installed
  web apps may have separate cookie storage.
- Use **Open terminal** on the same run to reconnect. Only one browser can write
  to a run at a time. Detach on the Mac before opening that run on the phone.
- To switch phones, choose **Phone access → Revoke access** on the Mac, then
  pair again. Revocation disconnects the active phone terminal and blocks
  subsequent requests. It cannot undo commands already sent. Remote tmux runs
  stay alive. Use **Stop** separately to end a run.
- Stopping the server invalidates both logins and outstanding QR codes.
  Reopen with `make manage` to return to local-only access.

## Choose an interface

The controller selects one private IPv4 address on an active Ethernet or
wireless adapter. On a Mac with multiple adapters, find the Wi-Fi address in
Network settings and use it explicitly. Substitute your own address here.

```sh
./bin/kitemux serve --manage --lan --lan-ip 192.168.1.50 --port 8787
```

The local listener stays on `127.0.0.1`. Both listeners use the selected port.
The app rejects public addresses, wildcard binds and peers outside the selected
private subnet. If the address changes, restart and pair again.

## HTTPS

Use a certificate trusted by the phone with the selected IP in its subject
alternative names and the matching private key. Keep these files on the
controller outside the repository. For example, after `make build` run the
following with the paths and address for your network.

```sh
./bin/kitemux serve --manage --lan --lan-ip 192.168.1.50 \
  --lan-cert /path/to/lan-cert.pem --lan-key /path/to/lan-key.pem
```

The phone link now uses HTTPS, the terminal uses WSS and the cookie is marked
Secure. The Mac continues to use the local HTTP console. Resolve certificate
errors on the controller or phone before entering commands. Do not bypass
the browser warning.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| No **Pair phone** button | Use the bundled `make wifi` mode and unlock on the Mac's loopback address |
| No suitable address or several addresses | Check the controller's private IPv4 address and supply `--lan-ip` |
| Camera opens a page that times out | Check both devices are on the same subnet, local network permission, guest Wi-Fi isolation, VPN routing and the Mac firewall rule for KiteMux. Keep the firewall enabled |
| Browser asks to scan again | The code expired, was replaced or was already used. Check **Phone access** on the Mac, revoke an old pairing and generate a fresh code |
| Page opens but the terminal is in use | Detach on the other device. A broken connection can take a heartbeat cycle to release the writer |
| Codex fails to launch | Check the selected SSH alias and [Codex prerequisites](codex.md#troubleshooting) on the execution host |

## Verification

`make test-browser` runs a [disposable SSH fixture](sessions.md#automated-loopback-test).
The phone scenario decodes the displayed QR pixels, pairs a separate browser,
rejects reuse, opens an interactive Codex test program over WSS, reloads and
checks the previous output. It revokes the live phone connection and reattaches
from the controller. CI uses two loopback listeners, a test TLS certificate and
a synthetic private peer address.

For a physical acceptance test, scan with the native camera, enter a harmless
prompt in Codex, rotate the phone, hide and reopen the keyboard and background
the browser. Reopen the same run and confirm its pane PID with
`./bin/kitemux session inspect NAME`. Revoke phone access while it is attached,
verify the phone cannot reconnect, then reattach on the Mac and stop the test run.

See [ADR 0008](adr/0008-phone-pairing.md) for scope and trade-offs.
