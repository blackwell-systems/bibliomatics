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
import tagging
import xrefs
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


def page_users(items):
    """Units that print page numbers of link targets: contents, index and body page references."""
    return [i for i, text in enumerate(items.values())
            if 'id="toc"' in text or 'class="tbk-index-page"' in text or xrefs.users(text)]


def consumers(items):
    """Units that print page numbers of link targets; only the first and last."""
    found = page_users(items)
    if not set(found) <= {0, len(items) - 1}:
        raise ValueError("page references outside the first and last unit need --unit-folios overlay")
    return found


SPANS = re.compile(r'<span class="(?:pageref|tbk-digit-box)">.*?</span>', re.S)


def printing(text):
    """[(start, end)] of the text whose links print their target's page.

    The contents list, page-reference and digit-probe spans; index page links
    are recognised by their class. Other links (hidden target links, notes,
    plain cross-references) print no page number.
    """
    regions = [m.span() for m in SPANS.finditer(text)]
    toc = text.find('<div id="toc"')
    if toc >= 0:
        depth, at = 0, toc
        for m in re.finditer(r"<div\b|</div>", text[toc:]):
            depth += 1 if m.group(0) == "<div" else -1
            if depth == 0:
                at = toc + m.end()
                break
        regions.append((toc, at))
    return regions


class Placeholder(dict):
    """Every target on page 8888: a provisional page number of four digits."""

    def __contains__(self, key):
        return True

    def __getitem__(self, key):
        return 8888


PAGEREF = re.compile(r'(<span class="pageref">)(<a\b[^>]*\shref="[^"#]*#([^"]+)"[^>]*>.*?</a>)(</span>)', re.S)


def number_printed(text, pages):
    """Like ``number`` for printing links only; returns (text, {anchor: page printed}).

    Body page references are materialized as elements (``xrefs.materialize``);
    the contents, index and digit probes get a literal page attribute.
    """
    shown = {}

    def element(match):
        anchor = match.group(3)
        if anchor not in pages:
            raise ValueError(f"no page for link target {anchor}")
        shown[anchor] = pages[anchor]
        return match.group(1) + xrefs.materialize(match.group(2), pages[anchor]) + match.group(4)
    text = PAGEREF.sub(element, text)
    regions = [r for r in printing(text) if not text.startswith('<span class="pageref">', r[0])]

    def literal(match):
        inside = any(a <= match.start() < b for a, b in regions) or "tbk-index-page" in match.group(1)
        if not inside:
            return match.group(0)
        anchor = match.group(3)
        if anchor not in pages:
            raise ValueError(f"no page for link target {anchor}")
        shown[anchor] = pages[anchor]
        return f'<a{match.group(1)} data-tbk-page="{pages[anchor]}" href="{match.group(2)}#{anchor}"'
    return LINK.sub(literal, text), shown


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
    """Page references did not converge within the bound, or cycled."""


def reconcile(users, known, render_all, bound, names):
    """Render page-printing units until none changes its own length or anchors.

    ``users`` lists the units that print pages of link targets, the last
    (the index) last: nothing depends on its own length. ``render_all(units)``
    renders them with the pages implied by ``known`` (updated in place) and
    returns their results in order. Refuses with ``Unconverged`` after
    ``bound`` iterations, or as soon as a state repeats (a cycle). Returns
    (results of the last iteration, per-iteration record).
    """
    last, seen, iterations = users[-1], set(), []
    for attempt in range(1, bound + 1):
        results = dict(zip(users, render_all(users)))
        changed = [i for i in users if i != last and (results[i]["length"], results[i]["anchors"])
                   != (known[i]["length"], known[i]["anchors"])]
        iterations.append(dict(rendered=sorted(names[i] for i in users if results[i].get("status") == "rendered"),
                               changed=sorted(names[i] for i in changed)))
        known.update({i: results[i] for i in users if i != last})
        if not changed:
            return results, iterations
        state = json.dumps([[known[i]["length"], sorted(known[i]["anchors"].items())] for i in sorted(known)])
        if state in seen:
            raise Unconverged(f"page references cycle after {attempt} iterations; use the sequential render")
        seen.add(state)
    raise Unconverged(f"page references did not converge in {bound} iterations; use the sequential render")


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


def renderer(path, args, cli, cache, browser, names, base, targets, content, events):
    """Return (inspect, render) for unit PDFs of one build.

    ``render(i, kind, text, style, state, port)`` renders unit ``i`` directly,
    or through ``cache`` when given (on ``port``, which is part of the key).
    ``browser`` is a shared ``incremental.SharedBrowser`` or None.
    """
    last = len(names) - 1
    ports, lock, attempts = itertools.count(args.port + 1), threading.Lock(), {}
    timeout = getattr(args, "unit_timeout", None)
    svg = (path / "pulse.svg").read_bytes()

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

    def render(i, kind, text, style, state=None, port=None):
        with lock:
            counted = next(ports)
            n = attempts[(i, kind)] = attempts.get((i, kind), 0) + 1
        unit = path / f"unit{i}-{kind}{n}"
        unit.mkdir()
        files = {names[i]: text, "layout.css": style, "pulse.svg": svg,
                 "vivliostyle.config.json": json.dumps(dict(title="Field instruments", entry=[names[i]],
                                                            workspaceDir="."))}
        stages, extra = dict(stages=[]), {}
        if cache is None:
            port = counted
            for name, data in files.items():
                unit.joinpath(name).write_bytes(data if isinstance(data, bytes) else data.encode())
            measured(unit, stages, "render", [cli, "build", "-c", "vivliostyle.config.json", "--port", str(port),
                     "--executable-browser", args.browser, "--timeout", "2147483", "-o", "unit.pdf"])
            pdf = unit / "unit.pdf"
        else:
            job = cache.begin(names[i], kind, files, port, incremental.digest(base[names[i]]), state)
            try:
                if browser is not None:
                    browser.ensure()
                measured(unit, stages, "unit-render", job["argv"], progress=True, timeout=timeout)
            except RuntimeError:
                if browser is None or browser.alive():
                    raise
                # The shared browser exited: relaunch it and render this unit once more.
                browser.ensure()
                stages = dict(stages=[])
                (unit / "unit-render.log").rename(unit / "unit-render.failed.log")
                measured(unit, stages, "unit-render", job["argv"], progress=True, timeout=timeout)
            status = incremental.outcome(unit / "unit-render.log")
            reasons, unexplained, pdf = cache.finish(job, status, content[i])
            extra = dict(status=status, entry=job["entry"], reasons=reasons)
            with lock:
                events.append(dict(unit=i, document=names[i], kind=kind, attempt=n, status=status,
                                   entry=job["entry"], reasons=reasons, unexplained=unexplained,
                                   seconds=stages["stages"][0]["seconds"],
                                   phases=stages["stages"][0].get("phase_seconds")))
        result = inspect(i, pdf, unit)
        return dict(result, port=port, unit=unit.name, seconds=stages["stages"][0]["seconds"],
                    render=stages["stages"][0], **extra)
    return inspect, render


def incremental_record(cache, names, events, seed=()):
    final_renders = {e["document"] for e in events if e["kind"] == "final" and e["status"] == "rendered"}
    return dict(
        cache=str(cache.root), schema=incremental.SCHEMA, seeded=sorted(names[i] for i in seed),
        rendered=sorted({e["document"] for e in events if e["status"] == "rendered"}),
        rendered_finals=sorted(final_renders),
        reused_finals=sorted(n for n in names if n not in final_renders),
        measures_rendered=sorted(e["document"] for e in events
                                 if e["kind"] == "measure" and e["status"] == "rendered"),
        renders=sum(e["status"] == "rendered" for e in events), reuses=sum(e["status"] == "reused" for e in events),
        render_seconds=sum(e["seconds"] for e in events if e["status"] == "rendered"),
        digit_width_changes=sum(int(m) for e in events for r in e["reasons"]
                                for m in re.findall(r"([0-9]+) digit-width", r)),
        unexplained=[e for e in events if e["unexplained"]], events=events, fallback=None)


def build(path, record, args, cli, cache=None, browser=None):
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
    events, content = [], None
    svg = (path / "pulse.svg").read_bytes()
    if cache is not None:
        styles = [incremental.digest(css), incremental.digest(literal)]
        content = [incremental.content_id(n, incremental.digest(base[n]), styles, incremental.digest(svg),
                                          cache.toolchain) for n in names]
    inspect, direct = renderer(path, args, cli, cache, browser, names, base, targets, content, events)

    def render(i, kind, text, style, state=None):
        # A fixed port per unit and kind: the port is part of the cache key.
        return direct(i, kind, text, style, state, args.port + 1 + 2 * i + (kind == "final"))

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
        record["incremental"] = incremental_record(cache, names, events, seed)


# Page-number decoupling (PL3). Body units are rendered without folios, so a
# body unit's PDF does not depend on where it starts; folios are drawn once
# for the whole book from a sheet of folio-only pages and overlaid by qpdf.
FOLIO_OFF = "\n/* PL3: folios are overlaid after assembly */\n@page { @bottom-center { content: none; } }\n"
SHEET_STYLE = ("\n/* PL3 folio sheet: folios only, nothing else painted */\n"
               "@page { background: transparent; @top-center { content: none; } }\n"
               "html, body { background: transparent !important; }\n"
               ".tbk-folio-page { break-before: page; height: 1px; }\n"
               ".tbk-folio-page:first-child { break-before: auto; }\n")
SHEET_MIN = 64


def inspect_pages(pdf):
    info = subprocess.check_output(["pdfinfo", str(pdf)], text=True)
    return int(next(line.split()[-1] for line in info.splitlines() if line.startswith("Pages:")))


def sheet_size(pages):
    """Pages in the folio sheet: the next power of two, so small edits reuse it."""
    size = SHEET_MIN
    while size < pages:
        size *= 2
    return size


def sheet(head, css, pages):
    """(html, css) of a document whose page ``n`` prints only folio ``n``.

    ``head`` is the converted document's head (language, title, stylesheet
    link) so the page context matches the book.
    """
    found = re.search(r"(?s)\A(.*?<body)[^>]*>", head)
    if not found:
        raise ValueError("cannot reuse the document head")
    body = "".join('<div class="tbk-folio-page"></div>\n' for _ in range(pages))
    return found.group(1) + ">\n" + body + "</body>\n</html>\n", css + SHEET_STYLE


def overlay(stage, folios, pages, out):
    """Draw page ``n`` of ``folios`` over page ``n`` of ``stage``."""
    subprocess.run(["qpdf", str(stage), "--overlay", str(folios), f"--to=1-{pages}", f"--from=1-{pages}", "--",
                    str(out)], check=True)
    subprocess.run(["qpdf", "--check", str(out)], check=True, stdout=subprocess.DEVNULL)


def refuse_overlay(args):
    """Why the folio overlay cannot honour the fixture design, or None."""
    if getattr(args, "page_labels", "decimal") != "decimal":
        return "folio overlay supports continuous decimal folios only"
    if getattr(args, "blank_folios", "numbered") != "numbered":
        return "folio overlay requires a folio on every page, including blanks"
    return None


def build_overlay(path, record, args, cli, cache, browser=None):
    """Assemble ``book.pdf`` from start-independent units and one folio overlay.

    Every body unit is rendered once, all at the same time, with no folio
    and no page-counter reset: its PDF depends only on its own content, so it
    is reused after edits that only move it. The contents and index print
    global pages and are rendered after the body lengths are known; the
    contents length feeds every start, so both are rendered again until the
    contents keeps the length assumed (at most ``ATTEMPTS`` times). A
    folio sheet, sized to the next power of two, supplies every folio.
    """
    reason = refuse_overlay(args)
    if reason:
        raise ValueError(reason)
    html = (path / "book.html").read_text()
    items, _, crossing = partition.split(html, args.split, index=True)
    items, carried = partition.carry(items, "instrument", "h2")
    names = list(items)
    count, last = len(names), len(names) - 1
    users = page_users(items)
    if users[:1] != [0] or users[-1:] != [last] or count < 3:
        raise ValueError("folio overlay needs the contents first and the index last")
    inner = users[1:-1]  # Body units that print pages of link targets.
    targets = incoming(items)
    base = prepare(items, targets)
    css = (path / "layout.css").read_text() + FOLIO_OFF
    literal = literal_css(css)
    if any('class="pageref"' in text for text in items.values()):
        literal += xrefs.UNIT_CSS
    if args.port + 2 + 2 * count > 65535:
        raise ValueError("not enough ports above --port for every unit render")
    svg = (path / "pulse.svg").read_bytes()
    styles = [incremental.digest(css), incremental.digest(literal)]
    content = [incremental.content_id(n, incremental.digest(base[n]), styles, incremental.digest(svg),
                                      cache.toolchain) for n in names]
    events = []
    inspect, direct = renderer(path, args, cli, cache, browser, names, base, targets, content, events)

    def render(i, text, style, state=None):
        return direct(i, "final", text, style, state, args.port + 1 + i)

    def consumer(i, known):
        """A unit that prints pages, with the global page of every printed link target."""
        lengths = [known[j]["length"] for j in range(last)]
        pages = global_pages({j: known[j] for j in range(last)}, lengths)
        text, shown = number_printed(base[names[i]], pages)
        return render(i, text, literal, dict(printed=shown))

    head = html[:html.index("<body")] + "<body>"
    sheets = []

    def folio_sheet(size):
        """Render (or reuse) the folio sheet of ``size`` pages."""
        sheet_html, sheet_css = sheet(head, css.replace(FOLIO_OFF, ""), size)
        sheet_dir = path / f"folio-sheet-{size}"
        sheet_dir.mkdir()
        job = cache.begin("folios.html", "sheet", {"folios.html": sheet_html, "layout.css": sheet_css,
                          "pulse.svg": svg, "vivliostyle.config.json": json.dumps(dict(
                              title="Field instruments", entry=["folios.html"], workspaceDir="."))},
                          args.port + 1 + count, incremental.digest(sheet_html), dict(pages=size))
        stages = dict(stages=[])
        if browser is not None:
            browser.ensure()
        measured(sheet_dir, stages, "unit-render", job["argv"], progress=True, timeout=getattr(args, "unit_timeout", None))
        status = incremental.outcome(sheet_dir / "unit-render.log")
        reasons, unexplained, pdf = cache.finish(job, status, incremental.digest(sheet_html))
        events.append(dict(unit=count, document="folios.html", kind="sheet", attempt=len(sheets) + 1, status=status,
                           entry=job["entry"], reasons=reasons, unexplained=unexplained,
                           seconds=stages["stages"][0]["seconds"], phases=stages["stages"][0].get("phase_seconds")))
        sheets.append(dict(pages=size, status=status, seconds=stages["stages"][0]["seconds"], pdf=pdf))
        return sheets[-1]

    def probe(i):
        """A provisional length for a page-printing unit, with four-digit placeholder pages."""
        text, _ = number_printed(base[names[i]], Placeholder())
        return direct(i, "probe", text, literal, dict(printed={"*": 8888}), args.port + 2 + count + i)

    begin = time.monotonic()
    timeline = []
    with ThreadPoolExecutor(max_workers=args.workers) as pool:
        def timed(kind, i, fn, *a):
            started = time.monotonic() - begin
            result = fn(*a)
            timeline.append(dict(kind=kind, unit=i, start=started, end=time.monotonic() - begin))
            return result
        plain = [i for i in range(1, last) if i not in inner]
        # A page-printing unit's length is assumed from its cached PDF, or probed alongside the bodies.
        provisional = {}
        for i in users[:-1]:
            latest = cache.latest(names[i], "final")
            provisional[i] = (dict(inspect(i, latest, latest), unit="cached") if latest
                              else pool.submit(timed, "probe", i, probe, i))
        bodies = {i: pool.submit(timed, "body", i, render, i, base[names[i]], css) for i in plain}
        cached_sheet = cache.latest("folios.html", "sheet")
        early = None
        if cached_sheet:
            # Usually reused: start it with the bodies.
            early = pool.submit(timed, "sheet", count, folio_sheet, inspect_pages(cached_sheet))
        known = {i: future.result() for i, future in bodies.items()}
        for i, value in provisional.items():
            known[i] = value if isinstance(value, dict) else dict(value.result(), unit="probe")
        assumed, attempts = {names[i]: known[i]["length"] for i in users[:-1]}, 0
        if early is None:
            # Estimate the page count before the contents and index exist; checked below.
            index_guess = inspect_pages(cache.latest(names[last], "final")) if cache.latest(names[last], "final") else 8
            estimate = sum(known[i]["length"] for i in range(last)) + index_guess
            early = pool.submit(timed, "sheet", count, folio_sheet, sheet_size(estimate))
        results, iterations = reconcile(
            users, known, lambda batch: pool.map(lambda i: timed("consumer", i, consumer, i, known), batch),
            getattr(args, "max_iterations", 4), names)
        attempts = len(iterations)
        finals = {**known, last: results[last]}
        lengths = [finals[i]["length"] for i in range(count)]
        total = sum(lengths)
        chosen = early.result()
        if chosen["pages"] < total:
            chosen = timed("sheet", count, folio_sheet, sheet_size(total))
        folios_pdf, size, status = chosen["pdf"], chosen["pages"], chosen["status"]
        stages = dict(stages=[dict(seconds=sum(x["seconds"] for x in sheets))])
    rendered = time.monotonic()
    units = [dict(pdf=finals[i]["pdf"], document=names[i], pages=lengths[i]) for i in range(count)]
    stage = path / "unfolioed.pdf"
    report = assemble.assemble(units, stage, f"http://localhost:{args.port}/vivliostyle/book.html", path,
                               check=False)
    partial = path / "book.pdf.partial"
    overlaid = time.monotonic()
    # Overlaid folios are pagination artifacts; the sheet's own tags are discarded. The
    # converted sheet is kept next to the cached sheet, bound to that sheet's digest.
    # The name binds the sheet digest and the converted file's own digest, checked on reuse.
    folder, sheet_sha = cache.root / "units" / "folios", incremental.file_digest(folios_pdf)
    found = [f for f in folder.glob(f"artifacts-{sheet_sha}-*.pdf")
             if f.stem.rsplit("-", 1)[1] == incremental.file_digest(f)]
    if found:
        marked, report["folio_artifacts"] = found[0], "reused"
    else:
        for old in folder.glob("artifacts-*.pdf"):
            old.unlink()
        staged = path / f"folio-sheet-{size}" / "artifacts.pdf"
        report["folio_artifacts"] = tagging.artifacts(folios_pdf, staged, staged.parent)
        marked = folder / f"artifacts-{sheet_sha}-{incremental.file_digest(staged)}.pdf"
        incremental.write_atomic_bytes(marked, staged.read_bytes())
    overlay(stage, marked, total, partial)
    report["overlay_seconds"] = time.monotonic() - overlaid
    folios(partial, 1, total)
    partial.replace(path / "book.pdf")  # Published only after assembly, overlay and checks.
    done = time.monotonic()
    first = starts(lengths)
    keep = ("unit", "length", "pages", "port", "seconds", "render", "status", "reasons")
    record.update(
        partition=dict(items=names, cross_item_links=crossing, incoming_strings=carried,
                       exposed_targets={k: len(v) for k, v in targets.items()}, consumers=users),
        schedule=dict(policy="overlay", workers=args.workers, convergence_rerenders=attempts - 1,
                      iterations=iterations, page_users=[names[i] for i in users], assumed_lengths=assumed, timeline=sorted(timeline, key=lambda t: t["start"]),
                      renders=len(timeline)),
        units=[dict({k: finals[i][k] for k in keep if k in finals[i]}, start=first[i], label=str(first[i]))
               for i in range(count)],
        folio_sheet=dict(pages=size, status=status, seconds=stages["stages"][0]["seconds"],
                         renders=[{k: v for k, v in x.items() if k != "pdf"} for x in sheets]),
        assembly=dict(report, seconds=done - rendered),
        units_wall_seconds=rendered - begin, assembled=True)
    record["incremental"] = incremental_record(cache, names, events)
