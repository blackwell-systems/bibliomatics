"""Versioned, format-independent structural document representation."""
from dataclasses import dataclass, field
from typing import Protocol
import json
from pathlib import Path

SCHEMA_VERSION = 1


@dataclass(frozen=True)
class Node:
    kind: str
    id: str | None = None
    title: str | None = None
    path: str | None = None
    line: int | None = None
    parent: int | None = None
    attributes: dict = field(default_factory=dict)


@dataclass(frozen=True)
class Document:
    format: str
    entry: str
    nodes: tuple[Node, ...]
    diagnostics: tuple[dict, ...] = ()

    @classmethod
    def load(cls, data):
        if data.get("schema_version") != SCHEMA_VERSION:
            raise ValueError("unsupported document schema")
        if not isinstance(data.get("format"), str) or not isinstance(data.get("entry"), str):
            raise ValueError("document format and entry required")
        nodes = []
        for index, raw in enumerate(data["nodes"]):
            node = Node(**raw)
            if not isinstance(node.kind, str) or not node.kind:
                raise ValueError(f"node {index}: kind required")
            for value in (node.id, node.title, node.path):
                if value is not None and not isinstance(value, str):
                    raise ValueError(f"node {index}: invalid text field")
            if node.line is not None and (type(node.line) is not int or node.line < 1):
                raise ValueError(f"node {index}: invalid source line")
            if node.parent is not None and (type(node.parent) is not int or not 0 <= node.parent < index):
                raise ValueError(f"node {index}: invalid parent")
            if not isinstance(node.attributes, dict):
                raise ValueError(f"node {index}: attributes must be an object")
            nodes.append(node)
        diagnostics = data.get("diagnostics", [])
        if not isinstance(diagnostics, list) or any(
            not isinstance(d, dict) or not isinstance(d.get("message"), str)
            or d.get("severity") not in {"DEBUG", "INFO", "WARN", "ERROR", "FATAL"}
            for d in diagnostics
        ):
            raise ValueError("invalid parser diagnostics")
        return cls(data["format"], data["entry"], tuple(nodes), tuple(diagnostics))

    @property
    def anchors(self):
        return {n.id for n in self.nodes if n.id}

    def findings(self):
        result = []
        seen = set()
        for n in self.nodes:
            location = f"{n.path or self.entry}:{n.line or '?'}"
            if n.id and n.id in seen:
                result.append(f"{location}: duplicate document ID {n.id}")
            if n.id:
                seen.add(n.id)
            if n.kind == "image" and not str(n.attributes.get("alt") or "").strip():
                result.append(f"{location}: missing image alt text")
        for d in self.diagnostics:
            if d["severity"] in ("WARN", "ERROR", "FATAL"):
                result.append(f'parser {d["severity"]}: {d["message"]}')
        return result


class DocumentAdapter(Protocol):
    """Format adapters return the same structural model, not rendered prose."""
    def parse(self, entry: Path) -> Document: ...


def read_document(path):
    return Document.load(json.loads(Path(path).read_text(encoding="utf-8")))
