# Execution backend comparison (E4)

Status: first same-host smoke benchmark candidate. No numbers have been accepted yet.

The disposable Podman workflow builds one reviewed parser image, imports it into the private VFS runtime, requires identical local image IDs, and builds one Bibliomatics executable. It runs three fresh foreground jobs on Docker before stopping its daemon and three on rootless Podman after the lifecycle checks, within the registered owner service. The input bytes are identical. Every run must succeed with a current receipt, and the six input and document digests must match. Job/receipt digests are intentionally not compared: they bind distinct runtime and attempt identities.

The measurements time the actual compiled jobs run and result invocations (monotonic wall time), including process startup, store open, staging, runtime operations, validation, cleanup and durable publication as applicable. Initialization, diagnostic preflight, image transfer/build and service launch are excluded. Raw nanosecond samples, image ID, architecture, Go version, host/kernel and runtime version information are retained as the backend-benchmark workflow artifact. Do not interpret the first sample as a cold-start measurement: both images and runtimes were previously provisioned, and cache state is uncontrolled.

These are supported-profile comparisons, not a controlled engine microbenchmark. Docker uses its existing foreground profile and host daemon/storage driver; Podman uses VFS, boot-bound scope observation and an aggregate owner slice. Runtime policy and execution order differ. Hosted CI noise, small sample size and cache warming limit inference. No absolute speed, RSS or resource superiority claims are justified. The test measures neither concurrent throughput nor peak aggregate memory/tasks, physical disk footprint, cold provisioning, nor failure-path latency. Those are subsequent E4 measurements. No acceptance decision uses a timing threshold.

See [execution backends](execution-backends.md), [operator jobs](operator-jobs.md), and [Podman setup](podman-operator-setup.md).
