"""Consistency checks, derived breakdowns and the Markdown summary for NP0.

Every number here is computed from recorded samples in report.json. Failed
stages are excluded from statistics and listed instead.
"""
from collections import Counter
import json

import corpus
from probe import describe

# Commands whose parser work runs in a container owned by the Docker daemon:
# wait4 CPU and RSS describe only the client process tree.
CLIENT_ONLY = ("warm-container-start", "floor-container", "floor-container-asciidoctor", "floor-exec",
               "extract-container", "extract-exec", "parse", "dependencies", "check", "check-fill",
               "check-reuse", "dependencies-reuse")
PHASE_NAMES = ("library", "setup", "load", "walk", "convert", "resolve", "serialize", "write")
# Outputs that must be byte-identical across repeated runs of one fixture.
DETERMINISTIC = {
    "convert-html": ("book.html",),
    "convert-print-index": ("book-index.html", "targets.json"),
    "extract-host-plain": ("extract-host-plain.out",),
    "extract-host": ("extract-host.out",),
    "extract-container": ("extract-container.out",),
    "extract-exec": ("extract-exec.out",),
    "parse": ("parse.json",),
}


def _stages(report, name=None, fixture=None, ordinal=None, ok=True):
    return [s for s in report["stages"]
            if (name is None or s["stage"] == name) and (fixture is None or s["fixture"] == fixture)
            and (ordinal is None or s["ordinal"] == ordinal) and (not ok or s["ok"])]


def _digest(report, name, fixture, output, ordinal=0):
    found = _stages(report, name, fixture, ordinal)
    if not found:
        return None
    entry = found[0]["outputs"].get(output)
    return entry["sha256"] if entry else None


def normalize_snapshot(snapshot, attributes=None):
    """Remove the documented source-location differences between variants.

    Splitting a manuscript into includes changes where blocks come from but
    not what they are. Dropped: node path and line, inline source_path and
    source_line, the include list and include events. Raw source captured
    by the extractor (prose_source, title_source) keeps attribute references,
    so the tagged variant's header attributes are substituted back.
    """
    attributes = corpus.ATTRIBUTES if attributes is None else attributes
    out = {k: v for k, v in snapshot.items() if k not in ("includes", "include_events")}
    nodes = []
    for node in snapshot.get("nodes", []):
        node = {k: v for k, v in node.items() if k not in ("path", "line")}
        attrs = {}
        for key, value in (node.get("attributes") or {}).items():
            if isinstance(value, str):
                for name, replacement in attributes.items():
                    value = value.replace("{" + name + "}", replacement)
            attrs[key] = value
        node["attributes"] = attrs
        nodes.append(node)
    out["nodes"] = nodes
    out["inline"] = [{k: v for k, v in e.items() if k not in ("source_path", "source_line")}
                     for e in snapshot.get("inline", [])]
    return out


def _first_difference(a, b, path="$"):
    if type(a) is not type(b):
        return path
    if isinstance(a, dict):
        for key in sorted(set(a) | set(b)):
            if key not in a or key not in b:
                return f"{path}.{key}"
            found = _first_difference(a[key], b[key], f"{path}.{key}")
            if found:
                return found
        return None
    if isinstance(a, list):
        for i, (x, y) in enumerate(zip(a, b)):
            found = _first_difference(x, y, f"{path}[{i}]")
            if found:
                return found
        return None if len(a) == len(b) else f"{path}.length"
    return None if a == b else path


def load_json(path):
    """Parsed JSON file, or None when it is missing, empty or invalid."""
    try:
        return json.loads(path.read_text())
    except (OSError, ValueError):
        return None


def _load(out, ordinal, fixture, name):
    return load_json(out / "runs" / f"run{ordinal}" / fixture / name)


def checks(report, out):
    """Required consistency checks plus informational comparisons."""
    fixtures = [f["name"] for f in report["fixtures"]]
    ordinals = sorted({s["ordinal"] for s in report["stages"] if isinstance(s["ordinal"], int)})
    result = {}

    # The timers must not change the extractor's output.
    pairs = {fx: (_digest(report, "extract-host-plain", fx, "extract-host-plain.out"),
                  _digest(report, "extract-host", fx, "extract-host.out")) for fx in fixtures}
    result["hook_transparency"] = {"passed": all(a and a == b for a, b in pairs.values()),
                                   "required": True, "fixtures": {k: a == b and a is not None for k, (a, b) in pairs.items()}}

    # A fresh container, a warm container and a forked child use one image.
    same = {}
    for fx in fixtures:
        digests = {"extract-container": _digest(report, "extract-container", fx, "extract-container.out"),
                   "extract-exec": _digest(report, "extract-exec", fx, "extract-exec.out")}
        for stage in _stages(report, "reuse-fork-container"):
            for item in stage.get("result", {}).get("results", []):
                if item.get("fixture") == fx:
                    digests[f"fork-{item['iteration']}"] = item.get("sha256")
        same[fx] = len(set(digests.values())) == 1 and None not in digests.values()
    result["container_consistency"] = {"passed": all(same.values()), "required": True, "fixtures": same}

    # Host Ruby differs from the image's Ruby; differences are reported, not failed.
    result["host_vs_container"] = {"passed": True, "required": False, "fixtures": {
        fx: _digest(report, "extract-host-plain", fx, "extract-host-plain.out")
        == _digest(report, "extract-container", fx, "extract-container.out") for fx in fixtures}}

    repeat = {}
    for fx in fixtures:
        for stage, outputs in DETERMINISTIC.items():
            for output in outputs:
                digests = [_digest(report, stage, fx, output, o) for o in ordinals]
                repeat[f"{fx}/{output}"] = None not in digests and len(set(digests)) == 1
    result["repeatability"] = {"passed": all(repeat.values()), "required": True, "outputs": repeat}

    fork_host = {}
    for name in ("reuse-api-host", "reuse-fork-host", "reuse-fork-container"):
        for stage in _stages(report, name):
            for item in stage.get("result", {}).get("results", []):
                fork_host.setdefault(f"{name}/{item['fixture']}", set()).add(item.get("sha256"))
    reuse_ok = {k: len(v) == 1 and None not in v for k, v in fork_host.items()}
    expected = {f"{n}/{fx}" for n in report.get("reuse", []) for fx in fixtures}
    result["reuse_repeatability"] = {"passed": all(reuse_ok.values()) and expected <= set(reuse_ok),
                                     "required": True, "outputs": reuse_ok}

    api_vs_cli = {}
    for stage in _stages(report, "reuse-api-host"):
        for item in stage.get("result", {}).get("results", []):
            api_vs_cli[item["fixture"]] = item.get("sha256") == _digest(report, "convert-html", item["fixture"], "book.html")
    result["api_vs_cli_html"] = {"passed": True, "required": False, "fixtures": api_vs_cli}

    equivalence = {}
    by_scale = {}
    for fx in report["fixtures"]:
        by_scale.setdefault(fx["scale"], {})[fx["variant"]] = fx["name"]
    for scale, variants in sorted(by_scale.items()):
        base = variants.get("monolithic")
        for variant, name in sorted(variants.items()):
            if variant == "monolithic" or base is None:
                continue
            entry = {}
            for stage, output in (("convert-html", "book.html"), ("convert-print-index", "book-index.html"),
                                  ("convert-print-index", "targets.json")):
                a, b = _digest(report, stage, base, output), _digest(report, stage, name, output)
                entry[output] = a is not None and a == b
            a = _load(out, 0, base, "extract-host-plain.out")
            b = _load(out, 0, name, "extract-host-plain.out")
            diff = "missing snapshot" if a is None or b is None else _first_difference(
                normalize_snapshot(a), normalize_snapshot(b))
            entry["snapshot"] = diff is None
            if diff:
                entry["snapshot_first_difference"] = diff
            equivalence[name] = entry
    result["variant_equivalence"] = {
        "passed": all(v for e in equivalence.values() for k, v in e.items() if k != "snapshot_first_difference"),
        "required": True, "fixtures": equivalence,
        "documented_differences": "snapshot node path/line, inline source_path/source_line, includes and "
                                  "include_events; raw prose_source/title_source compared after substituting "
                                  "the tagged variant's header attributes"}
    result["snapshot_reuse"] = snapshot_reuse(report, out, fixtures, ordinals)
    for check in result.values():
        if not check["required"]:
            check["passed"] = True
    return result


def snapshot_reuse(report, out, fixtures, ordinals):
    """Parse once, then reuse: same results as a fresh check, no second parse.

    For each fixture and repetition the fill run must parse and store every
    document, the reuse run must reuse every document, both reports must equal
    the fresh check report apart from the snapshot record, and dependencies
    with reuse must print exactly what the fresh run printed.
    """
    outcomes = {}
    for fx in fixtures:
        for o in ordinals:
            if not _stages(report, "check-fill", fx, o, ok=False):
                continue
            fresh = _load(out, o, fx, "check.json")
            fill = _load(out, o, fx, "check-fill.json")
            reuse = _load(out, o, fx, "check-reuse.json")
            ok = None not in (fresh, fill, reuse)
            if ok:
                ok = (all(u.get("source") == "parsed" and u.get("stored") for u in fill.get("snapshots", []))
                      and all(u.get("source") == "reused" for u in reuse.get("snapshots", []))
                      and bool(fill.get("snapshots")) and bool(reuse.get("snapshots"))
                      and "snapshots" not in fresh)
                plain = {k: v for k, v in fresh.items()}
                ok = ok and all({k: v for k, v in r.items() if k != "snapshots"} == plain for r in (fill, reuse))
            deps = _digest(report, "dependencies", fx, "dependencies.out", o)
            ok = ok and deps is not None and deps == _digest(report, "dependencies-reuse", fx, "dependencies-reuse.out", o)
            outcomes[f"{fx}/run{o}"] = bool(ok)
    return {"passed": all(outcomes.values()), "required": True, "runs": outcomes}


def block_counts(report, out):
    """Attach parser-derived node and event counts to each fixture."""
    for fx in report["fixtures"]:
        snapshot = _load(out, 0, fx["name"], "extract-host-plain.out")
        if snapshot is None:
            continue
        fx["parser_counts"] = {
            "nodes": len(snapshot.get("nodes", [])),
            "nodes_by_kind": dict(sorted(Counter(n["kind"] for n in snapshot.get("nodes", [])).items())),
            "anchors": len(snapshot.get("anchors", [])),
            "inline_events": len(snapshot.get("inline", [])),
            "include_events": len(snapshot.get("include_events", [])),
            "diagnostics": len(snapshot.get("diagnostics", [])),
        }


def _seconds(samples, key="seconds"):
    return [s.get(key) for s in samples]


def summarize(report):
    """Per fixture and stage: first-run sample and statistics over repeats."""
    stats = {}
    groups = {}
    for s in report["stages"]:
        if isinstance(s["ordinal"], int):
            groups.setdefault((s["fixture"] or "host", s["stage"]), []).append(s)
    # Report order: fixtures as generated, stages in pipeline order.
    for (fixture, stage), samples in groups.items():
        ok = [s for s in samples if s["ok"]]
        first = [s for s in ok if s["ordinal"] == 0]
        repeats = [s for s in ok if s["ordinal"] > 0]
        steady = repeats or first
        entry = {
            "start": first[0]["start"] if first else None,
            "first_seconds": first[0]["seconds"] if first else None,
            "repeat_seconds": describe(_seconds(repeats)),
            "cpu_seconds": describe(_seconds(steady, "cpu_seconds")),
            "max_rss_kib": max((s["max_rss_kib"] for s in ok), default=None),
            "failed": len(samples) - len(ok),
        }
        if any("timings" in s for s in steady):
            entry["timings"] = {k: describe([s["timings"][k] for s in steady if "timings" in s])
                                for k in ("read_parse", "convert", "total")}
        if any("phases" in s for s in steady):
            entry["phases"] = {k: describe([s["phases"].get(k) for s in steady if "phases" in s])
                               for k in (*PHASE_NAMES, "find_by", "window")}
            entry["boot_seconds"] = describe([s["profile"].get("boot_seconds") for s in steady if "profile" in s])
            entry["process_lifetime_overhead"] = describe([
                s["seconds"] - s["phases"]["window"] - (s["profile"].get("boot_seconds") or 0)
                for s in steady if "phases" in s and s["phases"].get("window") is not None])
            entry["in_process_cpu_seconds"] = describe([
                s["profile"].get("cpu_user", 0) + s["profile"].get("cpu_system", 0) for s in steady if "profile" in s])
            entry["in_process_peak_rss_kib"] = max((s["profile"].get("peak_rss_kib") or 0 for s in steady
                                                    if "profile" in s), default=None)
        stats.setdefault(fixture, {})[stage] = entry
    reuse = {}
    for s in report["stages"]:
        if s["ordinal"] is not None or "result" not in s:
            continue
        for item in s["result"]["results"]:
            reuse.setdefault(item["fixture"], {}).setdefault(s["stage"], []).append(item)
    reuse_stats = {}
    for fixture, by_stage in reuse.items():
        for stage, items in by_stage.items():
            ok = [i for i in items if i.get("ok")]
            later = [i for i in ok if i["iteration"] > 0]
            entry = {"first_seconds": next((i["seconds"] for i in ok if i["iteration"] == 0), None),
                     "later_seconds": describe([i["seconds"] for i in later]), "failed": len(items) - len(ok)}
            if any("read" in i for i in later):
                entry.update({k: describe([i.get(k) for i in later]) for k in ("read", "parse", "convert")})
            if any("phases" in i for i in later):
                entry["phases"] = {k: describe([i["phases"].get(k) for i in later if "phases" in i])
                                   for k in (*PHASE_NAMES, "find_by")}
            reuse_stats.setdefault(fixture, {})[stage] = entry
    return {"stages": stats, "reuse": reuse_stats}


def _median(entry):
    return entry["median"] if entry else None


def _f(value, digits=3):
    return "n/a" if value is None else f"{value:.{digits}f}"


def _steady(stats, fixture, stage):
    entry = stats.get(fixture, {}).get(stage)
    if not entry:
        return None
    return _median(entry["repeat_seconds"]) if entry["repeat_seconds"] else entry["first_seconds"]


def markdown(report):
    ident = report.get("identity", {})
    stats = report.get("summary", {}).get("stages", {})
    reuse = report.get("summary", {}).get("reuse", {})
    lines = ["# NP0 parser profile", "",
             f"Passed: **{report['passed']}**. Revision `{ident.get('revision')}`"
             f"{' (dirty)' if ident.get('dirty') else ''}.",
             f"Host: {ident.get('platform')}, {ident.get('cores')} CPUs, {ident.get('cpu_model')}, "
             f"runner image {ident.get('runner_image')} {ident.get('runner_image_version')}.",
             f"Host Ruby: {ident.get('host_ruby')}; {ident.get('host_asciidoctor')}.",
             f"Parser image `{ident.get('image_id')}`: {ident.get('image_ruby')}, "
             f"Asciidoctor {ident.get('image_asciidoctor')}. Docker {ident.get('docker_server')}, "
             f"cgroup v{ident.get('docker_cgroup')}.",
             f"Options: `{json.dumps(report.get('options'), sort_keys=True)}`.", "",
             "Seconds are wall-clock. CPU and RSS of Docker-based stages cover only the client; "
             "in-container Ruby CPU and peak RSS are in the extraction phase table. 'First' is ordinal 0 (cold when the page cache was dropped), "
             "'repeat' is the median of later ordinals on the same runner. Failed samples are excluded.", ""]
    if report.get("failed_stages"):
        lines += ["Failed stages: " + ", ".join(report["failed_stages"]), ""]
    lines += ["## Checks", "", "| Check | Required | Passed |", "| --- | --- | --- |"]
    for name, check in report.get("checks", {}).items():
        lines.append(f"| {name} | {check['required']} | {check['passed']} |")
    lines += ["", "## Fixtures", "",
              "| Fixture | Files | Bytes | Lines | Words | Includes | Nodes | Inline events | Include events |",
              "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for fx in report["fixtures"]:
        src, pc = fx["source"], fx.get("parser_counts", {})
        lines.append(f"| {fx['name']} | {src['files']} | {src['bytes']} | {src['lines']} | {src['words']} | "
                     f"{src['include_directives']} | {pc.get('nodes', 'n/a')} | {pc.get('inline_events', 'n/a')} | "
                     f"{pc.get('include_events', 'n/a')} |")
    lines += ["", "## Stage timings", "",
              "| Fixture | Stage | First | Repeat median | Repeat range | CPU median | Max RSS MiB | Failed |",
              "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for fixture, stages in stats.items():
        for stage, e in stages.items():
            r = e["repeat_seconds"]
            rng = f"{_f(r['min'])}-{_f(r['max'])}" if r else "n/a"
            rss = None if e["max_rss_kib"] is None else e["max_rss_kib"] / 1024
            cpu, rss = _f(_median(e["cpu_seconds"])), _f(rss, 1)
            if stage in CLIENT_ONLY:
                cpu = rss = "client only"
            lines.append(f"| {fixture} | {stage} | {_f(e['first_seconds'])} | {_f(_median(r))} | {rng} | "
                         f"{cpu} | {rss} | {e['failed']} |")
    lines += ["", "## Extraction phases (steady-state medians)", "",
              "Phases come from the harness timers inside the unmodified extractor. "
              "'Outside' is command elapsed minus Ruby boot and the timed window: container "
              "create/start/teardown, or exec setup, or nothing for host runs.", "",
              "| Fixture | Stage | Elapsed | Outside | Boot | " + " | ".join(PHASE_NAMES)
              + " | Ruby CPU | Ruby peak RSS MiB |",
              "| --- | --- | ---: | ---: | ---: | " + " | ".join("---:" for _ in PHASE_NAMES) + " | ---: | ---: |"]
    for fixture, stages in stats.items():
        for stage in ("extract-host", "extract-container", "extract-exec"):
            e = stages.get(stage)
            if not e or "phases" not in e:
                continue
            rss = e.get("in_process_peak_rss_kib")
            lines.append(f"| {fixture} | {stage} | {_f(_steady(stats, fixture, stage))} | "
                         f"{_f(_median(e['process_lifetime_overhead']))} | {_f(_median(e['boot_seconds']))} | "
                         + " | ".join(_f(_median(e["phases"][k])) for k in PHASE_NAMES)
                         + f" | {_f(_median(e['in_process_cpu_seconds']))} | {_f(rss / 1024 if rss else None, 1)} |")
    lines += ["", "## Production parse path", "",
              "Go side is `parse` minus `extract-container`, a difference of medians from separate "
              "runs, so it is approximate and can be negative within noise. `check-fill` parses "
              "and stores a snapshot; `check-reuse` and `dependencies-reuse` must reuse it.", "",
              "| Fixture | parse | extract-container | Go side | document | lint | references | dependencies | check "
              "| check-fill | check-reuse | dependencies-reuse |",
              "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for fixture in stats:
        if fixture == "host":
            continue
        parse, extract = _steady(stats, fixture, "parse"), _steady(stats, fixture, "extract-container")
        go = parse - extract if parse is not None and extract is not None else None
        rest = [_steady(stats, fixture, s) for s in ("document", "lint", "references", "dependencies", "check",
                                                    "check-fill", "check-reuse", "dependencies-reuse")]
        lines.append(f"| {fixture} | {_f(parse)} | {_f(extract)} | {_f(go)} | " + " | ".join(map(_f, rest)) + " |")
    lines += ["", "## Reuse baselines", "",
              "Fresh process per run against one long-lived process. 'Later' is the median over "
              "iterations after the first in that process.", "",
              "| Fixture | Fresh container | Warm container exec | Fork in container (first / later) | "
              "Host extract | Fork on host (later) | CLI convert-html | API convert (later) | API read / parse / convert |",
              "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |"]
    for fixture in stats:
        if fixture == "host":
            continue
        r = reuse.get(fixture, {})
        fc, fh, api = r.get("reuse-fork-container", {}), r.get("reuse-fork-host", {}), r.get("reuse-api-host", {})
        parts = "/".join(_f(_median(api.get(k))) for k in ("read", "parse", "convert")) if api else "n/a"
        lines.append(f"| {fixture} | {_f(_steady(stats, fixture, 'extract-container'))} | "
                     f"{_f(_steady(stats, fixture, 'extract-exec'))} | "
                     f"{_f(fc.get('first_seconds'))} / {_f(_median(fc.get('later_seconds')))} | "
                     f"{_f(_steady(stats, fixture, 'extract-host'))} | {_f(_median(fh.get('later_seconds')))} | "
                     f"{_f(_steady(stats, fixture, 'convert-html'))} | {_f(_median(api.get('later_seconds')))} | {parts} |")
    lines += ["", "## Floors", "", "| Stage | First | Repeat median |", "| --- | ---: | ---: |"]
    for stage, e in stats.get("host", {}).items():
        lines.append(f"| {stage} | {_f(e['first_seconds'])} | {_f(_median(e['repeat_seconds']))} |")
    return "\n".join(lines) + "\n"
