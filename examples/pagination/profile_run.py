"""Measure a trusted child and its descendants on Linux or macOS."""
import os
import signal
import subprocess
import time

MARKERS = (("Launching PDF build environment", "browser"),
           ("Building pages", "layout"), ("Building PDF", "export"),
           ("Processing PDF", "finalize"), ("Finished building", "shutdown"))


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


def measure(path, report, stage, argv, env=None):
    start = time.monotonic()
    record = {"stage": stage, "samples": 0, "peak_tree_rss_kib": 0,
              "peak_work_bytes": 0, "progress_seconds": {}}
    report["stages"].append(record)
    log = path / (stage + ".log")
    with log.open("wb") as out:
        p = subprocess.Popen(argv, cwd=path, stdout=out, stderr=subprocess.STDOUT,
                             env=env, start_new_session=True)
        try:
            while True:
                pid, status, ru = os.wait4(p.pid, os.WNOHANG)
                if pid:
                    p.returncode = os.waitstatus_to_exitcode(status)
                elapsed = time.monotonic() - start
                if stage == "render":
                    content = log.read_text(errors="replace")
                    for marker, key in MARKERS:
                        if marker in content:
                            record["progress_seconds"].setdefault(key, elapsed)
                if pid:
                    break
                table = subprocess.check_output(["ps", "-axo", "pid=,ppid=,rss="], text=True)
                record["samples"] += 1
                record["peak_tree_rss_kib"] = max(record["peak_tree_rss_kib"], rss(p.pid, table))
                try:
                    record["peak_work_bytes"] = max(record["peak_work_bytes"], usage(path))
                except FileNotFoundError:
                    pass  # Renderer scratch files can disappear between directory reads.
                time.sleep(0.2)
        finally:
            if p.returncode is None:
                try:
                    os.killpg(p.pid, signal.SIGTERM)
                except ProcessLookupError:
                    pass
                p.wait()
    record.update(seconds=elapsed, cpu_user=ru.ru_utime, cpu_system=ru.ru_stime,
                  cpu_percent=100*(ru.ru_utime + ru.ru_stime)/elapsed,
                  returncode=p.returncode, final_work_bytes=usage(path))
    print(stage, round(elapsed, 2), "seconds", flush=True)
    if p.returncode:
        raise RuntimeError(f"{stage} failed, see {log.name}")
    if stage == "render":
        marks = record["progress_seconds"]
        if set(marks) != {key for _, key in MARKERS}:
            raise RuntimeError("missing pinned renderer progress markers")
        keys = ["startup", *[key for _, key in MARKERS]]
        times = [0, *[marks[key] for key in keys[1:]], elapsed]
        if times != sorted(times) or "ERROR " in content:
            raise RuntimeError("renderer diagnostics or reordered markers")
        record["phase_seconds"] = {k: times[i+1] - times[i] for i, k in enumerate(keys)}
