#!/usr/bin/env python3
"""清理 GHCR 包中「没有标签」的旧版本记录。

GHCR 每推一次镜像就多一条版本记录；标签被覆盖后，旧的那几条就只剩 sha256，
在 GitHub 的 Package 页面里越堆越多。本脚本把它们挑出来删掉，但**绝不碰**：

  · 还有标签的版本（latest / 各 dsh 版本 / -amd64 / -arm64）
  · 被这些标签索引引用的平台 manifest（删了会把 :latest 之类的标签弄坏）
  · 最近 --keep-days 天内产生的版本（留一点回滚缓冲）

用法（在 Actions 里用仓库自带的 GITHUB_TOKEN 即可，需要 packages: write）：

  python3 scripts/prune-packages.py --dry-run                 # 只列出
  python3 scripts/prune-packages.py --apply                   # 真删
  python3 scripts/prune-packages.py --apply --keep-days 30

离线调试：加 --versions-json <file> 用本地伪造的版本列表（跳过 GitHub API）。
"""

import argparse
import datetime as dt
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

ACCEPT = (
    "application/vnd.oci.image.index.v1+json,"
    "application/vnd.docker.distribution.manifest.list.v2+json,"
    "application/vnd.oci.image.manifest.v1+json,"
    "application/vnd.docker.distribution.manifest.v2+json"
)


def api(path, token, method="GET"):
    req = urllib.request.Request(
        "https://api.github.com" + path,
        method=method,
        headers={
            "Authorization": "Bearer " + token,
            "Accept": "application/vnd.github+json",
            "X-GitHub-Api-Version": "2022-11-28",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            body = r.read()
            return r.status, (json.loads(body) if body else None)
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode("utf-8", "replace")


def list_versions(owner, pkg, token):
    out, page = [], 1
    while True:
        status, data = api(
            f"/users/{owner}/packages/container/{pkg}/versions?per_page=100&page={page}",
            token,
        )
        if status != 200:
            sys.exit(f"列版本失败 HTTP {status}: {data}")
        if not data:
            break
        out.extend(data)
        if len(data) < 100:
            break
        page += 1
    return out


def registry_token(repo):
    url = f"https://ghcr.io/token?scope=repository:{repo}:pull&service=ghcr.io"
    with urllib.request.urlopen(url, timeout=30) as r:
        return json.load(r)["token"]


DIGEST_RE = re.compile(r"sha256:[0-9a-f]{64}")


def manifest(repo, ref, token):
    """返回 (digest, manifest json)。

    必须 fail-closed：curl 加 --fail，让 404/403/429 变成非零退出，而不是把错误
    JSON 当 manifest 用（否则该标签的 digest 会从 keep 集合里漏掉，进而误删仍被
    引用的无标签版本）。digest 也要校验格式，空值/怪值一律报错。
    """
    tmp_h, tmp_b = "/tmp/_hdr.txt", "/tmp/_body.json"
    try:
        subprocess.run(
            ["curl", "-sS", "--fail", "--max-time", "30", "-D", tmp_h, "-o", tmp_b,
             "-H", "Authorization: Bearer " + token, "-H", "Accept: " + ACCEPT,
             f"https://ghcr.io/v2/{repo}/manifests/{ref}"],
            check=True,
        )
    except subprocess.CalledProcessError as exc:
        # 不把整条命令行写进异常：里面有 registry bearer token（会进 Actions 日志）
        raise RuntimeError(f"{ref}: 拉取 manifest 失败（curl 退出 {exc.returncode}）") from None
    digest = ""
    with open(tmp_h, encoding="utf-8", errors="replace") as fh:
        for line in fh:
            if line.lower().startswith("docker-content-digest:"):
                digest = line.split(":", 1)[1].strip()
    if not DIGEST_RE.fullmatch(digest):
        raise RuntimeError(f"{ref}: docker-content-digest 非法或缺失（{digest!r}）")
    with open(tmp_b, encoding="utf-8") as fh:
        return digest, json.load(fh)


def referenced_digests(repo, tags):
    """标签本身 + 索引下的平台 manifest，全部必须保留。

    任何一个标签读失败都直接抛错退出（fail-closed）：keep 集合缺一条，就可能删掉
    仍被引用的 digest，把别人的 :latest 弄坏——宁可这次不清理。
    """
    token = registry_token(repo)
    keep, seen = set(), {}
    for tag in sorted(tags):
        digest, man = manifest(repo, tag, token)
        kids = [m["digest"] for m in man.get("manifests", [])]
        seen[tag] = (digest, kids)
        keep.add(digest)
        keep.update(kids)
    return keep, seen


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--owner", default=os.environ.get("GITHUB_REPOSITORY_OWNER") or "zxcwan")
    ap.add_argument("--package", default="dsh-docker")
    ap.add_argument("--repo", default=os.environ.get("GITHUB_REPOSITORY") or "zxcwan/dsh-docker")
    ap.add_argument("--keep-days", type=int, default=14)
    ap.add_argument("--versions-json", help="离线模式：本地版本列表文件")
    mode = ap.add_mutually_exclusive_group()
    mode.add_argument("--dry-run", action="store_true", default=True)
    mode.add_argument("--apply", dest="dry_run", action="store_false")
    args = ap.parse_args()

    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
    if args.versions_json:
        versions = json.load(open(args.versions_json, encoding="utf-8"))
    else:
        if not token:
            sys.exit("缺少 GH_TOKEN / GITHUB_TOKEN")
        versions = list_versions(args.owner, args.package, token)

    all_tags = sorted({t for v in versions
                       for t in (v.get("metadata") or {}).get("container", {}).get("tags", [])})
    print(f"版本记录 {len(versions)} 条，涉及标签 {len(all_tags)} 个: {' '.join(all_tags)}")

    try:
        keep, seen = referenced_digests(args.repo, all_tags)
    except Exception as exc:  # noqa: BLE001
        sys.exit(f"读取标签 manifest 失败，放弃本次清理（fail-closed）: {exc}")
    print(f"必须保留的 digest {len(keep)} 个（标签索引 + 其平台 manifest）")

    cutoff = dt.datetime.utcnow() - dt.timedelta(days=args.keep_days)
    doomed, kept_recent, kept_tagged = [], 0, 0
    for v in versions:
        digest = v["name"]
        tags = (v.get("metadata") or {}).get("container", {}).get("tags", [])
        created = dt.datetime.strptime(v["created_at"], "%Y-%m-%dT%H:%M:%SZ")
        if tags:
            kept_tagged += 1
            continue
        if digest in keep:
            continue
        if created > cutoff:
            kept_recent += 1
            continue
        doomed.append((v["id"], digest, v["created_at"]))

    print(f"有标签保留 {kept_tagged} 条；无标签但太新（<{args.keep_days} 天）保留 {kept_recent} 条")
    print(f"可删 {len(doomed)} 条：")
    for _, digest, created in doomed:
        print(f"  {created}  {digest}")

    if args.dry_run:
        print("\ndry-run：没有删除任何东西。加 --apply 才真删。")
        return

    failed = 0
    for vid, digest, created in doomed:
        status, body = api(f"/users/{args.owner}/packages/container/{args.package}/versions/{vid}",
                           token, method="DELETE")
        ok = status in (204, 200)
        print(f"  删 {digest[:19]}… ({created}) → HTTP {status}{'' if ok else ' ' + str(body)[:120]}")
        failed += 0 if ok else 1
    print(f"\n完成：成功 {len(doomed) - failed}，失败 {failed}")
    if failed:
        # 有任何一条删不掉就以非零退出，别让工作流顶着绿勾骗人
        sys.exit(f"有 {failed} 条版本删除失败，请查看上面的 HTTP 状态码")


if __name__ == "__main__":
    main()
