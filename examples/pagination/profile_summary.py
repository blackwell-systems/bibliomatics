"""Summarize a V8 .cpuprofile: self and inclusive time per function.

Frames from bundled renderer scripts are mapped to their original source and
symbol through the package source maps when available. Research use only.
"""
import argparse
import json
from pathlib import Path

B64 = {c: i for i, c in enumerate("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/")}


def vlq(segment):
    values, shift, value = [], 0, 0
    for char in segment:
        digit = B64[char]
        value += (digit & 31) << shift
        if digit & 32:
            shift += 5
            continue
        values.append(-(value >> 1) if value & 1 else value >> 1)
        shift = value = 0
    return values


class SourceMap:
    """Map generated (line, column) to (source, line, name) for one bundle."""

    def __init__(self, data):
        self.sources, self.names, self.lines = data["sources"], data.get("names", []), []
        source = line = column = name = 0
        for text in data["mappings"].split(";"):
            generated, entries = 0, []
            for segment in filter(None, text.split(",")):
                fields = vlq(segment)
                generated += fields[0]
                if len(fields) >= 4:
                    source += fields[1]
                    line += fields[2]
                    column += fields[3]
                    entry = [generated, source, line, None]
                    if len(fields) >= 5:
                        name += fields[4]
                        entry[3] = name
                    entries.append(entry)
            self.lines.append(entries)

    def lookup(self, line, column):
        if not 0 <= line < len(self.lines):
            return None
        best = None
        for entry in self.lines[line]:
            if entry[0] > column:
                break
            best = entry
        if best is None:
            return None
        source = self.sources[best[1]].split("/src/")[-1].split("node_modules/")[-1]
        name = self.names[best[3]] if best[3] is not None else None
        return source, best[2] + 1, name


def load_maps(roots):
    maps = {}
    for root in roots:
        for path in Path(root).rglob("*.js.map"):
            try:
                maps[path.name[:-4]] = SourceMap(json.loads(path.read_text()))
            except (ValueError, KeyError):
                continue
    return maps


def summarize(profile, maps, top):
    nodes = {n["id"]: n for n in profile["nodes"]}
    parent = {c: n["id"] for n in profile["nodes"] for c in n.get("children", [])}
    labels = {}

    def label(node_id):
        if node_id in labels:
            return labels[node_id]
        frame = nodes[node_id]["callFrame"]
        name, url = frame["functionName"] or "(anonymous)", frame["url"]
        text = name if not url else f"{name} {url.rsplit('/', 1)[-1]}:{frame['lineNumber'] + 1}"
        mapped = maps.get(url.rsplit("/", 1)[-1]) if url else None
        if mapped:
            hit = mapped.lookup(frame["lineNumber"], frame["columnNumber"])
            if hit:
                text = f"{hit[2] or name} {hit[0]}:{hit[1]}"
        labels[node_id] = text
        return text

    deltas = profile["timeDeltas"]
    total = (profile["endTime"] - profile["startTime"]) / 1000
    self_ms, incl_ms = {}, {}
    for sample, delta in zip(profile["samples"], deltas):
        # timeDeltas[i] is the interval (microseconds) ending at sample i.
        per_sample = max(delta, 0) / 1000
        key = label(sample)
        self_ms[key] = self_ms.get(key, 0) + per_sample
        seen, node = set(), sample
        while node is not None:
            name = label(node)
            if name not in seen:
                seen.add(name)
                incl_ms[name] = incl_ms.get(name, 0) + per_sample
            node = parent.get(node)
    rank = lambda table: [dict(function=k, ms=round(v, 1), percent=round(100 * v / total, 2))
                          for k, v in sorted(table.items(), key=lambda kv: -kv[1])[:top]]
    return dict(profiled_ms=round(total, 1), samples=len(profile["samples"]),
                self=rank(self_ms), inclusive=rank(incl_ms))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("profile", type=Path)
    parser.add_argument("--maps", type=Path, action="append", default=[],
                        help="directory searched for *.js.map files (repeatable)")
    parser.add_argument("--top", type=int, default=40)
    args = parser.parse_args()
    result = summarize(json.loads(args.profile.read_text()), load_maps(args.maps), args.top)
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
