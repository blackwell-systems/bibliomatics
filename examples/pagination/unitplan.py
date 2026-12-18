"""Prepare, schedule and number independently rendered layout units (PL2).

Boundary contract (checked where the harness can check it, otherwise by the
equivalence gate):

* Every unit starts with a forced recto break, so every unit starts on an
  odd physical page and a unit's layout does not depend on where it starts.
  Body layout does not read the page number; only margin boxes and the
  page-reference consumers do. ``@page :first`` rules are unsupported
  because every unit has a first page.
* The only page-reference consumers are the first unit (contents) and the
  last unit (print index). They use exactly
  ``target-counter(attr(href url), page)``, which is replaced by the literal
  global page of each link target. No other ``target-counter``,
  ``target-counters`` or ``target-text`` may remain.
* A non-final unit ends with a sentinel element that forces a recto break.
  The renderer then inserts the same in-document ``:blank`` page (with its
  folio) that the monolithic control has whenever the unit ends on a recto,
  and the sentinel page itself is dropped at assembly.
* Each unit starts its page counter with ``@page :first { counter-reset:
  page N-1 }``. Core 2.45.1 documents this as equivalent to the
  ``startPage`` document option (core-viewer.ts lines 150-158), which the
  CLI cannot pass: publication manifests set ``startPage: null``
  (epub.ts lines 1387-1392). The harness checks every printed folio.
* An anchor that only other units link to gets a hidden empty link in its
  own unit, so that the renderer emits a named destination for it there.
  This is unverified: renderers emit destinations only for link targets,
  and the CLI relies on hidden contents links for the outline (CLI
  ``pdf.ts`` lines 350-352, Core ``toc.ts`` lines 315-318). A missing
  destination fails the run.
"""
from concurrent.futures import FIRST_COMPLETED, ThreadPoolExecutor, wait
import html as markup
import itertools
import json
import re
import subprocess
import threading
import time

import assemble
import designs
import incremental
import logical
import partition
from profile_run import measure as measured

STYLE = ("<style>.tbk-unit-target { visibility: hidden; }\n"
         ".tbk-unit-end { break-before: right; height: 1px; }</style>")
SENTINEL = '<div class="tbk-unit-end"></div>\n'
CLOSE = "</div>\n</body>\n</html>\n"
PAGE_REF = "target-counter(attr(href url), page)"
LITERAL = "attr(data-tbk-page)"
REFERENCE = re.compile(r"target-(?:counters?|text)\s*\(")
LINK = re.compile(r'<a\b([^>]*?)\shref="([^"#]*)#([^"]+)"')
CROSS = re.compile(r'href="([^"#]+)#([^"]+)"')
VOID = {"img", "br", "hr", "input", "col", "wbr", "meta", "link", "source"}
POLICIES = ("two-pass", "pipelined")


def head(text, style):
    if "</head>" not in text:
        raise ValueError("unit without a head")
    return text.replace("</head>", style + "\n</head>", 1)


def incoming(items):
    """{item: anchors in it that links in other items target}."""
    out = {name: set() for name in items}
    for name, text in items.items():
        for target, anchor in CROSS.findall(text):
            if target in out and target != name:
                out[target].add(anchor)
    return out


def expose(text, anchors):
    """Insert a hidden empty same-document link to each anchor.

    The link goes at the start of the anchored element's content, or after
    the element when it is itself a link (links cannot nest). It has no text, so it
    adds no glyphs, and it is hidden, so it paints no link annotation.
    """
    for anchor in sorted(anchors):
        found = re.search(rf'<([a-zA-Z][a-zA-Z0-9]*)\b[^>]*\sid="{re.escape(anchor)}"[^>]*>', text)
        if not found:
            raise ValueError(f"anchor {anchor} not found")
        tag = found.group(1).lower()
        if tag in VOID or found.group(0).endswith("/>"):
            raise ValueError(f"cannot expose void element {tag} {anchor}")
        link = (f'<a class="tbk-unit-target" href="#{markup.escape(anchor, quote=True)}" '
                'aria-hidden="true" tabindex="-1"></a>')
        # After any whitespace, so a collapsed line-start space stays at the line start.
        at = found.end() + len(text[found.end():]) - len(text[found.end():].lstrip())
        if tag == "a":
            end = text.find("</a>", at)
            if end < 0:
                raise ValueError(f"unterminated link {anchor}")
            at = end + len("</a>")
        text = text[:at] + link + text[at:]
    return text


def sentinel(text):
    if not text.endswith(CLOSE):
        raise ValueError("unexpected end of unit")
    return text[:-len(CLOSE)] + SENTINEL + CLOSE


def prepare(items, targets):
    """Base text of every unit: unit styles, exposed targets, end sentinels."""
    names = list(items)
    out = {}
    for name in names:
        text = expose(head(items[name], STYLE), targets.get(name, ()))
        out[name] = text if name == names[-1] else sentinel(text)
    return out


def start(text, page):
    """Start the page counter at ``page`` on the unit's first page.

    In Core 2.45.1 a page-context reset defines the counter (counters.ts
    lines 1228-1232) and the implicit page increment still applies because
    the reset is not a document reset (lines 1150-1164). Later pages start
    from the previous page's value (lines 1171-1181) unless a page sets
    ``counter-reset: none``, which restores the pre-override base.
    """
    if page < 1 or page % 2 == 0:
        raise ValueError("units start on odd pages")
    if page == 1:
        return text
    return head(text, f"<style>@page :first {{ counter-reset: page {page - 1}; }}</style>")


def number(text, pages):
    """Give every fragment link the global page of its target."""
    def literal(match):
        anchor = match.group(3)
        if anchor not in pages:
            raise ValueError(f"no page for link target {anchor}")
        return f'<a{match.group(1)} data-tbk-page="{pages[anchor]}" href="{match.group(2)}#{anchor}"'
    return LINK.sub(literal, text)


def literal_css(css):
    """Replace target page references with the literal page attribute."""
    out = css.replace(PAGE_REF, LITERAL)
    if REFERENCE.search(out):
        raise ValueError("unsupported page-dependent generated content")
    return out


def consumers(items):
    """Units that print page numbers of link targets; only the first and last."""
    found = [i for i, text in enumerate(items.values())
             if 'id="toc"' in text or 'class="tbk-index-page"' in text]
    if not set(found) <= {0, len(items) - 1}:
        raise ValueError("page references outside the first and last unit")
    return found


def starts(lengths):
    """Odd start page of each unit from its kept length (sentinel dropped)."""
    out, page = [], 1
    for n in lengths:
        if n < 1 or page % 2 == 0:
            raise ValueError(f"unit would start on page {page}")
        out.append(page)
        page += n
    return out


def global_pages(results, lengths):
    """{anchor: physical page} from each unit's local anchor pages."""
    first = starts(lengths)
    pages = {}
    for i, result in results.items():
        for anchor, page in result["anchors"].items():
            if anchor in pages:
                raise ValueError(f"anchor {anchor} in two units")
            pages[anchor] = first[i] + page - 1
    return pages


def schedule(count, workers, measure, final, policy="pipelined", seed=None):
    """Run unit renders under a dependency-driven schedule.

    ``measure(i)`` and ``final(i, known)`` return dicts with ``length`` (kept
    pages) and ``anchors`` ({anchor: local page}). ``known`` maps each unit
    index to the result its length and anchors came from. Unit 0 (contents)
    and the last unit (index) need every other length before their final
    render; unit ``i`` in between needs units ``0..i-1``. Unit 0 is measured
    first because every start depends on it. ``two-pass`` measures every
    unit but the last before any final; ``pipelined`` starts the lowest
    ready final whenever a worker is free and otherwise measures the lowest
    unit whose length is still unknown. ``seed`` gives known results of
    units that need no measuring render (PL3 reuse); never the last unit,
    whose final would otherwise be checked against it. Returns (finals,
    known, timeline).
    """
    if policy not in POLICIES or count < 2 or workers < 1:
        raise ValueError("invalid schedule")
    last = count - 1
    known, finals, timeline = dict(seed or {}), {}, []
    if last in known or not set(known) <= set(range(count)):
        raise ValueError("invalid seed")
    begin = time.monotonic()

    def job(kind, i, snapshot):
        started = time.monotonic() - begin
        result = measure(i) if kind == "measure" else final(i, snapshot)
        timeline.append(dict(kind=kind, unit=i, start=started, end=time.monotonic() - begin))
        return result

    def need(i):
        return [j for j in range(last) if j != i] if i in (0, last) else list(range(i))

    def record(i, result):
        if i in known and (known[i]["length"], known[i]["anchors"]) != (result["length"], result["anchors"]):
            raise RuntimeError(f"unit {i} rendered differently in two passes")
        known.setdefault(i, result)

    with ThreadPoolExecutor(max_workers=workers) as pool:
        first = [i for i in ([0] if policy == "pipelined" else range(last)) if i not in known]
        for i, result in zip(first, pool.map(lambda i: job("measure", i, None), first)):
            record(i, result)
        running = {}
        while True:
            busy = set(running.values())
            while len(running) < workers:
                ready = [i for i in range(count) if i not in finals and ("final", i) not in busy
                         and all(j in known for j in need(i))]
                if ready:
                    task = ("final", min(ready))
                else:
                    unknown = [i for i in range(1, last) if i not in known
                               and ("final", i) not in busy and ("measure", i) not in busy]
                    if policy != "pipelined" or not unknown:
                        break
                    task = ("measure", min(unknown))
                running[pool.submit(job, *task, dict(known))] = task
                busy.add(task)
            if not running:
                break
            done, _ = wait(running, return_when=FIRST_COMPLETED)
            for future in done:
                kind, i = running.pop(future)
                result = future.result()
                if kind == "final":
                    finals[i] = result
                if kind == "measure" or i != 0:
                    record(i, result)
    if len(finals) != count:
        raise RuntimeError("schedule did not finish every unit")
    return finals, known, sorted(timeline, key=lambda t: (t["start"], t["unit"]))


ATTEMPTS = 3


class Unconverged(RuntimeError):
    """The contents length did not converge within the bound."""


def converge(count, workers, final, finals, known):
    """Re-render finals until the contents unit keeps its measured length.

    Every start depends on the contents length, and the contents print the
    starts, so its literal page numbers can change its own length. Accept
    only when its final render has the length and local anchors its measure
    had; otherwise re-render every final with the new value, at most
    ``ATTEMPTS`` times. A failure means falling back to the sequential render.
    """
    for attempt in range(ATTEMPTS):
        got, used = finals[0], known[0]
        if (got["length"], got["anchors"]) == (used["length"], used["anchors"]):
            return finals, attempt
        known = {**known, 0: got}
        with ThreadPoolExecutor(max_workers=workers) as pool:
            finals = dict(zip(range(count), pool.map(lambda i: final(i, known), range(count))))
    raise Unconverged("contents length did not converge; use the sequential render")


def folios(pdf, first, kept, labels=None):
    """Require the folio (last line of each page with text) to be the global label."""
    labels = labels or designs.Labels()
    text = subprocess.check_output(["pdftotext", "-layout", "-l", str(kept), str(pdf), "-"], text=True)
    pages = text.split("\f")[:kept]
    for j, page in enumerate(pages):
        lines = [line.split() for line in page.splitlines() if line.strip()]
        if lines and lines[-1][-1] != labels.label(first + j):
            raise RuntimeError(f"{pdf}: page {j + 1} prints {lines[-1][-1]}, expected {labels.label(first + j)}")


def body_unit(items, page_labels):
    """Index of the unit whose first anchor restarts the numbering, or None.

    Only the first unit may precede it, because a unit starting inside the
    roman front matter would need a roman start, which is not supported.
    """
    if page_labels == "decimal":
        return None
    names = list(items)
    found = [i for i, name in enumerate(names) if partition.first_anchor(items[name]) == designs.BODY_ANCHOR]
    if found != [1]:
        raise ValueError("the body must start the second unit for front-matter page labels")
    return 1


def labels_for(lengths, body):
    """Labels for kept unit lengths; ``body`` is the body unit index or None."""
    if body is None:
        return designs.Labels()
    return designs.Labels(starts(lengths[:body] + [1])[-1])


def printed(pages, labels):
    """Map global physical pages of link targets to printed body numbers."""
    out = {}
    for anchor, page in pages.items():
        if labels.body is not None and page < labels.body:
            continue  # Front-matter targets would print roman; none is referenced.
        out[anchor] = labels.number(page)
    return out


def build(path, record, args, cli, cache=None):
    """Render every unit independently and assemble ``book.pdf``.

    With ``cache`` (an ``incremental.UnitCache``) every unit render goes
    through the #49 render cache on a fixed per-unit port, so an unchanged
    unit identity is reused, and units whose layout content is unchanged are
    seeded with the length and anchors of their cached final instead of a
    measuring render.
    """
    html = (path / "book.html").read_text()
    items, _, crossing = partition.split(html, args.split, index=True)
    items, carried = partition.carry(items, "instrument", "h2")
    names = list(items)
    count, last = len(names), len(names) - 1
    users = consumers(items)
    body = body_unit(items, getattr(args, "page_labels", "decimal"))
    targets = incoming(items)
    base = prepare(items, targets)
    css = (path / "layout.css").read_text()
    literal = literal_css(css)
    if args.port + 1 + 3 * count > 65535:
        raise ValueError("not enough ports above --port for every unit render")
    ports, lock, attempts, events = itertools.count(args.port + 1), threading.Lock(), {}, []
    svg = (path / "pulse.svg").read_bytes()
    if cache is not None:
        styles = [incremental.digest(css), incremental.digest(literal)]
        content = [incremental.content_id(n, incremental.digest(base[n]), styles, incremental.digest(svg),
                                          cache.toolchain) for n in names]

    def inspect(i, pdf, where):
        """Kept length and local anchors of a unit PDF, checked against the contract."""
        info = subprocess.check_output(["pdfinfo", str(pdf)], text=True)
        pages = int(next(line.split()[-1] for line in info.splitlines() if line.startswith("Pages:")))
        anchors, _ = logical.logical(logical.destinations(pdf))
        anchors.pop(logical.START, None)
        kept = pages if i == last else pages - 1
        if kept < 1 or any(p > kept for p in anchors.values()):
            raise RuntimeError(f"{where}: destination on the dropped sentinel page")
        missing = targets[names[i]] - anchors.keys()
        if missing:
            raise RuntimeError(f"{where}: no destination for exposed targets {sorted(missing)[:5]}")
        return dict(length=kept, anchors=anchors, pages=pages, pdf=pdf)

    def render(i, kind, text, style, state=None):
        with lock:
            port = next(ports)
            n = attempts[(i, kind)] = attempts.get((i, kind), 0) + 1
        unit = path / f"unit{i}-{kind}{n}"
        unit.mkdir()
        files = {names[i]: text, "layout.css": style, "pulse.svg": svg,
                 "vivliostyle.config.json": json.dumps(dict(title="Field instruments", entry=[names[i]],
                                                            workspaceDir="."))}
        stages, extra = dict(stages=[]), {}
        if cache is None:
            for name, data in files.items():
                unit.joinpath(name).write_bytes(data if isinstance(data, bytes) else data.encode())
            measured(unit, stages, "render", [cli, "build", "-c", "vivliostyle.config.json", "--port", str(port),
                     "--executable-browser", args.browser, "--timeout", "2147483", "-o", "unit.pdf"])
            pdf = unit / "unit.pdf"
        else:
            # A fixed port per unit and kind: the port is part of the cache key.
            port = args.port + 1 + 2 * i + (kind == "final")
            job = cache.begin(names[i], kind, files, port, incremental.digest(base[names[i]]), state)
            measured(unit, stages, "unit-render", job["argv"])
            status = incremental.outcome(unit / "unit-render.log")
            reasons, unexplained, pdf = cache.finish(job, status, content[i])
            extra = dict(status=status, entry=job["entry"], reasons=reasons)
            with lock:
                events.append(dict(unit=i, document=names[i], kind=kind, attempt=n, status=status,
                                   entry=job["entry"], reasons=reasons, unexplained=unexplained,
                                   seconds=stages["stages"][0]["seconds"]))
        result = inspect(i, pdf, unit)
        return dict(result, port=port, unit=unit.name, seconds=stages["stages"][0]["seconds"],
                    render=stages["stages"][0], **extra)

    def measure_unit(i):
        return render(i, "measure", base[names[i]], css)

    def final_unit(i, known):
        first = starts([known[j]["length"] for j in range(i)] + [1])[-1]
        labels = labels_for([known[j]["length"] for j in range(body or 0)], body)
        # The first unit starts at 1 and the body unit at label 1 by its own reset.
        text, style = start(base[names[i]], labels.number(first)), css
        shown = {}
        if i in users:
            pages = printed(global_pages({j: known[j] for j in range(last)},
                                         [known[j]["length"] for j in range(last)]), labels)
            text, style = number(text, pages), literal
            linked = {m[2] for m in LINK.findall(text)}
            shown = {a: p for a, p in pages.items() if a in linked}
        state = dict(start=first, parity="recto" if first % 2 else "verso", label=labels.label(first),
                     counter=labels.number(first), printed=shown)
        result = render(i, "final", text, style, state)
        folios(result["pdf"], first, result["length"], labels)
        return dict(result, start=first, label=labels.label(first))

    seed = {}
    if cache is not None:
        # Never the last unit: nothing depends on its length before its final.
        for i in range(last):
            pdf = cache.seed(names[i], content[i])
            if pdf is not None:
                seed[i] = dict(inspect(i, pdf, pdf), unit=f"seed:{cache.slot(names[i], 'final')}")
    begin = time.monotonic()
    finals, known, timeline = schedule(count, args.workers, measure_unit, final_unit, args.schedule, seed)
    finals, extra = converge(count, args.workers, final_unit, finals, known)
    rendered = time.monotonic()
    units = [dict(pdf=finals[i]["pdf"], document=names[i], pages=finals[i]["length"]) for i in range(count)]
    partial = path / "book.pdf.partial"
    report = assemble.assemble(units, partial, f"http://localhost:{args.port}/vivliostyle/book.html", path)
    partial.replace(path / "book.pdf")  # Published only after assembly and its structure check.
    done = time.monotonic()
    keep = ("unit", "length", "pages", "start", "label", "port", "seconds", "render", "status", "reasons")
    record.update(
        partition=dict(items=names, cross_item_links=crossing, incoming_strings=carried,
                       exposed_targets={k: len(v) for k, v in targets.items()}, consumers=users),
        schedule=dict(policy=args.schedule, workers=args.workers, convergence_rerenders=extra,
                      timeline=timeline, renders=len(timeline) + extra * count),
        units=[{k: finals[i][k] for k in keep if k in finals[i]} for i in range(count)],
        measures={i: {k: known[i][k] for k in keep if k in known[i]} for i in known
                  if known[i] is not finals.get(i)},
        assembly=dict(report, seconds=done - rendered),
        units_wall_seconds=rendered - begin, assembled=True)
    if cache is not None:
        final_renders = {e["document"] for e in events if e["kind"] == "final" and e["status"] == "rendered"}
        record["incremental"] = dict(
            cache=str(cache.root), schema=incremental.SCHEMA, seeded=sorted(names[i] for i in seed),
            rendered=sorted({e["document"] for e in events if e["status"] == "rendered"}),
            rendered_finals=sorted(final_renders),
            reused_finals=sorted(n for n in names if n not in final_renders),
            measures_rendered=sorted(e["document"] for e in events
                                     if e["kind"] == "measure" and e["status"] == "rendered"),
            renders=sum(e["status"] == "rendered" for e in events), reuses=sum(e["status"] == "reused" for e in events),
            unexplained=[e for e in events if e["unexplained"]], events=events, fallback=None)
