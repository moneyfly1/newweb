#!/usr/bin/env python3
"""
重复代码门禁（轻量、无第三方依赖）。

原理：把源码行规范化（去空行/去整行注释/去纯括号行）后，用固定窗口（默认 8 行）
做滚动哈希，统计**跨文件**重复块；以仓库基线 `.dup-baseline.json` 为准，
重复行数超过「基线 × tolerance + slack」时返回非 0，用于 CI 防止重复代码反弹。

用法：
    python3 scripts/dup_check.py                 # 检查（CI 用）
    python3 scripts/dup_check.py --update-baseline # 更新基线（人工确认后提交）
    python3 scripts/dup_check.py --list 20       # 额外列出重复最多的块
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOTS = [("frontend/src", {".vue", ".ts", ".js", ".css"}), ("internal", {".go"})]
EXCLUDE_DIRS = {"node_modules", "dist", "__pycache__", ".git", "review"}
BASELINE = Path(".dup-baseline.json")
WINDOW = 8
TRIVIAL_LINES = {"{", "}", "});", ")", "]", "};", "})", "})", "else {", "try {", "},", "});"}


def iter_files():
    for root, exts in ROOTS:
        base = Path(root)
        if not base.exists():
            continue
        for p in base.rglob("*"):
            if not p.is_file() or p.suffix not in exts:
                continue
            if any(part in EXCLUDE_DIRS for part in p.parts):
                continue
            if p.name.endswith("_test.go") or p.name.endswith(".d.ts"):
                continue
            yield p


def normalized_lines(path: Path):
    out = []
    try:
        text = path.read_text(encoding="utf-8", errors="ignore")
    except OSError:
        return out
    in_block_comment = False
    for lineno, line in enumerate(text.splitlines(), 1):
        s = line.strip()
        if in_block_comment:
            if "*/" in s:
                in_block_comment = False
            continue
        if s.startswith("/*"):
            if "*/" not in s:
                in_block_comment = True
            continue
        if not s or s in TRIVIAL_LINES:
            continue
        if s.startswith("//") or s.startswith("#") or s.startswith("--"):
            continue
        out.append((lineno, s))
    return out


def detect(window: int):
    index: dict[tuple[str, ...], list[tuple[str, int]]] = {}
    for path in iter_files():
        lines = normalized_lines(path)
        for i in range(len(lines) - window + 1):
            key = tuple(x[1] for x in lines[i : i + window])
            index.setdefault(key, []).append((str(path), lines[i][0]))

    blocks = []
    dup_lines = 0
    for key, hits in index.items():
        if len(hits) < 2:
            continue
        if len({h[0] for h in hits}) < 2:  # 只统计跨文件重复
            continue
        extra = len(hits) - 1
        dup_lines += extra * window
        blocks.append({"window": window, "extra": extra, "hits": hits[:4]})
    blocks.sort(key=lambda b: b["extra"], reverse=True)
    return dup_lines, blocks


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--update-baseline", action="store_true")
    ap.add_argument("--window", type=int, default=WINDOW)
    ap.add_argument("--tolerance", type=float, default=1.10)
    ap.add_argument("--slack", type=int, default=20)
    ap.add_argument("--list", type=int, default=0, help="列出重复最多的 N 个块")
    args = ap.parse_args()

    dup_lines, blocks = detect(args.window)
    print(f"[dup-check] 窗口={args.window} 行，跨文件重复块={len(blocks)}，重复行数≈{dup_lines}")

    if args.update_baseline:
        BASELINE.write_text(
            json.dumps(
                {"window": args.window, "blocks": len(blocks), "duplicate_lines": dup_lines},
                ensure_ascii=False,
                indent=2,
            )
            + "\n"
        )
        print(f"[dup-check] 已更新基线 -> {BASELINE}")
        return 0

    if not BASELINE.exists():
        print(f"[dup-check] 未找到基线文件 {BASELINE}（先运行 --update-baseline）")
        return 1
    baseline = json.loads(BASELINE.read_text())
    allowed = int(baseline.get("duplicate_lines", 0) * args.tolerance) + args.slack
    print(f"[dup-check] 基线={baseline.get('duplicate_lines')} 行，允许上限={allowed} 行")

    if args.list:
        for b in blocks[: args.list]:
            files = ", ".join(f"{f}:{ln}" for f, ln in b["hits"][:3])
            print(f"  - 重复 {b['extra']} 次 / {b['window']} 行: {files}")

    if dup_lines > allowed:
        print(f"[dup-check] ✗ 重复代码反弹：{dup_lines} > {allowed}")
        print("  请抽取公共函数/组件，或在人工确认后运行 --update-baseline。")
        return 1
    print("[dup-check] ✓ 重复代码未超过基线")
    return 0


if __name__ == "__main__":
    sys.exit(main())
