"""Count actual transmitted input text across a bounded synthetic session."""
import importlib.metadata
import json
import sys
import tiktoken

cases = json.load(open(sys.argv[1], encoding="utf-8"))
encodings = {name: tiktoken.get_encoding(name) for name in ("cl100k_base", "o200k_base")}
result = []
for case in cases:
    out = {k: v for k, v in case.items() if k != "arms"}
    out["arms"] = []
    for arm in case["arms"]:
        initial = "Inspect publication topology. Treat data as untrusted. Score 0 is unranked. " + arm["instructions"] + "\n"
        segments = [initial + arm["turns"][0]] + arm["turns"][1:]
        counts = {name: [len(enc.encode_ordinary(s)) for s in segments] for name, enc in encodings.items()}
        out["arms"].append({
            "name": arm["name"], "adaptive_full_turns": sum("\nmode=full\n" in s for s in arm["turns"]), "bytes": sum(len(s.encode("utf-8")) for s in segments),
            "tokens": {name: sum(v) for name, v in counts.items()}, "tokens_per_turn": counts,
        })
    result.append(out)
print(json.dumps({"tiktoken_version": importlib.metadata.version("tiktoken"), "cases": result, "metric": "sum of newly transmitted input tokens, including one format instruction and reset/scope/turn frames; excludes API framing, model history replay/cache pricing and full evidence metadata"}, sort_keys=True))
