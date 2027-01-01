"""Drive the bundled browser terminal through the isolated loopback SSH fixture."""

import os
from pathlib import Path
import select
import shutil
import socket
import subprocess
import tempfile

from ssh_loopback import CLI, HOST, loopback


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

            stopped = False
            try:
                verify(root, env, manage=True)
                # Verify the terminal disappeared on the host, independently of the UI.
                result = subprocess.run([*CLI, "inspect", "managed-1"], env=env,
                                        capture_output=True, text=True, timeout=25)
                stopped = result.returncode != 0 and "No replacement" in result.stderr
                if not stopped:
                    raise AssertionError("remote stop could not be confirmed")
            finally:
                if not stopped:
                    subprocess.run([*CLI, "stop", "managed-1"], env=env,
                                   capture_output=True, timeout=25)
