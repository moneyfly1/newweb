#!/usr/bin/env python3
"""
发布后清理 Cloudflare 边缘缓存（new.moneyfly.top）。

背景：我们给 HTML 外壳和公共 GET API 开了 60s 边缘缓存（Cloudflare Cache Rules），
每次前端发版后需要 purge 一次，否则最长 60s 内用户可能拿到旧 index.html。

用法（在服务器上执行）：
    python3 scripts/cf_purge.py

Token 来源：优先环境变量 CF_API_TOKEN；否则读取 acme.sh 的 SAVED_CF_Token
（该 token 已验证具备 Zone Cache Rules / Purge 权限）。
"""
import json
import os
import sys
import urllib.error
import urllib.request

ZONE_ID = os.environ.get("CF_ZONE_ID", "af89496fb81196049e4f3653efb202fe")
ACME_CONF = "/root/.acme.sh/account.conf"
FILES = [
    "https://new.moneyfly.top/",
    "https://new.moneyfly.top/index.html",
    "https://new.moneyfly.top/api/v1/config",
    "https://new.moneyfly.top/api/v1/payment/methods",
    "https://new.moneyfly.top/api/v1/packages",
    "https://new.moneyfly.top/api/v1/announcements",
    "https://new.moneyfly.top/api/v1/software/versions",
]


def load_token() -> str:
    tok = os.environ.get("CF_API_TOKEN", "").strip()
    if tok:
        return tok
    try:
        with open(ACME_CONF) as f:
            for line in f:
                if line.startswith("SAVED_CF_Token"):
                    return line.split("=", 1)[1].strip().strip('"').strip("'")
    except OSError:
        pass
    return ""


def main() -> int:
    token = load_token()
    if not token:
        print("!! 未找到 Cloudflare Token（CF_API_TOKEN / acme.sh SAVED_CF_Token）", file=sys.stderr)
        return 1
    req = urllib.request.Request(
        f"https://api.cloudflare.com/client/v4/zones/{ZONE_ID}/purge_cache",
        data=json.dumps({"files": FILES}).encode(),
        method="POST",
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=25) as r:
            data = json.loads(r.read())
    except urllib.error.HTTPError as e:
        print("!! purge 失败 HTTP", e.code, e.read()[:300], file=sys.stderr)
        return 1
    if data.get("success"):
        print(f"==> Cloudflare 缓存已清理（{len(FILES)} 个 URL）")
        return 0
    print("!! purge 失败:", data.get("errors"), file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
