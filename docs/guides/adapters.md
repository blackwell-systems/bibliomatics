# Language adapters

The toolkit's implementation language is Go. The language taught by a book is independent. Registered examples can use one of the built-in adapters or a complete trusted argv command.

## Supported adapters

| Adapter | Actions | Default executable | Version probe |
| --- | --- | --- | --- |
| go | run, test | go | go version |
| python | run, module | python3 | Python version_info |
| node | run, test | node | node --version |
| rust | run, test, check | cargo | rustc --version |
| command | Explicit argv | Specified by example | None |

Only examples selecting Python require a Python runtime. No Python interpreter is required by the toolkit itself.

## Runtime configuration

Declare aliases in bookcheck.json:

```json
{
  "languages": {
    "go": {"adapter": "go", "version": "1.27"},
    "py": {"adapter": "python", "version": "3.12"},
    "js": {"adapter": "node"},
    "rust": {"adapter": "rust"},
    "custom": {"adapter": "command"}
  }
}
```

Native adapters may set an executable override and an expected major.minor or major.minor.patch version. A major.minor pin matches its patch releases; an explicit patch must match exactly for ordinary three-component runtime versions. Omitted versions are not checked. The Rust probe uses rustc, honoring RUSTC where supplied, and does not establish every possible Cargo compiler configuration.

## Example manifest

A registered Go example:

```json
{
  "id": "go-demo",
  "language": "go",
  "action": "run",
  "args": ["./examples/demo"],
  "sources": ["examples/demo/main.go"],
  "stdout": "examples/demo/out.txt"
}
```

Python run expects a script path; module expects a module name. Node run expects a script path; test uses Node's built-in test runner. Rust supports Cargo arguments such as --offline and --quiet. For other toolchains, use a generic command:

```json
{
  "id": "custom-demo",
  "sources": ["examples/custom/test.sh"],
  "command": ["sh", "examples/custom/test.sh"],
  "exit": 0
}
```

A command is an argv array, not a shell string. Generic commands cannot specify adapter action/args or runtime configuration. No shell is invoked implicitly, but explicitly registered shell commands still execute trusted code.

## Execution contract

The validator owns working-directory validation, timeout, exit code and golden-output checks. Runtime probes have a separate 30-second timeout. Example execution defaults to 60 seconds and may be configured up to 600 seconds; output is bounded to 16 MiB per stream. CRLF and LF are normalized when comparing golden stdout.

Execution is opt-in via `--run-examples`. This is not a sandbox for arbitrary code or process trees. Run trusted manifests in a controlled environment without unnecessary credentials.

Native tests verify command construction, version matching and execution behavior. CI runs a real Go example; the new [multi-language tutorial](../../examples/multi-language-book/README.md) adds Python and Node integration and deliberate output failures. Acceptance of the new fixture depends on its exact integrated run.

API inventory providers and runtime plugin discovery are separate future contracts. The generic adapter is the extension boundary for other tools today.
