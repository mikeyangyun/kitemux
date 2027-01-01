"""Exercise the built CLI with disposable OpenSSH keys, a loopback sshd and real tmux."""

import contextlib
import errno
import fcntl
import os
from pathlib import Path
import pty
import pwd
import re
import select
import shutil
import signal
import socket
import struct
import subprocess
import tempfile
import termios
import time

CLI = ["./bin/kitemux", "session"]
HOST = "kitemux-test"


@contextlib.contextmanager
def loopback(root):
    for name in ("host", "client"):
        subprocess.run(["ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", root / name],
                       check=True)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    # The test owns the entire 0700 directory. No user SSH files are read.
    (root / "sshd.conf").write_text(f"""ListenAddress 127.0.0.1
Port {port}
PidFile {root}/sshd.pid
HostKey {root}/host
AuthorizedKeysFile {root}/client.pub
AllowUsers {pwd.getpwuid(os.getuid()).pw_name}
StrictModes no
AuthenticationMethods publickey
PasswordAuthentication no
KbdInteractiveAuthentication no
DisableForwarding yes
PermitUserRC no
PermitRootLogin no
UsePAM no
SetEnv TMUX_TMPDIR={root} PATH={root}/bin:/usr/bin:/bin:/usr/sbin:/sbin ZDOTDIR={root}
LogLevel ERROR
""")
    (root / "known_hosts").write_text(f"{HOST} " + (root / "host.pub").read_text())
    (root / "ssh.conf").write_text(f"""Host {HOST}
    HostName 127.0.0.1
    Port {port}
    HostKeyAlias {HOST}
    UserKnownHostsFile {root}/known_hosts
    GlobalKnownHostsFile none
    IdentityFile {root}/client
    IdentitiesOnly yes
    IdentityAgent none
    UpdateHostKeys no
Host * !{HOST}
    ProxyCommand /usr/bin/false
""")
    (root / "bin").mkdir()
    (root / "bin/tmux").symlink_to(shutil.which("tmux"))
    wrapper = root / "bin/ssh"
    wrapper.write_text(f'#!/bin/sh\nexec /usr/bin/ssh -F {root}/ssh.conf "$@"\n')
    wrapper.chmod(0o700)

    env = dict(os.environ, HOME=str(root), PATH=f"{root}/bin:" + os.environ["PATH"],
               TERM="xterm-256color", TMUX_TMPDIR=str(root))
    cmd = ["/usr/sbin/sshd", "-D", "-e", "-f", root / "sshd.conf"]
    with subprocess.Popen(cmd) as daemon:
        try:
            for _ in range(100):
                if daemon.poll() is not None:
                    raise RuntimeError("test sshd exited early")
                if (root / "sshd.pid").exists():
                    break
                time.sleep(0.05)
            else:
                raise TimeoutError("test sshd did not start")
            yield env
        finally:
            daemon.terminate()
            daemon.wait(timeout=5)


def attach(env, *, drop, min_count=0):
    """Read a real tmux redraw. Kill only this client's process group or detach normally."""
    master, slave = pty.openpty()
    # openpty can default to 0x0. Give tmux enough space to redraw a full line.
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 100, 0, 0))
    client = subprocess.Popen(CLI + ["attach", "first"], env=env, start_new_session=True,
                              stdin=slave, stdout=slave, stderr=slave)
    os.close(slave)
    try:
        data = b""
        sample = None
        redraw = None
        deadline = time.monotonic() + 12
        while time.monotonic() < deadline:
            if not select.select([master], [], [], 0.2)[0]:
                if client.poll() is not None:
                    break
                continue
            try:
                chunk = os.read(master, 8192)
            except OSError as exc:
                if exc.errno != errno.EIO:  # Linux signals PTY EOF with EIO.
                    raise
                break
            if not chunk:
                break
            # Continue draining the terminal during detach. macOS can block
            # the SSH client's exit until all pending output has been read.
            if sample is None:
                data += chunk
                lines = re.findall(rb"started=(\d+) pid=(\d+) count=(\d+)(?=\D)", data)
                if lines and int(lines[-1][2]) >= min_count:
                    current = tuple(map(int, lines[-1]))
                    if drop:
                        return current
                    # Initial output can be the old screen before the new client
                    # is ready for keys. Wait for a fresh counter tick to detach.
                    if redraw is None:
                        redraw = current
                    elif current[2] > redraw[2]:
                        sample = current
                        os.write(master, b"\x02")
                        time.sleep(0.05)
                        os.write(master, b"d")
        else:
            phase = "detach" if sample else "live counter" if redraw else "initial redraw"
            raise TimeoutError(f"timed out waiting for {phase}")
        assert sample and client.wait(timeout=5) == 0, "attachment or detach failed"
        return sample
    finally:
        os.close(master)
        if client.poll() is None:
            os.killpg(client.pid, signal.SIGKILL)
            client.wait(timeout=5)


def verify(root, env):
    def run(*args, success=True):
        result = subprocess.run([*CLI, *args], env=env, stdin=subprocess.DEVNULL,
                                capture_output=True, text=True, timeout=25)
        if (result.returncode == 0) != success:
            raise AssertionError(f"unexpected result for {args[0]}: {result.stderr}")
        return result.stdout if success else result.stderr

    directory = root / "project's workspace"
    directory.mkdir()
    trusted = root / "known_hosts"
    keys = trusted.read_bytes()
    trusted.write_bytes(b"")
    run("probe", HOST, success=False)
    trusted.write_bytes(keys)
    assert str(directory) in run("probe", "--dir", directory, HOST)
    start = ("start", "--dir", directory, "--counter", HOST, "first")
    run(*start)
    assert "already reserved" in run(*start, success=False)
    run("start", HOST, "second")
    second = run("inspect", "second")
    before = attach(env, drop=True)
    time.sleep(2.5)
    observed = run("inspect", "first")
    assert "clients=0" in observed and f"pid={before[1]} " in observed
    after = attach(env, drop=False, min_count=before[2] + 1)
    assert before[:2] == after[:2] and after[2] > before[2], (before, after)
    assert "clients=0" in run("inspect", "first")
    run("stop", "first")
    assert "No replacement" in run("attach", "first", success=False)
    run("inspect", "first", success=False)
    assert run("inspect", "second") == second
    run("stop", "second")
    print(f"SSH reconnect passed, same startup and PID, count {before[2]} -> {after[2]}")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run without Python optimization so assertions are enabled")
    if os.geteuid() == 0 or not shutil.which("tmux"):
        raise SystemExit("Run as a non-root user with tmux on PATH")
    with tempfile.TemporaryDirectory(prefix="km-", dir="/tmp") as tmp:
        root = Path(tmp).resolve()
        with loopback(root) as env:
            try:
                verify(root, env)
            finally:
                # Clean up only random sockets in this private test directory.
                for path in root.glob("tmux-*/km-*"):
                    if path.is_socket():
                        subprocess.run(["tmux", "-S", path, "kill-server"], env=env,
                                       stderr=subprocess.DEVNULL, timeout=5)
