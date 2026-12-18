"""The renderer's destination view law, for the PL3 view fidelity gate (public, synthetic).

The pinned Chrome writes a named destination's top as
``B - 0.75 * floor(t + o(k))`` points, where t is the target's top on its
page container (CSS px), k the 0-based page index in the printed document,
B the top of the document destination (the empty name) and
``o(k) = 2^(floor(log2(k * P)) - 21)`` px for ``k * P >= 4096`` (below
1/512 px otherwise), P the page pitch. The text is the CLI's real format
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


def offset(k, pitch):
    """o(k) in px (0 below 1/512 px, which never moves a lattice floor)."""
    x = k * pitch
    return Fraction(0) if x < 4096 else Fraction(2) ** (math.floor(math.log2(x)) - 21)


def pitches(height):
    """The viewer's paper pitch (@page height rounded up to whole points) and its page container height, CSS px."""
    return [math.ceil(height - 1e-4) * 4 / 3, round(height * 4 / 3, 3)]


def top(base, t, k, height):
    """The view top for a target at top t on page k; None when the pitch readings disagree."""
    t = Fraction(t)
    tops = {real(f32(f32(base) - f32(0.75 * math.floor(t + offset(k, p))))) for p in pitches(height)}
    return tops.pop() if len(tops) == 1 else None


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
