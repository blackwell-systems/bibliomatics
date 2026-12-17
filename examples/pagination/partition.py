"""Split one converted HTML document into publication spine items.

Conversion runs once on the unchanged manuscript, so anchors, counters, the
contents and the generated index are identical to the monolithic control.
Each part heading (Asciidoctor ``sect0``) starts a new spine item; the front
matter before the first part is the first item. Fragment links to an anchor
in another item are rewritten to address that item explicitly.
"""
import html as markup
import json
import re

PART = re.compile(r'<h1 id="[^"]*" class="sect0">')
ANCHOR = re.compile(r'\sid="([^"]+)"')
LINK = re.compile(r'href="#([^"]+)"')


def split(html):
    head = re.search(r"(?s)\A(.*?<body[^>]*>)", html)
    start = html.find('<div id="content">')
    parts = [m.start() for m in PART.finditer(html)]
    if not head or start < 0 or not parts or start > parts[0]:
        raise ValueError("unsupported converter output: missing body, content or part headings")
    opening = head.group(1) + "\n"
    cuts = [len(opening), *parts, len(html)]
    bodies = [html[a:b] for a, b in zip(cuts, cuts[1:])]
    items = []
    for i, body in enumerate(bodies):
        if i == 0:
            text = opening + body + "</div>\n</body>\n</html>\n"
        elif i == len(bodies) - 1:
            text = opening + '<div id="content">\n' + body
        else:
            text = opening + '<div id="content">\n' + body + "</div>\n</body>\n</html>\n"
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
        if last is not None:
            value = " ".join(markup.unescape(re.sub(r"<[^>]+>", "", last)).split())
            literal = value.replace("\\", "\\\\").replace("'", "\\'")
            style = markup.escape(f"string-set: {name} '{literal}'", quote=True)
            heading = PART.search(text)
            if not heading:
                raise ValueError(f"no part heading to carry state into {item}")
            text = text[:heading.end()-1] + f' style="{style}">' + text[heading.end():]
            incoming[item] = value
        found = source.findall(items[item])
        if found:
            last = found[-1]
        out[item] = text
    return out, incoming


def write(path, html, title, strings=None):
    items, owner, crossing = split(html)
    incoming = {}
    if strings:
        name, tag = strings
        items, incoming = carry(items, name, tag)
    for name, text in items.items():
        path.joinpath(name).write_text(text)
    config = {"title": title, "entry": list(items), "workspaceDir": "."}
    path.joinpath("vivliostyle.config.json").write_text(json.dumps(config, indent=2) + "\n")
    return dict(items=list(items), anchors=len(owner), cross_item_links=crossing,
                incoming_strings=incoming, anchor_owner=owner)
