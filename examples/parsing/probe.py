"""Process measurement and output parsers for the NP0 parser profile."""
import hashlib
import json
import os
import re
import signal
import statistics
import subprocess
import sys
import threading
import time

PROFILE_MARKER = "BIBLIOMATICS_NP0_PROFILE "
# Asciidoctor 2.0.23 Timings#print_report, written to standard error by the
# CLI's --timings option. It combines read and parse, and omits write time.
TIMINGS = {
    "read_parse": re.compile(r"^\s*Time to read and parse source: ([0-9.]+)$", re.M),
    "convert": re.compile(r"^\s*Time to convert document: ([0-9.]+)$", re.M),
    "total": re.compile(r"^\s*Total time \(read, parse and convert\): ([0-9.]+)$", re.M),
}
# Ordered marks written by hooks.rb, and the phase each consecutive pair bounds.
PHASES = (
    ("library", "hook", "loaded"),
    ("setup", "loaded", "load_file_start"),
    ("load", "load_file_start", "load_file_end"),
    ("walk", "load_file_end", "convert_start"),
    ("convert", "convert_start", "convert_end"),
    ("resolve", "convert_end", "generate_start"),
    ("serialize", "generate_start", "generate_end"),
    ("write", "generate_end", "exit"),
)
# Same flags, in order, as internal/asciidoc/audit.go auditCommand before its
# mounts. test_parsing checks this against the Go source to catch drift.
CONTAINER_FLAGS = ("--pull=never", "--network=none", "--read-only", "--memory=1g",
                   "--memory-swap=1g", "--cpus=2", "--pids-limit=128", "--tmpfs",
                   "/tmp:rw,nosuid,nodev,size=128m", "--cap-drop=ALL",
                   "--security-opt=no-new-privileges")


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


def container_run(docker, image, uid, gid, mounts=(), entrypoint="ruby", args=(), name=None, detach=False):
    """docker run argv with the production parser boundary.

    mounts are (source, target, readonly) triples. Detached containers are
    used only for the warm-container baseline and are removed explicitly.
    """
    argv = [docker, "run", "-d" if detach else "--rm"]
    if name:
        argv += ["--name", name]
    argv += [*CONTAINER_FLAGS, "--user", f"{uid}:{gid}", "--env", "HOME=/tmp"]
    for source, target, readonly in mounts:
        if "," in str(source) or "," in str(target):
            raise ValueError("mount paths must not contain commas")
        argv += ["--mount", f"type=bind,source={source},target={target}" + (",readonly" if readonly else "")]
    return argv + ["--entrypoint", entrypoint, image, *map(str, args)]


def run(argv, cwd=None, env=None, stdout=None, stderr=None, timeout=1800, on_timeout=None):
    """Run one trusted command and account it with wait4.

    CPU and peak RSS come from the kernel's rusage for the child and any
    descendants it reaped. Processes started by a daemon (for example a
    container's processes under containerd) are not included.
    """
    out = open(stdout, "wb") if stdout else subprocess.DEVNULL
    err = open(stderr, "wb") if stderr else subprocess.DEVNULL
    timed_out = threading.Event()
    try:
        start = time.monotonic()
        p = subprocess.Popen([str(a) for a in argv], cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                             stdout=out, stderr=err, start_new_session=True)

        def expire():
            timed_out.set()
            try:
                os.killpg(p.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            if on_timeout:
                on_timeout()
        timer = threading.Timer(timeout, expire)
        timer.start()
        try:
            _, status, usage = os.wait4(p.pid, 0)
        finally:
            timer.cancel()
        elapsed = time.monotonic() - start
        p.returncode = os.waitstatus_to_exitcode(status)
    finally:
        for f in (out, err):
            if f is not subprocess.DEVNULL:
                f.close()
    rss = usage.ru_maxrss // 1024 if sys.platform == "darwin" else usage.ru_maxrss
    return {"seconds": elapsed, "cpu_user": usage.ru_utime, "cpu_system": usage.ru_stime,
            "max_rss_kib": rss, "returncode": p.returncode, "timed_out": timed_out.is_set()}


def parse_timings(text):
    """Return the CLI --timings values in seconds, or None if absent."""
    found = {k: rx.findall(text) for k, rx in TIMINGS.items()}
    if not all(len(v) == 1 for v in found.values()):
        return None
    return {k: float(v[0]) for k, v in found.items()}


def parse_profile(text):
    """Return the last hooks.rb profile record in text, or None."""
    records = [line[len(PROFILE_MARKER):] for line in text.splitlines() if line.startswith(PROFILE_MARKER)]
    return json.loads(records[-1]) if records else None


def phases(profile):
    """Durations between consecutive extractor marks, in seconds.

    A phase is None when either mark is missing. When the library was
    preloaded (fork baseline) there is no 'loaded' mark and setup starts at
    the hook reset.
    """
    marks = dict(profile.get("marks") or {})
    if "loaded" not in marks and "hook" in marks:
        marks = dict(marks, loaded=marks["hook"])
    out = {}
    for name, a, b in PHASES:
        out[name] = marks[b] - marks[a] if a in marks and b in marks else None
    out["find_by"] = (marks["find_by_end"] - marks["find_by_start"]
                      if "find_by_start" in marks and "find_by_end" in marks else None)
    out["window"] = marks["exit"] - marks["hook"] if "exit" in marks and "hook" in marks else None
    return out


def describe(values):
    """Median, range and count of numeric samples, ignoring None."""
    values = [v for v in values if v is not None]
    if not values:
        return None
    return {"n": len(values), "median": statistics.median(values), "min": min(values), "max": max(values)}
