"""PL4 appearance contract: which themes share geometry, and the paint transform.

Two prepared theme directories share geometry when:

* their stylesheets are equal after root custom properties are substituted and
  every paint declaration is removed. Paint means a color-valued paint
  longhand (color, background-color, border and outline colors, fill, stroke
  and similar), a color-valued custom property, and the color token of a
  ``background``, ``border*``, ``outline``, ``column-rule`` or
  ``text-decoration`` shorthand, whose other tokens stay layout;
* their converted HTML is equal except for image ``src`` values, which must map
  consistently from one theme to the other, and every mapped image pair has
  the same intrinsic size (SVG width, height and viewBox; PNG pixel size and
  density; JPEG pixel size without EXIF);
* their print index targets are equal.

The transform maps primary paint values to derived ones by value in the
laid-out DOM (so a primary color must map to exactly one derived color and
must not also be used by paint that stays the same), sets page-context paint
where the renderer writes it, swaps image sources and names the primary
colors that must not survive (residue). Anything else is refused.
"""
import colorsys
import re
import struct
import zlib

# Paint longhands that cannot change geometry.
PAINT_PROPERTIES = frozenset((
    "color", "background-color", "border-top-color", "border-right-color",
    "border-bottom-color", "border-left-color", "outline-color", "text-decoration-color",
    "column-rule-color", "fill", "stroke", "caret-color", "text-emphasis-color"))
BORDER_COLORS = ("border-top-color", "border-right-color", "border-bottom-color", "border-left-color")
# Shorthands whose color token is paint and whose other tokens are layout.
SHORTHAND_COLORS = {
    "background": ("background-color",), "border": BORDER_COLORS,
    "border-top": ("border-top-color",), "border-right": ("border-right-color",),
    "border-bottom": ("border-bottom-color",), "border-left": ("border-left-color",),
    "outline": ("outline-color",), "column-rule": ("column-rule-color",),
    "text-decoration": ("text-decoration-color",)}
# The same longhands as matched against inline styles in the laid-out DOM.
PAINT_PATTERN = ("^(color|background-color|border-(top|right|bottom|left)-color|outline-color|"
                 "text-decoration-color|column-rule-color|fill|stroke|caret-color|text-emphasis-color)$")
NAMED = {"white": (255, 255, 255), "black": (0, 0, 0), "red": (255, 0, 0), "green": (0, 128, 0),
         "blue": (0, 0, 255), "gray": (128, 128, 128), "grey": (128, 128, 128), "silver": (192, 192, 192),
         "maroon": (128, 0, 0), "navy": (0, 0, 128), "teal": (0, 128, 128), "purple": (128, 0, 128),
         "olive": (128, 128, 0), "orange": (255, 165, 0), "yellow": (255, 255, 0), "aqua": (0, 255, 255),
         "fuchsia": (255, 0, 255), "lime": (0, 255, 0)}
# Where Core 2.47.2 writes @page paint in the laid-out DOM (inventory of run
# 50208476839): the background on the bleed box, the color on the page box and
# on every margin box.
PAGE_TARGETS = {"background-color": "[data-vivliostyle-bleed-box]",
                "color": "[data-vivliostyle-page-box], [data-vivliostyle-page-margin-box]"}
VAR = re.compile(r"var\(\s*(--[\w-]+)\s*(?:,\s*([^()]*(?:\([^()]*\)[^()]*)*))?\)")
SRC = re.compile(r'(\bsrc=")([^"]*)(")')


class Refused(Exception):
    """The themes do not share geometry, or the transform cannot be derived."""


def color(value):
    """Canonical form of a CSS color literal for equality, or None if it is not one.

    Accepts hex (3, 4, 6 or 8 digits), rgb()/rgba() and hsl()/hsla() in comma
    or space syntax, ``transparent`` and a small set of named colors.
    """
    v = value.strip().lower()
    if v == "transparent":
        return "rgba(0, 0, 0, 0)"
    if v in NAMED:
        return "rgb({}, {}, {})".format(*NAMED[v])
    m = re.fullmatch(r"#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})", v)
    if m:
        h = m.group(1)
        if len(h) <= 4:
            h = "".join(c * 2 for c in h)
        rgb = tuple(int(h[i:i + 2], 16) for i in (0, 2, 4))
        alpha = int(h[6:8], 16) / 255 if len(h) == 8 else 1
        return _rgba(rgb, alpha)
    m = re.fullmatch(r"(rgba?|hsla?)\(\s*([^)]*)\)", v)
    if not m:
        return None
    parts = [p for p in re.split(r"[\s,/]+", m.group(2)) if p]
    if len(parts) not in (3, 4):
        return None
    try:
        alpha = 1.0
        if len(parts) == 4:
            alpha = float(parts[3][:-1]) / 100 if parts[3].endswith("%") else float(parts[3])
        if m.group(1).startswith("rgb"):
            rgb = tuple(round(float(p[:-1]) * 2.55) if p.endswith("%") else round(float(p)) for p in parts[:3])
        else:
            hue = float(parts[0].removesuffix("deg")) / 360 % 1
            sat, light = (float(p.rstrip("%")) / 100 for p in parts[1:3])
            rgb = tuple(round(c * 255) for c in colorsys.hls_to_rgb(hue, light, sat))
    except ValueError:
        return None
    return _rgba(rgb, alpha)


def _rgba(rgb, alpha):
    if alpha >= 1:
        return "rgb({}, {}, {})".format(*rgb)
    return "rgba({}, {}, {}, {})".format(*rgb, round(alpha, 3))


def parse(css):
    """Flatten a stylesheet into [(context, [(property, value)])].

    ``context`` is the tuple of enclosing preludes (at-rules and selectors),
    whitespace-normalized. Quoted strings are kept intact.
    """
    text = re.sub(r"/\*.*?\*/", "", css, flags=re.S)
    n = len(text)
    rules = []

    def norm(s):
        return " ".join(s.split())

    def block(i, context):
        decls, buf = [], ""
        while i < n:
            c = text[i]
            if c in "\"'":
                j = text.index(c, i + 1) + 1
                buf += text[i:j]
                i = j
                continue
            if c == "{":
                head, _, prelude = buf.rpartition(";")
                decls.extend(declarations(head))
                i = block(i + 1, context + (norm(prelude),))
                buf = ""
                continue
            if c == "}":
                decls.extend(declarations(buf))
                rules.append((context, decls))
                return i + 1
            buf += c
            i += 1
        if context:
            raise ValueError("unterminated block")
        decls.extend(declarations(buf))
        if decls:
            raise ValueError("declarations outside any rule")
        return i

    def declarations(s):
        out = []
        for part in re.findall(r'(?:"[^"]*"|\'[^\']*\'|[^;"\'])+', s):
            if part.strip():
                prop, sep, value = part.partition(":")
                if not sep:
                    raise ValueError(f"malformed declaration: {part.strip()!r}")
                name = prop.strip()
                out.append((name if name.startswith("--") else name.lower(), norm(value)))
        return out

    block(0, ())
    # A rule is recorded when it closes, so a nested rule precedes its parent.
    # Contexts differ, so this order is the same for every theme.
    return [(ctx, decls) for ctx, decls in rules if decls]


def is_root(prelude):
    """A selector list naming the root (html or :root), optionally with body."""
    selectors = {sel.strip() for sel in prelude.split(",")}
    return bool(selectors & {"html", ":root"}) and selectors <= {"html", ":root", "body"}


def substitute(rules):
    """Replace every var() by the value of the root custom property it names.

    Custom properties declared anywhere but the root (``html`` or ``:root``,
    optionally grouped with ``body``) are refused, because their value would
    depend on the element.
    """
    custom = {}
    for ctx, decls in rules:
        for p, v in decls:
            if p.startswith("--"):
                if len(ctx) != 1 or not is_root(ctx[0]):
                    raise Refused(f"custom property {p} declared outside the root ({' '.join(ctx)})")
                custom[p] = v

    def sub(value, depth=0):
        if depth > 32:
            raise Refused("custom property cycle")

        def one(m):
            if m.group(1) in custom:
                return sub(custom[m.group(1)], depth + 1)
            if m.group(2) is not None:
                return sub(m.group(2).strip(), depth + 1)
            raise Refused(f"undefined custom property {m.group(1)}")
        out = VAR.sub(one, value)
        if "var(" in out:
            raise Refused(f"unsupported var() in {value!r}")
        return out
    return [(ctx, [(p, sub(v)) for p, v in decls]) for ctx, decls in rules]


def tokens(value):
    """Space-separated tokens, keeping parenthesized groups whole."""
    out, depth, buf = [], 0, ""
    for c in value:
        depth += (c == "(") - (c == ")")
        if c == " " and depth == 0:
            if buf:
                out.append(buf)
            buf = ""
        else:
            buf += c
    return out + ([buf] if buf else [])


def split(prop, value):
    """Split a declaration into its layout part (or None) and paint [(longhand, value)]."""
    important = value.endswith("!important")
    bare = value.removesuffix("!important").strip()
    suffix = " !important" if important else ""
    if prop.startswith("--"):
        return (None, []) if color(bare) is not None else ((prop, value), [])
    if prop == "border-color":
        if len(tokens(bare)) != 1:
            raise Refused(f"border-color with several values: {value!r}")
        return None, [(p, value) for p in BORDER_COLORS]
    if prop in PAINT_PROPERTIES:
        return None, [(prop, value)]
    if prop in SHORTHAND_COLORS:
        parts = tokens(bare)
        colors = [t for t in parts if color(t) is not None]
        if len(colors) > 1:
            raise Refused(f"{prop} with several colors: {value!r}")
        rest = " ".join(t for t in parts if color(t) is None)
        layout = (prop, rest + suffix) if rest else None
        return layout, [(p, colors[0] + suffix) for p in SHORTHAND_COLORS[prop]] if colors else []
    return (prop, value), []


def projection(rules):
    """Rules with every paint part removed (empty rules dropped)."""
    out = []
    for ctx, decls in rules:
        kept = [layout for layout, _ in (split(p, v) for p, v in decls) if layout is not None]
        if kept:
            out.append((ctx, kept))
    return out


def slots(rules):
    """{(context, paint longhand): value} in cascade order (later wins)."""
    out = {}
    for ctx, decls in rules:
        for p, v in decls:
            for longhand, value in split(p, v)[1]:
                out[(ctx, longhand)] = value
    return out


def root_color(theme_slots):
    """The color a theme sets on the root element (last html or :root rule)."""
    found = [v for (ctx, prop), v in theme_slots.items() if prop == "color" and len(ctx) == 1
             and {"html", ":root"} & {sel.strip() for sel in ctx[0].split(",")}]
    return found[-1] if found else None


def page_context(ctx):
    return bool(ctx) and ctx[0].startswith("@page")


def literal(value):
    """The color part of a slot value, without !important."""
    return value.removesuffix("!important").strip()


def image_size(name, data):
    """Everything about an image file that can affect its intrinsic size."""
    lower = name.lower()
    if lower.endswith(".svg"):
        m = re.search(rb"<svg\b[^>]*>", data)
        if not m:
            raise Refused(f"{name} is not an SVG document")
        attrs = dict(re.findall(rb'\b(width|height|viewBox)="([^"]*)"', m.group(0)))
        if set(attrs) != {b"width", b"height", b"viewBox"}:
            raise Refused(f"{name} lacks explicit width, height and viewBox")
        return ("svg", attrs[b"width"], attrs[b"height"], attrs[b"viewBox"])
    if lower.endswith(".png"):
        if data[:8] != b"\x89PNG\r\n\x1a\n" or data[12:16] != b"IHDR":
            raise Refused(f"{name} is not a PNG file")
        width, height = struct.unpack(">II", data[16:24])
        chunks, i = {}, 8
        while i + 8 <= len(data):
            length, kind = struct.unpack(">I4s", data[i:i + 8])
            if kind in (b"pHYs", b"eXIf"):
                chunks[kind] = data[i + 8:i + 8 + length]
            i += 12 + length
        return ("png", width, height, chunks.get(b"pHYs"), chunks.get(b"eXIf"))
    if lower.endswith((".jpg", ".jpeg")):
        if data[:2] != b"\xff\xd8":
            raise Refused(f"{name} is not a JPEG file")
        i = 2
        while i + 4 <= len(data):
            marker, length = data[i + 1], struct.unpack(">H", data[i + 2:i + 4])[0]
            if marker == 0xE1 and data[i + 4:i + 8] == b"Exif":
                raise Refused(f"{name} has EXIF data, which can change its intrinsic size")
            if 0xC0 <= marker <= 0xCF and marker not in (0xC4, 0xC8, 0xCC):
                height, width = struct.unpack(">HH", data[i + 5:i + 9])
                return ("jpeg", width, height)
            i += 2 + length
        raise Refused(f"{name} has no frame header")
    raise Refused(f"unsupported theme image format: {name}")


def image_map(html_a, html_b):
    """{primary src: derived src} where the two converted documents differ only in src values."""
    a, b = SRC.split(html_a), SRC.split(html_b)
    if len(a) != len(b):
        raise Refused("converted HTML differs beyond image sources")
    mapping = {}
    for i, (x, y) in enumerate(zip(a, b)):
        if i % 4 != 2:
            if x != y:
                raise Refused("converted HTML differs beyond image sources")
            continue
        if x != y:
            if mapping.get(x, y) != y:
                raise Refused(f"image {x} maps to both {mapping[x]} and {y}")
            if "://" in y or y.startswith(("/", "data:")) or ".." in y.split("/"):
                raise Refused(f"theme image {y} is not a relative path inside the publication")
            mapping[x] = y
    return mapping


def contract(primary, derived):
    """Check that two prepared theme directories share geometry; derive the transform.

    Returns the transform for the appearances hook; raises Refused with the reason.
    """
    a = substitute(parse((primary / "layout.css").read_text()))
    b = substitute(parse((derived / "layout.css").read_text()))
    pa, pb = projection(a), projection(b)
    if pa != pb:
        diff = next((x, y) for x, y in zip(pa + [None], pb + [None]) if x != y)
        raise Refused(f"layout-affecting styles differ: {diff[0]!r} != {diff[1]!r}")
    images = image_map((primary / "book.html").read_text(), (derived / "book.html").read_text())
    for old, new in images.items():
        if image_size(old, (primary / old).read_bytes()) != image_size(new, (derived / new).read_bytes()):
            raise Refused(f"theme images {old} and {new} differ in intrinsic size")
    if (primary / "targets.json").read_bytes() != (derived / "targets.json").read_bytes():
        raise Refused("print index targets differ")
    sa, sb = slots(a), slots(b)
    palette, page_set, residue = {}, [], {}
    for key in sorted(set(sa) | set(sb)):
        ctx, prop = key
        va, vb = sa.get(key), sb.get(key)
        if page_context(ctx) and prop == "color":
            # The page context inherits color from the root element: without an
            # @page color, Core writes the root color on the page and margin
            # boxes (run 50208476839 inventory, light theme).
            va, vb = va or root_color(sa), vb or root_color(sb)
        if va == vb:
            continue
        if page_context(ctx):
            if ctx != ("@page",) or prop not in PAGE_TARGETS:
                raise Refused(f"unsupported page-context paint {ctx} {prop}")
            if vb is not None and color(literal(vb)) is None:
                raise Refused(f"page paint {prop}: {vb!r} is not a color literal")
            page_set.append(dict(target=PAGE_TARGETS[prop], property=prop,
                                 value=None if vb is None else literal(vb)))
            if va is not None and color(literal(va)) is not None:
                residue[color(literal(va))] = literal(va)
            continue
        if va is None or vb is None:
            raise Refused(f"paint {prop} on {' '.join(ctx)} is set by one theme only")
        ca, cb = color(literal(va)), color(literal(vb))
        if ca is None or cb is None:
            raise Refused(f"paint {prop} on {' '.join(ctx)} is not a color literal")
        if ca in palette and color(palette[ca][1]) != cb:
            raise Refused(f"primary color {ca} maps to both {color(palette[ca][1])} and {cb}")
        palette[ca] = (literal(va), literal(vb))
    # A palette color also used by paint that does not change would be recolored.
    for key, va in sa.items():
        if sb.get(key) == va and color(literal(va)) in palette:
            raise Refused(f"color {color(literal(va))} is shared by an unchanged slot {key}")
    # Primary colors that the derived theme never uses must not survive.
    used = {color(literal(v)) for v in sb.values()} | {color(t) for _, t in palette.values()}
    residue.update({c: lit for c, (lit, _) in palette.items()})
    return dict(palette=sorted(palette.values()), pageSet=page_set, images=images,
                residue=sorted(lit for c, lit in residue.items() if c not in used),
                require_mapped=bool(palette))


# Synthetic color-only themes beyond the fixture's light and dark. Each covers
# one page-paint case: none (like light), background and color (like dark) and
# background only (the page color then comes from the root). "custom" uses
# root custom properties and a border shorthand color.
EXTRA_THEMES = {
    "sepia": "html, body { color: #3b2f22; background: #f4ecd8; }\na { color: #8a4b08; }\n"
             "pre { background: #e9dcc0; }\n",
    "ember": "@page { background: #2a1f1a; color: #f2e2c9; }\nhtml, body { color: #f2e2c9; background: #2a1f1a; }\n"
             "a { color: #f0a35e; }\npre { background: #3a2b23; }\n",
    "frost": "@page { background: #eef3f8; }\nhtml, body { color: #1d2b3a; background: #eef3f8; }\n"
             "a { color: #1f6fb2; }\npre { background: #dde7f0; }\n",
}
# Custom-property themes: the shared rules consume the variables; each theme
# only declares them. Used as an alternative fixture (--theme-style custom).
CUSTOM_RULES = ("html, body { color: var(--text); background: var(--canvas); }\na { color: var(--hyperlink); }\n"
                "pre { background: var(--code); border: 1px solid var(--rule); }\n")
CUSTOM_THEMES = {
    "light": dict(text="#17212b", canvas="#fff", hyperlink="#075c85", code="#eef2f5", rule="#9aa7b3", page=None),
    "dark": dict(text="#eef2f5", canvas="#18212a", hyperlink="#9bdaf7", code="#24313c", rule="#4b5a68", page="#18212a"),
    "sepia": dict(text="#3b2f22", canvas="#f4ecd8", hyperlink="#8a4b08", code="#e9dcc0", rule="#b9a27c", page=None),
    "ember": dict(text="#f2e2c9", canvas="#2a1f1a", hyperlink="#f0a35e", code="#3a2b23", rule="#6b5444",
                  page="#2a1f1a"),
    "frost": dict(text="#1d2b3a", canvas="#eef3f8", hyperlink="#1f6fb2", code="#dde7f0", rule="#8fa5ba",
                  page="#eef3f8"),
}
THEME_STROKE = {"light": "#1f5fbf", "dark": "#f0c050", "wide": "#1f5fbf", "sepia": "#8a4b08",
                "ember": "#f0a35e", "frost": "#1f6fb2"}


def custom_theme(theme):
    """A theme stylesheet that declares root custom properties only, plus @page paint."""
    v = CUSTOM_THEMES[theme]
    css = ":root { " + " ".join(f"--{k}: {v[k]};" for k in ("text", "canvas", "hyperlink", "code", "rule")) + " }\n"
    if v["page"]:
        css += f"@page {{ background: {v['page']}; color: var(--text); }}\n"
    return css + CUSTOM_RULES


def pulse_png(stroke):
    """A 180 by 40 RGBA PNG of the fixture's pulse path in the given color."""
    r, g, b = (int(stroke[i:i + 2], 16) for i in (1, 3, 5))
    segments = [(0, 32, 60, 32), (60, 8, 60, 32), (60, 8, 120, 8), (120, 8, 120, 32), (120, 32, 180, 32)]
    rows = bytearray()
    for y in range(40):
        rows.append(0)
        for x in range(180):
            cx, cy = x + 0.5, y + 0.5
            on = any(min(x0, x1) - 1.5 <= cx <= max(x0, x1) + 1.5 and min(y0, y1) - 1.5 <= cy <= max(y0, y1) + 1.5
                     for x0, y0, x1, y1 in segments)
            rows += bytes((r, g, b, 255)) if on else bytes(4)

    def chunk(kind, body):
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", zlib.crc32(kind + body))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 180, 40, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(bytes(rows), 9)) + chunk(b"IEND", b""))


# Role-based themes (renderer driver, derive "roles"): every theme has the
# same rules and only paint values differ. Together they reproduce the five
# patterns the value contract refuses: custom properties scoped to
# admonition blocks, a color inside -webkit-text-stroke, color-mix(),
# color-scheme with a numeric custom property consumed by a diagram, and
# colors that coincide in one theme ("frost") where the others keep them apart.
# Also patterns of real theme stylesheets: color custom properties defined
# once by color-mix() of color roles in a shared base stylesheet (ROLE_BASE)
# while each theme stylesheet defines the roles, @page and margin-box paint
# (through var() and as a literal), and (from appearances_acceptance.py)
# theme images whose sources start with "./" and a listing whose text looks
# like attributes, and list markers, ::before and ::after colored by a role
# (the renderer keeps ::marker paint in style rules, not inline styles).
# Contract reconciliations: sepia is written without
# insignificant whitespace, every theme declares an unconsumed
# --scheme-hint (dark themes also an unconsumed --dark-note), and only the
# dark themes declare an @page background-color rule.
ROLE_RULES = """:root {{ --text: {text}; --canvas: {canvas}; --hyperlink: {hyperlink}; --code: {code}; --heading-stroke: {stroke};
  --diagram-ink: {ink}; --diagram-weight: {weight}; color-scheme: {scheme}; --text-muted: {text_muted};
  --marker-ink: {marker_ink};
  /* Note: a hint for tools; nothing reads it. */ --scheme-hint: {scheme}; {inert}}}
@page {{
  @top-left {{ content: "Synthetic roles"; font: 8pt sans-serif; color: var(--text-muted); }}
  @bottom-center {{ color: {folio}; }}
  @bottom-right {{ content: "R"; font: 8pt sans-serif; color: var(--hyperlink); }} }}
html, body {{ color: var(--text); background: var(--canvas); }}
a {{ color: var(--hyperlink); }}
pre {{ background: var(--code); box-shadow: 0 1px 2px #33445566; }}
h1 {{ -webkit-text-stroke: 0.4px var(--heading-stroke); }}
tr:nth-child(even) td {{ background: color-mix(in srgb, var(--canvas) 85%, var(--text)); }}
.admonitionblock {{ --box-bg: {box_bg}; --box-rule: {box_rule}; background: var(--box-bg); border-left: 2pt solid var(--box-rule); }}
.diagram path {{ stroke: var(--diagram-ink); stroke-width: var(--diagram-weight); }}
ol li::marker {{ color: var(--marker-ink); }}
ul li::marker {{ color: var(--hyperlink); }}
.ulist li::before {{ content: "- "; color: var(--marker-ink); }}
.olist li::after {{ content: " *"; color: var(--heading-stroke); }}
{page_rule}"""
# The shared base stylesheet of the roles style, identical in every theme
# and linked before the theme's own stylesheet.
ROLE_BASE = """:root { --rule-line: color-mix(in srgb, var(--text-muted) 38%, var(--canvas));
  --rule-fill: color-mix(in srgb, var(--text-muted) 13%, var(--canvas)); }
td, th { border-bottom: 0.5pt solid var(--rule-line); }
th { background: var(--rule-fill); }
"""
ROLE_PALETTES = {
    "light": dict(text="#17212b", canvas="#ffffff", hyperlink="#075c85", code="#eef2f5", stroke="#0b3d5c",
                  ink="#1f5fbf", weight="1.5", scheme="light", box_bg="#eef3f8", box_rule="#9aa7b3",
                  text_muted="#5b6b7a", folio="#33414f",
                  inert="", page_rule="", marker_ink="#7b3fa0"),
    "dark": dict(text="#eef2f5", canvas="#18212a", hyperlink="#9bdaf7", code="#24313c", stroke="#9bdaf7",
                 ink="#f0c050", weight="1.5", scheme="dark", box_bg="#24313c", box_rule="#4b5a68",
                 text_muted="#a9b6c2", folio="#c8d3dc",
                 inert="--dark-note: #123456; ", page_rule="@page { background-color: #18212a; }\n", marker_ink="#d7a8ff"),
    "sepia": dict(text="#3b2f22", canvas="#f4ecd8", hyperlink="#8a4b08", code="#e9dcc0", stroke="#5a4632",
                  ink="#8a4b08", weight="2", scheme="light", box_bg="#efe3c8", box_rule="#b9a27c",
                  text_muted="#7a6650", folio="#5a4632",
                  inert="", page_rule="", marker_ink="#7a3b1a"),
    "ember": dict(text="#f2e2c9", canvas="#2a1f1a", hyperlink="#f0a35e", code="#3a2b23", stroke="#f0a35e",
                  ink="#f0a35e", weight="1.25", scheme="dark", box_bg="#3a2b23", box_rule="#6b5444",
                  text_muted="#c9b39a", folio="#f0a35e",
                  inert="--dark-note: #123456; ", page_rule="@page { background-color: #2a1f1a; }\n", marker_ink="#ffb27a"),
    # Collisions: one value for roles the other themes keep apart.
    "frost": dict(text="#1d2b3a", canvas="#eef3f8", hyperlink="#1d2b3a", code="#eef3f8", stroke="#1d2b3a",
                  ink="#1d2b3a", weight="1.5", scheme="light", box_bg="#eef3f8", box_rule="#1d2b3a",
                  text_muted="#1d2b3a", folio="#1d2b3a",
                  inert="", page_rule="", marker_ink="#1d2b3a"),
}
ROLE_ADOC = """
[NOTE]
====
Calibrate the channel before every session.
====

. First calibration step.
. Second calibration step.

* Alpha channel.
* Beta channel.

[source,go]
----
fmt.Printf("payload data=%v\\n", state)
probe := `data="ok\\n"`
// <img src="unshipped.png" srcset="unshipped.png 2x" poster="p.png">
----

++++
<svg class="diagram" xmlns="http://www.w3.org/2000/svg" width="120" height="30" viewBox="0 0 120 30"><path d="M0 25H40V5H80V25H120" fill="none"/></svg>
++++
"""


def role_theme(theme):
    """The role-based stylesheet of one theme (wide uses light's palette).

    Sepia is written without insignificant whitespace, which the role
    contract must not count as a structural difference.
    """
    css = ROLE_RULES.format(**ROLE_PALETTES["light" if theme == "wide" else theme])
    if theme == "sepia":
        css = re.sub(r"\s*([{};:,>])\s*", r"\1", css)
    return css
