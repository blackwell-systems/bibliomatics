# Language adapters

Examples may use a trusted command array. No language declaration is necessary for generic commands.

Configure one or more language aliases in bookcheck.json:

    "languages": {
      "go": {"adapter": "go", "version": "1.27"},
      "python": {"adapter": "python", "version": "3.12"},
      "shell": {"adapter": "command"}
    }

A manifest row may use language, action and args instead of command:

    {"id":"go-demo","language":"go","action":"run","args":["./examples/demo"],"sources":["examples/demo/main.go"],"stdout":"examples/demo/out.txt"}

Go supports run and test. Python supports run (script path and arguments) and module (module name and arguments); e.g. module with ["unittest", "discover"]. Generic command accepts a complete argv array and remains available for any language or tool. Native adapters may set an executable override and an expected major.minor or major.minor.patch runtime version, checked in the example working directory immediately before execution. Omitted versions are not checked. This verifies the effective runtime, not the full dependency graph or compiler configuration.

Adapters construct argv, not shell strings. The existing validator owns timeout, expected exit code, golden output comparison and policy. These are trusted commands, not a sandbox: do not execute untrusted manifests or run them with secrets. Runtime probes have a separate 30-second limit.

There is no runtime plugin discovery or dynamic module loading. To integrate a language not yet supported natively, use the generic command adapter with the language's existing compiler, test runner or validation script. API inventory providers and external CLI plugin discovery are separate future contracts; Go-specific inventory remains in the book repository.

The adapter test suite exercises both actual Go and Python programs when runtimes are installed, as well as generic commands, version matching and alias resolution.

Node.js (`node`) supports run and test using Node's built-in runtime and test runner. Rust (`rust`) supports Cargo run, test and check. Optional Rust runtime checks probe rustc in the same working directory (honoring RUSTC if set); this does not establish the compiler chosen by every possible Cargo config. Other Cargo flags can be passed explicitly, such as --offline. TypeScript compilation is still a generic command, not native type checking. These adapters do not provide language-native public API inventories.
