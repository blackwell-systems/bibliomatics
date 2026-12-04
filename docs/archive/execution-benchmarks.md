# Execution backend comparison (E4)

Status: first same-host smoke benchmark accepted (2026-12-03, workflow 47133101539).

The independent comparison workflow builds one reviewed parser image and imports its Docker archive into the private Podman VFS runtime. Docker 29-style manifest IDs and Podman config IDs are different identity domains. Run 47132165053 proved this: Docker ID matched the exported OCI manifest digest, Podman ID matched the exported config digest. The benchmark authenticates the archive config bytes, checks the Docker manifest digest and its config link when IDs differ, and compares both local runtime root filesystem diff-ID sequences with the archive. Each backend remains pinned to its own full immutable local ID. This is not a relaxation of execution identity checks or permission to substitute images.

One compiled binary runs three fresh foreground jobs per backend, Docker first and Podman after stopping Docker. The manuscript bytes, authenticated image content and parser document digests must match, and every run must produce a current verified receipt. Job and receipt digests differ by design. Record raw nanosecond monotonic run and result invocation times, local image IDs, rootfs evidence, architecture, Go version, host/kernel and runtime versions in the backend-benchmark artifact. Initialization, preflight, image provisioning and service launch are excluded.

These are supported-profile comparisons, not an engine microbenchmark. Docker uses the existing foreground profile and host daemon/storage driver; Podman uses VFS, boot-bound scope checks and the aggregate owner slice. Cache state is uncontrolled, order differs, and hosted CI introduces noise. No cold-start, concurrent throughput, peak memory/tasks, disk footprint or speed superiority claim is justified. No timing gate. Benchmark failures are reported separately from runtime security acceptance.

See [execution backends](../execution-backends.md), [operator jobs](../operator-jobs.md), and [Podman setup](../podman-operator-setup.md).

## Accepted baseline

[Workflow 47133101539](https://github.com/blackwell-systems/bibliomatics/actions/runs/47133101539) passed archive manifest/config authentication, runtime rootfs diff-ID equality and all six current parser receipts. The exact raw artifact is [15737631834](https://github.com/blackwell-systems/bibliomatics/actions/runs/47133101539/artifacts/15737631834).

| Backend | Run 1 (s) | Run 2 (s) | Run 3 (s) | Median run (s) | Median result (ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Docker | 4.959495292 | 0.425211173 | 0.437904492 | 0.437904492 | 3.660685 |
| Rootless Podman | 8.090356308 | 5.231893445 | 5.145051560 | 5.231893445 | 3.870684 |

Input SHA-256: 33d1d4571e7f432665f04e9720daa988c5358133d2b0b7a321f9de8e77a43cdc. Document SHA-256: 4de01670d17f54eaf71a52d8b82694c4887031d1e22a8763647beb28b54b3823. Both equal across all six jobs. Podman foreground latency was higher on this fixture; VFS and repeated scope verification are plausible contributors, not measured causal attribution. Do not generalize from three samples. Broader cold provisioning, resource attribution and throughput benchmarking remain future measurement work, not prerequisites for the already accepted foreground preview.
