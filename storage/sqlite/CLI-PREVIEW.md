# Experimental SQLite-enabled foreground operator

This separately built executable is a verified experimental preview, not a distributed release or a supported production backend selector. It deliberately exposes only the foreground jobs subcommands, reusing the standard CLI's argument parsing, authority checks, and manager lifecycle. The ordinary Bibliomatics binary remains standard-library-only and rejects SQLite stores.

Build on reviewed Linux with a C compiler:

```bash
cd storage/sqlite
CGO_ENABLED=1 go build -mod=readonly -tags sqlite_omit_load_extension -o ../../build/bibliomatics-sqlite ./cmd/bibliomatics-sqlite
```

Use the existing [operator guide](../../docs/operator-jobs.md) to prepare the reviewed parser image and explicit input allowlist. For this candidate, the store must be a new immediate child of a dedicated private ext4 mount, outside the manuscript and runtime storage. Only Docker is supported by this bounded candidate. The operator must explicitly pass `--state-provider sqlite` on **every** job action. There is no implicit provider selection, conversion, fallback, Podman preflight, MCP, Studio or remote authority.

The acceptance workflow builds both binaries, verifies dependency isolation, refuses omitted or invalid selection and wrong-provider opens, executes a real parser, reopens for exact replay, and compares the immutable result bytes. The mount-bound profile and this executable passed native SQLite/real executable acceptance 47158864791, packaging 47158864863 and MCP 47158864754; the controlled and rootless checks passed on the preceding execution source. Dependency/security/redistribution and broader operator review remain before public support. No release or deployment authorized.

A 128 MiB additional headroom check and the logical page ceiling are conservative diagnostics, not reservations or universal bounds. Never reuse an existing filesystem or unbounded experimental store in this profile. See [persistence roadmap](../../docs/persistence-roadmap.md).

## One-way offline migration candidate

Use `bibliomatics-sqlite migrate filesystem-to-sqlite` with the original Docker registration, `--store SOURCE --stage STAGE --destination STAGE.sqlite --confirm retire-filesystem-source`. The source must be quiescent, the stage and destination must be new, and the destination must be on a dedicated ext4 mount. Stop all source operators first. This is irreversible activation, not a backup. Preserve all three directories if interrupted; never retry, remove locks or recreate them. See [migration](../../docs/persistence-migration.md). CLI acceptance pending.

The restricted resume candidate permits `migrate resume-filesystem-to-sqlite` with the same paths and registration plus `--confirm activate-retired-sqlite-destination`, only when the source is already fully retired and the destination has no owner lock. Do not use it to retry other failure phases. An existing or ambiguous activation must be reviewed without removing any file. Native acceptance pending.
