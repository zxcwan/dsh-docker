#!/usr/bin/env python3
"""Check that the Node version baked into the image satisfies the dsh engines field.

dsh publishes `engines.node` (e.g. `>=24.9.0` for 0.2.2, `^24.22.3 || >=26.13.1`
for 0.2.3+). npm only *warns* (EBADENGINE) on a mismatch, so an image that is
built with too old a Node stays green here and blows up later at runtime. This
script turns that into an explicit red check before the 20-minute build.

Usage:
  check-node-engine.py <packument.json> <dsh-version> [node-version]

When <node-version> is omitted it is read from the Dockerfile's
`ARG NVM_NODE_VERSION=` (single source of truth for the image).
"""

import json
import os
import re
import sys

DOCKERFILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "Dockerfile")


def parse(version):
    """Parse a version into a comparable tuple of ints (missing parts are 0)."""
    parts = [int(p) for p in re.findall(r"\d+", str(version))[:3]]
    while len(parts) < 3:
        parts.append(0)
    return tuple(parts)


def compare(a, b):
    pa, pb = parse(a), parse(b)
    return (pa > pb) - (pa < pb)


def satisfies_one(version, comparator):
    """Evaluate one comparator token such as `>=24.22.3`, `^24.22.3`, `*`."""
    comparator = comparator.strip()
    if comparator in ("", "*", "x", "latest"):
        return True
    match = re.match(r"^(\^|~|>=|<=|>|<|=)?\s*v?([0-9][0-9A-Za-z.\-]*)$", comparator)
    if not match:
        raise ValueError(f"unsupported comparator: {comparator!r}")
    op, target = match.group(1) or "=", match.group(2)
    if op == "=":
        return compare(version, target) == 0
    if op == ">=":
        return compare(version, target) >= 0
    if op == ">":
        return compare(version, target) > 0
    if op == "<=":
        return compare(version, target) <= 0
    if op == "<":
        return compare(version, target) < 0
    # caret / tilde expand into a lower and an upper bound
    base = parse(target)
    if op == "^":
        upper = (base[0] + 1, 0, 0) if base[0] > 0 else (0, base[1] + 1, 0)
    else:  # "~"
        upper = (base[0], base[1] + 1, 0)
    return compare(version, target) >= 0 and compare(version, "%d.%d.%d" % upper) < 0


def satisfies(version, rng):
    """A range is a `||`-separated list of space-separated comparators."""
    if not rng or rng.strip() in ("", "*"):
        return True
    for alternative in str(rng).split("||"):
        tokens = [t for t in alternative.strip().split() if t]
        if tokens and all(satisfies_one(version, t) for t in tokens):
            return True
    return False


def main():
    packument_path, dsh_version = sys.argv[1], sys.argv[2]
    node_version = sys.argv[3] if len(sys.argv) > 3 else None
    if not node_version:
        with open(DOCKERFILE, encoding="utf-8") as handle:
            found = re.search(r"^ARG\s+NVM_NODE_VERSION=(\S+)", handle.read(), re.M)
        if not found:
            raise SystemExit("Dockerfile 里找不到 ARG NVM_NODE_VERSION")
        node_version = found.group(1)

    with open(packument_path, encoding="utf-8") as handle:
        packument = json.load(handle)
    meta = (packument.get("versions") or {}).get(dsh_version)
    if not meta:
        raise SystemExit(f"npm 上没有 {dsh_version}")
    required = (meta.get("engines") or {}).get("node")

    print(f"dsh {dsh_version} engines.node = {required or '(未声明)'}")
    print(f"镜像内 Node = {node_version}")
    if not required:
        print("上游没有声明 engines.node，跳过检查")
        return 0
    if satisfies(node_version, required):
        print(f"✅ Node {node_version} 满足 {required}")
        return 0
    print(f"::error::镜像内 Node {node_version} 不满足 dsh {dsh_version} 要求的 {required}；"
          f"请调整 Dockerfile 的 ARG NVM_NODE_VERSION")
    return 1


if __name__ == "__main__":
    sys.exit(main())
