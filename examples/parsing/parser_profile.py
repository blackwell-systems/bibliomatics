"""Profile the existing Asciidoctor parser path for #52 NP0.

Run from a clean repository checkout with trusted, preinstalled tools: Ruby
with Asciidoctor 2.0.23, Docker with a local parser image, and a built
bibliomatics binary. See README.md. Nothing is installed or pulled here.
"""
import argparse
import itertools
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import time

import corpus
import probe
import summary

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
ASCIIDOCTOR_VERSION = "2.0.23"
FLOORS = ("floor-ruby", "floor-asciidoctor-require", "floor-asciidoctor-version",
          "floor-container", "floor-container-asciidoctor", "floor-exec")
STAGES = ("convert-html", "convert-print-index", "extract-host-plain", "extract-host",
          "extract-container", "extract-exec", "parse", "document", "lint", "references",
          "dependencies", "check", "check-fill", "check-reuse", "dependencies-reuse")
# Exit statuses that still mean the measured work completed. check exits 1
# when it reports blocking findings; its report records the count.
ACCEPT = {"check": (0, 1), "check-fill": (0, 1), "check-reuse": (0, 1)}
# Parse snapshot reuse (#49 P1): the fill run parses and stores, the reuse
# runs must reuse the stored snapshot without parsing.
SNAPSHOT_STAGES = {"check-fill": "parse-on-miss", "check-reuse": "require"}
REQUIRE_LIBRARY = "require 'asciidoctor'"


def save(path, data):
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(data, indent=2, sort_keys=True) + "\n")
    tmp.replace(path)


def output(*argv):
    return subprocess.run([str(a) for a in argv], check=True, capture_output=True, text=True).stdout.strip()


class Profiler:
    def __init__(self, args):
        self.args = args
        self.out = args.out
        self.profile = self.out / "profile"
        self.fixtures = self.out / "fixtures"
        self.scratch = self.out / "scratch"
        self.uid, self.gid = os.getuid(), os.getgid()
        self.counter = itertools.count()
        self.warm = None
        self.report = {"schema_version": 1, "passed": False, "cache": "none", "fixtures": [],
                       "stages": [], "reuse": [], "checks": {}, "options": {
                           "scales": args.scales, "variants": args.variants,
                           "repetitions": args.repetitions, "reuse_iterations": args.reuse_iterations,
                           "drop_caches": args.drop_caches, "timeout_seconds": args.timeout}}

    # Paths in the report are relative to the output or repository root.
    def redact(self, value):
        text = str(value)
        for path, label in ((self.out, "$OUT"), (ROOT, "$REPO"), (Path.home(), "~")):
            text = text.replace(str(path), label)
        return text

    def save(self):
        save(self.out / "report.json", self.report)

    def drop_caches(self):
        """Flush and drop the Linux page cache so the next stage starts cold."""
        subprocess.run(["sync"], check=True)
        subprocess.run(["sudo", "-n", "sh", "-c", "echo 3 > /proc/sys/vm/drop_caches"], check=True)

    def remove(self, name):
        subprocess.run([self.args.docker, "rm", "-f", name], stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL, timeout=60)

    def container(self, mounts, args):
        name = f"np0-{os.getpid()}-{next(self.counter)}"
        argv = probe.container_run(self.args.docker, self.args.image, self.uid, self.gid,
                                   mounts=mounts, args=args, name=name)
        return argv, name

    def stage(self, name, ordinal, fixture, argv, cwd=None, env=None, stdout=False, outputs=(), container=None):
        group = "reuse" if ordinal is None else f"run{ordinal}"
        directory = self.out / "runs" / group / (fixture or "host")
        directory.mkdir(parents=True, exist_ok=True)
        cold = bool(self.args.drop_caches and ordinal == 0)
        if cold:
            self.drop_caches()
        out_file = directory / f"{name}.out" if stdout else None
        err_file = directory / f"{name}.err"
        result = probe.run(argv, cwd=cwd, env=env, stdout=out_file, stderr=err_file,
                           timeout=self.args.timeout,
                           on_timeout=(lambda: self.remove(container)) if container else None)
        record = {"stage": name, "fixture": fixture, "ordinal": ordinal,
                  "start": "cold" if cold else {0: "first", None: "reuse"}.get(ordinal, "repeat"),
                  "argv": [self.redact(a) for a in argv], **result}
        record["cpu_seconds"] = result["cpu_user"] + result["cpu_system"]
        record["ok"] = result["returncode"] in ACCEPT.get(name, (0,)) and not result["timed_out"]
        text = err_file.read_text(errors="replace")
        timings = probe.parse_timings(text)
        if timings:
            record["timings"] = timings
        profile = probe.parse_profile(text)
        if profile:
            record["profile"] = profile
            record["phases"] = probe.phases(profile)
        if not record["ok"] or name.startswith("check"):
            record["stderr_tail"] = self.redact(text[-4000:])
        files = {}
        for path in ([out_file] if out_file else []) + list(outputs):
            if path.is_file():
                files[path.name] = {"bytes": path.stat().st_size, "sha256": probe.sha256(path)}
        record["outputs"] = files
        self.report["stages"].append(record)
        self.save()
        print(f"{group} {fixture or 'host'} {name}: {result['seconds']:.3f}s"
              + ("" if record["ok"] else f" FAILED ({result['returncode']})"), flush=True)
        return record

    def identity(self):
        a = self.args
        host_asciidoctor = output(a.asciidoctor, "--version").splitlines()[0]
        image_argv = probe.container_run(a.docker, a.image, self.uid, self.gid,
                                         args=["-e", "require 'asciidoctor'; print RUBY_DESCRIPTION, %(\\n), Asciidoctor::VERSION"])
        image_ruby, image_asciidoctor = output(*image_argv).splitlines()
        host_lib = output(a.ruby, "-e", "require 'asciidoctor'; print Asciidoctor::VERSION")
        if host_lib != ASCIIDOCTOR_VERSION or image_asciidoctor != ASCIIDOCTOR_VERSION:
            raise RuntimeError(f"expected Asciidoctor {ASCIIDOCTOR_VERSION}: host {host_lib}, image {image_asciidoctor}")
        cpu = None
        if Path("/proc/cpuinfo").is_file():
            cpu = next((line.split(":", 1)[1].strip() for line in Path("/proc/cpuinfo").read_text().splitlines()
                        if line.startswith("model name")), None)
        harness = {p.name: probe.sha256(p) for p in sorted(HERE.iterdir()) if p.suffix in (".py", ".rb")}
        return {
            "revision": output("git", "-C", ROOT, "rev-parse", "HEAD"),
            "dirty": bool(output("git", "-C", ROOT, "status", "--porcelain")),
            "platform": platform.platform(), "python": platform.python_version(),
            "cpu_model": cpu, "cores": os.cpu_count(),
            "physical_bytes": os.sysconf("SC_PAGE_SIZE") * os.sysconf("SC_PHYS_PAGES"),
            "runner_image": os.getenv("ImageOS"), "runner_image_version": os.getenv("ImageVersion"),
            "go": output("go", "version") if shutil.which("go") else None,
            "tool_sha256": probe.sha256(a.tool),
            "host_ruby": output(a.ruby, "--version"), "host_asciidoctor": host_asciidoctor,
            "docker_server": output(a.docker, "version", "--format", "{{.Server.Version}}"),
            "docker_cgroup": output(a.docker, "info", "--format", "{{.CgroupVersion}}"),
            "image": a.image, "image_id": output(a.docker, "image", "inspect", "--format", "{{.Id}}", a.image),
            "image_ruby": image_ruby, "image_asciidoctor": image_asciidoctor,
            "extractor_sha256": probe.sha256(self.profile / "asciidoc_ast.rb"),
            "print_index_sha256": probe.sha256(self.profile / "print_index.rb"),
            "pagination_fixture_sha256": probe.sha256(corpus.PAGINATION),
            "harness_sha256": harness,
        }

    def prepare(self):
        a = self.args
        subprocess.run([a.tool, "assets", "--dir", self.profile], check=True)
        for name in ("hooks.rb", "reuse.rb"):
            shutil.copy2(HERE / name, self.profile / name)
        self.scratch.mkdir()
        self.report["identity"] = self.identity()
        for scale in a.scales:
            for variant in a.variants:
                fx = corpus.write(self.fixtures / f"{variant}-{scale}", scale, variant)
                corpus.age(self.fixtures / fx["name"])
                self.report["fixtures"].append(fx)
        self.save()

    def start_warm(self):
        name = f"np0-warm-{os.getpid()}"
        argv = probe.container_run(self.args.docker, self.args.image, self.uid, self.gid,
                                   mounts=[(self.fixtures, "/fixtures", True), (self.profile, "/profile", True)],
                                   entrypoint="sleep", args=["infinity"], name=name, detach=True)
        self.warm = name  # removed in run() even if the start fails
        record = self.stage("warm-container-start", 0, None, argv, container=name)
        if not record["ok"]:
            raise RuntimeError("warm container did not start")

    def floors(self, ordinal):
        a = self.args
        self.stage("floor-ruby", ordinal, None, [a.ruby, "-e", ""])
        self.stage("floor-asciidoctor-require", ordinal, None, [a.ruby, "-e", REQUIRE_LIBRARY])
        self.stage("floor-asciidoctor-version", ordinal, None, [a.asciidoctor, "--version"], stdout=True)
        argv, name = self.container((), ["-e", ""])
        self.stage("floor-container", ordinal, None, argv, container=name)
        argv, name = self.container((), ["-e", REQUIRE_LIBRARY])
        self.stage("floor-container-asciidoctor", ordinal, None, argv, container=name)
        self.stage("floor-exec", ordinal, None, [a.docker, "exec", self.warm, "ruby", "-e", ""])

    def fixture(self, ordinal, fx):
        a, name = self.args, fx["name"]
        root = self.fixtures / name
        rd = self.out / "runs" / f"run{ordinal}" / name
        rd.mkdir(parents=True, exist_ok=True)
        entry = corpus.ENTRY
        self.stage("convert-html", ordinal, name,
                   [a.asciidoctor, "--timings", "--failure-level", "WARN", "-o", rd / "book.html", entry],
                   cwd=root, outputs=[rd / "book.html"])
        # The print index writes its sidecar exclusively; each run has its own path.
        env = dict(os.environ, BOOKTOOL_PRINT_INDEX_TARGETS=str(rd / "targets.json"))
        self.stage("convert-print-index", ordinal, name,
                   [a.asciidoctor, "--timings", "--failure-level", "WARN", "-r", self.profile / "print_index.rb",
                    "-o", rd / "book-index.html", entry], cwd=root, env=env,
                   outputs=[rd / "book-index.html", rd / "targets.json"])
        self.stage("extract-host-plain", ordinal, name,
                   [a.ruby, self.profile / "asciidoc_ast.rb", root, entry], stdout=True)
        self.stage("extract-host", ordinal, name,
                   [a.ruby, "-r", self.profile / "hooks.rb", self.profile / "asciidoc_ast.rb", root, entry], stdout=True)
        argv, cname = self.container([(root, "/book", True), (self.profile, "/profile", True)],
                                     ["-r", "/profile/hooks.rb", "/profile/asciidoc_ast.rb", "/book", entry])
        self.stage("extract-container", ordinal, name, argv, stdout=True, container=cname)
        self.stage("extract-exec", ordinal, name,
                   [a.docker, "exec", self.warm, "ruby", "-r", "/profile/hooks.rb", "/profile/asciidoc_ast.rb",
                    f"/fixtures/{name}", entry], stdout=True)
        env = dict(os.environ, BIBLIOMATICS_PARSER_TMPDIR=str(self.scratch))
        snapshot = rd / "parse.json"
        self.stage("parse", ordinal, name,
                   [a.tool, "parse", "--root", root, "--entry", entry, "--image", a.image, "--output", snapshot],
                   env=env, outputs=[snapshot])
        if snapshot.is_file():
            self.stage("document", ordinal, name,
                       [a.tool, "document", "--input", snapshot, "--report", rd / "document.json"],
                       stdout=True, outputs=[rd / "document.json"])
            self.stage("lint", ordinal, name,
                       [a.tool, "lint", "--document", snapshot, "--report", rd / "lint.json"],
                       stdout=True, outputs=[rd / "lint.json"])
            self.stage("references", ordinal, name,
                       [a.tool, "references", "--input", snapshot, "--report", rd / "references.json"],
                       stdout=True, outputs=[rd / "references.json"])
        self.stage("dependencies", ordinal, name,
                   [a.tool, "dependencies", "--root", root, "--entry", entry, "--parser-image", a.image, "--manifest"],
                   env=env, stdout=True)
        self.check_stage("check", ordinal, name, root, rd, env, [])
        # A fresh snapshot directory per fixture and repetition: one parse
        # fills it, then check and dependencies must reuse it.
        cache = self.out / "snapshots" / f"run{ordinal}" / name
        for stage, policy in SNAPSHOT_STAGES.items():
            self.check_stage(stage, ordinal, name, root, rd, env,
                             ["--snapshot-cache", cache, "--snapshot-policy", policy])
        self.stage("dependencies-reuse", ordinal, name,
                   [a.tool, "dependencies", "--root", root, "--entry", entry, "--parser-image", a.image, "--manifest",
                    "--snapshot-cache", cache, "--snapshot-policy", "require"], env=env, stdout=True)
        shutil.rmtree(cache, ignore_errors=True)
        if ordinal > 0:
            self.prune(rd)

    def check_stage(self, stage, ordinal, name, root, rd, env, extra):
        a = self.args
        report = rd / f"{stage}.json"
        record = self.stage(stage, ordinal, name,
                            [a.tool, "check", "--root", root, "--parser-image", a.image, "--report", report, *extra],
                            env=env, outputs=[report])
        result = summary.load_json(report)
        if result is not None:
            record["blocking"] = result.get("blocking")
            if "snapshots" in result:
                record["snapshots"] = [{k: u.get(k) for k in ("entry", "source", "stored", "reason")}
                                       for u in result["snapshots"]]
            # check also exits 1 when the manuscript could not be parsed.
            if (result.get("check_scope") or {}).get("manuscript_unavailable"):
                record["ok"] = False
                record["manuscript_unavailable"] = True
        elif record["ok"]:
            record["ok"] = False
        self.save()

    def prune(self, directory, limit=1 << 20):
        """Drop large repeat outputs after hashing; run0 keeps every file."""
        for path in directory.iterdir():
            if path.is_file() and path.stat().st_size > limit and path.suffix != ".err":
                path.unlink()

    def reuse(self):
        """One long-lived process per baseline, every fixture, N iterations."""
        a, n = self.args, str(self.args.reuse_iterations)
        host_pairs, container_pairs = [], []
        for fx in self.report["fixtures"]:
            host_pairs += [self.fixtures / fx["name"], corpus.ENTRY]
            container_pairs += [f"/fixtures/{fx['name']}", corpus.ENTRY]
        runs = [
            ("reuse-api-host", [a.ruby, self.profile / "reuse.rb", "api", n, *host_pairs], None),
            ("reuse-fork-host", [a.ruby, self.profile / "reuse.rb", "fork", n, self.profile / "asciidoc_ast.rb",
                                 *host_pairs], None),
        ]
        argv, cname = self.container([(self.fixtures, "/fixtures", True), (self.profile, "/profile", True)],
                                     ["/profile/reuse.rb", "fork", n, "/profile/asciidoc_ast.rb", *container_pairs])
        runs.append(("reuse-fork-container", argv, cname))
        for name, argv, cname in runs:
            self.report["reuse"].append(name)
            record = self.stage(name, None, None, argv, stdout=True, container=cname)
            data = summary.load_json(self.out / "runs" / "reuse" / "host" / f"{name}.out")
            if not record["ok"]:
                continue
            if data is None:
                record["ok"] = False
            else:
                for item in data["results"]:
                    item["fixture"] = Path(item.pop("root")).name
                    if "profile" in item:
                        item["phases"] = probe.phases(item["profile"])
                record["result"] = data
            self.save()

    def run(self):
        self.prepare()
        try:
            self.start_warm()
            for ordinal in range(self.args.repetitions):
                self.floors(ordinal)
                for fx in self.report["fixtures"]:
                    self.fixture(ordinal, fx)
        finally:
            if self.warm:
                self.remove(self.warm)
        if self.args.reuse_iterations:
            self.reuse()
        self.report["checks"] = summary.checks(self.report, self.out)
        summary.block_counts(self.report, self.out)
        self.report["summary"] = summary.summarize(self.report)
        failed = [f"{s['fixture'] or 'host'}/{s['stage']}/{s['start']}:{s['ordinal']}" for s in self.report["stages"] if not s["ok"]]
        self.report["failed_stages"] = failed
        self.report["passed"] = not failed and all(c["passed"] for c in self.report["checks"].values())
        self.save()
        (self.out / "summary.md").write_text(summary.markdown(self.report))
        return self.report["passed"]


def csv(kind, allowed):
    def convert(text):
        items = [kind(x) for x in text.split(",") if x]
        bad = [x for x in items if x not in allowed]
        if not items or bad or len(set(items)) != len(items):
            raise argparse.ArgumentTypeError(f"choose distinct values from {allowed}")
        return items
    return convert


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--tool", type=Path, required=True, help="built bibliomatics binary")
    parser.add_argument("--image", required=True, help="trusted local parser image (never pulled)")
    parser.add_argument("--out", type=Path, required=True, help="new output directory")
    parser.add_argument("--scales", type=csv(int, corpus.scales()), default=[16, 100])
    parser.add_argument("--variants", type=csv(str, corpus.VARIANTS), default=list(corpus.VARIANTS))
    parser.add_argument("--repetitions", type=int, choices=range(1, 11), default=3)
    parser.add_argument("--reuse-iterations", type=int, choices=range(0, 21), default=5)
    parser.add_argument("--drop-caches", action="store_true",
                        help="drop the Linux page cache (sudo -n) before every first-run stage")
    parser.add_argument("--timeout", type=int, default=1800, help="per-command seconds")
    parser.add_argument("--ruby", default="ruby")
    parser.add_argument("--asciidoctor", default="asciidoctor")
    parser.add_argument("--docker", default="docker")
    args = parser.parse_args(argv)
    args.tool = args.tool.resolve(strict=True)
    args.out = args.out.resolve()
    args.out.mkdir(parents=True)
    started = time.monotonic()
    profiler = Profiler(args)
    try:
        passed = profiler.run()
    finally:
        profiler.report["harness_seconds"] = time.monotonic() - started
        profiler.save()
    print("passed" if passed else "FAILED: see report.json failed_stages and checks", flush=True)
    return 0 if passed else 1


if __name__ == "__main__":
    sys.exit(main())
