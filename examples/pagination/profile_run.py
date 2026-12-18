"""Measure a trusted child and its descendants on Linux or macOS."""
import os
from pathlib import Path
import signal
import subprocess
import threading
import time

MARKERS = (("Launching PDF build environment", "browser"),
           ("Building pages", "layout"), ("Building PDF", "export"),
           ("Processing PDF", "finalize"), ("Finished building", "shutdown"))
# Printed by newer CLIs before configuration and server setup; optional.
EXTRA = (("Start building", "cli"),)
PROC = Path("/proc")
# Process group leaders of commands currently measured, for interrupt cleanup.
RUNNING = set()


def rss(root, table):
    children = {}
    sizes = {}
    for line in table.splitlines():
        pid, parent, size = map(int, line.split())
        sizes[pid] = size
        children.setdefault(parent, []).append(pid)
    todo = [root]
    total = 0
    while todo:
        pid = todo.pop()
        total += sizes.get(pid, 0)
        todo.extend(children.get(pid, []))
    return total


def usage(directory):
    return sum(f.stat().st_size for f in directory.rglob("*") if f.is_file())


def stat_fields(text):
    """Return (ppid, session, utime+stime ticks) from one /proc/PID/stat line."""
    # The command name is parenthesized and may contain spaces or parentheses.
    rest = text[text.rindex(")") + 2:].split()
    return int(rest[1]), int(rest[3]), int(rest[11]) + int(rest[12])


def session_cpu(session, seen):
    """Record the latest CPU ticks of live processes in a session or tree.

    Values are cumulative per process, so the maximum seen for each PID is a
    lower bound on its consumption: work after the final sample of a process
    that exits between samples is missed.
    """
    parents, live = {}, {}
    for entry in PROC.iterdir():
        if not entry.name.isdigit():
            continue
        try:
            ppid, sid, ticks = stat_fields((entry / "stat").read_text())
        except (OSError, ValueError, IndexError):
            continue  # The process exited while it was being read.
        pid = int(entry.name)
        parents.setdefault(ppid, []).append(pid)
        live[pid] = (sid, ticks)
    members = {pid for pid, (sid, _) in live.items() if sid == session}
    todo = list(members) + [session]
    while todo:
        for child in parents.get(todo.pop(), []):
            if child not in members:
                members.add(child)
                todo.append(child)
    for pid in members & live.keys():
        seen[pid] = max(seen.get(pid, 0), live[pid][1])
    return len(members & live.keys())


class Progress:
    """Copy a child's output to its log and time each marker on arrival."""

    def __init__(self, stream, log, start, watch, on_marker=None):
        self.marks, self.extra, self.text, self.on_marker = {}, {}, "", on_marker
        self.thread = threading.Thread(target=self.read, args=(stream, log, start, watch), daemon=True)
        self.thread.start()

    def read(self, stream, log, start, watch):
        with log.open("wb") as out:
            for chunk in iter(lambda: os.read(stream, 65536), b""):
                arrived = time.monotonic() - start
                out.write(chunk)
                out.flush()
                self.text += chunk.decode(errors="replace")
                if watch:
                    for marker, key in EXTRA:
                        if key not in self.extra and marker in self.text:
                            self.extra[key] = arrived
                    for marker, key in MARKERS:
                        if key not in self.marks and marker in self.text:
                            self.marks[key] = arrived
                            if self.on_marker:
                                self.on_marker(key)
        os.close(stream)


def measure(path, report, stage, argv, env=None, on_marker=None, progress=False, timeout=None):
    """Run and measure one command; ``progress`` times renderer markers when present.

    A stage named ``render*`` requires every marker. With ``progress`` the
    markers are optional (a cache hit prints none); phases are recorded only
    when all of them arrived in order. After ``timeout`` seconds the command's
    process group receives SIGTERM and the stage fails.
    """
    start = time.monotonic()
    linux = PROC.is_dir()
    record = {"stage": stage, "samples": 0, "peak_tree_rss_kib": 0, "peak_work_bytes": 0,
              "progress_seconds": {}, "cpu_accounting": "proc-session-sampled" if linux else "unavailable",
              "tree_cpu_seconds": None, "peak_tree_processes": 0}
    report["stages"].append(record)
    read, write = os.pipe()
    p = subprocess.Popen(argv, cwd=path, stdout=write, stderr=write, env=env, start_new_session=True)
    RUNNING.add(p.pid)
    timed_out = False
    os.close(write)
    render = stage.startswith("render")
    optional = progress and not render
    progress = Progress(read, path / (stage + ".log"), start, render or optional, on_marker)
    ticks, done, exited = {}, threading.Event(), {}

    def wait():
        # Block in wait4 so the exit time is exact rather than a sampling tick.
        _, status, usage_ = os.wait4(p.pid, 0)
        exited.update(at=time.monotonic() - start, status=status, usage=usage_)
        done.set()
    threading.Thread(target=wait, daemon=True).start()
    try:
        while not done.is_set():
            table = subprocess.check_output(["ps", "-axo", "pid=,ppid=,rss="], text=True)
            record["samples"] += 1
            record["peak_tree_rss_kib"] = max(record["peak_tree_rss_kib"], rss(p.pid, table))
            if linux:
                record["peak_tree_processes"] = max(record["peak_tree_processes"], session_cpu(p.pid, ticks))
            try:
                record["peak_work_bytes"] = max(record["peak_work_bytes"], usage(path))
            except FileNotFoundError:
                pass  # Renderer scratch files can disappear between directory reads.
            if timeout and not timed_out and time.monotonic() - start > timeout:
                timed_out = True
                try:
                    os.killpg(p.pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
            done.wait(0.2)
        p.returncode = os.waitstatus_to_exitcode(exited["status"])
        elapsed, ru = exited["at"], exited["usage"]
    finally:
        if p.returncode is None:
            try:
                os.killpg(p.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            done.wait(30)  # The waiter thread owns reaping; never wait twice.
        # Inherited pipes can outlive the direct child; stop waiting after a bound.
        progress.thread.join(timeout=30)
        RUNNING.discard(p.pid)
    content = progress.text
    record.update(seconds=elapsed, cpu_user=ru.ru_utime, cpu_system=ru.ru_stime,
                  cpu_percent=100*(ru.ru_utime + ru.ru_stime)/elapsed,
                  returncode=p.returncode, final_work_bytes=usage(path),
                  progress_seconds=dict(progress.marks), output_closed=not progress.thread.is_alive())
    if linux:
        # The direct child's own wait4 total covers work missed between samples.
        tree = sum(ticks.values()) / os.sysconf("SC_CLK_TCK")
        record["tree_cpu_seconds"] = max(tree, ru.ru_utime + ru.ru_stime)
        record["tree_cpu_percent"] = 100*record["tree_cpu_seconds"]/elapsed
    print(stage, round(elapsed, 2), "seconds", flush=True)
    if timed_out:
        record["timed_out"] = True
        raise RuntimeError(f"{stage} timed out after {timeout} seconds, see {stage}.log")
    if p.returncode:
        raise RuntimeError(f"{stage} failed, see {stage}.log")
    marks = record["progress_seconds"]
    if optional and set(marks) == {key for _, key in MARKERS}:
        keys = ["startup", *[key for _, key in MARKERS]]
        times = [0, *[marks[key] for key in keys[1:]], elapsed]
        if times == sorted(times):
            record["phase_seconds"] = {k: times[i+1] - times[i] for i, k in enumerate(keys)}
            if "cli" in progress.extra:
                # Split startup: process launch to the CLI's first line, then setup.
                record["phase_seconds"]["startup_cli"] = progress.extra["cli"]
                record["phase_seconds"]["startup_setup"] = marks["browser"] - progress.extra["cli"]
    if render:
        if set(marks) != {key for _, key in MARKERS}:
            raise RuntimeError("missing pinned renderer progress markers")
        keys = ["startup", *[key for _, key in MARKERS]]
        times = [0, *[marks[key] for key in keys[1:]], elapsed]
        if times != sorted(times) or "ERROR " in content:
            raise RuntimeError("renderer diagnostics or reordered markers")
        record["phase_seconds"] = {k: times[i+1] - times[i] for i, k in enumerate(keys)}
