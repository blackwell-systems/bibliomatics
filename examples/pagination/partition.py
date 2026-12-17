"""Split one converted HTML document into publication spine items.

Conversion runs once on the unchanged manuscript, so anchors, counters, the
contents and the generated index are identical to the monolithic control.
Each part heading (Asciidoctor ``sect0``) starts a new spine item; with
``chapter`` granularity each top-level chapter (``sect1``) does as well. The
front matter before the first cut is the first item. Fragment links to an
anchor in another item are rewritten to address that item explicitly.
"""
import html as markup
import json
import re

PART = re.compile(r'<h1 id="[^"]*" class="sect0">')
CHAPTER = re.compile(r'<div class="sect1[ "]')
INDEX = re.compile(r'<div class="sect1 tbk-print-index"')
GRANULARITY = ("part", "chapter")
CLOSE = "</div>\n</body>\n</html>\n"
# Explicit recto padding with the folio but no running head, as on a :blank page.
BLANK_STYLE = ("<style>@page tbk-boundary-blank { @top-center { content: none; } }\n"
               ".tbk-boundary-blank { page: tbk-boundary-blank; break-before: page; height: 1px; }</style>")
BLANK = '<div class="tbk-boundary-blank"></div>\n'

ANCHOR = re.compile(r'\sid="([^"]+)"')
LINK = re.compile(r'href="#([^"]+)"')


def split(html, granularity="part", index=False, keep=None):
    """Cut before part headings (and chapters); ``index`` also isolates the print index.

    ``keep`` names a part heading that must not end its item: the cut after it
    is dropped, so the heading stays with the following chapter. A page
    counter reset on that heading's page then never ends a spine item, where
    the pinned Core would carry the next item's counter from the value before
    the reset (epub.ts lines 4131-4142, with pageCounterStarts captured before
    the page's counter update, lines 2121-2139).
    """
    if granularity not in GRANULARITY:
        raise ValueError("unsupported granularity")
    head = re.search(r"(?s)\A(.*?<body[^>]*>)", html)
    start = html.find('<div id="content">')
    parts = [m.start() for m in PART.finditer(html)]
    if not head or start < 0 or not parts or start > parts[0]:
        raise ValueError("unsupported converter output: missing body, content or part headings")
    if granularity == "chapter":
        parts = sorted(parts + [m.start() for m in CHAPTER.finditer(html)])
    elif index:
        parts = sorted(parts + [m.start() for m in INDEX.finditer(html)])
    if keep is not None:
        heading = html.find(f'<h1 id="{keep}" class="sect0">')
        if heading < 0:
            raise ValueError(f"no part heading {keep}")
        after = min((q for q in parts if q > heading), default=None)
        if after is not None and not PART.match(html, after):
            parts.remove(after)  # Only a chapter cut; the next part still starts an item.
    opening = head.group(1) + "\n"
    cuts = [len(opening), *parts, len(html)]
    bodies = [html[a:b] for a, b in zip(cuts, cuts[1:])]
    items = []
    for i, body in enumerate(bodies):
        if i == 0:
            text = opening + body + CLOSE
        elif i == len(bodies) - 1:
            text = opening + '<div id="content">\n' + body
        else:
            text = opening + '<div id="content">\n' + body + CLOSE
        items.append(text)
    names = [f"part{i}.html" for i in range(len(items))]
    owner = {}
    for name, text in zip(names, items):
        for anchor in ANCHOR.findall(text):
            if anchor == "content":
                continue  # Each item repeats the converter's content wrapper.
            if anchor in owner:
                raise ValueError(f"duplicate anchor across spine items: {anchor}")
            owner[anchor] = name
    rewritten, crossing = [], 0
    for name, text in zip(names, items):
        def link(match):
            nonlocal crossing
            target = owner.get(match.group(1))
            if target is None:
                raise ValueError(f"link to unknown anchor: {match.group(1)}")
            if target == name:
                return match.group(0)
            crossing += 1
            return f'href="{target}#{match.group(1)}"'
        rewritten.append(LINK.sub(link, text))
    return dict(zip(names, rewritten)), owner, crossing


def carry(items, name, tag):
    """Declare each item's incoming named string as a literal on its first part heading.

    A named string does not cross spine items in the pinned renderer, so the
    value last set by a ``tag`` element (via content(text)) before the cut is
    applied with ``string-set`` to the first heading of the next item. Items
    with no earlier value are left unchanged. This is explicit boundary state,
    not a general solution: it covers one named string set from one element type.
    """
    source = re.compile(rf"<{tag}\b[^>]*>(.*?)</{tag}>", re.S)
    last, incoming, out = None, {}, {}
    for item, text in items.items():
        heading = PART.search(text)
        wrapper = text.find('<div id="content">')
        base = wrapper + len('<div id="content">') if wrapper >= 0 else 0
        if last is not None and heading and not text[base:heading.start()].strip():
            # Only an item opening with a part heading inherits the string;
            # a chapter item sets its own on its first page.
            value = " ".join(markup.unescape(re.sub(r"<[^>]+>", "", last)).split())
            literal = value.replace("\\", "\\\\").replace("'", "\\'")
            style = markup.escape(f"string-set: {name} '{literal}'", quote=True)
            text = text[:heading.end()-1] + f' style="{style}">' + text[heading.end():]
            incoming[item] = value
        found = source.findall(items[item])
        if found:
            last = found[-1]
        out[item] = text
    return out, incoming


def first_anchor(text):
    """The first anchor of an item, used to locate where the item starts."""
    for anchor in ANCHOR.findall(text):
        if anchor != "content":
            return anchor
    raise ValueError("spine item without an anchor")


def pad(items, after):
    """Append an explicit numbered recto blank to each item named in ``after``."""
    out, final = {}, list(items)[-1]
    if not set(after) <= set(items) or final in after:
        raise ValueError("can only pad existing items that another item follows")
    for item, text in items.items():
        text = text.replace("</head>", BLANK_STYLE + "\n</head>", 1)
        if item in after:
            if not text.endswith(CLOSE):
                raise ValueError(f"unexpected end of item {item}")
            text = text[:-len(CLOSE)] + BLANK + CLOSE
        out[item] = text
    return out


def write(path, html, title, strings=None, granularity="part", blanks=None, keep=None):
    items, owner, crossing = split(html, granularity, keep=keep)
    incoming = {}
    if strings:
        name, tag = strings
        items, incoming = carry(items, name, tag)
    if blanks is not None:
        items = pad(items, blanks)
    for name, text in items.items():
        path.joinpath(name).write_text(text)
    config = {"title": title, "entry": list(items), "workspaceDir": "."}
    path.joinpath("vivliostyle.config.json").write_text(json.dumps(config, indent=2) + "\n")
    return dict(items=list(items), anchors=len(owner), cross_item_links=crossing,
                incoming_strings=incoming, granularity=granularity,
                padded_items=sorted(blanks or []), anchor_owner=owner,
                first_anchors={name: first_anchor(text) for name, text in items.items()})
