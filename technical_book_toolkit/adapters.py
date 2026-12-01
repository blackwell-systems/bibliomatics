"""Language-neutral example adapter interface and built-in implementations."""
from dataclasses import dataclass
import os
import re
import subprocess
import sys


def argv(value, name, allow_empty=False):
    if not isinstance(value, list) or (not value and not allow_empty):
        raise ValueError(f"{name} must be an argv array")
    if any(not isinstance(x, str) or not x or "\x00" in x for x in value):
        raise ValueError(f"{name} contains invalid argument")
    return list(value)


def version_matches(actual, expected):
    """Match numeric version components; 3.1 never matches 3.14."""
    if not re.fullmatch(r"\d+\.\d+(?:\.\d+)?", expected):
        raise ValueError("expected version must be major.minor or major.minor.patch")
    return actual == expected or actual.startswith(expected + ".")


@dataclass(frozen=True)
class Adapter:
    """Subclass to construct argv and optionally check the runtime.

    The caller owns working-directory validation, timeouts, execution,
    output checks, diagnostics and policy. Adapters do not execute examples.
    """
    executable: str = ""
    version: str = ""

    def __post_init__(self):
        if not isinstance(self.executable, str) or "\x00" in self.executable:
            raise ValueError("invalid executable")
        if not isinstance(self.version, str):
            raise ValueError("version must be a string")
        if self.version:
            version_matches(self.version, self.version)

    def command(self, row):
        raise NotImplementedError

    def runtime_version(self, cwd):
        raise NotImplementedError

    def verify_runtime(self, cwd):
        if self.version:
            actual = self.runtime_version(cwd)
            if not version_matches(actual, self.version):
                raise ValueError(f"runtime version mismatch: expected {self.version}, got {actual}")

    def probe(self, args, cwd):
        result = subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=30, check=True)
        return result.stdout.strip()


class CommandAdapter(Adapter):
    """Arbitrary trusted argv, including languages without built-in support."""
    def __post_init__(self):
        super().__post_init__()
        if self.version or self.executable:
            raise ValueError("generic command adapter does not support executable/version configuration")

    def command(self, row):
        if "action" in row or "args" in row:
            raise ValueError("command adapter expects command, not action/args")
        return argv(row["command"], "command")

    def runtime_version(self, cwd):
        raise ValueError("generic command adapter does not probe runtime versions")


class GoAdapter(Adapter):
    def command(self, row):
        if "command" in row:
            raise ValueError("Go adapter expects action/args, not command")
        action = row.get("action", "run")
        if action not in ("run", "test"):
            raise ValueError(f"unsupported Go action: {action}")
        return [self.executable or "go", action, *argv(row.get("args"), "Go args")]

    def runtime_version(self, cwd):
        text = self.probe([self.executable or "go", "version"], cwd)
        match = re.search(r"\bgo(\d+\.\d+(?:\.\d+)?)(?=\s|$)", text)
        if not match:
            raise ValueError(f"unsupported Go version output: {text}")
        return match[1]


class PythonAdapter(Adapter):
    def command(self, row):
        if "command" in row:
            raise ValueError("Python adapter expects action/args, not command")
        action = row.get("action", "run")
        args = argv(row.get("args"), "Python args")
        exe = self.executable or sys.executable
        if action == "run":
            if args[0].startswith("-"):
                raise ValueError("Python run expects a script path")
            return [exe, *args]
        if action == "module":
            if not re.fullmatch(r"[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*", args[0]):
                raise ValueError("Python module expects a module name")
            return [exe, "-m", *args]
        raise ValueError(f"unsupported Python action: {action}")

    def runtime_version(self, cwd):
        text = self.probe([self.executable or sys.executable, "-c",
                           "import sys; print('.'.join(map(str, sys.version_info[:3])))"], cwd)
        if not re.fullmatch(r"\d+\.\d+\.\d+", text):
            raise ValueError(f"unsupported Python version output: {text}")
        return text


class NodeAdapter(Adapter):
    def command(self, row):
        if "command" in row:
            raise ValueError("Node adapter expects action/args, not command")
        action = row.get("action", "run")
        args = argv(row.get("args"), "Node args")
        exe = self.executable or "node"
        if action == "run":
            if args[0].startswith("-"):
                raise ValueError("Node run expects a script path")
            return [exe, *args]
        if action == "test":
            return [exe, "--test", *args]
        raise ValueError(f"unsupported Node action: {action}")

    def runtime_version(self, cwd):
        text = self.probe([self.executable or "node", "--version"], cwd)
        match = re.fullmatch(r"v(\d+\.\d+\.\d+)", text)
        if not match:
            raise ValueError(f"unsupported Node version output: {text}")
        return match[1]


class RustAdapter(Adapter):
    """Cargo-backed Rust examples; version checks the effective rustc."""
    def command(self, row):
        if "command" in row:
            raise ValueError("Rust adapter expects action/args, not command")
        action = row.get("action", "run")
        if action not in ("run", "test", "check"):
            raise ValueError(f"unsupported Cargo action: {action}")
        return [self.executable or "cargo", action, *argv(row.get("args", []), "Cargo args", allow_empty=True)]

    def runtime_version(self, cwd):
        # Honor a project-local rustup toolchain and a configured RUSTC.
        compiler = os.environ.get("RUSTC") or "rustc"
        text = self.probe([compiler, "--version"], cwd)
        match = re.match(r"rustc (\d+\.\d+\.\d+)(?:\s|$)", text)
        if not match:
            raise ValueError(f"unsupported rustc version output: {text}")
        return match[1]


BUILTINS = {"command": CommandAdapter, "go": GoAdapter, "python": PythonAdapter,
            "node": NodeAdapter, "rust": RustAdapter}


class LanguageRegistry:
    """Resolve configured language aliases to explicit adapter instances.

    Python API consumers may supply additional trusted adapter classes.
    No configuration-driven Python imports or network discovery occur.
    """
    def __init__(self, config, extensions=None):
        if not isinstance(config, dict):
            raise ValueError("languages must be an object")
        classes = dict(BUILTINS)
        for name, cls in (extensions or {}).items():
            if name in classes or not isinstance(cls, type) or not issubclass(cls, Adapter):
                raise ValueError(f"invalid adapter extension: {name}")
            classes[name] = cls
        self.languages = {}
        for name, row in config.items():
            if not isinstance(name, str) or not name or not isinstance(row, dict):
                raise ValueError("invalid language configuration")
            unknown = set(row) - {"adapter", "executable", "version"}
            if unknown:
                raise ValueError(f"unknown language configuration keys: {sorted(unknown)}")
            kind = row.get("adapter", name)
            if kind not in classes:
                raise ValueError(f"unknown adapter: {kind}")
            self.languages[name] = classes[kind](row.get("executable", ""), row.get("version", ""))

    def command(self, row):
        alias = row.get("language")
        if alias is None:
            adapter = CommandAdapter()
        elif alias in self.languages:
            adapter = self.languages[alias]
        else:
            raise ValueError(f"undeclared language: {alias}")
        return adapter, adapter.command(row)
