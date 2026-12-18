"""Own every process a benchmark starts, including detached browsers (PL3).

The renderer's browser launcher detaches the browser into its own session,
so killing a render command's process group does not reach the browser.
On Linux the benchmark becomes a child subreaper: any descendant orphaned by
an interrupted, failed or timed-out render is reparented to the benchmark
rather than to init, so the benchmark can find and stop it by ancestry. No
process is found or killed by name. macOS has no subreaper; there the
cleanup covers live descendants only.
"""
import ctypes
import os
from pathlib import Path
import signal
import time

PROC = Path("/proc")
PR_SET_CHILD_SUBREAPER = 36


def subreaper():
    """Become a child subreaper (Linux); return whether it took effect."""
    if not PROC.is_dir():
        return False
    libc = ctypes.CDLL(None, use_errno=True)
    return libc.prctl(PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) == 0


def table():
    """{pid: (ppid, state, command)} for every visible process (Linux /proc)."""
    out = {}
    if not PROC.is_dir():
        return out
    for entry in PROC.iterdir():
        if not entry.name.isdigit():
            continue
        try:
            text = (entry / "stat").read_text()
            command = (entry / "cmdline").read_bytes().replace(b"\0", b" ").decode(errors="replace").strip()
        except OSError:
            continue
        fields = text[text.rindex(")") + 2:].split()
        out[int(entry.name)] = (int(fields[1]), fields[0], command)
    return out


def descendants(root=None, processes=None):
    """Live (non-zombie) descendants of ``root`` as {pid: command}."""
    root = root or os.getpid()
    processes = table() if processes is None else processes
    children = {}
    for pid, (ppid, _, _) in processes.items():
        children.setdefault(ppid, []).append(pid)
    out, todo = {}, [root]
    while todo:
        for child in children.get(todo.pop(), []):
            todo.append(child)
            if processes[child][1] != "Z":
                out[child] = processes[child][2]
    return out


def stop(first=(), grace=10.0, rounds=5):
    """Terminate ``first`` (process group leaders), then every descendant.

    ``first`` lets a render-cache command cancel its own renderer and clean
    its staging directory before the rest is stopped. Orphans that appear
    while stopping are reparented here and stopped in the next round.
    Returns the descendants still alive afterwards (empty on success).
    Exited processes are left to their own waiters; zombies are not counted.
    """
    for pid in first:
        try:
            os.killpg(pid, signal.SIGTERM)
        except (ProcessLookupError, PermissionError):
            pass
    deadline = time.monotonic() + grace
    while first and time.monotonic() < deadline and set(first) & set(descendants()):
        time.sleep(0.2)
    for _ in range(rounds):
        alive = descendants()
        if not alive:
            return {}
        for sig in (signal.SIGTERM, signal.SIGKILL):
            for pid in alive:
                try:
                    os.kill(pid, sig)
                except ProcessLookupError:
                    pass
            end = time.monotonic() + (grace if sig == signal.SIGTERM else 2)
            while time.monotonic() < end and set(alive) & set(descendants()):
                time.sleep(0.2)
    return descendants()
