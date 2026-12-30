#!/usr/bin/env python3
"""Exercise a built binary on Linux using a PTY and a synthetic management CLI."""
import errno
import fcntl
import json
import os
from pathlib import Path
import pty
import select
import struct
import subprocess
import sys
import termios
import time

binary = str(Path(sys.argv[1]).resolve())
fixture = str(Path(__file__).with_name("fixture-smi.sh").resolve())


def run(*args, expected=0):
    p = subprocess.run([binary, *args], capture_output=True, text=True, timeout=12)
    assert p.returncode == expected, (args, p.returncode, p.stderr)
    return p.stdout


def check_cli():
    assert "hcutop" in run("--version")
    assert "github.com/gdamore/tcell" in run("--licenses")
    assert "8 devices" in run("--demo", "-1")
    records = run("--demo", "--json", "--count", "2", "-i", "1").splitlines()
    assert len(records) == 2
    for raw in records:
        obj = json.loads(raw)
        assert obj["schema"] == "hcutop/v1" and obj["source"] == "demo"
        assert len(obj["devices"]) == 8
    assert "hcutop_power_watts" in run("--demo", "--prometheus")
    args = ["--backend", "hy-smi", "--smi-path", fixture]
    obj = json.loads(run(*args, "--json"))
    assert obj["source"] == "hy-smi" and obj["process_source"] == "hy-smi"
    assert obj["devices"][0]["util_pct"] == 74.5
    assert obj["devices"][1]["util_pct"] == 0
    assert obj["devices"][1]["temp_c"] is None
    p, = obj["processes"]
    assert p["devices"] == [0, 2] and p["vram_mib"] == 2048
    assert "command" not in p
    assert "Visible devices: 2   Visible processes: 1" in run(*args, "--doctor")
    assert "Visible processes: --" in run(*args, "--doctor", "--no-processes")
    assert not json.loads(run(*args, "--no-processes", "--json"))["processes"]
    run("--demo", "--interval", "0.1s", expected=2)
    run("--demo", "--readonly=false", expected=2)


def check_terminal():
    pid, fd = pty.fork()
    if pid == 0:
        fcntl.ioctl(1, termios.TIOCSWINSZ, struct.pack("HHHH", 34, 124, 0, 0))
        os.environ.update(TERM="xterm-256color", LANG="C.UTF-8", NO_COLOR="1")
        os.execl(binary, binary, "--demo", "--ascii", "--lang", "en")

    def expect(marker, key=b""):
        if key:
            os.write(fd, key)
        raw = b""
        deadline = time.monotonic() + 6
        while marker not in raw:
            timeout = deadline - time.monotonic()
            if timeout <= 0 or not select.select([fd], [], [], timeout)[0]:
                raise AssertionError((marker, raw[-240:]))
            try:
                chunk = os.read(fd, 65536)
            except OSError as error:
                if error.errno == errno.EIO:
                    chunk = b""
                else:
                    raise
            if not chunk:
                raise AssertionError(("terminal closed", marker, raw[-240:]))
            raw += chunk

    try:
        expect(b"train.py")
        expect(b"torchrun", b"t")
        expect(b"Compute", b"2")
        expect(b"Hotspot", b"\r")
        expect(b"KEYBOARD", b"?")
        expect(b"PAUSED", b"?p")
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 80, 0, 0))
        expect(b"DEVICES", b"1")
        expect(b"\x1b[?1049l", b"q")
    finally:
        os.close(fd)
        _, status = os.waitpid(pid, 0)
    assert os.waitstatus_to_exitcode(status) == 0


if __name__ == "__main__":
    check_cli()
    check_terminal()
    print("Passed CLI, synthetic hy-smi and PTY smoke checks.")
