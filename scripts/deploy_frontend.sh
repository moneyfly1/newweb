#!/bin/bash
# ============================================================
# new.moneyfly.top 前端「安全替换」脚本（在服务器上执行）
#
# 背景：曾因用「本地构建清单」对比清理服务器 dist，误删已上线构建的
# 懒加载 chunk，导致部分路由 404。本脚本固化为：
#   备份 → 解压到临时目录 → 校验入口 → 原子替换 → 本机 200 校验 →
#   失败自动回滚 → 清理过期备份 → 清 CF 缓存
#
# 用法：
#   1) 本地构建：cd frontend && npm run build
#   2) 打包（macOS 需 COPYFILE_DISABLE 避免 AppleDouble）：
#      COPYFILE_DISABLE=1 tar czf /tmp/newdist.tgz dist
#   3) 上传：scp /tmp/newdist.tgz vps-moneyfly:/tmp/
#   4) 服务器执行：bash scripts/deploy_frontend.sh /tmp/newdist.tgz
# ============================================================
set -euo pipefail

APP_DIR="/www/wwwroot/new.moneyfly.top"
TARBALL="${1:?用法: deploy_frontend.sh <dist.tar.gz>}"
TS=$(date +%Y%m%d-%H%M%S)

cd "$APP_DIR/frontend"

echo "==> [1/6] 备份当前 dist"
tar czf "dist.bak-$TS.tar.gz" dist

echo "==> [2/6] 解压到临时目录"
rm -rf /tmp/dist_new && mkdir -p /tmp/dist_new
tar xzf "$TARBALL" -C /tmp/dist_new --strip-components=1
test -f /tmp/dist_new/index.html || { echo "!! 解压后缺少 index.html"; exit 1; }
INDEX=$(grep -o 'assets/js/index-[^"]*' /tmp/dist_new/index.html | head -1)
test -n "$INDEX" || { echo "!! index.html 未引用入口 JS"; exit 1; }
test -f "/tmp/dist_new/$INDEX" || { echo "!! 入口 JS 缺失: $INDEX"; exit 1; }
echo "    入口: $INDEX"

echo "==> [3/6] 原子替换"
mv dist "dist.old-$TS"
mv /tmp/dist_new dist
chown -R www:www dist
find dist -type d -exec chmod 755 {} \;
find dist -type f -exec chmod 644 {} \;

echo "==> [4/6] 本机校验入口与懒加载 chunk"
CODE=$(curl -s -o /dev/null -w '%{http_code}' -k -H "Host: new.moneyfly.top" "https://127.0.0.1/$INDEX")
CHUNK=$(find dist/assets/js -maxdepth 1 -name 'Shop-*.js' | head -1)
CHUNK_REL=${CHUNK#dist/}
CHUNK_CODE=$(curl -s -o /dev/null -w '%{http_code}' -k -H "Host: new.moneyfly.top" "https://127.0.0.1/$CHUNK_REL")
if [ "$CODE" != "200" ] || [ "$CHUNK_CODE" != "200" ]; then
  echo "!! 校验失败（入口=$CODE chunk=$CHUNK_CODE），回滚"
  rm -rf "/tmp/dist_failed-$TS"
  mv dist "/tmp/dist_failed-$TS"
  mv "dist.old-$TS" dist
  chown -R www:www dist
  exit 1
fi
rm -rf "dist.old-$TS"

echo "==> [5/6] 清理过期备份与临时包"
ls -t dist.bak-*.tar.gz 2>/dev/null | tail -n +4 | xargs -r rm -f
rm -f "$TARBALL"

echo "==> [6/6] 清理 Cloudflare 缓存"
cd "$APP_DIR"
if [ -f scripts/cf_purge.py ]; then
  python3 scripts/cf_purge.py || echo "!! CF purge 失败（不影响本次部署）"
fi

echo "==> 前端部署完成（备份保留最近 3 个 dist.bak-*.tar.gz）"
