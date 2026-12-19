"""The renderer's destination view law, for the PL3 view fidelity gate (public, synthetic).

The pinned Chrome writes a named destination's top as
``B - 0.75 * floor(t + o(k))`` points, where t is the target's top on its
page container (CSS px), k the 0-based page index in the printed document,
B the top of the document destination (the empty name) and o(k) the
per-page offset of ``driver.DestinationOffset``: on the page origin
``x = k * ceil(P)`` (P the paper height in CSS px, the tallest page rounded
up to whole points, rounded up to a whole px), 0 below 4096 px,
``2^(floor(log2(x)) - 21)`` px below 2^20 px and 255/512 or 256/512 px (by
the parity of ``floor(t) + k * (ceil(P) + 1)``) up to the page
whose end reaches 2^21 px; from that page on it is not a per-page constant
and ``units render`` refuses the destination. The text is the CLI's real format
(single precision, the shortest prefix of the upper rounding boundary;
``driver.FormatReal``). ``units render`` applies the same law in assembly
(internal/units/views.go); this independent copy checks it against every
monolithic control.
"""

import glob
import math
import os
import struct
import json
from fractions import Fraction


def f32(x):
    return struct.unpack("f", struct.pack("f", x))[0]


def real(v):
    """A PDF real as the CLI's post-processing writes it."""
    f = f32(v)
    if f == 0:
        return "0"
    neg, f = f < 0, abs(f)
    bits = struct.unpack("I", struct.pack("f", f))[0]
    exp, mant = (bits >> 23) & 0xFF, bits & 0x7FFFFF
    sig, e = (mant, -149) if exp == 0 else (mant | 0x800000, exp - 150)
    val, half = Fraction(sig) * Fraction(2) ** e, Fraction(2) ** (e - 1)
    upper = val + half
    lower = val - (half / 2 if (mant == 0 and exp > 1) else half)
    delta, k = upper - lower, 0
    while True:
        q = math.floor(upper * 10 ** k)
        if upper - Fraction(q, 10 ** k) < delta:
            s = str(q)
            if k:
                s = s.rjust(k + 1, "0")
                s = (s[:-k] + "." + s[-k:]).rstrip("0").rstrip(".")
                if s.startswith("0."):
                    s = s[1:]
            return ("-" if neg else "") + s
        k += 1


def offset(k, paper_pt, t):
    """o(k) in px for a target at top t (0 below 1/512 px), or None from the page whose end reaches 2^21 px."""
    pitch = math.ceil(paper_pt * 4 / 3 - 1e-9)
    x = k * pitch
    if x + pitch > 2 ** 21:
        return None
    if x < 4096:
        return Fraction(0)
    e = math.floor(math.log2(x))
    if e == 20:  # nearest whole px; an exact half goes up when this sum is odd
        return Fraction(255 + (math.floor(t) + k * (pitch + 1)) % 2, 512)
    return Fraction(2) ** (e - 21)


def paper(heights):
    """The paper the viewer prints on: the tallest page height rounded up to whole points."""
    return math.ceil(max(heights) - 1e-4)


def top(base, t, k, paper_pt):
    """The view top for a target at top t (CSS px) on page k; None where units refuse."""
    o = offset(k, paper_pt, t)
    if o is None:
        return None
    m = math.floor(Fraction(t) + o)
    return real(f32(f32(base) - f32(0.75 * m)))


def unit_targets(manifest):
    """{anchor: top} measured by the units build (its page maps), for anchors of the unit documents."""
    out = {}
    for u in manifest.get("units") or []:
        pdf = u["pdf"]
        maps = [pdf + ".pages.json"] if os.path.exists(pdf + ".pages.json") else \
            glob.glob(os.path.join(os.path.dirname(pdf), os.path.basename(pdf).split(".")[0] + "*.pages.json"))
        for path in maps:
            for row in json.load(open(path)).get("targets") or []:
                doc, anchor = _decode(row[0])
                if doc == u["name"]:
                    out[anchor] = row[2]
    return out


def _decode(idd):
    text = idd[len("viv-id-"):] if idd.startswith("viv-id-") else idd
    s, i = [], 0
    while i < len(text):
        if text[i] == ":" and i + 5 <= len(text):
            s.append(chr(int(text[i + 1:i + 5], 16)))
            i += 5
        else:
            s.append(text[i])
            i += 1
    url = "".join(s)
    if "#" not in url:
        return None, None
    doc, frag = url.split("#", 1)
    return doc.rsplit("/", 1)[-1], frag
