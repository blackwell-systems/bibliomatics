#!/usr/bin/env python3
"""Rasterize PDFs and compare page dimensions and RGB pixel differences."""
import argparse
import json
import math
import re
import subprocess
import sys
import tempfile
from pathlib import Path


def read_ppm(path):
    data = path.read_bytes()
    # Poppler emits binary P6 PPM. Consume header tokens, including comments.
    pos = 0
    def token():
        nonlocal pos
        while pos < len(data):
            if data[pos:pos+1].isspace():
                pos += 1
            elif data[pos:pos+1] == b"#":
                end = data.find(b"\n", pos)
                if end < 0:
                    raise ValueError("unterminated PPM comment")
                pos = end + 1
            else:
                break
        start = pos
        while pos < len(data) and not data[pos:pos+1].isspace():
            pos += 1
        return data[start:pos]
    if token() != b"P6":
        raise ValueError(f"expected P6 PPM: {path}")
    width, height, maximum = int(token()), int(token()), int(token())
    if width <= 0 or height <= 0 or maximum != 255:
        raise ValueError(f"unsupported PPM dimensions or depth: {path}")
    if not data[pos:pos+1].isspace():
        raise ValueError("missing PPM separator")
    pos += 2 if data[pos:pos+2] == b"\r\n" else 1
    pixels = data[pos:]
    if len(pixels) != width * height * 3:
        raise ValueError(f"bad PPM raster length: {path}")
    return width, height, pixels


def compare_pages(old, new, threshold=0):
    w, h, a = read_ppm(old)
    x, y, b = read_ppm(new)
    if (w, h) != (x, y):
        return {"reference_size": [w, h], "candidate_size": [x, y],
                "same_dimensions": False, "changed_fraction": 1.0}
    changed = 0
    for i in range(0, len(a), 3):
        if max(abs(a[i+j] - b[i+j]) for j in range(3)) > threshold:
            changed += 1
    return {"reference_size": [w, h], "candidate_size": [x, y],
            "same_dimensions": True, "changed_pixels": changed,
            "changed_fraction": changed / (w * h)}


def rasterize(pdf, directory, dpi):
    prefix = directory / "page"
    subprocess.run(["pdftoppm", "-r", str(dpi), str(pdf), str(prefix)],
                   check=True, capture_output=True)
    pages = sorted(directory.glob("page-*.ppm"),
                   key=lambda p: int(re.search(r"-(\d+)\.ppm$", p.name)[1]))
    if not pages:
        raise ValueError(f"no pages rasterized: {pdf}")
    return pages


def compare_pdfs(reference, candidate, dpi, threshold, allowed):
    with tempfile.TemporaryDirectory() as temp:
        a, b = Path(temp) / "reference", Path(temp) / "candidate"
        a.mkdir()
        b.mkdir()
        old, new = rasterize(reference, a, dpi), rasterize(candidate, b, dpi)
        report = {"reference_pages": len(old), "candidate_pages": len(new),
                  "dpi": dpi, "channel_threshold": threshold,
                  "allowed_changed_fraction": allowed, "pages": []}
        passed = len(old) == len(new)
        for index, (left, right) in enumerate(zip(old, new), 1):
            result = compare_pages(left, right, threshold)
            result["page"] = index
            result["passed"] = result["same_dimensions"] and result["changed_fraction"] <= allowed
            passed = passed and result["passed"]
            report["pages"].append(result)
        report["passed"] = passed
        return report


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("reference", type=Path)
    p.add_argument("candidate", type=Path)
    p.add_argument("--dpi", type=int, default=96)
    p.add_argument("--channel-threshold", type=int, default=0)
    p.add_argument("--allowed-changed-fraction", type=float, default=0)
    p.add_argument("--report", type=Path)
    args = p.parse_args()
    if not (36 <= args.dpi <= 300 and 0 <= args.channel_threshold <= 255
            and math.isfinite(args.allowed_changed_fraction)
            and 0 <= args.allowed_changed_fraction <= 1):
        p.error("invalid comparison tolerances")
    try:
        result = compare_pdfs(args.reference, args.candidate, args.dpi,
                              args.channel_threshold, args.allowed_changed_fraction)
        text = json.dumps(result, indent=2) + "\n"
        if args.report:
            args.report.parent.mkdir(parents=True, exist_ok=True)
            args.report.write_text(text)
        print(text, end="")
        return 0 if result["passed"] else 1
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print(f"visualcheck: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
