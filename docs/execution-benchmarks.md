# Execution backend comparison (E4)

Status: same-host smoke benchmark candidate. No numbers have been accepted yet.

The independent comparison workflow builds one reviewed parser image and imports its Docker archive into the private Podman VFS runtime. Docker 29-style manifest IDs and Podman config IDs are different identity domains. Run 47132165053 proved this: Docker ID matched the exported OCI manifest digest, Podman ID matched the exported config digest. The benchmark authenticates the archive config bytes, checks the Docker manifest digest and its config link when IDs differ, and compares both local runtime root filesystem diff-ID sequences with the archive. Each backend remains pinned to its own full immutable local ID. This is not a relaxation of execution identity checks or permission to substitute images.

One compiled binary runs three fresh foreground jobs per backend, Docker first and Podman after stopping Docker. The manuscript bytes, authenticated image content and parser document digests must match, and every run must produce a current verified receipt. Job and receipt digests differ by design. Record raw nanosecond monotonic run and result invocation times, local image IDs, rootfs evidence, architecture, Go version, host/kernel and runtime versions in the backend-benchmark artifact. Initialization, preflight, image provisioning and service launch are excluded.

These are supported-profile comparisons, not an engine microbenchmark. Docker uses the existing foreground profile and host daemon/storage driver; Podman uses VFS, boot-bound scope checks and the aggregate owner slice. Cache state is uncontrolled, order differs, and hosted CI introduces noise. No cold-start, concurrent throughput, peak memory/tasks, disk footprint or speed superiority claim is justified. No timing gate. Benchmark failures are reported separately from runtime security acceptance.

See [execution backends](execution-backends.md), [operator jobs](operator-jobs.md), and [Podman setup](podman-operator-setup.md).
