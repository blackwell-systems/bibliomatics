#!/usr/bin/env python3
"""Check generated HTML routes and internal ordinary links without networking."""
import argparse
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit


class Links(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.links = []

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if value and name in {"href", "src"}:
                self.links.append(value)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path)
    parser.add_argument("--base-url", required=True)
    args = parser.parse_args()
    base = urlsplit(args.base_url)
    for required in ("index.html", "docs/index.html", "docs/getting-started/quickstart/index.html", "docs/reference/cli/index.html", "examples/concept-dependencies/index.html", "mcp/index.html", "style.css"):
        if not (args.directory / required).is_file():
            raise SystemExit(f"Missing output: {required}")
    count = 0
    for page in sorted(args.directory.rglob("*.html")):
        relative = page.relative_to(args.directory).as_posix()
        route = relative[:-len("index.html")] if relative.endswith("index.html") else relative
        links = Links()
        links.feed(page.read_text(encoding="utf-8"))
        for link in links.links:
            if link.startswith("#"):
                continue
            destination = urlsplit(urljoin(args.base_url + route, link))
            if (destination.scheme, destination.netloc) != (base.scheme, base.netloc):
                continue
            if not destination.path.startswith(base.path):
                raise SystemExit(f"Link escapes base path: {relative}: {link}")
            target = args.directory / unquote(destination.path[len(base.path):])
            if target.is_dir():
                target = target / "index.html"
            if not target.is_file():
                raise SystemExit(f"Missing internal destination: {relative}: {link}")
            count += 1
    print(f"Verified {count} internal HTML destinations; anchors and external URLs are not certified.")


if __name__ == "__main__":
    main()
