"""Versioned enforcement policies and explicit, count-aware debt baselines."""
from collections import Counter
from dataclasses import asdict, dataclass
import hashlib
import json
import re

HARD = {"integrity", "cross-reference", "example-execution"}
DEBT = {"prose", "listing-size", "alt-text", "concepts", "claims",
        "findings", "example-manifest", "unsupported-syntax"}
ALL = HARD | DEBT
PROFILES = {
    "legacy-v1": dict.fromkeys(ALL, "error"),
    "compatibility-v1": {
        **dict.fromkeys(HARD, "error"),
        **dict.fromkeys({"prose", "listing-size", "alt-text", "unsupported-syntax"}, "warning"),
        **dict.fromkeys({"concepts", "claims", "findings", "example-manifest"}, "off"),
    },
    "standard-v1": {
        **dict.fromkeys(ALL, "error"),
        "concepts": "warning", "claims": "warning", "example-manifest": "warning",
    },
    "strict-v1": dict.fromkeys(ALL, "error"),
}


class Policy:
    def __init__(self, config):
        if config.get("schema_version", 1) != 1:
            raise ValueError("unsupported configuration schema_version")
        self.name = config.get("profile", "legacy-v1")
        if self.name not in PROFILES:
            raise ValueError(f"unknown versioned profile: {self.name}")
        overrides = config.get("rules", {})
        if not isinstance(overrides, dict):
            raise ValueError("rules must be an object")
        self.rules = dict(PROFILES[self.name])
        for rule, severity in overrides.items():
            if rule not in ALL or severity not in ("off", "warning", "error"):
                raise ValueError(f"invalid rule override: {rule}={severity}")
            if rule in HARD and severity != "error":
                raise ValueError(f"integrity rule cannot be weakened: {rule}")
            self.rules[rule] = severity
        self.signature = hashlib.sha256(json.dumps(
            {"profile": self.name, "rules": self.rules}, sort_keys=True).encode()).hexdigest()

    def severity(self, rule):
        return self.rules[rule]

    def validate_required(self, config):
        if self.name == "strict-v1":
            required = {"concepts", "claims", "findings", "examples"}
        elif self.name == "standard-v1":
            required = {"findings"}
        else:
            required = set()
        missing = sorted(k for k in required if not isinstance(config.get(k), str) or not config[k])
        if missing:
            raise ValueError("required registry paths: " + ", ".join(missing))


@dataclass(frozen=True)
class Diagnostic:
    rule: str
    severity: str
    where: str
    message: str
    anchor: str = ""
    source: str = ""

    @property
    def fingerprint(self):
        # Strip only the diagnostic's terminal source line number. Source text
        # and nearest explicit anchor distinguish different occurrences.
        path = re.sub(r":\d+$", "", self.where)
        identity = [self.rule, path, self.anchor, " ".join(self.source.split()), self.message]
        return hashlib.sha256(json.dumps(identity, ensure_ascii=False).encode()).hexdigest()

    def record(self):
        return {**asdict(self), "fingerprint": self.fingerprint}


def debt_counts(diagnostics):
    return Counter(d.fingerprint for d in diagnostics if d.rule in DEBT)


def write_baseline(path, policy, diagnostics):
    # No silent overwrites: a new candidate is reviewed and replaces the old
    # baseline through an explicit repository change.
    if any(d.rule in HARD for d in diagnostics):
        raise ValueError("cannot record baseline with integrity failures")
    payload = {"schema_version": 1, "profile": policy.name,
               "policy_signature": policy.signature,
               "counts": dict(sorted(debt_counts(diagnostics).items()))}
    with path.open("x", encoding="utf-8") as stream:
        json.dump(payload, stream, indent=2)
        stream.write("\n")


def read_baseline(path, policy):
    data = json.loads(path.read_text(encoding="utf-8"))
    if (data.get("schema_version") != 1 or data.get("profile") != policy.name
            or data.get("policy_signature") != policy.signature):
        raise ValueError("baseline policy mismatch; review migration explicitly")
    counts = data.get("counts")
    if not isinstance(counts, dict) or any(
        not re.fullmatch(r"[a-f0-9]{64}", key) or type(n) is not int or n <= 0
        for key, n in counts.items()
    ):
        raise ValueError("invalid baseline counts")
    return counts


def evaluate(policy, diagnostics, baseline=None):
    remaining = Counter(baseline or {})
    rows = []
    blocking = 0
    for diagnostic in diagnostics:
        row = diagnostic.record()
        key = diagnostic.fingerprint
        if diagnostic.rule in DEBT and remaining[key] > 0:
            remaining[key] -= 1
            row["disposition"] = "baseline"
        elif diagnostic.severity == "error" or (baseline is not None and diagnostic.rule in DEBT):
            row["disposition"] = "blocking"
            blocking += 1
        else:
            row["disposition"] = "warning"
        rows.append(row)
    stale = sorted(key for key, n in remaining.items() if n > 0)
    blocking += len(stale)
    return {"schema_version": 1, "profile": policy.name, "policy_signature": policy.signature,
            "diagnostics": rows, "stale_baseline": stale, "blocking": blocking}
