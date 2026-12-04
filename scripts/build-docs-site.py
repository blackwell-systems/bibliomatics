#!/usr/bin/env python3
"""Build a local Hugo preview from tracked Markdown at the checked-out commit.

The source Markdown stays authoritative. No deployment, network fetching,
dependency installation or repository writes are performed by this helper.
"""
import argparse
import json
import pathlib
import posixpath
import re
import shutil
import subprocess
import tempfile
from urllib.parse import quote, unquote, urlsplit

REPO = "https://github.com/blackwell-systems/bibliomatics"
LINK = re.compile(r"\]\(([^()\s]+)\)")
FENCE = re.compile(r"^\s*([`]{3,}|~{3,})")
ROOT_PAGES = {"README.md", "ROADMAP.md", "CONTRIBUTING.md", "SECURITY.md", "AGENTS.md", "HANDOFF.md", "CHANGELOG.md"}


def git(root, *args):
    return subprocess.check_output(["git", "-C", str(root), *args])


def is_page(path):
    return path in ROOT_PAGES or path == "mcp/README.md" or (
        path.endswith(".md") and (path.startswith("docs/") or path.startswith("examples/"))
    )


def route(path):
    if path == "README.md":
        return "/"
    if path.endswith("/README.md"):
        return "/" + path[:-len("README.md")].lower()
    return "/" + path[:-3].lower() + "/"


def content_path(path):
    if path == "README.md":
        return "_index.md"
    if path.endswith("/README.md"):
        return path[:-len("README.md")] + "_index.md"
    return path


def rewrite(body, source, routes, tracked, commit):
    result = []
    fence = None
    current = routes[source].lstrip("/") or "."
    for line in body.splitlines(keepends=True):
        found = FENCE.match(line)
        if found:
            marker = found.group(1)
            if fence is None:
                fence = marker
            elif marker[0] == fence[0] and len(marker) >= len(fence):
                fence = None
            result.append(line)
            continue
        if fence is not None or line.startswith(("    ", "\t")):
            result.append(line)
            continue

        def replace(match):
            value = match.group(1)
            url = urlsplit(value)
            if url.scheme or url.netloc or value.startswith(("/", "#")):
                return match.group(0)
            target = posixpath.normpath(posixpath.join(posixpath.dirname(source), unquote(url.path)))
            if target == ".." or target.startswith("../"):
                raise ValueError(f"relative link escapes repository: {source}: {value}")
            if target not in routes:
                index = posixpath.join(target, "README.md")
                if index in routes:
                    target = index
            suffix = ("?" + url.query if url.query else "") + ("#" + url.fragment if url.fragment else "")
            if target in routes:
                destination = posixpath.relpath(routes[target].lstrip("/") or ".", current) + "/"
                return "](" + destination + suffix + ")"
            if target in tracked:
                destination = f"{REPO}/blob/{commit}/{quote(target, safe='/')}"
            elif any(p.startswith(target.rstrip("/") + "/") for p in tracked):
                destination = f"{REPO}/tree/{commit}/{quote(target, safe='/')}"
            else:
                raise ValueError(f"unresolved link: {source}: {value}")
            return "](" + destination + suffix + ")"

        result.append(LINK.sub(replace, line))
    return "".join(result)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", default="build/docs-site")
    parser.add_argument("--base-url", default="http://localhost:1313/")
    args = parser.parse_args()
    root = pathlib.Path(__file__).resolve().parent.parent
    output = pathlib.Path(args.output).absolute()
    if output.exists() or output.is_symlink():
        raise SystemExit("Output directory must not exist; use a fresh destination.")
    base = urlsplit(args.base_url)
    if base.scheme not in {"http", "https"} or not base.netloc or base.query or base.fragment or not base.path.endswith("/"):
        raise SystemExit("Use an absolute HTTP(S) base URL ending in a slash.")
    commit = git(root, "rev-parse", "HEAD").decode().strip()
    tracked = set(git(root, "ls-tree", "-r", "--name-only", "-z", commit).decode().split("\0")) - {""}
    routes = {p: route(p) for p in sorted(tracked) if is_page(p)}
    # Section landing pages own the historical directory route. A flat
    # compatibility page with the same stem remains reachable at a distinct
    # URL; relative Markdown links are rewritten using this same route map.
    for source in routes:
        if source.endswith("/README.md") or source == "README.md":
            continue
        section = source[:-3] + "/README.md"
        if section in routes and routes[source] == routes[section]:
            routes[source] = routes[source].rstrip("/") + "-legacy/"
    if len(set(routes.values())) != len(routes):
        raise SystemExit("Duplicate documentation routes")
    hugo = shutil.which("hugo")
    if hugo is None:
        raise SystemExit("Hugo is required for this optional preview.")
    with tempfile.TemporaryDirectory(prefix="bibliomatics-docs-") as temp:
        stage = pathlib.Path(temp)
        shutil.copytree(root / "site", stage, dirs_exist_ok=True, ignore=shutil.ignore_patterns("README.md"))
        (stage / "data").mkdir()
        (stage / "data/build.json").write_text(json.dumps({"commit": commit}) + "\n", encoding="utf-8")
        for source, url in routes.items():
            body = git(root, "show", f"{commit}:{source}").decode("utf-8")
            heading = re.match(r"^# ([^\n]+)\n", body)
            title = heading.group(1) if heading else ("Bibliomatics" if source == "README.md" else pathlib.Path(source).stem)
            if heading:
                body = body[heading.end():].lstrip("\n")
            if source == "README.md":
                # GitHub-specific raw logo markup is not needed in the site.
                body = re.sub(r"^<h1[^>]*>[\s\S]*?</h1>\s*", "", body, count=1)
            body = rewrite(body, source, routes, tracked, commit)
            # Hugo also identifies pages by their content path, not just URL.
            staged_path = content_path(source)
            if url != route(source):
                staged_path = source[:-3] + "-legacy.md"
            dest = stage / "content" / staged_path
            dest.parent.mkdir(parents=True, exist_ok=True)
            frontmatter = json.dumps({"title": title, "url": url}, ensure_ascii=False)
            dest.write_text(frontmatter + "\n\n" + body, encoding="utf-8")
        subprocess.run([hugo, "version"], check=True)
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run([hugo, "--source", str(stage), "--destination", str(output),
                        "--baseURL", args.base_url], check=True)
    print(f"Built {len(routes)} canonical Markdown pages from {commit}: {output}")


if __name__ == "__main__":
    main()
