#!/bin/bash
# ============================================================
# SQLite 数据库损坏应急脚本（在服务器上执行，root）
#
# 用法：
#   bash scripts/db_recover.sh            # 只体检：当前库完整性 + 列出可用备份
#   bash scripts/db_recover.sh --apply    # 恢复：用最新通过完整性检查的备份替换 cboard.db
#
# 说明：
#   - 恢复前会自动把当前库备份到 /root/db-recovery-<时间>/
#   - 恢复会自动停止/启动 cboard-v2，并做接口自检
#   - 若所有备份都不通过 integrity_check，脚本会退出，需人工处理
# ============================================================
set -euo pipefail

APP_DIR="/www/wwwroot/new.moneyfly.top"
DB="$APP_DIR/cboard.db"
SERVICE="cboard-v2"
APPLY=0
[ "${1:-}" = "--apply" ] && APPLY=1

cd "$APP_DIR"

echo "==> 当前数据库: $DB"
ls -la "$DB" 2>/dev/null || { echo "!! 数据库文件不存在"; exit 1; }

echo "==> 当前库完整性检查"
if sqlite3 "$DB" "PRAGMA quick_check;" | grep -qx "ok"; then
  echo "    当前库 quick_check=ok"
  [ "$APPLY" = "1" ] && echo "    当前库正常，无需恢复（仍会继续检查备份）"
fi

echo "==> 查找通过完整性检查的最新备份"
LATEST_OK=""
while IFS= read -r f; do
  if sqlite3 "$f" "PRAGMA quick_check;" 2>/dev/null | grep -qx "ok"; then
    LATEST_OK="$f"
    echo "    OK: $f"
    break
  else
    echo "    跳过（损坏）: $f"
  fi
done < <(find backups -name "cboard_backup_*.db" -printf "%T@ %p\n" 2>/dev/null | sort -rn | cut -d" " -f2-)

[ -n "$LATEST_OK" ] || { echo "!! 没有通过完整性检查的备份，需人工处理"; exit 1; }

if [ "$APPLY" = "0" ]; then
  echo "==> 体检完成（未改动）。执行恢复：bash $0 --apply  （将使用 $LATEST_OK）"
  exit 0
fi

TS=$(date +%Y%m%d-%H%M%S)
echo "==> 1/5 停止服务"
systemctl stop "$SERVICE"

echo "==> 2/5 备份当前库到 /root/db-recovery-$TS/"
mkdir -p "/root/db-recovery-$TS"
cp -a "$DB" "/root/db-recovery-$TS/" 2>/dev/null || true
cp -a "$DB-wal" "/root/db-recovery-$TS/" 2>/dev/null || true
cp -a "$DB-shm" "/root/db-recovery-$TS/" 2>/dev/null || true

echo "==> 3/5 恢复备份: $LATEST_OK"
rm -f "$DB-wal" "$DB-shm"
cp -a "$LATEST_OK" "$DB"
chown www:www "$DB"
chmod 640 "$DB"
sqlite3 "$DB" "PRAGMA quick_check;" | grep -qx "ok" || { echo "!! 恢复后完整性仍异常"; exit 1; }

echo "==> 4/5 启动服务"
systemctl start "$SERVICE"
sleep 4

echo "==> 5/5 自检"
CODE=$(curl -s -o /dev/null -w "%{http_code}" -m 10 http://127.0.0.1:9000/api/v1/config || true)
echo "    /api/v1/config -> $CODE"
[ "$CODE" = "200" ] || { echo "!! 接口自检失败，请检查 systemctl status $SERVICE"; exit 1; }
echo "==> 恢复完成（故障库已保留在 /root/db-recovery-$TS/）"
