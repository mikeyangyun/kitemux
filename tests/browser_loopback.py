"""Drive the bundled browser terminal through the isolated loopback SSH fixture."""

import os
from pathlib import Path
import select
import shutil
import socket
import subprocess
import tempfile

from ssh_loopback import CLI, HOST, loopback


def install_codex_fixture(root):
    # An interactive stand-in on the isolated SSH PATH. No account or model is used.
    program = root / "bin/codex"
    program.write_text(r"""#!/bin/sh
set -eu
if [ "$#" -eq 1 ] && [ "$1" = --version ]; then
    echo 'codex-cli 0.0.0'
    exit 0
fi
[ "$#" -eq 0 ] && [ -t 0 ] && [ -t 1 ] || exit 2
printf '%s %s\n' "$$" "$PWD" >> "$TMUX_TMPDIR/codex-starts"
echo KM-CODEX-READY
turn=0
while IFS= read -r prompt; do
    turn=$((turn + 1))
    printf 'KM-REPLY-%s-%s-%s\n' "$$" "$turn" "$prompt"
done
""")
    program.chmod(0o700)


def verify(root, env, *, manage=False):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    options = ["--manage"] if manage else ["--session", "web-demo"]
    command = [CLI[0], "serve", "--port", str(port), *options]
    with subprocess.Popen(command, env=env, stdout=subprocess.PIPE, text=True) as server:
        try:
            if not select.select([server.stdout], [], [], 10)[0]:
                raise TimeoutError("no terminal access code from the console")
            prefix, _, code = server.stdout.readline().strip().partition(": ")
            if prefix != "Terminal access code" or not code:
                raise RuntimeError("expected the console access code on stdout")

            # Playwright's browsers live under the developer's HOME, outside the fixture.
            browser_env = dict(os.environ, KITEMUX_TEST_URL=f"http://127.0.0.1:{port}",
                               KITEMUX_TEST_CODE=code, KITEMUX_TEST_ROOT=str(root))
            if manage:
                directory = root / "project's workspace"
                directory.mkdir()
                install_codex_fixture(root)
                browser_env.update(KITEMUX_TEST_HOST=HOST, KITEMUX_TEST_DIR=str(directory))
            mode = "manage" if manage else "shared"
            subprocess.run(["node", "web/tests/terminal.mjs", mode],
                           env=browser_env, check=True, timeout=90)
        finally:
            server.terminate()
            server.wait(timeout=8)


if __name__ == "__main__":
    if os.geteuid() == 0 or not shutil.which("tmux"):
        raise SystemExit("Run as a non-root user with tmux on PATH")
    with tempfile.TemporaryDirectory(prefix="km-web-", dir="/tmp") as tmp:
        root = Path(tmp).resolve()
        with loopback(root) as env:
            try:
                subprocess.run([*CLI, "start", "--dir", root, HOST, "web-demo"],
                               env=env, check=True, timeout=25)
                verify(root, env)
            finally:
                subprocess.run([*CLI, "stop", "web-demo"], env=env, timeout=25, check=True)

            pending = ["managed-1", "managed-codex", "phone-codex"]
            try:
                verify(root, env, manage=True)
                # Keep Go and Playwright caches under the developer's home.
                # Use the private SSH wrapper and workspace for all terminal operations.
                phone_env = dict(os.environ, PATH=env["PATH"], KITEMUX_TEST_ROOT=str(root),
                                 KITEMUX_TEST_HOST=HOST)
                subprocess.run(["go", "test", "-tags", "webui", "-count=1", "-v",
                                "-run", "^TestPhoneBrowser$", "./internal/server"],
                               env=phone_env, check=True, timeout=90)
                # Check each stopped tmux session independently of the browser.
                for name in pending.copy():
                    result = subprocess.run([*CLI, "inspect", name], env=env,
                                            capture_output=True, text=True, timeout=25)
                    if result.returncode == 0 or "No replacement" not in result.stderr:
                        raise AssertionError(f"remote stop could not be confirmed for {name}")
                    pending.remove(name)
            finally:
                for name in pending:
                    subprocess.run([*CLI, "stop", name], env=env,
                                   capture_output=True, timeout=25)
