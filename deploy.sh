#!/bin/bash
# ============================================================
# new.moneyfly.top 生产部署脚本（宝塔 + systemd）
#
# 修复了旧脚本的问题：
#   · 构建命令错误（旧版 `go build -o cboard-server cmd/server/main.go` 会报 undefined: runSetDomain）
#   · 健康检查端口错误（旧版写 8000，实际后端是 127.0.0.1:9000）
#   · 二进制名错误（旧版 cboard-server，systemd 实际执行 ./cboard）
#
# 用法：在服务器上执行  bash deploy.sh
#      只更新前端：      bash deploy.sh frontend
#      只更新后端：      bash deploy.sh backend
# ============================================================
set -euo pipefail

APP_DIR="/www/wwwroot/new.moneyfly.top"
SERVICE="cboard-v2"
GO_BIN="/usr/local/btgojdk/go1.25.0/bin/go"
TARGET="${1:-all}"

cd "$APP_DIR"
echo "==> 部署目录: $APP_DIR  (目标: $TARGET)"

build_backend() {
  echo "==> [后端] 编译"
  export PATH="$(dirname "$GO_BIN"):$PATH"
  export GOFLAGS=-mod=readonly
  export GOCACHE="${GOCACHE:-/tmp/gocache}"
  "$GO_BIN" build -o cboard.new ./cmd/server
  echo "==> [后端] 重启 $SERVICE"
  systemctl stop "$SERVICE"
  if [ -f cboard ]; then cp -a cboard "cboard.bak-$(date +%Y%m%d-%H%M%S)"; fi
  mv cboard.new cboard
  chown www:www cboard
  chmod 755 cboard
  systemctl start "$SERVICE"
  sleep 2
  systemctl is-active --quiet "$SERVICE" || { echo "!! 服务启动失败，请检查 journalctl -u $SERVICE"; exit 1; }
  curl -sf -m 5 -o /dev/null "http://127.0.0.1:9000/api/v1/payment/methods" \
    && echo "==> [后端] 健康检查通过" || { echo "!! 健康检查失败"; exit 1; }
}

build_frontend() {
  echo "==> [前端] 需要先在本地构建并把 dist 同步到 $APP_DIR/frontend/dist"
  if [ -d frontend/dist/assets ]; then
    chown -R www:www frontend/dist
    find frontend/dist -type d -exec chmod 755 {} \;
    find frontend/dist -type f -exec chmod 644 {} \;
    echo "==> [前端] dist 权限已修正"
  else
    echo "!! 未找到 frontend/dist，跳过"
  fi
  # HTML 外壳与公共 API 在 Cloudflare 边缘有 60s 缓存，发版后必须 purge，
  # 否则最长 60s 内用户可能拿到旧 index.html（旧 chunk 仍存在，不会白屏）。
  if command -v python3 >/dev/null 2>&1 && [ -f scripts/cf_purge.py ]; then
    python3 scripts/cf_purge.py || echo "!! Cloudflare purge 失败（不影响本次部署）"
  fi
}

case "$TARGET" in
  backend)  build_backend ;;
  frontend) build_frontend ;;
  all)      build_backend; build_frontend ;;
  *) echo "未知目标: $TARGET（可用: all|backend|frontend）"; exit 1 ;;
esac

echo "==> 完成。日志: tail -f $APP_DIR/logs/app-\$(date +%F).log"
