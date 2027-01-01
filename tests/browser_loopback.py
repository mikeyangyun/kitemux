"""Drive the bundled browser terminal through the isolated loopback SSH fixture."""

import os
from pathlib import Path
import select
import shutil
import socket
import subprocess
import tempfile

from ssh_loopback import CLI, HOST, loopback


def verify(root, env):
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    command = [CLI[0], "serve", "--port", str(port), "--session", "web-demo"]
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
            subprocess.run(["node", "web/tests/terminal.mjs"], env=browser_env,
                           check=True, timeout=90)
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
